package httpapp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPModifyDomain(c *gin.Context) error { return f.serve(c) }

func domainHTTPState(t *testing.T) *auth.WAPModifyDomainState {
	t.Helper()
	s, err := auth.NewWAPModifyDomainState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-domain"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.User = auth.NewWAPUserModel()
	s.UserID, s.SiteID, s.ClassID, s.SID, s.HTTPStart = legacy.TextFromString("101"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("same-sid"), legacy.TextFromString("http://wap.site.test/")
	s.Lang = legacy.TextFromString("0")
	return s
}

var domainHTTPColumns = strings.Split(auth.WAPAdminDomainColumns, ",")
var domainHTTPProjection = "`" + strings.Join(domainHTTPColumns, "`,`") + "`"
var domainHTTPIDQuery = "SELECT " + domainHTTPProjection + " FROM `domainname` WHERE `ID`=? LIMIT 1"
var domainHTTPSiteQuery = "SELECT " + domainHTTPProjection + " FROM `domainname` WHERE `ID`<>1 AND `siteid`=? LIMIT 1"

func domainHTTPRows(domain string, dns int64) *sqlmock.Rows {
	return sqlmock.NewRows(domainHTTPColumns).AddRow(1, domain, "path", 0, 0, "filter", "title", "image", "banner", "email", "tel", "copyright", 1000, 500, dns, 0, 0, 0, "remark", "lock", "close", "info")
}

func domainHTTPAcceptedAddress(h *WAPHomepageHTTP) {
	h.context.Request = h.context.Request.WithContext(context.WithValue(h.context.Request.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
}

func domainHTTPConnection(t *testing.T) (*repository.WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return &repository.WAPBLLConnection{CommandDB: db}, mock
}

func TestWAPModifyDomainHTTPRouterRawMethodsCaseAndPrefix(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	for _, path := range []string{"/bbs/modifydomain.aspx", "/bbs/ModifyDomain.aspx", "/BBS/MoDiFyDoMaIn.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=gomod&domain=raw%2B", strings.NewReader("domain=body%2B&sid=raw%2Bsid"))
			calls := 0
			flow := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "action=gomod&domain=raw%2B" || string(body) != "domain=body%2B&sid=raw%2Bsid" {
					t.Fatal("router normalized input")
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("domain-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "domain-prefix" {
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

func TestWAPModifyDomainHTTPSharedLockedFrameAndLazyBindings(t *testing.T) {
	generated, rendered, resolves := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager DB")
	}}}
	s := domainHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadModifyDomainHTTPWithHooks(h, s, &wapModifyDomainHTTPHooks{
		Load: func(cur *auth.WAPModifyDomainState, base auth.WAPHomepageSteps, p auth.WAPModifyDomainPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 {
				t.Fatal("frame/session/provider", err, resolves)
			}
			v := reflect.ValueOf(p)
			for i := 0; i < v.NumField(); i++ {
				if v.Field(i).IsNil() {
					t.Fatal("missing callback", v.Type().Field(i).Name)
				}
			}
			if h.options.RequestValue == nil || !p.IsPending(repository.ErrWAPDomainStoragePending) || !p.IsPending(auth.ErrWAPPageDomainCachePending) {
				t.Fatal("pending/request binding missing")
			}
			return nil
		},
		Render: func(cur *auth.WAPModifyDomainState, p render.WAPMobileAdminRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil || p.Response == nil {
				t.Fatal("render frame")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("domain-transport"))
		},
	})
	if err != nil || generated != 1 || rendered != 1 || resolves != 0 || w.Body.String() != "domain-transport" {
		t.Fatal(err, generated, rendered, resolves, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifyDomainHTTPFailedLoadKeepsPrefixSkipsRenderAndUnlocks(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	h, w := bookAdminTransportHTTP()
	failure := errors.New("outside save catch")
	err := f.loadModifyDomainHTTPWithHooks(h, domainHTTPState(t), &wapModifyDomainHTTPHooks{Load: func(*auth.WAPModifyDomainState, auth.WAPHomepageSteps, auth.WAPModifyDomainPageSteps) error {
		_, _ = h.context.Writer.WriteString("kept-prefix")
		return failure
	}, Render: func(*auth.WAPModifyDomainState, render.WAPMobileAdminRenderSteps) (bool, error) {
		t.Fatal("render after failure")
		return false, nil
	}})
	if !errors.Is(err, failure) || w.Body.String() != "kept-prefix" {
		t.Fatal(err, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifyDomainHTTPGuestReadsActionBeforeManagerNotDomainOrDB(t *testing.T) {
	resolves := 0
	var requests []string
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("guest DB")
	}}}
	s := domainHTTPState(t)
	s.UserID = legacy.TextFromString("0")
	if err := s.User.(*auth.WAPUserModel).Set("managerlvl", legacy.TextFromString("04")); err != nil {
		t.Fatal(err)
	}
	h, w := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/ModifyDomain.aspx"
	err := f.loadModifyDomainHTTPWithHooks(h, s, &wapModifyDomainHTTPHooks{Load: func(cur *auth.WAPModifyDomainState, _ auth.WAPHomepageSteps, p auth.WAPModifyDomainPageSteps) error {
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			requests = append(requests, name.String())
			if name.String() != "action" {
				t.Fatal("guest read save input", name)
			}
			return legacy.TextFromString("gomod"), nil
		}
		return auth.LoadWAPModifyDomainPage(cur, p)
	}, Render: func(*auth.WAPModifyDomainState, render.WAPMobileAdminRenderSteps) (bool, error) {
		t.Fatal("guest rendered domain form")
		return false, nil
	}})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=admin%2fbasesitemodifywml.aspx%3fsiteid%3d1000&sid=same-sid"
	if err != nil || resolves != 0 || !reflect.DeepEqual(requests, []string{"action"}) || s.Action.String() != "gomod" || w.Code != 302 || w.Header().Get("Location") != want || !h.ended {
		t.Fatal(err, resolves, requests, w.Code, w.Header())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPModifyDomainHTTPManagerAndSecondPasswordAfterAction(t *testing.T) {
	for _, level := range []string{"00", "01", "04"} {
		s := domainHTTPState(t)
		if err := s.User.(*auth.WAPUserModel).Set("managerlvl", legacy.TextFromString(level)); err != nil {
			t.Fatal(err)
		}
		h, _ := bookAdminTransportHTTP()
		f := LegacyFlow{Culture: bookReNLSHTTP(t), WAPSettings: bookReplySettings(t)}
		stop := errors.New("admission boundary")
		visits, tips, actions := 0, 0, 0
		base := auth.WAPHomepageSteps{}
		base.Page.Visit = func(action legacy.Text) error {
			visits++
			if action.String() != "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!" {
				t.Fatal(action)
			}
			return stop
		}
		base.Body.ShowTip = func(message, back legacy.Text) error {
			tips++
			if message.String() != "\u60a8\u6ca1\u6709\u6743\u9650\uff01" || back.String() != "admin/basesitemodifywml.aspx?siteid=1000" {
				t.Fatal(message, back)
			}
			return stop
		}
		p := f.bindModifyDomainPage(context.Background(), s, h, base, auth.WAPModifyDomainPageSteps{RequestValue: func(name legacy.Text) (legacy.Text, error) {
			actions++
			if name.String() != "action" {
				t.Fatal(name)
			}
			return legacy.TextFromString("gomod"), nil
		}, NewBLL: func(legacy.Text) (any, error) { t.Fatal("BLL before original admission/password"); return nil, nil }})
		if err := auth.LoadWAPModifyDomainPage(s, p); err != stop || actions != 1 {
			t.Fatal(level, actions, err)
		}
		if level == "04" {
			if tips != 1 || visits != 0 {
				t.Fatal(visits, tips)
			}
		} else if visits != 1 || tips != 0 {
			t.Fatal(visits, tips)
		}
	}
}

func TestWAPModifyDomainHTTPSavedReadActualLocalAddrAndIndependentStaticConflict(t *testing.T) {
	read, models := domainHTTPConnection(t)
	static, conflicts := domainHTTPConnection(t)
	decoy, _ := domainHTTPConnection(t)
	read.Users.DB, static.Users.DB = decoy.CommandDB, decoy.CommandDB
	resolves := 0
	r := &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if name.String() != "saved-domain" {
			t.Fatal(name)
		}
		return read, nil
	}}
	cache := &auth.WAPCacheRuntime{Config: func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "InstanceName" {
			return legacy.TextFromString("saved-static"), nil
		}
		return legacy.Text{}, nil
	}, Connection: func(name legacy.Text) (auth.WAPToolConnection, error) {
		if name.String() != "saved-static" {
			t.Fatal(name)
		}
		return static, nil
	}, Clock: func() (time.Time, error) { return time.Time{}, nil }}
	if err := cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	cache.Connection = func(legacy.Text) (auth.WAPToolConnection, error) { t.Fatal("static refreshed"); return nil, nil }
	f := LegacyFlow{WAPBLL: r, WAPCache: cache, Culture: bookReNLSHTTP(t)}
	s := domainHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	domainHTTPAcceptedAddress(h)
	p := f.bindModifyDomainPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyDomainPageSteps{IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil }, RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("display"), nil }, KLVersion: func() (legacy.Text, error) { return legacy.TextFromString("3"), nil }})
	models.ExpectQuery(regexp.QuoteMeta(domainHTTPSiteQuery)).WithArgs(int64(1000)).WillReturnRows(domainHTTPRows("stored.test", 1)).RowsWillBeClosed()
	if err := auth.LoadWAPModifyDomainPage(s, p); err != nil || s.HostIP.String() != "127.0.0.1" || s.Domain.String() != "stored.test" || resolves != 1 || s.PD {
		t.Fatal(s.HostIP, s.Domain, s.PD, resolves, err)
	}
	r.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("static used current BLL provider")
		return nil, nil
	}
	conflicts.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`domain` FROM `domainname` WHERE `siteid`<>?")).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"id", "domain"}).AddRow(2, "EXAMPLE.TEST")).RowsWillBeClosed()
	if found, err := p.IsExistBinDomain(legacy.TextFromString("1000"), legacy.TextFromString("example.test")); err != nil || !found || resolves != 1 {
		t.Fatal(found, resolves, err)
	}
}

