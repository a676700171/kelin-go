package httpapp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	nethtml "golang.org/x/net/html"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type nativeDefaultsControllerFixture struct {
	defaults                   repository.NativeAdminDefaults
	flag                       legacy.Text
	trace                      []string
	input                      auth.NativeAdminDefaultsInput
	revision                   string
	state                      repository.NativeAdminDefaultsSaveState
	readErr, saveErr, visitErr error
	badReadback, noWrite       bool
	approvalUnconfirmed        bool
}

func nativeDefaultsDirectSession(t *testing.T, flow LegacyFlow, cookie string) *ASPNETSession {
	t.Helper()
	session, _, err := flow.Sessions.Open(&cookie)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	if !setAdminSession(session, &auth.UserModel{SiteID: 7, UserID: 9, ManagerLevel: "01"}) || !session.SetString("Cache:SID", "fixture-native-sid") || !session.SetAdminMenu(nil) {
		t.Fatal("fixture session failed")
	}
	generation, err := nativeAdminBeginLoginAttempt(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := nativeAdminPublishLoginProof(session, generation, 7, 9, "01", "fixture-native-sid"); err != nil {
		t.Fatal(err)
	}
	return session
}

func TestNativeAdminDefaultsDirectControllerRejectsCacheWithoutCompletedProof(t *testing.T) {
	f, cookie, fake, factory := newNativeDefaultsController(t, "67", true)
	response, err := serveNativeAdminDefaultsPage(context.Background(), nativeDefaultsControllerRequest(http.MethodGet, "", cookie, nil), fake, factory, func(r *http.Request) (*adminPageContext, error) {
		return openNativeAdminPage(f.Sessions, r)
	}, true)
	if err != nil || response.Status != http.StatusFound || response.Header.Get("Location") != "/admin/login.html" || len(fake.trace) != 0 {
		t.Fatal("cache-only request reached real storage", response.Status, err, fake.trace)
	}
}

func TestNativeAdminDefaultsDirectControllerRevokesFreshRoleDriftBeforeAuthorization(t *testing.T) {
	f, cookie, fake, oldFactory := newNativeDefaultsController(t, "67", true)
	session := nativeDefaultsDirectSession(t, f, cookie)
	factory := func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
		services, err := oldFactory(ctx, siteID, userID, r)
		services.Identity.ManagerLevel = legacy.TextFromString("04")
		return services, err
	}
	response, err := serveNativeAdminDefaultsPage(context.Background(), nativeDefaultsControllerRequest(http.MethodGet, "", cookie, nil), fake, factory, func(r *http.Request) (*adminPageContext, error) {
		return openNativeAdminPage(f.Sessions, r)
	}, true)
	defer session.LockRequest()()
	_, _, proof := nativeAdminLoginIdentity(session)
	if err != nil || response.Status != http.StatusFound || proof || !reflect.DeepEqual(fake.trace, []string{"factory"}) {
		t.Fatal("role drift retained authority or reached effects", response.Status, err, fake.trace, proof)
	}
}

