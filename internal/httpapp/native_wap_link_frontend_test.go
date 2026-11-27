package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeWAPLinkRoute struct{ method, path string }

func TestNativeWAPLinkFrontendDispatchesReturnWithSharedOwners(t *testing.T) {
	instance, closed := "kelinkWAP_Check", "1"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance, "KL_Close_IPtoCity": &closed})
	if err != nil {
		t.Fatal(err)
	}
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	sessions, err := NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) {
		calls++
		return "", errors.New("stop before link return database access")
	})
	if err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: db, Timeout: time.Second}
	flow := LegacyFlow{Users: users, WAPSettings: settings, WAPStatics: &WAPPageStatics{},
		WAPBLL: repository.NewWAPBLLRuntimeWithCommands(users, db, time.Now), WAPApplication: &auth.WAPApplicationState{},
		WAPCache: &auth.WAPCacheRuntime{}, Culture: &clrculture.Engine{}, Sessions: sessions, Now: time.Now}
	count, _, _ := nativeLinkCountServiceTest(t, "0", "1")
	for _, root := range []string{"", t.TempDir()} {
		frontend, err := NewNativeWAPLinkFrontend(flow, NativeWAPLinkOptions{}, count, count.binding, root)
		if err != nil {
			t.Fatal(err)
		}
		if root != "" && (frontend.returnLatest.Count != count || frontend.returnLatest.Binding != count.binding ||
			frontend.returnLatest.ApplicationRoot != root || frontend.returnLatest.Flow.WAPLinkPaths.Return != NativeWAPLinkReturnPath) {
			t.Fatal("latest return handler did not retain shared owners and native paths")
		}
		// Only the latest handler can reach the session factory.
		frontend.runtime.Sessions = nil
		engine := gin.New()
		if err := frontend.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		before := calls
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, NativeWAPLinkReturnPath+"?id=1000_73", nil))
		wantCalls := 0
		if root != "" {
			wantCalls = 1
		}
		if w.Code != http.StatusServiceUnavailable || calls-before != wantCalls {
			t.Fatalf("gourl root=%q status=%d session calls=%d", root, w.Code, calls-before)
		}
	}
}

func TestNativeWAPLinkFrontendDispatchesViewAndVoteToLatest(t *testing.T) {
	instance := "saved"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	store, err := NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) {
		calls++
		return "", errors.New("stop at latest session selection")
	})
	if err != nil {
		t.Fatal(err)
	}
	// Only the latest runtime has a session store. Neither SQL nor a listener is needed.
	frontend := &NativeWAPLinkFrontend{view: &WAPLinkViewLatestRuntime{
		configured: true,
		LegacySiteRuntime: &LegacySiteRuntime{WAPHomepageRuntime: WAPHomepageRuntime{
			LegacyFlow: LegacyFlow{WAPSettings: settings, Sessions: store},
		}},
	}}
	router := gin.New()
	if err := frontend.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	for i, route := range []nativeWAPLinkRoute{
		{http.MethodGet, NativeWAPLinkViewPath}, {http.MethodPost, NativeWAPLinkViewPath},
		{http.MethodGet, NativeWAPLinkVotePath},
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(route.method, route.path+"?id=73", nil))
		if calls != i+1 || recorder.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s %s: latest session calls=%d status=%d", route.method, route.path, calls, recorder.Code)
		}
	}
}

func TestNativeWAPLinkFrontendRegistersOnlyNativeMethodsAndPaths(t *testing.T) {
	engine := gin.New()
	frontend := &NativeWAPLinkFrontend{}
	if err := frontend.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	want := []nativeWAPLinkRoute{
		{method: http.MethodGet, path: NativeWAPLinkIndexPath},
		{method: http.MethodGet, path: NativeWAPLinkColumnPath},
		{method: http.MethodGet, path: NativeWAPLinkSearchPath},
		{method: http.MethodGet, path: NativeWAPLinkListPath},
		{method: http.MethodPost, path: NativeWAPLinkListPath},
		{method: http.MethodGet, path: NativeWAPLinkViewPath},
		{method: http.MethodPost, path: NativeWAPLinkViewPath},
		{method: http.MethodGet, path: NativeWAPLinkAddPath},
		{method: http.MethodPost, path: NativeWAPLinkAddPath},
		{method: http.MethodGet, path: NativeWAPLinkReturnPath},
		{method: http.MethodGet, path: NativeWAPLinkGoPath},
		{method: http.MethodGet, path: NativeWAPLinkVotePath},
		{method: http.MethodGet, path: NativeArticleGoodActionPath},
		{method: http.MethodPost, path: NativeArticleGoodActionPath},
	}
	got := make([]nativeWAPLinkRoute, 0, len(engine.Routes()))
	for _, route := range engine.Routes() {
		got = append(got, nativeWAPLinkRoute{method: route.Method, path: route.Path})
	}
	for _, routes := range [][]nativeWAPLinkRoute{got, want} {
		sort.Slice(routes, func(i, j int) bool {
			return routes[i].method+routes[i].path < routes[j].method+routes[j].path
		})
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("native WAP link routes = %#v, want %#v", got, want)
	}
	if err := frontend.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != len(want) {
		t.Fatal("second registration succeeded or changed the route set")
	}
}

