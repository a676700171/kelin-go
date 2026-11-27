package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeRegistrationHTTPPage() NativeRegistrationPage {
	t := legacy.TextFromString
	return NativeRegistrationPage{Context: frontend.PageContext{SiteID: "500", ClassID: "0", SiteName: "fixture", Lang: "2"}, Site: &auth.SiteInfo{UserID: 500, SiteID: 500, SiteName: "fixture", MailServerPassWord: "0", MaxPerPageContent: 20}, Access: NativeMemberLoginAllowed, IP: "127.0.0.1", Ver: t("2"), CS: t("0"), Lang: t("2"), MyUA: t("0"), Width: t("240"), Referral: t("")}
}
func nativeRegistrationHTTPInput() auth.NativeRegistrationInput {
	t := legacy.TextFromString
	return auth.NativeRegistrationInput{Username: t("fixture"), Nickname: t("fixture"), Password: t("private-password"), Email: t("a@b"), Mobile: t("13"), Sex: t("0"), Code: t("5555"), CodeSource: t("55555"), Invitation: t(""), Referral: t("")}
}
func nativeRegistrationHTTPSession(t *testing.T) *ASPNETSession {
	t.Helper()
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	return session
}
func TestNativeRegistrationTextChallengeUsesRealSession(t *testing.T) {
	session := nativeRegistrationHTTPSession(t)
	defer session.LockRequest()()
	page := nativeRegistrationHTTPPage().Context
	provider := NativeRegistrationCaptchaProvider{Nonce: func() (int, error) { return 55555, nil }}
	challenge, err := provider.IssueRegistrationCaptcha(context.Background(), auth.NativeRegistrationPolicy{}, page, session)
	if err != nil || challenge.Text != "5555" || challenge.Source != "55555" || challenge.Image != nil {
		t.Fatal(challenge, err)
	}
	ok, err := provider.MatchRegistrationCaptcha(context.Background(), auth.NativeRegistrationPolicy{}, page, session, nativeRegistrationHTTPInput())
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := provider.ConsumeRegistrationCaptcha(context.Background(), page, session); err != nil {
		t.Fatal(err)
	}
	if ok, err := provider.MatchRegistrationCaptcha(context.Background(), auth.NativeRegistrationPolicy{}, page, session, nativeRegistrationHTTPInput()); ok || err != nil {
		t.Fatal(ok, err)
	}
}
func TestNativeRegistrationChallengeRejectsDifferentSiteOrSubmittedSource(t *testing.T) {
	session := nativeRegistrationHTTPSession(t)
	defer session.LockRequest()()
	page := nativeRegistrationHTTPPage().Context
	provider := NativeRegistrationCaptchaProvider{Nonce: func() (int, error) { return 55555, nil }}
	if _, err := provider.IssueRegistrationCaptcha(context.Background(), auth.NativeRegistrationPolicy{}, page, session); err != nil {
		t.Fatal(err)
	}
	in := nativeRegistrationHTTPInput()
	in.CodeSource = legacy.TextFromString("55556")
	if ok, _ := provider.MatchRegistrationCaptcha(context.Background(), auth.NativeRegistrationPolicy{}, page, session, in); ok {
		t.Fatal("client challenge replaced real challenge")
	}
	page.SiteID = "501"
	if ok, _ := provider.MatchRegistrationCaptcha(context.Background(), auth.NativeRegistrationPolicy{}, page, session, nativeRegistrationHTTPInput()); ok {
		t.Fatal("challenge crossed selected site")
	}
}
func TestNativeRegistrationStaleHandleCannotConsumeFreshChallengeOrCSRF(t *testing.T) {
	old := nativeRegistrationHTTPSession(t)
	old.store.mu.Lock()
	old.store.entries[old.id] = &aspnetSessionEntry{values: make(map[string]legacy.Text)}
	old.store.mu.Unlock()
	id := old.ID()
	fresh, emit, err := old.store.Open(&id)
	if err != nil || emit || fresh.entry == old.entry {
		t.Fatal(err)
	}
	defer fresh.LockRequest()()
	page := nativeRegistrationHTTPPage().Context
	provider := NativeRegistrationCaptchaProvider{Nonce: func() (int, error) { return 55555, nil }}
	if _, err := provider.IssueRegistrationCaptcha(context.Background(), auth.NativeRegistrationPolicy{}, page, fresh); err != nil {
		t.Fatal(err)
	}
	token, err := nativeRegistrationCSRF(fresh, page)
	if err != nil {
		t.Fatal(err)
	}
	if nativeRegistrationSessionDelete(old, nativeRegistrationCSRFKey(page), nativeRegistrationChallengeKey(page), "CheckCode") {
		t.Fatal("old handle consumed fresh generation")
	}
	if !nativeRegistrationCSRFValid(fresh, page, token) {
		t.Fatal("old handle deleted fresh CSRF")
	}
}

