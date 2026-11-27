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

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPBaseSiteModifyWMLInfo(c *gin.Context) error {
	return f.serve(c)
}

func TestWAPBaseSiteInfoHTTPRouterRawMethodsAndCase(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	for _, path := range []string{"/admin/basesitemodifywmlinfo.aspx", "/Admin/BaseSiteModifyWMLInfo.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=gomod&sid=raw", strings.NewReader("sitename=%2Btest&action=other"))
			calls := 0
			flow := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || r.URL.Path != path || r.URL.RawQuery != "action=gomod&sid=raw" || string(body) != "sitename=%2Btest&action=other" {
					t.Fatal("request rewritten")
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("site-info-prefix")
				return errors.New("after prefix")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "site-info-prefix" {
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

func TestWAPBaseSiteInfoHTTPSharedFrameSessionAndLazyBindings(t *testing.T) {
	generated, rendered, resolves := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager DB")
	}}}
	s, err := auth.NewWAPBaseSiteModifyWMLInfoState(f.WAPSettings.GetAppString)
	if err != nil {
		t.Fatal(err)
	}
	h, w := bookAdminTransportHTTP()
	err = f.loadBaseSiteInfoHTTPWithHooks(h, s, &wapBaseSiteInfoHTTPHooks{
		Load: func(cur *auth.WAPBaseSiteModifyWMLInfoState, base auth.WAPHomepageSteps, p auth.WAPBaseSiteModifyWMLInfoPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 {
				t.Fatal("frame/session/eager DB", err, resolves)
			}
			v := reflect.ValueOf(p)
			for i := 0; i < v.NumField(); i++ {
				if v.Field(i).IsNil() {
					t.Fatal("missing page binding", v.Type().Field(i).Name)
				}
			}
			if !p.IsPending(repository.ErrWAPBaseSiteInfoStoragePending) || !p.IsPending(auth.ErrWAPBaseSiteModifyWMLInfoPending) {
				t.Fatal("pending save swallowed")
			}
			return nil
		},
		Render: func(cur *auth.WAPBaseSiteModifyWMLInfoState, p render.WAPBaseSiteModifyWMLInfoRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil || p.GetLang == nil || p.Response == nil || p.UserText == nil || p.UserNumber == nil || p.SiteVIP == nil || p.Int64Text == nil {
				t.Fatal("render binding/frame")
			}
			writer, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, writer(legacy.TextFromString("site-info-transport"))
		},
	})
	if err != nil || generated != 1 || rendered != 1 || resolves != 0 || w.Body.String() != "site-info-transport" {
		t.Fatal(err, generated, rendered, resolves, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPBaseSiteInfoHTTPFailedLoadSkipsRenderAndUnlocks(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() {})}
	s, _ := auth.NewWAPBaseSiteModifyWMLInfoState(f.WAPSettings.GetAppString)
	h, w := bookAdminTransportHTTP()
	failure := errors.New("category dependency")
	err := f.loadBaseSiteInfoHTTPWithHooks(h, s, &wapBaseSiteInfoHTTPHooks{
		Load: func(*auth.WAPBaseSiteModifyWMLInfoState, auth.WAPHomepageSteps, auth.WAPBaseSiteModifyWMLInfoPageSteps) error {
			_, _ = h.context.Writer.WriteString("kept-prefix")
			return failure
		},
		Render: func(*auth.WAPBaseSiteModifyWMLInfoState, render.WAPBaseSiteModifyWMLInfoRenderSteps) (bool, error) {
			t.Fatal("render after failed load")
			return false, nil
		},
	})
	if !errors.Is(err, failure) || w.Body.String() != "kept-prefix" {
		t.Fatal(err, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPBaseSiteInfoHTTPFreshProviderAndSavedSiteTypeOwner(t *testing.T) {
	fresh, saved := &repository.WAPBLLConnection{}, &repository.WAPBLLConnection{}
	var resolved []string
	f := LegacyFlow{WAPSettings: bookReplySettings(t), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		resolved = append(resolved, name.String())
		if name.String() == "constructor-instance" {
			return saved, nil
		}
		return fresh, nil
	}}}
	s, _ := auth.NewWAPBaseSiteModifyWMLInfoState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("constructor-instance"), nil })
	h, _ := bookAdminTransportHTTP()
	p := f.bindBaseSiteInfoPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBaseSiteModifyWMLInfoPageSteps{})
	owner, err := p.GetConnectionString(legacy.TextFromString("live-config"))
	if err != nil || owner != fresh || f.WAPBLL.LastSiteTypeInstance().String() != "" {
		t.Fatal("fresh resolution altered BLL static", owner, err)
	}
	b, err := p.NewSiteTypeBLL(s.InstanceName)
	if err != nil || f.WAPBLL.LastSiteTypeInstance().String() != "constructor-instance" || !reflect.DeepEqual(resolved, []string{"live-config", "constructor-instance"}) {
		t.Fatal(b, err, resolved)
	}
	if _, err := p.GetSiteTypes(b); !errors.Is(err, repository.ErrWAPBaseSiteInfoStoragePending) || len(resolved) != 2 {
		t.Fatal("saved provider was replaced or fake empty categories", err, resolved)
	}
	if _, err := p.ExecuteNonQuery(fresh, 1, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL), nil); !errors.Is(err, repository.ErrWAPBaseSiteInfoStoragePending) {
		t.Fatal("missing CommandDB was accepted", err)
	}
	if !baseSiteInfoNormalFlowVerified {
		t.Fatal("accepted normal save flow is still disabled")
	}
}

