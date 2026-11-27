package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type personalDispatchFlow struct {
	loginFunc
	myfile, logout func(*gin.Context) error
}

func (f personalDispatchFlow) ServeWAPMyFile(c *gin.Context) error { return f.myfile(c) }
func (f personalDispatchFlow) ServeWAPLogout(c *gin.Context) error { return f.logout(c) }

func TestWAPMyFileLogoutRouterRawMethodsAndCasing(t *testing.T) {
	for _, page := range []string{"myfile", "waplogout"} {
		for _, path := range []string{"/" + page + ".aspx", "/" + strings.ToUpper(page) + ".ASPX"} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?siteid=1000&isGO=ok", strings.NewReader("isGO=OK&siteid=1001"))
				called := 0
				serve := func(c *gin.Context) error {
					called++
					body, err := io.ReadAll(c.Request.Body)
					if err != nil || c.Request != r || r.URL.RawQuery != "siteid=1000&isGO=ok" || string(body) != "isGO=OK&siteid=1001" {
						t.Fatal("raw request changed", err)
					}
					c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
					c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("original-prefix")
					return errors.New("later edge")
				}
				wrong := func(*gin.Context) error { t.Fatal("wrong page"); return nil }
				flow := personalDispatchFlow{myfile: wrong, logout: wrong}
				if page == "myfile" {
					flow.myfile = serve
				} else {
					flow.logout = serve
				}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if called != 1 || w.Code != 200 || w.Body.String() != "original-prefix" || len(w.Header().Values("Set-Cookie")) != 2 {
					t.Fatal(called, w.Code, w.Body.String())
				}
			}
		}
		for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete} {
			w := httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/"+page+".aspx", nil))
			if w.Code != 404 {
				t.Fatal(method, w.Code)
			}
		}
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/"+page+".aspx", nil))
		if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestWAPMyFileLogoutTransportSameFrameAndSession(t *testing.T) {
	for _, logout := range []bool{false, true} {
		generated, resolves, rendered := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected eager DB")
		}}}
		h, result := bookAdminTransportHTTP()
		check := func(frame *auth.WAPLoadBodyState, base auth.WAPHomepageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			input, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			tail, err := base.Completion.Tail.Session()
			if err != nil || input != tail || resolves != 0 {
				t.Fatal("owner/eager DB", err, resolves)
			}
			return nil
		}
		write := func(p render.WAPBookLockRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.WEB == nil || p.Convert == nil || p.Response == nil || p.Top == nil || p.Down == nil || p.Clear == nil || p.End == nil || resolves != 0 {
				t.Fatal("missing/lazy chrome")
			}
			output, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, output(legacy.TextFromString("transport-only"))
		}
		var err error
		if logout {
			s, _ := auth.NewWAPLogoutState()
			statics := &auth.WAPLogoutStaticValues{Connection: struct{}{}}
			err = f.loadLogoutHTTPWithHooks(h, s, statics, &wapLogoutHTTPHooks{
				Load: func(current *auth.WAPLogoutState, base auth.WAPHomepageSteps, p auth.WAPLogoutPageSteps) error {
					if current != s || p.Static != statics || p.IsLogin == nil || p.RequestValue == nil || p.SetSessionText == nil || p.SetCookieValue == nil || p.HTTPHost == nil || p.Redirect == nil {
						t.Fatal("logout bindings")
					}
					if err := p.ExecuteNonQuery(statics.Connection, 1, nil); !errors.Is(err, auth.ErrWAPLogoutPending) {
						t.Fatal("unaccepted writes", err)
					}
					if err := p.SetSessionText(legacy.TextFromString("sid1"), legacy.TextFromString("")); err != nil {
						t.Fatal(err)
					}
					return check(s.WAPLoadBodyState, base)
				},
				Render: func(current *auth.WAPLogoutState, p render.WAPLogoutRenderSteps) (bool, error) {
					if current != s {
						t.Fatal("frame")
					}
					return write(p)
				},
			})
		} else {
			s, _ := auth.NewWAPMyFileState()
			err = f.loadMyFileHTTPWithHooks(h, s, &wapMyFileHTTPHooks{
				Load: func(current *auth.WAPMyFileState, base auth.WAPHomepageSteps, p auth.WAPMyFilePageSteps) error {
					if current != s || p.IsLogin == nil || p.Connection == nil || p.ExecuteDataset == nil || p.Visit == nil || p.Dataset.ToString == nil || p.AddMoneyToMyBank == nil {
						t.Fatal("myfile bindings")
					}
					s.User, s.Site = auth.NewWAPUserModel(), auth.NewWAPUserModel()
					bankRuntime := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
						return &repository.WAPBLLConnection{}, nil
					}}
					s.BLL, err = bankRuntime.NewUserBLL(legacy.TextFromString("transport-only"))
					if err != nil {
						return err
					}
					if err := p.AddMoneyToMyBank(); err != nil {
						t.Fatal("under30 original return", err)
					}
					s.User.(*auth.WAPUserModel).Days = 30
					if err := p.AddMoneyToMyBank(); !errors.Is(err, auth.ErrWAPMyBankPending) {
						t.Fatal("zero balance/rate skipped write", err)
					}
					return check(s.WAPLoadBodyState, base)
				},
				Render: func(current *auth.WAPMyFileState, p render.WAPMyFileRenderSteps) (bool, error) {
					if current != s || p.IsClassAdmin == nil || p.IDName == nil || p.UserDecimal == nil || p.DecimalText == nil || p.UserDate == nil || p.IDEndTime == nil || p.IndexOf != nil {
						t.Fatal("myfile render bindings")
					}
					return write(p.WAPBookLockRenderSteps)
				},
			})
		}
		bookListLifecycleLocked(t, f.Sessions, false)
		if err != nil || generated != 1 || resolves != 0 || rendered != 1 || result.Body.String() != "transport-only" || !h.ended {
			t.Fatal(logout, err, generated, resolves, rendered, result.Body.String())
		}
	}
}