func TestNativeAdminDefaultsDirectControllerCookiePasswordSaveAndReadback(t *testing.T) {
	f, cookie, fake, oldFactory := newNativeDefaultsController(t, "67", false)
	nativeDefaultsDirectSession(t, f, cookie)
	factory := func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
		services, err := oldFactory(ctx, siteID, userID, r)
		services.Authorization = nativeAdminCookieOperation{Request: r, IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, Gate: auth.NativeMemberPasswordGate{
			CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.Text{}, Now: func() (time.Time, error) { return time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai()), nil },
		}}
		return services, err
	}
	serve := func(r *http.Request) (Response, error) {
		return serveNativeAdminDefaultsPage(context.Background(), r, fake, factory, func(r *http.Request) (*adminPageContext, error) { return openNativeAdminPage(f.Sessions, r) }, true)
	}
	challenge, err := serve(nativeDefaultsControllerRequest(http.MethodGet, "", cookie, nil))
	if err != nil || challenge.Status != 200 || !strings.Contains(string(challenge.Body), `name="needpassword"`) || !reflect.DeepEqual(fake.trace, []string{"factory"}) {
		t.Fatal("cookie gate did not precede defaults read", challenge.Status, err, fake.trace)
	}
	fake.trace = nil
	approved, err := serve(nativeDefaultsControllerRequest(http.MethodPost, "", cookie, url.Values{"action": {"authorize"}, "csrf": {"defaults-token"}, "needpassword": {"pass"}}))
	if err != nil || approved.Status != 200 || !strings.Contains(string(approved.Body), "stored-details") || !reflect.DeepEqual(fake.trace, []string{"factory", "defaults-read"}) {
		t.Fatal("direct authorization used old flag/Visit or did not read", approved.Status, err, fake.trace)
	}
	cookies := (&http.Response{Header: approved.Header}).Cookies()
	if len(cookies) != 1 || cookies[0].Name != "GET9" {
		t.Fatal("authorization cookie was not emitted")
	}
	fake.trace = nil
	r := nativeDefaultsControllerRequest(http.MethodPost, "?par32=ignored", cookie, nativeDefaultsControllerForm(fake))
	r.AddCookie(cookies[0])
	saved, err := serve(r)
	if err != nil || saved.Status != 200 || !strings.Contains(string(saved.Body), "完整回读确认") || !reflect.DeepEqual(fake.trace, []string{"factory", "defaults-read", "defaults-save"}) || fake.input.Params[64].String() != "server-only-par64" {
		t.Fatal("direct save or opaque slot/readback changed", saved.Status, err, fake.trace)
	}
}

func (f *nativeDefaultsControllerFixture) VisitAdminOperation(_ context.Context, key auth.NativeAdminOperationKey) error {
	if key.SiteID != 7 || key.UserID != 9 || key.IP != "192.0.2.1" {
		panic("untrusted authorization key")
	}
	f.trace = append(f.trace, "visit")
	return f.visitErr
}

func (f *nativeDefaultsControllerFixture) ReadAdminOperationFlag(context.Context, auth.NativeAdminOperationKey) (legacy.Text, error) {
	f.trace = append(f.trace, "flag-read")
	return f.flag, nil
}

func (f *nativeDefaultsControllerFixture) AppendAdminOperationApproval(_ context.Context, _ auth.NativeAdminOperationKey, old legacy.Text) (bool, error) {
	f.trace = append(f.trace, "approval-append")
	if f.approvalUnconfirmed {
		return false, nil
	}
	f.flag = append(slices.Clone(old), legacy.TextFromString("ADMPASS,")...)
	return true, nil
}

func (f *nativeDefaultsControllerFixture) Read(_ context.Context, siteID int64) (repository.NativeAdminDefaults, error) {
	if siteID != 7 {
		panic("untrusted defaults read")
	}
	f.trace = append(f.trace, "defaults-read")
	return f.defaults, f.readErr
}

func (f *nativeDefaultsControllerFixture) Save(_ context.Context, siteID int64, revision string, input auth.NativeAdminDefaultsInput) (repository.NativeAdminDefaultsSaveResult, error) {
	if siteID != 7 {
		panic("untrusted defaults save")
	}
	f.trace = append(f.trace, "defaults-save")
	f.input, f.revision = input, revision
	version, params, err := nativeDefaultsControllerExpected(f.defaults.Protocol, input)
	if err != nil {
		panic(err)
	}
	view := f.defaults
	view.Version, view.Params = version, params
	if f.state != repository.NativeAdminDefaultsUnchanged {
		view.Revision = strings.Repeat("b", 64)
	}
	if f.badReadback {
		view.Params[32] = legacy.TextFromString("unexpected target")
		fields := strings.Split(view.Version.String(), "|")
		fields[32] = view.Params[32].String()
		view.Version = legacy.TextFromString(strings.Join(fields, "|"))
	}
	attempted := f.state == repository.NativeAdminDefaultsSaved || f.state == repository.NativeAdminDefaultsConflict || f.state == repository.NativeAdminDefaultsUnconfirmed
	return repository.NativeAdminDefaultsSaveResult{State: f.state, Defaults: view, WriteAttempted: attempted && !f.noWrite}, f.saveErr
}

