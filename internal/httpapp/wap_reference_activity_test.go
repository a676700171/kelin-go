package httpapp

import (
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type referenceActivityDispatch struct {
	PendingLoginFlow
	enabled bool
	calls   *int
}

func (f referenceActivityDispatch) ReferenceActivityEnabled() bool { return f.enabled }
func (f referenceActivityDispatch) ServeWAPReferenceActivity(c *gin.Context) error {
	*f.calls++
	c.String(200, "dynamic-activity")
	return nil
}

func TestWAPReferenceActivityRouterMethodsCasingAndOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, path := range []string{"/bbs/book_list_log.aspx", "/BBS/Book_List_Log.aspx", "/%62bs/book_list_log.aspx"} {
			for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
				calls := 0
				w := httptest.NewRecorder()
				Router(referenceActivityDispatch{enabled: enabled, calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?touserid=1000", nil))
				if enabled && (method == "GET" || method == "POST") {
					if w.Code != 200 || calls != 1 || w.Body.String() != "dynamic-activity" {
						t.Fatal(enabled, path, method, w.Code, calls)
					}
				} else if w.Code != 404 || calls != 0 {
					t.Fatal(enabled, path, method, w.Code, calls)
				}
			}
		}
	}
}

func TestWAPReferenceActivityTransportSameSessionLazyBindingsAndStops(t *testing.T) {
	for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
		t.Run(stop, func(t *testing.T) {
			generated, resolves := 0, 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("eager DB")
			}}}
			s := auth.NewWAPReferenceActivityState(legacy.TextFromString("saved"))
			h, w := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/bbs/Book_List_Log.aspx"
			h.context.Request.URL.RawQuery = "action=my&touserid=2"
			h.context.Request.Body = referenceReadCloser{strings.NewReader("action=friends&touserid=3")}
			h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			var log []string
			sentinel := errors.New("unmapped activity exception")
			err := f.loadReferenceActivityHTTP(h, s, &wapReferenceActivityHTTPHooks{
				Load: func(current *auth.WAPReferenceActivityState, base auth.WAPHomepageSteps, p auth.WAPReferenceActivityPageSteps) error {
					log = append(log, "load")
					bookListLifecycleLocked(t, f.Sessions, true)
					if current != s || resolves != 0 || p.IsLogin == nil || p.NewLog == nil || p.Count == nil || p.List == nil || p.PageLink == nil || base.Body.User.LookupUser == nil {
						t.Fatal("missing/eager bindings")
					}
					a, e := base.Input.SID.Session()
					if e != nil {
						return e
					}
					b, e := base.Completion.Tail.Session()
					if e != nil || a != b {
						t.Fatal("different sessions", e)
					}
					values, e := h.Values()
					if e != nil || values.RawValue("action").String() != "friends" || values.RawValue("touserid").String() != "3" {
						t.Fatal(values, e)
					}
					if stop == "load-error" {
						return sentinel
					}
					if stop == "load-end" {
						return h.End()
					}
					return nil
				},
				Render: func(current *auth.WAPReferenceActivityState, p render.WAPReferenceActivityRenderSteps) (bool, error) {
					log = append(log, "render")
					bookListLifecycleLocked(t, f.Sessions, true)
					if current != s || p.GetVS == nil || p.DateText == nil || p.ClassText == nil || resolves != 0 {
						t.Fatal("missing/eager renderer")
					}
					if stop == "render-error" {
						return false, sentinel
					}
					if stop == "render-end" {
						return true, h.End()
					}
					write, e := p.Response()
					if e != nil {
						return false, e
					}
					return false, write(legacy.TextFromString("same-frame"))
				},
			})
			bookListLifecycleLocked(t, f.Sessions, false)
			wantLog := []string{"load", "render"}
			if strings.HasPrefix(stop, "load-") {
				wantLog = wantLog[:1]
			}
			if strings.HasSuffix(stop, "error") {
				if err != sentinel {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if resolves != 0 || generated != 1 || !slices.Equal(log, wantLog) || len(w.Header().Values("Set-Cookie")) != 1 {
				t.Fatal(resolves, generated, log)
			}
			if stop == "none" && w.Body.String() != "same-frame" {
				t.Fatal(w.Body.String())
			}
		})
	}
}

func TestWAPReferenceActivityGuestRedirectUsesReferenceGate(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
	h, w := bookAdminTransportHTTP()
	s := auth.NewWAPReferenceActivityState(legacy.TextFromString("saved"))
	err := f.loadReferenceActivityHTTP(h, s, &wapReferenceActivityHTTPHooks{
		Load: func(_ *auth.WAPReferenceActivityState, _ auth.WAPHomepageSteps, p auth.WAPReferenceActivityPageSteps) error {
			x := legacy.TextFromString
			s.SiteID, s.ClassID, s.HTTPStart, s.SID = x("1000"), x("0"), x("http://127.0.0.1:8080/"), x("not-append")
			return p.IsLogin(x("0"), x("bbs/userinfo.aspx?siteid=1000&amp;touserid=1000"))
		},
		Render: func(*auth.WAPReferenceActivityState, render.WAPReferenceActivityRenderSteps) (bool, error) {
			t.Fatal("guest redirect reached renderer")
			return false, nil
		},
	})
	want := "http://127.0.0.1:8080/waplogin.aspx?siteid=1000&classid=0&backurl=bbs%2fuserinfo.aspx%3fsiteid%3d1000%26touserid%3d1000"
	if err != nil || !h.ended || w.Code != 302 || w.Header().Get("Location") != want || strings.Contains(w.Body.String(), "&amp;sid=") {
		t.Fatal(err, h.ended, w.Code, w.Header(), w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}
