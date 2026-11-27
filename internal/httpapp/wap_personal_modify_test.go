package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type profileDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f profileDispatchFlow) ServeWAPModifyUserInfo(c *gin.Context) error      { return f.serve(c) }
func (f profileDispatchFlow) ServeWAPModifyPW(c *gin.Context) error            { return f.serve(c) }
func (f profileDispatchFlow) ServeWAPModifyInfo(c *gin.Context) error          { return f.serve(c) }
func (f profileDispatchFlow) ServeWAPBaseSiteModifyWML(c *gin.Context) error   { return f.serve(c) }
func (f profileDispatchFlow) ServeWAPBaseSiteModifyWML00(c *gin.Context) error { return f.serve(c) }

func TestWAPProfileRouterRawMethodsAndCasing(t *testing.T) {
	for _, page := range []string{"/bbs/modifyuserinfo.aspx", "/bbs/modifypw.aspx", "/bbs/modifyinfo.aspx", "/admin/basesitemodifywml.aspx", "/admin/basesitemodifywml00.aspx"} {
		for _, path := range []string{page, strings.ToUpper(page)} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?action=gomod&sid=x", strings.NewReader("action=other"))
				calls := 0
				flow := profileDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					body, _ := io.ReadAll(c.Request.Body)
					if c.Request != r || r.URL.Path != path || r.URL.RawQuery != "action=gomod&sid=x" || string(body) != "action=other" {
						t.Fatal("raw request changed")
					}
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("profile-prefix")
					return errors.New("later failure")
				}}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "profile-prefix" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			w := httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, page, nil))
			want := 503
			if method == http.MethodPut {
				want = 404
			}
			if w.Code != want {
				t.Fatal(page, method, w.Code)
			}
		}
	}
}

func TestWAPProfileTransportSameFrameAndSession(t *testing.T) {
	for _, kind := range []string{"menu", "password", "info"} {
		generated, rendered, resolves := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected eager DB")
		}}}
		h, w := bookAdminTransportHTTP()
		check := func(frame *auth.WAPLoadBodyState, base auth.WAPHomepageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || frame == nil || resolves != 0 {
				t.Fatal("different session/eager DB", err, resolves)
			}
			return nil
		}
		write := func(p render.WAPMobileAdminRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.Top == nil || p.Down == nil || p.GetLang == nil || p.Response == nil || p.VS == nil {
				t.Fatal("missing chrome")
			}
			writer, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, writer(legacy.TextFromString("profile-transport"))
		}
		var err error
		switch kind {
		case "menu":
			s, _ := auth.NewWAPModifyUserInfoState()
			err = f.loadModifyUserInfoHTTPWithHooks(h, s, &wapModifyUserInfoHTTPHooks{Load: func(cur *auth.WAPModifyUserInfoState, b auth.WAPHomepageSteps) error {
				if cur != s {
					t.Fatal("frame replaced")
				}
				return check(s.WAPLoadBodyState, b)
			}, Render: func(cur *auth.WAPModifyUserInfoState, p render.WAPModifyUserInfoRenderSteps) (bool, error) {
				if cur != s || p.UA == nil || p.URLEncode == nil {
					t.Fatal("menu helpers")
				}
				return write(p.WAPMobileAdminRenderSteps)
			}})
		case "password":
			s, _ := auth.NewWAPModifyPWState(f.WAPSettings.GetAppString)
			err = f.loadModifyPWHTTPWithHooks(h, s, &wapModifyPWHTTPHooks{Load: func(cur *auth.WAPModifyPWState, b auth.WAPHomepageSteps, p auth.WAPModifyPWPageSteps) error {
				if cur != s || p.RequestValue == nil || p.IsLogin == nil || p.NeedPasswordToAdmin == nil || p.UpdateSQL == nil || p.MD5 == nil {
					t.Fatal("password binding")
				}
				return check(s.WAPLoadBodyState, b)
			}, Render: func(cur *auth.WAPModifyPWState, p render.WAPModifyPWRenderSteps) (bool, error) { return write(p) }})
		case "info":
			s, _ := auth.NewWAPModifyInfoState(f.WAPSettings.GetAppString)
			err = f.loadModifyInfoHTTPWithHooks(h, s, &wapModifyInfoHTTPHooks{Load: func(cur *auth.WAPModifyInfoState, b auth.WAPHomepageSteps, p auth.WAPModifyInfoPageSteps) error {
				if cur != s || p.RequestValue == nil || p.IsLogin == nil || p.NeedPasswordToAdmin == nil || p.UpdateUserWAP == nil || p.IsPending == nil {
					t.Fatal("info binding")
				}
				if !p.IsPending(repository.ErrWAPUserPersonalWritePending) {
					t.Fatal("pending swallowed")
				}
				return check(s.WAPLoadBodyState, b)
			}, Render: func(cur *auth.WAPModifyInfoState, p render.WAPModifyInfoRenderSteps) (bool, error) {
				if p.UserText == nil || p.UserNumber == nil || p.Int64Text == nil {
					t.Fatal("info model rendering")
				}
				return write(p.WAPMobileAdminRenderSteps)
			}})
		}
		if err != nil || generated != 1 || rendered != 1 || resolves != 0 || w.Code != 200 || w.Body.String() != "profile-transport" {
			t.Fatal(kind, err, generated, rendered, resolves, w.Code, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPProfileUncapturedExceptionAndNoFakeSuccess(t *testing.T) {
	s, _ := auth.NewWAPModifyInfoState(bookReplySettings(t).GetAppString)
	h, _ := bookAdminTransportHTTP()
	p := (LegacyFlow{}).bindModifyInfoPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyInfoPageSteps{})
	failure := errors.New("native provider failure")
	if _, err := p.ExceptionText(failure); !errors.Is(err, auth.ErrWAPModifyInfoPending) || !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := personalUserBLL(struct{}{}); !errors.Is(err, repository.ErrWAPUserPersonalWritePending) {
		t.Fatal(err)
	}
}
