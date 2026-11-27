package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeMemberAdmissionPending = errors.New("native member admission reached an unbound dependency")
	ErrNativeMemberAdmissionInput   = errors.New("native member admission input or effect scope is unconfirmed")
)

type NativeMemberAdmissionOutcome string

const (
	NativeMemberAdmissionContinue         NativeMemberAdmissionOutcome = "CONTINUE"
	NativeMemberAdmissionSkipped          NativeMemberAdmissionOutcome = "SKIPPED"
	NativeMemberAdmissionDenied           NativeMemberAdmissionOutcome = "DENIED"
	NativeMemberAdmissionLoginRequired    NativeMemberAdmissionOutcome = "LOGIN_REQUIRED"
	NativeMemberAdmissionPasswordRequired NativeMemberAdmissionOutcome = "PASSWORD_REQUIRED"
	NativeMemberAdmissionPasswordRejected NativeMemberAdmissionOutcome = "PASSWORD_REJECTED"
	NativeMemberAdmissionPending          NativeMemberAdmissionOutcome = "PENDING"
)

type NativeMemberAdmissionEffectKind string

const (
	NativeMemberAdmissionSiteContact     NativeMemberAdmissionEffectKind = "site_contact"
	NativeMemberAdmissionRoleLookup      NativeMemberAdmissionEffectKind = "role_lookup"
	NativeMemberAdmissionPasswordVisit   NativeMemberAdmissionEffectKind = "class_password_visit"
	NativeMemberAdmissionPasswordFlags   NativeMemberAdmissionEffectKind = "class_password_flags"
	NativeMemberAdmissionPasswordAppend  NativeMemberAdmissionEffectKind = "class_password_append"
	NativeMemberAdmissionIdentityDetails NativeMemberAdmissionEffectKind = "identity_rejection_details"
	NativeMemberAdmissionIdentityReset   NativeMemberAdmissionEffectKind = "identity_expiry_reset"
	NativeMemberAdmissionMembershipClock NativeMemberAdmissionEffectKind = "membership_clock"
)

type NativeMemberAdmissionKey struct {
	SiteID, UserID, ClassID     int64
	UserIDText, ClassIDText, IP legacy.Text
}

// Effects/facts are internal, per-request data. Never serialize them into a
// frontend view or reuse a confirmed Visit receipt for a different request.
type NativeMemberAdmissionEffect struct {
	Kind                          NativeMemberAdmissionEffectKind
	Key                           NativeMemberAdmissionKey
	ContactKind                   string
	Marker, Before                legacy.Text
	MayResetIdentity, NullEndTime bool
	SessionTimeout                int64
}

type NativeMemberAdmissionEffectReceipt struct {
	Kind                 NativeMemberAdmissionEffectKind
	Key                  NativeMemberAdmissionKey
	Attempted, Confirmed bool
	Before, After        legacy.Text
}

type NativeMemberAdmissionRoleFact struct {
	Key              NativeMemberAdmissionKey
	Confirmed, Allow bool
}

type NativeMemberAdmissionFlagsFact struct {
	Key       NativeMemberAdmissionKey
	Confirmed bool
	Value     legacy.Text
}

type NativeMemberAdmissionDecision struct {
	// CONTINUE/SKIPPED cover only this named policy, not SID authentication,
	// the full inherited page lifecycle, rendered HTML, or completed effects.
	Outcome                         NativeMemberAdmissionOutcome
	Stage, Reason, ContactKind      string
	EffectiveClassID, ParentClassID int64
	EffectiveClassIDText            legacy.Text
	ClearHostSID, RetryForbidden    bool
	FilterToken, ReportedIPUA       legacy.Text
	RequiredMoney, MembershipDays   int64
	MoneyChecked, MembershipChecked bool
	Effects                         []NativeMemberAdmissionEffect
}

type NativeMemberAdmissionSite struct {
	SiteID, IsValid, LockUser, SiteRight           int64
	ManagerLevel, Version, UAFilter, Mobile, Email legacy.Text
}

type NativeMemberSiteAdmissionInput struct {
	SiteDataReady                     bool
	Site                              *NativeMemberAdmissionSite
	CheckSiteValue, RequestUserIDText legacy.Text
	IPUA                              legacy.Text
}

