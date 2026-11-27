package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type bookDelDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f bookDelDispatchFlow) ServeWAPBookDel(c *gin.Context) error { return f.serve(c) }

func TestWAPBookDelRouterRawMethodsCasingAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/book_view_del.aspx", "/BBS/BOOK_VIEW_DEL.ASPX", "/%62bs/Book_View_del.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=Del_1&id=7", strings.NewReader("action=godel&id=8&sub=0"))
			called := 0
			flow := bookDelDispatchFlow{serve: func(c *gin.Context) error {
				called++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || r.URL.RawQuery != "action=Del_1&id=7" || string(body) != "action=godel&id=8&sub=0" {
					t.Fatal("delete raw request changed", err)
				}
				c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("delete-prefix")
				return errors.New("later original edge")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
			if called != 1 || w.Code != 200 || w.Body.String() != "delete-prefix" || len(w.Header().Values("Set-Cookie")) != 2 {
				t.Fatal(path, method, called, w.Code, w.Body.String())
			}
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		w := httptest.NewRecorder()
		flow := bookDelDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unsupported method dispatched"); return nil }}
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/BOOK_VIEW_DEL.ASPX", nil))
		if w.Code != 404 {
			t.Fatal(method, w.Code)
		}
	}
	w := httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_del.aspx", nil))
	if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestWAPBookDelTransportSharedFrameLockAndPendingWrite(t *testing.T) {
	generated, resolves := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("unexpected eager delete DB")
	}}}
	h, result := bookAdminTransportHTTP()
	s, err := auth.NewWAPBookDelState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	frame, events := s.WAPLoadBodyState, []string{}
	err = f.loadBookDelHTTPWithHooks(h, s, &wapBookDelHTTPHooks{
		Load: func(current *auth.WAPBookDelState, base auth.WAPHomepageSteps, p auth.WAPBookDelPageSteps) error {
			events = append(events, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || current.WAPLoadBodyState != frame || p.IsLogin == nil || p.NeedPassWordToAdmin == nil || p.CheckManager == nil || p.ManagerAllowed == nil || p.SiteDefault == nil || p.Lang == nil || p.ClearTemp == nil || p.ClearCache == nil || p.NewBLL == nil || p.GetModel == nil || p.SiteText == nil || p.MoneyRegular == nil || p.LevelRegular == nil || p.Now == nil || p.FormatGeneral == nil || resolves != 0 {
				t.Fatal("missing/eager delete bindings")
			}
			input, e := base.Input.SID.Session()
			if e != nil {
				return e
			}
			tail, e := base.Completion.Tail.Session()
			if e != nil || input != tail {
				t.Fatal("delete Session owner changed", e)
			}
			if e := p.UpdateSQL(struct{}{}, legacy.TextFromString("not executed")); !errors.Is(e, auth.ErrWAPBookDelPending) || resolves != 0 || bookDelNormalFlowVerified {
				t.Fatal("unaccepted delete activated", e)
			}
			return nil
		},
		Render: func(current *auth.WAPBookDelState, p render.WAPBookDelRenderSteps) (bool, error) {
			events = append(events, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || current.WAPLoadBodyState != frame || p.Response == nil || p.Top == nil || p.Down == nil || p.WEB == nil || p.Convert == nil || p.End == nil || p.Clear == nil || resolves != 0 {
				t.Fatal("delete chrome/frame changed")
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

func TestWAPBookDelActualGuestStopsAtOriginalLogin(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	h, result := bookAdminTransportHTTP()
	s, _ := auth.NewWAPBookDelState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	err := f.loadBookDelHTTPWithHooks(h, s, &wapBookDelHTTPHooks{
		Load: func(current *auth.WAPBookDelState, _ auth.WAPHomepageSteps, p auth.WAPBookDelPageSteps) error {
			current.UserID, current.SiteID, current.ClassID, current.SID, current.HTTPStart = legacy.TextFromString("0"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("guest-sid"), legacy.TextFromString("http://wap.site.test/")
			return p.IsLogin(current.UserID, legacy.TextFromString("bbs/book_view_admin.aspx?siteid=1000&amp;id=101"))
		},
		Render: func(*auth.WAPBookDelState, render.WAPBookDelRenderSteps) (bool, error) {
			t.Fatal("guest rendered delete")
			return false, nil
		},
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_view_admin.aspx%3fsiteid%3d1000%26id%3d101&sid=guest-sid"
	if err != nil || result.Code != 302 || result.Header().Get("Location") != want || !h.ended {
		t.Fatal(err, result.Code, result.Header())
	}
}

func TestWAPBookDelBindingCustomWriteAndPendingScope(t *testing.T) {
	s, _ := auth.NewWAPBookDelState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	calls := 0
	marker := errors.New("saved custom delete write")
	p := (LegacyFlow{}).bindBookDelPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookDelPageSteps{WAPBookEndPageSteps: auth.WAPBookEndPageSteps{UpdateSQL: func(owner any, source legacy.Text) error {
		calls++
		if owner != s || source.String() != "source" {
			t.Fatal("custom delete receiver changed")
		}
		return marker
	}}})
	if err := p.UpdateSQL(s, legacy.TextFromString("source")); !errors.Is(err, marker) || calls != 1 {
		t.Fatal(err, calls)
	}
	for _, err := range []error{auth.ErrWAPBookDelPending, repository.ErrWAPBookDelWritePending, auth.ErrWapIndexEditPending, ErrWAPHomepageResponseEnded} {
		if !p.IsPending(err) {
			t.Fatal("delete pending mapped as native exception", err)
		}
	}
}

func TestWAPBookDelBindingOriginalCultureAndLiveManager(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("original NLS table supplied by the full engineering gate")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{Culture: engine}
	h, _ := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/BBS/BOOK_VIEW_DEL.ASPX"
	s, _ := auth.NewWAPBookDelState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	s.UserID, s.User = legacy.TextFromString("23"), &auth.WAPUserModel{ManagerLevel: legacy.TextFromString("02")}
	p := f.bindBookDelPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBookDelPageSteps{})
	if allowed, err := p.ManagerAllowed(legacy.TextFromString("02"), legacy.TextFromString("0")); allowed || err != nil {
		t.Fatal("ordinary member became pending or a manager", allowed, err)
	}
	if allowed, err := p.ManagerAllowed(legacy.TextFromString("02"), legacy.TextFromString("23")); !allowed || err != nil {
		t.Fatal("class administrator early return lost", allowed, err)
	}
	s.User.(*auth.WAPUserModel).ManagerLevel = legacy.TextFromString("04")
	if allowed, err := p.ManagerAllowed(legacy.TextFromString("04"), legacy.TextFromString("0")); !allowed || err != nil {
		t.Fatal("live manager/path/culture binding lost", allowed, err)
	}
	h.context.Request.URL.Path = "/admin/index.aspx"
	if allowed, err := p.ManagerAllowed(legacy.TextFromString("04"), legacy.TextFromString("0")); allowed || err != nil {
		t.Fatal("manager URL became cached or ignored", allowed, err)
	}
}
