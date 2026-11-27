package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeAdmissionTestText(value string) legacy.Text { return legacy.TextFromString(value) }

func nativeAdmissionTestSite(mode string) NativeMemberSiteAdmissionInput {
	return NativeMemberSiteAdmissionInput{
		SiteDataReady: true, RequestUserIDText: nativeAdmissionTestText("5"), CheckSiteValue: legacy.Text{}, IPUA: nativeAdmissionTestText("192.0.2.1|Desktop"),
		Site: &NativeMemberAdmissionSite{SiteID: 1000, ManagerLevel: nativeAdmissionTestText("01"), Version: nativeAdmissionTestText("|||||||" + mode), UAFilter: legacy.Text{}},
	}
}

func nativeAdmissionTestClass(root bool) NativeMemberClassAdmissionInput {
	input := NativeMemberClassAdmissionInput{SiteID: 1000, UserIDText: nativeAdmissionTestText("5"), ClassIDText: nativeAdmissionTestText("10"),
		IP: nativeAdmissionTestText("192.0.2.1"), PathInfo: nativeAdmissionTestText("/waplogout.html"), MemberDataReady: true, ClassDataReady: true,
		SitePasswordReady: true, SitePassword: legacy.Text{}, NeedPassword: legacy.Text{},
		Member: &NativeMemberAdmissionMember{SiteID: 1000, UserID: 5, ManagerLevel: nativeAdmissionTestText("02"), SessionTimeout: 7, Money: 20,
			EndTimeKnown: true, EndTime: legacy.CLRDateTimeValue{Ticks: 630000000000000000 + 2*864000000000}},
		Class: &NativeMemberAdmissionClass{SiteID: 1000, ClassID: 10, ChildID: 2, Password: legacy.Text{}, AllowUser: legacy.Text{}, NeedMoney: legacy.Text{}, AdminUsername: legacy.Text{}},
	}
	if root {
		input.ClassIDText, input.Class, input.ClassDataReady = nativeAdmissionTestText("0"), nil, false
	}
	return input
}

func nativeAdmissionTestKey(input NativeMemberClassAdmissionInput) NativeMemberAdmissionKey {
	classID, _ := legacy.ParseCLRInt64ZhCN(input.ClassIDText)
	return NativeMemberAdmissionKey{SiteID: input.SiteID, UserID: input.Member.UserID, ClassID: classID, UserIDText: slices.Clone(input.UserIDText), ClassIDText: slices.Clone(input.ClassIDText), IP: slices.Clone(input.IP)}
}

func nativeAdmissionTestPassword(input NativeMemberClassAdmissionInput, flags string) NativeMemberClassAdmissionInput {
	if input.Class != nil {
		input.Class.Password = nativeAdmissionTestText("Secret")
	}
	key := nativeAdmissionTestKey(input)
	input.PasswordVisit = &NativeMemberAdmissionEffectReceipt{Kind: NativeMemberAdmissionPasswordVisit, Key: key, Attempted: true, Confirmed: true}
	input.PasswordFlags = &NativeMemberAdmissionFlagsFact{Key: key, Confirmed: true, Value: nativeAdmissionTestText(flags)}
	return input
}

func nativeAdmissionTestClock() (legacy.CLRDateTimeValue, error) {
	return legacy.CLRDateTimeValue{Ticks: 630000000000000000}, nil
}

func TestNativeMemberAdmissionSiteStatusOrder(t *testing.T) {
	for _, name := range []string{"missing", "downgraded", "expired", "locked"} {
		t.Run(name, func(t *testing.T) {
			input := nativeAdmissionTestSite("1")
			input.RequestUserIDText = nativeAdmissionTestText("1000")
			input.Site.IsValid, input.Site.LockUser = -1, 1
			reason, contact := "SITE_EXPIRED", "infoclose"
			switch name {
			case "missing":
				input.Site, reason, contact = nil, "SITE_MISSING", "infodomainname"
			case "downgraded":
				input.Site.ManagerLevel, reason, contact = nativeAdmissionTestText("02"), "SITE_DOWNGRADED", "infodomainname"
			case "locked":
				input.Site.IsValid, reason, contact = 0, "SITE_LOCKED", "infolock"
			}
			r, err := (NativeMemberAdmissionPolicy{}).CheckSite(input)
			if err != nil || r.Outcome != NativeMemberAdmissionDenied || r.Reason != reason || r.ContactKind != contact || !r.ClearHostSID || len(r.Effects) != 1 || r.Effects[0].Kind != NativeMemberAdmissionSiteContact {
				t.Fatalf("decision=%+v error=%v", r, err)
			}
		})
	}
}

