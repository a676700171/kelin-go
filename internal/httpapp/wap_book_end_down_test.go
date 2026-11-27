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

type bookEndDownDispatchFlow struct {
	loginFunc
	end, down func(*gin.Context) error
}

func (f bookEndDownDispatchFlow) ServeWAPBookEnd(c *gin.Context) error  { return f.end(c) }
func (f bookEndDownDispatchFlow) ServeWAPBookDown(c *gin.Context) error { return f.down(c) }

func TestWAPBookEndDownRouterMethodsCasingAndRawPrefix(t *testing.T) {
	for _, page := range []string{"end", "down"} {
		for _, path := range []string{"/bbs/book_view_" + page + ".aspx", "/BBS/BOOK_VIEW_" + strings.ToUpper(page) + ".ASPX", "/%62bs/Book_View_" + page + ".aspx"} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?action=go&id=7&tops=1", strings.NewReader("action=gomod&id=8&tops=2&whylock=raw"))
				called := 0
				serve := func(c *gin.Context) error {
					called++
					body, err := io.ReadAll(c.Request.Body)
					if err != nil || c.Request != r || r.URL.RawQuery != "action=go&id=7&tops=1" || string(body) != "action=gomod&id=8&tops=2&whylock=raw" {
						t.Fatal("request replaced/consumed", err)
					}
					c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
					c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("original-prefix")
					return errors.New("later original edge")
				}
				wrong := func(*gin.Context) error { t.Fatal("other management page dispatched"); return nil }
				flow := bookEndDownDispatchFlow{end: wrong, down: wrong}
				if page == "end" {
					flow.end = serve
				} else {
					flow.down = serve
				}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if called != 1 || w.Code != 200 || w.Body.String() != "original-prefix" || len(w.Header().Values("Set-Cookie")) != 2 || w.Header().Get("Location") != "" {
					t.Fatal(path, method, called, w.Code, w.Body.String())
				}
			}
		}
		for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete} {
			w := httptest.NewRecorder()
			wrong := func(*gin.Context) error { t.Fatal("unsupported method dispatched"); return nil }
			Router(bookEndDownDispatchFlow{end: wrong, down: wrong}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/bbs/book_view_"+page+".aspx", nil))
			if w.Code != 404 {
				t.Fatal(method, w.Code)
			}
		}
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_"+page+".aspx", nil))
		if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestWAPBookEndDownTransportSharedFrameSessionLockAndPending(t *testing.T) {
	for _, page := range []string{"end", "down"} {
		t.Run(page, func(t *testing.T) {
			generated, resolves := 0, 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("unexpected eager DB")
			}}}
			config := func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil }
			h, result := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/bbs/book_view_" + page + ".aspx"
			var events []string
			var frame *auth.WAPLoadBodyState
			check := func(current *auth.WAPLoadBodyState, base auth.WAPHomepageSteps, update func(any, legacy.Text) error, pending error) error {
				events = append(events, "load")
				bookListLifecycleLocked(t, f.Sessions, true)
				if current != frame || resolves != 0 {
					t.Fatal("changed live frame/eager DB")
				}
				input, err := base.Input.SID.Session()
				if err != nil {
					return err
				}
				tail, err := base.Completion.Tail.Session()
				if err != nil || input != tail {
					t.Fatal("Session owner changed", err)
				}
				if err := update(struct{}{}, legacy.TextFromString("not executed")); !errors.Is(err, pending) || resolves != 0 {
					t.Fatal("unaccepted storage activated", err)
				}
				return nil
			}
			write := func(current *auth.WAPLoadBodyState, steps render.WAPBookLockRenderSteps) (bool, error) {
				events = append(events, "render")
				bookListLifecycleLocked(t, f.Sessions, true)
				if current != frame || steps.Response == nil || steps.Top == nil || steps.Down == nil || steps.Clear == nil || steps.End == nil || steps.Convert == nil || steps.WEB == nil || resolves != 0 {
					t.Fatal("chrome missing/eager/changed frame")
				}
				output, err := steps.Response()
				if err != nil {
					return false, err
				}
				return false, output(legacy.TextFromString("transport-only"))
			}
			var err error
			if page == "end" {
				s, e := auth.NewWAPBookEndState(config)
				if e != nil {
					t.Fatal(e)
				}
				frame = s.WAPLoadBodyState
				err = f.loadBookEndHTTPWithHooks(h, s, &wapBookEndHTTPHooks{
					Load: func(current *auth.WAPBookEndState, base auth.WAPHomepageSteps, p auth.WAPBookEndPageSteps) error {
						if current != s || p.IsLogin == nil || p.NeedPassWordToAdmin == nil || p.CheckManager == nil || p.GetModel == nil || p.NewBLL == nil || p.ClearCache == nil || p.Now == nil || p.FormatShort == nil || p.FormatGeneral == nil || bookEndNormalFlowVerified {
							t.Fatal("end dependencies/acceptance changed")
						}
						return check(current.WAPLoadBodyState, base, p.UpdateSQL, auth.ErrWAPBookEndPending)
					},
					Render: func(current *auth.WAPBookEndState, p render.WAPBookEndRenderSteps) (bool, error) {
						return write(current.WAPLoadBodyState, p)
					},
				})
			} else {
				s, e := auth.NewWAPBookDownState(config)
				if e != nil {
					t.Fatal(e)
				}
				frame = s.WAPLoadBodyState
				err = f.loadBookDownHTTPWithHooks(h, s, &wapBookDownHTTPHooks{
					Load: func(current *auth.WAPBookDownState, base auth.WAPHomepageSteps, p auth.WAPBookDownPageSteps) error {
						if current != s || p.CheckManager == nil || p.GetModel == nil || p.NewBLL == nil || p.ClearCache == nil || p.Now == nil || p.FormatShort == nil || p.FormatGeneral == nil || !bookDownNormalFlowVerified {
							t.Fatal("down dependencies/acceptance changed")
						}
						return check(current.WAPLoadBodyState, base, p.UpdateSQL, repository.ErrWAPBookDownWritePending)
					},
					Render: func(current *auth.WAPBookDownState, p render.WAPBookDownRenderSteps) (bool, error) {
						return write(current.WAPLoadBodyState, p)
					},
				})
			}
			bookListLifecycleLocked(t, f.Sessions, false)
			if err != nil || !reflect.DeepEqual(events, []string{"load", "render"}) || generated != 1 || resolves != 0 || result.Body.String() != "transport-only" || !h.ended || len(result.Header().Values("Set-Cookie")) != 1 {
				t.Fatal(err, events, generated, resolves, result.Body.String())
			}
		})
	}
}

