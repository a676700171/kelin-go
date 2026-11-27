package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAdminHTTPBulkFixture struct {
	calls []int64
	authorizer auth.NativeAdminUserBulkLockAuthorizer
	accounts *nativeAdminSiteAccountsFixture
	lockActor bool
	afterFirst func()
	beforeFreeze func()
	unknownIndex int
}

func (f *nativeAdminHTTPBulkFixture) ApplyNativeAdminUserBulkLockItem(ctx context.Context, admission auth.NativeAdminUserBulkLockAdmission) (auth.NativeAdminUserBulkLockItem, error) {
	if err := f.authorizer.RevalidateNativeAdminUserBulkLock(ctx, admission); err != nil { return auth.NativeAdminUserBulkLockItem{}, err }
	if admission.Index == 0 && f.beforeFreeze != nil { f.beforeFreeze() }
	if admission.Index == 0 { if err := f.authorizer.FreezeNativeAdminUserBulkLockBatch(ctx, admission); err != nil { return auth.NativeAdminUserBulkLockItem{}, err } }
	f.calls = append(f.calls, admission.UserID)
	item := auth.NativeAdminUserBulkLockItem{Index: admission.Index, UserID: admission.UserID, SiteID: admission.ScopeSiteID, Lock: admission.Lock,
		BeforeLock: "0", BeforeLockValid: true, Outcome: auth.NativeAdminUserBulkLockConfirmed, Matched: true, Changed: true, WriteAttempted: true}
	if admission.Index == f.unknownIndex { item.Outcome, item.Changed = auth.NativeAdminUserBulkLockUnknown, false; return item, errors.New("write transport uncertain") }
	if f.lockActor && admission.UserID == f.accounts.account.UserID { f.accounts.account.LockUser, f.accounts.account.Profile.LockUser = 1, 1 }
	if admission.Index == 0 && f.afterFirst != nil { f.afterFirst() }
	return item, nil
}

func nativeAdminHTTPBulkInstall(t *testing.T, reads *NativeAdminReads, accounts *nativeAdminSiteAccountsFixture) *nativeAdminHTTPBulkFixture {
	t.Helper()
	fixture := &nativeAdminHTTPBulkFixture{accounts: accounts, unknownIndex: -1}
	// Private unit-test factory only. Production uses the public constructor's
	// concrete direct repository and never a mock success/qualification flag.
	service := &NativeAdminUserBulkLockService{reads: reads, command: func(authorizer auth.NativeAdminUserBulkLockAuthorizer) (auth.NativeAdminUserBulkLockWriter, error) { fixture.authorizer = authorizer; return fixture, nil }}
	if err := reads.InstallNativeAdminUserBulkLocks(service); err != nil { t.Fatal(err) }
	return fixture
}

func nativeAdminHTTPBulkToken(t *testing.T, session *ASPNETSession) string {
	t.Helper(); unlock := session.LockRequest(); defer unlock()
	token, _ := session.GetString(nativeAdminUserBulkLockCSRF)
	if token == "" { t.Fatal("native GET did not create separate bulk CSRF") }
	return token
}

func nativeAdminHTTPBulkRequest(session *ASPNETSession, token, selection string, cookie bool) *http.Request {
	request := nativeAdminSiteTestRequest(http.MethodPost, "/admin/usermanage.html", session.ID(), url.Values{"CommandType": {"Lock"}, "hidHangBiaoShis": {selection}, "csrf": {token}})
	if cookie { request.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))}) }
	return request
}

func nativeAdminHTTPBulkFlash(t *testing.T, session *ASPNETSession) nativeAdminUserBulkLockFlash {
	t.Helper(); unlock := session.LockRequest(); defer unlock()
	raw, _ := session.GetString(nativeAdminUserBulkLockFlashKey)
	var flash nativeAdminUserBulkLockFlash
	if err := json.Unmarshal([]byte(raw), &flash); err != nil { t.Fatal(err) }
	return flash
}

func TestNativeAdminUserBulkHTTPOriginalCSVPRGAndReplayRejection(t *testing.T) {
	reads, router, _, accounts, session := nativeAdminReadsTestFixture(t, "01")
	fixture := nativeAdminHTTPBulkInstall(t, reads, accounts)
	get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	if get.Code != http.StatusOK { t.Fatal(get.Code) }
	token := nativeAdminHTTPBulkToken(t, session)
	post := nativeAdminSiteTestServe(router, nativeAdminHTTPBulkRequest(session, token, "71,72", true))
	if post.Code != http.StatusSeeOther || post.Header().Get("Location") != "/admin/usermanage.html" || len(post.Header().Values("Set-Cookie")) != 0 || !reflect.DeepEqual(fixture.calls, []int64{71, 72}) { t.Fatal(post.Code, post.Header(), fixture.calls) }
	flash := nativeAdminHTTPBulkFlash(t, session)
	if flash.Status != http.StatusOK || !flash.Result.Complete || len(flash.Result.Entries) != 2 { t.Fatal(flash) }
	replay := nativeAdminSiteTestServe(router, nativeAdminHTTPBulkRequest(session, token, "71,72", true))
	if replay.Code != http.StatusForbidden || len(fixture.calls) != 2 { t.Fatal("consumed POST repeated writes", replay.Code, fixture.calls) }
	get = nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	if get.Code != http.StatusOK || nativeAdminHTTPBulkToken(t, session) == token { t.Fatal("PRG reused mutation token", get.Code) }
	unlock := session.LockRequest(); raw, _ := session.GetString(nativeAdminUserBulkLockFlashKey); unlock()
	if raw != "" { t.Fatal("flash result not consumed on authorized list GET") }
}

