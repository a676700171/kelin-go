package frontend

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNativeLoginExplicitRedirectAndPreflight(t *testing.T) {
	if err := ValidateLoginView(fixtureLoginView()); err != nil {
		t.Fatal(err)
	}
	bad := fixtureLoginView()
	bad.RegistrationURL = ""
	if err := ValidateLoginView(bad); err == nil {
		t.Fatal("missing display policy passed preflight")
	}
	for _, test := range []struct {
		name   string
		result LoginResult
		status int
	}{
		{"host redirect", LoginResult{Status: 302, RedirectURL: "/waplogi.html?siteid=1000&backurl=%2Fmyfile.html%3Fsiteid%3D1000&key=a%26b", SetCookies: []string{"qa=1; Path=/"}}, 302},
		{"post redirect", LoginResult{Status: 303, RedirectURL: "/waplogi.html?siteid=1000"}, 303},
		{"missing target", LoginResult{Status: 302}, 503},
		{"invalid status", LoginResult{Status: 200, RedirectURL: "/waplogi.html"}, 503},
		{"permanent redirect", LoginResult{Status: 301, RedirectURL: "/waplogi.html"}, 503},
		{"external target", LoginResult{Status: 302, RedirectURL: "//example.test/a.html"}, 503},
		{"old target", LoginResult{Status: 302, RedirectURL: "/waplogi.aspx"}, 503},
		{"success mixed", LoginResult{Status: 302, RedirectURL: "/myfile.html", View: LoginView{Outcome: LoginAuthenticated}}, 503},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := fixtureRouter(t, loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) { return test.result, nil }))
			recorder := httptest.NewRecorder()
			r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, LoginPath, nil))
			if recorder.Code != test.status {
				t.Fatalf("status=%d", recorder.Code)
			}
			if test.status == 503 && (recorder.Header().Get("Location") != "" || recorder.Header().Get("Set-Cookie") != "") {
				t.Fatal("invalid redirect emitted headers")
			}
			if test.status != 503 && recorder.Header().Get("Location") != test.result.RedirectURL {
				t.Fatal("redirect query changed")
			}
		})
	}
}
