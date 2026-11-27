package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeRecoveryFixture struct {
	page                           NativePasswordRecoveryPage
	session                        *ASPNETSession
	trace                          []string
	requestMutation, resetMutation repository.NativePasswordRecoveryMutation
	writeErr, mailErr              error
	mailState                      frontend.PasswordRecoveryMailState
	mails                          []NativePasswordRecoveryMail
	requestArgs, resetArgs         []string
	prepare                        func(*ASPNETSession)
	identity                       *auth.NativeMemberIdentityRecord
}

func (f *nativeRecoveryFixture) PrepareNativePasswordRecoveryPage(_ context.Context, _ *http.Request, _ legacy.RequestValues, session *ASPNETSession) (NativePasswordRecoveryPage, error) {
	f.trace = append(f.trace, "pages")
	f.session = session
	if f.prepare != nil {
		f.prepare(session)
	}
	return f.page, nil
}
func (f *nativeRecoveryFixture) Request(_ context.Context, site int64, kind, name, email string) (repository.NativePasswordRecoveryMutation, error) {
	if site != 1000 {
		return repository.NativePasswordRecoveryMutation{}, errors.New("fixture wrong selected site")
	}
	f.trace = append(f.trace, "sid-write")
	f.requestArgs = []string{kind, name, email}
	if f.identity != nil && f.requestMutation.Confirmed {
		f.identity.SIDTimeOut = legacy.TextFromString(f.requestMutation.Token)
	}
	return f.requestMutation, f.writeErr
}
func (f *nativeRecoveryFixture) Reset(_ context.Context, site int64, rank, email, password string) (repository.NativePasswordRecoveryMutation, error) {
	if site != 1000 {
		return repository.NativePasswordRecoveryMutation{}, errors.New("fixture wrong selected site")
	}
	f.trace = append(f.trace, "password-write")
	f.resetArgs = []string{rank, email, password}
	if f.identity != nil && f.resetMutation.Confirmed {
		f.identity.Password = legacy.TextFromString(password)
	}
	return f.resetMutation, f.writeErr
}
func (f *nativeRecoveryFixture) SendNativePasswordRecoveryMail(_ context.Context, mail NativePasswordRecoveryMail) (frontend.PasswordRecoveryMailState, error) {
	f.trace = append(f.trace, "mail")
	f.mails = append(f.mails, mail)
	return f.mailState, f.mailErr
}
func nativeRecoveryTestService(t *testing.T) (NativePasswordRecoveryService, *nativeRecoveryFixture) {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC) }
	sessions, err := NewASPNETSessionStore(time.Minute, now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &nativeRecoveryFixture{page: NativePasswordRecoveryPage{SiteID: 1000, Access: NativeMemberLoginAllowed, Context: frontend.PageContext{SiteID: "1000", ClassID: "0", SiteName: "fixture site", Lang: "0"}},
		requestMutation: repository.NativePasswordRecoveryMutation{Matched: true, Attempted: true, Confirmed: true, Affected: 2, Token: "1111111111111111"},
		resetMutation:   repository.NativePasswordRecoveryMutation{Matched: true, Attempted: true, Confirmed: true, Affected: 2}, mailState: frontend.PasswordRecoveryMailSent}
	return NativePasswordRecoveryService{Pages: f, Sessions: sessions, Storage: f, Mail: f, Nonce: func() (int, error) { return 12345, nil }}, f
}
func nativeRecoveryFormRequest(t *testing.T, s NativePasswordRecoveryService, f *nativeRecoveryFixture, path string) url.Values {
	t.Helper()
	result, err := s.LoadPasswordRecoveryPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path+"?siteid=1000", nil))
	if err != nil || result.View.Form == nil || result.View.Outcome != frontend.PasswordRecoveryForm {
		t.Fatal("real admitted form unavailable", err, result.View.Outcome)
	}
	values := url.Values{}
	for _, field := range result.View.Form.HiddenFields {
		values.Set(field.Name, field.Value)
	}
	values.Set("totype", "0")
	values.Set("toname", "1001")
	values.Set("toemail", "Member@Example.test")
	f.trace = nil
	return values
}
func nativeRecoveryPost(t *testing.T, s NativePasswordRecoveryService, f *nativeRecoveryFixture, path string, values url.Values) (frontend.PasswordRecoveryResult, error) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080"+path, strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: f.session.ID()})
	return s.LoadPasswordRecoveryPage(context.Background(), r)
}