func newNativeDefaultsController(t *testing.T, protocol string, approved bool) (LegacyFlow, string, *nativeDefaultsControllerFixture, nativeAdminOperationFactory) {
	t.Helper()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	cookie := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, _, err := store.Open(&cookie)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"Cache:ManagerLvl": "01", "Cache:SiteId": "7", "Cache:UserID": "9", "NativeAdminDefaults:CSRF": "defaults-token"} {
		if !session.SetString(key, value) {
			t.Fatal("session fixture write failed")
		}
	}
	var input auth.NativeAdminDefaultsInput
	for i := range input.Params {
		input.Params[i] = legacy.Text{}
	}
	input.Params[32] = legacy.TextFromString("stored-details")
	input.Params[64] = legacy.TextFromString("server-only-par64")
	version, params, err := nativeDefaultsControllerExpected(protocol, input)
	if err != nil {
		t.Fatal(err)
	}
	fake := &nativeDefaultsControllerFixture{defaults: repository.NativeAdminDefaults{SiteID: 7, OwnerID: 7, Protocol: protocol, Supported: true, Revision: strings.Repeat("a", 64), Version: version, Params: params}, flag: legacy.Text{}, state: repository.NativeAdminDefaultsSaved}
	if approved {
		fake.flag = legacy.TextFromString("CPASS,ADMPASS,")
	}
	factory := func(_ context.Context, siteID, userID int64, _ *http.Request) (nativeAdminOperationServices, error) {
		if siteID != 7 || userID != 9 {
			panic("untrusted operation factory")
		}
		fake.trace = append(fake.trace, "factory")
		return nativeAdminOperationServices{
			Identity: &auth.NativeAdminOperationIdentity{SiteID: 7, UserID: 9, ManagerLevel: legacy.TextFromString("01"), Password: legacy.TextFromString(legacy.MD5("pass"))},
			Authorization: auth.NativeAdminOperationService{Store: fake, CheckCode: legacy.Text{}, IndexOf: func(a, b legacy.Text) (int, error) {
				return strings.Index(a.String(), b.String()), nil
			}},
			Normalize: func(v legacy.Text) (legacy.Text, error) { return (legacy.InputFilter{Manager: true}).WAP(v) },
			MoneyName: "site-coins",
		}, nil
	}
	return LegacyFlow{Sessions: store}, cookie, fake, factory
}

func nativeDefaultsControllerRequest(method, query, cookie string, form url.Values) *http.Request {
	r := httptest.NewRequest(method, "http://fixture.test/admin/sitedefaults.html"+query, strings.NewReader(form.Encode()))
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: cookie})
	r.RemoteAddr = "192.0.2.1:4321"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func nativeDefaultsControllerForm(fake *nativeDefaultsControllerFixture) url.Values {
	form := url.Values{"action": {"gomod"}, "csrf": {"defaults-token"}, "revision": {fake.defaults.Revision}}
	for i := 0; i < nativeDefaultsControllerFields(fake.defaults.Protocol); i++ {
		if fake.defaults.Protocol == "67" && i == 64 {
			continue
		}
		form.Set("par"+strconv.Itoa(i), html.UnescapeString(fake.defaults.Params[i].String()))
	}
	form.Set("par32", "new details")
	return form
}

func nativeDefaultsControllerSetParam(fake *nativeDefaultsControllerFixture, field int, value string) {
	fake.defaults.Params[field] = legacy.TextFromString(value)
	fields := strings.Split(fake.defaults.Version.String(), "|")
	fields[field] = value
	fake.defaults.Version = legacy.TextFromString(strings.Join(fields, "|"))
}

