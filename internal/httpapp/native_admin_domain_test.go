package httpapp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAdminDomainFake struct {
	root, current *auth.WAPAdminDomainModel
	trace         []string
	change        repository.NativeAdminDomainChange
	count         int32
	otherConflict bool
	failStage     string
	confirm       bool
	mutateOnError bool
	visibleWrong  bool
}

func (b *nativeAdminDomainFake) step(stage string) error {
	b.trace = append(b.trace, stage)
	if b.failStage == stage {
		return errors.New("controlled secret SQL/password failure")
	}
	return nil
}
func (b *nativeAdminDomainFake) Root(context.Context) (*auth.WAPAdminDomainModel, error) {
	return b.root, b.step("root")
}
func (b *nativeAdminDomainFake) Site(_ context.Context, siteID int64) (*auth.WAPAdminDomainModel, error) {
	if siteID != 7 {
		panic("untrusted site identity")
	}
	return b.current, b.step("site")
}
func (b *nativeAdminDomainFake) Count(_ context.Context, siteID int64) (int32, error) {
	if siteID != 7 {
		panic("untrusted site count")
	}
	return b.count, b.step("count")
}
func (b *nativeAdminDomainFake) Conflict(_ context.Context, siteID int64, _ legacy.Text) (bool, error) {
	if siteID != 7 {
		panic("untrusted conflict identity")
	}
	return b.otherConflict, b.step("conflict")
}
func (b *nativeAdminDomainFake) Save(_ context.Context, v repository.NativeAdminDomainChange) error {
	err := b.step("save")
	b.change = v
	if err == nil || b.mutateOnError {
		b.current = nil
		if len(v.Domain) != 0 {
			domain, _ := legacy.SQLVarCharCP936(v.Domain)
			b.current = &auth.WAPAdminDomainModel{ID: 17, SiteID: v.SiteID, Domain: domain, RealPath: legacy.TextFromString("http://" + domain.String() + "/?siteid=" + strconv.FormatInt(v.SiteID, 10)), Title: legacy.TextFromString(strconv.FormatInt(v.UserID, 10))}
			if b.visibleWrong {
				b.current.Domain = legacy.TextFromString("concurrent.test")
			}
		}
	}
	return err
}
func (b *nativeAdminDomainFake) Confirm(context.Context, repository.NativeAdminDomainChange) (bool, error) {
	return b.confirm, b.step("confirm")
}

func newNativeAdminDomainFixture(t *testing.T, level string) (LegacyFlow, string, *nativeAdminDomainFake) {
	t.Helper()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	cookie := "bbbbbbbbbbbbbbbbbbbbbbbb"
	s, _, err := store.Open(&cookie)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"Cache:ManagerLvl": level, "Cache:SiteId": "7", "Cache:UserID": "9", "NativeAdminDomain:CSRF": "domain-token"} {
		if !s.SetString(key, value) {
			t.Fatal("fixture session write failed")
		}
	}
	b := &nativeAdminDomainFake{root: &auth.WAPAdminDomainModel{ID: 1, Domain: legacy.TextFromString("root.test"), IsUseDNS: 1}, confirm: true}
	return LegacyFlow{Sessions: store}, cookie, b
}

func nativeAdminDomainRequest(method, query string, form url.Values, cookie string) *http.Request {
	r := httptest.NewRequest(method, "http://spoof.test/admin/domain.html"+query, strings.NewReader(form.Encode()))
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: cookie})
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func nativeAdminDomainForm(domain string) url.Values {
	return url.Values{"csrf": {"domain-token"}, "action": {"gomod"}, "domain": {domain}}
}

func nativeAdminDomainFixtureFactory(b *nativeAdminDomainFake) func(int64) (nativeAdminDomainServices, error) {
	return func(site int64) (nativeAdminDomainServices, error) {
		if site != 7 {
			panic("untrusted factory identity")
		}
		return nativeAdminDomainServices{
			Backend: b, Version: "2",
			Reset: func() error { return b.step("reset") },
			Normalize: func(v legacy.Text) (legacy.Text, error) {
				if err := b.step("normalize"); err != nil {
					return nil, err
				}
				v, err := (legacy.InputFilter{Manager: true}).WAP(v)
				if err != nil {
					return nil, err
				}
				return legacy.CLRLowerZhCN(v.Trim())
			},
			// Test-only ordinal fixture; production uses the loaded Go culture.
			IndexOf: func(a, v legacy.Text) (int, error) {
				if err := b.step("index"); err != nil {
					return -1, err
				}
				return strings.Index(a.String(), v.String()), nil
			},
		}, nil
	}
}

