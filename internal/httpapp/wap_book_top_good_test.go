package httpapp

import (
	"context"
	"errors"
	"io"
	"math"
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

type bookRewardDispatchFlow struct {
	loginFunc
	top, good func(*gin.Context) error
}

func (f bookRewardDispatchFlow) ServeWAPBookTop(c *gin.Context) error  { return f.top(c) }
func (f bookRewardDispatchFlow) ServeWAPBookGood(c *gin.Context) error { return f.good(c) }

func TestWAPBookTopGoodRouterRawMethodsCasingAndPrefix(t *testing.T) {
	for _, page := range []string{"top", "good"} {
		for _, path := range []string{"/bbs/book_view_" + page + ".aspx", "/BBS/BOOK_VIEW_" + strings.ToUpper(page) + ".ASPX", "/%62bs/Book_View_" + page + ".aspx"} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?action=go&id=7&tops=1", strings.NewReader("action=gomod&id=8&tops=0"))
				called := 0
				serve := func(c *gin.Context) error {
					called++
					body, err := io.ReadAll(c.Request.Body)
					if err != nil || c.Request != r || r.URL.RawQuery != "action=go&id=7&tops=1" || string(body) != "action=gomod&id=8&tops=0" {
						t.Fatal("raw request changed", err)
					}
					c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
					c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("original-prefix")
					return errors.New("later original edge")
				}
				wrong := func(*gin.Context) error { t.Fatal("other page dispatched"); return nil }
				flow := bookRewardDispatchFlow{top: wrong, good: wrong}
				if page == "top" {
					flow.top = serve
				} else {
					flow.good = serve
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
			Router(bookRewardDispatchFlow{top: wrong, good: wrong}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/bbs/book_view_"+page+".aspx", nil))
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

func runBookRewardTransport(t *testing.T, f LegacyFlow, h *WAPHomepageHTTP, page string, load func(*auth.WAPLoadBodyState, auth.WAPHomepageSteps, auth.WAPBookRewardPageSteps) error, write func(*auth.WAPLoadBodyState, render.WAPBookLockRenderSteps) (bool, error)) (*auth.WAPLoadBodyState, error) {
	t.Helper()
	config := func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil }
	if page == "top" {
		s, err := auth.NewWAPBookTopState(config)
		if err != nil {
			t.Fatal(err)
		}
		frame := s.WAPLoadBodyState
		err = f.loadBookTopHTTPWithHooks(h, s, &wapBookTopHTTPHooks{
			Load: func(current *auth.WAPBookTopState, base auth.WAPHomepageSteps, p auth.WAPBookTopPageSteps) error {
				if current != s || current.WAPLoadBodyState != frame {
					t.Fatal("top state replaced")
				}
				return load(frame, base, p)
			},
			Render: func(current *auth.WAPBookTopState, p render.WAPBookTopRenderSteps) (bool, error) {
				if current != s {
					t.Fatal("top render state replaced")
				}
				return write(current.WAPLoadBodyState, p)
			},
		})
		return frame, err
	}
	s, err := auth.NewWAPBookGoodState(config)
	if err != nil {
		t.Fatal(err)
	}
	frame := s.WAPLoadBodyState
	err = f.loadBookGoodHTTPWithHooks(h, s, &wapBookGoodHTTPHooks{
		Load: func(current *auth.WAPBookGoodState, base auth.WAPHomepageSteps, p auth.WAPBookGoodPageSteps) error {
			if current != s || current.WAPLoadBodyState != frame {
				t.Fatal("good state replaced")
			}
			return load(frame, base, p)
		},
		Render: func(current *auth.WAPBookGoodState, p render.WAPBookGoodRenderSteps) (bool, error) {
			if current != s {
				t.Fatal("good render state replaced")
			}
			return write(current.WAPLoadBodyState, p)
		},
	})
	return frame, err
}

func TestWAPBookTopGoodTransportSharedFrameLockAndPendingWrite(t *testing.T) {
	for _, page := range []string{"top", "good"} {
		t.Run(page, func(t *testing.T) {
			generated, resolves := 0, 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("unexpected eager DB")
			}}}
			h, result := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/bbs/book_view_" + page + ".aspx"
			var events []string
			var saved *auth.WAPLoadBodyState
			frame, err := runBookRewardTransport(t, f, h, page, func(current *auth.WAPLoadBodyState, base auth.WAPHomepageSteps, p auth.WAPBookRewardPageSteps) error {
				saved = current
				events = append(events, "load")
				bookListLifecycleLocked(t, f.Sessions, true)
				if p.CheckManager == nil || p.ClearCache == nil || p.ClearTemp == nil || p.NewBLL == nil || p.GetModel == nil || p.UpdateSQL == nil || p.Now == nil || p.FormatShort == nil || p.FormatGeneral == nil || p.FcountFlag == nil || p.SiteText == nil || (p.IndexOf == nil) != (f.Culture == nil) || p.MoneyRegular == nil || p.LevelRegular == nil || resolves != 0 {
					t.Fatal("missing/eager bindings")
				}
				input, e := base.Input.SID.Session()
				if e != nil {
					return e
				}
				tail, e := base.Completion.Tail.Session()
				if e != nil || input != tail {
					t.Fatal("Session owner changed", e)
				}
				pending := repository.ErrWAPBookTopWritePending
				if page == "good" {
					pending = repository.ErrWAPBookGoodWritePending
				}
				if e := p.UpdateSQL(struct{}{}, legacy.TextFromString("not executed")); !errors.Is(e, pending) || resolves != 0 || !bookTopNormalFlowVerified || !bookGoodNormalFlowVerified {
					t.Fatal("accepted reward receiver boundary changed", e)
				}
				return nil
			}, func(current *auth.WAPLoadBodyState, p render.WAPBookLockRenderSteps) (bool, error) {
				events = append(events, "render")
				bookListLifecycleLocked(t, f.Sessions, true)
				if current != saved || p.Response == nil || p.Top == nil || p.Down == nil || p.Clear == nil || p.End == nil || p.Convert == nil || p.WEB == nil || resolves != 0 {
					t.Fatal("render bindings/frame changed")
				}
				output, e := p.Response()
				if e != nil {
					return false, e
				}
				return false, output(legacy.TextFromString("transport-only"))
			})
			bookListLifecycleLocked(t, f.Sessions, false)
			if err != nil || frame != saved || !reflect.DeepEqual(events, []string{"load", "render"}) || generated != 1 || resolves != 0 || result.Body.String() != "transport-only" || !h.ended || len(result.Header().Values("Set-Cookie")) != 1 {
				t.Fatal(err, events, generated, resolves, result.Body.String())
			}
		})
	}
}

func TestWAPBookTopGoodActualGuestStopsAtOriginalManager(t *testing.T) {
	for _, page := range []string{"top", "good"} {
		resolves := 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("guest constructed storage")
		}}}
		h, result := bookAdminTransportHTTP()
		h.context.Request.URL.Path = "/bbs/book_view_" + page + ".aspx"
		_, err := runBookRewardTransport(t, f, h, page, func(frame *auth.WAPLoadBodyState, _ auth.WAPHomepageSteps, p auth.WAPBookRewardPageSteps) error {
			frame.UserID, frame.SiteID, frame.ClassID, frame.SID, frame.HTTPStart = legacy.TextFromString("0"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("guest-sid"), legacy.TextFromString("http://wap.site.test/")
			return p.CheckManager(legacy.TextFromString("04"), legacy.TextFromString("0|23"), legacy.TextFromString("bbs/book_view_admin.aspx?siteid=1000&amp;id=101"))
		}, func(*auth.WAPLoadBodyState, render.WAPBookLockRenderSteps) (bool, error) {
			t.Fatal("guest reached renderer")
			return false, nil
		})
		bookListLifecycleLocked(t, f.Sessions, false)
		want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_view_admin.aspx%3fsiteid%3d1000%26id%3d101&sid=guest-sid"
		if err != nil || resolves != 0 || result.Code != 302 || result.Header().Get("Location") != want || !h.ended {
			t.Fatal(page, err, resolves, result.Code, result.Header())
		}
	}
}

