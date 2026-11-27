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

func (f profileDispatchFlow) ServeWAPMessageList(c *gin.Context) error     { return f.serve(c) }
func (f profileDispatchFlow) ServeWAPMessageListView(c *gin.Context) error { return f.serve(c) }

func TestWAPPrivateMessageRouterRawMethodsAndCasing(t *testing.T) {
	previous := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(previous)
	for _, page := range []string{"/bbs/messagelist.aspx", "/bbs/messagelist_view.aspx"} {
		for _, path := range []string{page, strings.ToUpper(page)} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?id=5&sid=raw", strings.NewReader("action=other"))
				calls := 0
				flow := profileDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					body, _ := io.ReadAll(c.Request.Body)
					if c.Request != r || r.URL.Path != path || r.URL.RawQuery != "id=5&sid=raw" || string(body) != "action=other" {
						t.Fatal("raw request altered")
					}
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("message-prefix")
					return errors.New("after output")
				}}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "message-prefix" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			w := httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, page, nil))
			want := 503
			if method == http.MethodPut {
				want = 404
			}
			if w.Code != want {
				t.Fatal(page, method, w.Code)
			}
		}
	}
}

func TestWAPPrivateMessageTransportSameSessionAndFrame(t *testing.T) {
	for _, view := range []bool{false, true} {
		generated, rendered, resolves := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("eager DB")
		}}}
		h, w := bookAdminTransportHTTP()
		check := func(frame *auth.WAPLoadBodyState, base auth.WAPHomepageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || frame == nil || resolves != 0 {
				t.Fatal("frame/session/DB", err, resolves)
			}
			return nil
		}
		write := func(p render.WAPPrivateMessageRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.Response == nil || p.Top == nil || p.Down == nil || p.GetLang == nil || p.Convert == nil || p.WEB == nil {
				t.Fatal("render bindings")
			}
			writer, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, writer(legacy.TextFromString("message-transport"))
		}
		var err error
		if view {
			s, _ := auth.NewWAPMessageListViewState(f.WAPSettings.GetAppString)
			err = f.loadMessageListViewHTTPWithHooks(h, s, &wapMessageListViewHTTPHooks{Load: func(cur *auth.WAPMessageListViewState, base auth.WAPHomepageSteps, p auth.WAPMessageListViewPageSteps) error {
				if cur != s || p.RequestValue == nil || p.QueryGet == nil || p.FormGet == nil || p.URLDecode == nil || p.URLtoWAP == nil || p.IsLogin == nil || p.NewMessageBLL == nil || p.GetModel == nil || p.GetList == nil || p.UpdateSQL == nil || p.ShowTip == nil || p.GetLang == nil {
					t.Fatal("view bindings")
				}
				return check(s.WAPLoadBodyState, base)
			}, Render: func(cur *auth.WAPMessageListViewState, p render.WAPMessageListViewRenderSteps) (bool, error) {
				if cur != s {
					t.Fatal("render state")
				}
				return write(p)
			}})
		} else {
			s, _ := auth.NewWAPMessageListState(f.WAPSettings.GetAppString)
			err = f.loadMessageListHTTPWithHooks(h, s, &wapMessageListHTTPHooks{Load: func(cur *auth.WAPMessageListState, base auth.WAPHomepageSteps, p auth.WAPMessageListPageSteps) error {
				if cur != s || p.RequestValue == nil || p.QueryGet == nil || p.FormGet == nil || p.URLDecode == nil || p.URLtoWAP == nil || p.IsLogin == nil || p.NewMessageBLL == nil || p.Count == nil || p.GetList == nil || p.SiteNumber == nil || p.CheckCurrentPage == nil || p.LinkTOP == nil || p.Link == nil {
					t.Fatal("list bindings")
				}
				if !p.IsPending(repository.ErrWAPPrivateMessageStoragePending) {
					t.Fatal("storage pending hidden")
				}
				return check(s.WAPLoadBodyState, base)
			}, Render: func(cur *auth.WAPMessageListState, p render.WAPMessageListRenderSteps) (bool, error) {
				if cur != s {
					t.Fatal("render state")
				}
				return write(p)
			}})
		}
		if err != nil || generated != 1 || rendered != 1 || resolves != 0 || w.Code != 200 || w.Body.String() != "message-transport" {
			t.Fatal(view, err, generated, rendered, resolves, w.Code, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPPrivateMessageUncapturedExceptionNotFakeSuccess(t *testing.T) {
	s, _ := auth.NewWAPMessageListState(bookReplySettings(t).GetAppString)
	h, _ := bookAdminTransportHTTP()
	p := (LegacyFlow{}).bindMessageListPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPMessageListPageSteps{})
	failure := errors.New("native failure")
	if _, err := p.ExceptionText(failure); !errors.Is(err, auth.ErrWAPMessageListPending) || !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := p.GetList(struct{}{}, 10, 1, legacy.Text{}, legacy.Text{}, legacy.Text{}, 0, 1); !errors.Is(err, repository.ErrWAPPrivateMessageStoragePending) {
		t.Fatal(err)
	}
}
