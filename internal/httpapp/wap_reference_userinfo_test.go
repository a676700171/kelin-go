package httpapp

import (
	"errors"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type referenceUserInfoDispatch struct {
	PendingLoginFlow
	enabled bool
	calls   *int
}

func (f referenceUserInfoDispatch) ReferenceUserInfoEnabled() bool { return f.enabled }
func (f referenceUserInfoDispatch) ServeWAPReferenceUserInfo(c *gin.Context) error {
	*f.calls++
	c.String(200, "dynamic-space")
	return nil
}

func TestWAPReferenceUserInfoRouterMethodsCasingAndOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, path := range []string{"/bbs/userinfo.aspx", "/BBS/UserInfo.aspx", "/%62bs/userinfo.aspx"} {
			for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
				calls := 0
				w := httptest.NewRecorder()
				Router(referenceUserInfoDispatch{enabled: enabled, calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?touserid=1000", nil))
				if enabled && (method == "GET" || method == "POST") {
					if w.Code != 200 || calls != 1 || w.Body.String() != "dynamic-space" {
						t.Fatal(enabled, path, method, w.Code, calls)
					}
				} else if w.Code != 404 || calls != 0 {
					t.Fatal(enabled, path, method, w.Code, calls)
				}
			}
		}
	}
}

func TestWAPReferenceUserInfoTransportSameSessionAndLazyBindings(t *testing.T) {
	generated, resolves := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPReferenceUserInfo: &wapReferenceUserInfoRuntime{}, WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager DB")
	}}}
	s, _ := auth.NewWAPReferenceUserInfoState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	h, w := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/UserInfo.aspx"
	h.context.Request.URL.RawQuery = "backurl=ok&backurl=second&touserid=2"
	h.context.Request.Body = referenceReadCloser{strings.NewReader("touserid=3")}
	h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var log []string
	err := f.loadReferenceUserInfoHTTP(h, s, &wapReferenceUserInfoHTTPHooks{
		Load: func(current *auth.WAPReferenceUserInfoState, base auth.WAPHomepageSteps, p auth.WAPReferenceUserInfoPageSteps) error {
			log = append(log, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || resolves != 0 || p.SaveVisitZone == nil || p.TodayZoneCount == nil || p.ActionUserDo == nil || base.Body.User.LookupUser == nil {
				t.Fatal("missing/eager bindings")
			}
			a, e := base.Input.SID.Session()
			if e != nil {
				return e
			}
			b, e := base.Completion.Tail.Session()
			if e != nil || a != b {
				t.Fatal("different session", e)
			}
			v, e := p.Query(legacy.TextFromString("backurl"))
			if e != nil || v.String() != "ok,second" {
				t.Fatal(v, e)
			}
			v, e = p.Form(legacy.TextFromString("touserid"))
			if e != nil || v.String() != "3" {
				t.Fatal(v, e)
			}
			return nil
		},
		Render: func(current *auth.WAPReferenceUserInfoState, p render.WAPReferenceUserInfoRenderSteps) (bool, error) {
			log = append(log, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || p.Background == nil || p.DateText == nil || p.GuestbookToken == nil || p.MyID == nil || resolves != 0 {
				t.Fatal("missing/eager renderer")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("same-frame"))
		},
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	if err != nil || resolves != 0 || generated != 1 || !reflect.DeepEqual(log, []string{"load", "render"}) || w.Body.String() != "same-frame" || len(w.Header().Values("Set-Cookie")) != 1 {
		t.Fatal(err, resolves, generated, log, w.Body.String())
	}
}

type referenceReadCloser struct{ *strings.Reader }

func (referenceReadCloser) Close() error { return nil }

func TestWAPReferenceUserInfoViewerGetterIsReferenceOnlyAndLazy(t *testing.T) {
	x := legacy.TextFromString
	viewer := auth.NewWAPReferenceUserInfoUser()
	viewer.Nickname = x("/[x]\u3000")
	frame := &wapReferenceUserInfoFrame{viewer: viewer}
	base := auth.WAPHomepageSteps{}
	base.Body.User = auth.WAPUserModelAccessors()
	bound := (LegacyFlow{}).bindReferenceUserInfoViewer(nil, frame, base)
	if viewer.Nickname.String() != "/[x]\u3000" {
		t.Fatal("eager nickname getter")
	}
	got, err := bound.Body.User.UserText(viewer.WAPUserModel, "nickname")
	if err != nil || got.String() != "\uff5c\uff3bx\uff3d\u7a7a\u683c" {
		t.Fatal(got, err)
	}
	old := auth.NewWAPUserModel()
	old.Nickname = x("/[x]\u3000")
	got, err = bound.Body.User.UserText(old, "nickname")
	if err != nil || got.String() != "/[x]\u3000" {
		t.Fatal("changed other profile", got, err)
	}
}

func TestWAPReferenceUserInfoHeadHTMLNotRawURL(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"/bbs/head/64.gif", "/bbs/head/64.gif"},
		{"http://qzapp.qlogo.cn/a?x=1&y=2", "http://qzapp.qlogo.cn/a?x=1&amp;y=2"},
		{"&\"'<>\r\n", "&amp;&quot;&#39;&lt;>\r\n"},
	} {
		got := referenceUserInfoHeadHTML(legacy.TextFromString(tc.raw))
		want := "<img src=\"" + tc.want + "\" style=\"max-width:320;max-height:320;\" alt=\"\u5934\u50cf\"/>"
		if got.String() != want {
			t.Fatal(got.String(), want)
		}
	}
}