func TestNativePasswordRecoverySIDPrecedesActualMailAndPreservesIdentity(t *testing.T) {
	s, f := nativeRecoveryTestService(t)
	values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryPath)
	if !f.session.SetString("check_userid", "991") {
		t.Fatal("fixture Session unavailable")
	}
	result, err := nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryPath, values)
	if err != nil || result.View.Outcome != frontend.PasswordRecoveryMailAttempted || result.View.Form != nil || result.View.Receipt == nil || result.View.Receipt.ResetConfirmed {
		t.Fatal("wrong mail-only result", err, result.View.Outcome)
	}
	if !slices.Equal(f.trace, []string{"pages", "sid-write", "mail"}) || f.requestArgs[2] != "Member@Example.test" {
		t.Fatal("write order or email normalization changed", f.trace, f.requestArgs)
	}
	if value, _ := f.session.GetString("check_userid"); value != "991" {
		t.Fatal("recovery replaced incoming member Session")
	}
	if result.View.SID != "" || len(result.SetCookies) != 0 {
		t.Fatal("recovery manufactured or revoked an identity cookie")
	}
	if len(f.mails) != 1 || !f.mails[0].HTML || !strings.Contains(f.mails[0].Body, "wapgetpw.html?") || strings.Contains(f.mails[0].Body, ".aspx") {
		t.Fatal("native real mail continuation missing")
	}
	public, _ := json.Marshal(result.View)
	if strings.Contains(string(public), f.requestMutation.Token) {
		t.Fatal("private rank leaked into public view")
	}
}

func TestNativePasswordRecoveryNumericIDFallbackAndExactNameEmail(t *testing.T) {
	for _, scenario := range []string{"id-nonnumeric", "username-untrimmed"} {
		t.Run(scenario, func(t *testing.T) {
			s, f := nativeRecoveryTestService(t)
			values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryGeneralPath)
			values.Set("toname", " abc ")
			values.Set("toemail", " Member@Example.test ")
			if scenario == "username-untrimmed" {
				values.Set("totype", "1")
			}
			_, err := nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryGeneralPath, values)
			if err != nil {
				t.Fatal(err)
			}
			want := "0"
			if scenario == "username-untrimmed" {
				want = " abc "
			}
			if f.requestArgs[1] != want || f.requestArgs[2] != " Member@Example.test " {
				t.Fatal("original lookup inputs changed", f.requestArgs)
			}
		})
	}
}

func TestNativePasswordRecoveryRequiredNotFoundReissueOnlyPrewriteForm(t *testing.T) {
	for _, scenario := range []string{"required", "not-found"} {
		t.Run(scenario, func(t *testing.T) {
			s, f := nativeRecoveryTestService(t)
			values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryPath)
			oldToken := values.Get("csrf")
			want := frontend.PasswordRecoveryNotFound
			if scenario == "required" {
				values.Set("toemail", "  ")
				want = frontend.PasswordRecoveryRequired
			} else {
				f.requestMutation = repository.NativePasswordRecoveryMutation{}
			}
			result, err := nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryPath, values)
			if err != nil || result.View.Outcome != want || result.View.Form == nil || result.View.Receipt != nil || len(f.mails) != 0 {
				t.Fatal("prewrite outcome wrong", err, result.View.Outcome)
			}
			for _, field := range result.View.Form.HiddenFields {
				if field.Name == "csrf" && field.Value == oldToken {
					t.Fatal("old request token reused")
				}
			}
		})
	}
}