type nativeRegistrationImageFixture struct{ fail bool }

func (nativeRegistrationImageFixture) RegistrationImageReady(int64) bool { return true }
func (f nativeRegistrationImageFixture) NativeRegistrationImageURL(_ context.Context, source string, mode int64) (frontend.BookViewImage, error) {
	if f.fail {
		return frontend.BookViewImage{}, errors.New("fixture image descriptor failure")
	}
	return frontend.BookViewImage{URL: "/admin/public-captcha.gif?r=" + source, Alt: "fixture"}, nil
}
func TestNativeRegistrationImageDescriptorFailureDoesNotInventSessionCode(t *testing.T) {
	session := nativeRegistrationHTTPSession(t)
	defer session.LockRequest()()
	provider := NativeRegistrationCaptchaProvider{Nonce: func() (int, error) { return 55555, nil }, Images: nativeRegistrationImageFixture{fail: true}}
	_, err := provider.IssueRegistrationCaptcha(context.Background(), auth.NativeRegistrationPolicy{ImageCaptcha: true}, nativeRegistrationHTTPPage().Context, session)
	if err == nil {
		t.Fatal("fixture failed prerequisite hidden")
	}
	if code, ok := session.GetString("CheckCode"); ok {
		t.Fatal("registration GET eagerly manufactured image Session code", code, ok)
	}
}
func TestNativeRegistrationImageFormWaitsForActualImageRequestSessionCode(t *testing.T) {
	session := nativeRegistrationHTTPSession(t)
	defer session.LockRequest()()
	page := nativeRegistrationHTTPPage().Context
	provider := NativeRegistrationCaptchaProvider{Nonce: func() (int, error) { return 55555, nil }, Images: nativeRegistrationImageFixture{}}
	policy := auth.NativeRegistrationPolicy{ImageCaptcha: true}
	if _, err := provider.IssueRegistrationCaptcha(context.Background(), policy, page, session); err != nil {
		t.Fatal(err)
	}
	in := nativeRegistrationHTTPInput()
	in.Code = legacy.TextFromString("1234")
	if ok, err := provider.MatchRegistrationCaptcha(context.Background(), policy, page, session, in); ok || err != nil {
		t.Fatal("unfetched image was accepted", ok, err)
	}
	// Simulate only the subsequent native image request's already-owned
	// Session write; bitmap/HTTP integration belongs to the parent's producer.
	if !session.SetString("CheckCode", "1234") {
		t.Fatal("image request fixture could not set code")
	}
	if ok, err := provider.MatchRegistrationCaptcha(context.Background(), policy, page, session, in); !ok || err != nil {
		t.Fatal(ok, err)
	}
}
func TestNativeRegistrationImageArithmeticReadinessIsExplicit(t *testing.T) {
	p := NativeRegistrationCaptchaProvider{Nonce: func() (int, error) { return 55555, nil }, Images: nativeRegistrationImageFixture{}}
	if p.RegistrationCaptchaReady(auth.NativeRegistrationPolicy{ImageCaptcha: true, CaptchaMode: 2}) {
		t.Fatal("missing latest arithmetic admitted")
	}
	p.Arithmetic = func(legacy.Text, string) (int64, error) { return 10, nil }
	if !p.RegistrationCaptchaReady(auth.NativeRegistrationPolicy{ImageCaptcha: true, CaptchaMode: 2}) {
		t.Fatal("bound arithmetic ignored")
	}
}
func TestNativeRegistrationRequestRejectsDuplicateAndForeignFields(t *testing.T) {
	for _, query := range []string{"siteid=500&siteid=500", "SITEID=500&siteid=500", "notallowed=1"} {
		r := httptest.NewRequest(http.MethodGet, frontend.RegistrationPath+"?"+query, nil)
		if _, err := nativePublicRegistrationRequest(r); err == nil {
			t.Fatal(query)
		}
	}
	r := httptest.NewRequest(http.MethodPost, frontend.RegistrationPath+"?siteid=500", strings.NewReader("siteid=500"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := nativePublicRegistrationRequest(r); err == nil {
		t.Fatal("cross-scope duplicate admitted")
	}
}
func TestNativeRegistrationRequestRejectsNonFormBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, frontend.RegistrationPath, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	if _, err := nativePublicRegistrationRequest(r); err == nil {
		t.Fatal("JSON alias admitted")
	}
}
func TestNativeRegistrationMailContainsPrivateDataOnlyInMailObject(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "https://site.example.invalid"+frontend.RegistrationPath, nil)
	mail, err := nativeRegistrationMail(r, nativeRegistrationHTTPPage(), nativeRegistrationHTTPInput(), 777, true)
	if err != nil || !strings.Contains(mail.HTML, "private-password") || !strings.Contains(mail.HTML, "action=checkuser") || strings.Contains(mail.HTML, ".aspx") {
		t.Fatal(mail, err)
	}
	if _, err := nativeRegistrationMailMessage(NativeRegistrationMailReceipt{State: "raw SMTP error with password"}); err == nil {
		t.Fatal("raw SMTP string admitted as public message")
	}
}
func TestNativeRegistrationOriginalVersion56Destinations(t *testing.T) {
	for _, value := range []string{"", "1", "2", "0", "01", "nonnumeric"} {
		page := nativeRegistrationHTTPPage()
		parts := make([]string, 57)
		parts[56] = value
		page.Site.Version = strings.Join(parts, "|")
		target, err := nativeRegistrationAutoTarget(page)
		if err != nil {
			t.Fatal(err)
		}
		want := ""
		if value == "" || value == "1" || value == "nonnumeric" {
			want = frontend.MyFilePath + "?siteid=500"
		}
		if value == "2" {
			want = frontend.HomepagePath + "?siteid=500"
		}
		if target != want {
			t.Fatal(value, target, want)
		}
	}
	if nativeRegistrationArrayValue("short", 56) != "" {
		t.Fatal("GetSiteDefault zero fallback replaced getArryString")
	}
}

