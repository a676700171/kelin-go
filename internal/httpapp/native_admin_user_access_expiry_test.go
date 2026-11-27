package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	nethtml "golang.org/x/net/html"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeExpiryHTTPFixture struct {
	authorizer         repository.NativeAdminUserAccessExpiryAuthorizer
	calls              []repository.NativeAdminUserAccessExpirySnapshot
	admissions         []repository.NativeAdminUserAccessExpiryAdmission
	before, afterFirst func()
	failAt             int
	rewriteReceipt     func(*repository.NativeAdminUserAccessExpiryReceipt)
	returnFailure      error
}

func (f *nativeExpiryHTTPFixture) ClearNativeAdminUserAccessExpiry(ctx context.Context, snapshot repository.NativeAdminUserAccessExpirySnapshot) (repository.NativeAdminUserAccessExpiryReceipt, error) {
	receipt := repository.NativeAdminUserAccessExpiryReceipt{UserID: snapshot.UserID, SiteID: snapshot.SiteID, State: "failed"}
	if f.before != nil {
		f.before()
	}
	admission, err := f.authorizer.AuthorizeNativeAdminUserAccessExpiry(ctx, snapshot)
	if err != nil {
		return receipt, err
	}
	f.admissions = append(f.admissions, admission)
	f.calls = append(f.calls, snapshot.Clone())
	receipt.Attempted, receipt.Affected = true, 1
	if len(f.calls)-1 == f.failAt {
		receipt.State = "unconfirmed"
		return receipt, errors.New("controlled SQL transport failure")
	}
	receipt.State, receipt.Confirmed = "clear_confirmed", true
	if f.rewriteReceipt != nil {
		f.rewriteReceipt(&receipt)
	}
	if f.returnFailure != nil {
		return receipt, f.returnFailure
	}
	if len(f.calls) == 1 && f.afterFirst != nil {
		f.afterFirst()
	}
	return receipt, nil
}

func nativeExpiryHTTPInstall(t *testing.T, reads *NativeAdminReads) *nativeExpiryHTTPFixture {
	t.Helper()
	fixture := &nativeExpiryHTTPFixture{failAt: -1}
	// Private test-only factory exercises the genuine HTTP authorizer. The
	// public production constructor only creates the guarded concrete writer.
	reads.userAccessExpiry.command = func(a repository.NativeAdminUserAccessExpiryAuthorizer) (repository.NativeAdminUserAccessExpiryWriter, error) {
		fixture.authorizer = a
		return fixture, nil
	}
	return fixture
}

func nativeExpiryHTTPRow(t *testing.T, user, site int64, raw string) repository.AdminManagedUser {
	t.Helper()
	values := map[string]string{"userid": strconv.FormatInt(user, 10), "siteid": strconv.FormatInt(site, 10), "nickname": "&lt;stored&gt;", "SessionTimeout": "9007199254740993"}
	snapshot := repository.NativeAdminUserAccessExpirySnapshot{UserID: user, SiteID: site, Identity: sql.NullString{String: values["SessionTimeout"], Valid: true}}
	if raw != "" {
		date, err := time.Parse("2006-01-02 15:04:05.999", raw)
		if err != nil {
			t.Fatal(err)
		}
		end := legacy.CLRDateTimeValue{Ticks: date.Unix()*10000000 + 621355968000000000}
		snapshot.RawEndTime = sql.NullString{String: raw, Valid: true}
		snapshot.HelperEndTime = &end
		values["endTime"] = raw[:19]
	}
	if err := snapshot.Validate(); err != nil {
		t.Fatal(err)
	}
	return repository.AdminManagedUser{UserID: user, SiteID: site, Values: values, AccessExpiry: &snapshot}
}

