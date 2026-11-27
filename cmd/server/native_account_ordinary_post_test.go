package main

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

type ordinaryPostMainTestService struct{ calls *int }

func (s ordinaryPostMainTestService) LoadBookViewAddPage(context.Context, *http.Request) (frontend.BookViewAddResult, error) {
	(*s.calls)++
	return frontend.BookViewAddResult{}, errors.New("page must not run during route/entry lookup")
}
func (s ordinaryPostMainTestService) SubmitBookViewAddPage(context.Context, *http.Request) (frontend.BookViewAddResult, error) {
	(*s.calls)++
	return frontend.BookViewAddResult{}, errors.New("submit must not run during route/entry lookup")
}

type ordinaryPostMainReadOnly struct{}

type ordinaryPostMainWithGuide struct{ ordinaryPostMainTestService }

func (s ordinaryPostMainWithGuide) LoadBookViewUBBPage(_ context.Context, r *http.Request) (frontend.BookViewUBBView, []string, int, error) {
	(*s.calls)++
	q := r.URL.Query()
	back, _, home, err := frontend.BookViewUBBLinks(q.Get("siteid"), q.Get("classid"), q.Get("page"))
	return frontend.BookViewUBBView{
		PageContext: frontend.PageContext{SiteID: q.Get("siteid"), ClassID: q.Get("classid"), Lang: "0"},
		Back:        back, Home: home, Page: q.Get("page"),
	}, nil, http.StatusOK, err
}

