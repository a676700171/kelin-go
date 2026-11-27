package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func TestBookReplyHTTPRenderBindingPreservesEveryOverride(t *testing.T) {
	var input render.WAPBookReplyRenderSteps
	v := reflect.ValueOf(&input).Elem()
	calls := make([]int, v.NumField())
	for i := 0; i < v.NumField(); i++ {
		i := i
		kind := v.Field(i).Type()
		v.Field(i).Set(reflect.MakeFunc(kind, func([]reflect.Value) []reflect.Value {
			calls[i]++
			out := make([]reflect.Value, kind.NumOut())
			for j := range out {
				out[j] = reflect.Zero(kind.Out(j))
			}
			return out
		}))
	}
	bound := reflect.ValueOf((LegacyFlow{}).bindBookReplyRender(context.Background(), nil, nil, auth.WAPHomepageSteps{}, input))
	for i := 0; i < bound.NumField(); i++ {
		if calls[i] != 0 {
			t.Fatal("render binding evaluated an override", bound.Type().Field(i).Name)
		}
		field := bound.Field(i)
		args := make([]reflect.Value, field.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(field.Type().In(j))
		}
		field.Call(args)
		if calls[i] != 1 {
			t.Fatal("render binding replaced an override", bound.Type().Field(i).Name)
		}
	}
}

func TestBookReplyHTTPRenderBindingLazyDefaultsAndLiveState(t *testing.T) {
	s := bookReplyHTTPState(t)
	h, w := bookReplyHTTP()
	configCalls, clockCalls, chromeCalls := 0, 0, 0
	cache := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			configCalls++
			if name.String() == "InstanceName" {
				return legacy.TextFromString("kelin"), nil
			}
			return legacy.TextFromString("0"), nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { clockCalls++; return time.Unix(1000, 0), nil },
	}
	failure := errors.New("shared chrome stopped")
	base := auth.WAPHomepageSteps{}
	base.Page.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { chromeCalls++; return nil, failure }
	base.Page.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { chromeCalls++; return nil, failure }
	base.Page.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { chromeCalls++; return nil, failure }
	base.Body.User = auth.WAPUserModelAccessors()
	p := (LegacyFlow{WAPCache: cache}).bindBookReplyRender(context.Background(), s, h, base, render.WAPBookReplyRenderSteps{})
	if configCalls != 0 || clockCalls != 0 || chromeCalls != 0 || h.committed || h.ended || len(h.buffer) != 0 || w.Body.Len() != 0 {
		t.Fatal("render binding ran helpers or response")
	}
	for _, lang := range []string{"0", "2"} {
		s.Lang = legacy.TextFromString(lang)
		got, err := p.GetLang(legacy.TextFromString("first|second|third"))
		want := map[string]string{"0": "first", "2": "third"}[lang]
		if err != nil || got.String() != want {
			t.Fatal("render language captured stale state", got, err)
		}
	}
	for _, name := range []string{"one", "two"} {
		s.Site = &auth.WAPUserModel{SiteMoneyName: legacy.TextFromString(name), IsCheck: 1}
		got, err := p.SiteText(s.Site, "sitemoneyname")
		if err != nil || got.String() != name {
			t.Fatal("render lost base user text accessor", got, err)
		}
		gotNumber, err := p.SiteNumber(s.Site, "isCheck")
		if err != nil || gotNumber != 1 {
			t.Fatal("render lost base user number accessor", gotNumber, err)
		}
	}
	got, err := p.ArrayPart(legacy.TextFromString("a|b"), '|', 1)
	if err != nil || got.String() != "b" || configCalls != 6 || clockCalls != 2 {
		t.Fatal("render array bypassed WapTool initialization", got, err, configCalls, clockCalls)
	}
	if _, err := p.ArrayPart(nil, '|', 31); err != nil || configCalls != 6 || clockCalls != 2 {
		t.Fatal("render reran static cache constructor", err)
	}
	if _, err := p.Top(nil, nil); err != failure {
		t.Fatal("Top failure replaced", err)
	}
	if _, err := p.Down(nil); err != failure {
		t.Fatal("Down failure replaced", err)
	}
	if _, err := p.Convert(nil, nil); err != failure || chromeCalls != 3 {
		t.Fatal("Convert failure replaced", err, chromeCalls)
	}
	if _, err := p.WEB(nil); !errors.Is(err, auth.ErrWAPWebTemplatePending) {
		t.Fatal("missing WEB fabricated a successful empty template", err)
	}
	s.UserID = legacy.TextFromString("0")
	if manager, err := p.CheckManager(nil, nil); err != nil || manager {
		t.Fatal("guest manager check ran later dependencies", manager, err)
	}
	s.UserID = legacy.TextFromString("41")
	if _, err := p.CheckManager(nil, nil); err == nil {
		t.Fatal("member manager check silently used ordinal culture fallback")
	}
	date, err := p.FormatDate(legacy.CLRDateTimeValue{})
	if err != nil || date.String() != "01-01 00:00" {
		t.Fatal("render date did not use CLR civil format", date, err)
	}
}