func TestWAPBookTopGoodBindingRegularRawUTF16AndCustomEdges(t *testing.T) {
	f := LegacyFlow{}
	s, _ := auth.NewWAPBookTopState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	p := f.bindBookTopPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookTopPageSteps{})
	for _, tc := range []struct {
		value legacy.Text
		key   int32
		want  int64
	}{
		{nil, 3, 0}, {legacy.TextFromString("0|0|0|-7"), 3, -7}, {legacy.TextFromString("0|0|9223372036854775807|bad"), 2, math.MaxInt64},
		{legacy.TextFromString("0|0|-9223372036854775808"), 2, math.MinInt64}, {legacy.TextFromString("0|0|9223372036854775808"), 2, 0},
		{legacy.TextFromString("0|0|\u00a05"), 2, 0}, {legacy.TextFromString("0|0| +005\x00\x00"), 2, 5}, {legacy.TextFromString("5"), 3, 0},
	} {
		for _, read := range []func(legacy.Text, int32) (int64, error){p.MoneyRegular, p.LevelRegular} {
			got, err := read(tc.value, tc.key)
			if err != nil || got != tc.want {
				t.Fatal(tc, got, err)
			}
		}
	}
	calls := 0
	marker := errors.New("injected saved callback")
	custom := auth.WAPBookGoodPageSteps{WAPBookLockPageSteps: auth.WAPBookLockPageSteps{UpdateSQL: func(owner any, source legacy.Text) error {
		calls++
		if owner != s || source.String() != "source" {
			t.Fatal("callback arguments changed")
		}
		return marker
	}}}
	bound := f.bindBookGoodPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, custom)
	if err := bound.UpdateSQL(s, legacy.TextFromString("source")); err != marker || calls != 1 {
		t.Fatal("injected write replaced", err, calls)
	}
	if err := bound.ClearTemp(legacy.TextFromString("bbsTop100042")); !errors.Is(err, auth.ErrWAPBookGoodPending) {
		t.Fatal("missing temp cache not pending", err)
	}
}