func nativeExpiryHTTPNonOwner(t *testing.T, accounts *nativeAdminSiteAccountsFixture, session *ASPNETSession, request *http.Request) {
	t.Helper()
	// Explicit test-only proof fixture separates actor 8 from live owner 7;
	// mutating an unrelated nil owner would not exercise either fresh owner gate.
	owner := *accounts.account
	profile := *accounts.account.Profile
	owner.Profile = &profile
	accounts.owner = &owner
	accounts.account.UserID, accounts.account.Profile.UserID = 8, 8
	defer session.LockRequest()()
	if !session.SetString("Cache:UserID", "8") {
		t.Fatal("nonowner fixture Session update failed")
	}
	generation, err := nativeAdminBeginLoginAttempt(session)
	if err != nil {
		t.Fatal(err)
	}
	sid, _ := session.GetString("Cache:SID")
	if err := nativeAdminPublishLoginProof(session, generation, 7, 8, accounts.account.Profile.ManagerLevel, sid); err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Cookie", ASPNETSessionCookieName+"="+session.ID()+"; GET8="+legacy.MD5(legacy.MD5(legacy.MD5("816"))))
}

func TestNativeAdminUserAccessExpiryHTTPActualProjectionAndOriginalRowOrder(t *testing.T) {
	reads, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
	fixture := nativeExpiryHTTPInstall(t, reads)
	data.userRows = []repository.AdminManagedUser{nativeExpiryHTTPRow(t, 71, 7, "2026-11-16 00:00:00.007"), nativeExpiryHTTPRow(t, 72, 7, "2026-11-18 00:00:00.999"), nativeExpiryHTTPRow(t, 7, 7, "2020-01-01 00:00:00.001"), nativeExpiryHTTPRow(t, 73, 7, "")}
	response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html?TextBox8=00123", session, true))
	body := response.Body.String()
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || len(fixture.calls) != 1 || fixture.calls[0].UserID != 71 || fixture.calls[0].RawEndTime.String != "2026-11-16 00:00:00.007" || data.search.QQ != "00123" || !reflect.DeepEqual(data.events, []string{"users", "identities"}) {
		t.Fatal(response.Code, fixture.calls, data.events, data.search)
	}
	if !strings.Contains(body, "\u6709\u6548\u671f\u81f3:2026-11-16 \u5df2\u8fc7:-1\u5929") || !strings.Contains(body, "\u6709\u6548\u671f\u81f3:2026-11-18 \u8fd8\u6709:2\u5929") || strings.Count(body, "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650") != 2 || strings.Contains(body, "2026-11-16 00:00:00.007") {
		t.Fatal("raw date/fixed mask replaced original helper", body)
	}
	last := -1
	for _, id := range []string{"71", "72", "7", "73"} {
		at := strings.Index(body, `name="chkSelect" value="`+id+`"`)
		if at <= last {
			t.Fatal("provider/DOM row order changed", id, at, last)
		}
		last = at
	}
	forms, qqControls := 0, 0
	var form *nethtml.Node
	nativeAdminReadTestWalk(nativeAdminReadTestHTML(t, body), func(node *nethtml.Node) {
		if node.Type != nethtml.ElementNode {
			return
		}
		if node.Data == "form" {
			forms++
			form = node
			if nativeAdminReadTestAttr(node, "id") != "form1" || nativeAdminReadTestAttr(node, "method") != "get" || nativeAdminReadTestAttr(node, "action") != "/admin/usermanage.html" {
				t.Fatal("original single form target changed")
			}
		}
		if node.Data == "input" && nativeAdminReadTestAttr(node, "name") == "TextBox8" {
			qqControls++
			if nativeAdminReadTestAttr(node, "id") != "TextBox8" || nativeAdminReadTestAttr(node, "type") != "text" || nativeAdminReadTestAttr(node, "value") != "00123" {
				t.Fatal("QQ control lost original identity or leading-zero value")
			}
			owner := node.Parent
			for owner != nil && !(owner.Type == nethtml.ElementNode && owner.Data == "form") {
				owner = owner.Parent
			}
			if owner == nil || owner != form {
				t.Fatal("QQ control left original form1")
			}
		}
	})
	if forms != 1 || qqControls != 1 {
		t.Fatal("QQ or original single form lost or duplicated", forms, qqControls)
	}
}

