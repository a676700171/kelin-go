package httpapp

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func TestWAPReferenceBookHTTPPostLoadDispatchAndSession(t *testing.T) {
	for _, version := range []string{"1", "2", "5"} {
		frame := referenceHTTPPrepared(t)
		s := frame.Preparation.Page
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookViewLifecycleHTTP()
		loads, oldRenders, newRenders := 0, 0, 0
		hooks := &wapBookViewHTTPHooks{
			Load: func(current *auth.WAPBookViewState, base auth.WAPHomepageSteps, _ auth.WAPBookViewPageSteps) error {
				loads++
				if current != s {
					t.Fatal("load frame replaced")
				}
				bookListLifecycleLocked(t, f.Sessions, true)
				s.Ver = legacy.TextFromString(version)
				return nil
			},
			Render: func(current *auth.WAPBookViewState, p render.WAPBookViewRenderSteps) (bool, error) {
				oldRenders++
				return false, p.Tail.Write(legacy.TextFromString("old-wml"))
			},
			ReferenceRender: func(current *auth.WAPBookViewState, p render.WAPReferenceBookViewRenderSteps) (bool, error) {
				newRenders++
				if current != s {
					t.Fatal("render frame replaced")
				}
				bookListLifecycleLocked(t, f.Sessions, true)
				token, err := p.Actions.ReplyActionToken(s)
				if err != nil || len(token) != 32 {
					t.Fatal("request Session token unavailable", token, err)
				}
				return false, p.Tail.Common.Write(append(legacy.TextFromString("reference:"), token...))
			},
		}
		if err := f.loadBookViewHTTPProfile(h, s, frame, hooks); err != nil {
			t.Fatal(err)
		}
		if loads != 1 || oldRenders+newRenders != 1 || !h.ended || !h.committed {
			t.Fatal(loads, oldRenders, newRenders)
		}
		if version == "1" {
			if oldRenders != 1 || w.Body.String() != "old-wml" {
				t.Fatal(w.Body.String())
			}
		} else {
			if newRenders != 1 || !strings.HasPrefix(w.Body.String(), "reference:") {
				t.Fatal(w.Body.String())
			}
		}
		if len(w.Header().Values("Set-Cookie")) != 1 {
			t.Fatal("session acquisition duplicated")
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPReferenceBookHTTPStopsOnLoadRenderFailureOrEnd(t *testing.T) {
	for _, stage := range []string{"load-fail", "render-fail", "render-end"} {
		frame := referenceHTTPPrepared(t)
		s := frame.Preparation.Page
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookViewLifecycleHTTP()
		renders := 0
		stop := errors.New("stop")
		hooks := &wapBookViewHTTPHooks{Load: func(*auth.WAPBookViewState, auth.WAPHomepageSteps, auth.WAPBookViewPageSteps) error {
			if stage == "load-fail" {
				return stop
			}
			return nil
		}, Render: func(*auth.WAPBookViewState, render.WAPBookViewRenderSteps) (bool, error) {
			t.Fatal("reference fell back after failure")
			return false, nil
		}, ReferenceRender: func(_ *auth.WAPBookViewState, p render.WAPReferenceBookViewRenderSteps) (bool, error) {
			renders++
			if err := p.Tail.Common.Write(legacy.TextFromString("partial")); err != nil {
				return false, err
			}
			if stage == "render-end" {
				return true, p.Tail.Common.End()
			}
			return false, stop
		}}
		err := f.loadBookViewHTTPProfile(h, s, frame, hooks)
		if stage == "render-end" {
			if err != nil || !h.ended || w.Body.String() != "partial" {
				t.Fatal(err, w.Body.String())
			}
		} else {
			if err != stop || h.ended || h.committed || w.Body.Len() != 0 {
				t.Fatal(stage, err)
			}
		}
		if stage == "load-fail" && renders != 0 || stage != "load-fail" && renders != 1 {
			t.Fatal(stage, renders)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPReferenceBookHTTPEnabledConstructorAndClosedBase(t *testing.T) {
	x := legacy.TextFromString
	generated := 0
	f := LegacyFlow{ReferencePostTemplate: true, Sessions: bookListLifecycleSession(t, func() { generated++ })}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := (WAPHomepageRuntime{f}).ServeWAPBookView(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal("constructor did not precede Request/Session", err, generated)
	}
	var err error
	f.WAPSettings, err = legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	f.WAPStatics = &WAPPageStatics{CloseTip: x("closed")}
	w := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "http://localhost/bbs/book_view.aspx?id=568", nil)
	if err := (WAPHomepageRuntime{f}).ServeWAPBookView(c); err != nil || !strings.Contains(w.Body.String(), "closed") || generated != 1 {
		t.Fatal(err, w.Body.String(), generated)
	}
	if strings.Contains(w.Body.String(), "titleview") {
		t.Fatal("closed base entered template")
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}