func TestNativePasswordRecoveryNativePOSTBindingRejectsBeforeRecoveryMutation(t *testing.T) {
	for _, scenario := range []string{"csrf", "site", "class", "sid", "duplicate", "missing-action", "bad-type"} {
		t.Run(scenario, func(t *testing.T) {
			s, f := nativeRecoveryTestService(t)
			values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryPath)
			switch scenario {
			case "csrf":
				values.Set("csrf", "bad")
			case "site":
				values.Set("siteid", "2000")
			case "class":
				values.Set("classid", "1")
			case "sid":
				values.Set("sid", "private-old-sid")
			case "duplicate":
				values.Add("toname", "1002")
			case "missing-action":
				values.Del("action")
			case "bad-type":
				values.Set("totype", "1")
			}
			result, err := nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryPath, values)
			if err == nil && result.View.Outcome != frontend.PasswordRecoveryDenied {
				t.Fatal("bad POST accepted", scenario, result.View.Outcome)
			}
			if len(f.requestArgs) != 0 || len(f.mails) != 0 {
				t.Fatal("bad POST reached recovery mutation")
			}
		})
	}
}

func TestNativePasswordRecoveryRequestReplayDoesNotRepeatSIDOrMail(t *testing.T) {
	s, f := nativeRecoveryTestService(t)
	values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryPath)
	if _, err := nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryPath, values); err != nil {
		t.Fatal(err)
	}
	f.trace = nil
	result, err := nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryPath, values)
	if err != nil || result.View.Outcome != frontend.PasswordRecoveryDenied || !slices.Equal(f.trace, []string{"pages"}) || len(f.mails) != 1 {
		t.Fatal("native POST replay repeated business effects", err, f.trace)
	}
}

func TestNativePasswordRecoveryWriteUnknownNeverRetriesOrMails(t *testing.T) {
	for _, scenario := range []string{"request", "reset"} {
		t.Run(scenario, func(t *testing.T) {
			s, f := nativeRecoveryTestService(t)
			f.writeErr = errors.New("private SQL diagnostic 1111111111111111")
			f.requestMutation.Confirmed = false
			f.resetMutation.Confirmed = false
			var result frontend.PasswordRecoveryResult
			var err error
			if scenario == "request" {
				values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryPath)
				result, err = nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryPath, values)
			} else {
				result, err = s.LoadPasswordRecoveryPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/wapgetpw.html?action=show&siteid=1000&rank=1111111111111111&toemail=Member%40Example.test", nil))
			}
			if err != nil || result.View.Outcome != frontend.PasswordRecoveryReviewRequired || result.View.Form != nil || result.View.Receipt != nil || len(f.mails) != 0 {
				t.Fatal("unknown mutation presented as safe retry", err, result.View.Outcome)
			}
			public, _ := json.Marshal(result.View)
			if strings.Contains(string(public), "private SQL") || strings.Contains(string(public), "1111111111111111") {
				t.Fatal("private diagnostic leaked")
			}
		})
	}
}

