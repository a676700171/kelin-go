package frontend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLatestReferenceMainAndGeneralLoginFields(t *testing.T) {
	for _, presentation := range []LoginPresentation{LoginMainSite, LoginGeneral} {
		view := fixtureLoginView()
		view.Presentation, view.SaveSID = presentation, ""
		view.ShowQQLogin, view.ShowWXLogin = true, true
		if presentation == LoginMainSite {
			view.RegistrationURL = "/wapindex.html?siteid=1000&classid=912"
		}
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err != nil {
			t.Fatal(err)
		}
		html := body.String()
		if strings.Contains(html, "<select") || strings.Contains(html, `name="logpass" value=`) || strings.Contains(html, ".aspx") {
			t.Fatal("obsolete select, password echo or old route emitted")
		}
		if !strings.Contains(html, `/oauth/qq/qqlogin.html?`) {
			t.Fatal("conditional QQ entry missing")
		}
		if presentation == LoginMainSite {
			if strings.Contains(html, `name="savesid"`) || !strings.Contains(html, LoginLogoPath) || !strings.Contains(html, `lz-form`) || strings.Contains(html, `&amp;action=weixin`) {
				t.Fatal("main reference layout or omitted-savesid contract changed")
			}
			if !strings.Contains(html, `/wapindex.html?siteid=1000&amp;classid=912`) || !strings.Contains(html, `action="/waplogin.html?`) {
				t.Fatal("main registration/submission target changed")
			}
		} else {
			if strings.Count(html, `name="savesid"`) != 1 || !strings.Contains(html, `type="checkbox" name="savesid" value="0" checked`) || strings.Contains(html, LoginLogoPath) {
				t.Fatal("general checkbox replaced or hidden compensation added")
			}
			if !strings.Contains(html, `action="/waplogi.html?`) || !strings.Contains(html, `&amp;action=weixin`) {
				t.Fatal("general submission/WX entry missing")
			}
		}
	}
}

func TestLatestReferenceWeixinConfigurationAndLockedHelp(t *testing.T) {
	for _, language := range []string{"0", "1", "2"} {
		view := fixtureLoginView()
		view.Lang, view.Outcome, view.ConfigWarning = language, LoginWeixin, true
		view.PublicAccountName, view.PublicAccountID = `<script>name</script>`, `<script>id</script>`
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body.String(), "<script>") || !strings.Contains(body.String(), "&lt;script&gt;name&lt;/script&gt;") || !strings.Contains(body.String(), "[55]") {
			t.Fatal("new public-account/configuration prompt missing or unescaped")
		}
		view.Outcome = LoginLockedUser
		body.Reset()
		if err := RenderLogin(&body, view); err != nil {
			t.Fatal(err)
		}
		labels, _ := labelsFor(language)
		if !strings.Contains(body.String(), labels.EmailActivation) {
			t.Fatal("email activation guidance lost")
		}
	}
}

