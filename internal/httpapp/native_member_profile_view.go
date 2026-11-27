package httpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeMemberProfileViewStore interface {
	IsClassAdmin(context.Context, int64, legacy.Text) (bool, error)
	Mobile(context.Context, legacy.Text, legacy.Text) (legacy.Text, error)
}
type NativeMemberProfileViewService struct {
	Pages             NativeMemberPages
	Sessions          *ASPNETSessionStore
	Storage           NativeMemberProfileViewStore
	Now               func() time.Time
	UserInfoAvailable bool
}
type NativeMemberProfileViewError struct {
	Stage         string
	CommonEffects *NativeMemberCommonResult
	Cause         error
}

func (e *NativeMemberProfileViewError) Error() string {
	return "native profile display failed at " + e.Stage
}
func (e *NativeMemberProfileViewError) Unwrap() error { return e.Cause }

var _ frontend.MemberProfileViewPageService = NativeMemberProfileViewService{}
var _ NativeMemberProfileViewStore = repository.NativeMemberProfileViewRepository{}

type nativeProfileViewFrame struct {
	page    nativeMemberResolvedPage
	session *ASPNETSession
	values  legacy.RequestValues
	cookies []string
	back    string
}

func (s NativeMemberProfileViewService) open(ctx context.Context, r *http.Request, path string) (f nativeProfileViewFrame, unlock func(), err error) {
	return s.openWithDefault(ctx, r, path, "myfile.aspx")
}
func (s NativeMemberProfileViewService) openWithDefault(ctx context.Context, r *http.Request, path, defaultSource string) (f nativeProfileViewFrame, unlock func(), err error) {
	f, unlock, err = s.openRaw(ctx, r, path)
	if err != nil {
		return f, unlock, err
	}
	raw := f.values.Query.Get("backurl")
	if len(raw) == 0 {
		raw = f.values.Form.Get("backurl")
	}
	if len(raw) == 0 {
		raw = legacy.TextFromString(defaultSource + "?siteid=" + f.page.context.SiteID)
	}
	raw, err = f.page.filter.ToHtm(raw)
	if err != nil {
		return f, unlock, err
	}
	raw, err = legacy.ReferenceURLDecode(raw)
	if err != nil {
		return f, unlock, err
	}
	raw, err = auth.AdminLayoutURLtoWAP(raw)
	if err != nil {
		return f, unlock, err
	}
	f.back = nativeProfileViewReturn(raw.String(), f.page.context)
	return f, unlock, nil
}

// Guestbook reads raw Form backurl only after its first IsLogin. Reuse the
// real request/session/prelude without moving that read ahead of the source.
func (s NativeMemberProfileViewService) openRaw(ctx context.Context, r *http.Request, path string) (f nativeProfileViewFrame, unlock func(), err error) {
	unlock = func() {}
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != path || r.Method != http.MethodGet && r.Method != http.MethodPost || s.Sessions == nil || s.Now == nil || nativeMemberLoginMissing(s.Storage) {
		return f, unlock, repository.ErrNativeMemberProfileViewDependency
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil || len(body) > maxLegacyFormSize {
			return f, unlock, errors.Join(err, repository.ErrNativeMemberProfileViewDependency)
		}
	}
	f.values, err = legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return f, unlock, err
	}
	var cookie *string
	if value, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &value.Value
	} else if !errors.Is(e, http.ErrNoCookie) {
		return f, unlock, e
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return f, unlock, err
	}
	f.session = session
	unlock = session.LockRequest()
	f.page, err = s.Pages.resolve(ctx, r, f.values, session, NativeMemberLayoutView)
	if err != nil {
		return f, unlock, err
	}
	f.cookies = slices.Clone(f.page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return f, unlock, e
		}
		f.cookies = append(f.cookies, header)
	}
	if err := nativeMemberLoginCookies(f.cookies); err != nil {
		return f, unlock, err
	}
	return f, unlock, nil
}