func TestNativeAdminDefaultsControllerPasswordBeforeReadAndQueryIgnored(t *testing.T) {
	f, cookie, fake, factory := newNativeDefaultsController(t, "67", false)
	response, err := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodGet, "?action=authorize&needpassword=pass&par32=query", cookie, nil), fake, factory)
	if err != nil || response.Status != 200 || !reflect.DeepEqual(fake.trace, []string{"factory", "visit", "flag-read"}) {
		t.Fatal(response.Status, err, fake.trace)
	}
	body := string(response.Body)
	if !strings.Contains(body, `name="needpassword"`) || strings.Contains(body, "stored-details") || strings.Contains(body, `name="par32"`) {
		t.Fatal("defaults exposed before durable operation authorization")
	}
	fake.trace = nil
	form := url.Values{"action": {"authorize"}, "csrf": {"defaults-token"}, "needpassword": {"pass"}}
	response, err = f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodPost, "", cookie, form), fake, factory)
	if err != nil || response.Status != 200 || !reflect.DeepEqual(fake.trace, []string{"factory", "visit", "flag-read", "approval-append", "defaults-read"}) || !strings.Contains(string(response.Body), "stored-details") {
		t.Fatal(response.Status, err, fake.trace)
	}
	if strings.Contains(string(response.Body), `name="needpassword"`) || strings.Contains(string(response.Body), "server-only-par64") {
		t.Fatal("authorized defaults exposed password or server-only parameter")
	}
}

func TestNativeAdminDefaultsControllerBothProtocolsUseTrustedScopeAndExactReadback(t *testing.T) {
	for _, protocol := range []string{"33", "67"} {
		t.Run(protocol, func(t *testing.T) {
			f, cookie, fake, factory := newNativeDefaultsController(t, protocol, true)
			fake.defaults.ForceAudit = true
			read, readErr := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodGet, "", cookie, nil), fake, factory)
			body := string(read.Body)
			if readErr != nil || read.Status != 200 {
				t.Fatal("forced-audit read failed", read.Status, readErr)
			}
			if protocol == "33" && !strings.Contains(body, `name="par30" value="1"`) {
				t.Fatal("old protocol did not display forced audit")
			}
			if protocol == "67" {
				_, selectBody, _ := strings.Cut(body, `name="par30">`)
				selectBody, _, _ = strings.Cut(selectBody, "</select>")
				if !strings.Contains(selectBody, `<option value="1" selected>`) {
					t.Fatal("new protocol did not select forced audit")
				}
			}
			fake.trace = nil
			form := nativeDefaultsControllerForm(fake)
			form.Set("siteid", "999")
			form.Set("userid", "999")
			form.Set("par30", "0")
			form.Set("par64", "forged")
			form.Set("par5", "1000001")
			response, err := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodPost, "?revision=other&par32=query", cookie, form), fake, factory)
			if err != nil || response.Status != 200 || fake.revision != strings.Repeat("a", 64) || fake.input.Params[32].String() != "new details" || !fake.input.ForceAudit {
				t.Fatal(response.Status, err, fake.revision)
			}
			if !reflect.DeepEqual(fake.trace, []string{"factory", "visit", "flag-read", "defaults-read", "defaults-save"}) || !strings.Contains(string(response.Body), "完整回读确认") || response.Header.Get("Cache-Control") != "no-store" {
				t.Fatal("unexpected operation order or success response", fake.trace)
			}
			if protocol == "67" && fake.input.Params[64].String() != "server-only-par64" {
				t.Fatal("client par64 replaced the current server value")
			}
			if protocol == "33" && fake.input.Params[33] != nil {
				t.Fatal("old protocol was expanded to 67")
			}
			if !strings.Contains(string(response.Body), `name="revision" value="`+strings.Repeat("b", 64)+`"`) {
				t.Fatal("complete reread revision is absent from native form")
			}
		})
	}
}