func TestNativePasswordRecoveryMailStatesDoNotUndoConfirmedMutation(t *testing.T) {
	for _, state := range []frontend.PasswordRecoveryMailState{frontend.PasswordRecoveryMailSent, frontend.PasswordRecoveryMailFailed, frontend.PasswordRecoveryMailUnknown, frontend.PasswordRecoveryMailNotAttempted} {
		t.Run(string(state), func(t *testing.T) {
			s, f := nativeRecoveryTestService(t)
			f.mailState = state
			result, err := s.LoadPasswordRecoveryPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/wapgetpw.html?action=show&siteid=1000&rank=1111111111111111&toemail=Member%40Example.test", nil))
			if err != nil || result.View.Outcome != frontend.PasswordRecoveryResetConfirmed || result.View.Receipt == nil || !result.View.Receipt.ResetConfirmed || result.View.Receipt.MailState != state || result.View.Form != nil {
				t.Fatal("mail outcome confused with reset", err, result.View.Outcome)
			}
			if !slices.Equal(f.trace, []string{"pages", "password-write", "mail"}) || f.resetArgs[2] != legacy.MD5("12345") {
				t.Fatal("reset/mail order or password algorithm changed", f.trace, f.resetArgs)
			}
			public, _ := json.Marshal(result.View)
			if strings.Contains(string(public), "1111111111111111") || strings.Contains(string(public), "12345") || strings.Contains(string(public), legacy.MD5("12345")) {
				t.Fatal("reset secret leaked")
			}
			if !strings.Contains(f.mails[0].Subject, "12345") || f.mails[0].HTML {
				t.Fatal("new password not confined to original plain mail subject")
			}
		})
	}
}

func TestNativePasswordRecoveryContinuationDoesNotConsumeOrExpireRank(t *testing.T) {
	s, f := nativeRecoveryTestService(t)
	rank := "abcdef0123456789"
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/wapgetpw.html?action=show&siteid=1000&rank="+rank+"&toemail=Member%40Example.test", nil)
		result, err := s.LoadPasswordRecoveryPage(context.Background(), r)
		if err != nil || result.View.Outcome != frontend.PasswordRecoveryResetConfirmed || f.resetArgs[0] != rank {
			t.Fatal("rank was case-normalized/consumed/expired", err, result.View.Outcome)
		}
	}
	if len(f.mails) != 2 {
		t.Fatal("original GET continuation replay was silently suppressed")
	}
}

func TestNativePasswordRecoveryBadOrMissingRankIsTerminalWithoutWrite(t *testing.T) {
	for _, rank := range []string{"", "short", "abcdefghijklmnop"} {
		t.Run(rank, func(t *testing.T) {
			s, f := nativeRecoveryTestService(t)
			f.resetMutation = repository.NativePasswordRecoveryMutation{}
			result, err := s.LoadPasswordRecoveryPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/wapgetpw.html?action=show&siteid=1000&rank="+rank+"&toemail=x%40example.test", nil))
			if err != nil || result.View.Outcome != frontend.PasswordRecoveryExpired || result.View.Form != nil || len(f.mails) != 0 {
				t.Fatal("bad rank had retry or mail", err, result.View.Outcome)
			}
			if len(rank) != 16 && len(f.resetArgs) != 0 {
				t.Fatal("non-16 rank reached write provider")
			}
		})
	}
}

func TestNativePasswordRecoveryMainAndGeneralPresentationKeepsNativeForm(t *testing.T) {
	s, f := nativeRecoveryTestService(t)
	values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryGeneralPath)
	if f.page.Context.SID != "" {
		t.Fatal("fixture public SID")
	}
	s.RegistrationReady = true
	result, err := s.LoadPasswordRecoveryPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/wapgetp.html?siteid=1000", nil))
	if err != nil || result.View.Variant != frontend.PasswordRecoveryGeneral || result.View.Registration.URL == "" || result.View.FindID.URL != "" {
		t.Fatal("wrong real registration/missing FindID capability", err)
	}
	values.Set("totype", "1")
	r := httptest.NewRequest(http.MethodPost, "http://general.example.test/wapgetpw.html", strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: f.session.ID()})
	// Use the fresh general-route CSRF issued immediately above.
	for _, field := range result.View.Form.HiddenFields {
		values.Set(field.Name, field.Value)
	}
	r.Body = io.NopCloser(strings.NewReader(values.Encode()))
	result, err = s.LoadPasswordRecoveryPage(context.Background(), r)
	if err != nil || result.RedirectURL != "" || result.View.Variant != frontend.PasswordRecoveryGeneral || result.View.Outcome != frontend.PasswordRecoveryMailAttempted {
		t.Fatal("Host redirect discarded POST body", err, result.View.Outcome)
	}
}