type NativeMemberAdmissionMember struct {
	SiteID, UserID, SessionTimeout, Money int64
	ManagerLevel                          legacy.Text
	EndTime                               legacy.CLRDateTimeValue
	EndTimeKnown                          bool
}

type NativeMemberAdmissionClass struct {
	SiteID, ClassID, ChildID                      int64
	Password, AllowUser, NeedMoney, AdminUsername legacy.Text
}

type NativeMemberClassAdmissionInput struct {
	SiteID, SiteRight                     int64
	UserIDText, ClassIDText, PathInfo, IP legacy.Text
	MemberDataReady, ClassDataReady       bool
	Member                                *NativeMemberAdmissionMember
	Class                                 *NativeMemberAdmissionClass
	NeedPassword                          legacy.Text
	SitePasswordReady                     bool
	SitePassword                          legacy.Text
	Role                                  *NativeMemberAdmissionRoleFact
	PasswordVisit, PasswordAppend         *NativeMemberAdmissionEffectReceipt
	PasswordFlags                         *NativeMemberAdmissionFlagsFact
}

type NativeMemberAdmissionRules struct {
	Setting func(string) (legacy.Text, error)
	Lower   func(legacy.Text) (legacy.Text, error)
	IndexOf func(legacy.Text, legacy.Text) (int, error)
	Now     func() (legacy.CLRDateTimeValue, error)
}

type NativeMemberAdmissionPolicy struct{ Rules NativeMemberAdmissionRules }

func nativeAdmissionEqual(value legacy.Text, literal string) bool {
	return value != nil && slices.Equal(value, legacy.TextFromString(literal))
}

func nativeAdmissionASCII(value legacy.Text) bool {
	for _, unit := range value {
		if unit < 0x20 || unit > 0x7e {
			return false
		}
	}
	return true
}

func (p NativeMemberAdmissionPolicy) lower(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.Rules.Lower != nil {
		lower, err := p.Rules.Lower(slices.Clone(value))
		if err == nil && lower == nil {
			return nil, fmt.Errorf("%w: lower result was not supplied", ErrNativeMemberAdmissionPending)
		}
		return slices.Clone(lower), err
	}
	if !nativeAdmissionASCII(value) {
		return nil, fmt.Errorf("%w: CurrentCulture lower outside printable ASCII", ErrNativeMemberAdmissionPending)
	}
	copy := slices.Clone(value)
	for i, unit := range copy {
		if unit >= 'A' && unit <= 'Z' {
			copy[i] = unit + 'a' - 'A'
		}
	}
	return copy, nil
}

func (p NativeMemberAdmissionPolicy) index(source, value legacy.Text) (int, error) {
	if source == nil || value == nil {
		return -1, legacy.ErrCLRNullString
	}
	if p.Rules.IndexOf != nil {
		index, err := p.Rules.IndexOf(slices.Clone(source), slices.Clone(value))
		if err == nil && (index < -1 || index > len(source)) {
			return -1, fmt.Errorf("%w: invalid culture search position", ErrNativeMemberAdmissionPending)
		}
		return index, err
	}
	if !nativeAdmissionASCII(source) || !nativeAdmissionASCII(value) {
		return -1, fmt.Errorf("%w: CurrentCulture search outside printable ASCII", ErrNativeMemberAdmissionPending)
	}
	for i := 0; i+len(value) <= len(source); i++ {
		if slices.Equal(source[i:i+len(value)], value) {
			return i, nil
		}
	}
	return -1, nil
}

func (p NativeMemberAdmissionPolicy) setting(key string) (legacy.Text, error) {
	if p.Rules.Setting == nil {
		return nil, fmt.Errorf("%w: %s", ErrNativeMemberAdmissionPending, key)
	}
	return p.Rules.Setting(key)
}

func nativeAdmissionNumeric(value legacy.Text) bool {
	if len(value) == 0 || len(value.Trim()) > 0 && value.Trim()[0] == '-' {
		return false
	}
	_, err := legacy.ParseCLRInt64ZhCN(value)
	return err == nil
}

