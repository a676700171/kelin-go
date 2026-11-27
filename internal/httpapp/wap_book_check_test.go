package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type bookCheckDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f bookCheckDispatchFlow) ServeWAPBookCheck(c *gin.Context) error { return f.serve(c) }

func TestWAPBookCheckRouterRawMethodsCasingAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/book_view_check.aspx", "/BBS/BOOK_VIEW_CHECK.ASPX", "/%62bs/Book_View_check.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=GoMod&id=7", strings.NewReader("action=gomod&id=8&sid=raw%2Bsid"))
			called := 0
			flow := bookCheckDispatchFlow{serve: func(c *gin.Context) error {
				called++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || r.URL.RawQuery != "action=GoMod&id=7" || string(body) != "action=gomod&id=8&sid=raw%2Bsid" {
					t.Fatal("content checking raw request changed", err)
				}
				c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("checking-prefix")
				return errors.New("later original edge")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
			if called != 1 || w.Code != 200 || w.Body.String() != "checking-prefix" || len(w.Header().Values("Set-Cookie")) != 2 {
				t.Fatal(path, method, called, w.Code, w.Body.String())
			}
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		w := httptest.NewRecorder()
		flow := bookCheckDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unsupported method dispatched"); return nil }}
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/BOOK_VIEW_CHECK.ASPX", nil))
		if w.Code != 404 {
			t.Fatal(method, w.Code)
		}
	}
	w := httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_check.aspx", nil))
	if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestWAPBookCheckTransportSharedFrameSessionLockAndPendingWrite(t *testing.T) {
	generated, resolves := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("unexpected eager content checking DB")
	}}}
	h, result := bookAdminTransportHTTP()
	s, err := auth.NewWAPBookCheckState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	frame, events := s.WAPLoadBodyState, []string{}
	err = f.loadBookCheckHTTPWithHooks(h, s, &wapBookCheckHTTPHooks{
		Load: func(current *auth.WAPBookCheckState, base auth.WAPHomepageSteps, p auth.WAPBookCheckPageSteps) error {
			events = append(events, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || current.WAPLoadBodyState != frame || p.CheckManager == nil || p.NewBLL == nil || p.GetModel == nil || p.Lower == nil || p.ShowTip == nil || p.RequestValue == nil || p.Update == nil || p.IsPending == nil || p.ExceptionText == nil || resolves != 0 {
				t.Fatal("missing/eager content checking bindings")
			}
			input, e := base.Input.SID.Session()
			if e != nil {
				return e
			}
			tail, e := base.Completion.Tail.Session()
			if e != nil || input != tail {
				t.Fatal("content checking Session owner changed", e)
			}
			if e := p.Update(struct{}{}, current.Book); !errors.Is(e, auth.ErrWAPBookCheckPending) || resolves != 0 || bookCheckNormalFlowVerified {
				t.Fatal("unaccepted content checking activated", e)
			}
			return nil
		},
		Render: func(current *auth.WAPBookCheckState, p render.WAPBookCheckRenderSteps) (bool, error) {
			events = append(events, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || current.WAPLoadBodyState != frame || p.Response == nil || p.Top == nil || p.Down == nil || p.WEB == nil || p.Convert == nil || p.End == nil || p.Clear == nil || resolves != 0 {
				t.Fatal("content checking chrome/frame changed")
			}
			output, e := p.Response()
			if e != nil {
				return false, e
			}
			return false, output(legacy.TextFromString("transport-only"))
		},
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	if err != nil || !reflect.DeepEqual(events, []string{"load", "render"}) || generated != 1 || resolves != 0 || result.Body.String() != "transport-only" || !h.ended || len(result.Header().Values("Set-Cookie")) != 1 {
		t.Fatal(err, events, generated, resolves, result.Body.String())
	}
}

func TestWAPBookCheckActualGuestReadsPostThenManager(t *testing.T) {
	text := legacy.TextFromString
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	h, result := bookAdminTransportHTTP()
	s, _ := auth.NewWAPBookCheckState(func(legacy.Text) (legacy.Text, error) { return text("saved"), nil })
	lookups := 0
	err := f.loadBookCheckHTTPWithHooks(h, s, &wapBookCheckHTTPHooks{
		Load: func(current *auth.WAPBookCheckState, _ auth.WAPHomepageSteps, p auth.WAPBookCheckPageSteps) error {
			current.UserID, current.SiteID, current.ClassID, current.SID, current.HTTPStart = text("0"), text("1000"), text("0"), text("guest-sid"), text("http://wap.site.test/")
			current.Class = &auth.WAPClassModel{Admin: text("23")}
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				return text(map[string]string{"action": "", "id": "101", "lpage": "2"}[name.String()]), nil
			}
			p.NewBLL = func(instance legacy.Text) (any, error) {
				if instance.String() != "saved" {
					t.Fatal(instance)
				}
				return current, nil
			}
			p.GetModel = func(owner any, id int64) (*auth.WAPBBSModel, error) {
				lookups++
				if owner != current || id != 101 {
					t.Fatal(owner, id)
				}
				// The original has neither a site gate nor an author exemption here.
				return &auth.WAPBBSModel{ID: 101, UserID: 9999, BookClassID: 0, BookPub: text("0")}, nil
			}
			return auth.LoadWAPBookCheckPage(current, p)
		},
		Render: func(*auth.WAPBookCheckState, render.WAPBookCheckRenderSteps) (bool, error) {
			t.Fatal("guest reached content checking renderer")
			return false, nil
		},
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=0&backurl=bbs%2fbook_view.aspx%3fsiteid%3d1000%26classid%3d0%26id%3d101%26lpage%3d2&sid=guest-sid"
	if err != nil || lookups != 1 || result.Code != 302 || result.Header().Get("Location") != want || !h.ended {
		t.Fatal(err, lookups, result.Code, result.Header())
	}
}

func TestWAPBookCheckTransportConstructorAndEnd(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := f.ServeWAPBookCheck(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal(err, generated)
	}
	if err := (LegacyFlow{}).loadBookCheckHTTPWithHooks(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := (LegacyFlow{}).loadBookCheckHTTPWithHooks(nil, &auth.WAPBookCheckState{}, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, stage := range []string{"load-end", "render-end", "render-error"} {
		flow := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		s, _ := auth.NewWAPBookCheckState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
		h, result := bookAdminTransportHTTP()
		marker, renders := errors.New("later edge"), 0
		err := flow.loadBookCheckHTTPWithHooks(h, s, &wapBookCheckHTTPHooks{
			Load: func(_ *auth.WAPBookCheckState, _ auth.WAPHomepageSteps, _ auth.WAPBookCheckPageSteps) error {
				if stage != "load-end" {
					return nil
				}
				if err := h.Write(legacy.TextFromString("prefix")); err != nil {
					return err
				}
				return h.End()
			},
			Render: func(_ *auth.WAPBookCheckState, p render.WAPBookCheckRenderSteps) (bool, error) {
				renders++
				if err := h.Write(legacy.TextFromString("prefix")); err != nil {
					return false, err
				}
				if stage == "render-end" {
					return false, p.End()
				}
				if err := h.Flush(); err != nil {
					return false, err
				}
				return false, marker
			},
		})
		if stage == "render-error" && !errors.Is(err, marker) || stage != "render-error" && err != nil || stage == "load-end" && renders != 0 || stage != "load-end" && renders != 1 || result.Body.String() != "prefix" {
			t.Fatal(stage, err, renders, result.Body.String())
		}
		bookListLifecycleLocked(t, flow.Sessions, false)
	}
}

func TestWAPBookCheckBindingSavedCustomWriteAndPendingScope(t *testing.T) {
	s, _ := auth.NewWAPBookCheckState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	marker, owner, calls := errors.New("saved custom checking"), new(int), 0
	p := (LegacyFlow{}).bindBookCheckPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookCheckPageSteps{
		Update: func(got any, model *auth.WAPBBSModel) error {
			calls++
			if got != owner || model != s.Book {
				t.Fatal("saved content checking receiver changed")
			}
			return marker
		},
	})
	if err := p.Update(owner, s.Book); !errors.Is(err, marker) || calls != 1 {
		t.Fatal(err, calls)
	}
	for _, err := range []error{auth.ErrWAPBookCheckPending, repository.ErrWAPBBSUpdateStoragePending, ErrWAPHomepageResponseEnded} {
		if !p.IsPending(err) {
			t.Fatal("content checking pending mapped as native exception", err)
		}
	}
	if _, err := p.ExceptionText(marker); !errors.Is(err, auth.ErrWAPBookCheckPending) {
		t.Fatal(err)
	}
}