func TestNativeMemberAdmissionSiteBypassAndOwner(t *testing.T) {
	r, err := (NativeMemberAdmissionPolicy{}).CheckSite(NativeMemberSiteAdmissionInput{CheckSiteValue: nativeAdmissionTestText("o")})
	if err != nil || r.Outcome != NativeMemberAdmissionSkipped || r.ClearHostSID {
		t.Fatalf("c=o=%+v error=%v", r, err)
	}
	for _, c := range []string{"O", "o ", ""} {
		if r, err := (NativeMemberAdmissionPolicy{}).CheckSite(NativeMemberSiteAdmissionInput{CheckSiteValue: nativeAdmissionTestText(c)}); err == nil || r.Outcome != NativeMemberAdmissionPending {
			t.Fatal("unbound site was allowed by a nonexact bypass")
		}
	}
	input := nativeAdmissionTestSite("1")
	input.RequestUserIDText = nativeAdmissionTestText("1000")
	input.IPUA, input.Site.Version, input.Site.UAFilter = nil, nil, nil
	r, err = (NativeMemberAdmissionPolicy{}).CheckSite(input)
	if err != nil || r.Outcome != NativeMemberAdmissionContinue || r.Reason != "OWNER_TEXT_FILTER_EXEMPTION_ONLY" {
		t.Fatalf("owner=%+v error=%v", r, err)
	}
	input.RequestUserIDText = nativeAdmissionTestText("01000")
	if r, err := (NativeMemberAdmissionPolicy{}).CheckSite(input); err == nil || r.Outcome != NativeMemberAdmissionPending {
		t.Fatal("numeric owner equality replaced original text equality")
	}
}

func TestNativeMemberAdmissionSiteWhitelistModes(t *testing.T) {
	for _, scenario := range []struct{ mode, ua, ipRange, want string }{
		{"0", "Desktop", "", "CONTINUE"}, {"1", "UC", "", "CONTINUE"}, {"1", "Desktop", "", "DENIED"},
		{"2", "Desktop", "192.0.2.1-192.0.2.1", "CONTINUE"}, {"2", "UC", "192.0.2.2-192.0.2.3", "DENIED"},
		{"3", "UC", "broken", "CONTINUE"}, {"3", "Desktop", "192.0.2.1-192.0.2.1", "CONTINUE"}, {"3", "Desktop", "192.0.2.2-192.0.2.3", "DENIED"},
	} {
		input := nativeAdmissionTestSite(scenario.mode)
		input.IPUA = nativeAdmissionTestText("192.0.2.1|" + scenario.ua)
		var keys []string
		p := NativeMemberAdmissionPolicy{Rules: NativeMemberAdmissionRules{Setting: func(key string) (legacy.Text, error) {
			keys = append(keys, key)
			if key == "KL_Allow_IP" {
				return nativeAdmissionTestText(scenario.ipRange), nil
			}
			return legacy.Text{}, nil
		}}}
		r, err := p.CheckSite(input)
		if err != nil || string(r.Outcome) != scenario.want {
			t.Fatalf("mode=%s ua=%s decision=%+v error=%v", scenario.mode, scenario.ua, r, err)
		}
		if scenario.mode == "0" && len(keys) != 0 || scenario.mode == "3" && scenario.ua == "UC" && !slices.Equal(keys, []string{"KL_Allow_UA"}) {
			t.Fatalf("unexpected configuration read order: %v", keys)
		}
	}
}

