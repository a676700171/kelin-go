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
)

func bookListLifecycleSession(t *testing.T, generated func()) *ASPNETSessionStore {
	t.Helper()
	sessions, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return time.Unix(1000, 0) }, func() (string, error) {
		if generated != nil {
			generated()
		}
		return "abcdefghijklmnopqrstuvwx", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sessions
}

func bookListLifecycleState(t *testing.T) *auth.WAPBookListState {
	t.Helper()
	s, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return legacy.TextFromString("kelin"), nil })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func bookListLifecycleHTTP() (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/bbs/Book_List.aspx?action=hot&siteid=1000", strings.NewReader("action=new"))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

func bookListLifecycleLocked(t *testing.T, sessions *ASPNETSessionStore, want bool) {
	t.Helper()
	sessions.mu.Lock()
	entry := sessions.entries["abcdefghijklmnopqrstuvwx"]
	sessions.mu.Unlock()
	if entry == nil {
		t.Fatal("request session was not acquired")
	}
	unlocked := entry.request.TryLock()
	if unlocked {
		entry.request.Unlock()
	}
	if unlocked == want {
		t.Fatal("request-wide session lock changed", want, unlocked)
	}
}

func TestWAPBookListLifecycleConstructorFailurePrecedesHTTPAndSession(t *testing.T) {
	generated := 0
	runtime := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	// A missing request must not be reached before the original configuration.
	if err := runtime.ServeWAPBookList(c); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal("derived constructor did not precede HTTP", err)
	}
	if generated != 0 || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed constructor acquired or published a request")
	}
}

func TestWAPBookListLifecycleClosedBaseUsesRealSessionAndStops(t *testing.T) {
	for _, header := range []string{"", ASPNETSessionCookieName + "=ABCDEFGHIJKLMNOPQRSTUVWX", ASPNETSessionCookieName + "=invalid"} {
		t.Run(header, func(t *testing.T) {
			generated := 0
			flow := LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ }),
				WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")},
				Now:        func() time.Time { t.Fatal("closed page reached body clock"); return time.Time{} },
				TickCount:  func() (int32, error) { t.Fatal("closed page reached input Random"); return 0, nil }}
			h, w := bookListLifecycleHTTP()
			h.context.Request.Header.Set("Cookie", header)
			s := bookListLifecycleState(t)
			frame := s.WAPLoadBodyState
			if err := flow.loadBookListHTTP(h, s); err != nil {
				t.Fatal(err)
			}
			want := "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>"
			if w.Code != 200 || w.Body.String() != want || !h.ended || s.WAPLoadBodyState != frame || s.Site != nil || s.List != nil || len(*s.HTML) != 0 {
				t.Fatal("base terminal response reached derived Load/render", w.Code, w.Body.String())
			}
			cookies := w.Header().Values("Set-Cookie")
			if header == ASPNETSessionCookieName+"=ABCDEFGHIJKLMNOPQRSTUVWX" {
				if generated != 0 || len(cookies) != 0 {
					t.Fatal("valid unknown ID was replaced", generated, cookies)
				}
			} else {
				wantCookie, _ := ASPNETSessionCookieHeader("abcdefghijklmnopqrstuvwx")
				if generated != 1 || len(cookies) != 1 || cookies[0] != wantCookie {
					t.Fatal("missing/invalid session replacement", generated, cookies)
				}
			}
			bookListLifecycleLocked(t, flow.Sessions, false)
		})
	}
}

