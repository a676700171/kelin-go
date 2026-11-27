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

type referenceFriendListDispatch struct {
	PendingLoginFlow
	enabled bool
	calls   *int
}

func (f referenceFriendListDispatch) ReferenceFriendListEnabled() bool { return f.enabled }
func (f referenceFriendListDispatch) ServeWAPReferenceFriendList(c *gin.Context) error {
	*f.calls++
	c.String(200, "dynamic-friends")
	return nil
}

func TestWAPReferenceFriendListRouterMethodsCasingAndOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, path := range []string{"/bbs/friendlist.aspx", "/BBS/FriendList.aspx", "/%62bs/FriendList.aspx"} {
			for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
				calls := 0
				w := httptest.NewRecorder()
				Router(referenceFriendListDispatch{enabled: enabled, calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?friendtype=4", nil))
				if enabled && (method == "GET" || method == "POST") {
					if w.Code != 200 || calls != 1 || w.Body.String() != "dynamic-friends" {
						t.Fatal(enabled, path, method, w.Code, calls)
					}
				} else if w.Code != 404 || calls != 0 {
					t.Fatal(enabled, path, method, w.Code, calls)
				}
			}
		}
	}
}

func TestWAPReferenceFriendListTransportSameSessionAndRawForm(t *testing.T) {
	for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
		t.Run(stop, func(t *testing.T) {
			generated, resolves := 0, 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("eager DB")
			}}}
			x := legacy.TextFromString
			s := auth.NewWAPReferenceFriendListState(x("saved"), x("10"))
			h, w := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/bbs/FriendList.aspx"
			h.context.Request.URL.RawQuery = "action=class&key=query&backurl=query-return"
			h.context.Request.Body = referenceReadCloser{strings.NewReader("action=class&key=form&backurl=form-return")}
			h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			var log []string
			sentinel := errors.New("friend failure")
			err := f.loadReferenceFriendListHTTP(h, s, &wapReferenceFriendListHTTPHooks{
				Load: func(current *auth.WAPReferenceFriendListState, base auth.WAPHomepageSteps, p auth.WAPReferenceFriendListPageSteps) error {
					log = append(log, "load")
					bookListLifecycleLocked(t, f.Sessions, true)
					if current != s || resolves != 0 || p.IsLogin == nil || p.NewFriends == nil || p.Count == nil || p.List == nil || p.PageLinkTOP == nil || base.Body.User.LookupUser == nil {
						t.Fatal("missing/eager bindings")
					}
					a, e := base.Input.SID.Session()
					if e != nil {
						return e
					}
					b, e := base.Completion.Tail.Session()
					if e != nil || a != b {
						t.Fatal("different Session", e)
					}
					for name, want := range map[string]string{"key": "form", "backurl": "form-return"} {
						got, e := p.RawRequestValue(x(name))
						if e != nil || got.String() != want {
							t.Fatal(name, got, e)
						}
					}
					if stop == "load-error" {
						return sentinel
					}
					if stop == "load-end" {
						return h.End()
					}
					return nil
				},
				Render: func(current *auth.WAPReferenceFriendListState, p render.WAPReferenceFriendListRenderSteps) (bool, error) {
					log = append(log, "render")
					bookListLifecycleLocked(t, f.Sessions, true)
					if current != s || p.HTMLText == nil || p.GetVS == nil || p.DateTimeText == nil || p.GetNickNameFromID == nil || p.GetAddFriendActionToken == nil || resolves != 0 {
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
					return false, write(x("same-frame"))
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

func TestWAPReferenceFriendListGuestActualPageRedirect(t *testing.T) {
	for _, form := range []string{"", "action=class&backurl=myfile.aspx%3fsiteid%3d1000%26source%3dform"} {
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookAdminTransportHTTP()
		h.context.Request.URL.Path = "/bbs/FriendList.aspx"
		h.context.Request.URL.RawQuery = "action=class&siteid=1000&classid=0&friendtype=0&backurl=myfile.aspx%3fsiteid%3d1000%26source%3dquery"
		h.context.Request.Method = "GET"
		if form != "" {
			h.context.Request.Method = "POST"
			h.context.Request.Body = referenceReadCloser{strings.NewReader(form)}
			h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		x := legacy.TextFromString
		s := auth.NewWAPReferenceFriendListState(x("saved"), x("10"))
		err := f.loadReferenceFriendListHTTP(h, s, &wapReferenceFriendListHTTPHooks{
			Load: func(_ *auth.WAPReferenceFriendListState, _ auth.WAPHomepageSteps, p auth.WAPReferenceFriendListPageSteps) error {
				s.SiteID, s.ClassID, s.UserID, s.HTTPStart, s.SID = x("1000"), x("0"), x("0"), x("http://127.0.0.1:8080/"), x("no-link-sid")
				return auth.LoadWAPReferenceFriendListPage(s, p)
			},
			Render: func(*auth.WAPReferenceFriendListState, render.WAPReferenceFriendListRenderSteps) (bool, error) {
				t.Fatal("guest reached renderer")
				return false, nil
			},
		})
		origin := "query"
		if form != "" {
			origin = "form"
		}
		want := "http://127.0.0.1:8080/waplogin.aspx?siteid=1000&classid=0&backurl=myfile.aspx%3fsiteid%3d1000%26source%3d" + origin
		if err != nil || !h.ended || w.Code != 302 || w.Header().Get("Location") != want {
			t.Fatal(err, h.ended, w.Code, w.Header())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}
