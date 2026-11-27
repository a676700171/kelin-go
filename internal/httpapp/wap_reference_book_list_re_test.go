package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookListReBindingLazyAndFrame(t *testing.T) {
	s := bookListLifecycleState(t)
	f := auth.NewWAPReferenceBookListPresentation(s)
	oldCalls := 0
	p := auth.WAPBookListPageSteps{New: auth.WAPBookListNewSteps{Count: func(any, legacy.Text) (int32, error) {
		oldCalls++
		return 31, nil
	}}}
	got, err := (LegacyFlow{}).bindReferenceBookListPage(context.Background(), s, f, auth.WAPHomepageSteps{}, p)
	if err != nil || got.Re == nil || f.ReplyRanking != nil || p.Re != nil || oldCalls != 0 {
		t.Fatal("binding eagerly activated the re action or changed old steps", err)
	}
	if err := got.Re(bookListLifecycleState(t)); !errors.Is(err, auth.ErrWAPBookListPending) || f.ReplyRanking != nil {
		t.Fatal("accepted another page", err)
	}
	if n, err := got.New.Count(nil, nil); err != nil || n != 31 || oldCalls != 1 {
		t.Fatal("re binding replaced another action's BLL", n, err)
	}
}

func TestWAPReferenceBookListReHTTPSelectionAndTerminal(t *testing.T) {
	for _, stage := range []string{"success", "render-end", "render-fail", "load-fail", "foreign-frame", "unprepared", "legacy-wml"} {
		t.Run(stage, func(t *testing.T) {
			s := bookListLifecycleState(t)
			frame := auth.NewWAPReferenceBookListPresentation(s)
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
			h, w := bookListLifecycleHTTP()
			stop := errors.New("controlled re failure")
			loads, renders, oldRenders := 0, 0, 0
			hooks := &wapBookListHTTPHooks{
				Load: func(current *auth.WAPBookListState, base auth.WAPHomepageSteps, p auth.WAPBookListPageSteps) error {
					loads++
					bookListLifecycleLocked(t, f.Sessions, true)
					if current != s || p.Re != nil || p.Presentation != nil || base.Completion.ReferenceLayout == nil {
						t.Fatal("new action was selected before the original base load")
					}
					if stage == "load-fail" {
						return stop
					}
					s.Ver, s.Action = legacy.TextFromString("2"), legacy.TextFromString("re")
					frame.ReplyRanking = &auth.WAPBookListReState{WAPBookListState: s}
					frame.Begun, frame.StylePrepared, frame.UsersPrepared = true, true, stage != "unprepared"
					if stage == "foreign-frame" {
						frame.ReplyRanking.WAPBookListState = bookListLifecycleState(t)
					}
					if stage == "legacy-wml" {
						s.Ver = legacy.TextFromString("1")
					}
					return nil
				},
				ReferenceRender: func(*auth.WAPBookListState, auth.WAPReferenceBookListRenderSteps) error {
					t.Fatal("re fell back to ordinary reference rendering")
					return nil
				},
				Render: func(current *auth.WAPBookListState, p auth.WAPBookListRenderSteps) error {
					oldRenders++
					if stage != "legacy-wml" || current != s {
						t.Fatal("unexpected old renderer")
					}
					return p.LiteralWrite(legacy.TextFromString("old"))
				},
				ReferenceReRender: func(current *auth.WAPBookListReState, p auth.WAPBookListReRenderSteps) error {
					renders++
					bookListLifecycleLocked(t, f.Sessions, true)
					if current != frame.ReplyRanking || current.WAPBookListState != s || p.Title == nil || p.ShowTime == nil || p.Nickname == nil || p.Rewrite == nil {
						t.Fatal("re renderer lost its page or real display dependencies")
					}
					response, err := p.Common.Response()
					if err != nil {
						return err
					}
					if err := response.Write(legacy.TextFromString("re-result")); err != nil {
						return err
					}
					if stage == "render-end" {
						return response.End()
					}
					if stage == "render-fail" {
						return stop
					}
					return nil
				},
			}
			err := f.loadBookListHTTPProfile(h, s, frame, hooks)
			if loads != 1 || len(w.Header().Values("Set-Cookie")) != 1 {
				t.Fatal("duplicate load/session", loads, w.Header())
			}
			switch stage {
			case "load-fail", "render-fail":
				if !errors.Is(err, stop) || h.committed || w.Body.Len() != 0 {
					t.Fatal("failure was swallowed or buffered response committed", err, w.Body.String())
				}
			case "foreign-frame", "unprepared":
				if !errors.Is(err, auth.ErrWAPBookListPending) || renders != 0 || h.committed {
					t.Fatal("invalid presentation rendered", err, renders)
				}
			case "legacy-wml":
				if err != nil || renders != 0 || oldRenders != 1 || w.Body.String() != "old" {
					t.Fatal("old version boundary changed", err, renders, oldRenders)
				}
			default:
				if err != nil || renders != 1 || oldRenders != 0 || w.Body.String() != "re-result" || !h.ended || !h.committed {
					t.Fatal("re result/terminal lost", err, renders, w.Body.String())
				}
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}