func TestWAPModifyDomainHTTPUnacceptedAddUpdateDeleteKeepResetAndNoSuccess(t *testing.T) {
	for _, scenario := range []string{"add", "update", "delete"} {
		read, mock := domainHTTPConnection(t)
		f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { return read, nil }}, WAPStatics: &WAPPageStatics{DomainCache: &auth.WAPPageDomainCache{}}, Culture: bookReNLSHTTP(t)}
		s := domainHTTPState(t)
		h, _ := bookAdminTransportHTTP()
		domainHTTPAcceptedAddress(h)
		p := f.bindModifyDomainPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyDomainPageSteps{IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil }, KLVersion: func() (legacy.Text, error) { return legacy.TextFromString("3"), nil }, IsExistBinDomain: func(legacy.Text, legacy.Text) (bool, error) { return false, nil }, RequestValue: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "action" {
				return legacy.TextFromString("gomod"), nil
			}
			if name.String() != "domain" {
				t.Fatal(name)
			}
			if scenario == "delete" {
				return legacy.Text{}, nil
			}
			return legacy.TextFromString(" NEW.TEST "), nil
		}})
		mock.ExpectQuery(regexp.QuoteMeta(domainHTTPIDQuery)).WithArgs(int64(1)).WillReturnRows(domainHTTPRows("root.test", 1))
		if scenario != "delete" {
			count := 0
			if scenario == "update" {
				count = 2
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(`ID`) FROM `domainname` WHERE `ID`<>1 AND `siteid`=?")).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(count))
		}
		if err := auth.LoadWAPModifyDomainPage(s, p); !errors.Is(err, repository.ErrWAPDomainStoragePending) || s.INFO.String() != "" || s.ERROR.String() != "" || domainNormalFlowVerified {
			t.Fatal(scenario, s.INFO, s.ERROR, err)
		}
		if f.WAPStatics.DomainCache.DefaultDomain().String() != "" || (scenario != "delete" && s.Domain.String() != "new.test") {
			t.Fatal(scenario, s.Domain)
		}
	}
}

