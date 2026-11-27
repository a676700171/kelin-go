package httpapp

import (
	"context"
	"errors"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeSigninStore interface {
	auth.NativeSigninStore
	PageRecords(context.Context, int64, bool, int64, int64, int64) ([]auth.NativeSigninRow, error)
	SigninActionSnapshot(context.Context, int64, int64) (repository.NativeForumDetailActionState, error)
	SigninAction13(context.Context, *auth.NativeMemberRelationOwner, *auth.SiteInfo, repository.NativeForumDetailActionState, legacy.Text, legacy.Text, func() time.Time) (legacy.Text, []auth.NativeSigninReceipt, error)
}
type NativeSigninService struct {
	Pages          NativeMemberPages
	Sessions       *ASPNETSessionStore
	Storage        NativeSigninStore
	Now            func() time.Time
	ChooseGreeting func(int) int
}

var _ frontend.SigninPageService = NativeSigninService{}
var _ NativeSigninStore = repository.NativeSigninRepository{}

// Original GetRequestValue is Form-first, with its exact cased field names.
func nativeSigninRaw(values legacy.RequestValues, name string) legacy.Text {
	value := values.Form.Get(name)
	if len(value) == 0 {
		value = values.Query.Get(name)
	}
	return nativeRelationsText(value)
}
func nativeSigninInteger(value legacy.Text, fallback int64) (int64, error) {
	if len(value) == 0 {
		return fallback, nil
	}
	return legacy.ParseCLRInt64ZhCN(value)
}
func nativeSigninLink(site, action, mod, label string) frontend.SigninLink {
	q := url.Values{"siteid": {site}}
	if action != "" {
		q.Set("Action", action)
	}
	if mod != "" {
		q.Set("Mod", mod)
	}
	return frontend.SigninLink{Label: label, URL: frontend.SigninPath + "?" + q.Encode()}
}

func (s NativeSigninService) ResolveSigninPage(ctx context.Context, r *http.Request) (result frontend.SigninResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != frontend.SigninPath || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") || r.Method != http.MethodGet && r.Method != http.MethodPost || s.Sessions == nil || s.Storage == nil || s.Now == nil {
		return result, auth.ErrNativeSignin
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return result, err
		}
		if len(body) > maxLegacyFormSize {
			return result, auth.ErrNativeSignin
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return result, err
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return result, err
	}
	unlock := session.LockRequest()
	defer unlock()
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return result, err
	}
	result.SetCookies = slices.Clone(page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return result, e
		}
		result.SetCookies = append(result.SetCookies, header)
	}
	if err = nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	view := frontend.SigninView{PageContext: page.context, SourceVersion: page.display.Ver.String(), Kind: frontend.SigninIndex, Outcome: frontend.SigninReady}
	view.Back = nativeSigninLink(view.SiteID, "index", "", "\u8fd4\u56de\u4e0a\u7ea7")
	view.HomeLink = frontend.SigninLink{Label: "\u8fd4\u56de\u9996\u9875", URL: "/wapindex.html?" + url.Values{"siteid": {view.SiteID}}.Encode()}
	if page.access == NativeMemberLoginDenied {
		view.Kind = frontend.SigninError
		view.Outcome = frontend.SigninDenied
		view.Messages = []string{page.message}
		result.Status = http.StatusForbidden
		result.View = view
		return result, nil
	}
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.SiteID))
	if err != nil || site <= 0 {
		return result, auth.ErrNativeSignin
	}
	user := int64(0)
	var owner *auth.NativeMemberRelationOwner
	if page.envelope.Identity.Member != nil {
		owner, err = auth.AdmitNativeMemberRelationOwner(page.envelope.Identity.Member, page.envelope.Site, page.user)
		if err != nil {
			return result, err
		}
		admitted, uid, e := owner.IDs()
		if e != nil || admitted != site {
			return result, auth.ErrNativeSignin
		}
		user = uid
		view.Admission = &frontend.SigninAdmission{Granted: true, Manager: page.user.ManagerLevel == "00" || page.user.ManagerLevel == "01", ActorUserID: strconv.FormatInt(user, 10)}
	}
	get := func(name string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(values, name, page.filter)
	}
	closeValue, e := s.Pages.setting("KL_Signin_Close_Message")
	if e != nil {
		return result, e
	}
	controller := auth.NativeSigninController{Store: s.Storage, Now: s.Now}
	state, e := controller.Prefix(ctx, site, user, closeValue.String() == "1")
	if e != nil {
		return result, e
	}
	action, e := get("Action")
	if e != nil {
		return result, e
	}
	mod, e := get("Mod")
	if e != nil {
		return result, e
	}
	if len(action) == 0 {
		action = legacy.TextFromString("index")
	}
	view.SiteName = state.Config.SiteName.String()
	if action.String() == "index" && mod.String() == "Signin" {
		if user == 0 {
			q := url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}}
			if view.SID != "" {
				q.Set("sid", view.SID)
			}
			result.Status = http.StatusFound
			result.RedirectURL = "/waplogin.html?" + q.Encode()
			return result, nil
		}
		// Captured before signin writes, never refreshed after banklog/reward.
		snapshot, e := s.Storage.SigninActionSnapshot(ctx, site, user)
		if e != nil {
			return result, e
		}
		e = controller.Submit(ctx, site, user, &state, values.Form.Get("content"), values.Form.Get("FaceSelect"), page.nickname, legacy.TextFromString(page.ip), page.filter.ToHtm, func() (legacy.Text, error) {
			message, receipts, e := s.Storage.SigninAction13(ctx, owner, page.envelope.Site, snapshot, page.nickname, legacy.TextFromString(page.ip), s.Now)
			state.Receipts = append(state.Receipts, receipts...)
			return message, e
		})
		if e != nil {
			return result, e
		}
		view.Outcome = frontend.SigninOutcome(state.Outcome)
		view.Messages = slices.Clone(state.Messages)
		if state.Outcome == "SIGNED" {
			view.Receipt = &frontend.SigninReceipt{Operation: "Signin", ActorUserID: view.Admission.ActorUserID, RecordID: strconv.FormatInt(state.SignedID, 10), Committed: true, ReadBackVerified: true}
		}
	}
	switch action.String() {
	case "index":
		view.Home, e = s.home(ctx, view, state)
		if e != nil {
			return result, e
		}
	case "Rules":
		settings := nativeSigninSettings(state.Config)
		view.Kind = frontend.SigninRules
		view.Settings = &settings
	case "Page":
		if mod.String() != "New" && mod.String() != "FengYun" {
			nativeSigninError(&view, false)
			break
		}
		view.Kind = frontend.SigninKind(mod.String())
		if mod.String() == "New" {
			mod2, e := get("Mod2")
			if e != nil {
				return result, e
			}
			if mod2.String() == "del" {
				idText, e := get("id")
				if e != nil {
					return result, e
				}
				id, e := legacy.ParseCLRInt64ZhCN(idText)
				if e != nil {
					return result, e
				}
				receipt, e := s.Storage.Delete(ctx, site, id)
				if e != nil {
					return result, &auth.NativeSigninFailure{Stage: "delete", Receipts: []auth.NativeSigninReceipt{receipt}, Cause: e}
				}
				if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
					return result, auth.ErrNativeSignin
				}
				// Source has no admission/manager gate on this DELETE. A guest
				// still deletes, but cannot be presented with a forged actor.
				if view.Admission != nil && id > 0 {
					view.Outcome = frontend.SigninDeleted
					view.Messages = []string{"\u5220\u9664\u6210\u529f"}
					view.Receipt = &frontend.SigninReceipt{Operation: "del", ActorUserID: view.Admission.ActorUserID, RecordID: strconv.FormatInt(id, 10), Committed: receipt.Committed, ReadBackVerified: receipt.ReadBackVerified}
				}
			}
		}
		e = s.list(ctx, values, page, site, &view)
		if e != nil {
			return result, e
		}
	case "Admin":
		if view.Admission == nil || !view.Admission.Manager {
			nativeSigninError(&view, true)
			break
		}
		view.Kind = frontend.SigninAdminIndex
		switch mod.String() {
		case "index", "":
		case "InfoSet", "CoinSet", "OtherSet":
			view.Kind = frontend.SigninKind(mod.String())
		default:
			nativeSigninError(&view, false)
		}
		if view.Kind == frontend.SigninError {
			break
		}
		display := state.Config
		if view.Kind != frontend.SigninAdminIndex && values.Form.Get("Mod").String() == string(view.Kind) {
			display, e = s.admin(ctx, page, values, site, user, state.Config, &view)
			if e != nil {
				return result, e
			}
		}
		admin := frontend.SigninAdmin{Settings: nativeSigninSettings(display), InfoLink: nativeSigninLink(view.SiteID, "Admin", "InfoSet", "\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e"), CoinLink: nativeSigninLink(view.SiteID, "Admin", "CoinSet", "\u7b7e\u5230\u9001\u5e01\u8bbe\u7f6e"), OtherLink: nativeSigninLink(view.SiteID, "Admin", "OtherSet", "\u5176\u4ed6\u5c5e\u6027\u8bbe\u7f6e")}
		if view.Kind != frontend.SigninAdminIndex {
			form := frontend.SigninForm{ActionURL: nativeSigninLink(view.SiteID, "Admin", string(view.Kind), "form").URL}
			admin.Form = &form
			view.Back = nativeSigninLink(view.SiteID, "Admin", "", "\u8fd4\u56de\u4e0a\u7ea7")
		}
		view.Admin = &admin
	default:
		nativeSigninError(&view, false)
	}
	if action.String() != "Admin" && view.Admission != nil && view.Admission.Manager {
		link := nativeSigninLink(view.SiteID, "Admin", "index", "\u7b7e\u5230\u540e\u53f0\u7ba1\u7406")
		view.AdminLink = &link
	}
	result.Status = http.StatusOK
	if view.Outcome == frontend.SigninDenied {
		result.Status = http.StatusForbidden
	}
	result.View = view
	return result, nil
}
func nativeSigninError(view *frontend.SigninView, denied bool) {
	view.Kind = frontend.SigninError
	view.Outcome = frontend.SigninInvalid
	view.Messages = []string{"\u4e0d\u5b58\u5728\u7684\u5b50\u6a21\u5757 ! "}
	if denied {
		view.Outcome = frontend.SigninDenied
	}
}

