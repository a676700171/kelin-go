package frontend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Ordinary authored route mocks, NOTRUN; no listening socket or real provider.
type groupViewPermissionServiceFixture struct {
	result            GroupViewPermissionResult
	err               error
	loads, submits    int
	request           *http.Request
	ctx               context.Context
	rawBody, rawQuery string
}

func (s *groupViewPermissionServiceFixture) LoadGroupViewPermissionPage(ctx context.Context, r *http.Request) (GroupViewPermissionResult, error) {
	s.loads++
	s.request = r
	s.ctx = ctx
	s.rawQuery = r.URL.RawQuery
	return s.result, s.err
}
func (s *groupViewPermissionServiceFixture) SubmitGroupViewPermissionPage(ctx context.Context, r *http.Request) (GroupViewPermissionResult, error) {
	s.submits++
	s.request = r
	s.ctx = ctx
	s.rawQuery = r.URL.RawQuery
	body, err := io.ReadAll(r.Body)
	s.rawBody = string(body)
	if err != nil {
		return GroupViewPermissionResult{}, err
	}
	return s.result, s.err
}

func groupViewPermissionRouter(t *testing.T, s *groupViewPermissionServiceFixture) *gin.Engine {
	t.Helper()
	f, err := NewGroupViewPermissionFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func groupViewPermissionRouteResult(version, target string) GroupViewPermissionResult {
	v := groupViewPermissionFixture(version)
	v.List.Search.ActionURL = target
	return GroupViewPermissionResult{Status: http.StatusOK, View: v}
}

func TestGroupViewPermissionRoutesPassRawGETAndContextOnce(t *testing.T) {
	target := GroupViewPermissionPath + "?siteid=1000&action=class&classid=0&toid=102&toid=104"
	s := &groupViewPermissionServiceFixture{result: groupViewPermissionRouteResult("1", GroupViewPermissionPath)}
	r := groupViewPermissionRouter(t, s)
	type marker struct{}
	ctx := context.WithValue(context.Background(), marker{}, "request-context")
	req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || s.loads != 1 || s.submits != 0 || s.request != req || s.ctx != ctx || s.rawQuery != req.URL.RawQuery || !strings.Contains(w.Body.String(), `method="get"`) {
		t.Fatal("GET class/raw duplicate toid/context was parsed, rewritten, retried or discarded")
	}
}

func TestGroupViewPermissionRoutesPassRawPOSTBodyAndQueryOnce(t *testing.T) {
	target := GroupViewPermissionPath + "?siteid=1000&classid=0&action=class&toid=104"
	raw := "toid=102&toid=105&action=search&siteid=1000&classid=0&csrf=FIXTURE&g=Search"
	s := &groupViewPermissionServiceFixture{result: groupViewPermissionRouteResult("2", target)}
	r := groupViewPermissionRouter(t, s)
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(raw))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "KL_NATIVE_SESSION", Value: "FIXTURE"})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || s.submits != 1 || s.loads != 0 || s.request != req || s.rawBody != raw || s.rawQuery != req.URL.RawQuery {
		t.Fatal("POST search query/body/duplicate field precedence was resolved by frontend or replayed")
	}
	if _, err := s.request.Cookie("KL_NATIVE_SESSION"); err != nil {
		t.Fatal("real provider request cookie was discarded")
	}
}

func TestGroupViewPermissionConstructorRejectsNilAndTypedNil(t *testing.T) {
	var nilService *groupViewPermissionServiceFixture
	for _, s := range []GroupViewPermissionPageService{nil, nilService} {
		if f, err := NewGroupViewPermissionFrontend(s); err == nil || f != nil {
			t.Fatal("missing dual Load/Submit service published original form")
		}
	}
	var f *GroupViewPermissionFrontend
	if err := f.RegisterNativeRoutes(gin.New()); err == nil {
		t.Fatal("nil frontend registered routes")
	}
}

func TestGroupViewPermissionDualRoutesAndAtomicCollision(t *testing.T) {
	s := &groupViewPermissionServiceFixture{}
	f, err := NewGroupViewPermissionFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.POST(GroupViewPermissionPath, func(c *gin.Context) { c.Status(204) })
	before := len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("POST collision partially installed GET/assets")
	}
	r = gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, route := range r.Routes() {
		found[route.Method+" "+route.Path] = true
	}
	if !found["GET "+GroupViewPermissionPath] || !found["POST "+GroupViewPermissionPath] || found["GET /bbs/togroupview.aspx"] {
		t.Fatal("native dual route missing or legacy alias invented")
	}
	before = len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("duplicate registration mutated engine")
	}
}