func TestNativeAdminDefaultsControllerRejectsMalformedFormBeforeEffects(t *testing.T) {
	for _, scenario := range []string{"csrf", "action", "revision", "par7", "content-type", "method"} {
		t.Run(scenario, func(t *testing.T) {
			f, cookie, fake, factory := newNativeDefaultsController(t, "67", true)
			form := nativeDefaultsControllerForm(fake)
			form.Del(scenario)
			r := nativeDefaultsControllerRequest(http.MethodPost, "?"+scenario+"=query", cookie, form)
			if scenario == "content-type" {
				r.Header.Set("Content-Type", "application/json")
			}
			if scenario == "method" {
				r.Method = http.MethodPut
			}
			response, err := f.serveNativeAdminDefaults(context.Background(), r, fake, factory)
			if err != nil || response.Status < 400 || len(fake.trace) != 0 {
				t.Fatal("invalid/query-only input reached authorization/store", response.Status, err, fake.trace)
			}
		})
	}
}

func TestNativeAdminDefaultsControllerRejectsMissingExtendedFieldAndStaleRevision(t *testing.T) {
	for _, scenario := range []string{"par66", "stale_revision", "NUL", "single_line_LF", "invalid_int32"} {
		t.Run(scenario, func(t *testing.T) {
			f, cookie, fake, factory := newNativeDefaultsController(t, "67", true)
			form := nativeDefaultsControllerForm(fake)
			status := 400
			switch scenario {
			case "par66":
				form.Del("par66")
			case "stale_revision":
				form.Set("revision", strings.Repeat("f", 64))
				status = 409
			case "NUL":
				form.Set("par32", "new\x00details")
			case "single_line_LF":
				form.Set("par32", "new\ndetails")
			case "invalid_int32":
				form.Set("par8", "2147483648")
			}
			response, err := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodPost, "?par66=0", cookie, form), fake, factory)
			if err != nil || response.Status != status || !reflect.DeepEqual(fake.trace, []string{"factory", "visit", "flag-read", "defaults-read"}) || strings.Contains(string(response.Body), "完整回读确认") {
				t.Fatal(response.Status, err, fake.trace)
			}
		})
	}
}

func TestNativeAdminDefaultsControllerUnsupportedAndLossyControlsReadOnly(t *testing.T) {
	for _, scenario := range []string{"unknown_protocol", "NUL_text", "CR_text", "LF_text", "NUL_hidden", "NUL_server64", "LF_hidden", "33_textarea_LF", "33_textarea_first_LF", "33_textarea_CR"} {
		t.Run(scenario, func(t *testing.T) {
			protocol, field, value, writable := "67", 32, "bad\x00value", false
			switch scenario {
			case "unknown_protocol":
				protocol = "67"
			case "CR_text":
				value = "bad\rvalue"
			case "LF_text":
				value = "bad\nvalue"
			case "NUL_hidden":
				field = 10
			case "NUL_server64":
				field, writable = 64, true
			case "LF_hidden":
				field, value, writable = 10, "hidden\nvalue", true
			case "33_textarea_LF":
				protocol, field, value, writable = "33", 10, "first\nsecond", true
			case "33_textarea_first_LF":
				protocol, field, value = "33", 10, "\nfirst"
			case "33_textarea_CR":
				protocol, field, value = "33", 10, "first\rsecond"
			}
			f, cookie, fake, factory := newNativeDefaultsController(t, protocol, true)
			if scenario == "unknown_protocol" {
				fake.defaults.Protocol, fake.defaults.Supported = "unknown", false
				fake.readErr = auth.ErrNativeAdminDefaultsUnsupported
			} else {
				nativeDefaultsControllerSetParam(fake, field, value)
			}
			response, err := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodGet, "", cookie, nil), fake, factory)
			body := string(response.Body)
			submit := "<button type=\"submit\">"
			if protocol == "67" {
				submit = "<input type=\"submit\" class=\"btn\" value=\"保 存\">"
			}
			if err != nil || response.Status != 200 || !reflect.DeepEqual(fake.trace, []string{"factory", "visit", "flag-read", "defaults-read"}) {
				t.Fatal(response.Status, err, fake.trace)
			}
			if strings.Contains(body, "server-only-par64") || strings.Contains(body, "完整回读确认") {
				t.Fatal("read-only page leaked server value or fabricated save")
			}
			if writable {
				if !strings.Contains(body, submit) {
					t.Fatal("lossless/server-only value incorrectly disabled saving")
				}
			} else if strings.Contains(body, submit) {
				t.Fatal("unknown/lossy data still offers save")
			}
		})
	}
}

