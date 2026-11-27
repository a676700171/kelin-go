package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeMemberPageSource = errors.New("native member page source dependencies unavailable")
var ErrNativeMemberPagePending = errors.New("native member page branch requires an unbound operation")

type NativeMemberProfileReader interface {
	GetUserInfo(context.Context, int64, int64, time.Time) (*auth.UserInfo, error)
}

type NativeMemberClassReader interface {
	GetClassInfo(context.Context, int64, int64) (*auth.ClassInfo, error)
}

type NativeMemberAdminDomainReader interface {
	GetWAPAdminDomain(context.Context, int64) (*auth.WAPAdminDomainModel, error)
}

// Every source uses the same selected data set. No old Page/HTML response or
// decoded user ID is used as authorization, and formatting never writes SQL.
type NativeMemberPages struct {
	Requests                   NativeMemberRequestResolver
	Profiles                   NativeMemberProfileReader
	Classes                    NativeMemberClassReader
	Domains                    NativeMemberAdminDomainReader
	Templates                  NativeMemberLayoutTemplates
	Settings                   *legacy.AppSettings
	Matching                   auth.WAPCultureSteps
	Stylesheets                []string
	Styles                     NativeHomepageStyleReader
	Chrome                     NativeMemberChromeReader
	Sidebar                    *NativeMemberSidebarSource
	Prelude                    *NativeMemberPreludeExecutor
	Application                *auth.WAPApplicationState
	PublicAccountRoutesEnabled bool
	Nonce                      func() (int, error)
}

type NativeMemberPageSourceError struct {
	Stage         string
	Decision      *auth.NativeMemberAdmissionDecision
	Cause         error
	CommonEffects *NativeMemberCommonResult
}

func (e *NativeMemberPageSourceError) Error() string {
	return "native member page source failed at " + e.Stage
}
func (e *NativeMemberPageSourceError) Unwrap() error { return e.Cause }

var _ NativeMemberProfileReader = repository.Users{}
var _ NativeMemberClassReader = repository.Users{}
var _ NativeMemberAdminDomainReader = repository.Users{}
var _ NativeMemberLayoutTemplates = repository.Users{}
var _ NativeMemberLoginPageSource = NativeMemberPages{}
var _ NativeMyFilePageSource = NativeMemberPages{}
var _ NativeLogoutPageSource = NativeMemberPages{}

type nativeMemberResolvedPage struct {
	envelope             NativeMemberRequestEnvelope
	user                 *auth.UserInfo
	display              auth.NativeMemberDisplay
	filter               legacy.NativeMemberInputFilter
	context              frontend.PageContext
	style                NativeHomepageStylePlan
	chrome               NativeMemberChromePlan
	access               NativeMemberLoginAccess
	message, ip          string
	myUA                 legacy.Text
	layout               *frontend.NativePageLayout
	cookies              []string
	class                *auth.ClassInfo
	guid, nickname, city legacy.Text
	effects              NativeMemberCommonResult
	sourceNonce          string
}

func (s NativeMemberPages) setting(key string) (legacy.Text, error) {
	return s.Settings.GetAppString(legacy.TextFromString(key))
}

func nativeMemberPageSourceFailure(stage string, cause error, decision *auth.NativeMemberAdmissionDecision) error {
	if errors.Is(cause, auth.ErrNativeMemberAdmissionPending) {
		cause = errors.Join(ErrNativeMemberPagePending, cause)
	}
	return &NativeMemberPageSourceError{Stage: stage, Cause: cause, Decision: decision}
}

func nativeMemberPageEffectsFailure(stage string, cause error, effects NativeMemberCommonResult) error {
	copy := effects
	copy.MoneyName = slices.Clone(effects.MoneyName)
	copy.Receipts = slices.Clone(effects.Receipts)
	copy.Diagnostics = slices.Clone(effects.Diagnostics)
	return &NativeMemberPageSourceError{Stage: stage, Cause: cause, CommonEffects: &copy}
}

func nativeMemberPageClearSID(host string) (string, error) {
	name, err := nativeMemberSIDCookieName(host)
	if err != nil {
		return "", err
	}
	return (legacy.SIDCookie{Name: name}).Header(), nil
}