func TestNativeAdminUserAccessExpiryHTTPFreshGatesBeforeClear(t *testing.T) {
	for _, scenario := range []string{"missing-service", "cookie", "initial-role", "proof", "actor-locked", "owner-locked", "role-changed", "account-error", "wrong-target-site", "missing-dto", "raw-drift"} {
		t.Run(scenario, func(t *testing.T) {
			reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
			fixture := nativeExpiryHTTPInstall(t, reads)
			data.userRows = []repository.AdminManagedUser{nativeExpiryHTTPRow(t, 71, 7, "2026-11-16 00:00:00.007")}
			request := nativeAdminReadsRequest("/admin/usermanage.html", session, true)
			nativeExpiryHTTPNonOwner(t, accounts, session, request)
			switch scenario {
			case "missing-service":
				reads.userAccessExpiry = nil
			case "cookie":
				request.Header.Set("Cookie", ASPNETSessionCookieName+"="+session.ID())
			case "initial-role":
				accounts.account.Profile.ManagerLevel = "02"
			case "wrong-target-site":
				data.userRows[0] = nativeExpiryHTTPRow(t, 71, 8, "2026-11-16 00:00:00.007")
			case "missing-dto":
				data.userRows[0].AccessExpiry = nil
			case "raw-drift":
				data.userRows[0].AccessExpiry.RawEndTime.String = "2026-11-16 00:00:01.007"
			case "proof":
				fixture.before = func() { session.SetString(nativeAdminLoginProofKey, "changed") }
			case "actor-locked":
				fixture.before = func() { accounts.account.LockUser = 1; accounts.account.Profile.LockUser = 1 }
			case "owner-locked":
				fixture.before = func() { accounts.owner.LockUser = 1; accounts.owner.Profile.LockUser = 1 }
			case "role-changed":
				fixture.before = func() { accounts.account.Profile.ManagerLevel = "00" }
			case "account-error":
				fixture.before = func() { accounts.readFailure = errors.New("fresh provider failed") }
			}
			response := nativeAdminSiteTestServe(router, request)
			if len(fixture.calls) != 0 || strings.Contains(response.Body.String(), "&lt;stored&gt;") || strings.Contains(response.Body.String(), "\u6709\u6548\u671f\u81f3:2026-11-16") {
				t.Fatal("denied/unknown gate exposed row or clear", response.Code, fixture.calls)
			}
			if scenario != "cookie" && response.Code == http.StatusOK {
				t.Fatal("incomplete module/gate became success", scenario, response.Code)
			}
		})
	}
}

func TestNativeAdminUserAccessExpiryHTTPSequentialFailurePreservesCommittedRows(t *testing.T) {
	for _, scenario := range []string{"sql-second", "permission-second"} {
		t.Run(scenario, func(t *testing.T) {
			reads, _, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
			fixture := nativeExpiryHTTPInstall(t, reads)
			request := nativeAdminReadsRequest("/admin/usermanage.html", session, true)
			nativeExpiryHTTPNonOwner(t, accounts, session, request)
			data.userRows = nil
			for _, id := range []int64{71, 72, 73} {
				data.userRows = append(data.userRows, nativeExpiryHTTPRow(t, id, 7, "2026-11-16 00:00:00.007"))
			}
			if scenario == "sql-second" {
				fixture.failAt = 1
			} else {
				fixture.afterFirst = func() { accounts.owner.LockUser = 1; accounts.owner.Profile.LockUser = 1 }
			}
			response, err := reads.users(context.Background(), request)
			var failure *NativeAdminUserAccessExpiryError
			if !errors.As(err, &failure) || failure.Result.Complete || !failure.Result.RetryForbidden || failure.Result.Texts != nil || len(failure.Result.Entries) != 2 || !failure.Result.Entries[0].Confirmed || failure.Result.Entries[0].UserID != 71 || len(response.Body) != 0 {
				t.Fatal("prior clear was erased or partial page published", response, failure, err)
			}
			want := 1
			if scenario == "sql-second" {
				want = 2
			}
			if len(fixture.calls) != want {
				t.Fatal("failed row or later row was retried", fixture.calls)
			}
		})
	}
}