func TestBookReplyHTTPRenderResponseUsesLiveReceiverAndActualEnd(t *testing.T) {
	h, w := bookReplyHTTP()
	p := (LegacyFlow{}).bindBookReplyRender(context.Background(), bookReplyHTTPState(t), h, auth.WAPHomepageSteps{}, render.WAPBookReplyRenderSteps{})
	write, err := p.Response()
	if err != nil || write == nil {
		t.Fatal("render response missing", err)
	}
	if err := write(legacy.TextFromString("discard")); err != nil {
		t.Fatal(err)
	}
	if err := p.Clear(); err != nil || len(h.buffer) != 0 {
		t.Fatal("render Clear did not affect actual buffered response", err)
	}
	if err := p.Write(legacy.TextFromString("terminal")); err != nil {
		t.Fatal(err)
	}
	if err := p.End(); !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || !h.committed || w.Body.String() != "terminal" {
		t.Fatal("render End was only a soft sentinel", err, w.Body.String())
	}
	h, _ = bookReplyHTTP()
	p = (LegacyFlow{}).bindBookReplyRender(context.Background(), nil, h, auth.WAPHomepageSteps{}, render.WAPBookReplyRenderSteps{})
	h.response = nil
	if _, err := p.Response(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null real Response was defaulted", err)
	}
	h.context.Request = nil
	if _, err := p.Response(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("missing incoming request did not fail first", err)
	}
}

