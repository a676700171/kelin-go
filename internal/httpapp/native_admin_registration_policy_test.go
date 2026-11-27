package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeRegistrationControllerFixture struct {
	policy      repository.NativeAdminRegistrationPolicy
	flag        legacy.Text
	trace       []string
	input       repository.NativeAdminRegistrationPolicyInput
	state       repository.NativeAdminRegistrationPolicySaveState
	failure     error
	badReadback bool
}

func (f *nativeRegistrationControllerFixture) Read(_ context.Context, site int64) (repository.NativeAdminRegistrationPolicy, error) {
	if site != 7 {
		panic("untrusted site read")
	}
	f.trace = append(f.trace, "policy-read")
	return f.policy, nil
}
func (f *nativeRegistrationControllerFixture) Save(_ context.Context, site int64, input repository.NativeAdminRegistrationPolicyInput) (repository.NativeAdminRegistrationPolicySaveResult, error) {
	if site != 7 {
		panic("untrusted site write")
	}
	f.trace = append(f.trace, "policy-save")
	f.input = input
	f.policy.Mode, f.policy.Remark = input.Mode, input.Remark
	if f.badReadback {
		f.policy.Remark = "different"
	}
	return repository.NativeAdminRegistrationPolicySaveResult{State: f.state, Policy: f.policy, WriteAttempted: true}, f.failure
}
func (f *nativeRegistrationControllerFixture) VisitAdminOperation(_ context.Context, k auth.NativeAdminOperationKey) error {
	if k.SiteID != 7 || k.UserID != 9 || k.IP != "192.0.2.1" {
		panic("untrusted authorization key")
	}
	f.trace = append(f.trace, "visit")
	return nil
}
func (f *nativeRegistrationControllerFixture) ReadAdminOperationFlag(context.Context, auth.NativeAdminOperationKey) (legacy.Text, error) {
	f.trace = append(f.trace, "flag-read")
	return f.flag, nil
}
func (f *nativeRegistrationControllerFixture) AppendAdminOperationApproval(_ context.Context, _ auth.NativeAdminOperationKey, old legacy.Text) (bool, error) {
	f.trace = append(f.trace, "approval-append")
	f.flag = legacy.TextFromString(old.String() + "ADMPASS,")
	return true, nil
}

func newNativeRegistrationController(t *testing.T, approved bool) (LegacyFlow, string, *nativeRegistrationControllerFixture, nativeAdminRegistrationPolicyFactory) {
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
	for key, value := range map[string]string{"Cache:ManagerLvl": "01", "Cache:SiteId": "7", "Cache:UserID": "9", "NativeAdminRegistrationPolicy:CSRF": "policy-token"} {
		if !s.SetString(key, value) {
			t.Fatal("session fixture write failed")
		}
	}
	fake := &nativeRegistrationControllerFixture{policy: repository.NativeAdminRegistrationPolicy{SiteID: 7, Exists: true, RecordID: 1, Mode: 3, Remark: "stored details", Revision: strings.Repeat("a", 64)}, flag: legacy.Text{}, state: repository.NativeAdminRegistrationPolicySaved}
	if approved {
		fake.flag = legacy.TextFromString("CPASS,ADMPASS,")
	}
	factory := func(_ context.Context, site, user int64, _ *http.Request) (nativeAdminRegistrationPolicyServices, error) {
		if site != 7 || user != 9 {
			panic("untrusted factory identity")
		}
		fake.trace = append(fake.trace, "factory")
		return nativeAdminRegistrationPolicyServices{
			Backend:       fake,
			Identity:      &auth.NativeAdminOperationIdentity{SiteID: site, UserID: user, ManagerLevel: legacy.TextFromString("01"), Password: legacy.TextFromString(legacy.MD5("pass"))},
			Authorization: auth.NativeAdminOperationService{Store: fake, CheckCode: legacy.Text{}, IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }},
			Normalize:     func(v legacy.Text) (legacy.Text, error) { return (legacy.InputFilter{Manager: true}).WAP(v) },
		}, nil
	}
	return LegacyFlow{Sessions: store}, cookie, fake, factory
}

func nativeRegistrationRequest(method, query, cookie string, form url.Values) *http.Request {
	r := httptest.NewRequest(method, "http://fixture.test/admin/sms_close.html"+query, strings.NewReader(form.Encode()))
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: cookie})
	r.RemoteAddr = "192.0.2.1:4321"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func nativeRegistrationForm() url.Values {
	return url.Values{"action": {"edit"}, "csrf": {"policy-token"}, "isclose": {"4"}, "remark": {"new <details>"}, "revision": {strings.Repeat("a", 64)}}
}

