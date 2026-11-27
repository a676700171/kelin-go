package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookListHTTPPostLoadSelectionAndSession(t *testing.T) {
	for _, version := range []string{"1", "2", "5"} {
		s := bookListLifecycleState(t)
		frame := auth.NewWAPReferenceBookListPresentation(s)
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookListLifecycleHTTP()
		loads, oldRenders, newRenders := 0, 0, 0
		hooks := &wapBookListHTTPHooks{
			Load: func(current *auth.WAPBookListState, base auth.WAPHomepageSteps, p auth.WAPBookListPageSteps) error {
				loads++
				if current != s || base.Completion.ReferenceLayout == nil || p.Presentation != nil {
					t.Fatal("wrong base/selector boundary")
				}
				bookListLifecycleLocked(t, f.Sessions, true)
				s.Ver = legacy.TextFromString(version)
				frame.Begun, frame.StylePrepared, frame.UsersPrepared = true, true, true
				return nil
			},
			Render: func(current *auth.WAPBookListState, p auth.WAPBookListRenderSteps) error {
				oldRenders++
				return p.LiteralWrite(legacy.TextFromString("old"))
			},
			ReferenceRender: func(current *auth.WAPBookListState, p auth.WAPReferenceBookListRenderSteps) error {
				newRenders++
				if current != s {
					t.Fatal("render copied frame")
				}
				bookListLifecycleLocked(t, f.Sessions, true)
				return p.Common.LiteralWrite(legacy.TextFromString("reference"))
			},
		}
		if err := f.loadBookListHTTPProfile(h, s, frame, hooks); err != nil {
			t.Fatal(err)
		}
		if loads != 1 || oldRenders+newRenders != 1 || !h.ended || !h.committed || len(w.Header().Values("Set-Cookie")) != 1 {
			t.Fatal(loads, oldRenders, newRenders, w.Header())
		}
		if version == "1" {
			if oldRenders != 1 || w.Body.String() != "old" {
				t.Fatal(w.Body.String())
			}
		} else if newRenders != 1 || w.Body.String() != "reference" {
			t.Fatal(w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPReferenceBookListHTTPStopsWithoutFallback(t *testing.T) {
	for _, stage := range []string{"load-fail", "unprepared", "render-fail", "render-end"} {
		s := bookListLifecycleState(t)
		s.Ver = legacy.TextFromString("2")
		frame := auth.NewWAPReferenceBookListPresentation(s)
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookListLifecycleHTTP()
		stop := errors.New("stop")
		renders := 0
		hooks := &wapBookListHTTPHooks{
			Load: func(*auth.WAPBookListState, auth.WAPHomepageSteps, auth.WAPBookListPageSteps) error {
				if stage == "load-fail" {
					return stop
				}
				if stage != "unprepared" {
					frame.Begun, frame.StylePrepared, frame.UsersPrepared = true, true, true
				}
				return nil
			},
			Render: func(*auth.WAPBookListState, auth.WAPBookListRenderSteps) error {
				t.Fatal("fell back to old renderer")
				return nil
			},
			ReferenceRender: func(_ *auth.WAPBookListState, p auth.WAPReferenceBookListRenderSteps) error {
				renders++
				response, err := p.Common.Response()
				if err != nil {
					return err
				}
				if err := response.Write(legacy.TextFromString("partial")); err != nil {
					return err
				}
				if stage == "render-end" {
					return response.End()
				}
				return stop
			},
		}
		err := f.loadBookListHTTPProfile(h, s, frame, hooks)
		if stage == "render-end" {
			if err != nil || w.Body.String() != "partial" || !h.ended {
				t.Fatal(err, w.Body.String())
			}
		} else {
			if stage == "unprepared" {
				if !errors.Is(err, auth.ErrWAPBookListPending) {
					t.Fatal(err)
				}
			} else if !errors.Is(err, stop) {
				t.Fatal(err)
			}
			if h.committed || w.Body.Len() != 0 {
				t.Fatal("failed page committed partial output")
			}
		}
		if (stage == "load-fail" || stage == "unprepared") && renders != 0 {
			t.Fatal(renders)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPReferenceBookListHTTPClosedBaseAndConstructor(t *testing.T) {
	f := LegacyFlow{ReferencePostTemplate: true, Sessions: bookListLifecycleSession(t, nil)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := (WAPHomepageRuntime{f}).ServeWAPBookList(c); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal(err)
	}
	var err error
	f.WAPSettings, err = legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	f.WAPStatics = &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}
	w := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "http://localhost/bbs/book_list.aspx?action=class&siteid=1000&classid=875", nil)
	if err := (WAPHomepageRuntime{f}).ServeWAPBookList(c); err != nil || !strings.Contains(w.Body.String(), "closed") {
		t.Fatal(err, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPReferenceBookListBindingIsLazyAndPreservesCount(t *testing.T) {
	s := bookListLifecycleState(t)
	frame := auth.NewWAPReferenceBookListPresentation(s)
	oldCalls := 0
	p := auth.WAPBookListPageSteps{New: auth.WAPBookListNewSteps{Count: func(any, legacy.Text) (int32, error) { oldCalls++; return 31, nil }}}
	got, err := (LegacyFlow{}).bindReferenceBookListPage(context.Background(), s, frame, auth.WAPHomepageSteps{}, p)
	if err != nil || oldCalls != 0 || got.Presentation == nil || got.New.GetList == nil || got.ClassSteps.GetTop == nil {
		t.Fatal(err, oldCalls)
	}
	if n, err := got.New.Count(nil, nil); err != nil || n != 31 || oldCalls != 1 {
		t.Fatal(n, err)
	}
	if p.Presentation != nil || p.New.GetList != nil {
		t.Fatal("modified old steps")
	}
	if _, err := got.New.GetList(nil, 1, 1, nil, nil, nil, 1, 1); !errors.Is(err, auth.ErrWAPBookListPending) {
		t.Fatal("accepted unrelated BLL", err)
	}
	frame.Begun, frame.StylePrepared, frame.UsersPrepared = true, true, true
	r, err := (LegacyFlow{}).bindReferenceBookListRender(context.Background(), s, frame, nil, auth.WAPHomepageSteps{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.MarkSixWin(auth.NewWAPBBSModel()); !errors.Is(err, auth.ErrWAPBookListPending) {
		t.Fatal("unloaded win invented zero", err)
	}
	if name, err := r.Nickname(1000, legacy.TextFromString("raw")); err != nil || name.String() != "raw" {
		t.Fatal(name, err)
	}
}

func TestWAPReferenceBookListTitleUsesRealSharedApplication(t *testing.T) {
	f := referenceChromeHTTPFlow(t)
	x := legacy.TextFromString
	if err := f.WAPApplication.Set(x("CharReplaceToChar1000"), []*auth.WAPAdShowModel{{SecondShowTop: x("a"), SecondShowDown: x("b")}, {SecondShowTop: x("b"), SecondShowDown: x("c")}}); err != nil {
		t.Fatal(err)
	}
	f.WAPBLL = nil // A cache hit must not construct or query another BLL.
	v, err := f.referenceBookListTitle(context.Background(), x("1000"), x("ab"))
	if err != nil || v.String() != "cc" {
		t.Fatal(v, err)
	}
}