type nativeRegistrationSIDFixture struct {
	confirm bool
	calls   int
	digest  legacy.Text
}

func (f *nativeRegistrationSIDFixture) StoreMemberLoginSID(_ context.Context, site, id int64, digest legacy.Text) (bool, error) {
	f.calls++
	f.digest = digest
	return f.confirm, nil
}
func TestNativeRegistrationAutoLoginNeedsConfirmedSIDBeforeSession(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		session := nativeRegistrationHTTPSession(t)
		defer session.LockRequest()()
		sid := &nativeRegistrationSIDFixture{confirm: confirmed}
		s := NativeRegistrationService{SIDStore: sid, Nonce: func() (int, error) { return 5000, nil }, Now: func() time.Time { return time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC) }}
		page := nativeRegistrationHTTPPage()
		r := httptest.NewRequest(http.MethodGet, "https://site.example.invalid"+frontend.RegistrationPath, nil)
		progress := &NativeRegistrationError{}
		cookie, target, err := s.registrationAutoLogin(context.Background(), r, page, session, nativeRegistrationHTTPInput(), 777, progress)
		if !confirmed {
			if err == nil || cookie != "" || progress.SIDConfirmed || progress.SessionChanged {
				t.Fatal(cookie, target, err, progress)
			}
			if _, exists := session.GetString("check_userid"); exists {
				t.Fatal("unconfirmed SID changed Session")
			}
			continue
		}
		if err != nil || cookie == "" || target != frontend.MyFilePath+"?siteid=500" || !progress.SIDConfirmed || !progress.SessionChanged {
			t.Fatal(cookie, target, err, progress)
		}
		if user, ok := session.GetString("check_userid"); !ok || user != "777" {
			t.Fatal(user, ok)
		}
		if len(sid.digest) != 16 || sid.calls != 1 {
			t.Fatal(sid)
		}
	}
}