func TestWAPMyFileLogoutGuestOriginalReturnURL(t *testing.T) {
	for _, logout := range []bool{false, true} {
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookAdminTransportHTTP()
		init := func(s *auth.WAPLoadBodyState) {
			s.UserID = legacy.TextFromString("0")
			s.SiteID = legacy.TextFromString("1000")
			s.ClassID = legacy.TextFromString("42")
			s.SID = legacy.TextFromString("guest-sid")
			s.HTTPStart = legacy.TextFromString("http://wap.site.test/")
		}
		page := "myfile"
		var err error
		if logout {
			page = "waplogout"
			s, _ := auth.NewWAPLogoutState()
			init(s.WAPLoadBodyState)
			err = f.loadLogoutHTTPWithHooks(h, s, nil, &wapLogoutHTTPHooks{Load: func(s *auth.WAPLogoutState, _ auth.WAPHomepageSteps, p auth.WAPLogoutPageSteps) error {
				return auth.LoadWAPLogoutPage(s, p)
			}, Render: func(*auth.WAPLogoutState, render.WAPLogoutRenderSteps) (bool, error) {
				t.Fatal("guest render")
				return false, nil
			}})
		} else {
			s, _ := auth.NewWAPMyFileState()
			init(s.WAPLoadBodyState)
			err = f.loadMyFileHTTPWithHooks(h, s, &wapMyFileHTTPHooks{Load: func(s *auth.WAPMyFileState, _ auth.WAPHomepageSteps, p auth.WAPMyFilePageSteps) error {
				return auth.LoadWAPMyFilePage(s, p)
			}, Render: func(*auth.WAPMyFileState, render.WAPMyFileRenderSteps) (bool, error) {
				t.Fatal("guest render")
				return false, nil
			}})
		}
		want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=" + page + ".aspx%3fsiteid%3d1000&sid=guest-sid"
		if err != nil || w.Code != 302 || w.Header().Get("Location") != want || !h.ended {
			t.Fatal(page, err, w.Code, w.Header())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPLogoutIndependentStaticSavedAndFailure(t *testing.T) {
	first, second := &repository.WAPBLLConnection{}, &repository.WAPBLLConnection{}
	count := 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { count++; return first, nil }}}
	owner := &wapLogoutStaticOwner{}
	a, err := owner.get(f)
	if err != nil || a.Connection != first || count != 1 {
		t.Fatal(a, err, count)
	}
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { count++; return second, nil }}
	b, err := owner.get(f)
	if err != nil || a != b || b.Connection != first || count != 1 {
		t.Fatal("static re-resolved", b, err, count)
	}
	failed := &wapLogoutStaticOwner{}
	_, err = failed.get(LegacyFlow{})
	if !errors.Is(err, auth.ErrWAPLogoutPending) {
		t.Fatal(err)
	}
	if _, err = failed.get(f); !errors.Is(err, auth.ErrWAPLogoutPending) || count != 1 {
		t.Fatal("cctor failure retried", err, count)
	}
}

