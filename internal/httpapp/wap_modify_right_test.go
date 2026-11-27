package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPModifyRight(c *gin.Context) error { return f.serve(c) }

func rightHTTPState(t *testing.T) *auth.WAPModifyRightState {
	t.Helper()
	s, err := auth.NewWAPModifyRightState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-role"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.User, s.Site = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.UserID, s.SiteID, s.ClassID, s.SID, s.HTTPStart = legacy.TextFromString("101"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("same-sid"), legacy.TextFromString("http://wap.site.test/")
	s.Lang = legacy.TextFromString("0")
	s.SelfAuthorization = auth.WAPSelfAuthorizationState{Active: true, Claims: licensing.SelfClaims{Version: "1", Features: []string{"rol"}}}
	return s
}

func TestWAPModifyRightHTTPRouterRawMethodsCaseAndPrefix(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	for _, path := range []string{"/bbs/modifyright.aspx", "/bbs/ModifyRight.aspx", "/BBS/MoDiFyRiGhT.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?siteright=%2B2", strings.NewReader("siteright=body%2B&action=gomod"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "siteright=%2B2" || string(body) != "siteright=body%2B&action=gomod" {
					t.Fatal("raw request changed")
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("kept-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "kept-prefix" {
				t.Fatal(calls, w.Code, w.Body.String())
			}
		}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			w := httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			want := 503
			if method == http.MethodPut {
				want = 404
			}
			if w.Code != want {
				t.Fatal(path, method, w.Code)
			}
		}
	}
}

func TestWAPModifyRightHTTPSharedSessionLockedLazyRender(t *testing.T) {
	generated, resolves, renders := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager DB")
	}}}
	s := rightHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadModifyRightHTTPWithHooks(h, s, &wapModifyRightHTTPHooks{
		Load: func(cur *auth.WAPModifyRightState, base auth.WAPHomepageSteps, p auth.WAPModifyRightPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 {
				t.Fatal("shared frame", err)
			}
			v := reflect.ValueOf(p)
			for i := 0; i < v.NumField(); i++ {
				if v.Field(i).IsNil() {
					t.Fatal("missing binding", v.Type().Field(i).Name)
				}
			}
			return nil
		}, Render: func(cur *auth.WAPModifyRightState, p render.WAPMobileAdminRenderSteps) (bool, error) {
			renders++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil {
				t.Fatal("render frame")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("role-transport"))
		},
	})
	if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "role-transport" {
		t.Fatal(err, generated, resolves, renders, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifyRightHTTPGuestStopsBeforeFunctionAndRequest(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := rightHTTPState(t)
	s.UserID = legacy.TextFromString("0")
	h, w := bookAdminTransportHTTP()
	err := f.loadModifyRightHTTPWithHooks(h, s, &wapModifyRightHTTPHooks{Load: func(cur *auth.WAPModifyRightState, _ auth.WAPHomepageSteps, p auth.WAPModifyRightPageSteps) error {
		p.RequestValue = func(legacy.Text) (legacy.Text, error) { t.Fatal("guest request read"); return nil, nil }
		p.CheckFunction = func(legacy.Text, int64) error { t.Fatal("guest function check"); return nil }
		return auth.LoadWAPModifyRightPage(cur, p)
	}, Render: func(*auth.WAPModifyRightState, render.WAPMobileAdminRenderSteps) (bool, error) {
		t.Fatal("guest form")
		return false, nil
	}})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=admin%2fbasesitemodifywml.aspx%3fsiteid%3d1000&sid=same-sid"
	if err != nil || w.Code != 302 || w.Header().Get("Location") != want || s.Action.String() != "" {
		t.Fatal(err, w.Code, w.Header())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifyRightHTTPVerifiedFunctionBeforeActionAndLiveVersionRedirect(t *testing.T) {
	for _, version := range []string{"1", "2", "3"} {
		s := rightHTTPState(t)
		s.SelfAuthorization.Claims.Version = version
		h, w := bookAdminTransportHTTP()
		f := LegacyFlow{Culture: bookReNLSHTTP(t)}
		reads := 0
		p := f.bindModifyRightPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyRightPageSteps{
			IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil },
			RequestValue: func(key legacy.Text) (legacy.Text, error) {
				reads++
				if key.String() != "action" {
					t.Fatal(key)
				}
				return legacy.Text{}, nil
			},
		})
		err := auth.LoadWAPModifyRightPage(s, p)
		if version == "1" {
			if err != nil || h.ended {
				t.Fatal(err)
			}
		} else {
			if !errors.Is(err, ErrWAPHomepageResponseEnded) || w.Code != 302 || w.Header().Get("Location") != "http://wap.site.test/bbs/smalltypelist.aspx?siteid=1000&systype=card&sid=same-sid" {
				t.Fatal(err, w.Code, w.Header())
			}
		}
		if reads != 1 {
			t.Fatal(reads)
		}
	}
	s := rightHTTPState(t)
	s.SelfAuthorization.Active = false
	h, _ := bookAdminTransportHTTP()
	f := LegacyFlow{Culture: bookReNLSHTTP(t)}
	p := f.bindModifyRightPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyRightPageSteps{IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil }, RequestValue: func(legacy.Text) (legacy.Text, error) { t.Fatal("request before authority"); return nil, nil }})
	if err := auth.LoadWAPModifyRightPage(s, p); !errors.Is(err, auth.ErrWAPCheckFunctionPending) {
		t.Fatal(err)
	}
}