func TestWAPBaseSiteInfoHTTPAcceptedWriterReachesFreshOpen(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{}
	s, _ := auth.NewWAPBaseSiteModifyWMLInfoState(func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil })
	h, _ := bookAdminTransportHTTP()
	p := f.bindBaseSiteInfoPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBaseSiteModifyWMLInfoPageSteps{})
	// A closed fresh pool proves the enabled dispatcher reaches Open before
	// parameter planning rather than returning the rollout-pending sentinel.
	_, err = p.ExecuteNonQuery(&repository.WAPBLLConnection{CommandDB: db}, 1, nil, nil)
	if err == nil || errors.Is(err, repository.ErrWAPBaseSiteInfoStoragePending) || err.Error() != "sql: database is closed" {
		t.Fatal("fresh connection Open was bypassed", err)
	}
}

func TestWAPBaseSiteInfoHTTPPreservesCallbacksAndRawStringParameters(t *testing.T) {
	s, _ := auth.NewWAPBaseSiteModifyWMLInfoState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	h, _ := bookAdminTransportHTTP()
	var p auth.WAPBaseSiteModifyWMLInfoPageSteps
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
	bound := (LegacyFlow{}).bindBaseSiteInfoPage(context.Background(), s, h, auth.WAPHomepageSteps{}, p)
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
	bound = (LegacyFlow{}).bindBaseSiteInfoPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBaseSiteModifyWMLInfoPageSteps{})
	for _, raw := range []legacy.Text{nil, {}, legacy.TextFromString(" +0012 "), legacy.TextFromString("1.0"), {0xd800}} {
		name := legacy.TextFromString("@siteid")
		parameter, err := bound.NewStringParameter(name, raw)
		if err != nil || !reflect.DeepEqual(parameter.Name, name) || !reflect.DeepEqual(parameter.Value, raw) {
			t.Fatal("HTTP parsed or normalized inferred string", parameter, err)
		}
	}
}

func TestWAPBaseSiteInfoHTTPVIPAndCivilDateNoCache(t *testing.T) {
	for _, flag := range []legacy.Text{nil, {}, legacy.TextFromString("0"), legacy.TextFromString("01"), legacy.TextFromString("1")} {
		got, err := baseSiteInfoVIP(flag)
		want := ""
		if flag.String() == "1" {
			want = "<img src=\"/NetImages/vip.gif\" alt=\"VIP\"/>"
		}
		if err != nil || got == nil || got.String() != want {
			t.Fatal(flag, got, err)
		}
	}
	s, _ := auth.NewWAPBaseSiteModifyWMLInfoState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	h, _ := bookAdminTransportHTTP()
	p := (LegacyFlow{}).bindBaseSiteInfoPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBaseSiteModifyWMLInfoPageSteps{})
	m := auth.NewWAPUserModel()
	d, err := p.UserDate(m, "endTime")
	if err != nil || d.Ticks != 0 {
		t.Fatal("original MinValue changed", d, err)
	}
	if err := m.Set("endTime", time.Date(2028, 2, 3, 0, 1, 2, 0, time.FixedZone("civil", 8*3600))); err != nil {
		t.Fatal(err)
	}
	d, err = p.UserDate(m, "endTime")
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.DateText(d)
	if err != nil || got.String() != "2028-02-03" {
		t.Fatal("wrong format/timezone", got, err)
	}
}