// Latest IPToNum pads/truncates UTF-16 segments and catches IsNumeric failures
// to zero. It is deliberately not an IPv4/IPv6 network parser.
func NativeMemberAdmissionIPNumber(value legacy.Text) int64 {
	if len(value) == 0 {
		return 0
	}
	joined := legacy.Text{}
	for _, segment := range splitUnits(value, '.') {
		if len(segment) == 3 {
			joined = append(joined, segment...)
		} else {
			padded := append(slices.Clone(segment), '0', '0', '0')
			joined = append(joined, padded[:3]...)
		}
	}
	if !nativeAdmissionNumeric(joined) {
		return 0
	}
	result, _ := legacy.ParseCLRInt64ZhCN(joined)
	return result
}

func (p NativeMemberAdmissionPolicy) allowIP(ip legacy.Text) (bool, error) {
	if ip == nil {
		return true, nil
	}
	config, err := p.setting("KL_Allow_IP")
	if err != nil {
		return false, err
	}
	number := NativeMemberAdmissionIPNumber(ip)
	if config == nil {
		return false, nil
	}
	for _, item := range splitUnits(config, '|') {
		bounds := splitUnits(item, '-')
		if number < NativeMemberAdmissionIPNumber(bounds[0]) {
			continue
		}
		if len(bounds) < 2 {
			return false, nil
		}
		if number <= NativeMemberAdmissionIPNumber(bounds[1]) {
			return true, nil
		}
	}
	return false, nil
}

func (p NativeMemberAdmissionPolicy) allowUA(ua legacy.Text) (bool, error) {
	if ua == nil {
		return true, nil
	}
	config, err := p.setting("KL_Allow_UA")
	if err != nil {
		return false, err
	}
	config = append(slices.Clone(config), legacy.TextFromString("|UC|CE|Symbian|NetFront|SmartPhone|SP|kia|WAP|MIDP")...)
	if len(ua) == 0 {
		return true, nil
	}
	ua, err = p.lower(ua)
	if err == nil {
		config, err = p.lower(config)
	}
	if err != nil {
		if errors.Is(err, ErrNativeMemberAdmissionPending) {
			return false, err
		}
		return true, nil
	}
	for _, token := range splitUnits(config, '|') {
		if len(token) == 0 {
			continue
		}
		index, err := p.index(ua, token)
		if err != nil {
			if errors.Is(err, ErrNativeMemberAdmissionPending) {
				return false, err
			}
			return false, nil
		}
		if index >= 0 {
			return true, nil
		}
	}
	return false, nil
}

func nativeAdmissionFailure(result NativeMemberAdmissionDecision, stage string, err error) (NativeMemberAdmissionDecision, error) {
	result.Outcome, result.Stage, result.Reason = NativeMemberAdmissionPending, stage, "DEPENDENCY_UNCONFIRMED"
	return result, err
}