func nativeProfileViewReturn(value string, page frontend.PageContext) string {
	fallback := nativeMemberProfileLink(page, "myfile", frontend.MyFilePath, true).URL
	value = strings.ReplaceAll(value, "&amp;", "&")
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.RawPath != "" {
		return fallback
	}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	if strings.HasSuffix(strings.ToLower(u.Path), ".aspx") {
		u.Path = strings.ToLower(u.Path[:len(u.Path)-5]) + ".html"
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || q.Get("siteid") != "" && q.Get("siteid") != page.SiteID {
		return fallback
	}
	q.Set("siteid", page.SiteID)
	for key, values := range q {
		if len(values) != 1 || key != strings.ToLower(key) || strings.ContainsAny(values[0], "\x00\r\n") {
			return fallback
		}
		switch key {
		case "password", "logpass", "csrf", "needpassword", "cookie", "token", "backurl":
			return fallback
		case "sid":
			if values[0] != page.SID {
				return fallback
			}
		}
	}
	u.RawQuery = q.Encode()
	result, err := frontend.NativePageURL(u.String())
	if err != nil {
		return fallback
	}
	return result
}

func nativeProfileViewLink(page frontend.PageContext, key, path string, params map[string]string, sid bool) frontend.BookListLink {
	q := url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}}
	if sid && page.Navigation != nil && page.Navigation.State == frontend.NativeAccountMember {
		q.Set("sid", page.SID)
	}
	for k, v := range params {
		q.Set(k, v)
	}
	return frontend.BookListLink{Key: key, Label: key, URL: path + "?" + q.Encode()}
}

// The exact latest GetVS body returns empty. Non-nil empty projection is an
// observed source result, not a substitute for missing skin/admin providers.
func nativeProfileSourceTextTail() *frontend.MemberProfileViewTextTail {
	return &frontend.MemberProfileViewTextTail{Parts: []frontend.MemberProfileViewTailPart{}}
}

func nativeProfileViewRich(text legacy.Text) (frontend.MemberProfileViewValue, error) {
	content := frontend.BookViewContent{HTML: text.String()}
	if _, err := frontend.RenderBookViewContent(&content); err != nil {
		return frontend.MemberProfileViewValue{}, err
	}
	return frontend.MemberProfileViewValue{Content: &content}, nil
}

// Reuse the real native content transform/guards, never a legacy ToWML page or
// CLR process. Unsupported dynamic/protected markup fails closed, not raw HTML.
func nativeProfileViewSignature(ctx context.Context, value string) (frontend.BookViewContent, error) {
	if err := ctx.Err(); err != nil {
		return frontend.BookViewContent{}, err
	}
	if err := nativeForumDetailContentGuard(legacy.TextFromString(value)); err != nil {
		return frontend.BookViewContent{}, err
	}
	source, err := nativeForumContentUBB(value)
	if err != nil {
		return frontend.BookViewContent{}, err
	}
	source = strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\n", "<br/>")
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(source), root)
	if err != nil {
		return frontend.BookViewContent{}, err
	}
	p := NativeForumDetailContentProducer{}
	count := 0
	for _, node := range nodes {
		if err := p.sanitizeNode(node, root, 0, &count); err != nil {
			return frontend.BookViewContent{}, err
		}
	}
	var out bytes.Buffer
	for node := root.FirstChild; node != nil; node = node.NextSibling {
		if err := html.Render(&out, node); err != nil {
			return frontend.BookViewContent{}, err
		}
	}
	content := frontend.BookViewContent{HTML: out.String()}
	if _, err := frontend.RenderBookViewContent(&content); err != nil {
		return frontend.BookViewContent{}, err
	}
	return content, nil
}