type nativeRegistrationSourceFixture struct {
	page  NativeRegistrationPage
	calls int
}

func (f *nativeRegistrationSourceFixture) PrepareNativeRegistrationPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeRegistrationPage, error) {
	f.calls++
	return f.page, nil
}

type nativeRegistrationStoreFixture struct {
	policy                   auth.NativeRegistrationPolicy
	created, activated, caps int
	writes                   repository.NativeRegistrationWriteResult
	writeErr                 error
}

func (f *nativeRegistrationStoreFixture) ReadNativeRegistrationPolicy(context.Context, int64) (auth.NativeRegistrationPolicy, error) {
	return f.policy, nil
}
func (f *nativeRegistrationStoreFixture) CheckNativeRegistrationCapabilities(context.Context, repository.RegistrationInput, *auth.SiteInfo, bool) error {
	f.caps++
	return nil
}
func (f *nativeRegistrationStoreFixture) CreateNativeRegistration(context.Context, repository.RegistrationInput, *auth.SiteInfo, bool) (repository.NativeRegistrationWriteResult, error) {
	f.created++
	return f.writes, f.writeErr
}
func (f *nativeRegistrationStoreFixture) CheckNativeRegistrationActivationCapabilities(context.Context) error {
	return nil
}
func (f *nativeRegistrationStoreFixture) ActivateNativeRegistration(context.Context, int64, int64, legacy.Text) (repository.NativeRegistrationActivation, error) {
	f.activated++
	return repository.NativeRegistrationActivation{}, nil
}
func (*nativeRegistrationStoreFixture) RegistrationCodeUserID(context.Context, string) (int64, error) {
	return 0, nil
}
func (*nativeRegistrationStoreFixture) UserActionSeconds(context.Context, int64, int64, string) (int64, error) {
	return 0, nil
}
func (*nativeRegistrationStoreFixture) RegistrationNameExists(context.Context, string) (bool, error) {
	return false, nil
}
func (*nativeRegistrationStoreFixture) RegistrationNicknameExists(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (*nativeRegistrationStoreFixture) RegistrationEmailExists(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (*nativeRegistrationStoreFixture) RegistrationDailyIPCount(context.Context, string) (int64, error) {
	return 0, nil
}

type nativeRegistrationMailFixture struct {
	calls int
	state string
	last  NativeRegistrationMail
}

func (*nativeRegistrationMailFixture) RegistrationMailReady() bool { return true }
func (f *nativeRegistrationMailFixture) SendNativeRegistrationMail(_ context.Context, mail NativeRegistrationMail) (NativeRegistrationMailReceipt, error) {
	f.calls++
	f.last = mail
	state := f.state
	if state == "" {
		state = "ACCEPTED"
	}
	return NativeRegistrationMailReceipt{State: state}, nil
}
func nativeRegistrationServiceFixture(t *testing.T, mode int64) (NativeRegistrationService, *nativeRegistrationStoreFixture, *nativeRegistrationSourceFixture, *nativeRegistrationMailFixture) {
	t.Helper()
	session := nativeRegistrationHTTPSession(t)
	interval := "0"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_CheckIPTime": &interval})
	if err != nil {
		t.Fatal(err)
	}
	store := &nativeRegistrationStoreFixture{policy: auth.NativeRegistrationPolicy{Mode: mode}, writes: repository.NativeRegistrationWriteResult{UserID: 777, UserCommitted: true, Complete: true, Mutations: []repository.NativeRegistrationMutation{{Stage: "user", Attempted: true, Confirmed: true}}}}
	source := &nativeRegistrationSourceFixture{page: nativeRegistrationHTTPPage()}
	mail := &nativeRegistrationMailFixture{}
	return NativeRegistrationService{Pages: source, Store: store, Sessions: session.store, Settings: settings, Matching: auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}, Captcha: NativeRegistrationCaptchaProvider{Nonce: func() (int, error) { return 55555, nil }}, Mailer: mail, SIDStore: &nativeRegistrationSIDFixture{confirm: true}, Nonce: func() (int, error) { return 5000, nil }, Now: time.Now}, store, source, mail
}
func TestNativeRegistrationModeFiveMissingTerminalPresenterHasNoFormOrWrite(t *testing.T) {
	s, store, source, _ := nativeRegistrationServiceFixture(t, 5)
	result, err := s.LoadRegistrationPage(context.Background(), httptest.NewRequest(http.MethodGet, frontend.RegistrationPath+"?siteid=500", nil))
	if err != nil || result.Status != http.StatusServiceUnavailable || result.View.Outcome != frontend.RegistrationPending || result.View.Form != nil || store.created != 0 || source.calls != 1 {
		t.Fatal(result, err, store, source)
	}
}
func TestNativeRegistrationNormalCreationRedirectSkipsOKTemplateMail(t *testing.T) {
	s, store, source, mail := nativeRegistrationServiceFixture(t, 0)
	first, err := s.LoadRegistrationPage(context.Background(), httptest.NewRequest(http.MethodGet, frontend.RegistrationPath+"?siteid=500", nil))
	if err != nil || first.View.Form == nil {
		t.Fatal(first, err)
	}
	fields := url.Values{"tousername": {"fixture"}, "tonickname": {"fixture"}, "topassword": {"private-password"}, "toemail": {"a@b"}, "tosex": {"0"}, "codecheck": {"5555"}}
	for _, field := range first.View.Form.HiddenFields {
		fields.Set(field.Name, field.Value)
	}
	r := httptest.NewRequest(http.MethodPost, frontend.RegistrationPath, strings.NewReader(fields.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, raw := range first.SetCookies {
		response := &http.Response{Header: http.Header{"Set-Cookie": []string{raw}}}
		for _, cookie := range response.Cookies() {
			r.AddCookie(cookie)
		}
	}
	result, err := s.LoadRegistrationPage(context.Background(), r)
	if err != nil || result.Status != http.StatusFound || result.RedirectURL != frontend.MyFilePath+"?siteid=500" || !reflect.DeepEqual(result.View, frontend.RegistrationView{}) || store.created != 1 || mail.calls != 0 || source.calls != 2 {
		t.Fatal(result, err, store, mail, source)
	}
}

func nativeRegistrationPOSTFixture(t *testing.T, s NativeRegistrationService) *http.Request {
	t.Helper()
	first, err := s.LoadRegistrationPage(context.Background(), httptest.NewRequest(http.MethodGet, frontend.RegistrationPath+"?siteid=500", nil))
	if err != nil || first.View.Form == nil {
		t.Fatal(first, err)
	}
	fields := url.Values{"tousername": {"fixture"}, "tonickname": {"fixture"}, "topassword": {"private-password"}, "toemail": {"a@b"}, "tosex": {"0"}, "codecheck": {"5555"}}
	for _, field := range first.View.Form.HiddenFields {
		fields.Set(field.Name, field.Value)
	}
	r := httptest.NewRequest(http.MethodPost, frontend.RegistrationPath, strings.NewReader(fields.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, raw := range first.SetCookies {
		response := &http.Response{Header: http.Header{"Set-Cookie": []string{raw}}}
		for _, cookie := range response.Cookies() {
			r.AddCookie(cookie)
		}
	}
	return r
}

type nativeRegistrationActivationFailurePresenter struct{}

func (nativeRegistrationActivationFailurePresenter) PresentNativeRegistrationActivation(_ context.Context, page frontend.PageContext, out repository.NativeRegistrationActivation) (frontend.RegistrationResult, error) {
	if out.Activated {
		return frontend.RegistrationResult{}, errors.New("fixture only presents invalid activation")
	}
	return frontend.RegistrationResult{Status: http.StatusForbidden, View: frontend.RegistrationView{PageContext: page, Outcome: frontend.RegistrationDenied, Message: "fixture invalid activation", ReturnLinks: nativeRegistrationReturnLinks(page)}}, nil
}
func TestNativeRegistrationModeFiveCreationHasMailButNoAutoLogin(t *testing.T) {
	s, store, _, mail := nativeRegistrationServiceFixture(t, 5)
	s.Activation = nativeRegistrationActivationFailurePresenter{}
	sid := &nativeRegistrationSIDFixture{confirm: true}
	s.SIDStore = sid
	result, err := s.LoadRegistrationPage(context.Background(), nativeRegistrationPOSTFixture(t, s))
	if err != nil || result.RedirectURL != "" || result.Status != http.StatusOK || result.View.Outcome != frontend.RegistrationCreated || result.View.Receipt == nil || !result.View.Receipt.ActivationRequired || result.View.Receipt.Continue != nil || result.View.Form != nil || mail.calls != 1 || sid.calls != 0 || store.created != 1 {
		t.Fatal(result, err, mail, sid, store)
	}
	if !strings.Contains(mail.last.HTML, "action=checkuser") || strings.Contains(result.View.Message, "private-password") || strings.Contains(result.View.Receipt.MailMessage, "checkcode=") {
		t.Fatal("private activation material reached view", result)
	}
}
func TestNativeRegistrationModeFiveUnknownMailIsIndependentOfCreation(t *testing.T) {
	s, store, _, mail := nativeRegistrationServiceFixture(t, 5)
	s.Activation = nativeRegistrationActivationFailurePresenter{}
	mail.state = "UNKNOWN"
	result, err := s.LoadRegistrationPage(context.Background(), nativeRegistrationPOSTFixture(t, s))
	if err != nil || result.View.Outcome != frontend.RegistrationCreated || result.View.Receipt == nil || result.View.Form != nil || store.created != 1 || mail.calls != 1 {
		t.Fatal(result, err, store, mail)
	}
	want, _ := nativeRegistrationMailMessage(NativeRegistrationMailReceipt{State: "UNKNOWN"})
	if result.View.Receipt.MailMessage != want {
		t.Fatal(result.View.Receipt)
	}
}
func TestNativeRegistrationCreationFailureRetainsTypedPrefixWithoutRetryView(t *testing.T) {
	s, store, _, mail := nativeRegistrationServiceFixture(t, 0)
	r := nativeRegistrationPOSTFixture(t, s)
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(strings.NewReader(string(body)))
	replay := r.Clone(context.Background())
	replay.Body = io.NopCloser(strings.NewReader(string(body)))
	store.writes.Complete = false
	store.writeErr = errors.New("fixture late gift failure")
	result, err := s.LoadRegistrationPage(context.Background(), r)
	var failure *NativeRegistrationError
	if !errors.As(err, &failure) || !failure.Writes.UserCommitted || failure.Writes.UserID != 777 || !failure.CSRFConsumed || result.View.Form != nil || result.RedirectURL != "" || mail.calls != 0 || store.created != 1 {
		t.Fatal(result, err, failure, mail, store)
	}
	second, err := s.LoadRegistrationPage(context.Background(), replay)
	if err != nil || second.Status != http.StatusForbidden || second.View.Outcome != frontend.RegistrationDenied || store.created != 1 {
		t.Fatal("late failure POST was replayed", second, err, store)
	}
}
func TestNativeRegistrationActivationBypassesClosedModeAndMalformedManualSettings(t *testing.T) {
	s, store, source, _ := nativeRegistrationServiceFixture(t, 2)
	s.Activation = nativeRegistrationActivationFailurePresenter{}
	invalid := "not an interval"
	s.Settings, _ = legacy.NewAppSettings(map[string]*string{"KL_CheckIPTime": &invalid})
	r := httptest.NewRequest(http.MethodGet, frontend.RegistrationPath+"?siteid=500&action=checkuser&touserid=777&checkcode=private", nil)
	result, err := s.LoadRegistrationPage(context.Background(), r)
	if err != nil || result.View.Outcome == frontend.RegistrationCreated || result.View.Receipt != nil || result.View.Form != nil || store.activated != 1 || store.created != 0 || source.calls != 1 {
		t.Fatal(result, err, store, source)
	}
}

type nativeRegistrationRecentFixture struct{}

func (nativeRegistrationRecentFixture) ReadNativeRegistrationRecentUsers(context.Context, int64) ([]repository.NativeRegistrationRecentUser, error) {
	return []repository.NativeRegistrationRecentUser{{Name: legacy.TextFromString("123456789"), RegisteredAt: time.Date(2026, 11, 17, 12, 34, 0, 0, time.UTC)}}, nil
}

type nativeRegistrationGatewayFixture struct{}

func (nativeRegistrationGatewayFixture) NativeRegistrationSMSLinks(_ context.Context, order string, override bool, page frontend.PageContext) (*frontend.BookViewImage, frontend.BookListLink, error) {
	return &frontend.BookViewImage{URL: "/sms.gif?siteid=" + page.SiteID, Alt: "fixture status"}, frontend.BookListLink{Key: "errors", Label: "fixture errors", URL: frontend.RegistrationPath + "?siteid=" + page.SiteID}, nil
}
func TestNativeRegistrationSMSUsesSamePageNonceReferralAndOriginalMask(t *testing.T) {
	s := NativeRegistrationConfiguredSMS{Numbers: [3]string{"111", "222", "333"}, Recent: nativeRegistrationRecentFixture{}, Gateway: nativeRegistrationGatewayFixture{}, Nonce: func() (int, error) { return 0, errors.New("second random must not be generated") }}
	out, err := s.ReadNativeRegistrationSMS(context.Background(), auth.NativeRegistrationPolicy{Mode: 3, Order: "40", OrderID: 44}, nativeRegistrationHTTPPage().Context, legacy.TextFromString("88"), "55556")
	if err != nil || len(out.Channels) != 3 || out.Channels[0].Number != "333" || out.Channels[0].Message != "40#88#" || !reflect.DeepEqual(out.MaskedRecentNames, []string{"123456***** 11-17 12:34"}) {
		t.Fatal(out, err)
	}
}
func TestNativeRegistrationSMSOverrideOneTwoThreeChannels(t *testing.T) {
	s := NativeRegistrationConfiguredSMS{Recent: nativeRegistrationRecentFixture{}, Gateway: nativeRegistrationGatewayFixture{}}
	for _, item := range []struct {
		raw  string
		want [3]string
	}{{"111", [3]string{"111", "111", "111"}}, {"111|222", [3]string{"111", "222", "111"}}, {"111|222|333", [3]string{"111", "222", "333"}}} {
		out, err := s.ReadNativeRegistrationSMS(context.Background(), auth.NativeRegistrationPolicy{Mode: 0, SMSOverride: item.raw, SMSOverrideID: "77"}, nativeRegistrationHTTPPage().Context, legacy.TextFromString(""), "55555")
		if err != nil || out.StatusImage != nil {
			t.Fatal(out, err)
		}
		for i, channel := range out.Channels {
			if channel.Number != item.want[i] || channel.Message != "500" {
				t.Fatal(item.raw, out)
			}
		}
	}
}
