package httpapp

import (
	"context"
	"errors"
	"math"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func referenceReplyHTTPFrame(t *testing.T) *auth.WAPReferenceBookReplyState {
	t.Helper()
	x := legacy.TextFromString
	s, err := auth.NewWAPReferenceBookReplyState(func(legacy.Text) (legacy.Text, error) { return x(""), nil })
	if err != nil {
		t.Fatal(err)
	}
	view := referenceHTTPPrepared(t).Preparation.Page
	r := s.Page
	r.WAPLoadBodyState, r.Book = view.WAPLoadBodyState, view.Book
	r.ID, r.LPage, r.Reply, r.OT = x("568"), x("4"), x("0"), x("1")
	r.ReplyShowInfo, r.LinkURL = x("draft"), x("<pagination/>")
	r.SiteID, r.ClassID, r.Ver, r.Lang, r.HTTPStart = x("1000"), x("873"), x("2"), x("0"), x("/")
	r.User = auth.NewWAPUserModel()
	r.Class.BBSFace, r.Class.BBSType = x("_"), x("_")
	r.ReplyList = view.ReplyList
	s.ShowAjax = x("1")
	return s
}

func TestWAPReferenceBookReplyHTTPRenderRealSessionAndWholePageConversion(t *testing.T) {
	for _, web := range []bool{false, true} {
		frame := referenceReplyHTTPFrame(t)
		s, x := frame.Page, legacy.TextFromString
		f := runtimeWAPRender(t)
		store := bookListLifecycleSession(t, nil)
		session, _, err := store.Open(nil)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "http://localhost/bbs/book_re.aspx?siteid=1000&classid=873&id=568", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		top, down, convert := 0, 0, 0
		base := auth.WAPHomepageSteps{}
		base.Body.User = auth.WAPUserModelAccessors()
		base.Page.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { top++; return x("<TOP>"), nil }
		base.Page.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { down++; return x("<DOWN>"), nil }
		base.Page.Convert = func(value legacy.Text, current *auth.WAPWMLContext) (legacy.Text, error) {
			convert++
			if current != s.WML {
				t.Fatal("different WML")
			}
			return value, nil
		}
		p := render.WAPReferenceBookReplyRenderSteps{WAPBookReplyRenderSteps: render.WAPBookReplyRenderSteps{
			WEB: func(legacy.Text) (legacy.Text, error) {
				if web {
					return x("<WEB>[view]</WEB>"), nil
				}
				return x(""), nil
			},
			FormatDate:   func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("11-09 01:00"), nil },
			CheckManager: func(legacy.Text, legacy.Text) (bool, error) { return false, nil },
		}}
		p, err = f.bindReferenceBookReplyRender(context.Background(), frame, h, session, base, p)
		if err != nil || top != 0 || convert != 0 || len(h.buffer) != 0 {
			t.Fatal("eager binder", err)
		}
		ended, err := render.RenderWAPReferenceBookReply(s, p)
		if web {
			if !ended || !errors.Is(err, ErrWAPHomepageResponseEnded) || down != 0 {
				t.Fatal(ended, err, down)
			}
		} else {
			if ended || err != nil || down != 1 {
				t.Fatal(ended, err, down)
			}
			if err := h.Complete(); err != nil {
				t.Fatal(err)
			}
		}
		body := w.Body.String()
		for _, marker := range []string{`id="bbsrelist"`, `<prepared-reply/>`, `<pagination/>`, `<form name="f"`, `klSyncReplyActionToken(num);`, `background:url(/bbs/head/r.gif)`} {
			if !strings.Contains(body, marker) {
				t.Fatalf("missing %s in %s", marker, body)
			}
		}
		key := auth.WAPReferenceActionTokenKey(x("bbs_reply_add"), x("568:1000:873"))
		token, ok := session.GetText(key.String())
		if !ok || len(token) != 32 || !strings.Contains(body, `name="actiontoken" value="`+token.String()+`"`) {
			t.Fatal("real session token absent")
		}
		if top != 1 || convert != 1 || s.K != 0 || s.PageSize != 0 || s.CurrentPage != 0 || frame.Counter != 1 {
			t.Fatalf("duplicate conversion or legacy counters: %d %d %d %+v", top, convert, frame.Counter, s)
		}
		if !web && !strings.HasSuffix(body, "<DOWN>\r\n") {
			t.Fatal("missing literal tail")
		}
	}
}

