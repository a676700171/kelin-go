package frontend

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNativeHomepageTabsAssetAndTemplateScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f, err := NewHomepageFrontend(homepageServiceFunc(func(context.Context, *http.Request) (HomepageResult, error) {
		t.Fatal("presentation asset must not call a business service")
		return HomepageResult{}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	data, err := homepageAssets.ReadFile("assets/homepage-tabs.js")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, HomepageTabsScriptPath, nil))
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Content-Type") != "application/javascript; charset=utf-8" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("trusted tab asset lost its bytes, type or public-only contract")
	}
	conflict := gin.New()
	conflict.GET(HomepageTabsScriptPath, func(*gin.Context) {})
	if err := f.RegisterNativeRoutes(conflict); err == nil || len(conflict.Routes()) != 1 {
		t.Fatal("tab asset conflict partially registered a page")
	}
	for _, custom := range []bool{false, true} {
		view := homepageTestView()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		var body bytes.Buffer
		if err := RenderHomepage(&body, view); err != nil {
			t.Fatal(err)
		}
		marker := `<script src="` + HomepageTabsScriptPath + `?v=` + HomepageTabsScriptVersion + `"></script>`
		if strings.Count(body.String(), marker) != 1 || strings.Index(body.String(), marker) > strings.Index(body.String(), "</main>") {
			t.Fatal("trusted controller must occur once in the protected READY body")
		}
	}
	for _, outcome := range []HomepageOutcome{HomepageDenied, HomepagePasswordRequired} {
		view := homepageTestView()
		view.Outcome, view.Content = outcome, nil
		if outcome == HomepageDenied {
			view.Message = "not allowed"
		} else {
			view.Prompt = &MemberPasswordPrompt{FormActionURL: HomepagePath, ClientIP: "127.0.0.1", HiddenFields: []NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "sid", Value: view.SID}}}
		}
		var body bytes.Buffer
		if err := RenderHomepage(&body, view); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body.String(), HomepageTabsScriptPath) {
			t.Fatal("gate-only page gained a private content controller")
		}
	}
}

func TestNativeHomepageTabMoreNaturalHeight(t *testing.T) {
	data, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := `.kl-homepage-content #tabBox1[data-native-tabs="1"] > .bd > .con .zix_more { box-sizing: content-box; display: flow-root; height: auto; min-height: 35px; }`
	if strings.Count(string(data), rule) != 1 {
		t.Fatal("original more-row padding must not squeeze desktop text or floated links")
	}
	for _, custom := range []bool{false, true} {
		view := homepageTestView()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		var body bytes.Buffer
		if err := RenderHomepage(&body, view); err != nil {
			t.Fatal(err)
		}
		marker := HomepageStylesheetPath + "?v=" + HomepageStylesheetVersion
		if HomepageStylesheetVersion == "" || strings.Count(body.String(), marker) != 1 || strings.Count(body.String(), HomepageStylesheetPath) != 1 {
			t.Fatal("homepage did not select the natural-height stylesheet exactly once")
		}
	}
}
