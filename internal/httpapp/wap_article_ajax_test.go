package httpapp

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeArticleGoodRegistrationAndQueryOnly(t *testing.T) {
	settings, e := legacy.NewAppSettings(map[string]*string{})
	if e != nil {
		t.Fatal(e)
	}
	r := gin.New()
	paths := RegisterNativeArticleGood(r, WAPHomepageRuntime{LegacyFlow: LegacyFlow{WAPSettings: settings}})
	if paths.ArticleGoodAction.String() != NativeArticleGoodActionPath || strings.Contains(paths.ArticleGoodAction.String(), ".aspx") {
		t.Fatal(paths)
	}
	for _, method := range []string{"GET", "POST"} {
		request := httptest.NewRequest(method, NativeArticleGoodActionPath+"?type=bad&id=0", strings.NewReader("type=good&id=7"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, request)
		if w.Code != 200 || w.Body.Len() != 0 {
			t.Fatal(method, w.Code, w.Body.String())
		}
	}
	for _, route := range r.Routes() {
		if strings.Contains(route.Path, ".aspx") {
			t.Fatal(route.Path)
		}
	}
}

func TestNativeArticleGoodHTTPWritesSavedActionResult(t *testing.T) {
	x := legacy.TextFromString
	h, w := homepageHTTPForTest(httptest.NewRequest("POST", "http://host/article/good.html?type=good&id=%2B0007", strings.NewReader("type=bad&id=9")), WAPHomepageHTTPOptions{})
	owner := new(int)
	p := auth.WAPArticleAjaxSteps{NewArticle: func(legacy.Text) (any, error) { return owner, nil }, GetModel: func(o any, id int64) (*auth.WAPArticleAjaxModel, error) {
		if o != owner || id != 7 {
			t.Fatal(o, id)
		}
		return &auth.WAPArticleAjaxModel{UserID: 1000, Xi: 9}, nil
	}, IncrementGood: func(o any, site, id legacy.Text) error {
		if o != owner || site.String() != "1000" || id.String() != "+0007" {
			t.Fatal(o, site, id)
		}
		return nil
	}}
	if e := (LegacyFlow{}).loadArticleAjaxNativeHTTP(h, &auth.WAPArticleAjaxState{Instance: x("saved")}, p); e != nil || w.Code != 200 || w.Body.String() != "10" {
		t.Fatal(e, w.Code, w.Body.String())
	}
}