// Stored administrator notices are display data, not templates or executable
// HTML. Preserve their text and line breaks under the frontend's escaping.
func nativeMemberNoticeText(value string) string {
	z := html.NewTokenizer(strings.NewReader(value))
	var result strings.Builder
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		token := z.Token()
		if kind == html.TextToken {
			result.WriteString(token.Data)
		}
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			if token.Data == "br" || token.Data == "p" || token.Data == "div" {
				result.WriteByte('\n')
			}
		}
	}
	return strings.TrimSpace(result.String())
}

func (s NativeMemberPages) siteDenial(ctx context.Context, decision auth.NativeMemberAdmissionDecision, site *auth.SiteInfo, ipUA string) (string, error) {
	message := ""
	switch decision.Reason {
	case "SITE_DOWNGRADED":
		message = "\u7f51\u7ad9\u672a\u5f00\u901a\u6216\u6743\u9650\u5df2\u964d\u7ea7\uff0c\u8bf7\u8054\u7cfb\u7ba1\u7406\u5458\u3002"
	case "SITE_EXPIRED":
		message = "\u7f51\u7ad9\u5df2\u8fc7\u671f\uff0c\u8bf7\u8054\u7cfb\u7ba1\u7406\u5458\u3002"
	case "SITE_LOCKED":
		message = "\u7f51\u7ad9\u5df2\u88ab\u9501\u5b9a\uff0c\u8bf7\u8054\u7cfb\u7ba1\u7406\u5458\u3002"
	case "SITE_MISSING":
		message = "\u7f51\u7ad9\u672a\u5f00\u901a\uff0c\u8bf7\u8054\u7cfb\u7ba1\u7406\u5458\u3002"
	case "SITE_UA_REJECTED", "SITE_IP_REJECTED", "SITE_UA_IP_REJECTED":
		message = "\u6b64\u7f51\u7ad9\u53ea\u5141\u8bb8\u624b\u673a\u8bbf\u95ee\u3002\n" + ipUA
	case "SITE_CUSTOM_FILTER_REJECTED":
		message = "\u6b64\u7f51\u7ad9\u8bbe\u7f6e\u4e86\u624b\u673a\u578b\u53f7\u6216IP\u8fc7\u6ee4\uff1a" + decision.FilterToken.String() + "\n" + decision.ReportedIPUA.String()
	default:
		return "", ErrNativeMemberPageSource
	}
	if decision.ContactKind != "" {
		if nativeMemberLoginMissing(s.Domains) {
			return "", ErrNativeMemberPageSource
		}
		info, err := auth.GetWAPAdminSuperInfo(legacy.TextFromString(decision.ContactKind), func(id int64) (*auth.WAPAdminDomainModel, error) {
			return s.Domains.GetWAPAdminDomain(ctx, id)
		})
		if err != nil {
			return "", err
		}
		return message + "\n" + nativeMemberNoticeText(info.String()), nil
	}
	return message + "\nTEL:" + site.Mobile + "\nEmail:" + site.Email, nil
}

