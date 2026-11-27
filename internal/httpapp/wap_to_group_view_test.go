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

func (f profileDispatchFlow) ServeWAPToGroupView(c *gin.Context) error { return f.serve(c) }

func toGroupViewHTTPState(t *testing.T) *auth.WAPToGroupViewState {
	t.Helper()
	s, err := auth.NewWAPToGroupViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-group"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	return s
}

func TestWAPToGroupViewHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/toGroupView.aspx", "/BBS/ToGrOuPvIeW.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?toid=7&page=2&action=class", strings.NewReader("toid=007&page=3&aciont=search"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "toid=7&page=2&action=class" || string(body) != "toid=007&page=3&aciont=search" {
					t.Fatal("group view raw request changed")
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("group-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "group-prefix" {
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

func TestWAPToGroupViewHTTPSharedSessionLockedAndLazyBindings(t *testing.T) {
	generated, resolves, renders := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager group provider")
	}}}
	s := toGroupViewHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadToGroupViewHTTPWithHooks(h, s, &wapToGroupViewHTTPHooks{
		Load: func(cur *auth.WAPToGroupViewState, base auth.WAPHomepageSteps, p auth.WAPToGroupViewPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 || p.RequestValue == nil || p.NewSmallTypeBLL == nil || p.NewClassBLL == nil || p.GetListCount == nil || p.GetListVo == nil || p.SiteNumber == nil {
				t.Fatal("group shared/lazy binding", err)
			}
			return nil
		},
		Render: func(cur *auth.WAPToGroupViewState, p render.WAPToGroupViewRenderSteps) (bool, error) {
			renders++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil || p.WEB == nil || p.End == nil || p.ShowImg == nil || p.Int64Text == nil {
				t.Fatal("group renderer binding")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("group-transport"))
		},
	})
	if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "group-transport" {
		t.Fatal(err, generated, resolves, renders, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPToGroupViewHTTPGuestPageDoesNotAddManagerGate(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
	s := toGroupViewHTTPState(t)
	s.User, s.UserID = nil, legacy.TextFromString("0")
	h, w := bookAdminTransportHTTP()
	counts, lists := 0, 0
	err := f.loadToGroupViewHTTPWithHooks(h, s, &wapToGroupViewHTTPHooks{
		Load: func(cur *auth.WAPToGroupViewState, _ auth.WAPHomepageSteps, p auth.WAPToGroupViewPageSteps) error {
			p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
				if k.String() == "action" {
					return legacy.TextFromString("unknown-action"), nil
				}
				return legacy.Text{}, nil
			}
			p.NewSmallTypeBLL = func(legacy.Text) (any, error) { return "saved-small", nil }
			p.GetSmallTypes = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*auth.WAPSmallTypeList, error) {
				return nil, nil
			}
			p.SiteNumber = func(any, string) (int64, error) { return 10, nil }
			p.NewClassBLL = func(legacy.Text) (any, error) { return "saved-class", nil }
			p.GetListCount = func(owner any, _ legacy.Text) (int32, error) {
				counts++
				if owner != "saved-class" {
					t.Fatal("class receiver substituted")
				}
				return 0, nil
			}
			p.GetListVo = func(owner any, _, page int64, _, _, _ legacy.Text, total int64, _ int32) (*auth.WAPClassList, error) {
				lists++
				if owner != "saved-class" || page != 0 || total != 0 {
					t.Fatal("zero count/source page changed")
				}
				return nil, nil
			}
			return auth.LoadWAPToGroupViewPage(cur, p)
		}, Render: func(cur *auth.WAPToGroupViewState, p render.WAPToGroupViewRenderSteps) (bool, error) {
			if cur.Index != -10 || cur.ToID.String() != "" {
				t.Fatal("guest view state changed")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("controlled-guest-class-list"))
		},
	})
	if err != nil || counts != 1 || lists != 1 || w.Body.String() != "controlled-guest-class-list" {
		t.Fatal("new manager gate preempted original read", err, counts, lists, w.Body.String())
	}
}

func TestWAPToGroupViewHTTPUnacceptedClassStorageDoesNotFakeEmptyPage(t *testing.T) {
	resolves, renders := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return &repository.WAPBLLConnection{}, nil
	}}}
	s := toGroupViewHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadToGroupViewHTTPWithHooks(h, s, &wapToGroupViewHTTPHooks{
		Load: func(cur *auth.WAPToGroupViewState, _ auth.WAPHomepageSteps, p auth.WAPToGroupViewPageSteps) error {
			p.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }
			p.NewSmallTypeBLL = func(legacy.Text) (any, error) { return "controlled-small", nil }
			p.GetSmallTypes = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*auth.WAPSmallTypeList, error) {
				return nil, nil
			}
			p.SiteNumber = func(any, string) (int64, error) { return 10, nil }
			return auth.LoadWAPToGroupViewPage(cur, p)
		}, Render: func(*auth.WAPToGroupViewState, render.WAPToGroupViewRenderSteps) (bool, error) {
			renders++
			return false, nil
		},
	})
	if !errors.Is(err, auth.ErrWAPToGroupViewClassPending) || resolves != 1 || renders != 0 || s.List != nil || s.ERROR.String() != "" || w.Body.Len() != 0 {
		t.Fatal("pending storage produced a fake empty page", err, resolves, renders, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPToGroupViewHTTPConstructorAndTypedReceiverBoundaries(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := f.ServeWAPToGroupView(c); !errors.Is(err, auth.ErrWAPToGroupViewPending) || generated != 0 || w.Body.Len() != 0 {
		t.Fatal(err, generated)
	}
	if err := (LegacyFlow{}).loadToGroupViewHTTPWithHooks(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	f.LegacyFlow.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { return &repository.WAPBLLConnection{}, nil }}
	s := toGroupViewHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	p := f.LegacyFlow.bindToGroupViewPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPToGroupViewPageSteps{})
	if _, err := p.GetListCount(nil, legacy.Text{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := p.GetListCount("wrong", legacy.Text{}); !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
		t.Fatal(err)
	}
}
