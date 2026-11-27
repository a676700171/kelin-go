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
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func loginTransportState(t *testing.T) *auth.WAPLoginState {
	t.Helper()
	s, err := auth.NewWAPLoginState(func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "InstanceName" {
			return legacy.TextFromString("kelin"), nil
		}
		return legacy.TextFromString("0"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func loginTransportHTTP(method, query, body string) (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, "http://wap.site.test/WapLogin.aspx?"+query, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

// Only Load/render are controlled: real transport, binders and InProc session
// ownership remain in place. This does not claim whole-page DB acceptance.
func TestWAPLoginHTTPBoundCallbacksAreLazyAndSessionIsShared(t *testing.T) {
	generated, resolves, cacheCalls, businessClock, ticks := 0, 0, 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }),
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected transport BLL resolve")
		}},
		Now:       func() time.Time { businessClock++; return time.Unix(1000, 0) },
		TickCount: func() (int32, error) { ticks++; return 0, nil },
	}
	f.WAPCache = &auth.WAPCacheRuntime{
		Config:     func(name legacy.Text) (legacy.Text, error) { cacheCalls++; return f.WAPSettings.GetAppString(name) },
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { cacheCalls++; return nil, nil },
		Clock:      func() (time.Time, error) { cacheCalls++; return time.Unix(1000, 0), nil },
	}
	var sessionOwner *aspnetSessionEntry
	for _, existing := range []bool{false, true} {
		s := loginTransportState(t)
		frame, wml := s.WAPLoadBodyState, s.WML
		h, w := loginTransportHTTP(http.MethodGet, "siteid=1000", "")
		if existing {
			h.context.Request.Header.Set("Cookie", ASPNETSessionCookieName+"=abcdefghijklmnopqrstuvwx")
		}
		var stages []string
		err := f.loadLoginHTTP(h, s, &wapLoginHTTPHooks{
			Load: func(got *auth.WAPLoginState, base auth.WAPHomepageSteps, page auth.WAPLoginPageSteps) error {
				stages = append(stages, "load")
				bookListLifecycleLocked(t, f.Sessions, true)
				if got != s || got.WAPLoadBodyState != frame || got.WML != wml || got.LoginInstanceName.String() != "kelin" {
					t.Fatal("login transport replaced the constructor/shared base frame")
				}
				if page.Values == nil || page.RequestValue == nil || page.DeploymentVersion == nil || page.IsNumeric == nil || page.FcountFlag == nil || page.UpdateSQL == nil || page.NewUserBLL == nil || page.FindByID == nil || page.FindByName == nil || page.CheckUser == nil || page.Visit == nil || base.Page.Top == nil || base.Page.Down == nil || base.Page.Convert == nil {
					t.Fatal("login transport did not assemble its live page/base callbacks")
				}
				if resolves != 0 || cacheCalls != 0 || businessClock != 0 || ticks != 0 || got.Site != nil || got.BLL != nil || got.LoginBLL != nil || got.LoginUser != nil || h.ended || h.committed {
					t.Fatal("binding eagerly executed a business dependency or changed loaded state")
				}
				input, err := base.Input.SID.Session()
				if err != nil || input == nil {
					t.Fatal("real SID session missing", err)
				}
				tail, err := base.Completion.Tail.Session()
				if err != nil || tail != input {
					t.Fatal("login transport split the input/tail Session owner", err)
				}
				f.Sessions.mu.Lock()
				entry := f.Sessions.entries["abcdefghijklmnopqrstuvwx"]
				f.Sessions.mu.Unlock()
				if !existing {
					sessionOwner = entry
					return input.Set(legacy.TextFromString("login-transport"), legacy.TextFromString("same-session"))
				}
				if entry != sessionOwner {
					t.Fatal("valid incoming Session cookie replaced the original owner")
				}
				marker, err := tail.Get(legacy.TextFromString("login-transport"))
				if err != nil || marker == nil {
					t.Fatal("session value was not retained between requests", err)
				}
				value, err := marker.ToString()
				if err != nil || value.String() != "same-session" {
					t.Fatal("saved session value changed", value, err)
				}
				return nil
			},
			Render: func(got *auth.WAPLoginState, page render.WAPLoginRenderSteps) (bool, error) {
				stages = append(stages, "render")
				bookListLifecycleLocked(t, f.Sessions, true)
				if got != s || got.WAPLoadBodyState != frame || got.WML != wml || page.Response == nil || page.Write == nil || page.Clear == nil || page.End == nil || page.Top == nil || page.Down == nil || page.Convert == nil || page.GetLang == nil || page.GetVS == nil || page.WEB == nil {
					t.Fatal("login render binding lost the shared frame or a live callback")
				}
				write, err := page.Response()
				if err != nil || write == nil {
					t.Fatal("live response Write missing", err)
				}
				if err := write(legacy.TextFromString("login-transport")); err != nil {
					return false, err
				}
				if h.committed || w.Body.Len() != 0 || resolves != 0 || cacheCalls != 0 || businessClock != 0 || ticks != 0 {
					t.Fatal("render composition eagerly committed or executed business dependencies")
				}
				return false, nil
			},
		})
		if err != nil || !reflect.DeepEqual(stages, []string{"load", "render"}) || w.Code != http.StatusOK || w.Body.String() != "login-transport" || !h.ended || !h.committed || generated != 1 {
			t.Fatal("login transport completion/order differs", err, stages, w.Code, w.Body.String(), generated)
		}
		cookies := w.Header().Values("Set-Cookie")
		if existing {
			if len(cookies) != 0 {
				t.Fatal("existing session unnecessarily emitted a new cookie", cookies)
			}
		} else {
			want, err := ASPNETSessionCookieHeader("abcdefghijklmnopqrstuvwx")
			if err != nil || !reflect.DeepEqual(cookies, []string{want}) {
				t.Fatal("new Session cookie differs", cookies, err)
			}
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPLoginHTTPEndStopsRenderAndReleasesSession(t *testing.T) {
	for _, returnEnd := range []bool{false, true} {
		t.Run(map[bool]string{false: "ended-nil", true: "ended-sentinel"}[returnEnd], func(t *testing.T) {
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
			h, w := loginTransportHTTP(http.MethodGet, "siteid=1000", "")
			renders := 0
			err := f.loadLoginHTTP(h, loginTransportState(t), &wapLoginHTTPHooks{
				Load: func(*auth.WAPLoginState, auth.WAPHomepageSteps, auth.WAPLoginPageSteps) error {
					bookListLifecycleLocked(t, f.Sessions, true)
					if err := h.Write(legacy.TextFromString("terminal")); err != nil {
						return err
					}
					err := h.End()
					if !errors.Is(err, ErrWAPHomepageResponseEnded) {
						t.Fatal("real End did not terminate transport", err)
					}
					if returnEnd {
						return err
					}
					return nil
				},
				Render: func(*auth.WAPLoginState, render.WAPLoginRenderSteps) (bool, error) { renders++; return false, nil },
			})
			if err != nil || renders != 0 || !h.ended || !h.committed || w.Body.String() != "terminal" {
				t.Fatal("ended login entered rendering or lost its original terminal body", err, renders, w.Body.String())
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

// The configured deployment and numeric endpoints are controlled here; the
// actual Page_Load and request/filter transport decide the GET action branch.
func TestWAPLoginHTTPGETPageLoadDoesNotCheckUser(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := loginTransportState(t)
	s.SiteID = legacy.TextFromString("1000")
	h, w := loginTransportHTTP(http.MethodGet, "siteid=1000&logname=member&logpass=plain&backurl=bbs%2Fbook_list.aspx", "")
	var stages []string
	err := f.loadLoginHTTP(h, s, &wapLoginHTTPHooks{
		Load: func(current *auth.WAPLoginState, _ auth.WAPHomepageSteps, page auth.WAPLoginPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			page.IsNumeric = func(value legacy.Text) (bool, error) { return value.String() == "0", nil }
			page.DeploymentVersion = func() (legacy.Text, error) { return legacy.TextFromString("0"), nil }
			page.CheckUser = func(*auth.WAPLoginState) error { t.Fatal("GET form display reached checkUser"); return nil }
			page.FcountFlag = func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
				t.Fatal("GET reached login count storage")
				return nil, nil
			}
			page.NewUserBLL = func(legacy.Text) (any, error) { t.Fatal("GET constructed login storage"); return nil, nil }
			page.Visit = func(legacy.Text) error { t.Fatal("GET performed a login-result visit"); return nil }
			stages = append(stages, "page-load")
			return auth.LoadWAPLoginPage(current, page)
		},
		Render: func(current *auth.WAPLoginState, page render.WAPLoginRenderSteps) (bool, error) {
			stages = append(stages, "render")
			if current != s || current.Action.String() != "" || current.LoginName.String() != "member" || current.LoginPass.String() != "plain" || current.BackURL.String() != "bbs/book_list.aspx" || current.INFO.String() != "" || current.LoginBLL != nil || current.LoginUser != nil {
				t.Fatal("real GET Page_Load changed request fields or manufactured a login result")
			}
			return false, page.Write(legacy.TextFromString("form-display"))
		},
	})
	if err != nil || !reflect.DeepEqual(stages, []string{"page-load", "render"}) || w.Body.String() != "form-display" {
		t.Fatal("GET transport page-load/action boundary differs", err, stages, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

type loginHTTPRouterFlow struct {
	loginFunc
	wap func(*gin.Context) error
}

func (f loginHTTPRouterFlow) ServeWAPLogin(c *gin.Context) error { return f.wap(c) }

func TestWAPLoginHTTPRouterReplacesOnlyWAPLogin(t *testing.T) {
	for _, path := range []string{"/waplogin.aspx", "/WapLogin.aspx", "/WAPLOGIN.ASPX", "/%77aplogin.aspx", "/Admin/Login.aspx", "/admin/login.aspx", "/ADMIN/LOGIN.ASPX"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(method+path, func(t *testing.T) {
				request := httptest.NewRequest(method, path+"?ACTION=login&a=1&a=2", strings.NewReader("logname=member&logpass=synthetic&action=login"))
				wapCalls, adminCalls := 0, 0
				assertInput := func(got *http.Request) {
					body, err := io.ReadAll(got.Body)
					if err != nil || got != request || got.URL.RawQuery != "ACTION=login&a=1&a=2" || string(body) != "logname=member&logpass=synthetic&action=login" {
						t.Fatal("login router consumed or replaced raw request", err)
					}
				}
				flow := loginHTTPRouterFlow{
					loginFunc: func(_ context.Context, got *http.Request, kind LoginKind) (Response, error) {
						adminCalls++
						if kind != AdminLogin {
							t.Fatal("WAPLoginFlow fell back into the old WAP login flow")
						}
						assertInput(got)
						return Response{Status: http.StatusOK, Header: http.Header{"X-Login-Owner": {"admin"}}, Body: []byte("admin-unchanged")}, nil
					},
					wap: func(c *gin.Context) error {
						wapCalls++
						assertInput(c.Request)
						c.Header("X-Login-Owner", "wap")
						c.String(http.StatusOK, "wap-lifecycle")
						return nil
					},
				}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
				wantBody, wantOwner, wantWAP, wantAdmin := "wap-lifecycle", "wap", 1, 0
				if strings.Contains(strings.ToLower(path), "/admin/") {
					wantBody, wantOwner, wantWAP, wantAdmin = "admin-unchanged", "admin", 0, 1
				}
				if w.Code != http.StatusOK || w.Body.String() != wantBody || w.Header().Get("X-Login-Owner") != wantOwner || wapCalls != wantWAP || adminCalls != wantAdmin || len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("WAPLoginFlow changed WAP/admin dispatch boundary", w.Code, w.Body.String(), w.Header(), wapCalls, adminCalls)
				}
			})
		}
	}
}