func (ordinaryPostMainReadOnly) LoadBookViewAddPage(context.Context, *http.Request) (frontend.BookViewAddResult, error) {
	return frontend.BookViewAddResult{}, errors.New("readonly fixture")
}
func ordinaryPostMainTestRegistrar(t *testing.T, calls *int) *nativeAccountOrdinaryPostRegistrar {
	t.Helper()
	front, err := frontend.NewBookViewAddFrontend(ordinaryPostMainWithGuide{ordinaryPostMainTestService{calls: calls}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := newNativeAccountOrdinaryPostRegistrar(front)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeOrdinaryPostMainRequiresRealFactoryInputsAndActualSubmitPair(t *testing.T) {
	if _, err := nativeAccountOrdinaryPostRoutes(httpapp.NativeMemberPages{}, repository.NativeAdminDirectPool{}, nil, nil, nil, nil, "", nil); err == nil {
		t.Fatal("missing actual factory dependencies accepted")
	}
	if _, err := newNativeAccountOrdinaryPostRegistrar(nil); err == nil {
		t.Fatal("nil frontend accepted")
	}
	front, err := frontend.NewBookViewAddFrontend(ordinaryPostMainReadOnly{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := newNativeAccountOrdinaryPostRegistrar(front)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := r.RegisterNativeRoutes(engine); err == nil || r.active() || len(engine.Routes()) != 0 {
		t.Fatal("read-only frontend published a fake writable owner")
	}
}

func TestNativeOrdinaryPostMainRegistersActualStandaloneAndSharedWithoutPageCalls(t *testing.T) {
	for _, shared := range []bool{false, true} {
		calls := 0
		r := ordinaryPostMainTestRegistrar(t, &calls)
		engine := rankRulesMainTestEngine()
		if shared {
			rank := rankRulesMainTestRegistrar(t)
			if err := rank.RegisterNativeRoutes(engine); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		if !r.active() || !nativeAccountOrdinaryPostRoutesExact(engine) {
			t.Fatal("ordinary post GET/POST/assets not actually owned")
		}
		before := len(engine.Routes())
		if err := r.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != before {
			t.Fatal("replay committed routes")
		}
		if calls != 0 {
			t.Fatal("route registration performed publishing")
		}
	}
}

func TestNativeOrdinaryPostMainRequiresGuideBeforePublishingEditor(t *testing.T) {
	calls := 0
	front, err := frontend.NewBookViewAddFrontend(ordinaryPostMainTestService{calls: &calls})
	if err != nil {
		t.Fatal(err)
	}
	r, err := newNativeAccountOrdinaryPostRegistrar(front)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := r.RegisterNativeRoutes(engine); err == nil || r.active() || len(engine.Routes()) != 0 || calls != 0 {
		t.Fatal("editor without a guide published routes or ran a page")
	}
}

func TestNativeOrdinaryPostMainGuideGETRendersReturnToEditor(t *testing.T) {
	calls := 0
	r := ordinaryPostMainTestRegistrar(t, &calls)
	engine := gin.New()
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	back, help, _, err := frontend.BookViewUBBLinks("1000", "12", "3")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, help, nil))
	if w.Code != http.StatusOK || calls != 1 || !strings.Contains(html.UnescapeString(w.Body.String()), `href="`+back+`"`) {
		t.Fatalf("guide GET: status=%d page calls=%d, expected editor return link", w.Code, calls)
	}
	w = httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, help, nil))
	if w.Code != http.StatusNotFound || calls != 1 {
		t.Fatalf("guide POST: status=%d page calls=%d", w.Code, calls)
	}
}

func TestNativeOrdinaryPostMainRejectsForeignPartialAndCollidingOwnersAtomically(t *testing.T) {
	noop := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	for _, fixture := range []string{"partial", "foreign", "asset-post", "own-get", "own-put", "guide-get", "guide-post", "wildcard"} {
		calls := 0
		r := ordinaryPostMainTestRegistrar(t, &calls)
		engine := gin.New()
		switch fixture {
		case "partial":
			engine.GET(frontend.StylesheetPath, noop)
		case "foreign":
			for _, path := range []string{frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath} {
				engine.GET(path, noop)
			}
		case "asset-post":
			engine.POST(frontend.StylesheetPath, noop)
		case "own-get":
			engine.GET(frontend.BookViewAddPath, noop)
		case "own-put":
			engine.PUT(frontend.BookViewAddPath, noop)
		case "guide-get":
			engine.GET(frontend.BookViewUBBPath, noop)
		case "guide-post":
			engine.POST(frontend.BookViewUBBPath, noop)
		case "wildcard":
			engine.GET("/bbs/*other", noop)
		}
		before := len(engine.Routes())
		if err := r.RegisterNativeRoutes(engine); err == nil || r.active() || len(engine.Routes()) != before {
			t.Fatalf("foreign state fell back or mutated: %s", fixture)
		}
		if calls != 0 {
			t.Fatal("rejected registration called page/submit")
		}
	}
}

func TestNativeOrdinaryPostMainEntryWaitsForRealOwnerAndPreservesOriginalContext(t *testing.T) {
	calls := 0
	r := ordinaryPostMainTestRegistrar(t, &calls)
	targets := nativeAccountOrdinaryPostTargets{Routes: &r}
	page := frontend.PageContext{SiteID: "1000", ClassID: "12", SID: "private-test"}
	if got, err := targets.ResolveNativeForumPostTarget(context.Background(), page, "3"); err == nil || got != "" {
		t.Fatal("unmounted post entry clickable")
	}
	if err := r.RegisterNativeRoutes(gin.New()); err != nil {
		t.Fatal(err)
	}
	got, err := targets.ResolveNativeForumPostTarget(context.Background(), page, "3")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil || u.Path != frontend.BookViewAddPath || len(u.Query()) != 3 || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "12" || u.Query().Get("page") != "3" || u.Query().Has("sid") || u.Query().Has("csrf") || u.Query().Has("action") {
		t.Fatal("post entry rewrote scope or leaked body/identity fields")
	}
	for _, value := range []string{"0", "00", "-1", "other"} {
		page.ClassID = value
		if got, err := targets.ResolveNativeForumPostTarget(context.Background(), page, "3"); err == nil || got != "" {
			t.Fatal("invalid forum child scope accepted")
		}
	}
	if calls != 0 {
		t.Fatal("entry lookup published a post")
	}
}