func TestNativeMemberAdmissionSiteCustomFilter(t *testing.T) {
	input := nativeAdmissionTestSite("1")
	input.Site.UAFilter = nativeAdmissionTestText("Desk_top")
	p := NativeMemberAdmissionPolicy{Rules: NativeMemberAdmissionRules{Setting: func(string) (legacy.Text, error) { return legacy.Text{}, nil }}}
	r, err := p.CheckSite(input)
	if err != nil || r.Reason != "SITE_CUSTOM_FILTER_REJECTED" || r.FilterToken.String() != "Desk" || r.ReportedIPUA.String() != "192.0.2.1|desktop" || input.IPUA.String() != "192.0.2.1|Desktop" {
		t.Fatalf("decision=%+v error=%v", r, err)
	}
	input = nativeAdmissionTestSite("0")
	input.Site.UAFilter = nativeAdmissionTestText(" Desktop ")
	if r, err := p.CheckSite(input); err != nil || r.Outcome != NativeMemberAdmissionContinue {
		t.Fatal("custom token was trimmed for matching")
	}
	input.Site.UAFilter = nativeAdmissionTestText("1.2")
	if r, err := p.CheckSite(input); err != nil || r.Outcome != NativeMemberAdmissionDenied {
		t.Fatal("custom filter was incorrectly limited to UA")
	}
}

func TestNativeMemberAdmissionIPNumberAndRangeCatch(t *testing.T) {
	for value, want := range map[string]int64{"": 0, "abc": 0, "-1": 0, "192.0.2.1": 100200300400, "1234": 123, "12.0": 120000, "192.0.2.1.5.6.7": 0} {
		if got := NativeMemberAdmissionIPNumber(nativeAdmissionTestText(value)); got != want {
			t.Fatalf("%q number=%d want=%d", value, got, want)
		}
	}
	for _, scenario := range []struct {
		ip, config string
		allow      bool
	}{
		{"abc", "0-0", true}, {"192.0.2.1", "broken|192.0.2.1-192.0.2.1", false},
		{"192.0.2.1", "192.0.2.4|192.0.2.1-192.0.2.1", true},
	} {
		p := NativeMemberAdmissionPolicy{Rules: NativeMemberAdmissionRules{Setting: func(string) (legacy.Text, error) { return nativeAdmissionTestText(scenario.config), nil }}}
		if got, err := p.allowIP(nativeAdmissionTestText(scenario.ip)); err != nil || got != scenario.allow {
			t.Fatalf("ip=%s config=%s allow=%v error=%v", scenario.ip, scenario.config, got, err)
		}
	}
	if allow, err := (NativeMemberAdmissionPolicy{}).allowIP(nil); err != nil || !allow {
		t.Fatal("nil IP required an unreached configuration dependency")
	}
}

func TestNativeMemberAdmissionCulturePendingIsNotCaughtAsAllow(t *testing.T) {
	input := nativeAdmissionTestSite("1")
	input.IPUA = nativeAdmissionTestText("1|\u624b\u673a")
	p := NativeMemberAdmissionPolicy{Rules: NativeMemberAdmissionRules{Setting: func(string) (legacy.Text, error) { return legacy.Text{}, nil }}}
	if r, err := p.CheckSite(input); !errors.Is(err, ErrNativeMemberAdmissionPending) || r.Outcome != NativeMemberAdmissionPending {
		t.Fatal("unbound Unicode lower was swallowed as a real CLR exception")
	}
	p.Rules.Lower = func(legacy.Text) (legacy.Text, error) { return nil, errors.New("actual lower failure") }
	if r, err := p.CheckSite(input); err != nil || r.Outcome != NativeMemberAdmissionContinue {
		t.Fatal("source UA lower catch was not preserved")
	}
	p.Rules.Lower = func(legacy.Text) (legacy.Text, error) { return nil, nil }
	if r, err := p.CheckSite(input); err == nil || r.Outcome != NativeMemberAdmissionPending {
		t.Fatal("missing lower output granted access")
	}
	if allow, err := (NativeMemberAdmissionPolicy{}).allowUA(nil); err != nil || !allow {
		t.Fatal("nil UA touched unavailable callbacks")
	}
}