func TestNativePasswordRecoveryStaleSessionCannotUseReplacementState(t *testing.T) {
	s, f := nativeRecoveryTestService(t)
	values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryPath)
	f.prepare = func(session *ASPNETSession) { session.Abandon(); id := session.ID(); _, _, _ = s.Sessions.Open(&id) }
	_, err := nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryPath, values)
	if err == nil || len(f.requestArgs) != 0 || len(f.mails) != 0 {
		t.Fatal("stale Session incarnation reached recovery mutation")
	}
}

func TestNativePasswordRecoverySMTPAndFrontendConstructorAreRealDependencies(t *testing.T) {
	if _, err := NewNativePasswordRecoveryFrontend(NativePasswordRecoveryConfig{}); err == nil {
		t.Fatal("empty constructor advertised active routes")
	}
	state, err := (NativePasswordRecoverySMTP{}).SendNativePasswordRecoveryMail(context.Background(), NativePasswordRecoveryMail{})
	if err != nil || state != frontend.PasswordRecoveryMailFailed {
		t.Fatal("closed real mailer was falsely sent", state, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	state, err = (NativePasswordRecoverySMTP{}).SendNativePasswordRecoveryMail(ctx, NativePasswordRecoveryMail{})
	if err == nil || state != frontend.PasswordRecoveryMailNotAttempted {
		t.Fatal("cancelled mail was attempted")
	}
}

type nativeRecoveryIdentityStore struct {
	record *auth.NativeMemberIdentityRecord
}

func (s nativeRecoveryIdentityStore) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	if s.record == nil || s.record.SiteID != site || s.record.UserID != user {
		return nil, nil
	}
	return s.record, nil
}
func TestNativePasswordRecoveryUsesExistingSIDIdentityWithoutExtraCookieRevocation(t *testing.T) {
	s, f := nativeRecoveryTestService(t)
	oldDigest := "OLD123456789ABCD"
	f.identity = &auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, Password: legacy.TextFromString("old-password"), ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString(oldDigest)}
	identity := auth.NativeMemberIdentityService{Store: nativeRecoveryIdentityStore{record: f.identity}}
	oldEncoded, err := legacy.EncodeSIDPayload("1000_8_1001_unused_" + oldDigest)
	if err != nil {
		t.Fatal(err)
	}
	before, err := identity.Verify(context.Background(), 1000, legacy.TextFromString(oldEncoded))
	if err != nil || before.Member == nil {
		t.Fatal("fixture original SID not confirmed", err)
	}
	values := nativeRecoveryFormRequest(t, s, f, frontend.PasswordRecoveryPath)
	f.mailState = frontend.PasswordRecoveryMailFailed
	if _, err := nativeRecoveryPost(t, s, f, frontend.PasswordRecoveryPath, values); err != nil {
		t.Fatal(err)
	}
	after, err := identity.Verify(context.Background(), 1000, legacy.TextFromString(oldEncoded))
	if err != nil || after.Outcome != auth.NativeMemberIdentityExpired {
		t.Fatal("SID write failed to invalidate old native cookie even when mail failed", after.Outcome, err)
	}
	rankEncoded, err := legacy.EncodeSIDPayload("1000_8_1001_unused_" + f.requestMutation.Token)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/wapgetpw.html?action=show&siteid=1000&rank="+f.requestMutation.Token+"&toemail=Member%40Example.test", nil)
	if _, err := s.LoadPasswordRecoveryPage(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	retained, err := identity.Verify(context.Background(), 1000, legacy.TextFromString(rankEncoded))
	if err != nil || retained.Member == nil || f.identity.SIDTimeOut.String() != f.requestMutation.Token || f.identity.Password.String() != legacy.MD5("12345") {
		t.Fatal("reset silently revoked SID/token or ignored password mutation", err)
	}
}