func TestNativeAdminDomainGETUsesStoredStateAndNeverSubmitsQuery(t *testing.T) {
	f, cookie, b := newNativeAdminDomainFixture(t, "01")
	b.current = &auth.WAPAdminDomainModel{ID: 17, SiteID: 7, Domain: legacy.TextFromString("stored.test"), RealPath: legacy.TextFromString("stored-path")}
	r := nativeAdminDomainRequest(http.MethodGet, "?action=gomod&domain=bad&siteid=999&userid=888", nil, cookie)
	r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.0.2.7"), Port: 8080}))
	response, err := f.serveNativeAdminDomain(context.Background(), r, nativeAdminDomainFixtureFactory(b))
	if err != nil || response.Status != 200 || !reflect.DeepEqual(b.trace, []string{"root", "site"}) {
		t.Fatalf("status=%d trace=%v err=%v", response.Status, b.trace, err)
	}
	for _, want := range []string{"stored.test", "stored-path", "192.0.2.7", `value="domain-token"`} {
		if !strings.Contains(string(response.Body), want) {
			t.Errorf("missing dynamic %q", want)
		}
	}
}

func TestNativeAdminDomainInsertUpdateUnbindAndSessionIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, domain string
		count        int32
	}{
		{"insert", " New.TEST ", 0}, {"update", " New.TEST ", 2}, {"unbind", "", 2}, {"unicode", "\u4e2d\U0001f600.TEST", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, cookie, b := newNativeAdminDomainFixture(t, "00")
			b.count = tc.count
			form := nativeAdminDomainForm(tc.domain)
			form.Set("siteid", "999")
			form.Set("userid", "888")
			r := nativeAdminDomainRequest(http.MethodPost, "?siteid=999&userid=888&domain=query", form, cookie)
			response, err := f.serveNativeAdminDomain(context.Background(), r, nativeAdminDomainFixtureFactory(b))
			if err != nil || response.Status != 200 || b.change.SiteID != 7 || b.change.UserID != 9 {
				t.Fatalf("status=%d change=%+v err=%v", response.Status, b.change, err)
			}
			want := []string{"reset", "normalize", "root", "index", "index", "index", "conflict"}
			if tc.domain != "" {
				want = append(want, "count")
			}
			want = append(want, "save", "site", "confirm")
			if !reflect.DeepEqual(b.trace, want) {
				t.Fatalf("trace=%v want=%v", b.trace, want)
			}
			if tc.domain == "" {
				if b.change.Domain == nil || b.change.Existing != 0 || !strings.Contains(string(response.Body), "绑定已解除") {
					t.Fatal("empty form did not unbind, or query domain replaced it")
				}
			} else if !strings.Contains(string(response.Body), "设置保存成功") || b.change.Existing != tc.count {
				t.Fatal("not confirmed or wrong update/insert branch")
			}
		})
	}
}

