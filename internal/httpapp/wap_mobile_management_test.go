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

type mobileDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f mobileDispatchFlow) ServeWAPLoginWap(c *gin.Context) error          { return f.serve(c) }
func (f mobileDispatchFlow) ServeWAPAdminWAPList(c *gin.Context) error      { return f.serve(c) }
func (f mobileDispatchFlow) ServeWAPAdminWAPClassList(c *gin.Context) error { return f.serve(c) }

func TestWAPMobileRouterRawMethodsAndCasing(t *testing.T) {
	for _, page := range []string{"loginwap", "admin_waplist", "admin_wapclasslist"} {
		for _, path := range []string{"/admin/" + page + ".aspx", "/ADMIN/" + strings.ToUpper(page) + ".ASPX"} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?gopath=bbs%2Findex.aspx&backurl=one", strings.NewReader("backurl=two"))
				calls := 0
				flow := mobileDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					body, _ := io.ReadAll(c.Request.Body)
					if c.Request != r || r.URL.Path != path || r.URL.RawQuery != "gopath=bbs%2Findex.aspx&backurl=one" || string(body) != "backurl=two" {
						t.Fatal("raw transport changed")
					}
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("mobile-prefix")
					return errors.New("later failure")
				}}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "mobile-prefix" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			w := httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/admin/"+page+".aspx", nil))
			want := 503
			if method == http.MethodPut {
				want = 404
			}
			if w.Code != want {
				t.Fatal(method, w.Code)
			}
		}
	}
}

func TestWAPMobileTransportSameFrameAndSession(t *testing.T) {
	for _, page := range []string{"login", "list", "class"} {
		generated, rendered, resolves := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected eager DB")
		}}}
		h, w := bookAdminTransportHTTP()
		check := func(frame *auth.WAPLoadBodyState, base auth.WAPHomepageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			input, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			tail, err := base.Completion.Tail.Session()
			if err != nil || input != tail || frame == nil || resolves != 0 {
				t.Fatal("different session/eager DB", err, resolves)
			}
			return nil
		}
		write := func(p render.WAPMobileAdminRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.Top == nil || p.Down == nil || p.GetLang == nil || p.Response == nil || p.VS == nil {
				t.Fatal("mobile chrome binding")
			}
			writer, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, writer(legacy.TextFromString("mobile-transport"))
		}
		var err error
		switch page {
		case "login":
			s, _ := auth.NewWAPLoginWapState()
			err = f.loadLoginWapHTTPWithHooks(h, s, &wapLoginWapHTTPHooks{
				Load: func(current *auth.WAPLoginWapState, base auth.WAPHomepageSteps, p auth.WAPLoginWapPageSteps) error {
					if current != s || p.QueryGet == nil || p.FormGet == nil || p.URLDecode == nil || p.URLtoWAP == nil {
						t.Fatal("login binding")
					}
					return check(s.WAPLoadBodyState, base)
				}, Render: func(current *auth.WAPLoginWapState, p render.WAPLoginWapRenderSteps) (bool, error) { return write(p) },
			})
		case "list":
			s, _ := auth.NewWAPAdminWAPListState()
			err = f.loadAdminWAPListHTTPWithHooks(h, s, &wapAdminWAPListHTTPHooks{
				Load: func(current *auth.WAPAdminWAPListState, base auth.WAPHomepageSteps) error {
					return check(s.WAPLoadBodyState, base)
				},
				Render: func(current *auth.WAPAdminWAPListState, p render.WAPAdminWAPListRenderSteps) (bool, error) {
					if current != s || p.UserText == nil || p.IsClassAdmin == nil || p.URLEncode == nil {
						t.Fatal("list binding")
					}
					return write(p.WAPMobileAdminRenderSteps)
				},
			})
		case "class":
			s, _ := auth.NewWAPAdminWAPClassListState()
			statics := &auth.WAPAdminWAPClassListStaticValues{InstanceName: legacy.TextFromString("saved")}
			err = f.loadAdminWAPClassListHTTPWithHooks(h, s, statics, &wapAdminWAPClassListHTTPHooks{
				Load: func(current *auth.WAPAdminWAPClassListState, base auth.WAPHomepageSteps, p auth.WAPAdminWAPClassListPageSteps) error {
					if current != s || p.Static != statics || p.RequestValue == nil || p.NewClassBLL == nil || p.GetFromPathList == nil {
						t.Fatal("class binding")
					}
					return check(s.WAPLoadBodyState, base)
				}, Render: func(current *auth.WAPAdminWAPClassListState, p render.WAPAdminWAPClassListRenderSteps) (bool, error) {
					return write(p.WAPMobileAdminRenderSteps)
				},
			})
		}
		if err != nil || generated != 1 || rendered != 1 || resolves != 0 || w.Code != 200 || w.Body.String() != "mobile-transport" {
			t.Fatal(page, err, generated, rendered, resolves, w.Code, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPMobileLoginRawBackURLNormalDomain(t *testing.T) {
	for _, tc := range []struct{ query, form, want string }{
		{"backurl=one%253fx%253d1%2526y%253d2", "backurl=two", "one?x=1&amp;y=2"},
		{"backurl=", "backurl=two%253fx%253d2", "two?x=2"},
		{"", "backurl=", "myfile.aspx?siteid=1000"},
		{"backurl=%25e4%25b8%25ad.aspx", "", "\u4e2d.aspx"},
	} {
		h, _ := bookAdminTransportHTTP()
		h.context.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/Admin/LoginWap.aspx?"+tc.query, strings.NewReader(tc.form))
		h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		s, _ := auth.NewWAPLoginWapState()
		s.SiteID = legacy.TextFromString("1000")
		if err := auth.LoadWAPLoginWapPage(s, (LegacyFlow{}).bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})); err != nil || s.BackURL.String() != tc.want {
			t.Fatal(tc, s.BackURL, err)
		}
	}
	if _, err := decodeWAPMobileBackURL(legacy.Text{0xd800}); !errors.Is(err, auth.ErrWAPLoginWapPending) {
		t.Fatal("raw isolated surrogate silently converted", err)
	}
	if value, err := decodeWAPMobileBackURL(nil); err != nil || value != nil {
		t.Fatal("null decode changed", value, err)
	}
}