func TestBookReplyHTTPRenderFailureAndActualEndDoNotFakeCompletion(t *testing.T) {
	for _, mode := range []string{"pending", "soft-end", "actual-end", "error-after-end"} {
		t.Run(mode, func(t *testing.T) {
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
			h, w := bookReplyHTTP()
			ordinary := errors.New("unrelated renderer failure after End")
			want := error(nil)
			if mode == "pending" {
				want = auth.ErrWAPBookReplyPending
			} else if mode == "soft-end" {
				want = ErrWAPHomepageResponseEnded
			} else if mode == "error-after-end" {
				want = ordinary
			}
			err := f.loadBookReplyHTTPWithHooks(h, bookReplyHTTPState(t), &wapBookReplyHTTPHooks{
				Load: func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error { return nil },
				Render: func(_ *auth.WAPBookReplyState, p render.WAPBookReplyRenderSteps) (bool, error) {
					bookListLifecycleLocked(t, f.Sessions, true)
					write, err := p.Response()
					if err != nil {
						return false, err
					}
					if err := write(legacy.TextFromString("reached-prefix")); err != nil {
						return false, err
					}
					if mode == "pending" || mode == "soft-end" {
						return true, want
					}
					end := p.End()
					if mode == "error-after-end" {
						return true, ordinary
					}
					return true, end
				},
			})
			if err != want {
				t.Fatal("renderer error was erased or actual End treated as failure", err, want)
			}
			if mode == "pending" || mode == "soft-end" {
				if h.ended || h.committed || w.Body.Len() != 0 || h.buffer.String() != "reached-prefix" {
					t.Fatal("renderer return flag/sentinel falsely committed transport")
				}
			} else if !h.ended || !h.committed || w.Body.String() != "reached-prefix" {
				t.Fatal("actual renderer End did not preserve exact response", w.Body.String())
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

// The base frame, BLL rows and chrome are controlled. Page_Load, showclass,
// renderer, HTTP buffering, Session and locking run their production logic.
// This is not a nonempty original-site HTTP or actual MySQL test.
func TestBookReplyHTTPPageLoadShowClassRenderTransport(t *testing.T) {
	for _, profile := range []string{"html", "wml", "web"} {
		t.Run(profile, func(t *testing.T) {
			f := runtimeWAPRender(t)
			f.Sessions = bookListLifecycleSession(t, nil)
			h, w := bookReplyHTTP()
			h.context.Request = h.context.Request.Clone(context.Background())
			h.context.Request.URL.RawQuery = "siteid=1000&id=41&action=class&page=1&lpage=3&ot=0"
			h.context.Request.Method = "GET"
			h.context.Request.Body = nil
			s := bookReplyHTTPState(t)
			frame, html, wml := s.WAPLoadBodyState, s.HTML, s.WML
			var stages []string
			queries, downCalls := 0, 0
			owner := &struct{}{}
			book := auth.NewWAPBBSModel()
			book.ID, book.BookRe, book.BookPub = 41, 2, legacy.TextFromString("99")
			ordinary := &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{
				{ID: 2, UserID: 12, Content: legacy.TextFromString("<b>second</b>"), Nickname: legacy.TextFromString("member12")},
				{ID: 1, UserID: 41, Content: legacy.TextFromString("first"), Nickname: legacy.TextFromString("member41")},
			}}
			top := &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: 9, UserID: 99, BookTop: 1, Content: legacy.TextFromString("pinned"), Nickname: legacy.TextFromString("owner")}}}
			err := f.loadBookReplyHTTPWithHooks(h, s, &wapBookReplyHTTPHooks{
				Load: func(got *auth.WAPBookReplyState, base auth.WAPHomepageSteps, page auth.WAPBookReplyPageSteps) error {
					stages = append(stages, "load")
					bookListLifecycleLocked(t, f.Sessions, true)
					got.SiteID, got.ClassID, got.UserID, got.SID, got.HTTPStart = legacy.TextFromString("1000"), legacy.TextFromString("7"), legacy.TextFromString("41"), legacy.TextFromString("sid"), legacy.TextFromString("/")
					got.Ver, got.Lang, got.R = legacy.TextFromString("2"), legacy.TextFromString("0"), legacy.TextFromString("nonce")
					if profile == "wml" {
						got.Ver = legacy.TextFromString("1")
					}
					got.WML.Ver, got.WML.Lang, got.WML.ShowLink, got.WML.ManagerLevel = got.Ver, got.Lang, legacy.TextFromString("0"), legacy.TextFromString("02")
					got.User = &auth.WAPUserModel{ManagerLevel: legacy.TextFromString("02")}
					got.Site = &auth.WAPUserModel{Version: legacy.TextFromString(""), MaxPerPageDefault: 10}
					got.Class = &auth.WAPClassModel{TypePath: legacy.TextFromString("BBS/INDEX.ASPX"), BBSFace: legacy.TextFromString("smile_smile.png"), BBSType: legacy.TextFromString("label_prompt|ignored"), Position: legacy.TextFromString("left"), Admin: legacy.TextFromString("")}
					page.NewBBSBLL = func(legacy.Text) (any, error) { stages = append(stages, "bbs"); return owner, nil }
					page.GetModel = func(saved any, id int64) (*auth.WAPBBSModel, error) {
						if saved != owner || id != 41 {
							t.Fatal("Page_Load changed BLL owner or request ID", saved, id)
						}
						stages = append(stages, "book")
						return book, nil
					}
					show := f.bindBookReplyShowClass(context.Background(), h, base, auth.WAPBookReplyShowClassSteps{
						NewReply: func(legacy.Text) (any, error) { return owner, nil },
						GetListVo: func(saved any, size, page int64, condition, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
							queries++
							if saved != owner || direction != 1 || fields.String() != "*" || order.String() != "id" || page != 1 {
								t.Fatal("showclass query arguments changed", saved, size, page, condition, total, direction)
							}
							if condition.String() == "devid='1000' and bookid=41 and ischeck=0 and book_top=1 " {
								if size != 10 || total != 10 {
									t.Fatal("showclass pinned query did not keep original fixed paging", size, total)
								}
								return top, nil
							}
							if condition.String() != "devid='1000' and bookid=41 and ischeck=0 and book_top=0 " || size != 10 || total != 2 {
								t.Fatal("showclass ordinary query changed", size, condition, total)
							}
							return ordinary, nil
						},
					})
					page.ShowClass = func(current *auth.WAPBookReplyState) error {
						stages = append(stages, "showclass")
						return auth.LoadWAPBookReplyShowClass(current, show)
					}
					return auth.LoadWAPBookReplyPage(got, page)
				},
				Render: func(got *auth.WAPBookReplyState, p render.WAPBookReplyRenderSteps) (bool, error) {
					stages = append(stages, "render")
					bookListLifecycleLocked(t, f.Sessions, true)
					if got != s || got.WAPLoadBodyState != frame || got.HTML != html || got.WML != wml || got.Book != book || got.ReplyList != ordinary || len(ordinary.Rows) != 3 || ordinary.Rows[0] != top.Rows[0] || got.ReplyShowInfo.String() != "prompt" {
						t.Fatal("renderer lost showclass state or list identity")
					}
					p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
						return legacy.TextFromString("<TOP>"), nil
					}
					p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) {
						downCalls++
						return legacy.TextFromString("<DOWN>"), nil
					}
					p.WEB = func(legacy.Text) (legacy.Text, error) {
						if profile == "web" {
							return legacy.TextFromString("<WEB>[view]</WEB>"), nil
						}
						return legacy.TextFromString(""), nil
					}
					p.Convert = func(value legacy.Text, current *auth.WAPWMLContext) (legacy.Text, error) {
						if current != wml {
							t.Fatal("renderer replaced WML conversion frame")
						}
						return value, nil
					}
					return render.RenderWAPBookReply(got, p)
				},
			})
			if err != nil || !h.ended || !h.committed || queries != 2 || !reflect.DeepEqual(stages, []string{"load", "bbs", "book", "showclass", "render"}) {
				t.Fatal("reply pipeline did not complete in original order", err, queries, stages)
			}
			body := w.Body.String()
			for _, piece := range []string{"pinned", "<b>second</b>", "first", "01-01 00:00", "book_view.aspx?siteid=1000", "name=\"action\" value=\"add\"", "Book_re_del.aspx?action=go", "reid=1", "prompt"} {
				if !strings.Contains(body, piece) {
					t.Fatal("reply production renderer lost output", piece, body)
				}
			}
			if strings.Contains(body, "Book_re_mod.aspx") || strings.Contains(body, "Book_re_top.aspx") {
				t.Fatal("ordinary member received moderator actions")
			}
			if profile == "web" {
				if downCalls != 0 || !strings.HasPrefix(body, "<WEB><div class=\"title\">") || !strings.HasSuffix(body, "</WEB>") || strings.Contains(body, "<TOP>") || strings.Contains(body, "<DOWN>") {
					t.Fatal("WEB Clear/End fell through to footer", downCalls, body)
				}
			} else {
				if downCalls != 1 || !strings.HasPrefix(body, "<TOP>") || !strings.HasSuffix(body, "<DOWN>\r\n") {
					t.Fatal("normal renderer did not flush its exact footer once", downCalls, body)
				}
			}
			if profile == "wml" {
				if !strings.Contains(body, "method=\"post\" accept-charset=\"utf-8\"") || !strings.Contains(body, "$(con"+"nonce"+"tent)") || !strings.Contains(body, "$(sendmsgnonce)") || strings.Contains(body, "<form") {
					t.Fatal("WML reply form lost POST or original nonce field names", body)
				}
			} else if !strings.Contains(body, "<form name=\"f\" action=\"/bbs/book_re.aspx\" method=\"get\">") || !strings.Contains(body, "<textarea name=\"content\"") {
				t.Fatal("HTML reply form changed original GET method or content field", body)
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}