func TestNativeAdminDomainRejectedRequestsNeverAcquireBackend(t *testing.T) {
	for _, tc := range []struct {
		name, level, method, query, contentType string
		form                                    url.Values
		want                                    int
	}{
		{"guest", "", "POST", "", "", nativeAdminDomainForm("new.test"), 302},
		{"member", "02", "POST", "", "", nativeAdminDomainForm("new.test"), 302},
		{"editor", "03", "GET", "", "", nil, 302},
		{"moderator", "04", "GET", "", "", nil, 302},
		{"unknown", "99", "GET", "", "", nil, 302},
		{"csrf query", "01", "POST", "?csrf=domain-token", "", url.Values{"action": {"gomod"}, "domain": {"new.test"}}, 403},
		{"csrf wrong", "01", "POST", "", "", url.Values{"csrf": {"wrong"}, "action": {"gomod"}, "domain": {"new.test"}}, 403},
		{"field missing", "01", "POST", "?domain=query", "", url.Values{"csrf": {"domain-token"}, "action": {"gomod"}}, 400},
		{"bad action", "01", "POST", "", "", url.Values{"csrf": {"domain-token"}, "action": {"delete"}, "domain": {""}}, 400},
		{"multipart", "01", "POST", "", "multipart/form-data; boundary=x", nativeAdminDomainForm("new.test"), 415},
		{"json", "01", "POST", "", "application/json", nativeAdminDomainForm("new.test"), 415},
		{"method", "01", "PUT", "", "", nativeAdminDomainForm("new.test"), 405},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, cookie, b := newNativeAdminDomainFixture(t, tc.level)
			r := nativeAdminDomainRequest(tc.method, tc.query, tc.form, cookie)
			if tc.contentType != "" {
				r.Header.Set("Content-Type", tc.contentType)
			}
			response, err := f.serveNativeAdminDomain(context.Background(), r, func(int64) (nativeAdminDomainServices, error) {
				t.Fatal("backend acquired before admission")
				return nativeAdminDomainServices{}, nil
			})
			if err != nil || response.Status != tc.want || len(b.trace) != 0 {
				t.Fatalf("status=%d trace=%v err=%v", response.Status, b.trace, err)
			}
			if response.Status == 302 && strings.Contains(response.Header.Get("Location"), ".aspx") {
				t.Fatal("old redirect")
			}
		})
	}
	for _, key := range []string{"Cache:SiteId", "Cache:UserID"} {
		f, cookie, _ := newNativeAdminDomainFixture(t, "01")
		s, _, _ := f.Sessions.Open(&cookie)
		s.SetString(key, "0")
		response, err := f.serveNativeAdminDomain(context.Background(), nativeAdminDomainRequest("GET", "?siteid=7&userid=9", nil, cookie), func(int64) (nativeAdminDomainServices, error) {
			t.Fatal("invalid identity reached backend")
			return nativeAdminDomainServices{}, nil
		})
		if err != nil || response.Status != 302 {
			t.Fatal("invalid session ID accepted", response.Status, err)
		}
	}
}

func TestNativeAdminDomainConflictClosedAndIncompleteDependenciesStopSave(t *testing.T) {
	for _, tc := range []struct {
		name, domain string
		setup        func(*nativeAdminDomainFake)
		want         int
	}{
		{"root conflict", "sub.root.test", func(*nativeAdminDomainFake) {}, 409},
		{"first root split", "sub.a.test", func(b *nativeAdminDomainFake) { b.root.Domain = legacy.TextFromString("a.test|b.test|c.test") }, 409},
		{"second root split", "sub.b.test", func(b *nativeAdminDomainFake) { b.root.Domain = legacy.TextFromString("a.test|b.test|c.test") }, 409},
		{"third root ignored", "sub.c.test", func(b *nativeAdminDomainFake) { b.root.Domain = legacy.TextFromString("a.test|b.test|c.test") }, 200},
		{"empty root still conflict", "", func(b *nativeAdminDomainFake) { b.root.Domain = legacy.Text{} }, 409},
		{"other site", "new.test", func(b *nativeAdminDomainFake) { b.otherConflict = true }, 409},
		{"closed", "new.test", func(b *nativeAdminDomainFake) { b.root.IsUseDNS = 0 }, 403},
		{"nil root", "new.test", func(b *nativeAdminDomainFake) { b.root = nil }, 404},
		{"bad root id", "new.test", func(b *nativeAdminDomainFake) { b.root.ID = 5 }, 404},
		{"negative count", "new.test", func(b *nativeAdminDomainFake) { b.count = -1 }, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, cookie, b := newNativeAdminDomainFixture(t, "01")
			tc.setup(b)
			response, err := f.serveNativeAdminDomain(context.Background(), nativeAdminDomainRequest("POST", "", nativeAdminDomainForm(tc.domain), cookie), nativeAdminDomainFixtureFactory(b))
			if err != nil || response.Status != tc.want {
				t.Fatalf("status=%d trace=%v err=%v", response.Status, b.trace, err)
			}
			if tc.want != 200 && strings.Contains(strings.Join(b.trace, ","), "save") {
				t.Fatal("conflict/disabled/error branch wrote")
			}
		})
	}
	for _, dependency := range []string{"backend", "reset", "normalize", "index", "factory"} {
		f, cookie, b := newNativeAdminDomainFixture(t, "01")
		factory := func(site int64) (nativeAdminDomainServices, error) {
			s, _ := nativeAdminDomainFixtureFactory(b)(site)
			switch dependency {
			case "backend":
				s.Backend = nil
			case "reset":
				s.Reset = nil
			case "normalize":
				s.Normalize = nil
			case "index":
				s.IndexOf = nil
			case "factory":
				return s, ErrCompatibilityPending
			}
			return s, nil
		}
		response, err := f.serveNativeAdminDomain(context.Background(), nativeAdminDomainRequest("POST", "", nativeAdminDomainForm("new.test"), cookie), factory)
		if err != nil || response.Status != 503 || len(b.trace) != 0 {
			t.Fatal(dependency, response.Status, err, b.trace)
		}
	}
}

