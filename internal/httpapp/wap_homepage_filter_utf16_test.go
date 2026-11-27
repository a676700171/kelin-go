package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestHomepageFilterPreservesLiteralSurrogatePair(t *testing.T) {
	pattern, empty := "\U0001f600", ""
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &pattern, "KL_Filter_All": &empty})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.test/WapIndex.aspx?sid=%F0%9F%98%80%5Bsid%5D", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	p := (LegacyFlow{WAPSettings: settings}).bindHomepageRequestValue(h, auth.NewWAPHomepageState(), auth.WAPHomepageSteps{})
	if h.values.Form != nil || h.values.Query != nil {
		t.Fatal("filter binding read HTTP input eagerly")
	}
	got, err := p.Body.RequestValue(legacy.TextFromString("sid"))
	if err != nil || !reflect.DeepEqual(got, legacy.TextFromString("*[sid2]")) {
		t.Fatalf("literal surrogate pair did not reach the real homepage filter: %04X %v", got, err)
	}
}

func TestHomepageFilterKeepsSurrogateRegexSyntaxPending(t *testing.T) {
	pattern, empty := "(?i)\U0001f600", ""
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &pattern, "KL_Filter_All": &empty})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.test/WapIndex.aspx?sid=%F0%9F%98%80", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	p := (LegacyFlow{WAPSettings: settings}).bindHomepageRequestValue(h, auth.NewWAPHomepageState(), auth.WAPHomepageSteps{})
	got, err := p.Body.RequestValue(legacy.TextFromString("sid"))
	if !errors.Is(err, legacy.ErrWAPFilterPatternPending) || got != nil {
		t.Fatalf("unsupported surrogate syntax was swallowed into HTTP filter success: %04X %v", got, err)
	}
}