func (s NativeMemberPages) resolve(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession, layoutOutcome NativeMemberLayoutOutcome) (page nativeMemberResolvedPage, err error) {
	defer func() {
		if err == nil || len(page.effects.Receipts) == 0 {
			return
		}
		var source *NativeMemberPageSourceError
		if errors.As(err, &source) {
			if source.CommonEffects != nil {
				return
			}
			copy := *source
			failure := nativeMemberPageEffectsFailure(source.Stage, source.Cause, page.effects).(*NativeMemberPageSourceError)
			copy.CommonEffects = failure.CommonEffects
			err = &copy
		} else {
			err = nativeMemberPageEffectsFailure("post-common page", err, page.effects)
		}
	}()
	defer func() {
		if err != nil || page.context.SiteID == "" {
			return
		}
		member := page.access == NativeMemberLoginAllowed && page.user != nil
		navigation, navigationErr := PlanNativeMemberNavigation(page.context, member)
		if navigationErr != nil {
			err = nativeMemberPageSourceFailure("account navigation", navigationErr, nil)
			return
		}
		if s.PublicAccountRoutesEnabled {
			navigation, navigationErr = nativeMemberActivatePublicRegistration(page.context, navigation, nativeMemberPublicRegistrationURL(page.context.SiteID))
			if navigationErr != nil {
				err = nativeMemberPageSourceFailure("public registration navigation", navigationErr, nil)
				return
			}
		}
		page.context.Navigation = navigation
		if s.Sidebar != nil {
			sidebar, sidebarErr := s.Sidebar.ReadNativeMemberSidebar(ctx, page)
			if sidebarErr != nil {
				err = nativeMemberPageSourceFailure("member sidebar", sidebarErr, nil)
				return
			}
			page.context.Header = frontend.CloneNativeHeaderPresentation(page.context.Header)
			if page.context.Header != nil {
				page.context.Header.Member = sidebar
			}
		}
		page.context = frontend.ClonePageContext(page.context)
	}()
	if ctx == nil || r == nil || r.URL == nil || session == nil || s.Settings == nil ||
		s.Matching.IndexOf == nil || s.Matching.StartsWith == nil {
		return page, nativeMemberPageSourceFailure("dependencies", ErrNativeMemberPageSource, nil)
	}
	if err := ctx.Err(); err != nil {
		return page, err
	}
	closed, err := s.setting("KL_CloseWeb_Tip")
	if err != nil {
		return page, err
	}
	if len(closed) != 0 {
		return page, nativeMemberPageSourceFailure("global closed-site response", ErrNativeMemberPagePending, nil)
	}
	klIn, err := s.setting("KL_In")
	if err != nil {
		return page, err
	}
	filterAll, err := s.setting("KL_Filter_All")
	if err != nil {
		return page, err
	}
	requests := s.Requests
	requests.BootstrapFilter = legacy.NativeMemberInputFilter{KLIn: klIn.String(), KLFilterAll: filterAll.String()}
	page.envelope, err = requests.Resolve(ctx, r, values)
	if err != nil {
		return page, nativeMemberPageSourceFailure("request envelope", err, nil)
	}
	page.cookies = slices.Clone(page.envelope.SetCookies)
	if s.Nonce != nil {
		nonce, nonceErr := s.Nonce()
		if nonceErr != nil {
			return page, nativeMemberPageSourceFailure("page nonce", nonceErr, nil)
		}
		if nonce < 5000 || nonce >= 99999 {
			return page, nativeMemberPageSourceFailure("page nonce", ErrNativeMemberPageSource, nil)
		}
		page.sourceNonce = strconv.Itoa(nonce)
	}
	site := page.envelope.Site
	fields := page.envelope.SIDFields
	page.display, err = auth.ResolveNativeMemberDisplay(auth.NativeMemberDisplayInput{Site: site, Ver: fields.Ver, Lang: fields.Lang, Width: fields.Width, UA: legacy.TextFromString(r.UserAgent())},
		auth.NativeMemberDisplayPolicy{Config: s.setting, IndexOf: s.Matching.IndexOf})
	if err != nil {
		return page, nativeMemberPageSourceFailure("display defaults", err, nil)
	}
	// Keep the original multilingual configuration for the MyFile presenter,
	// which selects MoneyName exactly once using the resolved language.
	if site.MaxPerPageDefault < 1 {
		site.MaxPerPageDefault = 1
	}
	page.ip, err = (NativeMemberClientIPSource{Settings: s.Settings}).Resolve(ctx, r)
	if err != nil || page.ip == "" || strings.ContainsAny(page.ip, "\r\n\x00") {
		if err == nil {
			err = ErrNativeMemberPageSource
		}
		return page, nativeMemberPageSourceFailure("client IP", err, nil)
	}
	page.access, page.myUA = NativeMemberLoginAllowed, slices.Clone(fields.MyUA)
	page.context = frontend.PageContext{SiteID: page.envelope.SiteSelection.SiteText.String(), ClassID: page.envelope.ClassID.String(),
		SiteName: site.SiteName, Lang: page.display.Lang.String(), Stylesheets: slices.Clone(s.Stylesheets)}
	policy := auth.NativeMemberAdmissionPolicy{Rules: auth.NativeMemberAdmissionRules{Setting: s.setting, Lower: legacy.CLRLowerZhCN, IndexOf: s.Matching.IndexOf,
		Now: func() (legacy.CLRDateTimeValue, error) {
			return legacy.CLRBusinessDateTime(page.envelope.RequestTime.In(legacy.Shanghai()), 0)
		}}}
	c, err := legacy.NativeMemberRequestValue(values, "c", requests.BootstrapFilter)
	if err != nil {
		return page, err
	}
	ipUA := page.ip + "|" + r.UserAgent()
	decision, err := policy.CheckSite(auth.NativeMemberSiteAdmissionInput{SiteDataReady: true, CheckSiteValue: c, RequestUserIDText: fields.UserID, IPUA: legacy.TextFromString(ipUA),
		Site: &auth.NativeMemberAdmissionSite{SiteID: site.SiteID, IsValid: site.IsValid, LockUser: site.LockUser, SiteRight: site.SiteRight,
			ManagerLevel: legacy.TextFromString(site.ManagerLevel), Version: legacy.TextFromString(site.Version), UAFilter: legacy.TextFromString(site.UAFilter),
			Mobile: legacy.TextFromString(site.Mobile), Email: legacy.TextFromString(site.Email)}})
	if err != nil {
		return page, nativeMemberPageSourceFailure("site admission", err, &decision)
	}
	page.filter = requests.BootstrapFilter
	if decision.Outcome == auth.NativeMemberAdmissionDenied {
		page.access = NativeMemberLoginDenied
		page.message, err = s.siteDenial(ctx, decision, site, ipUA)
		if err != nil {
			return page, nativeMemberPageSourceFailure("site notice", err, &decision)
		}
		if decision.ClearHostSID {
			cookie, err := nativeMemberPageClearSID(r.Host)
			if err != nil {
				return page, nativeMemberPageSourceFailure("site SID cookie", err, &decision)
			}
			page.cookies = append(page.cookies, cookie)
		}
		return page, nil
	}
	if decision.Outcome != auth.NativeMemberAdmissionContinue && decision.Outcome != auth.NativeMemberAdmissionSkipped {
		return page, nativeMemberPageSourceFailure("site admission operation", ErrNativeMemberPagePending, &decision)
	}
	redirect, err := s.setting("KL_Open_Redirect")
	if err != nil {
		return page, err
	}
	if redirect.String() == "1" && (page.display.Ver.String() == "3" || page.display.Ver.String() == "4") {
		index := int32(20)
		if page.display.Ver.String() == "4" {
			index = 21
		}
		if strings.HasPrefix(legacy.WAPSiteDefault(legacy.TextFromString(site.Version), index).String(), "http") {
			return page, nativeMemberPageSourceFailure("configured external redirect", ErrNativeMemberPagePending, nil)
		}
	}
	incomingGUID := legacy.Text{}
	if cookie, cookieErr := r.Cookie("GUID"); cookieErr == nil {
		incomingGUID = legacy.TextFromString(cookie.Value)
	} else if !errors.Is(cookieErr, http.ErrNoCookie) {
		return page, nativeMemberPageSourceFailure("GUID cookie", cookieErr, nil)
	}
	guid, err := PlanNativeMemberGUID(incomingGUID, page.envelope.RequestTime)
	if err != nil {
		return page, nativeMemberPageSourceFailure("GUID", err, nil)
	}
	page.guid = guid.Value
	if guid.Cookie != "" {
		page.cookies = append(page.cookies, guid.Cookie)
	}
	guestName := "\u6e38\u5ba2"
	if page.display.Lang.String() == "1" {
		guestName = "\u904a\u5ba2"
	}
	if page.display.Lang.String() == "2" {
		guestName = "Anonymous"
	}
	page.nickname = append(legacy.TextFromString(guestName), page.guid[max(0, len(page.guid)-5):]...)
	identity := page.envelope.Identity
	if identity.Outcome != auth.NativeMemberIdentityAnonymous && identity.Outcome != auth.NativeMemberIdentityConfirmed {
		page.access, page.message = NativeMemberLoginDenied, "\u4f1a\u5458\u4f1a\u8bdd\u65e0\u6548\uff0c\u8bf7\u91cd\u65b0\u767b\u5f55\u3002"
		if identity.Outcome == auth.NativeMemberIdentityLocked {
			page.message = "\u4f1a\u5458\u5df2\u88ab\u9501\u5b9a\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u3002"
		}
		cookie, err := nativeMemberPageClearSID(r.Host)
		if err != nil {
			return page, nativeMemberPageSourceFailure("member SID cookie", err, nil)
		}
		page.cookies = append(page.cookies, cookie)
		return page, nil
	}
	if s.Styles != nil {
		page.style, err = (NativeHomepageService{Style: s.Styles}).style(ctx, page)
		if err != nil {
			return page, nativeMemberPageSourceFailure("selected stylesheet definition", err, nil)
		}
		page.context.Stylesheets = append(page.context.Stylesheets, page.style.Stylesheets...)
		page.context.InlineCSS = slices.Clone(page.style.InlineCSS)
	}
	member := auth.NativeMemberAdmissionMember{SiteID: site.SiteID, ManagerLevel: legacy.TextFromString("02")}
	userText := legacy.TextFromString("0")
	if identity.Member != nil {
		if nativeMemberLoginMissing(s.Profiles) {
			return page, nativeMemberPageSourceFailure("profile reader", ErrNativeMemberPageSource, nil)
		}
		principal := identity.Member.Record()
		user, readErr := s.Profiles.GetUserInfo(ctx, principal.UserID, site.SiteID, page.envelope.RequestTime)
		if readErr != nil {
			return page, nativeMemberPageSourceFailure("profile read", readErr, nil)
		}
		if user == nil || user.SiteID != principal.SiteID || user.UserID != principal.UserID || user.LockUser == 1 ||
			user.Password != principal.Password.String() || user.ManagerLevel != principal.ManagerLevel.String() || user.SIDTimeOut != principal.SIDTimeOut.String() {
			return page, nativeMemberPageSourceFailure("profile identity changed", ErrNativeMemberPageSource, nil)
		}
		copy := *user
		page.user = &copy
		page.nickname = legacy.TextFromString(user.Nickname)
		userText = identity.Member.PasswordIdentity().UserIDText
		member.UserID, member.SessionTimeout, member.Money, member.ManagerLevel = user.UserID, user.SessionTimeout, user.Money, legacy.TextFromString(user.ManagerLevel)
		member.EndTime, err = legacy.CLRBusinessDateTime(user.EndTime, 0)
		if err != nil {
			return page, err
		}
		member.EndTimeKnown = true
		if page.myUA.String() == "0" {
			page.myUA = legacy.TextFromString(user.MailServerUserName)
		}
	}
	phaseRoles, err := auth.ResolveNativeMemberInputRoles(auth.NativeMemberInputRoleInput{UserID: userText, URLPath: legacy.TextFromString(r.URL.Path),
		Member: &auth.NativeMemberInputRoleMember{ManagerLevel: member.ManagerLevel}, Class: &auth.NativeMemberInputRoleClass{AdminUsername: legacy.Text{}}},
		auth.NativeMemberInputRoleMatching{IndexOf: s.Matching.IndexOf, StartsWith: s.Matching.StartsWith})
	if err != nil {
		return page, nativeMemberPageSourceFailure("medal phase permissions", err, nil)
	}
	// FindID is the user's read-only lookup; retain actual identity and shell
	// reads without invoking automatic account/medal writes on this one path.
	if page.user != nil && r.URL.Path != frontend.FindIDPath {
		phaseFilter := legacy.NativeMemberInputFilter{KLIn: klIn.String(), KLFilterAll: filterAll.String(), HasSite: true, SiteList: site.SiteList, SiteFilter: site.CharFilter, Manager04: phaseRoles.Manager04, Manager01: phaseRoles.Manager01}
		page.effects, err = s.Prelude.ExecuteAutoMedals(ctx, NativeMemberMedalFrame{SiteID: site.SiteID, UserID: page.user.UserID, Money: page.user.Money, Expr: page.user.Expr,
			MoneyName: legacy.TextFromString(page.user.MoneyName), Version: legacy.TextFromString(site.Version), PhaseFilter: phaseFilter})
		// The source updates the local value before each independently committed
		// write, including the value retained when a later medal command fails.
		page.user.MoneyName = page.effects.MoneyName.String()
		if err != nil {
			return page, nativeMemberPageEffectsFailure("automatic medals", err, page.effects)
		}
	}
	if valid, err := legacy.CLRIsNotChineseZhCN(page.myUA); err != nil {
		return page, err
	} else if !valid || len(page.myUA) == 0 {
		page.myUA = legacy.TextFromString("0")
	}
	classID, err := legacy.ParseCLRInt64ZhCN(page.envelope.ClassID)
	if err != nil {
		return page, err
	}
	var class *auth.ClassInfo
	if page.envelope.ClassID.String() != "0" {
		if nativeMemberLoginMissing(s.Classes) {
			return page, nativeMemberPageSourceFailure("class reader", ErrNativeMemberPageSource, nil)
		}
		class, err = s.Classes.GetClassInfo(ctx, site.SiteID, classID)
		if err != nil {
			return page, nativeMemberPageSourceFailure("class read", err, nil)
		}
		if class != nil && (class.UserID != site.SiteID || class.ClassID != classID) {
			return page, ErrNativeMemberPageSource
		}
		if class == nil {
			path := legacy.TextFromString(r.URL.Path)
			rizhi, e1 := s.Matching.IndexOf(path, legacy.TextFromString("rizhi"))
			album, e2 := s.Matching.IndexOf(path, legacy.TextFromString("album"))
			if e1 != nil || e2 != nil {
				return page, nativeMemberPageSourceFailure("missing class path", errors.Join(e1, e2), nil)
			}
			if rizhi < 0 && album < 0 {
				page.access, page.message = NativeMemberLoginDenied, "\u672c\u7ad9\u4e0d\u5b58\u5728\u6b64\u680f\u76ee\u3002"
				page.user = nil
				return page, nil
			}
			classID = 0
			page.envelope.ClassID = legacy.TextFromString("0")
			page.context.ClassID = "0"
		}
	}
	page.class = class
	roleClass := &auth.NativeMemberInputRoleClass{AdminUsername: legacy.Text{}}
	var classInput *auth.NativeMemberAdmissionClass
	if class != nil {
		classInput = &auth.NativeMemberAdmissionClass{SiteID: class.UserID, ClassID: class.ClassID, ChildID: class.ParentID, Password: legacy.TextFromString(class.Password),
			AllowUser: legacy.TextFromString(class.AllowUser), NeedMoney: legacy.TextFromString(class.NeedMoney), AdminUsername: legacy.TextFromString(class.Admin)}
		roleClass.AdminUsername = legacy.TextFromString(class.Admin)
	}
	roles, err := auth.ResolveNativeMemberInputRoles(auth.NativeMemberInputRoleInput{UserID: userText, URLPath: legacy.TextFromString(r.URL.Path),
		Member: &auth.NativeMemberInputRoleMember{ManagerLevel: member.ManagerLevel}, Class: roleClass},
		auth.NativeMemberInputRoleMatching{IndexOf: s.Matching.IndexOf, StartsWith: s.Matching.StartsWith})
	if err != nil {
		return page, nativeMemberPageSourceFailure("input permissions", err, nil)
	}
	page.filter = legacy.NativeMemberInputFilter{KLIn: klIn.String(), KLFilterAll: filterAll.String(), HasSite: true,
		SiteList: site.SiteList, SiteFilter: site.CharFilter, Manager04: roles.Manager04, Manager01: roles.Manager01}
	token := legacy.Text{}
	if identity.Member != nil {
		token = identity.Member.SID1()
	}
	page.context.SID = token.String() + "-" + page.display.Ver.String() + "-" + fields.CS.String() + "-" + page.display.Lang.String() + "-" + page.myUA.String() + "-" + page.display.Width.String()
	openWeb, err := s.setting("KL_Open_Web")
	if err != nil {
		return page, err
	}
	page.layout, err = (NativeMemberLayoutSource{OpenWeb: openWeb.String(), Templates: s.Templates}).Read(ctx, site.SiteID, classID, page.display.Ver.String(), layoutOutcome)
	if err != nil {
		return page, nativeMemberPageSourceFailure("native layout", err, nil)
	}
	page.city = legacy.Text{}
	if cached, found := session.GetText("CityNameALL"); found && cached != nil {
		page.city = slices.Clone(cached)
	}
	inOpen, err := s.setting("KL_In_Open")
	if err != nil {
		return page, err
	}
	if inOpen.String() == "0" {
		blocked, err := nativeMemberCheckInput(r, values, klIn)
		if err != nil {
			return page, nativeMemberPageSourceFailure("input check", err, nil)
		}
		if blocked {
			page.access, page.message = NativeMemberLoginDenied, "\u9632\u6ce8\u5165\u7a0b\u5e8f\u63d0\u793a\u60a8\uff0c\u63d0\u4ea4\u5b57\u7b26\u88ab\u62e6\u622a\uff0c\u8bf7\u5728\u5b57\u7b26\u4e2d\u52a0\u5165\u7a7a\u683c\u540e\u518d\u63d0\u4ea4\u3002"
			return page, nil
		}
	}
	interval, err := s.setting("KL_DelOnlineTime")
	if err != nil {
		return page, err
	}
	modelClass := int64(0)
	if class != nil {
		modelClass = class.ClassID
	}
	var tail NativeMemberCommonResult
	if r.URL.Path != frontend.FindIDPath {
		tail, err = s.Prelude.ExecuteClassTail(ctx, NativeMemberClassTailFrame{SiteID: site.SiteID, ClassModelID: modelClass, SiteText: page.envelope.SiteSelection.SiteText,
			ClassText: page.envelope.ClassID, PathInfo: legacy.TextFromString(r.URL.Path), Interval: interval})
	}
	page.effects.Receipts = append(page.effects.Receipts, tail.Receipts...)
	page.effects.Diagnostics = append(page.effects.Diagnostics, tail.Diagnostics...)
	page.effects.RetryForbidden = page.effects.RetryForbidden || tail.RetryForbidden
	if err != nil {
		return page, nativeMemberPageEffectsFailure("common class tail", err, page.effects)
	}
	password, err := legacy.NativeMemberRequestValue(values, "needpassword", page.filter)
	if err != nil {
		return page, err
	}
	decision, err = policy.CheckClass(auth.NativeMemberClassAdmissionInput{SiteID: site.SiteID, SiteRight: site.SiteRight, UserIDText: userText,
		ClassIDText: page.envelope.ClassID, PathInfo: legacy.TextFromString(r.URL.Path), IP: legacy.TextFromString(page.ip),
		MemberDataReady: true, Member: &member, ClassDataReady: true, Class: classInput, NeedPassword: password})
	if err != nil {
		return page, nativeMemberPageSourceFailure("class admission", err, &decision)
	}
	if decision.Outcome == auth.NativeMemberAdmissionDenied {
		page.access = NativeMemberLoginDenied
		switch decision.Reason {
		case "CLASS_MISSING":
			page.message = "\u672c\u7ad9\u4e0d\u5b58\u5728\u6b64\u680f\u76ee\u3002"
		case "ROLE_NOT_ALLOWED":
			page.message = "\u4f60\u5bf9\u5e94\u7684\u89d2\u8272\u6ca1\u6709\u6743\u9650\u6d4f\u89c8\u3002"
		case "CLASS_BALANCE_INSUFFICIENT":
			page.message = fmt.Sprintf("\u9700\u8981%d\u5e01\u67e5\u770b\uff0c\u4f60\u53ea\u6709%d\u3002", decision.RequiredMoney, member.Money)
		default:
			return page, nativeMemberPageSourceFailure("class rejection presentation", ErrNativeMemberPagePending, &decision)
		}
		page.user = nil
		return page, nil
	}
	if decision.Outcome != auth.NativeMemberAdmissionContinue || len(decision.Effects) != 0 {
		return page, nativeMemberPageSourceFailure("class admission operation", ErrNativeMemberPagePending, &decision)
	}
	page.context.ClassID = decision.EffectiveClassIDText.String()
	mandatoryLogin, err := s.setting("KL_Mast_Login_INFO")
	if err != nil {
		return page, err
	}
	if len(mandatoryLogin) != 0 && identity.Member == nil && r.URL.Path != frontend.LoginPath && r.URL.Path != frontend.GeneralLoginPath {
		page.access, page.message = NativeMemberLoginDenied, nativeMemberNoticeText(mandatoryLogin.String())
		if page.message == "" {
			return page, nativeMemberPageSourceFailure("mandatory login notice", ErrNativeMemberPagePending, nil)
		}
		return page, nil
	}
	if s.Chrome != nil {
		page.chrome, err = s.Chrome.ReadNativeMemberChrome(ctx, NativeMemberChromeRequest{Site: site, Class: page.class, Page: page.context, Path: r.URL.Path, Version: page.display.Ver.String()})
		if err != nil {
			return page, nativeMemberPageSourceFailure("selected page chrome", err, nil)
		}
		page.context.Header = frontend.CloneNativeHeaderPresentation(page.chrome.Header)
		page.context.Footer = frontend.CloneNativeFooterPresentation(page.chrome.Footer)
		page.context.Breadcrumbs = frontend.CloneNativeBreadcrumbs(page.chrome.Breadcrumbs)
	}
	return page, nil
}