func TestNativeAdminDomainFailureNeverClaimsSuccessAndRereadsUncertainWrite(t *testing.T) {
	for _, tc := range []struct {
		stage string
		want  int
	}{{"reset", 503}, {"normalize", 400}, {"root", 500}, {"index", 503}, {"conflict", 503}, {"count", 500}, {"save", 500}, {"site", 500}, {"confirm", 500}} {
		t.Run(tc.stage, func(t *testing.T) {
			f, cookie, b := newNativeAdminDomainFixture(t, "01")
			b.failStage, b.mutateOnError = tc.stage, true
			response, err := f.serveNativeAdminDomain(context.Background(), nativeAdminDomainRequest("POST", "", nativeAdminDomainForm("new.test"), cookie), nativeAdminDomainFixtureFactory(b))
			if err != nil || response.Status != tc.want || strings.Contains(string(response.Body), "设置保存成功") || strings.Contains(string(response.Body), "secret SQL/password") {
				t.Fatalf("stage=%s status=%d trace=%v err=%v", tc.stage, response.Status, b.trace, err)
			}
			if tc.stage == "save" && (!strings.Contains(string(response.Body), "不代表回滚") || !strings.Contains(string(response.Body), "new.test") || b.trace[len(b.trace)-1] != "site") {
				t.Fatal("uncertain write was not reread")
			}
		})
	}
	for _, visibleWrong := range []bool{false, true} {
		f, cookie, b := newNativeAdminDomainFixture(t, "01")
		b.confirm, b.visibleWrong = visibleWrong, visibleWrong
		response, err := f.serveNativeAdminDomain(context.Background(), nativeAdminDomainRequest("POST", "", nativeAdminDomainForm("new.test"), cookie), nativeAdminDomainFixtureFactory(b))
		if err != nil || response.Status != 409 || strings.Contains(string(response.Body), "设置保存成功") {
			t.Fatal("unconfirmed or visibly mismatched state accepted", response.Status, err)
		}
	}
}

func TestNativeAdminDomainVersionControlsDisplayNotNewWritePermission(t *testing.T) {
	f, cookie, b := newNativeAdminDomainFixture(t, "01")
	factory := func(site int64) (nativeAdminDomainServices, error) {
		s, err := nativeAdminDomainFixtureFactory(b)(site)
		s.Version = "0"
		return s, err
	}
	response, err := f.serveNativeAdminDomain(context.Background(), nativeAdminDomainRequest("GET", "", nil, cookie), factory)
	if err != nil || response.Status != 200 || strings.Contains(string(response.Body), "<form") {
		t.Fatal("original version presentation changed", response.Status, err)
	}
	response, err = f.serveNativeAdminDomain(context.Background(), nativeAdminDomainRequest("POST", "", nativeAdminDomainForm("new.test"), cookie), factory)
	if err != nil || response.Status != 200 || !strings.Contains(string(response.Body), "设置保存成功") {
		t.Fatal("version added an unsupported submit restriction", response.Status, err)
	}
}

func TestNativeAdminDomainServerIPNeverTrustsHostOrProxyHeader(t *testing.T) {
	for _, value := range []any{nil, "192.0.2.8", (*net.TCPAddr)(nil), &net.TCPAddr{}, &net.TCPAddr{IP: net.IP{1, 2, 3}}, &net.UnixAddr{Name: "socket", Net: "unix"}} {
		r := nativeAdminDomainRequest("GET", "", nil, "")
		r.Header.Set("X-Forwarded-For", "192.0.2.8")
		if value != nil {
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, value))
		}
		if ip := nativeAdminDomainServerIP(r); ip != "" {
			t.Fatal("fabricated accepted address", value, ip)
		}
	}
}