func TestNativeAdminDefaultsControllerFailureNeverReportsOrRetriesSuccess(t *testing.T) {
	for _, scenario := range []string{"conflict", "invalid", "unconfirmed", "saved_with_error", "bad_readback", "saved_without_write", "unchanged", "authorization_failure"} {
		t.Run(scenario, func(t *testing.T) {
			f, cookie, fake, factory := newNativeDefaultsController(t, "67", true)
			form := nativeDefaultsControllerForm(fake)
			status := 500
			switch scenario {
			case "conflict":
				fake.state, fake.saveErr, status = repository.NativeAdminDefaultsConflict, repository.ErrNativeAdminDefaultsConflict, 409
			case "invalid":
				fake.state, fake.saveErr, status = repository.NativeAdminDefaultsNotWritten, repository.ErrNativeAdminDefaultsInvalid, 400
			case "unconfirmed":
				fake.state, fake.saveErr = repository.NativeAdminDefaultsUnconfirmed, errors.New("private SQL secret")
			case "saved_with_error":
				fake.saveErr = errors.New("private SQL secret")
			case "bad_readback":
				fake.badReadback = true
			case "saved_without_write":
				fake.noWrite = true
			case "unchanged":
				fake.state, status = repository.NativeAdminDefaultsUnchanged, 200
				form.Set("par32", "stored-details")
			case "authorization_failure":
				fake.visitErr, status = errors.New("private Visit secret"), 503
			}
			response, err := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodPost, "", cookie, form), fake, factory)
			if err != nil || response.Status != status || strings.Contains(string(response.Body), "完整回读确认") || strings.Contains(string(response.Body), "private ") {
				t.Fatal(response.Status, err, fake.trace)
			}
			if strings.Count(strings.Join(fake.trace, ","), "defaults-read") > 1 || strings.Count(strings.Join(fake.trace, ","), "defaults-save") > 1 {
				t.Fatal("failure caused automatic reread/retry", fake.trace)
			}
			if scenario == "authorization_failure" && strings.Contains(strings.Join(fake.trace, ","), "defaults-read") {
				t.Fatal("failed Visit still reached settings")
			}
		})
	}
}

func TestNativeAdminDefaultsController33RevisionIsOptionalAndEscapedInRenderer(t *testing.T) {
	p := render.AdminSiteSettingsPage{Title: "defaults", Action: "/admin/sitedefaults.html", Token: "token"}
	if strings.Contains(render.AdminSiteSettings(p), `name="revision"`) {
		t.Fatal("old callers unexpectedly gained a revision field")
	}
	p.Revision = `revision'"<unsafe>`
	body := render.AdminSiteSettings(p)
	if !strings.Contains(body, `name="revision"`) || strings.Contains(body, `<unsafe>`) || strings.Contains(body, `value="revision'"`) {
		t.Fatal("optional revision absent or not escaped")
	}
}