func (p NativeMemberAdmissionPolicy) CheckSite(input NativeMemberSiteAdmissionInput) (NativeMemberAdmissionDecision, error) {
	result := NativeMemberAdmissionDecision{Stage: "site", Outcome: NativeMemberAdmissionContinue}
	if nativeAdmissionEqual(input.CheckSiteValue, "o") {
		result.Outcome, result.Reason = NativeMemberAdmissionSkipped, "SOURCE_C_O_BYPASS"
		return result, nil
	}
	if !input.SiteDataReady {
		return nativeAdmissionFailure(result, "site_read", ErrNativeMemberAdmissionInput)
	}
	site := input.Site
	switch {
	case site == nil:
		result.Reason, result.ContactKind = "SITE_MISSING", "infodomainname"
	case nativeAdmissionEqual(site.ManagerLevel, "02"):
		result.Reason, result.ContactKind = "SITE_DOWNGRADED", "infodomainname"
	case site.IsValid < 0:
		result.Reason, result.ContactKind = "SITE_EXPIRED", "infoclose"
	case site.LockUser == 1:
		result.Reason, result.ContactKind = "SITE_LOCKED", "infolock"
	}
	if result.Reason != "" {
		result.Outcome, result.ClearHostSID = NativeMemberAdmissionDenied, true
		result.Effects = []NativeMemberAdmissionEffect{{Kind: NativeMemberAdmissionSiteContact, ContactKind: result.ContactKind}}
		return result, nil
	}
	if site.SiteID <= 0 || input.RequestUserIDText == nil {
		return nativeAdmissionFailure(result, "site_owner_text", ErrNativeMemberAdmissionInput)
	}
	if nativeAdmissionEqual(input.RequestUserIDText, strconv.FormatInt(site.SiteID, 10)) {
		result.Reason = "OWNER_TEXT_FILTER_EXEMPTION_ONLY"
		return result, nil
	}
	if input.IPUA == nil || site.Version == nil || site.UAFilter == nil {
		return nativeAdmissionFailure(result, "site_filter_data", ErrNativeMemberAdmissionInput)
	}
	parts := splitUnits(input.IPUA, '|')
	if len(parts) < 2 {
		return nativeAdmissionFailure(result, "site_ip_ua_parts", ErrNativeMemberAdmissionInput)
	}
	allowed := true
	var err error
	mode := legacy.WAPSiteDefault(site.Version, 7)
	switch {
	case nativeAdmissionEqual(mode, "1"):
		allowed, err = p.allowUA(parts[1])
		result.Reason = "SITE_UA_REJECTED"
	case nativeAdmissionEqual(mode, "2"):
		allowed, err = p.allowIP(parts[0])
		result.Reason = "SITE_IP_REJECTED"
	case nativeAdmissionEqual(mode, "3"):
		allowed, err = p.allowUA(parts[1])
		if err == nil && !allowed {
			allowed, err = p.allowIP(parts[0])
		}
		result.Reason = "SITE_UA_IP_REJECTED"
	}
	if err != nil {
		return nativeAdmissionFailure(result, "site_whitelist", err)
	}
	if allowed {
		result.Reason = ""
	}
	ipUA := slices.Clone(input.IPUA)
	for _, token := range splitUnits(site.UAFilter.Replace("_", "|").Replace("-", "|"), '|') {
		if len(token.Trim()) == 0 {
			continue
		}
		ipUA, err = p.lower(ipUA)
		if err != nil {
			return nativeAdmissionFailure(result, "site_custom_lower", err)
		}
		lowerToken, err := p.lower(token)
		if err != nil {
			return nativeAdmissionFailure(result, "site_custom_lower", err)
		}
		index, err := p.index(ipUA, lowerToken)
		if err != nil {
			return nativeAdmissionFailure(result, "site_custom_search", err)
		}
		if index >= 0 {
			result.Reason = "SITE_CUSTOM_FILTER_REJECTED"
			result.FilterToken = slices.Clone(token)
			result.ReportedIPUA = slices.Clone(ipUA)
			break
		}
	}
	if result.Reason != "" {
		result.Outcome, result.ClearHostSID = NativeMemberAdmissionDenied, true
	}
	return result, nil
}

func nativeAdmissionKeyEqual(a, b NativeMemberAdmissionKey) bool {
	return a.SiteID == b.SiteID && a.UserID == b.UserID && a.ClassID == b.ClassID &&
		slices.Equal(a.UserIDText, b.UserIDText) && slices.Equal(a.ClassIDText, b.ClassIDText) && slices.Equal(a.IP, b.IP)
}

func nativeAdmissionEffect(result NativeMemberAdmissionDecision, kind NativeMemberAdmissionEffectKind, key NativeMemberAdmissionKey) (NativeMemberAdmissionDecision, error) {
	result.Outcome, result.Stage, result.Reason = NativeMemberAdmissionPending, string(kind), "EFFECT_REQUIRED"
	result.Effects = append(result.Effects, NativeMemberAdmissionEffect{Kind: kind, Key: key})
	return result, ErrNativeMemberAdmissionPending
}

func (p NativeMemberAdmissionPolicy) membershipDays(member NativeMemberAdmissionMember) (int64, error) {
	if !member.EndTimeKnown || p.Rules.Now == nil {
		return 0, ErrNativeMemberAdmissionPending
	}
	end := member.EndTime
	if member.SiteID == member.UserID || end.Ticks == 0 {
		end = legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks}
	}
	now, err := p.Rules.Now()
	if err != nil {
		return 0, err
	}
	days, err := legacy.CLRDateTimeTotalDays(end, now)
	if err != nil {
		return 0, err
	}
	text, err := legacy.FormatCLRMembershipDoubleZhCN(days, legacy.TextFromString("f0"))
	if err != nil {
		return 0, err
	}
	return legacy.ParseCLRMembershipInt64ZhCN(text)
}