func TestNativeAdminUserAccessExpiryHTTPGlobalScopeAndFrozenRawBuffers(t *testing.T) {
	reads, router, data, _, session := nativeAdminReadsTestFixture(t, "00")
	fixture := nativeExpiryHTTPInstall(t, reads)
	data.userRows = []repository.AdminManagedUser{nativeExpiryHTTPRow(t, 71, 8, "2026-11-16 00:00:00.007"), nativeExpiryHTTPRow(t, 72, 9, "2026-11-16 00:00:00.999")}
	fixture.afterFirst = func() {
		data.userRows[1].AccessExpiry.HelperEndTime.Ticks += 864000000000
		data.userRows[1].AccessExpiry.RawEndTime.String = "2027-11-16 00:00:00.999"
	}
	response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	if response.Code != http.StatusOK || len(fixture.calls) != 2 || fixture.calls[1].RawEndTime.String != "2026-11-16 00:00:00.999" || len(fixture.admissions) != 2 || fixture.admissions[1].TargetSiteID != 9 || fixture.admissions[1].ScopeSiteID != 7 || fixture.admissions[1].ActorRole != "00" {
		t.Fatal("global target site or raw buffer was borrowed", response.Code, fixture.calls, fixture.admissions)
	}
}

func TestNativeAdminUserAccessExpiryHTTPConstructorAndInstallerFailClosed(t *testing.T) {
	reads, _, _, _, _ := nativeAdminReadsTestFixture(t, "01")
	if service, err := NewNativeAdminUserAccessExpiryService(reads, repository.NativeAdminDirectPool{}, repository.NativeAdminUserBulkLockSchema{}); service != nil || err == nil {
		t.Fatal("fixture or missing pool manufactured production writer")
	}
	if err := reads.InstallNativeAdminUserAccessExpiry(reads.userAccessExpiry); !errors.Is(err, repository.ErrNativeAdminUserAccessExpiryDependency) {
		t.Fatal("duplicate installation accepted", err)
	}
	other := *reads
	if err := other.InstallNativeAdminUserAccessExpiry(&NativeAdminUserAccessExpiryService{reads: reads, command: reads.userAccessExpiry.command}); !errors.Is(err, repository.ErrNativeAdminUserAccessExpiryDependency) {
		t.Fatal("service bound to another controller accepted", err)
	}
	readPool := repository.NativeAdminDirectPool{ReadDB: new(sql.DB)}
	otherPool := repository.NativeAdminDirectPool{ReadDB: new(sql.DB)}
	other.dependencies.Users = repository.NativeAdminDirectUsersRepository{Pool: readPool}
	other.dependencies.Accounts = repository.NativeAdminDirectAccountsRepository{Pool: otherPool}
	if service, err := NewNativeAdminUserAccessExpiryService(&other, readPool, repository.NativeAdminUserBulkLockSchema{}); service != nil || !errors.Is(err, repository.ErrNativeAdminUserAccessExpiryDependency) {
		t.Fatal("different account/user pool binding accepted", service, err)
	}
}