func TestNativeAdminDefaultsControllerAuthorizationFailuresNeverReadParameters(t *testing.T) {
	for _, scenario := range []string{"wrong_password", "empty_password", "approval_unconfirmed", "missing_flag", "wrong_identity", "locked", "login_required", "missing_factory"} {
		t.Run(scenario, func(t *testing.T) {
			f, cookie, fake, factory := newNativeDefaultsController(t, "67", false)
			form := url.Values{"action": {"authorize"}, "csrf": {"defaults-token"}, "needpassword": {"pass"}}
			status := 503
			switch scenario {
			case "wrong_password":
				form.Set("needpassword", "wrong")
				status = 403
			case "empty_password":
				form.Set("needpassword", "")
				status = 200
			case "approval_unconfirmed":
				fake.approvalUnconfirmed = true
			case "missing_flag":
				fake.flag = nil
			case "missing_factory":
				factory = nil
			default:
				original := factory
				factory = func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
					services, err := original(ctx, siteID, userID, r)
					if scenario == "wrong_identity" {
						services.Identity.UserID = 999
					} else if scenario == "locked" {
						services.Identity.LockUser = 1
					} else {
						services.Identity = nil
					}
					return services, err
				}
				status = 403
				if scenario == "login_required" {
					status = 302
				}
			}
			response, err := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodPost, "", cookie, form), fake, factory)
			trace, body := strings.Join(fake.trace, ","), string(response.Body)
			if err != nil || response.Status != status || strings.Contains(trace, "defaults-read") || strings.Contains(trace, "defaults-save") || strings.Contains(body, "stored-details") || strings.Contains(body, "完整回读确认") {
				t.Fatal("failed authorization reached parameters", response.Status, err, trace)
			}
			if scenario == "login_required" && response.Header.Get("Location") != "/admin/login.html" {
				t.Fatal("login-required did not use direct native login")
			}
		})
	}
}

func TestNativeAdminDefaultsControllerServerPar64NeverUsesHTMLRoundtrip(t *testing.T) {
	for _, value := range []string{"server-only-par64\x00", "server-only-par64\U0001f600\r\n"} {
		t.Run(strconv.Itoa(len(value)), func(t *testing.T) {
			f, cookie, fake, factory := newNativeDefaultsController(t, "67", true)
			nativeDefaultsControllerSetParam(fake, 64, value)
			form := nativeDefaultsControllerForm(fake)
			form.Set("par64", "forged-value")
			response, err := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodPost, "?par64=query-value", cookie, form), fake, factory)
			if err != nil || response.Status != 200 || fake.input.Params[64].String() != value || strings.Contains(string(response.Body), "server-only-par64") || strings.Contains(string(response.Body), `name="par64"`) {
				t.Fatal("server-only field passed through HTML/client form", response.Status, err)
			}
		})
	}
}

func TestNativeAdminDefaultsControllerRenderedFieldContractMatchesProtocol(t *testing.T) {
	for _, protocol := range []string{"33", "67"} {
		t.Run(protocol, func(t *testing.T) {
			f, cookie, fake, factory := newNativeDefaultsController(t, protocol, true)
			response, err := f.serveNativeAdminDefaults(context.Background(), nativeDefaultsControllerRequest(http.MethodGet, "", cookie, nil), fake, factory)
			if err != nil || response.Status != 200 {
				t.Fatal(response.Status, err)
			}
			root, err := nethtml.Parse(strings.NewReader(string(response.Body)))
			if err != nil {
				t.Fatal(err)
			}
			controls := map[string]int{}
			var visit func(*nethtml.Node)
			visit = func(node *nethtml.Node) {
				if node.Type == nethtml.ElementNode && (node.Data == "input" || node.Data == "select" || node.Data == "textarea") {
					for _, attr := range node.Attr {
						if attr.Key == "name" {
							controls[attr.Val]++
						}
					}
				}
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					visit(child)
				}
			}
			visit(root)
			for field := 0; field < 67; field++ {
				want := 0
				if field < nativeDefaultsControllerFields(protocol) && !(protocol == "67" && field == 64) {
					want = 1
				}
				if controls["par"+strconv.Itoa(field)] != want {
					t.Fatalf("protocol %s par%d controls = %d, want %d", protocol, field, controls["par"+strconv.Itoa(field)], want)
				}
			}
			for _, name := range []string{"action", "csrf", "revision"} {
				if controls[name] != 1 {
					t.Fatalf("protocol %s missing/duplicate control %s", protocol, name)
				}
			}
		})
	}
}
