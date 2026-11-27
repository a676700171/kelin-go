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

type bookTopAllDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f bookTopAllDispatchFlow) ServeWAPBookTopAll(c *gin.Context) error { return f.serve(c) }

func TestWAPBookTopAllRouterRawMethodsCasingAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/book_view_topall.aspx", "/BBS/BOOK_VIEW_TOPALL.ASPX", "/%62bs/Book_View_TopAll.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=go&id=7&tops=1", strings.NewReader("action=gomod&id=8&tops=0"))
			called := 0
			flow := bookTopAllDispatchFlow{serve: func(c *gin.Context) error {
				called++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || r.URL.RawQuery != "action=go&id=7&tops=1" || string(body) != "action=gomod&id=8&tops=0" {
					t.Fatal("raw TopAll request changed", err)
				}
				c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("original-prefix")
				return errors.New("later original TopAll edge")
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
		flow := bookTopAllDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unsupported method dispatched"); return nil }}
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/BOOK_VIEW_TOPALL.ASPX", nil))
		if w.Code != 404 {
			t.Fatal(method, w.Code)
		}
	}
	for _, flow := range []LoginFlow{PendingLoginFlow{}, bookTopAllDispatchFlow{serve: func(*gin.Context) error { return auth.ErrWAPBookTopAllPending }}} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_topall.aspx", nil))
		if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func runBookTopAllTransport(t *testing.T, f LegacyFlow, h *WAPHomepageHTTP, load func(*auth.WAPLoadBodyState, auth.WAPHomepageSteps, auth.WAPBookTopAllPageSteps) error, write func(*auth.WAPLoadBodyState, render.WAPBookTopAllRenderSteps) (bool, error)) (*auth.WAPLoadBodyState, error) {
	t.Helper()
	s, err := auth.NewWAPBookTopAllState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	frame := s.WAPLoadBodyState
	err = f.loadBookTopAllHTTPWithHooks(h, s, &wapBookTopAllHTTPHooks{
		Load: func(current *auth.WAPBookTopAllState, base auth.WAPHomepageSteps, p auth.WAPBookTopAllPageSteps) error {
			if current != s || current.WAPLoadBodyState != frame {
				t.Fatal("TopAll state replaced")
			}
			return load(frame, base, p)
		},
		Render: func(current *auth.WAPBookTopAllState, p render.WAPBookTopAllRenderSteps) (bool, error) {
			if current != s || current.WAPLoadBodyState != frame {
				t.Fatal("TopAll render state replaced")
			}
			return write(frame, p)
		},
	})
	return frame, err
}

func TestWAPBookTopAllTransportSharedFrameLockAndPendingWrite(t *testing.T) {
	generated, resolves := 0, 0
	application := &auth.WAPApplicationState{}
	if err := application.Set(legacy.TextFromString("retained"), 42); err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPSettings: bookReplySettings(t), WAPApplication: application, Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("unexpected eager TopAll DB")
	}}}
	h, result := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/book_view_topall.aspx"
	var events []string
	var saved *auth.WAPLoadBodyState
	frame, err := runBookTopAllTransport(t, f, h, func(current *auth.WAPLoadBodyState, base auth.WAPHomepageSteps, p auth.WAPBookTopAllPageSteps) error {
		saved = current
		events = append(events, "load")
		bookListLifecycleLocked(t, f.Sessions, true)
		if p.CheckManager == nil || p.ClearCache == nil || p.NewBLL == nil || p.GetModel == nil || p.UpdateSQL == nil || p.Now == nil || p.FormatShort == nil || p.FormatGeneral == nil || p.FcountFlag == nil || p.SiteText == nil || (p.IndexOf == nil) != (f.Culture == nil) || p.MoneyRegular == nil || p.LevelRegular == nil || p.Application == nil || p.ClearApplication == nil || resolves != 0 {
			t.Fatal("missing/eager TopAll bindings")
		}
		input, e := base.Input.SID.Session()
		if e != nil {
			return e
		}
		tail, e := base.Completion.Tail.Session()
		if e != nil || input != tail {
			t.Fatal("TopAll Session owner changed", e)
		}
		if owner, e := p.Application(); e != nil || owner != application {
			t.Fatal("Application getter changed owner", owner, e)
		}
		if e := p.UpdateSQL(struct{}{}, legacy.TextFromString("update wap_bbs set book_top=2")); !errors.Is(e, auth.ErrWAPBookTopAllPending) || errors.Is(e, repository.ErrWAPBookTopWritePending) || !p.IsPending(e) || resolves != 0 || bookTopAllNormalFlowVerified {
			t.Fatal("unaccepted TopAll state2 write activated or reused Top writer", e)
		}
		return nil
	}, func(current *auth.WAPLoadBodyState, p render.WAPBookTopAllRenderSteps) (bool, error) {
		events = append(events, "render")
		bookListLifecycleLocked(t, f.Sessions, true)
		if current != saved || p.Response == nil || p.Top == nil || p.Down == nil || p.Clear == nil || p.End == nil || p.Convert == nil || p.WEB == nil || resolves != 0 {
			t.Fatal("TopAll render bindings/frame changed")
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
	if v, found, e := application.Get(legacy.TextFromString("retained")); e != nil || !found || v != 42 {
		t.Fatal("binding or pending write eagerly cleared Application", v, found, e)
	}
}

func TestWAPBookTopAllBindingSavedApplicationAndCustomEdges(t *testing.T) {
	txt := legacy.TextFromString
	current, saved := &auth.WAPApplicationState{}, &auth.WAPApplicationState{}
	for _, owner := range []*auth.WAPApplicationState{current, saved} {
		if err := owner.Set(txt("same"), owner); err != nil {
			t.Fatal(err)
		}
	}
	f := LegacyFlow{WAPApplication: current}
	getterCalls, writes := 0, 0
	marker := errors.New("injected TopAll write")
	p := auth.WAPBookTopAllPageSteps{
		WAPBookRewardPageSteps: auth.WAPBookRewardPageSteps{WAPBookLockPageSteps: auth.WAPBookLockPageSteps{UpdateSQL: func(owner any, source legacy.Text) error {
			writes++
			if owner != saved || source.String() != "source" {
				t.Fatal("custom TopAll write arguments changed")
			}
			return marker
		}}},
		Application: func() (any, error) { getterCalls++; return saved, nil },
	}
	bound := f.bindBookTopAllPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, p)
	if getterCalls != 0 {
		t.Fatal("binding eagerly evaluated Application")
	}
	owner, err := bound.Application()
	if err != nil || owner != saved || getterCalls != 1 {
		t.Fatal("custom Application getter replaced", owner, err, getterCalls)
	}
	if err := bound.ClearApplication(owner); err != nil || getterCalls != 1 {
		t.Fatal("ClearApplication re-read the getter", err, getterCalls)
	}
	if _, found, err := saved.Get(txt("same")); err != nil || found {
		t.Fatal("saved Application was not cleared", found, err)
	}
	if v, found, err := current.Get(txt("same")); err != nil || !found || v != current {
		t.Fatal("ClearApplication used flow owner instead of saved owner", v, found, err)
	}
	if err := bound.UpdateSQL(saved, txt("source")); err != marker || writes != 1 {
		t.Fatal("custom write replaced", err, writes)
	}
	for _, absent := range []any{nil, (*auth.WAPApplicationState)(nil)} {
		if err := bound.ClearApplication(absent); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("nil Application owner must fail", err)
		}
	}
	if err := bound.ClearApplication(struct{}{}); !errors.Is(err, auth.ErrWAPBookTopAllPending) {
		t.Fatal("unadapted Application owner was accepted", err)
	}
	clearCalls := 0
	p.ClearApplication = func(owner any) error {
		clearCalls++
		if owner != saved {
			t.Fatal("custom clear owner changed")
		}
		return marker
	}
	bound = f.bindBookTopAllPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, p)
	if err := bound.ClearApplication(saved); err != marker || clearCalls != 1 {
		t.Fatal("custom ClearApplication replaced", err, clearCalls)
	}
}

