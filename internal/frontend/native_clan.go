package frontend

import (
	"bytes"
	"context"
	"errors"
	"html"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"unicode/utf8"
)

var clanKinds = []ClanPageKind{
	ClanIndex, ClanInfo, ClanMain, ClanList, ClanHome, ClanProfile, ClanRule,
	ClanApp, ClanCreate, ClanJoin, ClanSetup, ClanAdmins, ClanMembers,
	ClanRequests, ClanDeleteMember, ClanDissolve, ClanQuit, ClanArena,
	ClanArenaChat, ClanChat, ClanPrivateChat, ClanDeleteChat, ClanAttack,
	ClanBuyMembers, ClanBuyPower, ClanBuyAdminPower, ClanConfig,
}

func clanPath(kind ClanPageKind) string {
	for _, k := range clanKinds {
		if kind == k {
			return "/clan/" + string(kind) + ".html"
		}
	}
	return ""
}

func clanIsText(v ClanPageView) bool { return v.SourceVersion == "1" }

func clanLang(v ClanPageView, cn, tc, en string) string {
	switch v.Lang {
	case "0":
		return cn
	case "1":
		return tc
	default:
		return en
	}
}

// These are pre-terminal original fragments. They are never emitted as a
// complete native page without the same-request ConvertClanBody boundary.
func clanRaw(s ClanSourceText) template.HTML {
	if s.Value == nil {
		return ""
	}
	return template.HTML(*s.Value)
}

func clanRawText(s string) template.HTML { return template.HTML(s) }

func clanLink(l ClanLink, label string) template.HTML {
	if !l.Bound {
		return template.HTML(`<span aria-disabled="true" data-clan-unavailable="` + html.EscapeString(l.UnavailableReason) + `">` + label + `</span>`)
	}
	return template.HTML(`<a href="` + html.EscapeString(l.URL) + `">` + label + `</a>`)
}

func clanContentLink(l ClanLink, label ClanSourceText) template.HTML {
	return clanLink(l, string(clanRaw(label)))
}

func clanTitle(v ClanPageView) string {
	switch v.Kind {
	case ClanMain:
		if v.Main != nil {
			return v.Main.ClassName
		}
		return ""
	case ClanHome:
		if v.Home != nil {
			return v.Home.Name
		}
	case ClanInfo:
		return "\u63d0\u793a"
	case ClanList:
		return "\u5bb6\u65cf\u5217\u8868"
	case ClanProfile:
		return "\u7528\u6237\u6218\u7ee9"
	case ClanRule:
		return "\u6e38\u620f\u89c4\u5219"
	case ClanApp:
		return "\u5bb6\u65cf\u57fa\u91d1\u5e94\u7528"
	case ClanCreate:
		return clanLang(v, "\u521b\u5efa\u5bb6\u65cf", "\u521b\u5efa\u5bb6\u65cf", "site setup")
	case ClanJoin:
		return clanLang(v, "\u52a0\u5165\u5bb6\u65cf", "\u52a0\u5165\u5bb6\u65cf", "site setup")
	case ClanSetup:
		return clanLang(v, "\u5bb6\u65cf\u8bbe\u5b9a", "\u5bb6\u65cf\u8bbe\u5b9a", "site setup")
	case ClanConfig:
		return clanLang(v, "\u5bb6\u65cf\u914d\u7f6e", "\u5bb6\u65cf\u914d\u7f6e", "site setup")
	case ClanAdmins:
		return "\u5bb6\u65cf\u7ba1\u7406\u5458"
	case ClanMembers:
		if v.Members != nil {
			return v.Members.Title
		}
	case ClanRequests:
		return "\u5ba1\u6838\u52a0\u5165"
	case ClanDeleteMember:
		return clanLang(v, "\u5220\u9664\u6210\u5458", "\u5220\u9664\u6210\u5458", "Content of the guangbo")
	case ClanDissolve:
		return clanLang(v, "\u89e3\u9664\u5bb6\u65cf", "\u89e3\u9664\u5bb6\u65cf", "Content of the guangbo")
	case ClanQuit:
		return clanLang(v, "\u9000\u51fa\u6210\u5458", "\u9000\u51fa\u6210\u5458", "Content of the guangbo")
	case ClanChat, ClanArenaChat:
		if v.Chat != nil {
			return v.Chat.Title
		}
		if v.ArenaChat != nil {
			return v.ArenaChat.Title
		}
	case ClanPrivateChat:
		return "\u53d1\u8a00"
	case ClanDeleteChat:
		return clanLang(v, "\u804a\u5929\u5185\u5bb9", "\u804a\u5929\u5167\u5bb9", "Content of the guangbo")
	case ClanArena:
		return "\u5728\u7ebfPK"
	case ClanAttack:
		return clanLang(v, "\u53d1\u52a8\u653b\u51fb", "\u53d1\u52a8\u653b\u51fb", "site setup")
	case ClanBuyMembers:
		return "\u8d2d\u4e70\u6210\u5458\u6570"
	case ClanBuyPower:
		return "\u8d2d\u4e70\u80fd\u91cf"
	case ClanBuyAdminPower:
		return "\u8d2d\u4e70\u6210\u5458\u6570"
	}
	return ""
}

