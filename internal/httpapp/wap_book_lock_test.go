package httpapp

import (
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

type bookLockDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f bookLockDispatchFlow) ServeWAPBookLock(c *gin.Context) error { return f.serve(c) }

func TestWAPBookLockRouterRawMethodsCasingAndCommittedPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/book_view_lock.aspx", "/BBS/BOOK_VIEW_LOCK.ASPX", "/bbs/Book_View_lock.aspx", "/%62bs/book_view_lock.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=go&id=7&tops=1", strings.NewReader("action=gomod&id=8&whylock=raw"))
			called := 0
			flow := bookLockDispatchFlow{serve: func(c *gin.Context) error {
				called++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || c.Request.URL.RawQuery != "action=go&id=7&tops=1" || string(body) != "action=gomod&id=8&whylock=raw" {
					t.Fatal("lock route consumed or replaced raw request", err)
				}
				c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("original-prefix")
				return errors.New("later lock edge")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
			if called != 1 || w.Code != 200 || w.Body.String() != "original-prefix" || len(w.Header().Values("Set-Cookie")) != 2 || w.Header().Get("Location") != "" {
				t.Fatal(path, method, called, w.Code, w.Body.String())
			}
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete} {
		w := httptest.NewRecorder()
		Router(bookLockDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unsupported lock method dispatched"); return nil }}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/BOOK_VIEW_LOCK.ASPX", nil))
		if w.Code != http.StatusNotFound {
			t.Fatal(method, w.Code)
		}
	}
	w := httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_lock.aspx", nil))
	if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestWAPBookLockTransportSharedFrameLockAndPendingWrite(t *testing.T) {
	generated, resolves := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("unexpected eager DB")
	}}}
	s, err := auth.NewWAPBookLockState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-lock"), nil })
	if err != nil {
		t.Fatal(err)
	}
	frame, wml := s.WAPLoadBodyState, s.WML
	h, result := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/Book_View_lock.aspx"
	var events []string
	err = f.loadBookLockHTTPWithHooks(h, s, &wapBookLockHTTPHooks{
		Load: func(current *auth.WAPBookLockState, base auth.WAPHomepageSteps, page auth.WAPBookLockPageSteps) error {
			events = append(events, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || current.WAPLoadBodyState != frame || current.WML != wml || page.CheckManager == nil || page.NewBLL == nil || page.GetModel == nil || page.ClearCache == nil || page.UpdateSQL == nil || page.Now == nil || page.FormatShort == nil || page.FormatGeneral == nil || resolves != 0 {
				t.Fatal("lock transport changed frame or constructed dependencies eagerly")
			}
			input, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			tail, err := base.Completion.Tail.Session()
			if err != nil || input != tail {
				t.Fatal("lock Session owner changed", err)
			}
			if err := page.UpdateSQL(struct{}{}, legacy.TextFromString("not executed")); !errors.Is(err, repository.ErrWAPBookLockWritePending) || resolves != 0 || !bookLockNormalFlowVerified {
				t.Fatal("accepted default Lock receiver boundary changed", err)
			}
			return nil
		},
		Render: func(current *auth.WAPBookLockState, page render.WAPBookLockRenderSteps) (bool, error) {
			events = append(events, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || page.Response == nil || page.Clear == nil || page.End == nil || page.Top == nil || page.Down == nil || page.Convert == nil || page.WEB == nil || resolves != 0 {
				t.Fatal("lock render dependencies absent/eager")
			}
			write, err := page.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("transport-only"))
		},
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	if err != nil || !reflect.DeepEqual(events, []string{"load", "render"}) || generated != 1 || resolves != 0 || result.Body.String() != "transport-only" || !h.ended || len(result.Header().Values("Set-Cookie")) != 1 {
		t.Fatal("lock lifecycle/output changed", err, events, generated, resolves, result.Body.String())
	}
}

func TestWAPBookLockTransportConstructorAndEnd(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := f.ServeWAPBookLock(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal("lock constructor reached Session", err)
	}
	for _, s := range []*auth.WAPBookLockState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadBookLockHTTP(nil, s); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	for _, stage := range []string{"load-end", "render-end", "render-error"} {
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		s, _ := auth.NewWAPBookLockState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
		h, result := bookAdminTransportHTTP()
		marker, renders := errors.New("later lock error"), 0
		err := f.loadBookLockHTTPWithHooks(h, s, &wapBookLockHTTPHooks{
			Load: func(*auth.WAPBookLockState, auth.WAPHomepageSteps, auth.WAPBookLockPageSteps) error {
				if stage == "load-end" {
					if err := h.Write(legacy.TextFromString("prefix")); err != nil {
						return err
					}
					return h.End()
				}
				return nil
			},
			Render: func(*auth.WAPBookLockState, render.WAPBookLockRenderSteps) (bool, error) {
				renders++
				if err := h.Write(legacy.TextFromString("prefix")); err != nil {
					return false, err
				}
				if stage == "render-end" {
					return true, h.End()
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
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPBookLockActualGuestManagerStopsBeforeReadOrMutation(t *testing.T) {
	resolves := 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("guest must not construct storage")
	}}}
	s, _ := auth.NewWAPBookLockState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-lock"), nil })
	s.UserID, s.SiteID, s.ClassID, s.SID, s.HTTPStart = legacy.TextFromString("0"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("guest-sid"), legacy.TextFromString("http://wap.site.test/")
	h, result := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/book_view_lock.aspx"
	err := f.loadBookLockHTTPWithHooks(h, s, &wapBookLockHTTPHooks{
		Load: func(current *auth.WAPBookLockState, _ auth.WAPHomepageSteps, page auth.WAPBookLockPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			return page.CheckManager(legacy.TextFromString("04"), legacy.TextFromString("0|23"), legacy.TextFromString("bbs/book_view_admin.aspx?siteid=1000&amp;id=101"))
		},
		Render: func(*auth.WAPBookLockState, render.WAPBookLockRenderSteps) (bool, error) {
			t.Fatal("guest manager denial reached the lock form/mutation renderer")
			return false, nil
		},
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_view_admin.aspx%3fsiteid%3d1000%26id%3d101&sid=guest-sid"
	if err != nil || resolves != 0 || result.Code != http.StatusFound || result.Header().Get("Location") != want || !h.ended || s.INFO.String() != "" || s.ERROR.String() != "" || !strings.Contains(result.Body.String(), "Object moved") {
		t.Fatal("real original manager/login redirect was bypassed or changed", err, resolves, result.Code, result.Header(), s.INFO, s.ERROR)
	}
}
