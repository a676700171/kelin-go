package httpapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/repository"
)

// NOTRUN. These cases enter the bound Site handler, not the LegacyFlow adapter.
func TestNativeAdminRegistrationSiteGinRouteSixModes(t *testing.T) {
	for mode := int32(0); mode <= 5; mode++ {
		for _, level := range []string{"00", "01"} {
			t.Run(fmt.Sprintf("mode%d/level%s", mode, level), func(t *testing.T) {
				store, cookie, _, fake, _, factory := nativeRegistrationSiteFixture(t, level)
				base, _, _, _, _ := nativeAdminSiteTestFixture(t)
				dependencies := base.dependencies
				dependencies.Sessions, dependencies.RegistrationPolicy = store, fake
				site, err := NewNativeAdminSite(dependencies)
				if err != nil {
					t.Fatal(err)
				}
				// Retain the fixture's direct Cookie operation factory and trace.
				site.factory = factory
				router := gin.New()
				if err := site.RegisterNativeRoutes(router); err != nil {
					t.Fatal(err)
				}
				fake.policy.Mode = mode
				response := nativeAdminSiteTestServe(router, nativeRegistrationSiteApprovedRequest(http.MethodGet, cookie, nil))
				if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), fmt.Sprintf(`<option value="%d" selected>`, mode)) || !reflect.DeepEqual(fake.trace, []string{"factory", "policy-read"}) {
					t.Fatal("bound Site GET did not preserve stored mode", response.Code, fake.trace)
				}
				fake.trace = nil
				form := nativeRegistrationForm()
				form.Set("isclose", fmt.Sprint(mode))
				response = nativeAdminSiteTestServe(router, nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form))
				if response.Code != 200 || fake.input.Mode != mode || !reflect.DeepEqual(fake.trace, []string{"factory", "request:action", "request:isclose", "request:remark", "policy-save"}) || !strings.Contains(response.Body.String(), "完整回读确认") {
					t.Fatal("bound Site POST switched handler or registration mode", response.Code, fake.trace, fake.input)
				}
			})
		}
	}
}

type nativeRegistrationSiteBrokenBody struct{}

func (nativeRegistrationSiteBrokenBody) Read([]byte) (int, error) {
	return 0, errors.New("private body read failure")
}
func (nativeRegistrationSiteBrokenBody) Close() error { return nil }

func TestNativeAdminRegistrationSiteMalformedBodiesDoNotReachFactory(t *testing.T) {
	for _, kind := range []string{"escape", "utf8", "duplicate-csrf", "case-alias", "missing-mode", "missing-remark", "missing-revision", "unknown-empty-key", "oversize", "body-error", "two-session-cookies"} {
		t.Run(kind, func(t *testing.T) {
			store, cookie, _, fake, _, factory := nativeRegistrationSiteFixture(t, "01")
			form := nativeRegistrationForm()
			request := nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form)
			switch kind {
			case "escape":
				request.Body = io.NopCloser(strings.NewReader("action=edit&csrf=%zz"))
			case "utf8":
				request.Body = io.NopCloser(strings.NewReader(form.Encode() + "&other=%ff"))
			case "duplicate-csrf":
				request.Body = io.NopCloser(strings.NewReader(form.Encode() + "&csrf=policy-token"))
			case "case-alias":
				request.Body = io.NopCloser(strings.NewReader(form.Encode() + "&CSRF=policy-token"))
			case "missing-mode", "missing-remark", "missing-revision":
				name := map[string]string{"missing-mode": "isclose", "missing-remark": "remark", "missing-revision": "revision"}[kind]
				form.Del(name)
				request = nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form)
			case "unknown-empty-key":
				request.Body = io.NopCloser(strings.NewReader(form.Encode() + "&=not-a-field"))
			case "oversize":
				request.Body = io.NopCloser(strings.NewReader(strings.Repeat("x", maxLegacyFormSize+1)))
			case "body-error":
				request.Body = nativeRegistrationSiteBrokenBody{}
			case "two-session-cookies":
				request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: cookie})
			}
			response, err := nativeRegistrationSiteServe(store, fake, factory, request)
			if err != nil || response.Status != 400 || len(fake.trace) != 0 || strings.Contains(string(response.Body), "private body read failure") || strings.Contains(string(response.Body), "stored details") {
				t.Fatal("malformed form reached direct factory or exposed config", kind, response.Status, err, fake.trace)
			}
		})
	}
}

type nativeRegistrationSiteResultStore struct {
	*nativeRegistrationControllerFixture
	change    func(*repository.NativeAdminRegistrationPolicy)
	readError error
}

func (f *nativeRegistrationSiteResultStore) Read(ctx context.Context, site int64) (repository.NativeAdminRegistrationPolicy, error) {
	policy, _ := f.nativeRegistrationControllerFixture.Read(ctx, site)
	if f.change != nil {
		f.change(&policy)
	}
	return policy, f.readError
}