func TestWAPModifyRightHTTPWrongSavedOwnerAndUncapturedErrorStayPending(t *testing.T) {
	s := rightHTTPState(t)
	s.BLL = struct{}{}
	h, _ := bookAdminTransportHTTP()
	f := LegacyFlow{WAPSettings: bookReplySettings(t)}
	p := f.bindModifyRightPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyRightPageSteps{
		IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil }, CheckFunction: func(legacy.Text, int64) error { return nil },
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "action" {
				return legacy.TextFromString("gomod"), nil
			}
			return legacy.TextFromString("2"), nil
		},
	})
	if err := auth.LoadWAPModifyRightPage(s, p); !errors.Is(err, repository.ErrWAPUserRoleRightPending) || s.INFO.String() != "" || s.ERROR.String() != "" {
		t.Fatal(err, s.INFO, s.ERROR)
	}
	native := errors.New("native failure")
	p.UpdateSQL = func(legacy.Text) error { return native }
	if err := auth.LoadWAPModifyRightPage(s, p); !errors.Is(err, auth.ErrWAPModifyRightPending) || !errors.Is(err, native) {
		t.Fatal(err)
	}
}

func TestWAPModifyRightHTTPNormalSaveUsesSavedMainNotRefreshedProvider(t *testing.T) {
	if !roleRightNormalFlowVerified {
		t.Fatal("independently verified normal save is not composed")
	}
	resolves := 0
	r := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return &repository.WAPBLLConnection{}, nil
	}}
	b, err := r.NewUserBLL(legacy.TextFromString("saved-role-main"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("saved provider refreshed")
		return nil, nil
	}
	s := rightHTTPState(t)
	s.BLL = b
	h, _ := bookAdminTransportHTTP()
	p := (LegacyFlow{}).bindModifyRightPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyRightPageSteps{})
	err = p.UpdateSQL(legacy.TextFromString("update [user] set siteright=1 where siteid=1000"))
	if !errors.Is(err, repository.ErrWAPUserRoleRightPending) || !strings.Contains(err.Error(), "saved MainBll command connection") || resolves != 1 {
		t.Fatal("normal binder did not enter saved writer", err, resolves)
	}
	if err := updateModifyRightMainBLL(context.Background(), nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPModifyRightHTTPPreservesBoundBodyNumericAccessor(t *testing.T) {
	s := rightHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	base := auth.WAPHomepageSteps{}
	calls := 0
	base.Body.User.UserNumber = func(model any, name string) (int64, error) {
		calls++
		if model != s.Site || name != "siteRight" {
			t.Fatal(model, name)
		}
		return 17, nil
	}
	p := (LegacyFlow{}).bindModifyRightPage(context.Background(), s, h, base, auth.WAPModifyRightPageSteps{})
	got, err := p.UserNumber(s.Site, "siteRight")
	if err != nil || got != 17 || calls != 1 {
		t.Fatal(got, err, calls)
	}
}

func TestWAPModifyRightHTTPFailedLoadPreservesPrefixAndUnlocks(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	h, w := bookAdminTransportHTTP()
	failure := errors.New("load failed")
	err := f.loadModifyRightHTTPWithHooks(h, rightHTTPState(t), &wapModifyRightHTTPHooks{Load: func(*auth.WAPModifyRightState, auth.WAPHomepageSteps, auth.WAPModifyRightPageSteps) error {
		_, _ = h.context.Writer.WriteString("prefix")
		return failure
	}, Render: func(*auth.WAPModifyRightState, render.WAPMobileAdminRenderSteps) (bool, error) {
		t.Fatal("render after failure")
		return false, nil
	}})
	if !errors.Is(err, failure) || w.Body.String() != "prefix" {
		t.Fatal(err, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifyRightHTTPOriginalFormThroughBoundRenderer(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
		s := rightHTTPState(t)
		s.Ver, s.R, s.SiteRight = legacy.TextFromString(ver), legacy.TextFromString("7"), legacy.TextFromString("2")
		h, w := bookAdminTransportHTTP()
		err := f.loadModifyRightHTTPWithHooks(h, s, &wapModifyRightHTTPHooks{Load: func(*auth.WAPModifyRightState, auth.WAPHomepageSteps, auth.WAPModifyRightPageSteps) error { return nil }, Render: func(cur *auth.WAPModifyRightState, p render.WAPMobileAdminRenderSteps) (bool, error) {
			bookListLifecycleLocked(t, f.Sessions, true)
			p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
				return legacy.TextFromString("top-prefix"), nil
			}
			p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("down-suffix"), nil }
			p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.Text{}, nil }
			return render.RenderWAPModifyRight(cur, p)
		}})
		body := w.Body.String()
		if err != nil || !strings.HasPrefix(body, "top-prefix") || !strings.HasSuffix(body, "down-suffix") || !strings.Contains(body, "bbs/ModifyRight.aspx") || !strings.Contains(body, "value=\"gomod\"") {
			t.Fatal(ver, err, body)
		}
		if ver == "1" && !strings.Contains(body, "$(siteright7)") {
			t.Fatal(body)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPModifyRightHTTPManagerSecondPasswordPrecedesFunction(t *testing.T) {
	for _, level := range []string{"00", "01", "04"} {
		s := rightHTTPState(t)
		if err := s.User.(*auth.WAPUserModel).Set("managerlvl", legacy.TextFromString(level)); err != nil {
			t.Fatal(err)
		}
		h, _ := bookAdminTransportHTTP()
		f := LegacyFlow{Culture: bookReNLSHTTP(t), WAPSettings: bookReplySettings(t)}
		stop := errors.New("admission stop")
		visits, tips := 0, 0
		base := auth.WAPHomepageSteps{}
		base.Page.Visit = func(legacy.Text) error { visits++; return stop }
		base.Body.ShowTip = func(message, back legacy.Text) error {
			tips++
			if back.String() != "admin/basesitemodifywml.aspx?siteid=1000" {
				t.Fatal(back)
			}
			return stop
		}
		p := f.bindModifyRightPage(context.Background(), s, h, base, auth.WAPModifyRightPageSteps{CheckFunction: func(legacy.Text, int64) error { t.Fatal("function before admission"); return nil }, RequestValue: func(legacy.Text) (legacy.Text, error) { t.Fatal("request before admission"); return nil, nil }})
		if err := auth.LoadWAPModifyRightPage(s, p); !errors.Is(err, stop) {
			t.Fatal(level, err)
		}
		if level == "04" {
			if tips != 1 || visits != 0 {
				t.Fatal(tips, visits)
			}
		} else if visits != 1 || tips != 0 {
			t.Fatal(tips, visits)
		}
	}
}