func (p NativeMemberAdmissionPolicy) CheckClass(input NativeMemberClassAdmissionInput) (NativeMemberAdmissionDecision, error) {
	result := NativeMemberAdmissionDecision{Outcome: NativeMemberAdmissionContinue, Stage: "class"}
	if input.SiteID <= 0 || input.UserIDText == nil || input.ClassIDText == nil || !input.MemberDataReady || input.Member == nil {
		return nativeAdmissionFailure(result, "class_member_data", ErrNativeMemberAdmissionInput)
	}
	userID, userErr := legacy.ParseCLRInt64ZhCN(input.UserIDText)
	classID, classErr := legacy.ParseCLRInt64ZhCN(input.ClassIDText)
	member := *input.Member
	if userErr != nil || classErr != nil || userID < 0 || classID < 0 || member.UserID != userID ||
		(userID != 0 && member.SiteID != input.SiteID) {
		return nativeAdmissionFailure(result, "class_principal_scope", ErrNativeMemberAdmissionInput)
	}
	classText := slices.Clone(input.ClassIDText)
	class := NativeMemberAdmissionClass{SiteID: input.SiteID, Password: legacy.Text{}, AllowUser: legacy.Text{}, NeedMoney: legacy.Text{}, AdminUsername: legacy.Text{}}
	if !nativeAdmissionEqual(classText, "0") {
		if !input.ClassDataReady {
			return nativeAdmissionFailure(result, "class_read", ErrNativeMemberAdmissionInput)
		}
		if input.Class == nil {
			rizhi, err := p.index(input.PathInfo, legacy.TextFromString("rizhi"))
			if err != nil {
				return nativeAdmissionFailure(result, "class_missing_path", err)
			}
			album := -1
			if rizhi < 0 {
				album, err = p.index(input.PathInfo, legacy.TextFromString("album"))
				if err != nil {
					return nativeAdmissionFailure(result, "class_missing_path", err)
				}
			}
			if rizhi < 0 && album < 0 {
				result.Outcome, result.Reason = NativeMemberAdmissionDenied, "CLASS_MISSING"
				return result, nil
			}
			classID, classText = 0, legacy.TextFromString("0")
		} else {
			class = *input.Class
			if class.SiteID != input.SiteID || class.ClassID != classID || class.ChildID < 0 {
				return nativeAdmissionFailure(result, "class_scope", ErrNativeMemberAdmissionInput)
			}
		}
	}
	result.EffectiveClassID, result.ParentClassID, result.EffectiveClassIDText = classID, class.ChildID, slices.Clone(classText)
	key := NativeMemberAdmissionKey{SiteID: input.SiteID, UserID: userID, ClassID: classID, UserIDText: slices.Clone(input.UserIDText), ClassIDText: slices.Clone(classText), IP: slices.Clone(input.IP)}
	sitePassword := input.SitePassword
	if !input.SitePasswordReady {
		var err error
		sitePassword, err = p.setting("KL_Site_NeedPassWord")
		if err != nil {
			return nativeAdmissionFailure(result, "site_password_snapshot", err)
		}
	}
	if sitePassword == nil {
		return nativeAdmissionFailure(result, "site_password_snapshot", ErrNativeMemberAdmissionInput)
	}
	if len(sitePassword) != 0 {
		class.Password = slices.Clone(sitePassword)
	}
	if input.SiteRight == 1 && nativeAdmissionEqual(member.ManagerLevel, "02") && !nativeAdmissionEqual(classText, "0") {
		if nativeAdmissionEqual(input.UserIDText, "0") {
			result.Outcome, result.Reason = NativeMemberAdmissionDenied, "ROLE_NOT_ALLOWED"
			return result, nil
		}
		if input.Role == nil {
			return nativeAdmissionEffect(result, NativeMemberAdmissionRoleLookup, key)
		}
		if !input.Role.Confirmed || !nativeAdmissionKeyEqual(input.Role.Key, key) {
			return nativeAdmissionFailure(result, "class_role_fact", ErrNativeMemberAdmissionInput)
		}
		if !input.Role.Allow {
			result.Outcome, result.Reason = NativeMemberAdmissionDenied, "ROLE_NOT_ALLOWED"
			return result, nil
		}
	}
	if class.Password == nil || class.AllowUser == nil || class.NeedMoney == nil {
		return nativeAdmissionFailure(result, "class_policy_fields", ErrNativeMemberAdmissionInput)
	}
	if len(class.Password) > 0 {
		if input.IP == nil {
			return nativeAdmissionFailure(result, "class_password_ip_scope", ErrNativeMemberAdmissionInput)
		}
		if input.PasswordVisit == nil {
			return nativeAdmissionEffect(result, NativeMemberAdmissionPasswordVisit, key)
		}
		result.RetryForbidden = input.PasswordVisit.Attempted
		if input.PasswordVisit.Kind != NativeMemberAdmissionPasswordVisit || !nativeAdmissionKeyEqual(input.PasswordVisit.Key, key) || !input.PasswordVisit.Attempted || !input.PasswordVisit.Confirmed {
			return nativeAdmissionFailure(result, "class_password_visit_receipt", ErrNativeMemberAdmissionInput)
		}
		if input.NeedPassword == nil {
			return nativeAdmissionFailure(result, "class_password_request", ErrNativeMemberAdmissionInput)
		}
		if input.PasswordFlags == nil {
			return nativeAdmissionEffect(result, NativeMemberAdmissionPasswordFlags, key)
		}
		if !input.PasswordFlags.Confirmed || input.PasswordFlags.Value == nil || !nativeAdmissionKeyEqual(input.PasswordFlags.Key, key) {
			return nativeAdmissionFailure(result, "class_password_flags_fact", ErrNativeMemberAdmissionInput)
		}
		flags := slices.Clone(input.PasswordFlags.Value)
		if len(input.NeedPassword) != 0 {
			submitted, err := p.lower(input.NeedPassword)
			if err != nil {
				return nativeAdmissionFailure(result, "class_password_lower", err)
			}
			expected, err := p.lower(class.Password)
			if err != nil {
				return nativeAdmissionFailure(result, "class_password_lower", err)
			}
			if slices.Equal(submitted, expected) {
				marker := legacy.TextFromString("CPASS" + classText.String() + ",")
				after := append(slices.Clone(flags), marker...)
				if input.PasswordAppend == nil {
					pending, err := nativeAdmissionEffect(result, NativeMemberAdmissionPasswordAppend, key)
					pending.Effects[len(pending.Effects)-1].Marker, pending.Effects[len(pending.Effects)-1].Before = marker, slices.Clone(flags)
					return pending, err
				}
				result.RetryForbidden = result.RetryForbidden || input.PasswordAppend.Attempted
				if input.PasswordAppend.Kind != NativeMemberAdmissionPasswordAppend || !nativeAdmissionKeyEqual(input.PasswordAppend.Key, key) || !input.PasswordAppend.Attempted || !input.PasswordAppend.Confirmed || !slices.Equal(input.PasswordAppend.Before, flags) || !slices.Equal(input.PasswordAppend.After, after) {
					return nativeAdmissionFailure(result, "class_password_append_receipt", ErrNativeMemberAdmissionInput)
				}
				flags = after
			}
		}
		rootPass, err := p.index(flags, legacy.TextFromString("CPASS0"))
		if err != nil {
			return nativeAdmissionFailure(result, "class_password_flag_search", err)
		}
		classPass := -1
		if rootPass < 0 {
			classPass, err = p.index(flags, legacy.TextFromString("CPASS"+classText.String()))
			if err != nil {
				return nativeAdmissionFailure(result, "class_password_flag_search", err)
			}
		}
		if rootPass < 0 && classPass < 0 {
			result.Outcome, result.Reason = NativeMemberAdmissionPasswordRequired, "CLASS_PASSWORD_REQUIRED"
			if len(input.NeedPassword) > 0 {
				result.Outcome, result.Reason = NativeMemberAdmissionPasswordRejected, "CLASS_PASSWORD_REJECTED"
			}
			return result, nil
		}
	}
	if len(class.AllowUser) == 0 && len(class.NeedMoney) == 0 {
		return result, nil
	}
	if nativeAdmissionEqual(input.UserIDText, "0") {
		result.Outcome, result.Reason = NativeMemberAdmissionLoginRequired, "CLASS_LOGIN_REQUIRED"
		return result, nil
	}
	if class.AdminUsername == nil || member.ManagerLevel == nil {
		return nativeAdmissionFailure(result, "class_manager_fields", ErrNativeMemberAdmissionInput)
	}
	manager := false
	if len(class.AdminUsername) > 0 {
		admin, err := p.index(append(append(legacy.Text{'|'}, class.AdminUsername...), '|'), append(append(legacy.Text{'|'}, input.UserIDText...), '|'))
		if err != nil {
			return nativeAdmissionFailure(result, "class_manager_search", err)
		}
		manager = admin >= 0
	}
	if manager || nativeAdmissionEqual(member.ManagerLevel, "00") || nativeAdmissionEqual(member.ManagerLevel, "01") {
		result.Reason = "CLASS_USER_MANAGER_EXEMPTION"
		return result, nil
	}
	if len(class.AllowUser) > 0 {
		allowed := append(append(legacy.Text{'|'}, class.AllowUser...), '|')
		identity := legacy.TextFromString("|" + strconv.FormatInt(member.SessionTimeout, 10) + "|")
		match, err := p.index(allowed, identity)
		if err != nil {
			return nativeAdmissionFailure(result, "class_allow_identity", err)
		}
		if match < 0 {
			match, err = p.index(allowed, input.UserIDText)
			if err != nil {
				return nativeAdmissionFailure(result, "class_allow_user_substring", err)
			}
		}
		if match < 0 {
			result.Outcome, result.Reason = NativeMemberAdmissionDenied, "CLASS_IDENTITY_NOT_ALLOWED"
			result.Effects = append(result.Effects, NativeMemberAdmissionEffect{Kind: NativeMemberAdmissionIdentityDetails, Key: key, MayResetIdentity: true})
			return result, nil
		}
		if !member.EndTimeKnown {
			return nativeAdmissionFailure(result, "class_membership_endtime", ErrNativeMemberAdmissionInput)
		}
		days, err := p.membershipDays(member)
		if err != nil {
			pending, _ := nativeAdmissionEffect(result, NativeMemberAdmissionMembershipClock, key)
			return pending, err
		}
		result.MembershipChecked, result.MembershipDays = true, days
		if days < 1 {
			result.Outcome, result.Reason = NativeMemberAdmissionDenied, "CLASS_IDENTITY_EXPIRED"
			return result, nil
		}
	}
	if nativeAdmissionNumeric(class.NeedMoney) {
		required, _ := legacy.ParseCLRInt64ZhCN(class.NeedMoney)
		result.MoneyChecked, result.RequiredMoney = true, required
		if member.Money < required {
			result.Outcome, result.Reason = NativeMemberAdmissionDenied, "CLASS_BALANCE_INSUFFICIENT"
		}
	}
	return result, nil
}

