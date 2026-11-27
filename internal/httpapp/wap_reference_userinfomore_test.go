package httpapp

import (
	"errors"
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

type referenceUserInfoMoreDispatch struct {
	PendingLoginFlow
	enabled bool
	calls   *int
}

func (f referenceUserInfoMoreDispatch) ReferenceUserInfoMoreEnabled() bool { return f.enabled }
func (f referenceUserInfoMoreDispatch) ServeWAPReferenceUserInfoMore(c *gin.Context) error {
	*f.calls++
	c.String(200, "dynamic-details")
	return nil
}

func TestWAPReferenceUserInfoMoreRouterMethodsCasingAndOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, path := range []string{"/bbs/userinfomore.aspx", "/BBS/UserInfoMore.aspx", "/%62bs/userinfomore.aspx"} {
			for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
				calls := 0
				w := httptest.NewRecorder()
				Router(referenceUserInfoMoreDispatch{enabled: enabled, calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?touserid=1000", nil))
				if enabled && (method == "GET" || method == "POST") {
					if w.Code != 200 || calls != 1 || w.Body.String() != "dynamic-details" {
						t.Fatal(enabled, path, method, w.Code, calls)
					}
				} else if w.Code != 404 || calls != 0 {
					t.Fatal(enabled, path, method, w.Code, calls)
				}
			}
		}
	}
}

func TestWAPReferenceUserInfoMoreTransportLockedSessionAndNoWrites(t *testing.T) {
	generated, resolves := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager DB")
	}}}
	s, _ := auth.NewWAPReferenceUserInfoMoreState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	h, w := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/UserInfoMore.aspx"
	h.context.Request.URL.RawQuery = "backurl=ok&backurl=second&touserid=2"
	h.context.Request.Body = referenceReadCloser{strings.NewReader("touserid=3")}
	h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var log []string
	err := f.loadReferenceUserInfoMoreHTTP(h, s, &wapReferenceUserInfoMoreHTTPHooks{
		Load: func(current *auth.WAPReferenceUserInfoMoreState, base auth.WAPHomepageSteps, p auth.WAPReferenceUserInfoMorePageSteps) error {
			log = append(log, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || resolves != 0 || p.SaveVisitZone != nil || p.TodayZoneCount != nil || p.ActionUserDo != nil || p.LoadSummary != nil || p.Visit != nil || p.NewFriends != nil || p.Mobile == nil || base.Body.User.LookupUser == nil {
				t.Fatal("missing/eager/unrelated bindings")
			}
			a, e := base.Input.SID.Session()
			if e != nil {
				return e
			}
			b, e := base.Completion.Tail.Session()
			if e != nil || a != b {
				t.Fatal("session changed", e)
			}
			v, e := p.Query(legacy.TextFromString("backurl"))
			if e != nil || v.String() != "ok,second" {
				t.Fatal(v, e)
			}
			v, e = p.Form(legacy.TextFromString("touserid"))
			if e != nil || v.String() != "3" {
				t.Fatal(v, e)
			}
			v, e = p.Mobile(legacy.TextFromString("unknown-phone"), nil)
			if e != nil || len(v) != 0 || resolves != 0 {
				t.Fatal("mobile eager query", e)
			}
			return nil
		},
		Render: func(current *auth.WAPReferenceUserInfoMoreState, p render.WAPReferenceUserInfoMoreRenderSteps) (bool, error) {
			log = append(log, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || p.QQText == nil || p.MobileText == nil || p.EmailText == nil || p.UserDate == nil || p.SetUserText == nil || p.IDDays == nil || p.DateText == nil || p.GetVS == nil || resolves != 0 {
				t.Fatal("renderer binding")
			}
			write, e := p.Response()
			if e != nil {
				return false, e
			}
			return false, write(legacy.TextFromString("same-frame"))
		},
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	if err != nil || resolves != 0 || generated != 1 || !reflect.DeepEqual(log, []string{"load", "render"}) || w.Body.String() != "same-frame" || len(w.Header().Values("Set-Cookie")) != 1 {
		t.Fatal(err, resolves, generated, log, w.Body.String())
	}
}

func TestWAPReferenceUserInfoMoreTransportStopsBeforeRenderer(t *testing.T) {
	for _, ended := range []bool{false, true} {
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() {})}
		s, _ := auth.NewWAPReferenceUserInfoMoreState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
		h, _ := bookAdminTransportHTTP()
		boom := errors.New("details failure")
		rendered := false
		err := f.loadReferenceUserInfoMoreHTTP(h, s, &wapReferenceUserInfoMoreHTTPHooks{Load: func(*auth.WAPReferenceUserInfoMoreState, auth.WAPHomepageSteps, auth.WAPReferenceUserInfoMorePageSteps) error {
			if ended {
				h.ended = true
				return nil
			}
			return boom
		}, Render: func(*auth.WAPReferenceUserInfoMoreState, render.WAPReferenceUserInfoMoreRenderSteps) (bool, error) {
			rendered = true
			return false, nil
		}})
		if rendered || ended && err != nil || !ended && !errors.Is(err, boom) {
			t.Fatal(ended, err, rendered)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}
