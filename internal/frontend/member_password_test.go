package frontend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func fixtureMyFilePasswordView() MyFileView {
	view := fixtureMyFileView()
	view.Outcome, view.Message = MyFilePasswordRequired, "PRIVATE PROVIDER DETAIL"
	view.PasswordPrompt = &MemberPasswordPrompt{
		FormActionURL: MyFilePath, ClientIP: "2001:db8::42",
		HiddenFields: []NativeHiddenField{
			{Name: "siteid", Value: view.SiteID}, {Name: "classid", Value: view.ClassID}, {Name: "sid", Value: view.SID},
			{Name: "csrf", Value: "backend-test-token"}, {Name: "return-state", Value: `a=b&c=1 " <script>hidden-test</script>`},
		},
	}
	return view
}

func passwordMyFileRouter(t *testing.T, f *MyFileFrontend) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func passwordFormTokens(t *testing.T, body []byte) (map[string][]html.Token, html.Token) {
	t.Helper()
	inputs := make(map[string][]html.Token)
	var form html.Token
	z := html.NewTokenizer(bytes.NewReader(body))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				t.Fatal(z.Err())
			}
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		if token.Data == "form" {
			if form.Data != "" {
				t.Fatal("multiple password prompt forms")
			}
			form = token
		}
		if token.Data == "input" {
			name := passwordTokenAttr(token, "name")
			inputs[name] = append(inputs[name], token)
		}
	}
	return inputs, form
}

func passwordTokenAttr(token html.Token, name string) string {
	for _, attr := range token.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func TestMyFilePasswordPromptFormContractAndPrivacy(t *testing.T) {
	for _, outcome := range []MyFileOutcome{MyFilePasswordRequired, MyFilePasswordRejected} {
		for _, lang := range []string{"0", "1", "2"} {
			for _, custom := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s-%s-custom-%t", outcome, lang, custom), func(t *testing.T) {
					view := fixtureMyFilePasswordView()
					view.Outcome, view.Lang = outcome, lang
					view.PasswordPrompt.ClientIP = `<script>ip-test</script>`
					view.PasswordPrompt.ShowDisableHint = true
					if custom {
						view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), `<div class="qa-shell"`, `<aside>{{.Page.Member.Username}}{{.Page.Message}}{{range .Page.AdminLinks}}{{.Label}}{{end}}</aside><div class="qa-shell"`, 1)}
					}
					var body bytes.Buffer
					if err := RenderMyFile(&body, view); err != nil {
						t.Fatal(err)
					}
					if err := ValidateMyFileView(view); err != nil {
						t.Fatalf("preflight disagrees: %v", err)
					}
					text := body.String()
					for _, forbidden := range []string{"fixture-user", "PRIVATE PROVIDER DETAIL", "data-myfile-link=", "kl-myfile-user", "<script>ip-test", "<script>hidden-test"} {
						if strings.Contains(text, forbidden) {
							t.Fatalf("password prompt exposes forbidden data: %s", forbidden)
						}
					}
					labels := memberPasswordLabelsFor(lang)
					message := labels.Required
					if outcome == MyFilePasswordRejected {
						message = labels.Rejected
					}
					if !strings.Contains(text, labels.Title) || !strings.Contains(text, message) || !strings.Contains(text, labels.DisableHint) || strings.Count(text, `data-native-slot="body"`) != 1 {
						t.Fatal("password prompt lost language, selected hint or protected body")
					}
					inputs, form := passwordFormTokens(t, body.Bytes())
					if passwordTokenAttr(form, "action") != MyFilePath || passwordTokenAttr(form, "method") != "post" || passwordTokenAttr(form, "accept-charset") != "utf-8" {
						t.Fatal("password prompt is not a native same-page UTF8 POST")
					}
					if len(inputs["needpassword"]) != 1 || len(inputs["go"]) != 1 || passwordTokenAttr(inputs["needpassword"][0], "type") != "password" || passwordTokenAttr(inputs["go"][0], "type") != "submit" {
						t.Fatal("password/submit fields omitted or duplicated")
					}
					for _, attr := range inputs["needpassword"][0].Attr {
						if attr.Key == "value" {
							t.Fatal("password value was echoed")
						}
					}
					for _, field := range view.PasswordPrompt.HiddenFields {
						if len(inputs[field.Name]) != 1 || passwordTokenAttr(inputs[field.Name][0], "type") != "hidden" || passwordTokenAttr(inputs[field.Name][0], "value") != field.Value {
							t.Fatalf("hidden context lost, doubled or truncated: %s", field.Name)
						}
					}
				})
			}
		}
	}
}