// This is the separate display overload's possible mutation plan. The numeric
// class VIP check above never resets membership or charges a balance.
func (p NativeMemberAdmissionPolicy) PlanIdentityExpiryText(member NativeMemberAdmissionMember) (NativeMemberAdmissionDecision, error) {
	result := NativeMemberAdmissionDecision{Outcome: NativeMemberAdmissionContinue, Stage: "identity_expiry_text"}
	if member.SiteID <= 0 || member.UserID <= 0 || !member.EndTimeKnown {
		return nativeAdmissionFailure(result, result.Stage, ErrNativeMemberAdmissionInput)
	}
	if member.SiteID == member.UserID || member.EndTime.Ticks == 0 {
		result.Reason = "IDENTITY_UNLIMITED"
		return result, nil
	}
	days, err := p.membershipDays(member)
	if err != nil {
		return nativeAdmissionFailure(result, result.Stage, err)
	}
	result.MembershipChecked, result.MembershipDays = true, days
	if days < 1 {
		result.Outcome, result.Reason = NativeMemberAdmissionPending, "IDENTITY_RESET_EFFECT_REQUIRED"
		result.Effects = []NativeMemberAdmissionEffect{{Kind: NativeMemberAdmissionIdentityReset, Key: NativeMemberAdmissionKey{SiteID: member.SiteID, UserID: member.UserID}, SessionTimeout: 0, NullEndTime: true}}
		return result, ErrNativeMemberAdmissionPending
	}
	return result, nil
}