func TestWAPReferenceBookReplyHTTPBoundInt64IdentityAndCollationEscape(t *testing.T) {
	f := runtimeWAPRender(t)
	frame := referenceReplyHTTPFrame(t)
	x := legacy.TextFromString
	p, err := f.bindReferenceBookReplyRender(context.Background(), frame, nil, nil, auth.WAPHomepageSteps{}, render.WAPReferenceBookReplyRenderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	frame.Counter, frame.PageSize, frame.CurrentPage = math.MaxInt64, math.MaxInt64-1, math.MaxInt64-2
	for _, c := range []struct {
		get  func(*auth.WAPBookReplyState) (int64, error)
		want int64
	}{{p.Counter, math.MaxInt64}, {p.PageSize, math.MaxInt64 - 1}, {p.CurrentPage, math.MaxInt64 - 2}} {
		if value, err := c.get(frame.Page); err != nil || value != c.want {
			t.Fatal(value, err)
		}
	}
	old := frame.Page
	frame.Page = &auth.WAPBookReplyState{}
	if _, err := p.Counter(old); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("replaced frame accepted", err)
	}
	frame.Page = old
	for _, stage := range []string{"top", "count"} {
		t.Run(stage, func(t *testing.T) {
			frame := referenceReplyHTTPFrame(t)
			frame.Page.Class.IsModel = 10
			frame.Page.Book.BookRe = 1
			steps := auth.WAPReferenceBookReplyShowClassSteps{WAPBookReplyShowClassSteps: auth.WAPBookReplyShowClassSteps{
				RequestValue: func(key legacy.Text) (legacy.Text, error) {
					if stage == "count" && key.String() == "mainuserid" {
						return x("7"), nil
					}
					return x(""), nil
				},
				NewReply: func(legacy.Text) (any, error) { return &struct{}{}, nil },
				GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*auth.WAPBBSReplyList, error) {
					return nil, nil
				},
			}, PageLink: func(_, _ legacy.Text, _, _, _ int64, url, _ legacy.Text) (legacy.Text, error) { return url, nil },
				GetListTopVo: func(any, legacy.Text, int32) (*auth.WAPBBSReplyList, error) {
					if stage != "top" {
						t.Fatal("count branch reached Top")
					}
					return nil, auth.ErrWAPBBSAccessPending
				}, GetListCount: func(any, legacy.Text) (int32, error) {
					if stage != "count" {
						t.Fatal("Top branch reached Count")
					}
					return 0, auth.ErrWAPBBSAccessPending
				}}
			steps = f.bindReferenceBookReplyShowClass(context.Background(), frame, nil, auth.WAPHomepageSteps{}, steps)
			if err := auth.LoadWAPReferenceBookReplyShowClass(frame, steps); !errors.Is(err, auth.ErrWAPBBSAccessPending) || frame.Page.ERROR.String() != "" {
				t.Fatal("unqualified comparison swallowed", err, frame.Page.ERROR)
			}
		})
	}
}

func TestWAPReferenceBookReplyHTTPDispatchOneSessionAndLoad(t *testing.T) {
	for _, version := range []string{"1", "2", "5"} {
		frame := referenceReplyHTTPFrame(t)
		s := frame.Page
		x := legacy.TextFromString
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookViewLifecycleHTTP()
		loads, oldRenders, newRenders := 0, 0, 0
		hooks := &wapBookReplyHTTPHooks{
			Load: func(current *auth.WAPBookReplyState, _ auth.WAPHomepageSteps, _ auth.WAPBookReplyPageSteps) error {
				loads++
				if current != s {
					t.Fatal("frame changed")
				}
				bookListLifecycleLocked(t, f.Sessions, true)
				s.Ver = x(version)
				return nil
			},
			Render: func(_ *auth.WAPBookReplyState, p render.WAPBookReplyRenderSteps) (bool, error) {
				oldRenders++
				return false, p.Write(x("old"))
			},
			ReferenceRender: func(current *auth.WAPBookReplyState, p render.WAPReferenceBookReplyRenderSteps) (bool, error) {
				newRenders++
				token, err := p.ReplyActionToken(current)
				if err != nil || len(token) != 32 {
					t.Fatal(token, err)
				}
				frame.Counter = math.MaxInt64
				value, err := p.Counter(current)
				if err != nil {
					t.Fatal(err)
				}
				return false, p.Write(x("reference:" + strconv.FormatInt(value, 10)))
			},
		}
		if err := f.loadBookReplyHTTPProfile(h, s, frame, hooks); err != nil {
			t.Fatal(err)
		}
		if loads != 1 || oldRenders+newRenders != 1 || len(w.Header().Values("Set-Cookie")) != 1 || !h.ended {
			t.Fatal(loads, oldRenders, newRenders)
		}
		if version == "1" {
			if oldRenders != 1 || w.Body.String() != "old" {
				t.Fatal(w.Body.String())
			}
		} else if newRenders != 1 || w.Body.String() != "reference:9223372036854775807" {
			t.Fatal(w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPReferenceBookReplyHTTPStopsWithoutRenderingTwice(t *testing.T) {
	for _, stage := range []string{"load", "render", "end"} {
		frame := referenceReplyHTTPFrame(t)
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookViewLifecycleHTTP()
		stop := errors.New("stop")
		renders := 0
		hooks := &wapBookReplyHTTPHooks{
			Load: func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error {
				if stage == "load" {
					return stop
				}
				return nil
			},
			Render: func(*auth.WAPBookReplyState, render.WAPBookReplyRenderSteps) (bool, error) {
				t.Fatal("fell back")
				return false, nil
			},
			ReferenceRender: func(_ *auth.WAPBookReplyState, p render.WAPReferenceBookReplyRenderSteps) (bool, error) {
				renders++
				if err := p.Write(legacy.TextFromString("partial")); err != nil {
					return false, err
				}
				if stage == "end" {
					return true, p.End()
				}
				return false, stop
			},
		}
		err := f.loadBookReplyHTTPProfile(h, frame.Page, frame, hooks)
		if stage == "end" {
			if err != nil || w.Body.String() != "partial" {
				t.Fatal(err)
			}
		} else if !errors.Is(err, stop) || w.Body.Len() != 0 {
			t.Fatal(err, w.Body.String())
		}
		if stage == "load" && renders != 0 || stage != "load" && renders != 1 {
			t.Fatal(renders)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}