func TestWAPMyFilePageSavedStatisticsNormalRead(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	resolves, visits := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return &repository.WAPBLLConnection{CommandDB: db}, nil
	}}}
	s, _ := auth.NewWAPMyFileState()
	s.UserID, s.SiteID = legacy.TextFromString("23"), legacy.TextFromString("1000")
	s.User, s.Site = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.Site.(*auth.WAPUserModel).SiteRowRemark = legacy.TextFromString("[myfile]")
	p := f.bindMyFilePage(context.Background(), s, nil, auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPUserModelAccessors()}}, auth.WAPMyFilePageSteps{
		IsLogin: func(legacy.Text, legacy.Text) error { return nil }, SiteDefault: func(legacy.Text, int32) (legacy.Text, error) { return legacy.TextFromString("0"), nil }, Visit: func(legacy.Text) error { visits++; return nil },
	})
	mock.ExpectQuery("SELECT COUNT(`id`) AS `0`,(SELECT COUNT(`id`) FROM `wap_message` WHERE `siteid`=? AND `touserid`=?) AS `1` FROM `wap_message` WHERE `siteid`=? AND `isnew`=1 AND `touserid`=?").WithArgs(int64(1000), int64(23), int64(1000), int64(23)).WillReturnRows(sqlmock.NewRows([]string{"0", "1"}).AddRow(2, 4))
	mock.ExpectQuery("SELECT COUNT(`id`) AS `0` FROM `wap_friends` WHERE `friendtype`=0 AND `userid`=?").WithArgs(int64(23)).WillReturnRows(sqlmock.NewRows([]string{"0"}).AddRow(7))
	if err := auth.LoadWAPMyFilePage(s, p); err != nil || resolves != 1 || visits != 1 || s.MessageCount.String() != "2" || s.MessageAll.String() != "4" || s.GoodFriend.String() != "7" {
		t.Fatal(err, resolves, visits, s)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPMyFileDatasetPartialCallbacksPreserved(t *testing.T) {
	s, _ := auth.NewWAPMyFileState()
	counted, formatted := 0, 0
	p := (LegacyFlow{}).bindMyFilePage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPMyFilePageSteps{
		Dataset: auth.WAPCounterMapperSteps{
			Count:    func(any) (int32, error) { counted++; return 9, nil },
			ToString: func(any) (legacy.Text, error) { formatted++; return legacy.TextFromString("custom"), nil },
		},
	})
	n, err := p.Dataset.Count(nil)
	if err != nil || n != 9 || counted != 1 {
		t.Fatal(n, err, counted)
	}
	text, err := p.Dataset.ToString(nil)
	if err != nil || text.String() != "custom" || formatted != 1 || p.Dataset.Tables == nil || p.Dataset.Row == nil {
		t.Fatal(text, err, formatted)
	}
}

func TestWAPLogoutBoundCookieSessionAndPartialFailure(t *testing.T) {
	for _, failureAt := range []int{0, 1, 2} {
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookAdminTransportHTTP()
		h.context.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/WapLogout.aspx?siteid=1000&isGO=OK", nil)
		s, _ := auth.NewWAPLogoutState()
		s.UserID, s.SiteID, s.HTTPStart, s.SID2 = legacy.TextFromString("23"), legacy.TextFromString("1000"), legacy.TextFromString("http://wap.site.test/"), legacy.TextFromString("guest-sid2")
		statics := &auth.WAPLogoutStaticValues{Connection: &repository.WAPBLLConnection{}}
		marker := errors.New("write failed")
		calls := 0
		var session *auth.WAPLoadTailSession
		err := f.loadLogoutHTTPWithHooks(h, s, statics, &wapLogoutHTTPHooks{
			Load: func(current *auth.WAPLogoutState, base auth.WAPHomepageSteps, p auth.WAPLogoutPageSteps) error {
				// These vectors isolate command/cookie/session transport, not the
				// separately witnessed original-culture request filter.
				p.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("OK"), nil }
				var err error
				session, err = base.Input.SID.Session()
				if err != nil {
					return err
				}
				if err := session.Set(legacy.TextFromString("sid1"), legacy.TextFromString("member-sid")); err != nil {
					return err
				}
				p.ExecuteNonQuery = func(owner any, command int32, source legacy.Text) error {
					calls++
					want := "delete from [fcount] where userid=23"
					if calls == 2 {
						want = "update [user] set SidTimeOut=null where userid=23"
					}
					if owner != statics.Connection || command != 1 || source.String() != want {
						t.Fatal("saved command changed", owner, command, source)
					}
					if calls == failureAt {
						return marker
					}
					return nil
				}
				return auth.LoadWAPLogoutPage(current, p)
			},
			Render: func(*auth.WAPLogoutState, render.WAPLogoutRenderSteps) (bool, error) {
				t.Fatal("exact OK reached confirmation renderer")
				return false, nil
			},
		})
		bookListLifecycleLocked(t, f.Sessions, false)
		value, getErr := session.Get(legacy.TextFromString("sid1"))
		if getErr != nil || value == nil {
			t.Fatal(getErr, value)
		}
		text, getErr := value.ToString()
		if getErr != nil {
			t.Fatal(getErr)
		}
		if failureAt != 0 {
			if !errors.Is(err, marker) || calls != failureAt || text.String() != "member-sid" || len(h.responseCookies) != 0 || w.Header().Get("Location") != "" {
				t.Fatal("failure cleaned identity or redirected", err, calls, text, w.Header())
			}
		} else {
			if err != nil || calls != 2 || text.String() != "" || w.Code != 302 || w.Header().Get("Location") != "http://wap.site.test/wapindex.aspx?siteid=1000&sid=guest-sid2" {
				t.Fatal(err, calls, text, w.Code, w.Header())
			}
			cookies := w.Header().Values("Set-Cookie")
			if len(cookies) != 2 || cookies[1] != "sidwap=; path=/" {
				t.Fatal("original cookie value/path changed", cookies)
			}
		}
	}
}
