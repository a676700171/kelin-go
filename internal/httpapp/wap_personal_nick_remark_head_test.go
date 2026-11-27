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

func (f profileDispatchFlow) ServeWAPModifyNick(c *gin.Context) error   { return f.serve(c) }
func (f profileDispatchFlow) ServeWAPModifyRemark(c *gin.Context) error { return f.serve(c) }
func (f profileDispatchFlow) ServeWAPModifyHead(c *gin.Context) error   { return f.serve(c) }

func TestWAPPersonalSettingsRouterRawMethodsAndCasing(t *testing.T) {
	previousMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(previousMode)
	for _, page := range []string{"/bbs/modifynick.aspx", "/bbs/modifyremark.aspx", "/bbs/modifyhead.aspx"} {
		for _, path := range []string{page, strings.ToUpper(page)} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?action=gomod&sid=raw", strings.NewReader("action=other"))
				calls := 0
				flow := profileDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					body, _ := io.ReadAll(c.Request.Body)
					if c.Request != r || r.URL.Path != path || r.URL.RawQuery != "action=gomod&sid=raw" || string(body) != "action=other" {
						t.Fatal("raw request modified")
					}
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("settings-prefix")
					return errors.New("after partial output")
				}}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "settings-prefix" {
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

func TestWAPPersonalSettingsTransportSameSessionAndFrame(t *testing.T) {
	for _, kind := range []string{"nick", "remark", "head"} {
		generated, rendered, resolves := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected eager database")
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
				t.Fatal("session/frame/DB", err, resolves)
			}
			return nil
		}
		write := func(p render.WAPMobileAdminRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.Response == nil || p.Top == nil || p.GetLang == nil || p.VS == nil || p.Convert == nil || p.WEB == nil {
				t.Fatal("missing original render bindings")
			}
			writer, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, writer(legacy.TextFromString("settings-transport"))
		}
		var err error
		switch kind {
		case "nick":
			s, _ := auth.NewWAPModifyNickState(f.WAPSettings.GetAppString)
			err = f.loadModifyNickHTTPWithHooks(h, s, &wapModifyNickHTTPHooks{Load: func(cur *auth.WAPModifyNickState, base auth.WAPHomepageSteps, p auth.WAPModifyNickPageSteps) error {
				if cur != s || p.RequestValue == nil || p.IsLogin == nil || p.NeedPasswordToAdmin == nil || p.QueryGet == nil || p.FormGet == nil || p.URLDecode == nil || p.URLtoWAP == nil || p.HasExistNickname == nil || p.UpdateSQL == nil {
					t.Fatal("nickname bindings")
				}
				return check(s.WAPLoadBodyState, base)
			}, Render: func(cur *auth.WAPModifyNickState, p render.WAPModifyNickRenderSteps) (bool, error) {
				if cur != s {
					t.Fatal("render frame")
				}
				return write(p)
			}})
		case "remark":
			s, _ := auth.NewWAPModifyRemarkState(f.WAPSettings.GetAppString)
			err = f.loadModifyRemarkHTTPWithHooks(h, s, &wapModifyRemarkHTTPHooks{Load: func(cur *auth.WAPModifyRemarkState, base auth.WAPHomepageSteps, p auth.WAPModifyRemarkPageSteps) error {
				if cur != s || p.RequestValue == nil || p.IsLogin == nil || p.NeedPasswordToAdmin == nil || p.UpdateUserWAP == nil || p.IsPending == nil || !p.IsPending(repository.ErrWAPUserPersonalWritePending) {
					t.Fatal("remark bindings")
				}
				return check(s.WAPLoadBodyState, base)
			}, Render: func(cur *auth.WAPModifyRemarkState, p render.WAPModifyRemarkRenderSteps) (bool, error) {
				if cur != s || p.UserText == nil {
					t.Fatal("remark render model")
				}
				return write(p.WAPMobileAdminRenderSteps)
			}})
		case "head":
			s, _ := auth.NewWAPModifyHeadState(f.WAPSettings.GetAppString)
			err = f.loadModifyHeadHTTPWithHooks(h, s, &wapModifyHeadHTTPHooks{Load: func(cur *auth.WAPModifyHeadState, base auth.WAPHomepageSteps, p auth.WAPModifyHeadPageSteps) error {
				if cur != s || p.RequestValue == nil || p.IsLogin == nil || p.NeedPasswordToAdmin == nil || p.UserText == nil || p.UpdateSQL == nil {
					t.Fatal("head bindings")
				}
				return check(s.WAPLoadBodyState, base)
			}, Render: func(cur *auth.WAPModifyHeadState, p render.WAPModifyHeadRenderSteps) (bool, error) {
				if cur != s || p.IndexOf != nil || p.ConvertInt64 == nil || p.Int64Text == nil {
					t.Fatal("head render helpers")
				}
				return write(p.WAPMobileAdminRenderSteps)
			}})
		}
		if err != nil || generated != 1 || rendered != 1 || resolves != 0 || w.Code != 200 || w.Body.String() != "settings-transport" {
			t.Fatal(kind, err, generated, rendered, resolves, w.Code, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPPersonalSettingsHeadOriginalCultureBinding(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() {}), Culture: bookReNLSHTTP(t)}
	h, _ := bookAdminTransportHTTP()
	s, _ := auth.NewWAPModifyHeadState(f.WAPSettings.GetAppString)
	err := f.loadModifyHeadHTTPWithHooks(h, s, &wapModifyHeadHTTPHooks{
		Load: func(*auth.WAPModifyHeadState, auth.WAPHomepageSteps, auth.WAPModifyHeadPageSteps) error { return nil },
		Render: func(_ *auth.WAPModifyHeadState, p render.WAPModifyHeadRenderSteps) (bool, error) {
			if p.IndexOf == nil {
				t.Fatal("missing original culture")
			}
			index, err := p.IndexOf(legacy.TextFromString("a/b"), legacy.TextFromString("/"))
			if err != nil || index != 1 {
				t.Fatal(index, err)
			}
			value, err := p.ConvertInt64(nil)
			if err != nil || value != 0 {
				t.Fatal("Convert null", value, err)
			}
			return false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWAPPersonalSettingsUncapturedFailureNotFakeSuccess(t *testing.T) {
	if value, err := personalConvertInt64(nil); err != nil || value != 0 {
		t.Fatal("Convert.ToInt64(null) differs", value, err)
	}
	s, _ := auth.NewWAPModifyRemarkState(bookReplySettings(t).GetAppString)
	h, _ := bookAdminTransportHTTP()
	p := (LegacyFlow{}).bindModifyRemarkPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyRemarkPageSteps{})
	failure := errors.New("native failure")
	if _, err := p.ExceptionText(failure); !errors.Is(err, auth.ErrWAPModifyRemarkPending) || !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err := p.UpdateUserWAP(struct{}{}, struct{}{}); !errors.Is(err, repository.ErrWAPUserPersonalWritePending) {
		t.Fatal(err)
	}
}