func TestWAPModifyDomainHTTPControlledMainDeleteAndMandatoryFinalReload(t *testing.T) {
	main, writes := domainHTTPConnection(t)
	read, models := domainHTTPConnection(t)
	r := &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		if name.String() == "saved-main" {
			return main, nil
		}
		if name.String() == "saved-domain" {
			return read, nil
		}
		t.Fatal(name)
		return nil, nil
	}}
	b, err := r.NewUserBLL(legacy.TextFromString("saved-main"))
	if err != nil {
		t.Fatal(err)
	}
	s := domainHTTPState(t)
	s.BLL = b
	f := LegacyFlow{WAPBLL: r, WAPStatics: &WAPPageStatics{DomainCache: &auth.WAPPageDomainCache{}}, Culture: bookReNLSHTTP(t)}
	h, _ := bookAdminTransportHTTP()
	domainHTTPAcceptedAddress(h)
	p := f.bindModifyDomainPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyDomainPageSteps{IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil }, KLVersion: func() (legacy.Text, error) { return legacy.TextFromString("3"), nil }, IsExistBinDomain: func(legacy.Text, legacy.Text) (bool, error) { return false, nil }, RequestValue: func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "action" {
			return legacy.TextFromString("gomod"), nil
		}
		return legacy.Text{}, nil
	}, UpdateSQL: func(raw legacy.Text) error { return updateModifyDomainMainBLL(context.Background(), s, raw) }})
	models.ExpectQuery(regexp.QuoteMeta(domainHTTPIDQuery)).WithArgs(int64(1)).WillReturnRows(domainHTTPRows("root.test", 1))
	ddl, err := os.ReadFile("../repository/testdata/mysql_wap_domain_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	writes.ExpectQuery(regexp.QuoteMeta("SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE", 65536))
	writes.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `domainname`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("domainname", strings.TrimRight(string(ddl), "\r\n")))
	writes.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `owned`.`domainname` TO `fixture`@`localhost`"))
	writes.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='domainname'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	writes.ExpectExec(regexp.QuoteMeta("DELETE FROM `domainname` WHERE `ID`<>1 AND `siteid`=?")).WithArgs(int64(1000)).WillReturnResult(sqlmock.NewResult(0, 3))
	models.ExpectQuery(regexp.QuoteMeta(domainHTTPSiteQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(domainHTTPColumns))
	if err := auth.LoadWAPModifyDomainPage(s, p); err != nil || s.INFO.String() != "UPOK" || s.Domain.String() != "" || domainNormalFlowVerified {
		t.Fatal(s.INFO, s.Domain, err)
	}
}