func clanNativeURL(s string) error {
	if s == "" || strings.ContainsAny(s, "\r\n") || layoutURLHasLegacyTarget(s) {
		return errors.New("clan native URL missing or legacy")
	}
	u, err := url.Parse(s)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" || u.User != nil || strings.HasPrefix(s, "//") {
		return errors.New("clan invalid native URL")
	}
	if !strings.HasSuffix(strings.ToLower(u.Path), ".html") && u.Path != "/" {
		return errors.New("clan target is not a native page")
	}
	return nil
}

func clanProjection(x reflect.Value) error {
	if !x.IsValid() {
		return nil
	}
	if x.Kind() == reflect.Pointer {
		if x.IsNil() {
			return nil
		}
		return clanProjection(x.Elem())
	}
	if x.CanInterface() {
		switch b := x.Interface().(type) {
		case ClanLink:
			if b.Bound {
				if b.UnavailableReason != "" {
					return errors.New("clan active link has unavailable reason")
				}
				return clanNativeURL(b.URL)
			}
			if b.URL != "" {
				return errors.New("clan unavailable link has active target")
			}
		case ClanFormBinding:
			if b.Bound {
				if b.UnavailableReason != "" || b.CSRF == "" {
					return errors.New("clan form requires actual CSRF and binding")
				}
				return clanNativeURL(b.URL)
			}
			if b.URL != "" || b.CSRF != "" {
				return errors.New("clan unavailable form has active transport")
			}
		}
	}
	switch x.Kind() {
	case reflect.String:
		if !utf8.ValidString(x.String()) || x.Len() > maxLayoutSource {
			return errors.New("clan invalid source text")
		}
	case reflect.Struct:
		for i := 0; i < x.NumField(); i++ {
			if x.Type().Field(i).Name != "PageContext" {
				if err := clanProjection(x.Field(i)); err != nil {
					return err
				}
			}
		}
	case reflect.Slice, reflect.Array:
		if x.Len() > 10000 {
			return errors.New("clan source list exceeds display limit")
		}
		for i := 0; i < x.Len(); i++ {
			if err := clanProjection(x.Index(i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func clanPagePointers(v ClanPageView) map[ClanPageKind]any {
	return map[ClanPageKind]any{
		ClanMain: v.Main, ClanList: v.List, ClanHome: v.Home, ClanProfile: v.Profile,
		ClanRule: v.Rule, ClanApp: v.App, ClanCreate: v.Create, ClanJoin: v.Join,
		ClanSetup: v.Setup, ClanAdmins: v.Admins, ClanMembers: v.Members,
		ClanRequests: v.Requests, ClanDeleteMember: v.DeleteMember,
		ClanDissolve: v.Dissolve, ClanQuit: v.Quit, ClanArena: v.Arena,
		ClanArenaChat: v.ArenaChat, ClanChat: v.Chat, ClanPrivateChat: v.PrivateChat,
		ClanDeleteChat: v.DeleteChat, ClanAttack: v.Attack, ClanBuyMembers: v.BuyMembers,
		ClanBuyPower: v.BuyPower, ClanBuyAdminPower: v.BuyAdminPower, ClanConfig: v.Config,
	}
}

func ValidateClanPageView(v ClanPageView) error {
	if clanPath(v.Kind) == "" || v.Kind == ClanIndex || !v.AdmissionConfirmed || !v.DisplayConfirmed || !v.PermissionConfirmed {
		return errors.New("clan actual original page resolution missing")
	}
	if v.Kind != ClanInfo && v.SourceVersion == "" {
		return errors.New("clan actual source version missing")
	}
	if v.Kind == ClanInfo && v.Denied != nil {
		return errors.New("clan standalone info cannot carry a fabricated denial page")
	}
	count := 0
	for kind, p := range clanPagePointers(v) {
		if !reflect.ValueOf(p).IsNil() {
			count++
			if kind != v.Kind {
				return errors.New("clan foreign page data")
			}
		}
	}
	if v.Denied != nil {
		if count != 0 || v.Denied.Content == nil || v.Denied.Title == "" {
			return errors.New("clan terminal denial carries private page or missing content")
		}
		return nil
	}
	if v.Kind == ClanInfo {
		if count != 0 {
			return errors.New("clan standalone info carries game data")
		}
		return nil
	}
	if count != 1 || clanIsText(v) && v.Text == nil || !clanIsText(v) && v.Text != nil {
		return errors.New("clan requires one typed page and original display branch")
	}
	if v.Info != "" && !v.InfoConfirmed {
		return errors.New("clan original INFO is not confirmed")
	}
	switch v.Info {
	case "OK", "CHANGOK", "DELOK":
		if !v.MutationCommitted {
			return errors.New("clan success lacks actual committed outcome")
		}
	}
	if v.Profile != nil && !v.Profile.ListNull && len(v.Profile.Clans) == 0 {
		return errors.New("clan nonnull myinfo must preserve original first row")
	}
	forms := make(map[ClanPageKind][]ClanFormBinding)
	if v.Create != nil {
		forms[ClanCreate] = []ClanFormBinding{v.Create.Form}
	}
	if v.Join != nil {
		forms[ClanJoin] = []ClanFormBinding{v.Join.Form}
	}
	if v.Setup != nil {
		forms[ClanSetup] = []ClanFormBinding{v.Setup.Form}
	}
	if v.Config != nil {
		forms[ClanConfig] = []ClanFormBinding{v.Config.Form}
	}
	if v.Dissolve != nil {
		forms[ClanDissolve] = []ClanFormBinding{v.Dissolve.Transfer, v.Dissolve.Dissolve}
	}
	if v.Arena != nil {
		forms[ClanArenaChat] = []ClanFormBinding{v.Arena.Form}
	}
	if v.ArenaChat != nil {
		forms[ClanArenaChat] = []ClanFormBinding{v.ArenaChat.Form}
	}
	if v.Chat != nil {
		forms[ClanChat] = []ClanFormBinding{v.Chat.Form}
	}
	if v.PrivateChat != nil {
		forms[ClanPrivateChat] = []ClanFormBinding{v.PrivateChat.Form}
	}
	if p := clanPurchase(v); p != nil {
		forms[v.Kind] = []ClanFormBinding{p.Form}
	}
	for kind, bindings := range forms {
		for _, binding := range bindings {
			if !binding.Bound {
				continue
			}
			u, err := url.Parse(binding.URL)
			if err != nil || !strings.EqualFold(u.Path, clanPath(kind)) || u.RawQuery != "" {
				return errors.New("clan original fixed form destination changed")
			}
		}
	}
	if v.Chrome.ShowLogo && !myFileImageURL(v.Chrome.LogoURL) || v.Home != nil && v.Home.LogoURL != "" && v.Home.LogoURL != "http://" && !myFileImageURL(v.Home.LogoURL) {
		return errors.New("clan invalid actual logo URL")
	}
	return clanProjection(reflect.ValueOf(v))
}

func clanBodyMode(v ClanPageView) ClanBodyMode {
	switch v.Kind {
	case ClanCreate, ClanJoin, ClanSetup, ClanConfig, ClanDeleteMember,
		ClanDissolve, ClanQuit, ClanDeleteChat, ClanAttack, ClanAdmins:
		return ClanBodyDirect
	case ClanBuyMembers, ClanBuyPower, ClanBuyAdminPower:
		p := clanPurchase(v)
		if !clanIsText(v) && p != nil && p.WebTemplate.Value != nil && *p.WebTemplate.Value != "" {
			return ClanBodyPurchaseWeb
		}
		return ClanBodyPurchase
	default:
		return ClanBodyWhole
	}
}

func clanAfterBody(v ClanPageView) ClanSourceText {
	switch v.Kind {
	case ClanMain, ClanHome, ClanProfile, ClanRule, ClanApp, ClanAdmins:
		return v.Error
	default:
		return ClanSourceText{}
	}
}

func renderClanBody(w io.Writer, v ClanPageView) error {
	switch v.Kind {
	case ClanAdmins, ClanMembers, ClanRequests, ClanArena, ClanArenaChat, ClanChat, ClanPrivateChat:
		return renderClanMembersChatBody(w, v)
	default:
		return renderClanOtherBody(w, v)
	}
}

type clanPageDisplay struct {
	Layout                    pageLayout
	Body                      template.HTML
	Terminal                  bool
	RefreshURL                string
	TimerSeconds, TimerTarget string
}

func RenderClanPage(w io.Writer, r *http.Request, service ClanPageService, source ClanPageView) error {
	if r == nil || nativeServiceMissing(service) {
		return errors.New("clan same request and actual terminal converter required")
	}
	v := source
	v.PageContext = ClonePageContext(source.PageContext)
	if err := ValidateClanPageView(v); err != nil {
		return err
	}
	if v.Kind == ClanInfo {
		_, err := io.WriteString(w, "<!doctype html><html><head><meta http-equiv=\"Content-Language\" content=\"zh-cn\"><meta charset=\"utf-8\"><title>\u63d0\u793a</title></head><body><p>\u672c\u5bb6\u65cfWEB\u540e\u53f0\u7ba1\u7406\u5373\u5c06\u5347\u7ea7\uff0c\u8bf7\u7b49\u5f85\u3002</p></body></html>")
		return err
	}
	title, custom, terminal := clanTitle(v), (*NativePageLayout)(nil), false
	var content *HomepageContent
	if v.Denied != nil {
		var err error
		v.PageContext, err = nativeDeniedPageContext(v.PageContext)
		if err != nil {
			return err
		}
		title, custom, content = v.Denied.Title, v.Denied.Layout, CloneHomepageContent(v.Denied.Content)
	} else {
		var raw layoutBuffer
		if err := renderClanBody(&raw, v); err != nil {
			return err
		}
		in := ClanBodyInput{Kind: v.Kind, SourceVersion: v.SourceVersion, Context: ClonePageContext(v.PageContext), Mode: clanBodyMode(v), Body: raw.String(), AfterBody: clanAfterBody(v)}
		if p := clanPurchase(v); p != nil {
			in.WebTemplate = p.WebTemplate
		}
		var err error
		content, err = service.ConvertClanBody(r.Context(), r, in)
		if err != nil {
			return err
		}
		if content == nil {
			return errors.New("clan original terminal converter returned no native DOM")
		}
		terminal = in.Mode == ClanBodyPurchaseWeb
	}
	body, err := renderHomepageContent(CloneHomepageContent(content), v.PageContext)
	if err != nil {
		return err
	}
	layout, err := newPageLayout(v.PageContext, title)
	if err != nil {
		return err
	}
	t, err := template.New("native_clan.html").ParseFS(files, "templates/layout.html", "templates/native_clan.html")
	if err != nil {
		return err
	}
	d := clanPageDisplay{Layout: layout, Body: body, Terminal: terminal}
	if p := v.PrivateChat; p != nil && v.Info == "OK" {
		if p.TimerSeconds != "3" || !p.TimerTarget.Bound {
			return errors.New("clan private OK requires actual original header timer")
		}
		d.TimerSeconds, d.TimerTarget = p.TimerSeconds, p.TimerTarget.URL
	}
	return renderNativeLayout(w, t, "native_clan.html", custom, nativeLayoutData{Layout: layout, Page: d})
}

func RenderClanHTML(ctx context.Context, r *http.Request, service ClanPageService, v ClanPageView) ([]byte, error) {
	if ctx == nil || r == nil {
		return nil, errors.New("clan context/request required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := RenderClanPage(&out, r.WithContext(ctx), service, v); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