func TestNativeMemberAdmissionRootAndMissingClass(t *testing.T) {
	input := nativeAdmissionTestClass(true)
	input.SiteRight = 1
	r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input)
	if err != nil || r.Outcome != NativeMemberAdmissionContinue || r.EffectiveClassID != 0 || len(r.Effects) != 0 {
		t.Fatalf("root=%+v error=%v", r, err)
	}
	for _, path := range []string{"/waplogout.html", "/album/view.html", "/rizhi/view.html", "/ALBUM/view.html"} {
		input = nativeAdmissionTestClass(false)
		input.Class, input.PathInfo = nil, nativeAdmissionTestText(path)
		r, err = (NativeMemberAdmissionPolicy{}).CheckClass(input)
		want := NativeMemberAdmissionDenied
		if strings.Contains(path, "album") || strings.Contains(path, "rizhi") {
			want = NativeMemberAdmissionContinue
		}
		if err != nil || r.Outcome != want || want == NativeMemberAdmissionContinue && r.EffectiveClassID != 0 {
			t.Fatalf("path=%s decision=%+v error=%v", path, r, err)
		}
	}
}

func TestNativeMemberAdmissionRootSitePasswordAndOverride(t *testing.T) {
	for _, root := range []bool{true, false} {
		input := nativeAdmissionTestClass(root)
		input.SitePassword = nativeAdmissionTestText("SiteSecret")
		r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input)
		if !errors.Is(err, ErrNativeMemberAdmissionPending) || len(r.Effects) != 1 || r.Effects[0].Kind != NativeMemberAdmissionPasswordVisit {
			t.Fatalf("root=%v decision=%+v error=%v", root, r, err)
		}
		input = nativeAdmissionTestPassword(input, "")
		input.NeedPassword = nativeAdmissionTestText("sitesecret")
		r, err = (NativeMemberAdmissionPolicy{}).CheckClass(input)
		if !errors.Is(err, ErrNativeMemberAdmissionPending) || r.Effects[0].Kind != NativeMemberAdmissionPasswordAppend {
			t.Fatal("global password did not replace the ordinary class password")
		}
	}
	input := nativeAdmissionTestClass(true)
	input.SitePasswordReady = false
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err == nil || r.Outcome != NativeMemberAdmissionPending {
		t.Fatal("unknown global site password was assumed empty")
	}
	var keys []string
	p := NativeMemberAdmissionPolicy{Rules: NativeMemberAdmissionRules{Setting: func(key string) (legacy.Text, error) { keys = append(keys, key); return legacy.Text{}, nil }}}
	if r, err := p.CheckClass(input); err != nil || r.Outcome != NativeMemberAdmissionContinue || !slices.Equal(keys, []string{"KL_Site_NeedPassWord"}) {
		t.Fatalf("decision=%+v error=%v keys=%v", r, err, keys)
	}
}

func TestNativeMemberAdmissionRoleBeforePassword(t *testing.T) {
	input := nativeAdmissionTestClass(false)
	input.SiteRight, input.Class.Password = 1, nativeAdmissionTestText("secret")
	r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input)
	if !errors.Is(err, ErrNativeMemberAdmissionPending) || r.Effects[0].Kind != NativeMemberAdmissionRoleLookup {
		t.Fatal("password Visit planned before unresolved role admission")
	}
	input.Role = &NativeMemberAdmissionRoleFact{Key: nativeAdmissionTestKey(input), Confirmed: true}
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err != nil || r.Outcome != NativeMemberAdmissionDenied || len(r.Effects) != 0 {
		t.Fatal("known role denial performed password effects")
	}
	input.Role.Allow = true
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); !errors.Is(err, ErrNativeMemberAdmissionPending) || r.Effects[0].Kind != NativeMemberAdmissionPasswordVisit {
		t.Fatal("confirmed role did not reach the password Visit")
	}
	input.Role.Key.UserID = 99
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err == nil || r.Outcome != NativeMemberAdmissionPending {
		t.Fatal("foreign role proof was reused")
	}
}