func TestNativeAdminRegistrationControllerRequiresRealPasswordBeforeReading(t *testing.T) {
	f, cookie, fake, factory := newNativeRegistrationController(t, false)
	r := nativeRegistrationRequest(http.MethodGet, "?needpassword=pass&action=edit&isclose=2", cookie, nil)
	response, err := f.serveNativeAdminRegistrationPolicy(context.Background(), r, factory)
	if err != nil || response.Status != 200 || !reflect.DeepEqual(fake.trace, []string{"factory", "visit", "flag-read"}) {
		t.Fatal(response.Status, err, fake.trace)
	}
	if !strings.Contains(string(response.Body), `name="needpassword"`) || strings.Contains(string(response.Body), "stored details") || strings.Contains(string(response.Body), `name="isclose"`) {
		t.Fatal("unauthorized configuration exposure")
	}
	fake.trace = nil
	form := url.Values{"action": {"authorize"}, "csrf": {"policy-token"}, "needpassword": {"pass"}}
	response, err = f.serveNativeAdminRegistrationPolicy(context.Background(), nativeRegistrationRequest(http.MethodPost, "", cookie, form), factory)
	if err != nil || response.Status != 200 || !reflect.DeepEqual(fake.trace, []string{"factory", "visit", "flag-read", "approval-append", "policy-read"}) {
		t.Fatal(response.Status, err, fake.trace)
	}
	if !strings.Contains(string(response.Body), "stored details") || !strings.Contains(string(response.Body), `name="revision"`) || strings.Contains(string(response.Body), "name=\"needpassword\"") {
		t.Fatal("authorized configuration not displayed")
	}
}

func TestNativeAdminRegistrationControllerSaveUsesAuthenticatedSiteAndOriginalRevision(t *testing.T) {
	f, cookie, fake, factory := newNativeRegistrationController(t, true)
	form := nativeRegistrationForm()
	form.Set("siteid", "999")
	form.Set("userid", "999")
	response, err := f.serveNativeAdminRegistrationPolicy(context.Background(), nativeRegistrationRequest(http.MethodPost, "?revision=other&isclose=2&remark=query", cookie, form), factory)
	if err != nil || response.Status != 200 || fake.input.Mode != 4 || fake.input.Revision != strings.Repeat("a", 64) || fake.input.Remark != "new &lt;details&gt;" {
		t.Fatal(response.Status, err, fake.input)
	}
	if !reflect.DeepEqual(fake.trace, []string{"factory", "visit", "flag-read", "policy-save"}) || !strings.Contains(string(response.Body), "完整回读确认") {
		t.Fatal(fake.trace, string(response.Body))
	}
}

func TestNativeAdminRegistrationControllerRejectsIncompleteOrInvalidFormBeforeEffects(t *testing.T) {
	for _, tc := range []string{"csrf", "action", "revision", "remark", "isclose", "content-type"} {
		t.Run(tc, func(t *testing.T) {
			f, cookie, fake, factory := newNativeRegistrationController(t, true)
			form := nativeRegistrationForm()
			form.Del(tc)
			r := nativeRegistrationRequest(http.MethodPost, "?"+tc+"=query", cookie, form)
			if tc == "content-type" {
				r.Header.Set("Content-Type", "application/json")
			}
			response, err := f.serveNativeAdminRegistrationPolicy(context.Background(), r, factory)
			if err != nil || response.Status < 400 || len(fake.trace) != 0 {
				t.Fatal(response.Status, err, fake.trace)
			}
		})
	}
}

func TestNativeAdminRegistrationControllerSaveFailureNeverReportsSuccess(t *testing.T) {
	for _, tc := range []struct {
		name    string
		state   repository.NativeAdminRegistrationPolicySaveState
		failure error
		bad     bool
		status  int
	}{
		{"conflict", repository.NativeAdminRegistrationPolicyConflict, repository.ErrNativeAdminRegistrationPolicyConflict, false, 409},
		{"invalid", repository.NativeAdminRegistrationPolicyNotWritten, repository.ErrNativeAdminRegistrationPolicyInvalid, false, 400},
		{"unknown write", repository.NativeAdminRegistrationPolicyUnconfirmed, errors.New("private SQL secret"), false, 500},
		{"bad readback", repository.NativeAdminRegistrationPolicySaved, nil, true, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, cookie, fake, factory := newNativeRegistrationController(t, true)
			fake.state, fake.failure, fake.badReadback = tc.state, tc.failure, tc.bad
			response, err := f.serveNativeAdminRegistrationPolicy(context.Background(), nativeRegistrationRequest(http.MethodPost, "", cookie, nativeRegistrationForm()), factory)
			if err != nil || response.Status != tc.status || strings.Contains(string(response.Body), "完整回读确认") || strings.Contains(string(response.Body), "private SQL secret") {
				t.Fatal(response.Status, err)
			}
			if tc.state == repository.NativeAdminRegistrationPolicyUnconfirmed && strings.Contains(strings.Join(fake.trace, ","), "policy-read") {
				t.Fatal("unconfirmed write triggered automatic reload/resubmit")
			}
		})
	}
}