func (s NativeMemberPages) PrepareNativeMemberLoginPage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativeMemberLoginPage, error) {
	if r == nil || r.URL == nil || (r.URL.Path != frontend.LoginPath && r.URL.Path != frontend.GeneralLoginPath) {
		return NativeMemberLoginPage{}, ErrNativeMemberPageSource
	}
	presentation, redirect, err := nativeMemberLoginPresentation(r)
	if err != nil {
		return NativeMemberLoginPage{}, err
	}
	if redirect != "" {
		return NativeMemberLoginPage{}, ErrNativeMemberPageSource
	}
	outcome := NativeMemberLayoutView
	if presentation == frontend.LoginMainSite {
		outcome = NativeMemberLayoutMainLoginView
	}
	page, err := s.resolve(ctx, r, values, session, outcome)
	if err != nil {
		return NativeMemberLoginPage{}, err
	}
	nickname := slices.Clone(page.nickname)
	userID := int64(0)
	if page.access == NativeMemberLoginAllowed && page.user != nil {
		userID, nickname = page.user.UserID, legacy.TextFromString(page.user.Nickname)
	}
	result := NativeMemberLoginPage{SiteID: page.envelope.Site.SiteID, SiteText: legacy.TextFromString(page.context.SiteID), ClassID: legacy.TextFromString(page.context.ClassID),
		Site: page.envelope.Site, SID: legacy.TextFromString(page.context.SID), Ver: page.display.Ver, CS: page.envelope.SIDFields.CS,
		Lang: page.display.Lang, MyUA: page.myUA, Width: page.display.Width, CurrentUserID: userID, CurrentNickname: nickname, ClientIP: page.ip,
		Filter: page.filter, Stylesheets: slices.Clone(page.context.Stylesheets), InlineCSS: slices.Clone(page.context.InlineCSS), DeploymentVersion: page.envelope.Deployment.Version,
		HasCustomLoginLayout: page.layout != nil, CustomLayout: page.layout, Access: page.access, DenialMessage: page.message, SetCookies: page.cookies,
		Navigation: frontend.CloneNativeAccountNavigation(page.context.Navigation), Header: frontend.CloneNativeHeaderPresentation(page.context.Header),
		Footer: frontend.CloneNativeFooterPresentation(page.context.Footer), Breadcrumbs: frontend.CloneNativeBreadcrumbs(page.context.Breadcrumbs)}
	if page.access == NativeMemberLoginAllowed {
		frame, err := s.VisitFrame(ctx, r, values, session, page, legacy.TextFromString("\u8fdb\u5165\u7f51\u7ad9\u3002"), legacy.TextFromString(page.envelope.Site.SiteName))
		if err != nil {
			return NativeMemberLoginPage{}, err
		}
		result.VisitFrame = &frame
	}
	if err := nativeMemberLoginValidatePage(result); err != nil {
		return NativeMemberLoginPage{}, err
	}
	return result, nil
}