func TestNativeAdminUserBulkHTTPBadLaterIDAndUncertainWriteKeepPrefix(t *testing.T) {
	for _, kind := range []string{"bad-id", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			reads, router, _, accounts, session := nativeAdminReadsTestFixture(t, "01")
			fixture := nativeAdminHTTPBulkInstall(t, reads, accounts)
			nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			selection := "71,bad,73"; if kind == "unknown" { selection = "71,72,73"; fixture.unknownIndex = 1 }
			post := nativeAdminSiteTestServe(router, nativeAdminHTTPBulkRequest(session, nativeAdminHTTPBulkToken(t, session), selection, true))
			if post.Code != http.StatusSeeOther { t.Fatal(post.Code) }
			flash := nativeAdminHTTPBulkFlash(t, session)
			wantStatus := http.StatusBadRequest; wantCalls := []int64{71}
			if kind == "unknown" { wantStatus = http.StatusServiceUnavailable; wantCalls = []int64{71, 72} }
			if flash.Status != wantStatus || flash.Result.Complete || flash.Result.FailedIndex != 1 || len(flash.Result.Entries) != 1 || flash.Result.Unconfirmed != (kind == "unknown") || !reflect.DeepEqual(fixture.calls, wantCalls) { t.Fatal(flash, fixture.calls) }
			get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			if get.Code != wantStatus { t.Fatal("partial outcome became success after redirect", get.Code) }
		})
	}
}

func TestNativeAdminUserBulkHTTPBatchActorOwnerLockContinuesLaterItems(t *testing.T) {
	reads, router, _, accounts, session := nativeAdminReadsTestFixture(t, "01")
	fixture := nativeAdminHTTPBulkInstall(t, reads, accounts); fixture.lockActor = true
	nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	post := nativeAdminSiteTestServe(router, nativeAdminHTTPBulkRequest(session, nativeAdminHTTPBulkToken(t, session), "7,71,72", true))
	if post.Code != http.StatusSeeOther || !reflect.DeepEqual(fixture.calls, []int64{7, 71, 72}) { t.Fatal("own lock invalidated original batch grant", post.Code, fixture.calls) }
	flash := nativeAdminHTTPBulkFlash(t, session)
	if !flash.Result.Complete || flash.Result.FailedIndex != -1 || len(flash.Result.Entries) != 3 || flash.Status != http.StatusOK { t.Fatal(flash) }
	get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	if get.Code != http.StatusFound { t.Fatal("batch grant escaped to a later locked-actor request", get.Code) }
}

func TestNativeAdminUserBulkHTTPDoesNotFreezeBeforeFirstLeaseGate(t *testing.T) {
	reads, router, _, accounts, session := nativeAdminReadsTestFixture(t, "01")
	fixture := nativeAdminHTTPBulkInstall(t, reads, accounts)
	fixture.beforeFreeze = func() { accounts.account.LockUser, accounts.account.Profile.LockUser = 1, 1 }
	nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	post := nativeAdminSiteTestServe(router, nativeAdminHTTPBulkRequest(session, nativeAdminHTTPBulkToken(t, session), "71,72", true))
	if post.Code != http.StatusSeeOther || len(fixture.calls) != 0 { t.Fatal("initial batch grant froze before fresh first-lease gate", post.Code, fixture.calls) }
	flash := nativeAdminHTTPBulkFlash(t, session)
	if flash.Result.Complete || flash.Result.FailedIndex != 0 || len(flash.Result.Entries) != 0 || flash.Status != http.StatusForbidden { t.Fatal(flash) }
}