func (s NativeMemberProfileViewService) LoadMemberProfileViewPage(ctx context.Context, r *http.Request) (result frontend.MemberProfileViewResult, err error) {
	stage := "request"
	release := func() {}
	var common *NativeMemberCommonResult
	defer func() {
		defer release()
		if err == nil && result.RedirectURL == "" {
			stage = "profile native presentation"
			err = frontend.ValidateMemberProfileView(result.View)
		}
		if err != nil {
			err = &NativeMemberProfileViewError{Stage: stage, CommonEffects: common, Cause: err}
			result = frontend.MemberProfileViewResult{}
		}
	}()
	f, unlock, err := s.open(ctx, r, frontend.MemberProfileViewPath)
	release = unlock
	if err != nil {
		return result, err
	}
	common = &f.page.effects
	variant := frontend.MemberProfileViewHTML
	if f.page.display.Ver.String() == "1" {
		variant = frontend.MemberProfileViewText
	}
	view := frontend.MemberProfileView{PageContext: f.page.context, Outcome: frontend.MemberProfileViewReady, Variant: variant, CustomLayout: f.page.layout, Home: nativeProfileViewLink(f.page.context, "home", "/wapindex.html", nil, variant == frontend.MemberProfileViewText)}
	result.Status, result.SetCookies, result.View = http.StatusOK, slices.Clone(f.cookies), view
	if f.page.access != NativeMemberLoginAllowed {
		view.Outcome = frontend.MemberProfileViewDenied
		result.Status, result.View = http.StatusForbidden, view
		return result, nil
	}
	stage = "profile target lookup"
	raw, err := legacy.NativeMemberRequestValue(f.values, "touserid", f.page.filter)
	if err != nil {
		return result, err
	}
	id, err := legacy.ParseCLRInt64ZhCN(raw)
	if err != nil || id < 0 {
		view.Outcome = frontend.MemberProfileViewInvalid
		result.Status, result.View = http.StatusBadRequest, view
		return result, nil
	}
	target, err := s.Pages.Profiles.GetUserInfo(ctx, id, f.page.envelope.Site.SiteID, s.Now())
	if err != nil {
		return result, err
	}
	if target == nil {
		view.Outcome = frontend.MemberProfileViewNotFound
		result.Status, result.View = http.StatusNotFound, view
		return result, nil
	}
	if target.UserID != id || target.UserID <= 0 || target.SiteID != f.page.envelope.Site.SiteID {
		return result, repository.ErrNativeMemberProfileViewDependency
	}
	if target.LockUser == 1 {
		view.Outcome = frontend.MemberProfileViewLocked
		result.Status, result.View = http.StatusForbidden, view
		return result, nil
	}
	copy := *target
	target = &copy
	view.TargetUserID = strconv.FormatInt(id, 10)
	stage = "original IDName lookup"
	permissions, err := auth.GetWAPIDName(legacy.TextFromString(f.page.context.SiteID), raw, legacy.TextFromString(target.ManagerLevel), legacy.TextFromString(f.page.context.Lang), func(_ legacy.Text, who legacy.Text) (bool, error) {
		return s.Storage.IsClassAdmin(ctx, f.page.envelope.Site.SiteID, who)
	})
	if err != nil {
		return result, err
	}
	stage = "original unused mobile lookup"
	if _, err := s.Storage.Mobile(ctx, legacy.TextFromString(target.MailServerUserName), legacy.TextFromString(f.page.context.Lang)); err != nil {
		return result, err
	}
	stage = "original ASPX value projection"
	data, err := s.project(ctx, f.page, target, raw, permissions)
	if err != nil {
		return result, err
	}
	view.Data = &data
	if variant == frontend.MemberProfileViewText && !s.UserInfoAvailable {
		view.Outcome = frontend.MemberProfileViewPending
		view.Data = nil
		view.TargetUserID = ""
		result.Status, result.View = http.StatusServiceUnavailable, view
		return result, nil
	}
	if variant == frontend.MemberProfileViewText {
		back := nativeProfileViewLink(f.page.context, "userinfo", frontend.MemberUserInfoPath, map[string]string{"touserid": view.TargetUserID, "backurl": f.back}, true)
		view.UserInfoReturn = &back
		view.TextTail = nativeProfileSourceTextTail()
	}
	result.View = view
	return result, nil
}

