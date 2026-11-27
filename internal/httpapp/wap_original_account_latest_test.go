package httpapp

import (
	"context"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func TestOriginalAccountLatestLoginUsesPreparedChrome(t *testing.T) {
	f := runtimeWAPRender(t)
	f.LatestLayoutOnly = true
	s, err := auth.NewWAPLoginState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("10"), nil })
	if err != nil {
		t.Fatal(err)
	}
	text := legacy.TextFromString
	s.Ver, s.Lang, s.SiteID, s.ClassID = text("5"), text("0"), text("1000"), text("0")
	s.HTTPStart, s.SID, s.BackURL = text("http://wap.site.test/"), text("original-5-266-0-0-320"), text("myfile.aspx?siteid=1000")
	s.WML = &auth.WAPWMLContext{
		Ver: s.Ver, Lang: s.Lang, SiteID: s.SiteID, ClassID: s.ClassID,
		HTTPStart: s.HTTPStart, SID: s.SID, SID1: text("original"), CS: text("266"), MyUA: text("0"), Width: text("320"),
		CSS:       text(`<link rel="stylesheet" href="/selected-database-skin.css"/>`),
		GlobalTop: text(`<header>database header</header>`), GlobalDown: text(`<footer>database footer</footer>`),
		URL: text("waplogin.aspx?siteid=1000"), ShowLink: text("1"), ManagerLevel: text("99"),
	}
	layout := f.wapRendering(context.Background()).ForLayout()
	base := auth.WAPHomepageSteps{}
	base.Page.Top, base.Page.Down, base.Page.Convert = layout.Top, layout.Down, layout.Convert
	base.Page.WebTemplate = &auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return text("1"), nil }}
	h, w := bookAdminTransportHTTP()
	p := f.bindLoginRender(context.Background(), s, h, base)
	ended, err := render.RenderWAPLogin(s, p)
	if err != nil || ended {
		t.Fatal("original login render", ended, err)
	}
	if err := h.Complete(); err != nil {
		t.Fatal(err)
	}
	body := w.Body.String()
	for _, want := range []string{`/selected-database-skin.css`, `<header>database header</header>`, `<footer>database footer</footer>`, `<div class="line1">`, `<div class="line2">`, `name="logname"`, `name="logpass"`, `name="sid" value="original-5-266-0-0-320"`, `name="backurl" value="myfile.aspx?siteid=1000"`} {
		if !strings.Contains(body, want) {
			t.Errorf("original chrome/form missing %q", want)
		}
	}
	for _, unwanted := range []string{"/modern/", "kl-modern-", "wapstyle/skin.aspx", "mobileua.aspx", "<wml>"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("new package or retired choice returned: %q", unwanted)
		}
	}
	if s.Ver.String() != "5" || s.SID.String() != "original-5-266-0-0-320" || s.WML.CS.String() != "266" {
		t.Fatal("appearance selection altered the prepared identity/version/skin")
	}
}

func TestOriginalAccountLatestSettingsBinding(t *testing.T) {
	for _, latest := range []bool{false, true} {
		f := LegacyFlow{LatestLayoutOnly: latest, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() {})}
		h, w := bookAdminTransportHTTP()
		s, err := auth.NewWAPModifyUserInfoState()
		if err != nil {
			t.Fatal(err)
		}
		called := false
		err = f.loadModifyUserInfoHTTPWithHooks(h, s, &wapModifyUserInfoHTTPHooks{
			Load: func(*auth.WAPModifyUserInfoState, auth.WAPHomepageSteps) error { return nil },
			Render: func(cur *auth.WAPModifyUserInfoState, p render.WAPModifyUserInfoRenderSteps) (bool, error) {
				called = true
				if cur != s || p.LatestLayoutOnly != latest || p.UA == nil || p.URLEncode == nil || p.Top == nil || p.WEB == nil {
					t.Fatal("original helpers/frame or latest display binding changed")
				}
				write, err := p.Response()
				if err != nil {
					return false, err
				}
				return false, write(legacy.TextFromString("original-settings"))
			},
		})
		if err != nil || !called || w.Code != 200 || w.Body.String() != "original-settings" {
			t.Fatal(latest, err, called, w.Code)
		}
	}
}