func TestNativeAdminUserBulkHTTPBatchStillRequiresProofAndConsumedReservation(t *testing.T) {
	for _, key := range []string{nativeAdminLoginProofKey, nativeAdminUserBulkLockReservation} {
		t.Run(key, func(t *testing.T) {
			reads, router, _, accounts, session := nativeAdminReadsTestFixture(t, "01")
			fixture := nativeAdminHTTPBulkInstall(t, reads, accounts)
			fixture.afterFirst = func() { if !session.SetString(key, "") { t.Fatal("fixture Session invalidation failed") } }
			nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			post := nativeAdminSiteTestServe(router, nativeAdminHTTPBulkRequest(session, nativeAdminHTTPBulkToken(t, session), "71,72", true))
			if post.Code != http.StatusSeeOther || !reflect.DeepEqual(fixture.calls, []int64{71}) { t.Fatal("batch snapshot bypassed Session/CSRF binding", post.Code, fixture.calls) }
			flash := nativeAdminHTTPBulkFlash(t, session)
			if flash.Result.Complete || flash.Result.FailedIndex != 1 || len(flash.Result.Entries) != 1 || flash.Status != http.StatusForbidden { t.Fatal(flash) }
		})
	}
}

func TestNativeAdminUserBulkHTTPRequiresCompletedProofCookieAndSeparateCSRF(t *testing.T) {
	for _, kind := range []string{"proof", "cookie", "csrf"} {
		t.Run(kind, func(t *testing.T) {
			reads, router, _, accounts, session := nativeAdminReadsTestFixture(t, "01")
			fixture := nativeAdminHTTPBulkInstall(t, reads, accounts)
			nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			token := nativeAdminHTTPBulkToken(t, session)
			if kind == "proof" { unlock := session.LockRequest(); nativeAdminClearLoginProof(session); unlock() }
			if kind == "csrf" { token = "password-form-token" }
			post := nativeAdminSiteTestServe(router, nativeAdminHTTPBulkRequest(session, token, "71", kind != "cookie"))
			if len(fixture.calls) != 0 { t.Fatal("unadmitted write called", kind, fixture.calls) }
			if kind == "proof" && post.Code != http.StatusFound || kind == "csrf" && post.Code != http.StatusForbidden { t.Fatal(kind, post.Code) }
			if kind == "cookie" { flash := nativeAdminHTTPBulkFlash(t, session); if post.Code != http.StatusSeeOther || flash.Status != http.StatusForbidden || flash.Result.Complete { t.Fatal(post.Code, flash) } }
		})
	}
}

func TestNativeAdminUserBulkInputRejectsMixedAuthorityAndDuplicateControls(t *testing.T) {
	base := url.Values{"CommandType": {"Lock"}, "hidHangBiaoShis": {"71,72"}, "csrf": {"token"}}
	for _, attack := range []string{"siteid", "userid", "ActorRole", "Super", "needpassword", "action", "expected_lock", "__VIEWSTATE", "__EVENTTARGET"} {
		values := url.Values{}; for key, value := range base { values[key] = value }; values.Set(attack, "1")
		parsed, _ := legacy.ParseRequestValues("", []byte(values.Encode()), "utf-8")
		if _, err := nativeAdminUserBulkLockInput(parsed); !errors.Is(err, auth.ErrNativeAdminUserBulkLockInput) { t.Fatal("mixed authority accepted", attack, err) }
	}
	for _, field := range []string{"CommandType", "hidHangBiaoShis", "csrf"} {
		values := url.Values{}; for key, value := range base { values[key] = value }; values[field] = []string{values.Get(field), values.Get(field)}
		parsed, _ := legacy.ParseRequestValues("", []byte(values.Encode()), "utf-8")
		if _, err := nativeAdminUserBulkLockInput(parsed); err == nil { t.Fatal("duplicate control accepted", field) }
	}
	base["chkSelect"], base["tb_pagecount"] = []string{"71", "72"}, []string{"25"}
	parsed, _ := legacy.ParseRequestValues("", []byte(base.Encode()), "utf-8")
	request, err := nativeAdminUserBulkLockInput(parsed)
	if err != nil || request.Selection != "71,72" { t.Fatal("original repeated checkbox/CSV rejected", request, err) }
	parsed.Query = legacy.Values{{Name: legacy.TextFromString("tb_page"), Value: legacy.TextFromString("2")}}
	if _, err := nativeAdminUserBulkLockInput(parsed); err == nil { t.Fatal("query mixed into command") }
}

func TestNativeAdminUserBulkHTTPConstructorCannotEnableUnqualifiedCommands(t *testing.T) {
	reads, _, _, _, _ := nativeAdminReadsTestFixture(t, "01")
	if _, err := NewNativeAdminUserBulkLockService(reads, repository.NativeAdminDirectPool{}, repository.NativeAdminUserBulkLockSchema{}); err == nil { t.Fatal("missing pool/schema enabled bulk flow") }
	if err := reads.InstallNativeAdminUserBulkLocks(&NativeAdminUserBulkLockService{reads: &NativeAdminReads{}}); err == nil { t.Fatal("foreign reads service installed") }
	if strings.Contains(nativeAdminUserBulkLockMessage(auth.NativeAdminUserBulkLockResult{Unconfirmed: true, Entries: []auth.NativeAdminUserBulkLockItem{}}), "transport") { t.Fatal("raw provider exception leaked") }
}