func TestNativeAdminUserAccessExpiryHTTPEachFiniteRowSamplesClockWithoutUnlimitedReads(t *testing.T) {
	reads, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
	fixture := nativeExpiryHTTPInstall(t, reads)
	data.userRows = []repository.AdminManagedUser{
		nativeExpiryHTTPRow(t, 71, 7, "2026-11-17 00:00:00.999"),
		nativeExpiryHTTPRow(t, 7, 7, "2020-01-01 00:00:00.007"),
		nativeExpiryHTTPRow(t, 73, 7, ""),
		nativeExpiryHTTPRow(t, 72, 7, "2026-11-17 00:00:00.999"),
	}
	clocks := []time.Time{
		time.Date(2026, 11, 16, 11, 0, 0, 0, legacy.Shanghai()),
		time.Date(2026, 11, 16, 11, 59, 59, 0, legacy.Shanghai()),
		time.Date(2026, 11, 16, 12, 0, 0, 1000000, legacy.Shanghai()),
		time.Date(2026, 11, 16, 12, 0, 0, 1000000, legacy.Shanghai()),
	}
	calls := 0
	reads.dependencies.Now = func() time.Time {
		if calls >= len(clocks) {
			t.Fatal("unexpected unlimited/request-wide clock sample", calls)
		}
		value := clocks[calls]
		calls++
		return value
	}
	response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	body := response.Body.String()
	if response.Code != http.StatusOK || calls != len(clocks) || len(fixture.calls) != 1 || fixture.calls[0].UserID != 72 ||
		!strings.Contains(body, "\u6709\u6548\u671f\u81f3:2026-11-17 \u8fd8\u6709:1\u5929") || !strings.Contains(body, "\u6709\u6548\u671f\u81f3:2026-11-17 \u5df2\u8fc7:0\u5929") || strings.Count(body, "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650") != 2 {
		t.Fatal("finite per-row clock or raw/display boundary changed", response.Code, calls, fixture.calls, body)
	}
	if len(response.Result().Cookies()) != 0 {
		t.Fatal("GET clear renewed authorization Cookie")
	}
}

func TestNativeAdminUserAccessExpiryHTTPSecondRowFreshCookieAndAuthorityChanges(t *testing.T) {
	for _, scenario := range []string{"cookie-removed", "cookie-replaced", "midnight", "proof", "session-user", "session-site", "cached-role", "actor-id", "actor-profile-id", "actor-site", "actor-profile-locked", "actor-missing", "owner-id", "owner-site", "owner-profile-locked", "owner-missing", "provider-failure"} {
		t.Run(scenario, func(t *testing.T) {
			reads, _, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
			fixture := nativeExpiryHTTPInstall(t, reads)
			data.userRows = nil
			for _, id := range []int64{71, 72, 73} {
				data.userRows = append(data.userRows, nativeExpiryHTTPRow(t, id, 7, "2026-11-16 00:00:00.007"))
			}
			request := nativeAdminReadsRequest("/admin/usermanage.html", session, true)
			nativeExpiryHTTPNonOwner(t, accounts, session, request)
			now := time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai())
			reads.dependencies.Now = func() time.Time { return now }
			fixture.afterFirst = func() {
				switch scenario {
				case "cookie-removed":
					request.Header.Set("Cookie", ASPNETSessionCookieName+"="+session.ID())
				case "cookie-replaced":
					request.Header.Set("Cookie", ASPNETSessionCookieName+"="+session.ID()+"; GET8=invalid")
				case "midnight":
					now = time.Date(2026, 11, 17, 0, 0, 0, 0, legacy.Shanghai())
				case "proof":
					session.SetString(nativeAdminLoginProofKey, "changed")
				case "session-user":
					session.SetString("Cache:UserID", "9")
				case "session-site":
					session.SetString("Cache:SiteId", "8")
				case "cached-role":
					session.SetString("Cache:ManagerLvl", "00")
				case "actor-id":
					accounts.account.UserID = 9
				case "actor-profile-id":
					accounts.account.Profile.UserID = 9
				case "actor-site":
					accounts.account.Profile.SiteID = 8
				case "actor-profile-locked":
					accounts.account.Profile.LockUser = 1
				case "actor-missing":
					accounts.account = nil
				case "owner-id":
					accounts.owner.UserID = 8
				case "owner-site":
					accounts.owner.Profile.SiteID = 8
				case "owner-profile-locked":
					accounts.owner.Profile.LockUser = 1
				case "owner-missing":
					accounts.owner = nil
				case "provider-failure":
					accounts.readFailure = errors.New("second-row fresh provider failure")
				}
			}
			response, err := reads.users(context.Background(), request)
			var failure *NativeAdminUserAccessExpiryError
			if !errors.As(err, &failure) || failure.Result.Complete || !failure.Result.RetryForbidden || failure.Result.Texts != nil || len(failure.Result.Entries) != 2 ||
				failure.Result.Entries[0].UserID != 71 || !failure.Result.Entries[0].Confirmed || failure.Result.Entries[1].UserID != 72 || failure.Result.Entries[1].Attempted || failure.Result.Entries[1].Confirmed || len(fixture.calls) != 1 || len(response.Body) != 0 {
				t.Fatal("changed second-row Cookie/authority retried or hid prior clear", scenario, response, failure, err, fixture.calls)
			}
		})
	}
}