func TestNativeWAPLinkFrontendRejectsCollisionAtomically(t *testing.T) {
	engine := gin.New()
	engine.GET(NativeWAPLinkListPath, func(*gin.Context) {})
	before := make([]nativeWAPLinkRoute, 0, len(engine.Routes()))
	for _, route := range engine.Routes() {
		before = append(before, nativeWAPLinkRoute{method: route.Method, path: route.Path})
	}
	frontend := &NativeWAPLinkFrontend{}
	if err := frontend.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("colliding native route was accepted")
	}
	got := make([]nativeWAPLinkRoute, 0, len(engine.Routes()))
	for _, route := range engine.Routes() {
		got = append(got, nativeWAPLinkRoute{method: route.Method, path: route.Path})
	}
	if !reflect.DeepEqual(got, before) {
		t.Fatalf("collision modified routes: got %#v, want %#v", got, before)
	}
}

func TestNativeWAPLinkFrontendRejectsColumnCollisionBeforePublishingChrome(t *testing.T) {
	engine := gin.New()
	engine.GET(NativeWAPLinkColumnPath, func(*gin.Context) {})
	owner := &nativeWAPLinkChromeOwner{}
	front := &NativeWAPLinkFrontend{runtime: WAPHomepageRuntime{LegacyFlow: LegacyFlow{WAPLinkChromeOwner: owner}}}
	if err := front.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 1 || owner.engine != nil || front.engine != nil {
		t.Fatal("column collision changed the tree or published shared chrome", err)
	}
}

func TestNativeWAPLinkFrontendDispatchesListToLatest(t *testing.T) {
	instance := "saved"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance})
	if err != nil {
		t.Fatal(err)
	}
	for _, validPaths := range []bool{false, true} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			calls := 0
			store, err := NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) { calls++; return "", errors.New("stop at latest list session") })
			if err != nil {
				t.Fatal(err)
			}
			flow := LegacyFlow{WAPSettings: settings, Sessions: store}
			if validPaths {
				flow.WAPLinkPaths = auth.WAPLinkPagePaths{List: NativeWAPLinkListPath, Search: NativeWAPLinkSearchPath, View: NativeWAPLinkViewPath, Add: NativeWAPLinkAddPath, Home: "/"}
			}
			frontend := &NativeWAPLinkFrontend{runtime: WAPHomepageRuntime{LegacyFlow: flow}}
			router := gin.New()
			if err := frontend.RegisterNativeRoutes(router); err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(method, NativeWAPLinkListPath+"?buju=16", nil))
			wantCalls := 0
			if validPaths {
				wantCalls = 1
			}
			if recorder.Code != http.StatusServiceUnavailable || calls != wantCalls {
				t.Fatalf("latest list %s nativePaths=%v calls=%d status=%d", method, validPaths, calls, recorder.Code)
			}
		}
	}
}

func TestNativeWAPLinkFrontendRejectsArticleCollisionAtomically(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		engine := gin.New()
		engine.Handle(method, NativeArticleGoodActionPath, func(*gin.Context) {})
		frontend := &NativeWAPLinkFrontend{}
		if err := frontend.RegisterNativeRoutes(engine); err == nil {
			t.Fatal("article action collision accepted")
		}
		if len(engine.Routes()) != 1 || frontend.engine != nil {
			t.Fatal("article collision partially mounted native routes")
		}
	}
}

func TestNativeWAPLinkFrontendMountsRealArticleGoodAction(t *testing.T) {
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	frontend := &NativeWAPLinkFrontend{runtime: WAPHomepageRuntime{LegacyFlow: LegacyFlow{WAPSettings: settings}}}
	engine := gin.New()
	if err := frontend.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(method, NativeArticleGoodActionPath+"?type=bad&id=0", nil))
		if w.Code != http.StatusOK || w.Body.Len() != 0 {
			t.Fatal("native article route failed original unknown-type response", method, w.Code, w.Body.String())
		}
	}
}