func TestNativeMemberAdmissionPasswordStagesAndCache(t *testing.T) {
	input := nativeAdmissionTestClass(false)
	input.Class.Password = nativeAdmissionTestText("Secret")
	r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input)
	if !errors.Is(err, ErrNativeMemberAdmissionPending) || r.Effects[0].Kind != NativeMemberAdmissionPasswordVisit {
		t.Fatal("password effect order did not start with Visit")
	}
	input = nativeAdmissionTestPassword(input, "")
	input.PasswordFlags = nil
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); !errors.Is(err, ErrNativeMemberAdmissionPending) || !r.RetryForbidden || r.Effects[0].Kind != NativeMemberAdmissionPasswordFlags {
		t.Fatal("flags read was skipped after Visit")
	}
	for _, scenario := range []struct {
		password, flags string
		want            NativeMemberAdmissionOutcome
	}{
		{"", "", NativeMemberAdmissionPasswordRequired}, {"wrong", "", NativeMemberAdmissionPasswordRejected},
		{"wrong", "CPASS0,", NativeMemberAdmissionContinue}, {"", "CPASS100,", NativeMemberAdmissionContinue},
	} {
		input = nativeAdmissionTestPassword(nativeAdmissionTestClass(false), scenario.flags)
		input.NeedPassword = nativeAdmissionTestText(scenario.password)
		r, err = (NativeMemberAdmissionPolicy{}).CheckClass(input)
		if err != nil || r.Outcome != scenario.want || !r.RetryForbidden {
			t.Fatalf("decision=%+v error=%v", r, err)
		}
	}
	input = nativeAdmissionTestPassword(nativeAdmissionTestClass(false), "CPASS0,")
	input.NeedPassword = nativeAdmissionTestText("sEcReT")
	r, err = (NativeMemberAdmissionPolicy{}).CheckClass(input)
	if !errors.Is(err, ErrNativeMemberAdmissionPending) || r.Effects[0].Kind != NativeMemberAdmissionPasswordAppend || r.Effects[0].Marker.String() != "CPASS10," {
		t.Fatal("matching password skipped its original append just because cache already passed")
	}
	effect := r.Effects[0]
	input.PasswordAppend = &NativeMemberAdmissionEffectReceipt{Kind: effect.Kind, Key: effect.Key, Attempted: true, Confirmed: true, Before: effect.Before, After: append(slices.Clone(effect.Before), effect.Marker...)}
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err != nil || r.Outcome != NativeMemberAdmissionContinue {
		t.Fatalf("confirmed append=%+v error=%v", r, err)
	}
	input.PasswordAppend.Confirmed = false
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err == nil || r.Outcome != NativeMemberAdmissionPending || !r.RetryForbidden {
		t.Fatal("unconfirmed append granted or invited whole-flow retry")
	}
}

func TestNativeMemberAdmissionManagerLoginAndMoney(t *testing.T) {
	for _, scenario := range []struct {
		user, level, admins, need string
		money                     int64
		want                      NativeMemberAdmissionOutcome
	}{
		{"0", "01", "", "1", 0, NativeMemberAdmissionLoginRequired},
		{"5", "00", "", "100", 0, NativeMemberAdmissionContinue}, {"5", "01", "", "100", 0, NativeMemberAdmissionContinue},
		{"5", "03", "", "100", 0, NativeMemberAdmissionDenied}, {"5", "02", "5|9", "100", 0, NativeMemberAdmissionContinue},
		{"5", "02", "15|9", "100", 0, NativeMemberAdmissionDenied}, {"5", "02", "", "20", 20, NativeMemberAdmissionContinue},
		{"5", "02", "", "bad", 0, NativeMemberAdmissionContinue}, {"5", "02", "", "-1", 0, NativeMemberAdmissionContinue},
	} {
		input := nativeAdmissionTestClass(false)
		input.UserIDText = nativeAdmissionTestText(scenario.user)
		input.Member.UserID, _ = legacy.ParseCLRInt64ZhCN(input.UserIDText)
		input.Member.ManagerLevel, input.Member.Money = nativeAdmissionTestText(scenario.level), scenario.money
		input.Class.AdminUsername, input.Class.NeedMoney = nativeAdmissionTestText(scenario.admins), nativeAdmissionTestText(scenario.need)
		r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input)
		if err != nil || r.Outcome != scenario.want {
			t.Fatalf("scenario=%+v decision=%+v error=%v", scenario, r, err)
		}
	}
}