func TestNativeAdminUserAccessExpiryHTTPReceiptFactsSurviveMalformedAndLateErrors(t *testing.T) {
	for _, scenario := range []string{"wrong-user", "wrong-site", "wrong-state", "not-attempted", "not-confirmed", "zero", "multiple", "confirmed-error", "unconfirmed-error"} {
		t.Run(scenario, func(t *testing.T) {
			reads, _, data, _, session := nativeAdminReadsTestFixture(t, "01")
			fixture := nativeExpiryHTTPInstall(t, reads)
			data.userRows = []repository.AdminManagedUser{nativeExpiryHTTPRow(t, 71, 7, "2026-11-16 00:00:00.007"), nativeExpiryHTTPRow(t, 72, 7, "2026-11-16 00:00:00.999")}
			marker := errors.New("late controlled authority/schema/close error")
			fixture.rewriteReceipt = func(receipt *repository.NativeAdminUserAccessExpiryReceipt) {
				switch scenario {
				case "wrong-user":
					receipt.UserID = 999
				case "wrong-site":
					receipt.SiteID = 999
				case "wrong-state":
					receipt.State = "invented_success"
				case "not-attempted":
					receipt.Attempted = false
				case "not-confirmed":
					receipt.Confirmed = false
				case "zero":
					receipt.Affected = 0
				case "multiple":
					receipt.Affected = 2
				case "unconfirmed-error":
					receipt.Confirmed = false
					receipt.State = "unconfirmed"
				}
			}
			if scenario == "confirmed-error" || scenario == "unconfirmed-error" {
				fixture.returnFailure = marker
			}
			response, err := reads.users(context.Background(), nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			var failure *NativeAdminUserAccessExpiryError
			if !errors.As(err, &failure) || failure.Result.Complete || failure.Result.Texts != nil || len(failure.Result.Entries) != 1 || len(fixture.calls) != 1 || len(response.Body) != 0 {
				t.Fatal("invalid receipt published/retried page", scenario, response, failure, err)
			}
			receipt := failure.Result.Entries[0]
			if failure.Result.RetryForbidden != receipt.Attempted {
				t.Fatal("attempt fact overwritten", receipt, failure.Result)
			}
			want := repository.NativeAdminUserAccessExpiryReceipt{UserID: 71, SiteID: 7, State: "clear_confirmed", Attempted: true, Confirmed: true, Affected: 1}
			fixture.rewriteReceipt(&want)
			if receipt != want {
				t.Fatal("raw writer receipt was replaced or normalized", scenario, receipt, want)
			}
			if fixture.returnFailure != nil {
				if !errors.Is(err, marker) {
					t.Fatal("writer cause lost", err)
				}
			} else if !errors.Is(err, repository.ErrNativeAdminUserAccessExpiryUnconfirmed) {
				t.Fatal("malformed receipt became success", receipt, err)
			}
			if scenario == "confirmed-error" && (!receipt.Confirmed || receipt.State != "clear_confirmed" || receipt.Affected != 1) {
				t.Fatal("confirmed write erased by late error", receipt)
			}
			if scenario == "unconfirmed-error" && (!receipt.Attempted || receipt.Confirmed || receipt.State != "unconfirmed") {
				t.Fatal("unknown write effect sanitized", receipt)
			}
		})
	}
}

func TestNativeAdminUserAccessExpiryHTTPErrorResponseDoesNotPublishPartialUsersOrRenewCookie(t *testing.T) {
	reads, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
	fixture := nativeExpiryHTTPInstall(t, reads)
	data.userRows = []repository.AdminManagedUser{nativeExpiryHTTPRow(t, 71, 7, "2026-11-16 00:00:00.007"), nativeExpiryHTTPRow(t, 72, 7, "2026-11-16 00:00:00.999"), nativeExpiryHTTPRow(t, 73, 7, "2026-11-16 00:00:00.999")}
	fixture.failAt = 1
	response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Cache-Control") != "no-store" || len(response.Result().Cookies()) != 0 || len(fixture.calls) != 2 ||
		strings.Contains(response.Body.String(), "controlled SQL transport failure") || strings.Contains(response.Body.String(), "&lt;stored&gt;") || strings.Contains(response.Body.String(), `name="chkSelect"`) || strings.Contains(response.Body.String(), "\u6709\u6548\u671f\u81f3:") {
		t.Fatal("partial SQL failure exposed user rows/error or refreshed Cookie", response.Code, response.Header(), response.Body.String(), fixture.calls)
	}
}

func TestNativeAdminUserAccessExpiryHTTPStopsAtSecondClockCancellationAndFactoryFailure(t *testing.T) {
	for _, scenario := range []string{"clock-range", "missing-clock", "canceled", "factory-error", "typed-nil-writer"} {
		t.Run(scenario, func(t *testing.T) {
			reads, _, data, _, session := nativeAdminReadsTestFixture(t, "01")
			fixture := nativeExpiryHTTPInstall(t, reads)
			data.userRows = []repository.AdminManagedUser{nativeExpiryHTTPRow(t, 71, 7, "2026-11-16 00:00:00.007"), nativeExpiryHTTPRow(t, 72, 7, "2026-11-16 00:00:00.999"), nativeExpiryHTTPRow(t, 73, 7, "2026-11-16 00:00:00.999")}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			marker := errors.New("second-row command factory failed")
			fixture.afterFirst = func() {
				switch scenario {
				case "clock-range":
					reads.dependencies.Now = func() time.Time { return time.Date(10000, 1, 1, 0, 0, 0, 0, legacy.Shanghai()) }
				case "missing-clock":
					reads.dependencies.Now = nil
				case "canceled":
					cancel()
				case "factory-error":
					reads.userAccessExpiry.command = func(repository.NativeAdminUserAccessExpiryAuthorizer) (repository.NativeAdminUserAccessExpiryWriter, error) {
						return nil, marker
					}
				case "typed-nil-writer":
					reads.userAccessExpiry.command = func(repository.NativeAdminUserAccessExpiryAuthorizer) (repository.NativeAdminUserAccessExpiryWriter, error) {
						var writer *nativeExpiryHTTPFixture
						return writer, nil
					}
				}
			}
			response, err := reads.users(ctx, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			var failure *NativeAdminUserAccessExpiryError
			if !errors.As(err, &failure) || failure.Result.Complete || !failure.Result.RetryForbidden || failure.Result.Texts != nil || len(failure.Result.Entries) != 1 || !failure.Result.Entries[0].Confirmed || len(fixture.calls) != 1 || len(response.Body) != 0 {
				t.Fatal("next-row prerequisite erased previous receipt or resumed", scenario, response, failure, err)
			}
			if scenario == "canceled" && !errors.Is(err, context.Canceled) || scenario == "factory-error" && !errors.Is(err, marker) {
				t.Fatal("failure cause lost", scenario, err)
			}
		})
	}
}