func (s NativeSigninService) list(ctx context.Context, values legacy.RequestValues, page nativeMemberResolvedPage, site int64, view *frontend.SigninView) error {
	size := page.envelope.Site.MaxPerPageDefault
	current, e := nativeSigninInteger(nativeSigninRaw(values, "page"), 1)
	if e != nil {
		return e
	}
	if form := values.Form.Get("page"); len(form) != 0 {
		form, e = page.filter.ToHtm(form)
		if e != nil {
			return e
		}
		current, e = legacy.ParseCLRInt64ZhCN(form)
		if e != nil {
			return e
		}
	}
	hint, e := page.filter.ToHtm(nativeSigninRaw(values, "getTotal"))
	if e != nil {
		return e
	}
	var total int64
	hot := view.Kind == frontend.SigninFengYun
	if len(hint) != 0 {
		total, e = legacy.ParseCLRInt64ZhCN(hint)
	} else {
		total, e = s.Storage.Count(ctx, site, hot)
	}
	if e != nil {
		return e
	}
	current, e = auth.WAPCheckCurrentPage(total, size, current)
	if e != nil {
		return e
	}
	if size <= 0 || current < 0 || current-1 > math.MaxInt64/size {
		return auth.ErrNativeSignin
	}
	rows, e := s.Storage.PageRecords(ctx, site, hot, size, current, total)
	if e != nil {
		return e
	}
	presented, e := s.rows(ctx, *view, rows, string(view.Kind), (current-1)*size, false)
	if e != nil {
		return e
	}
	view.Rows = &presented
	pages := int64(math.Ceil(float64(total) / float64(size)))
	pager := frontend.SigninPager{Total: strconv.FormatInt(total, 10), Page: strconv.FormatInt(current, 10), Pages: strconv.FormatInt(pages, 10)}
	link := func(number int64, label string) *frontend.SigninLink {
		x := nativeSigninLink(view.SiteID, "Page", string(view.Kind), label)
		u, _ := url.Parse(x.URL)
		q := u.Query()
		q.Set("page", strconv.FormatInt(number, 10))
		u.RawQuery = q.Encode()
		x.URL = u.String()
		return &x
	}
	if current != pages {
		pager.Next = link(current+1, "\u4e0b\u9875")
	}
	if current > 1 {
		pager.Previous = link(current-1, "\u4e0a\u9875")
	}
	if pages > 1 {
		form := frontend.SigninForm{ActionURL: nativeSigninLink(view.SiteID, "Page", string(view.Kind), "form").URL}
		pager.Jump = &form
	}
	view.Pager = &pager
	return nil
}

