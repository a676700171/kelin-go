package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPSmallTypeMod(c *gin.Context) error { return f.serve(c) }

func smallTypeModHTTPState(t *testing.T) *auth.WAPSmallTypeModState {
	t.Helper()
	s, err := auth.NewWAPSmallTypeModState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-mod"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	return s
}

func TestWAPSmallTypeModHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	for _, path := range []string{"/bbs/smalltypelist_mod.aspx", "/BBS/SmAlLtYpElIsT_MoD.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?id=103&action=display", strings.NewReader("subjectname=raw%2B&ordernum=-3&action=gomod"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "id=103&action=display" || string(body) != "subjectname=raw%2B&ordernum=-3&action=gomod" {
					t.Fatal("raw Mod transport changed")
				}
				c.Status(200)
				_, _ = c.Writer.WriteString("mod-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "mod-prefix" {
				t.Fatal(calls, w.Code, w.Body.String())
			}
			w = httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 503 {
				t.Fatal(w.Code)
			}
		}
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodPut, path, nil))
		if w.Code != 404 {
			t.Fatal(w.Code)
		}
	}
}

func TestWAPSmallTypeModHTTPSharedSessionLockedLazyRender(t *testing.T) {
	generated, resolves, renders := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager Mod DB")
	}}}
	s := smallTypeModHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadSmallTypeModHTTPWithHooks(h, s, &wapSmallTypeModHTTPHooks{
		Load: func(cur *auth.WAPSmallTypeModState, base auth.WAPHomepageSteps, p auth.WAPSmallTypeModPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 || p.NewBLL == nil || p.Update == nil || p.GetModel == nil || p.End == nil || p.IsCheckUserManager == nil {
				t.Fatal("shared Mod bindings", err)
			}
			return nil
		}, Render: func(cur *auth.WAPSmallTypeModState, p render.WAPSmallTypeModRenderSteps) (bool, error) {
			renders++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil || p.Int64Text == nil || p.WEB == nil || p.End == nil {
				t.Fatal("Mod renderer bindings")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("mod-transport"))
		},
	})
	if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "mod-transport" {
		t.Fatal(err, generated, resolves, renders, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPSmallTypeModHTTPActionBackURLAndIDBeforeGuestManager(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
	s := smallTypeModHTTPState(t)
	s.UserID = legacy.TextFromString("0")
	h, w := bookAdminTransportHTTP()
	var reads []string
	err := f.loadSmallTypeModHTTPWithHooks(h, s, &wapSmallTypeModHTTPHooks{Load: func(cur *auth.WAPSmallTypeModState, _ auth.WAPHomepageSteps, p auth.WAPSmallTypeModPageSteps) error {
		p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, k.String())
			if k.String() == "action" {
				return legacy.TextFromString("gomod"), nil
			}
			if k.String() != "id" {
				t.Fatal("guest Mod save field read")
			}
			return legacy.TextFromString("bad-id"), nil
		}
		p.QueryGet = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, "query:"+k.String())
			return legacy.Text{}, nil
		}
		p.FormGet = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, "form:"+k.String())
			return legacy.Text{}, nil
		}
		p.NewBLL = func(legacy.Text) (any, error) { t.Fatal("guest Mod provider"); return nil, nil }
		return auth.LoadWAPSmallTypeModPage(cur, p)
	}, Render: func(*auth.WAPSmallTypeModState, render.WAPSmallTypeModRenderSteps) (bool, error) {
		t.Fatal("guest Mod form")
		return false, nil
	}})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=admin%2fbasesitemodifywml.aspx%3fsiteid%3d1000&sid=same-sid"
	if err != nil || w.Code != 302 || w.Header().Get("Location") != want || strings.Join(reads, ",") != "action,query:backurl,form:backurl,id" || s.ID.String() != "bad-id" {
		t.Fatal(err, w.Code, w.Header(), reads)
	}
}

func TestWAPSmallTypeModHTTPBindingsUseSavedBLLWithoutFakeSave(t *testing.T) {
	resolves := 0
	runtime := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return &repository.WAPBLLConnection{}, nil
	}}
	f := LegacyFlow{WAPBLL: runtime}
	s := smallTypeModHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	p := f.bindSmallTypeModPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPSmallTypeModPageSteps{})
	owner, err := p.NewBLL(s.InstanceName)
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("Mod operation re-resolved the saved provider")
		return nil, nil
	}
	if _, err := p.GetModel(owner, 2147483648); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal("missing GetModel provider fabricated a model", err)
	}
	// Before rollout the binding remains pending; afterward nil-model failure
	// proves it reaches the saved DAL's original model-before-Open boundary.
	want := auth.ErrWAPSmallTypeListPending
	if smallTypeModNormalFlowVerified {
		want = legacy.ErrCLRNullString
	}
	if err := p.Update(owner, nil); !errors.Is(err, want) {
		t.Fatal("Mod rollout/model boundary changed", err)
	}
	if err := p.Update(owner, &auth.WAPSmallTypeModel{}); !errors.Is(err, auth.ErrWAPSmallTypeListPending) || resolves != 1 || s.INFO.String() == "MODOK" {
		t.Fatal("saved owner or missing-provider pending changed", err, resolves, s.INFO)
	}
}