// Load/render are controlled boundaries here, not claimed native whole-page
// acceptance. The production binders and session/transport are not replaced.
func TestWAPBookListLifecycleBoundOrderSameFrameAndSession(t *testing.T) {
	var stages []string
	s, err := auth.NewWAPBookListState(func() (legacy.Text, error) {
		stages = append(stages, "constructor")
		return legacy.TextFromString("kelin"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	frame, wml := s.WAPLoadBodyState, s.WML
	s.Output = legacy.TextFromString("FORBIDDEN_INDEX_OUTPUT")
	flow := LegacyFlow{Sessions: bookListLifecycleSession(t, func() { stages = append(stages, "session") })}
	flow.WAPSettings, err = legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	h, w := bookListLifecycleHTTP()
	hooks := &wapBookListHTTPHooks{
		Load: func(got *auth.WAPBookListState, base auth.WAPHomepageSteps, page auth.WAPBookListPageSteps) error {
			stages = append(stages, "load")
			bookListLifecycleLocked(t, flow.Sessions, true)
			if got != s || got.WAPLoadBodyState != frame || got.WML != wml || got.InstanceName.String() != "kelin" {
				t.Fatal("derived constructor/shared frame was replaced")
			}
			if base.Page.Visit == nil || base.Page.Top == nil || base.Body.ShowTip == nil || page.New.Count == nil || page.New.GetList == nil || page.New.NewAd == nil || page.New.AdModel == nil || page.New.Visit == nil || page.IsManager == nil {
				t.Fatal("live base/derived dependencies were not bound")
			}
			value, err := page.New.RequestValue(legacy.TextFromString("action"))
			if err != nil || value.String() != "new" {
				t.Fatal("real request lost Form-before-Query", value, err)
			}
			input, err := base.Input.SID.Session()
			if err != nil || input == nil {
				t.Fatal("SID session is missing", err)
			}
			if err := input.Set(legacy.TextFromString("lifecycle"), legacy.TextFromString("same-session")); err != nil {
				t.Fatal(err)
			}
			tail, err := base.Completion.Tail.Session()
			if err != nil || tail != input {
				t.Fatal("base SID/Tail session owner diverged", err)
			}
			item, err := tail.Get(legacy.TextFromString("lifecycle"))
			if err != nil || item == nil {
				t.Fatal("same session value is missing", err)
			}
			text, err := item.ToString()
			if err != nil || text.String() != "same-session" {
				t.Fatal("same session value changed", text, err)
			}
			return nil
		},
		Render: func(got *auth.WAPBookListState, p auth.WAPBookListRenderSteps) error {
			stages = append(stages, "render")
			bookListLifecycleLocked(t, flow.Sessions, true)
			if got != s || got.WAPLoadBodyState != frame || got.WML != wml || p.Top == nil || p.Down == nil || p.WebList == nil || p.LiteralWrite == nil {
				t.Fatal("render lost the shared frame/dependencies")
			}
			response, err := p.Response()
			if err != nil || response == nil {
				t.Fatal("real Response was not bound", err)
			}
			if err := response.Write(legacy.TextFromString("forum-render")); err != nil {
				return err
			}
			if w.Body.Len() != 0 || h.committed {
				t.Fatal("render buffer committed before normal completion")
			}
			return p.LiteralWrite(legacy.TextFromString("\r\n"))
		},
	}
	if err := flow.loadBookListHTTPWithHooks(h, s, hooks); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stages, []string{"constructor", "session", "load", "render"}) || w.Body.String() != "forum-render\r\n" || !h.committed || !h.ended {
		t.Fatal("derived lifecycle order/output", stages, w.Body.String())
	}
	bookListLifecycleLocked(t, flow.Sessions, false)
}

func TestWAPBookListLifecycleMissingSessionStopsBeforeLoad(t *testing.T) {
	h, w := bookListLifecycleHTTP()
	called := false
	err := (LegacyFlow{}).loadBookListHTTPWithHooks(h, bookListLifecycleState(t), &wapBookListHTTPHooks{Load: func(*auth.WAPBookListState, auth.WAPHomepageSteps, auth.WAPBookListPageSteps) error {
		called = true
		return nil
	}})
	if !errors.Is(err, ErrSessionStoreDependencies) || called || h.committed || h.ended || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed session acquisition was bypassed", err)
	}
}

func TestWAPBookListLifecycleFailureRetainsPartialAndDoesNotFakeEnd(t *testing.T) {
	for _, stage := range []string{"load", "render"} {
		for _, failure := range []error{auth.ErrWAPAdShowDatasetPending, auth.ErrWAPUserVisitDALPending, ErrWAPHomepageResponseEnded, errors.New("native failure")} {
			t.Run(stage+"/"+failure.Error(), func(t *testing.T) {
				flow := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
				h, w := bookListLifecycleHTTP()
				renders := 0
				hooks := &wapBookListHTTPHooks{
					Load: func(*auth.WAPBookListState, auth.WAPHomepageSteps, auth.WAPBookListPageSteps) error {
						if stage == "load" {
							if err := h.Write(legacy.TextFromString("partial")); err != nil {
								return err
							}
							return failure
						}
						return nil
					},
					Render: func(*auth.WAPBookListState, auth.WAPBookListRenderSteps) error {
						renders++
						if err := h.Write(legacy.TextFromString("partial")); err != nil {
							return err
						}
						return failure
					},
				}
				if err := flow.loadBookListHTTPWithHooks(h, bookListLifecycleState(t), hooks); err != failure {
					t.Fatal("failure was converted/swallowed", err)
				}
				if h.committed || h.ended || w.Body.Len() != 0 || h.buffer.String() != "partial" || stage == "load" && renders != 0 || stage == "render" && renders != 1 {
					t.Fatal("failure completed, rolled back, or entered the next stage", renders, w.Body.String())
				}
				bookListLifecycleLocked(t, flow.Sessions, false)
			})
		}
	}
}

func TestWAPBookListLifecycleActualEndIsTerminalAtEitherStage(t *testing.T) {
	for _, stage := range []string{"load", "render"} {
		for _, swallow := range []bool{false, true} {
			t.Run(stage+"/"+map[bool]string{false: "sentinel", true: "already-ended"}[swallow], func(t *testing.T) {
				flow := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
				h, w := bookListLifecycleHTTP()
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
				hooks := &wapBookListHTTPHooks{
					Load: func(*auth.WAPBookListState, auth.WAPHomepageSteps, auth.WAPBookListPageSteps) error {
						if stage == "load" {
							return end()
						}
						return nil
					},
					Render: func(*auth.WAPBookListState, auth.WAPBookListRenderSteps) error { renders++; return end() },
				}
				if err := flow.loadBookListHTTPWithHooks(h, bookListLifecycleState(t), hooks); err != nil {
					t.Fatal(err)
				}
				if !h.ended || !h.committed || w.Body.String() != "terminal" || stage == "load" && renders != 0 || stage == "render" && renders != 1 {
					t.Fatal("terminal transport entered next stage or duplicated output", renders, w.Body.String())
				}
				bookListLifecycleLocked(t, flow.Sessions, false)
			})
		}
	}
}