func (s NativeSigninService) admin(ctx context.Context, page nativeMemberResolvedPage, values legacy.RequestValues, site, user int64, config auth.WAPSigninConfigModel, view *frontend.SigninView) (auth.WAPSigninConfigModel, error) {
	names := []string{}
	switch view.Kind {
	case frontend.SigninAdminInfo:
		names = []string{"Sitename", "face", "Greetings", "DLLKEY"}
	case frontend.SigninAdminCoin:
		names = []string{"coin", "experience", "CoinIncrease", "ExperienceIncrease", "ALLCoinIncrease", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience"}
	case frontend.SigninAdminOther:
		names = []string{"SigninCap", "SigninFloor", "NewSigninTop", "StarSigninTop"}
	default:
		return config, auth.ErrNativeSignin
	}
	raw := map[string]legacy.Text{}
	for _, name := range append(slices.Clone(names), "password") {
		raw[name] = values.Form.Get(name)
	}
	if view.Kind == frontend.SigninAdminCoin {
		numeric, e := legacy.CLRIsNumericZhCN(raw["ALLCoinIncrease"])
		if e != nil {
			return config, e
		}
		if numeric {
			n, e := legacy.ParseCLRInt64ZhCN(raw["ALLCoinIncrease"])
			if e != nil || n > math.MaxInt32 || n < math.MinInt32 {
				return config, errors.Join(e, legacy.ErrCLROverflow)
			}
			if n > 30 {
				raw["ALLCoinIncrease"] = legacy.TextFromString("30")
			}
		}
	}
	for _, name := range append(slices.Clone(names), "password") {
		if raw[name] != nil && len(raw[name]) == 0 {
			view.Outcome = frontend.SigninRejected
			view.Messages = []string{"\u9519\u8bef\uff1a\u6240\u6709\u9009\u9879\u5fc5\u987b\u586b\u5199"}
			return config, nil
		}
	}
	correct, e := auth.NativeSigninPasswordRead(raw["password"], func() (legacy.Text, error) {
		actor, e := s.Storage.User(ctx, user)
		if e != nil || actor == nil {
			return nil, errors.Join(e, auth.ErrNativeSignin)
		}
		return actor.Password, nil
	})
	if e != nil {
		return config, e
	}
	if !correct {
		view.Outcome = frontend.SigninRejected
		view.Messages = []string{"\u9519\u8bef\uff1a\u5bc6\u7801\u9519\u8bef"}
		return config, nil
	}
	filtered := map[string]legacy.Text{}
	for _, name := range names {
		filtered[name], e = page.filter.ToHtm(raw[name])
		if e != nil {
			return config, e
		}
	}
	stored, e := nativeSigninApplyConfig(config, filtered)
	if e != nil {
		return config, e
	}
	receipt, e := s.Storage.UpdateConfig(ctx, site, string(view.Kind), stored)
	if e != nil {
		return config, &auth.NativeSigninFailure{Stage: "admin-update", Receipts: []auth.NativeSigninReceipt{receipt}, Cause: e}
	}
	if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
		return config, auth.ErrNativeSignin
	}
	display, e := nativeSigninApplyConfig(config, raw)
	if e != nil {
		return config, e
	}
	view.Outcome = frontend.SigninUpdated
	view.Messages = []string{"\u66f4\u65b0\u6210\u529f\uff01"}
	view.Receipt = &frontend.SigninReceipt{Operation: string(view.Kind), ActorUserID: view.Admission.ActorUserID, Committed: receipt.Committed, ReadBackVerified: receipt.ReadBackVerified}
	view.SiteName = display.SiteName.String()
	return display, nil
}
func nativeSigninApplyConfig(m auth.WAPSigninConfigModel, fields map[string]legacy.Text) (auth.WAPSigninConfigModel, error) {
	numeric := map[string]*int64{"coin": &m.Coin, "experience": &m.Experience, "ALLCoinIncrease": &m.ALLCoinIncrease, "FirstSigninCoin": &m.FirstSigninCoin, "FirstSigninExperience": &m.FirstSigninExperience, "ALLFirstSigninCoin": &m.ALLFirstSigninCoin, "ALLFirstSigninExperience": &m.ALLFirstSigninExperience, "SigninCap": &m.SigninCap, "SigninFloor": &m.SigninFloor, "NewSigninTop": &m.NewSigninTop, "StarSigninTop": &m.StarSigninTop}
	for name, dest := range numeric {
		if value, ok := fields[name]; ok {
			n, e := legacy.ParseCLRInt64ZhCN(value)
			if e != nil {
				return m, e
			}
			*dest = n
		}
	}
	text := map[string]*legacy.Text{"Sitename": &m.SiteName, "face": &m.Face, "Greetings": &m.Greetings, "DLLKEY": &m.DLLKEY, "CoinIncrease": &m.CoinIncrease, "ExperienceIncrease": &m.ExperienceIncrease}
	for name, dest := range text {
		if value, ok := fields[name]; ok {
			*dest = slices.Clone(value)
		}
	}
	return m, nil
}

func nativeSigninGreeting(choose func(int) int, values legacy.Text) (string, error) {
	if values == nil {
		return "", legacy.ErrCLRNullString
	}
	parts := strings.Split(values.String(), "|")
	if choose == nil {
		choose = rand.Intn
	}
	i := choose(len(parts))
	if i < 0 || i >= len(parts) {
		return "", auth.ErrNativeSignin
	}
	return parts[i], nil
}