func TestGroupViewPermissionSharedAssetRegistrationAllOrNothing(t *testing.T) {
	f, _ := NewGroupViewPermissionFrontend(&groupViewPermissionServiceFixture{})
	r := gin.New()
	r.GET(StylesheetPath, func(c *gin.Context) { c.Status(204) })
	before := len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("partial Site assets silently completed or published")
	}
	r = gin.New()
	if err := registerNativeRoutes(r, nil); err != nil {
		t.Fatal(err)
	}
	before = len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != before+2 {
		t.Fatal("complete actual Site asset batch was duplicated or rejected")
	}
}

func TestGroupViewPermissionExistingPOSTWildcardRejectsAtomicBatch(t *testing.T) {
	f, _ := NewGroupViewPermissionFrontend(&groupViewPermissionServiceFixture{})
	r := gin.New()
	if err := registerNativeRoutes(r, nil); err != nil {
		t.Fatal(err)
	}
	r.POST("/bbs/*path", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	before := len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("POST catch-all overlap installed GET or changed original handlers")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, GroupViewPermissionPath, nil))
	if w.Code != http.StatusNoContent {
		t.Fatal("existing wildcard handler was changed")
	}
}

func TestGroupViewPermissionAssetWildcardRejectsBeforeAddingPages(t *testing.T) {
	f, _ := NewGroupViewPermissionFrontend(&groupViewPermissionServiceFixture{})
	r := gin.New()
	r.GET("/Template/*path", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	before := len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("late common-asset wildcard collision left partial GET/POST registration")
	}
}

func TestGroupViewPermissionParameterOverlapRespectsMethod(t *testing.T) {
	if !groupViewPermissionRouteOverlap("/bbs/:page", GroupViewPermissionPath) || groupViewPermissionRouteOverlap("/other/:page", GroupViewPermissionPath) {
		t.Fatal("same-method literal/parameter overlap algorithm is incomplete")
	}
	f, _ := NewGroupViewPermissionFrontend(&groupViewPermissionServiceFixture{})
	r := gin.New()
	r.DELETE("/bbs/*path", func(c *gin.Context) { c.Status(204) })
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal("unrelated method was treated as a registrar collision", err)
	}
}

func TestGroupViewPermissionActualOutcomeStatusContract(t *testing.T) {
	for _, item := range []struct {
		outcome      GroupViewPermissionOutcome
		status, want int
	}{{GroupViewPermissionReady, 200, 200}, {GroupViewPermissionReady, 403, 503}, {GroupViewPermissionDenied, 401, 401}, {GroupViewPermissionDenied, 403, 403}, {GroupViewPermissionDenied, 200, 503}, {GroupViewPermissionReady, 500, 503}} {
		result := groupViewPermissionRouteResult("2", GroupViewPermissionPath)
		result.Status = item.status
		result.View.Outcome = item.outcome
		if item.outcome == GroupViewPermissionDenied {
			result.View.List = nil
			result.View.Message = "actual-public-denial"
		}
		s := &groupViewPermissionServiceFixture{result: result}
		r := groupViewPermissionRouter(t, s)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, GroupViewPermissionPath, nil))
		if w.Code != item.want || s.loads != 1 || s.submits != 0 {
			t.Fatal("actual denial/status mismatch was promoted to ready or retried")
		}
	}
}

func TestGroupViewPermissionModernEffectiveActionKeepsActualQuery(t *testing.T) {
	target := GroupViewPermissionPath + "?siteid=1000&classid=0&toid=102&toid=104"
	result := groupViewPermissionRouteResult("2", target)
	s := &groupViewPermissionServiceFixture{result: result}
	r := groupViewPermissionRouter(t, s)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	if w.Code != 200 {
		t.Fatal("actual modern query multiplicity was rejected")
	}
	s.result.View.List.Search.ActionURL = GroupViewPermissionPath + "?siteid=1000&classid=0&toid=102"
	s.result.SetCookies = []string{"must-not-escape=fixture; Path=/"}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), `<form name="f"`) {
		t.Fatal("aciont typo hid a different effective current URL or leaked side effects")
	}
}