func (s NativeMemberPages) PrepareNativeMyFilePage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativeMyFilePage, error) {
	if r == nil || r.URL == nil || r.URL.Path != frontend.MyFilePath {
		return NativeMyFilePage{}, ErrNativeMemberPageSource
	}
	page, err := s.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return NativeMyFilePage{}, err
	}
	result := NativeMyFilePage{Context: page.context, Site: page.envelope.Site, Access: page.access, DenialMessage: page.message,
		Filter: page.filter, ClientIP: page.ip, CustomLayout: page.layout, SetCookies: page.cookies}
	if page.access == NativeMemberLoginAllowed {
		result.User, result.Identity = page.user, page.envelope.Identity.Member
	}
	if _, err := nativeMyFileValidatePage(result); err != nil {
		return NativeMyFilePage{}, err
	}
	return result, nil
}

func (s NativeMemberPages) PrepareNativeLogoutPage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativeLogoutPage, error) {
	if r == nil || r.URL == nil || r.URL.Path != frontend.LogoutPath {
		return NativeLogoutPage{}, ErrNativeMemberPageSource
	}
	page, err := s.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return NativeLogoutPage{}, err
	}
	result := NativeLogoutPage{Context: page.context, Access: page.access, DenialMessage: page.message, Filter: page.filter, CustomLayout: page.layout, SetCookies: page.cookies}
	if page.access == NativeMemberLoginAllowed {
		result.Identity = page.envelope.Identity.Member
	}
	if _, err := nativeLogoutValidatePage(result); err != nil {
		return NativeLogoutPage{}, err
	}
	return result, nil
}