func (s NativeMemberProfileViewService) project(ctx context.Context, page nativeMemberResolvedPage, user *auth.UserInfo, rawTarget, permissions legacy.Text) (data frontend.MemberProfileViewData, err error) {
	t := legacy.TextFromString
	lang := t(page.context.Lang)
	site := page.envelope.Site
	data = frontend.MemberProfileViewData{UserID: strconv.FormatInt(user.UserID, 10), Nickname: frontend.MemberProfileViewValue{Text: user.Nickname}, MoneyName: site.SiteMoneyName, Money: strconv.FormatInt(user.Money, 10), Experience: strconv.FormatInt(user.Expr, 10), Age: strconv.FormatInt(user.Age, 10), Region: user.City, Height: user.ShengGao, Weight: user.TiZhong, Constellation: user.XingZuo, MaritalStatus: user.FenFuo, Occupation: user.ZhiYe, City: user.City, Device: page.myUA.String()}
	if data.MoneyName == "" {
		moneyName, e := auth.GetWAPLang(t("\u79ef\u5206|\u7a4d\u5206|Integral"), lang)
		if e != nil {
			return data, e
		}
		data.MoneyName = moneyName.String()
	}
	signature, e := nativeProfileViewSignature(ctx, user.Remark)
	if e != nil {
		return data, e
	}
	data.Signature.Content = &signature
	avatar, e := nativeMemberProfileHeadImage("/", user.HeadImg)
	if e != nil {
		return data, e
	}
	data.Avatar.Content = &avatar
	online, e := auth.GetWAPProfileOnline(t("/"), t(user.IsOnline), t(strconv.FormatInt(user.Sex, 10)))
	if e != nil {
		return data, e
	}
	data.Online, e = nativeProfileViewRich(online)
	if e != nil {
		return data, e
	}
	decoration, e := auth.GetWAPProfileOLTimePic(t("/"), t(site.LvlTimeImg), user.LoginTimes, auth.WAPProfileOnlineSteps{})
	if e != nil {
		return data, e
	}
	data.UserIDDecoration, e = nativeProfileViewRich(decoration)
	if e != nil {
		return data, e
	}
	typ := ""
	parts := strings.Split(site.Version, "|")
	if len(parts) > 27 {
		typ = parts[27]
	}
	level, e := auth.NativeMemberProfileRank(t(site.LvlNumer), user.Expr, user.Money, t(typ), false, s.Pages.Matching.IndexOf)
	if e != nil {
		return data, e
	}
	data.Level, e = nativeProfileViewRich(level)
	if e != nil {
		return data, e
	}
	title, e := auth.NativeMemberProfileRank(t(site.LvlNumer), user.Expr, user.Money, t(typ), true, s.Pages.Matching.IndexOf)
	if e != nil {
		return data, e
	}
	data.Title, e = nativeProfileViewRich(title)
	if e != nil {
		return data, e
	}
	identity, e := auth.GetWAPReferenceUserInfoMoreID(t(user.IDName), lang, auth.WAPMyIDSteps{GetLang: auth.GetWAPLang, Lower: legacy.CLRLowerZhCN, IndexOf: s.Pages.Matching.IndexOf})
	if e != nil {
		return data, e
	}
	data.Identity, e = nativeProfileViewRich(identity)
	if e != nil {
		return data, e
	}
	medal, e := auth.NativeMemberProfileMedals(t(user.MoneyName), t("/"), t(page.context.SiteID), rawTarget, nil, false, s.Pages.Matching)
	if e != nil {
		return data, e
	}
	data.Medals, e = nativeProfileViewRich(medal)
	if e != nil {
		return data, e
	}
	data.Permissions = permissions.String()
	sex := "\u5973|\u5973|Female"
	if user.Sex == 1 {
		sex = "\u7537|\u7537|Male"
	}
	sexText, e := auth.GetWAPLang(t(sex), lang)
	if e != nil {
		return data, e
	}
	data.Sex = sexText.String()
	status, e := auth.GetWAPLang(t("\u6b63\u5e38|\u6b63\u5e38|normal"), lang)
	if e != nil {
		return data, e
	}
	data.AccountStatus = status.String()
	duration, e := auth.WAPReferenceDateSecondsText(user.LoginTimes, lang, 0)
	if e != nil {
		return data, e
	}
	data.LoginDuration = duration.String()
	for _, entry := range []struct {
		at  time.Time
		out *string
	}{{user.RegTime, &data.RegisteredAt}, {user.LastLoginTime, &data.LastActivityAt}} {
		date, e := legacy.CLRBusinessDateTime(entry.at, 0)
		if e != nil {
			return data, e
		}
		text, e := legacy.FormatCLRVisitGeneralDateZhCN(date)
		if e != nil {
			return data, e
		}
		*entry.out = text.String()
	}
	fields := strings.Split(user.AiHao+"__", "_")
	data.Hobbies = fields[0]
	viewerText := t("0")
	if page.envelope.Identity.Member != nil {
		viewerText = page.envelope.Identity.Member.PasswordIdentity().UserIDText
	}
	visible, e := auth.NativeMemberProfileContactsVisible(site, page.user, viewerText, rawTarget, page.filter.Manager01, s.Now())
	if e != nil {
		return data, e
	}
	data.Contacts = &frontend.MemberProfileViewContactProjection{}
	if visible {
		data.Contacts.Visible = &frontend.MemberProfileViewVisibleContacts{QQ: fields[1], Mobile: user.Mobile, Email: user.Email}
	} else {
		upgrade := nativeProfileViewLink(page.context, "upgrade", "/bbs/togroupinfo.html", nil, true)
		data.Contacts.Upgrade = &upgrade
	}
	return data, nil
}