func TestWAPMobileClassListStaticAndSavedRead(t *testing.T) {
	instance := "saved-first"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance})
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPSettings: settings}
	o := &wapAdminClassListStaticOwner{}
	a, err := o.get(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := o.get(LegacyFlow{})
	if err != nil || a != b || a.InstanceName.String() != instance {
		t.Fatal("static config reloaded", a, b, err)
	}
	bad := &wapAdminClassListStaticOwner{}
	_, err = bad.get(LegacyFlow{})
	if !errors.Is(err, auth.ErrWAPAdminWAPClassListPending) {
		t.Fatal(err)
	}
	if _, err = bad.get(f); !errors.Is(err, auth.ErrWAPAdminWAPClassListPending) {
		t.Fatal("failed static retried", err)
	}
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	resolves := 0
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if instance.String() != a.InstanceName.String() {
			t.Fatal("not saved page static", instance)
		}
		return &repository.WAPBLLConnection{CommandDB: db}, nil
	}}
	s, _ := auth.NewWAPAdminWAPClassListState()
	s.SiteID = legacy.TextFromString("1000")
	p := f.bindAdminWAPClassListPage(context.Background(), nil, auth.WAPAdminWAPClassListPageSteps{Static: a, RequestValue: func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "gopath" {
			return legacy.TextFromString("article/index.aspx"), nil
		}
		return legacy.TextFromString("article"), nil
	}})
	mock.ExpectQuery("SELECT c.classid,c.classname,c.typeid,s.typename,s.typepath,c.`rank`,c.total FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid WHERE c.userid=? ORDER BY c.`rank` ASC").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}).AddRow(2, "normal", 1, "article", "ARTICLE/index.aspx", 0, 4))
	if err := auth.LoadWAPAdminWAPClassListPage(s, p); err != nil || resolves != 1 || s.ClassList == nil || len(s.ClassList.Rows) != 1 || s.ClassList.Rows[0].ClassID != 2 {
		t.Fatal(s.ClassList, resolves, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