func (f *nativeRegistrationSiteResultStore) Save(ctx context.Context, site int64, input repository.NativeAdminRegistrationPolicyInput) (repository.NativeAdminRegistrationPolicySaveResult, error) {
	result, err := f.nativeRegistrationControllerFixture.Save(ctx, site, input)
	if f.change != nil {
		f.change(&result.Policy)
	}
	return result, err
}

func TestNativeAdminRegistrationSiteReadAdmissionAndUnknownModeAreNotDefaults(t *testing.T) {
	for _, kind := range []string{"wrong-site", "missing-revision", "bad-revision", "read-error", "unknown-mode"} {
		t.Run(kind, func(t *testing.T) {
			store, cookie, _, fake, _, factory := nativeRegistrationSiteFixture(t, "01")
			backend := &nativeRegistrationSiteResultStore{nativeRegistrationControllerFixture: fake}
			want := 503
			switch kind {
			case "wrong-site":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.SiteID = 999 }
			case "missing-revision":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.Revision = "" }
			case "bad-revision":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.Revision = strings.Repeat("z", 64) }
			case "read-error":
				backend.readError = errors.New("private SQL read failure")
			case "unknown-mode":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.Mode = 6 }
				want = 200
			}
			response, err := nativeRegistrationSiteServe(store, backend, factory, nativeRegistrationSiteApprovedRequest(http.MethodGet, cookie, nil))
			body := string(response.Body)
			if err != nil || response.Status != want || !reflect.DeepEqual(fake.trace, []string{"factory", "policy-read"}) || strings.Contains(body, `<form name="f"`) || strings.Contains(body, "private SQL read failure") {
				t.Fatal("unadmitted policy became an editable default", response.Status, err, fake.trace)
			}
			if kind == "unknown-mode" && (!strings.Contains(body, "stored details") || !strings.Contains(body, "未识别的注册模式（6）")) {
				t.Fatal("unknown stored mode or original remark was silently replaced")
			}
		})
	}
}

func TestNativeAdminRegistrationSiteSavedEchoMustMatchSiteRevisionModeAndRemark(t *testing.T) {
	for _, kind := range []string{"wrong-site", "bad-revision", "wrong-mode", "wrong-remark", "null-remark"} {
		t.Run(kind, func(t *testing.T) {
			store, cookie, _, fake, _, factory := nativeRegistrationSiteFixture(t, "01")
			backend := &nativeRegistrationSiteResultStore{nativeRegistrationControllerFixture: fake}
			switch kind {
			case "wrong-site":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.SiteID = 999 }
			case "bad-revision":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.Revision = "not-a-revision" }
			case "wrong-mode":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.Mode = 3 }
			case "wrong-remark":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.Remark += " " }
			case "null-remark":
				backend.change = func(p *repository.NativeAdminRegistrationPolicy) { p.RemarkIsNull = true }
			}
			response, err := nativeRegistrationSiteServe(store, backend, factory, nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, nativeRegistrationForm()))
			body := string(response.Body)
			if err != nil || response.Status != 500 || !reflect.DeepEqual(fake.trace, []string{"factory", "request:action", "request:isclose", "request:remark", "policy-save"}) || strings.Contains(body, "完整回读确认") || strings.Contains(body, `<form name="f"`) {
				t.Fatal("unconfirmed echo was reported as saved or automatically reloaded", response.Status, err, fake.trace)
			}
		})
	}
}

func TestNativeAdminRegistrationSiteSaveStateAndErrorContract(t *testing.T) {
	for _, kind := range []string{"conflict", "invalid", "not-written", "unchanged", "unconfirmed-error-with-saved-state"} {
		t.Run(kind, func(t *testing.T) {
			store, cookie, _, fake, _, factory := nativeRegistrationSiteFixture(t, "01")
			want, reload := 503, true
			switch kind {
			case "conflict":
				fake.state, fake.failure = repository.NativeAdminRegistrationPolicyConflict, repository.ErrNativeAdminRegistrationPolicyConflict
				want = 409
			case "invalid":
				fake.state, fake.failure = repository.NativeAdminRegistrationPolicyNotWritten, repository.ErrNativeAdminRegistrationPolicyInvalid
				want = 400
			case "not-written":
				fake.state, fake.failure = repository.NativeAdminRegistrationPolicyNotWritten, errors.New("private SQL failure")
			case "unchanged":
				fake.state = repository.NativeAdminRegistrationPolicyUnchanged
				want, reload = 200, false
			case "unconfirmed-error-with-saved-state":
				fake.failure = repository.ErrNativeAdminRegistrationPolicyUnconfirmed
				want, reload = 500, false
			}
			response, err := nativeRegistrationSiteServe(store, fake, factory, nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, nativeRegistrationForm()))
			body := string(response.Body)
			if err != nil || response.Status != want || strings.Contains(strings.Join(fake.trace, ","), "policy-read") != reload || strings.Contains(body, "private SQL failure") || strings.Contains(body, "完整回读确认") {
				t.Fatal("save state/error contract lost", response.Status, err, fake.trace)
			}
			if kind == "unchanged" && !strings.Contains(body, "注册设置没有变化") {
				t.Fatal("unchanged was falsely reported as a new write")
			}
		})
	}
}