func TestMyFilePasswordPromptRejectsInvalidContext(t *testing.T) {
	for name, mutate := range map[string]func(*MyFileView){
		"missing object":     func(v *MyFileView) { v.PasswordPrompt = nil },
		"missing client":     func(v *MyFileView) { v.PasswordPrompt.ClientIP = "" },
		"missing action":     func(v *MyFileView) { v.PasswordPrompt.FormActionURL = "" },
		"external action":    func(v *MyFileView) { v.PasswordPrompt.FormActionURL = "https://example.test/myfile.html" },
		"old action":         func(v *MyFileView) { v.PasswordPrompt.FormActionURL = "/myfile.aspx" },
		"invented page":      func(v *MyFileView) { v.PasswordPrompt.FormActionURL = "/bbs/confirm-password.html" },
		"query action":       func(v *MyFileView) { v.PasswordPrompt.FormActionURL = "/myfile.html?siteid=1000" },
		"empty query action": func(v *MyFileView) { v.PasswordPrompt.FormActionURL = "/myfile.html?" },
		"fragment action":    func(v *MyFileView) { v.PasswordPrompt.FormActionURL = "/myfile.html#main" },
		"missing site":       func(v *MyFileView) { v.PasswordPrompt.HiddenFields = v.PasswordPrompt.HiddenFields[1:] },
		"wrong site":         func(v *MyFileView) { v.PasswordPrompt.HiddenFields[0].Value = "2000" },
		"wrong class":        func(v *MyFileView) { v.PasswordPrompt.HiddenFields[1].Value = "99" },
		"wrong sid":          func(v *MyFileView) { v.PasswordPrompt.HiddenFields[2].Value = "other-member" },
		"duplicate sid": func(v *MyFileView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: "sid", Value: v.SID})
		},
		"duplicate case": func(v *MyFileView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: "SID", Value: v.SID})
		},
		"noncanonical context name": func(v *MyFileView) { v.PasswordPrompt.HiddenFields[0].Name = "SiteID" },
		"empty CSRF":                func(v *MyFileView) { v.PasswordPrompt.HiddenFields[3].Value = "" },
		"field markup":              func(v *MyFileView) { v.PasswordPrompt.HiddenFields[4].Name = `"><script>bad</script>` },
		"empty field name":          func(v *MyFileView) { v.PasswordPrompt.HiddenFields[4].Name = "" },
		"bad UTF8 value":            func(v *MyFileView) { v.PasswordPrompt.HiddenFields[4].Value = string([]byte{0xff}) },
		"credential":                func(v *MyFileView) { v.PasswordPrompt.HiddenFields[4].Name = "needpassword" },
		"login credential":          func(v *MyFileView) { v.PasswordPrompt.HiddenFields[4].Name = "logpass" },
		"renamed old password":      func(v *MyFileView) { v.PasswordPrompt.HiddenFields[4].Name = "n" },
		"submit control":            func(v *MyFileView) { v.PasswordPrompt.HiddenFields[4].Name = "go" },
		"old backurl": func(v *MyFileView) {
			v.PasswordPrompt.HiddenFields[4] = NativeHiddenField{Name: "backurl", Value: "/myfile.aspx"}
		},
		"invalid custom": func(v *MyFileView) { v.CustomLayout = &NativePageLayout{Template: ""} },
	} {
		t.Run(name, func(t *testing.T) {
			view := fixtureMyFilePasswordView()
			mutate(&view)
			var body bytes.Buffer
			if err := RenderMyFile(&body, view); err == nil || body.Len() != 0 {
				t.Fatalf("invalid prompt rendered: %v", err)
			}
			if err := ValidateMyFileView(view); err == nil {
				t.Fatal("backend preflight admitted invalid password context")
			}
		})
	}
}