func TestWAPModifyDomainHTTPCallbacksNativePendingAndInvalidReceivers(t *testing.T) {
	s := domainHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	var p auth.WAPModifyDomainPageSteps
	v := reflect.ValueOf(&p).Elem()
	calls := make([]int, v.NumField())
	for i := 0; i < v.NumField(); i++ {
		i := i
		typ := v.Field(i).Type()
		v.Field(i).Set(reflect.MakeFunc(typ, func([]reflect.Value) []reflect.Value {
			calls[i]++
			out := make([]reflect.Value, typ.NumOut())
			for j := range out {
				out[j] = reflect.Zero(typ.Out(j))
			}
			return out
		}))
	}
	bound := (LegacyFlow{}).bindModifyDomainPage(context.Background(), s, h, auth.WAPHomepageSteps{}, p)
	b := reflect.ValueOf(bound)
	for i := 0; i < b.NumField(); i++ {
		typ := b.Field(i).Type()
		args := make([]reflect.Value, typ.NumIn())
		for j := range args {
			args[j] = reflect.Zero(typ.In(j))
		}
		b.Field(i).Call(args)
		if calls[i] != 1 {
			t.Fatal("callback replaced", b.Type().Field(i).Name, calls[i])
		}
	}
	bound = (LegacyFlow{}).bindModifyDomainPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPModifyDomainPageSteps{})
	inner := errors.New("uncaptured native exception")
	if text, err := bound.ExceptionText(inner); text != nil || !errors.Is(err, inner) || !bound.IsPending(err) {
		t.Fatal(text, err)
	}
	for _, raw := range []legacy.Text{nil, {}, legacy.TextFromString("raw'\x00"), {0xd800}} {
		m := &auth.WAPAdminDomainModel{Domain: raw}
		got, err := bound.ModelText(m, "domain")
		if err != nil || !reflect.DeepEqual(got, raw) {
			t.Fatal(got, raw, err)
		}
	}
	for _, owner := range []any{nil, struct{}{}} {
		_, err := domainHTTPBLL(owner)
		want := repository.ErrWAPDomainStoragePending
		if owner == nil {
			want = legacy.ErrCLRNullString
		}
		if !errors.Is(err, want) {
			t.Fatal(err)
		}
	}
	for _, s := range []*auth.WAPModifyDomainState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadModifyDomainHTTPWithHooks(nil, s, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := (WAPHomepageRuntime{}).ServeWAPModifyDomain(c); !errors.Is(err, auth.ErrWAPModifyDomainPending) || w.Body.Len() != 0 {
		t.Fatal(err, w.Body.String())
	}
}