func TestNativeMemberAdmissionAllowUserAndVIP(t *testing.T) {
	p := NativeMemberAdmissionPolicy{Rules: NativeMemberAdmissionRules{Now: nativeAdmissionTestClock}}
	for _, allow := range []string{"7", "15"} {
		input := nativeAdmissionTestClass(false)
		input.Class.AllowUser = nativeAdmissionTestText(allow)
		r, err := p.CheckClass(input)
		if err != nil || r.Outcome != NativeMemberAdmissionContinue || !r.MembershipChecked || r.MembershipDays != 2 {
			t.Fatalf("allow=%s decision=%+v error=%v", allow, r, err)
		}
	}
	input := nativeAdmissionTestClass(false)
	input.Class.AllowUser = nativeAdmissionTestText("8")
	r, err := p.CheckClass(input)
	if err != nil || r.Outcome != NativeMemberAdmissionDenied || r.Reason != "CLASS_IDENTITY_NOT_ALLOWED" || len(r.Effects) != 1 || !r.Effects[0].MayResetIdentity {
		t.Fatal("identity mismatch was admitted or its display mutation boundary disappeared")
	}
	input.Class.AllowUser = nativeAdmissionTestText("7")
	input.Member.EndTime = legacy.CLRDateTimeValue{Ticks: 630000000000000000 + 864000000000/2 - 1}
	if r, err := p.CheckClass(input); err != nil || r.Outcome != NativeMemberAdmissionDenied || r.Reason != "CLASS_IDENTITY_EXPIRED" || r.MembershipDays != 0 {
		t.Fatalf("rounded expiry=%+v error=%v", r, err)
	}
	input.Member.EndTime = legacy.CLRDateTimeValue{}
	if r, err := p.CheckClass(input); err != nil || r.Outcome != NativeMemberAdmissionContinue || r.MembershipDays < 1 {
		t.Fatal("MinValue unlimited identity was treated as expired")
	}
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err == nil || r.Outcome != NativeMemberAdmissionPending {
		t.Fatal("unbound business clock was guessed in numeric VIP calculation")
	}
}

func TestNativeMemberAdmissionIdentityExpiryDisplayPlan(t *testing.T) {
	member := *nativeAdmissionTestClass(false).Member
	member.EndTime = legacy.CLRDateTimeValue{Ticks: 630000000000000000 - 864000000000}
	p := NativeMemberAdmissionPolicy{Rules: NativeMemberAdmissionRules{Now: nativeAdmissionTestClock}}
	r, err := p.PlanIdentityExpiryText(member)
	if !errors.Is(err, ErrNativeMemberAdmissionPending) || r.MembershipDays != -1 || r.Effects[0].Kind != NativeMemberAdmissionIdentityReset || !r.Effects[0].NullEndTime || r.Effects[0].SessionTimeout != 0 {
		t.Fatalf("reset plan=%+v error=%v", r, err)
	}
	member.EndTime = legacy.CLRDateTimeValue{}
	if r, err := (NativeMemberAdmissionPolicy{}).PlanIdentityExpiryText(member); err != nil || r.Outcome != NativeMemberAdmissionContinue || len(r.Effects) != 0 {
		t.Fatal("display MinValue shortcut unnecessarily read a clock or planned a write")
	}
	member.SiteID = member.UserID
	member.EndTime = legacy.CLRDateTimeValue{Ticks: 630000000000000000 - 864000000000}
	if r, err := (NativeMemberAdmissionPolicy{}).PlanIdentityExpiryText(member); err != nil || r.Reason != "IDENTITY_UNLIMITED" {
		t.Fatal("owner display is not unlimited")
	}
}

func TestNativeMemberAdmissionInputAndReceiptScope(t *testing.T) {
	input := nativeAdmissionTestClass(false)
	input.Member.SiteID = 999
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err == nil || r.Outcome != NativeMemberAdmissionPending {
		t.Fatal("cross-site member input granted admission")
	}
	input = nativeAdmissionTestPassword(nativeAdmissionTestClass(false), "CPASS0,")
	input.PasswordFlags.Key.IP = nativeAdmissionTestText("different")
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err == nil || r.Outcome != NativeMemberAdmissionPending {
		t.Fatal("another IP's password flag proof granted admission")
	}
	input = nativeAdmissionTestPassword(nativeAdmissionTestClass(false), "CPASS0,")
	input.PasswordVisit.Confirmed = false
	if r, err := (NativeMemberAdmissionPolicy{}).CheckClass(input); err == nil || r.Outcome != NativeMemberAdmissionPending || !r.RetryForbidden {
		t.Fatal("partial Visit was silently retried or granted")
	}
}