func TestLatestReferenceLogoServedWithoutAuthentication(t *testing.T) {
	r := fixtureRouter(t, loginServiceFunc(func(_ context.Context, _ *http.Request) (LoginResult, error) {
		t.Fatal("logo request must not execute authentication")
		return LoginResult{}, nil
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, LoginLogoPath, nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/gif" || fmt.Sprintf("%X", sha256.Sum256(w.Body.Bytes())) != "A9E80E207DBE6CF6221C6C98D9159B052510C8761137EB23F31C12302B42D22C" {
		t.Fatal("new archive logo not delivered byte-for-byte through Go")
	}
}

func TestLatestReferenceBackgroundAndMainForm(t *testing.T) {
	data, err := files.ReadFile("assets/login-background.jpg")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "C57A65760D62D095CD68514C2DDDFA6DDF443D416ED7A962430D709C3E17C3E9" {
		t.Fatal("main-login background differs from new archive")
	}
	css, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	// The captured live CSS supersedes the archived transparent 280px layer.
	for _, marker := range []string{LoginBackgroundPath, "max-width: 340px", "padding: 22px", "background: rgba(255, 255, 255, .94)", "border-radius: 18px", "box-shadow: 0 22px 60px rgba(31, 49, 72, .14)", "backdrop-filter: blur(8px)", "background: #2f6fb2", "background: #edf3fb; color: #2f6fb2", "color: #1f2937", "max-width: 35%", ".kl-native--main-login .kl-native-main--login { min-height: 100vh; margin: 0; padding: 10px; }"} {
		if !strings.Contains(string(css), marker) {
			t.Fatalf("live light main form lost its source rule: %s", marker)
		}
	}
	for _, superseded := range []string{"max-width: 280px", "width: 280px", "backdrop-filter: blur(1.5px)", "background: rgba(0,0,0,.2)", "background: rgba(0, 0, 0, .2)"} {
		if strings.Contains(string(css), superseded) {
			t.Fatalf("superseded transparent login rule remains: %s", superseded)
		}
	}
	view := fixtureLoginView()
	view.Presentation = LoginMainSite
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "kl-native-reference kl-native--main-login") ||
		!strings.Contains(body.String(), `class="lz-box"`) || strings.Count(body.String(), `<li class="kl-native-field">`) != 2 ||
		strings.Contains(body.String(), `class="kl-native-input-icon"`) {
		t.Fatal("main reference form structure replaced by modern fields/icons")
	}
}

func TestLatestReferenceLoginContentOrder(t *testing.T) {
	for _, presentation := range []LoginPresentation{LoginMainSite, LoginGeneral} {
		view := fixtureLoginView()
		view.Presentation, view.Outcome = presentation, LoginWrongPassword
		view.ShowQQLogin, view.ShowWXLogin = true, true
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err != nil {
			t.Fatal(err)
		}
		text := body.String()
		start := strings.Index(text, `<main class="kl-native-main`)
		if start < 0 {
			t.Fatal("native login body missing")
		}
		text = text[start:]
		end := strings.Index(text, `</main>`)
		if end < 0 {
			t.Fatal("native login body incomplete")
		}
		text = text[:end]
		if strings.Contains(text, `kl-native-card`) || strings.Contains(text, `kl-native-links`) || strings.Contains(text, `<svg`) {
			t.Fatal("reference structure replaced by modern card, flat links or SVG icons")
		}
		markers := []string{`class="subtitle"`, `class="tip" role="alert"`, `<div class="content">`, `name="logname"`, `name="logpass"`, `name="savesid"`, `name="g"`,
			`data-login-capability="qq"`, `&amp;action=weixin`, `href="/wapreg.html?`, `data-login-capability="recovery"`, `data-login-capability="site-creation"`, `Return to the previous page`}
		if presentation == LoginMainSite {
			markers = []string{`class="kl-native-login-logo"`, `class="tip" role="alert"`, `class="lz-box"`, `<ul>`, `name="logname"`, `name="logpass"`, `id="lz-login-btn"`, `name="g"`,
				`class="lz-qt"`, `class="lz-left"`, `data-login-capability="recovery" class="lz-right"`, `data-login-capability="qq"`, `data-login-capability="site-creation"`}
		} else {
			markers[len(markers)-1] = "\u8fd4\u56de\u4e0a\u7ea7\u9875\u9762"
		}
		previous := -1
		for _, marker := range markers {
			at := strings.Index(text, marker)
			if at <= previous {
				t.Fatalf("reference login order missing or changed: %s", marker)
			}
			previous = at
		}
		if !strings.Contains(text, `id="logname"`) || !strings.Contains(text, `id="logpass"`) || strings.Contains(text, `name="logpass" value=`) {
			t.Fatal("real login locators changed or password echoed")
		}
	}
}

func TestLatestReferenceLoginLocalHelpLabels(t *testing.T) {
	for _, tc := range []struct {
		lang, mainRecover, generalRecover, returnLabel string
	}{
		{"0", "\u627e\u56de\u5bc6\u7801/ID", "\u53d6\u56de\u5fd8\u8bb0\u5bc6\u7801", "\u8fd4\u56de\u4e0a\u7ea7\u9875\u9762"},
		{"1", "\u627e\u56de\u5bc6\u78bc/ID", "\u53d6\u56de\u5fd8\u8a18\u5bc6\u78bc", "\u8fd4\u56de\u4e0a\u7d1a\u9801\u9762"},
		{"2", "Recover password / ID", "Recover password", "Return to the previous page"},
	} {
		for _, presentation := range []LoginPresentation{LoginMainSite, LoginGeneral} {
			view := fixtureLoginView()
			view.Lang, view.Presentation = tc.lang, presentation
			var body bytes.Buffer
			if err := RenderLogin(&body, view); err != nil {
				t.Fatal(err)
			}
			label := tc.mainRecover
			if presentation == LoginGeneral {
				label = tc.generalRecover
				if !strings.Contains(body.String(), tc.returnLabel) {
					t.Fatal("general reference return label missing")
				}
			}
			if !strings.Contains(body.String(), label) || !strings.Contains(body.String(), `name="backurl"`) {
				t.Fatal("reference recovery label or backend return context missing")
			}
		}
	}
}
