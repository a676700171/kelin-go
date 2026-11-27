package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func bookViewLifecycleState(t *testing.T) *auth.WAPBookViewState {
	t.Helper()
	s, err := auth.NewWAPBookViewState(func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "KL_ShowPreNextTitle_bbs" {
			return legacy.TextFromString("1"), nil
		}
		return legacy.TextFromString("kelin"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func bookViewLifecycleHTTP() (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/bbs/Book_View.aspx?siteid=1000&id=101&view=query", strings.NewReader("view=form"))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

func TestWAPBookViewLifecycleConstructorFailurePrecedesRequestAndSession(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := f.ServeWAPBookView(c); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal("derived configuration did not precede request", err)
	}
	if generated != 0 || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed constructor acquired/published a session")
	}
}

func TestWAPBookViewLifecycleClosedBaseStopsBeforeDerivedAndRender(t *testing.T) {
	for _, header := range []string{"", ASPNETSessionCookieName + "=ABCDEFGHIJKLMNOPQRSTUVWX", ASPNETSessionCookieName + "=invalid"} {
		t.Run(header, func(t *testing.T) {
			generated := 0
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ }),
				WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")},
				Now:        func() time.Time { t.Fatal("closed page reached business clock"); return time.Time{} },
				TickCount:  func() (int32, error) { t.Fatal("closed page reached Random"); return 0, nil }}
			h, w := bookViewLifecycleHTTP()
			h.context.Request.Header.Set("Cookie", header)
			s := bookViewLifecycleState(t)
			frame, book := s.WAPLoadBodyState, s.Book
			if err := f.loadBookViewHTTP(h, s); err != nil {
				t.Fatal(err)
			}
			want := "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>"
			if w.Code != 200 || w.Body.String() != want || !h.ended || s.WAPLoadBodyState != frame || s.Book != book || s.Site != nil || s.ReplyList != nil || len(*s.HTML) != 0 {
				t.Fatal("terminal base response entered detail Load/render", w.Code, w.Body.String())
			}
			cookies := w.Header().Values("Set-Cookie")
			if header == ASPNETSessionCookieName+"=ABCDEFGHIJKLMNOPQRSTUVWX" {
				if generated != 0 || len(cookies) != 0 {
					t.Fatal("valid unknown session ID was replaced", generated, cookies)
				}
			} else {
				wantCookie, _ := ASPNETSessionCookieHeader("abcdefghijklmnopqrstuvwx")
				if generated != 1 || len(cookies) != 1 || cookies[0] != wantCookie {
					t.Fatal("missing/invalid session replacement changed", generated, cookies)
				}
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

// Controlled Load/render boundaries verify real transport/session and lazy
// binders, not complete original HTTP or database purchase compatibility.
func TestWAPBookViewLifecycleOrderSameFrameAndSession(t *testing.T) {
	var stages []string
	s, err := auth.NewWAPBookViewState(func(name legacy.Text) (legacy.Text, error) {
		stages = append(stages, name.String())
		return legacy.TextFromString("kelin"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	frame, wml, book, html := s.WAPLoadBodyState, s.WML, s.Book, s.HTML
	f := LegacyFlow{Sessions: bookListLifecycleSession(t, func() { stages = append(stages, "session") })}
	f.WAPSettings, err = legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	h, w := bookViewLifecycleHTTP()
	hooks := &wapBookViewHTTPHooks{
		Load: func(got *auth.WAPBookViewState, base auth.WAPHomepageSteps, page auth.WAPBookViewPageSteps) error {
			stages = append(stages, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if got != s || got.WAPLoadBodyState != frame || got.WML != wml || got.Book != book || got.HTML != html {
				t.Fatal("detail/shared frame was replaced")
			}
			if base.Page.Visit == nil || base.Page.Top == nil || base.Body.ShowTip == nil || page.Business.NewBBS == nil || page.Business.GetModel == nil || page.Business.UpdateXiNuHan == nil || page.CheckFunction == nil || page.CheckViewSubMoney == nil {
				t.Fatal("base/detail dependencies were not lazily bound")
			}
			value, err := page.RequestValue(legacy.TextFromString("view"))
			if err != nil || value.String() != "form" {
				t.Fatal("Form-before-Query changed", value, err)
			}
			input, err := base.Input.SID.Session()
			if err != nil || input == nil {
				t.Fatal("SID session missing", err)
			}
			if err := input.Set(legacy.TextFromString("detail"), legacy.TextFromString("same-session")); err != nil {
				t.Fatal(err)
			}
			tail, err := base.Completion.Tail.Session()
			if err != nil || tail != input {
				t.Fatal("SID/Tail session owners diverged", err)
			}
			item, err := tail.Get(legacy.TextFromString("detail"))
			if err != nil || item == nil {
				t.Fatal("shared session value missing", err)
			}
			value, err = item.ToString()
			if err != nil || value.String() != "same-session" {
				t.Fatal("shared session value changed", value, err)
			}
			return nil
		},
		Render: func(got *auth.WAPBookViewState, p render.WAPBookViewRenderSteps) (bool, error) {
			stages = append(stages, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if got != s || got.WAPLoadBodyState != frame || got.WML != wml || got.Book != book || got.HTML != html || p.Begin.Top == nil || p.Upper.Query == nil || p.Upper.Medal == nil || p.Tail.Convert == nil || p.Tail.Down == nil || p.Tail.End == nil {
				t.Fatal("render lost shared frame/dependencies")
			}
			write, err := p.Begin.Response()
			if err != nil || write == nil {
				t.Fatal("render response not bound", err)
			}
			if err := write(legacy.TextFromString("detail-render")); err != nil {
				return false, err
			}
			if w.Body.Len() != 0 || h.committed {
				t.Fatal("render committed before normal completion")
			}
			return false, p.Tail.Write(legacy.TextFromString("\r\n"))
		},
	}
	if err := f.loadBookViewHTTPWithHooks(h, s, hooks); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stages, []string{"InstanceName", "KL_ShowPreNextTitle_bbs", "session", "load", "render"}) || w.Body.String() != "detail-render\r\n" || !h.ended || !h.committed {
		t.Fatal("detail lifecycle order/output", stages, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPBookViewLifecycleInvalidFrameAndSessionStopBeforeLoad(t *testing.T) {
	for _, s := range []*auth.WAPBookViewState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadBookViewHTTP(nil, s); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid shared frame reached request", err)
		}
	}
	h, w := bookViewLifecycleHTTP()
	called := false
	err := (LegacyFlow{}).loadBookViewHTTPWithHooks(h, bookViewLifecycleState(t), &wapBookViewHTTPHooks{Load: func(*auth.WAPBookViewState, auth.WAPHomepageSteps, auth.WAPBookViewPageSteps) error {
		called = true
		return nil
	}})
	if !errors.Is(err, ErrSessionStoreDependencies) || called || h.committed || h.ended || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed session acquisition bypassed", err)
	}
}

func TestWAPBookViewLifecycleFailurePreservesPrefixAndDoesNotFakeEnd(t *testing.T) {
	for _, stage := range []string{"load", "render"} {
		for _, failure := range []error{auth.ErrWAPBookViewPending, auth.ErrWAPUserVisitDALPending, ErrWAPHomepageResponseEnded, errors.New("native failure")} {
			t.Run(stage+"/"+failure.Error(), func(t *testing.T) {
				f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
				h, w := bookViewLifecycleHTTP()
				renders := 0
				hooks := &wapBookViewHTTPHooks{
					Load: func(*auth.WAPBookViewState, auth.WAPHomepageSteps, auth.WAPBookViewPageSteps) error {
						if stage == "load" {
							if err := h.Write(legacy.TextFromString("partial")); err != nil {
								return err
							}
							return failure
						}
						return nil
					},
					Render: func(*auth.WAPBookViewState, render.WAPBookViewRenderSteps) (bool, error) {
						renders++
						if err := h.Write(legacy.TextFromString("partial")); err != nil {
							return false, err
						}
						return false, failure
					},
				}
				if err := f.loadBookViewHTTPWithHooks(h, bookViewLifecycleState(t), hooks); err != failure {
					t.Fatal("Load/render failure swallowed or converted", err)
				}
				if h.ended || h.committed || w.Body.Len() != 0 || h.buffer.String() != "partial" || stage == "load" && renders != 0 || stage == "render" && renders != 1 {
					t.Fatal("failure rolled back, completed, or entered next stage", renders, w.Body.String())
				}
				bookListLifecycleLocked(t, f.Sessions, false)
			})
		}
	}
}

func TestWAPBookViewLifecycleActualEndStopsAtEitherStage(t *testing.T) {
	for _, stage := range []string{"load", "render"} {
		for _, swallow := range []bool{false, true} {
			t.Run(stage+"/"+map[bool]string{false: "sentinel", true: "already-ended"}[swallow], func(t *testing.T) {
				f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
				h, w := bookViewLifecycleHTTP()
				renders := 0
				end := func() error {
					if err := h.Write(legacy.TextFromString("terminal")); err != nil {
						return err
					}
					err := h.End()
					if swallow && errors.Is(err, ErrWAPHomepageResponseEnded) {
						return nil
					}
					return err
				}
				hooks := &wapBookViewHTTPHooks{
					Load: func(*auth.WAPBookViewState, auth.WAPHomepageSteps, auth.WAPBookViewPageSteps) error {
						if stage == "load" {
							return end()
						}
						return nil
					},
					Render: func(*auth.WAPBookViewState, render.WAPBookViewRenderSteps) (bool, error) {
						renders++
						return true, end()
					},
				}
				if err := f.loadBookViewHTTPWithHooks(h, bookViewLifecycleState(t), hooks); err != nil {
					t.Fatal(err)
				}
				if !h.ended || !h.committed || w.Body.String() != "terminal" || stage == "load" && renders != 0 || stage == "render" && renders != 1 {
					t.Fatal("actual End duplicated output or entered next stage", renders, w.Body.String())
				}
				bookListLifecycleLocked(t, f.Sessions, false)
			})
		}
	}
}

func TestWAPBookViewLifecycleEndedTransportDoesNotSwallowUnrelatedFailure(t *testing.T) {
	f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
	h, w := bookViewLifecycleHTTP()
	failure := errors.New("after End")
	err := f.loadBookViewHTTPWithHooks(h, bookViewLifecycleState(t), &wapBookViewHTTPHooks{Load: func(*auth.WAPBookViewState, auth.WAPHomepageSteps, auth.WAPBookViewPageSteps) error {
		if err := h.Write(legacy.TextFromString("terminal")); err != nil {
			return err
		}
		_ = h.End()
		return failure
	}})
	if err != failure || w.Body.String() != "terminal" || !h.ended || !h.committed {
		t.Fatal("actual End swallowed an unrelated failure", err, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}