func TestWAPBookTopGoodBindingOriginalCulture(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("set KELIN_TEST_NLS_TABLE to the original NLS artifact")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{Culture: engine}
	s, _ := auth.NewWAPBookTopState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	p := f.bindBookTopPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookTopPageSteps{})
	if p.IndexOf == nil {
		t.Fatal("loaded culture not bound")
	}
	for _, prefix := range []string{"BBSTOP", "BBSGOOD"} {
		got, err := p.IndexOf(legacy.TextFromString("old"+prefix+"1012,"), legacy.TextFromString(prefix+"101"))
		want, e := engine.IndexOf(legacy.TextFromString("old"+prefix+"1012,"), legacy.TextFromString(prefix+"101"))
		if err != nil || e != nil || got != want || got < 0 {
			t.Fatal("raw original culture substring became token matching", got, want, err, e)
		}
	}
	if _, err := p.IndexOf(nil, legacy.TextFromString("BBSTOP101")); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("native null-source mapping", err)
	}
}

func TestWAPBookTopGoodTransportConstructorAndEnd(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := f.ServeWAPBookTop(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal(err, generated)
	}
	if err := f.ServeWAPBookGood(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal(err, generated)
	}
	if err := (LegacyFlow{}).loadBookTopHTTPWithHooks(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := (LegacyFlow{}).loadBookGoodHTTPWithHooks(nil, &auth.WAPBookGoodState{}, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, page := range []string{"top", "good"} {
		for _, stage := range []string{"load-end", "render-end", "render-error"} {
			flow := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
			h, result := bookAdminTransportHTTP()
			marker, renders := errors.New("later original edge"), 0
			_, err := runBookRewardTransport(t, flow, h, page, func(*auth.WAPLoadBodyState, auth.WAPHomepageSteps, auth.WAPBookRewardPageSteps) error {
				if stage != "load-end" {
					return nil
				}
				if e := h.Write(legacy.TextFromString("prefix")); e != nil {
					return e
				}
				return h.End()
			}, func(*auth.WAPLoadBodyState, render.WAPBookLockRenderSteps) (bool, error) {
				renders++
				if e := h.Write(legacy.TextFromString("prefix")); e != nil {
					return false, e
				}
				if stage == "render-end" {
					return true, h.End()
				}
				if e := h.Flush(); e != nil {
					return false, e
				}
				return false, marker
			})
			bookListLifecycleLocked(t, flow.Sessions, false)
			if stage == "render-error" && !errors.Is(err, marker) || stage != "render-error" && err != nil || stage == "load-end" && renders != 0 || stage != "load-end" && renders != 1 || result.Body.String() != "prefix" {
				t.Fatal(page, stage, err, renders, result.Body.String())
			}
		}
	}
}