func TestGroupViewPermissionInvalidRenderEmitsNoCookieOrPartialBody(t *testing.T) {
	result := groupViewPermissionRouteResult("2", GroupViewPermissionPath)
	result.View.List.Rows[1].URL = "/legacy.aspx"
	result.SetCookies = []string{"must-not-escape=fixture; Path=/"}
	s := &groupViewPermissionServiceFixture{result: result}
	r := groupViewPermissionRouter(t, s)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, GroupViewPermissionPath, nil))
	if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "actual-column-one") {
		t.Fatal("render preflight failure emitted cookies/partial original body")
	}
}

func TestGroupViewPermissionCookiesValidateBeforeAnyWrite(t *testing.T) {
	result := groupViewPermissionRouteResult("2", GroupViewPermissionPath)
	result.SetCookies = []string{"valid-fixture=1; Path=/", "bad\r\nX-Injected: yes"}
	s := &groupViewPermissionServiceFixture{result: result}
	r := groupViewPermissionRouter(t, s)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, GroupViewPermissionPath, nil))
	if w.Code != 503 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("invalid later cookie emitted an earlier cookie")
	}
	s.result.SetCookies = []string{"actual-fixture=1; Path=/; HttpOnly"}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, GroupViewPermissionPath, nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "same-origin" || len(w.Header().Values("Set-Cookie")) != 1 {
		t.Fatal("actual validated native response metadata lost")
	}
}

func TestGroupViewPermissionActualRedirectAndNegativeBoundaries(t *testing.T) {
	for _, item := range []struct {
		status   int
		target   string
		withView bool
		want     int
	}{{302, "/waplogin.html?siteid=1000", false, 302}, {303, "/bbs/togroupview.html?siteid=1000", false, 303}, {307, "/waplogin.html?siteid=1000", false, 503}, {302, "https://example.invalid/?siteid=1000", false, 503}, {302, "/waplogin.aspx?siteid=1000", false, 503}, {302, "/waplogin.html?siteid=1000&sid=private", false, 503}, {302, "/waplogin.html", false, 503}, {302, "/waplogin.html?siteid=1000", true, 503}} {
		result := GroupViewPermissionResult{Status: item.status, RedirectURL: item.target, SetCookies: []string{"redirect-fixture=1; Path=/"}}
		if item.withView {
			result.View = groupViewPermissionFixture("2")
		}
		s := &groupViewPermissionServiceFixture{result: result}
		r := groupViewPermissionRouter(t, s)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, GroupViewPermissionPath, nil))
		if w.Code != item.want {
			t.Fatal("actual redirect contract changed")
		}
		if item.want == 503 && (w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "") {
			t.Fatal("rejected redirect emitted native side effects")
		}
	}
}

func TestGroupViewPermissionEarlyEndRequiresZeroViewAnd200(t *testing.T) {
	for _, item := range []struct {
		status   int
		withView bool
		redirect string
		want     int
	}{{200, false, "", 200}, {403, false, "", 503}, {200, true, "", 503}, {200, false, "/wapindex.html?siteid=1000", 503}} {
		result := GroupViewPermissionResult{Status: item.status, Ended: true, RedirectURL: item.redirect}
		if item.withView {
			result.View = groupViewPermissionFixture("2")
		}
		s := &groupViewPermissionServiceFixture{result: result}
		r := groupViewPermissionRouter(t, s)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, GroupViewPermissionPath, nil))
		if w.Code != item.want || item.want == 200 && w.Body.Len() != 0 {
			t.Fatal("producer End synthesized a page or accepted private mixed state")
		}
	}
}

func TestGroupViewPermissionServiceFailureNotRetriedOrExposed(t *testing.T) {
	s := &groupViewPermissionServiceFixture{err: errors.New("PRIVATE-SENTINEL-DO-NOT-EXPOSE")}
	r := groupViewPermissionRouter(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, GroupViewPermissionPath, strings.NewReader("action=search")).WithContext(ctx)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 503 || s.submits != 1 || s.loads != 0 || s.ctx != ctx || strings.Contains(w.Body.String(), "PRIVATE-SENTINEL-DO-NOT-EXPOSE") {
		t.Fatal("service failure exposed private detail, changed context, retried or fell back")
	}
}
