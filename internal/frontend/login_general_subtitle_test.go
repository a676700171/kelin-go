package frontend

import (
	"bytes"
	"html"
	"strings"
	"testing"
)

func TestNativeGeneralLoginKeepsOriginalDivSubtitle(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, outcome := range []LoginOutcome{LoginForm, LoginWrongPassword, LoginAuthenticated} {
			t.Run(lang+"/"+string(outcome), func(t *testing.T) {
				view := fixtureLoginView()
				view.Lang, view.Outcome = lang, outcome
				view.ContinueURL = "/bbs/userinfo.html?siteid=1000&sid=test-signed-sid"
				var body bytes.Buffer
				if err := RenderLogin(&body, view); err != nil {
					t.Fatal(err)
				}
				labels, _ := labelsFor(lang)
				output := body.String()
				want := `<div id="login-title" class="subtitle">` + html.EscapeString(labels.Title) + `</div>`
				if !strings.Contains(output, want) || strings.Count(output, `id="login-title"`) != 1 || strings.Contains(output, `<h1 id="login-title"`) || !strings.Contains(output, `aria-labelledby="login-title"`) {
					t.Fatal("general login replaced the original div.subtitle or lost its accessible title")
				}
				if outcome != LoginAuthenticated && (!strings.Contains(output, `name="logname"`) || !strings.Contains(output, `name="logpass"`) || !strings.Contains(output, `type="checkbox" name="savesid" value="0" checked`) || !strings.Contains(output, `name="g"`) || !strings.Contains(output, `method="post"`)) {
					t.Fatal("subtitle change damaged the existing general login form contract")
				}
				if outcome == LoginAuthenticated && (!strings.Contains(output, `http-equiv="refresh"`) || !strings.Contains(output, `kl-native-message--success`) || strings.Contains(output, `name="logpass"`)) {
					t.Fatal("subtitle change damaged the existing general login success branch")
				}
			})
		}
	}
}

func TestNativeMainLoginKeepsHiddenHeadingAndForm(t *testing.T) {
	for _, outcome := range []LoginOutcome{LoginForm, LoginWrongPassword, LoginAuthenticated} {
		t.Run(string(outcome), func(t *testing.T) {
			view := fixtureLoginView()
			view.Presentation, view.Outcome = LoginMainSite, outcome
			view.RegistrationURL = "/wapindex.html?siteid=1000&classid=912"
			view.ContinueURL = "/bbs/userinfo.html?siteid=1000&sid=test-signed-sid"
			var body bytes.Buffer
			if err := RenderLogin(&body, view); err != nil {
				t.Fatal(err)
			}
			labels, _ := labelsFor(view.Lang)
			output := body.String()
			want := `<h1 id="login-title" class="kl-native-visually-hidden">` + html.EscapeString(labels.Title) + `</h1>`
			if !strings.Contains(output, want) || strings.Count(output, `id="login-title"`) != 1 || strings.Contains(output, `<div id="login-title"`) || !strings.Contains(output, `kl-native-login-logo`) || strings.Contains(output, `name="savesid"`) {
				t.Fatal("general subtitle correction changed the main login hidden title, logo or checkbox policy")
			}
			if outcome != LoginAuthenticated && (!strings.Contains(output, `class="lz-box"`) || !strings.Contains(output, `name="logname"`) || !strings.Contains(output, `name="logpass"`) || !strings.Contains(output, `id="lz-login-btn"`)) {
				t.Fatal("general subtitle correction changed the main login form")
			}
		})
	}
}