func TestMyFilePasswordPromptUsesSamePostRequestAndFailureAtomicity(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			form := "needpassword=QA-only-not-a-real-password&siteid=1000&classid=0&sid=test-only&go=Confirm"
			req := httptest.NewRequest(method, MyFilePath+"?siteid=1000", strings.NewReader(form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			calls := 0
			service := myFileServiceFunc(func(ctx context.Context, actual *http.Request) (MyFileResult, error) {
				calls++
				if actual != req || ctx != req.Context() || actual.Method != method || actual.URL.Path != MyFilePath {
					t.Fatal("same-page password request was rewritten")
				}
				body, err := io.ReadAll(actual.Body)
				if err != nil || string(body) != form {
					t.Fatal("controller consumed password data before service")
				}
				view := fixtureMyFilePasswordView()
				view.Outcome = MyFilePasswordRejected
				return MyFileResult{Status: 200, View: view, SetCookies: []string{"qa=service-cookie; Path=/"}}, nil
			})
			f, _ := NewMyFileFrontend(service)
			w := httptest.NewRecorder()
			engine := passwordMyFileRouter(t, f)
			engine.ServeHTTP(w, req)
			if calls != 1 || w.Code != 200 || w.Header().Get("Set-Cookie") != "qa=service-cookie; Path=/" || strings.Contains(w.Body.String(), "QA-only-not-a-real-password") || strings.Contains(w.Body.String(), "fixture-user") {
				t.Fatal("prompt request/response contract changed")
			}
		})
	}
	for _, test := range []struct {
		name         string
		status       int
		badModel     bool
		serviceError bool
	}{
		{"bad-status", 403, false, false}, {"bad-form", 200, true, false}, {"service-failure", 200, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			view := fixtureMyFilePasswordView()
			if test.badModel {
				view.PasswordPrompt = nil
			}
			f, _ := NewMyFileFrontend(myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) {
				if test.serviceError {
					return MyFileResult{}, errors.New("backend unavailable")
				}
				return MyFileResult{Status: test.status, View: view, SetCookies: []string{"qa=must-not-send"}}, nil
			}))
			w := httptest.NewRecorder()
			passwordMyFileRouter(t, f).ServeHTTP(w, httptest.NewRequest(http.MethodPost, MyFilePath, nil))
			if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" {
				t.Fatal("failed prompt emitted Cookie/redirect effects")
			}
		})
	}
}

func TestMyFilePasswordPromptCannotImplyReadyOrBypassCustomBody(t *testing.T) {
	for _, outcome := range []MyFileOutcome{MyFileReady, MyFileDenied} {
		view := fixtureMyFilePasswordView()
		view.Outcome, view.Message = outcome, "Denied"
		if err := ValidateMyFileView(view); err == nil {
			t.Fatal("non-password outcome carried an ambiguous password object")
		}
	}
	view := fixtureMyFilePasswordView()
	view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), `{{template "native-page-body" .Page}}`, `{{if .Page.Ready}}{{template "native-page-body" .Page}}{{end}}`, 1)}
	if err := ValidateMyFileView(view); err == nil {
		t.Fatal("custom layout dropped the complete password body")
	}
}

func TestMyFilePasswordPromptOwnsHiddenSnapshotAndBackendHint(t *testing.T) {
	view := fixtureMyFilePasswordView()
	copy := cloneMemberPasswordPrompt(view.PasswordPrompt)
	view.PasswordPrompt.HiddenFields[0].Value = "9999"
	view.PasswordPrompt.ClientIP = "changed"
	if copy.HiddenFields[0].Value != view.SiteID || copy.ClientIP != "2001:db8::42" {
		t.Fatal("password prompt snapshot retained caller-owned data")
	}
	view.PasswordPrompt = copy
	view.PasswordPrompt.HiddenFields = append(view.PasswordPrompt.HiddenFields[:3], view.PasswordPrompt.HiddenFields[4:]...)
	var body bytes.Buffer
	if err := RenderMyFile(&body, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), "KL_WAPAdmin_NeedPassWord") || strings.Contains(body.String(), `name="csrf"`) {
		t.Fatal("renderer invented an administrator hint or unvalidated CSRF token")
	}
	if cloneMemberPasswordPrompt(nil) != nil {
		t.Fatal("nil prompt snapshot changed")
	}
}