func TestWAPBookTopAllActualGuestStopsAtOriginalManager(t *testing.T) {
	resolves := 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("guest constructed TopAll storage")
	}}}
	h, result := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/book_view_topall.aspx"
	_, err := runBookTopAllTransport(t, f, h, func(frame *auth.WAPLoadBodyState, _ auth.WAPHomepageSteps, p auth.WAPBookTopAllPageSteps) error {
		frame.UserID, frame.SiteID, frame.ClassID, frame.SID, frame.HTTPStart = legacy.TextFromString("0"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("guest-sid"), legacy.TextFromString("http://wap.site.test/")
		return p.CheckManager(legacy.TextFromString("04"), legacy.TextFromString(""), legacy.TextFromString("bbs/book_view_admin.aspx?siteid=1000&amp;id=101"))
	}, func(*auth.WAPLoadBodyState, render.WAPBookTopAllRenderSteps) (bool, error) {
		t.Fatal("guest reached TopAll renderer")
		return false, nil
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_view_admin.aspx%3fsiteid%3d1000%26id%3d101&sid=guest-sid"
	if err != nil || resolves != 0 || result.Code != 302 || result.Header().Get("Location") != want || !h.ended {
		t.Fatal(err, resolves, result.Code, result.Header())
	}
}

func TestWAPBookTopAllTransportConstructorAndEnd(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := f.ServeWAPBookTopAll(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal(err, generated)
	}
	if err := (LegacyFlow{}).loadBookTopAllHTTPWithHooks(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := (LegacyFlow{}).loadBookTopAllHTTPWithHooks(nil, &auth.WAPBookTopAllState{}, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, stage := range []string{"load-end", "render-end", "render-error"} {
		flow := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		h, result := bookAdminTransportHTTP()
		marker, renders := errors.New("later original TopAll edge"), 0
		_, err := runBookTopAllTransport(t, flow, h, func(*auth.WAPLoadBodyState, auth.WAPHomepageSteps, auth.WAPBookTopAllPageSteps) error {
			if stage != "load-end" {
				return nil
			}
			if e := h.Write(legacy.TextFromString("prefix")); e != nil {
				return e
			}
			return h.End()
		}, func(*auth.WAPLoadBodyState, render.WAPBookTopAllRenderSteps) (bool, error) {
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
			t.Fatal(stage, err, renders, result.Body.String())
		}
	}
}