func TestWAPBookEndDownActualGuestStopsAtOriginalAdmission(t *testing.T) {
	for _, page := range []string{"end", "down"} {
		t.Run(page, func(t *testing.T) {
			resolves := 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("guest constructed DB")
			}}}
			config := func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil }
			h, result := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/bbs/book_view_" + page + ".aspx"
			back := legacy.TextFromString("bbs/book_view_admin.aspx?siteid=1000&amp;id=101")
			init := func(frame *auth.WAPLoadBodyState) {
				frame.UserID, frame.SiteID, frame.ClassID, frame.SID, frame.HTTPStart = legacy.TextFromString("0"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("guest-sid"), legacy.TextFromString("http://wap.site.test/")
			}
			var err error
			if page == "end" {
				s, _ := auth.NewWAPBookEndState(config)
				init(s.WAPLoadBodyState)
				err = f.loadBookEndHTTPWithHooks(h, s, &wapBookEndHTTPHooks{
					Load: func(current *auth.WAPBookEndState, _ auth.WAPHomepageSteps, p auth.WAPBookEndPageSteps) error {
						return p.IsLogin(current.UserID, back)
					},
					Render: func(*auth.WAPBookEndState, render.WAPBookEndRenderSteps) (bool, error) {
						t.Fatal("guest reached end renderer")
						return false, nil
					},
				})
			} else {
				s, _ := auth.NewWAPBookDownState(config)
				init(s.WAPLoadBodyState)
				err = f.loadBookDownHTTPWithHooks(h, s, &wapBookDownHTTPHooks{
					Load: func(_ *auth.WAPBookDownState, _ auth.WAPHomepageSteps, p auth.WAPBookDownPageSteps) error {
						return p.CheckManager(legacy.TextFromString("04"), legacy.TextFromString("0|23"), back)
					},
					Render: func(*auth.WAPBookDownState, render.WAPBookDownRenderSteps) (bool, error) {
						t.Fatal("guest reached down renderer")
						return false, nil
					},
				})
			}
			bookListLifecycleLocked(t, f.Sessions, false)
			want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_view_admin.aspx%3fsiteid%3d1000%26id%3d101&sid=guest-sid"
			if err != nil || resolves != 0 || result.Code != 302 || result.Header().Get("Location") != want || !h.ended || !strings.Contains(result.Body.String(), "Object moved") {
				t.Fatal(err, resolves, result.Code, result.Header())
			}
		})
	}
}

func TestWAPBookEndDownTransportConstructorAndEnd(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := f.ServeWAPBookEnd(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal(err, generated)
	}
	if err := f.ServeWAPBookDown(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal(err, generated)
	}
	if err := (LegacyFlow{}).loadBookEndHTTPWithHooks(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := (LegacyFlow{}).loadBookDownHTTPWithHooks(nil, &auth.WAPBookDownState{}, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, stage := range []string{"load-end", "render-end", "render-error"} {
		flow := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		frame, _ := auth.NewWAPBookEndState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
		h, result := bookAdminTransportHTTP()
		marker, renders := errors.New("later edge"), 0
		err := flow.loadBookEndDownHTTP(h, frame.WAPLoadBodyState, func(_ context.Context, _ auth.WAPHomepageSteps) error {
			if stage != "load-end" {
				return nil
			}
			if err := h.Write(legacy.TextFromString("prefix")); err != nil {
				return err
			}
			return h.End()
		}, func(_ context.Context, _ auth.WAPHomepageSteps) error {
			renders++
			if err := h.Write(legacy.TextFromString("prefix")); err != nil {
				return err
			}
			if stage == "render-end" {
				return h.End()
			}
			if err := h.Flush(); err != nil {
				return err
			}
			return marker
		})
		if stage == "render-error" && !errors.Is(err, marker) || stage != "render-error" && err != nil || stage == "load-end" && renders != 0 || stage != "load-end" && renders != 1 || result.Body.String() != "prefix" {
			t.Fatal(stage, err, renders, result.Body.String())
		}
		bookListLifecycleLocked(t, flow.Sessions, false)
	}
}