func TestWAPModifyDomainHTTPOriginalRendererWMLHTMLAndDisplayOnlyPD(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, pd := range []bool{false, true} {
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
			s := domainHTTPState(t)
			s.Ver, s.R = legacy.TextFromString(ver), legacy.TextFromString("7")
			s.Domain = legacy.TextFromString("raw\"<b>.test")
			s.HostIP = legacy.TextFromString("127.0.0.1")
			s.PD = pd
			h, w := bookAdminTransportHTTP()
			err := f.loadModifyDomainHTTPWithHooks(h, s, &wapModifyDomainHTTPHooks{Load: func(*auth.WAPModifyDomainState, auth.WAPHomepageSteps, auth.WAPModifyDomainPageSteps) error {
				return nil
			}, Render: func(cur *auth.WAPModifyDomainState, p render.WAPMobileAdminRenderSteps) (bool, error) {
				bookListLifecycleLocked(t, f.Sessions, true)
				p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
					return legacy.TextFromString("top-prefix"), nil
				}
				p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("down-suffix"), nil }
				p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.Text{}, nil }
				return render.RenderWAPModifyDomain(cur, p)
			}})
			body := w.Body.String()
			if err != nil || w.Code != 200 || !strings.HasPrefix(body, "top-prefix") || !strings.HasSuffix(body, "down-suffix") || !strings.Contains(body, "127.0.0.1") {
				t.Fatal(ver, pd, err, w.Code, body)
			}
			if pd {
				if strings.Contains(body, "value=\"gomod\"") || strings.Contains(body, "raw\"<b>.test") {
					t.Fatal("PD branch rendered local form", body)
				}
			} else {
				if !strings.Contains(body, "bbs/ModifyDomain.aspx") || !strings.Contains(body, "raw\"<b>.test") || !strings.Contains(body, "value=\"gomod\"") {
					t.Fatal("original form changed", body)
				}
				if ver == "1" && !strings.Contains(body, "$(domain7)") {
					t.Fatal(body)
				}
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		}
	}
}
