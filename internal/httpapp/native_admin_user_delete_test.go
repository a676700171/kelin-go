package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeHTTPUserDeleteFixture struct {
	authorizer auth.NativeAdminUserDeleteAuthorizer
	calls      []string
	partial    int
	afterFirst func()
}

func (f *nativeHTTPUserDeleteFixture) ApplyNativeAdminUserDeleteItem(ctx context.Context, a auth.NativeAdminUserDeleteAdmission) (auth.NativeAdminUserDeleteItem, error) {
	if err := f.authorizer.RevalidateNativeAdminUserDelete(ctx, a); err != nil {
		return auth.NativeAdminUserDeleteItem{}, err
	}
	if a.Index == 0 {
		if err := f.authorizer.FreezeNativeAdminUserDeleteBatch(ctx, a); err != nil {
			return auth.NativeAdminUserDeleteItem{}, err
		}
	}
	f.calls = append(f.calls, a.RawUserID)
	item := auth.NativeAdminUserDeleteItem{Index: a.Index, UserID: a.UserID, SiteID: 2000, Outcome: auth.NativeAdminUserDeleteConfirmed, WriteAttempted: true, Deleted: true, FailedStep: -1}
	for _, table := range []string{"wap_oauth", "user", "favdetail", "favsubject", "wap_album", "wap_albumsubject", "wap_bbs", "wap_card", "wap_friends", "wap_mailaddress", "wap_mailsubject", "wap_message"} {
		item.Steps = append(item.Steps, auth.NativeAdminUserDeleteStep{Table: table, WriteAttempted: true, Confirmed: true, RowsAffected: 1})
	}
	if a.Index == f.partial {
		item.Outcome, item.Deleted, item.FailedStep = auth.NativeAdminUserDeleteUnknown, false, 2
		item.Steps = item.Steps[:2]
		return item, errors.New("third DELETE failed")
	}
	if a.Index == 0 && f.afterFirst != nil {
		f.afterFirst()
	}
	return item, nil
}
func nativeHTTPUserDeleteInstall(t *testing.T, reads *NativeAdminReads) *nativeHTTPUserDeleteFixture {
	t.Helper()
	f := &nativeHTTPUserDeleteFixture{partial: -1}
	// This private factory tests transport/auth, not real database admission.
	s := &NativeAdminUserDeleteService{reads: reads, command: func(a auth.NativeAdminUserDeleteAuthorizer) (auth.NativeAdminUserDeleteWriter, error) {
		f.authorizer = a
		return f, nil
	}}
	if err := reads.InstallNativeAdminUserDeletes(s); err != nil {
		t.Fatal(err)
	}
	return f
}
func nativeHTTPUserDeleteToken(t *testing.T, session *ASPNETSession) string {
	t.Helper()
	unlock := session.LockRequest()
	defer unlock()
	token, _ := session.GetString(nativeAdminUserDeleteCSRF)
	return token
}
func nativeHTTPUserDeleteRequest(session *ASPNETSession, token, selection string, cookie bool) *http.Request {
	r := nativeAdminSiteTestRequest(http.MethodPost, "/admin/usermanage.html", session.ID(), url.Values{"CommandType": {auth.NativeAdminUserDeleteCommand}, "hidHangBiaoShis": {selection}, "csrf": {token}, "TextBox2": {"same-search"}, "tb_page": {"2"}})
	if cookie {
		r.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
	}
	return r
}
func nativeHTTPUserDeleteFlash(t *testing.T, session *ASPNETSession) nativeAdminUserDeleteFlash {
	t.Helper()
	unlock := session.LockRequest()
	defer unlock()
	raw, _ := session.GetString(nativeAdminUserDeleteFlashKey)
	var flash nativeAdminUserDeleteFlash
	if err := json.Unmarshal([]byte(raw), &flash); err != nil {
		t.Fatal(err)
	}
	return flash
}

func TestNativeAdminUserDeleteHTTPSeparateTokenPRGAndReplay(t *testing.T) {
	reads, router, _, _, session := nativeAdminReadsTestFixture(t, "00")
	f := nativeHTTPUserDeleteInstall(t, reads)
	nativeAdminHTTPBulkInstall(t, reads, nil)
	get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	token := nativeHTTPUserDeleteToken(t, session)
	if get.Code != 200 || token == "" || token == nativeAdminHTTPBulkToken(t, session) {
		t.Fatal(get.Code, "missing or reused delete token")
	}
	post := nativeAdminSiteTestServe(router, nativeHTTPUserDeleteRequest(session, token, "0071,72", true))
	location, err := url.Parse(post.Header().Get("Location"))
	if err != nil || post.Code != 303 || location.Path != "/admin/usermanage.html" || location.Query().Get("TextBox2") != "same-search" || location.Query().Get("tb_page") != "2" || !slices.Equal(f.calls, []string{"0071", "72"}) {
		t.Fatal(post.Code, post.Header(), f.calls, err)
	}
	flash := nativeHTTPUserDeleteFlash(t, session)
	if !flash.Result.Complete || flash.Status != 200 || len(flash.Result.Entries) != 2 {
		t.Fatal(flash)
	}
	replay := nativeAdminSiteTestServe(router, nativeHTTPUserDeleteRequest(session, token, "0071,72", true))
	if replay.Code != 403 || len(f.calls) != 2 {
		t.Fatal(replay.Code, f.calls)
	}
}

func TestNativeAdminUserDeleteHTTP01HasNoTokenAndNoWrite(t *testing.T) {
	reads, router, _, _, session := nativeAdminReadsTestFixture(t, "01")
	f := nativeHTTPUserDeleteInstall(t, reads)
	get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	if get.Code != 200 || nativeHTTPUserDeleteToken(t, session) != "" {
		t.Fatal("01 deletion became a capability", get.Code)
	}
	post := nativeAdminSiteTestServe(router, nativeHTTPUserDeleteRequest(session, "guessed", "71", true))
	if post.Code != 403 || len(f.calls) != 0 {
		t.Fatal(post.Code, f.calls)
	}
}

func TestNativeAdminUserDeleteHTTPPartialAndBadLaterIDRetainPrefix(t *testing.T) {
	for _, scenario := range []string{"partial", "bad_id"} {
		t.Run(scenario, func(t *testing.T) {
			reads, router, _, _, session := nativeAdminReadsTestFixture(t, "00")
			f := nativeHTTPUserDeleteInstall(t, reads)
			nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			selection, wantStatus, wantCalls := "71,bad,73", 400, 1
			if scenario == "partial" {
				f.partial = 1
				selection, wantStatus, wantCalls = "71,72,73", 503, 2
			}
			post := nativeAdminSiteTestServe(router, nativeHTTPUserDeleteRequest(session, nativeHTTPUserDeleteToken(t, session), selection, true))
			flash := nativeHTTPUserDeleteFlash(t, session)
			if post.Code != 303 || flash.Status != wantStatus || flash.Result.Complete || flash.Result.FailedIndex != 1 || len(flash.Result.Entries) != 1 || len(f.calls) != wantCalls {
				t.Fatal(post.Code, flash, f.calls)
			}
			get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			if get.Code != wantStatus {
				t.Fatal("failed operation flashed as success", get.Code)
			}
		})
	}
}

func TestNativeAdminUserDeleteHTTPRequiresCookieAndReservationAfterFreeze(t *testing.T) {
	for _, scenario := range []string{"cookie", "reservation"} {
		t.Run(scenario, func(t *testing.T) {
			reads, router, _, _, session := nativeAdminReadsTestFixture(t, "00")
			f := nativeHTTPUserDeleteInstall(t, reads)
			if scenario == "reservation" {
				f.afterFirst = func() {
					if !session.SetString(nativeAdminUserDeleteReservation, "") {
						t.Fatal("session change failed")
					}
				}
			}
			nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			post := nativeAdminSiteTestServe(router, nativeHTTPUserDeleteRequest(session, nativeHTTPUserDeleteToken(t, session), "71,72", scenario != "cookie"))
			flash := nativeHTTPUserDeleteFlash(t, session)
			wantCalls := 0
			if scenario == "reservation" {
				wantCalls = 1
			}
			if post.Code != 303 || flash.Status != 403 || flash.Result.Complete || len(f.calls) != wantCalls {
				t.Fatal(post.Code, flash, f.calls)
			}
		})
	}
}

func TestNativeAdminUserDeleteInputRejectsMixedScopeDuplicateAndWrongCommand(t *testing.T) {
	base := url.Values{"CommandType": {auth.NativeAdminUserDeleteCommand}, "hidHangBiaoShis": {"0071,72"}, "csrf": {"token"}}
	for _, field := range []string{"siteid", "userid", "Super", "ActorRole", "needpassword", "action", "__VIEWSTATE"} {
		values := url.Values{}
		for k, v := range base {
			values[k] = v
		}
		values.Set(field, "1")
		parsed, _ := legacy.ParseRequestValues("", []byte(values.Encode()), "utf-8")
		if _, err := nativeAdminUserDeleteInput(parsed); !errors.Is(err, auth.ErrNativeAdminUserDeleteInput) {
			t.Fatal(field, err)
		}
	}
	for _, field := range []string{"CommandType", "hidHangBiaoShis", "csrf"} {
		values := url.Values{}
		for k, v := range base {
			values[k] = v
		}
		values[field] = []string{values.Get(field), values.Get(field)}
		parsed, _ := legacy.ParseRequestValues("", []byte(values.Encode()), "utf-8")
		if _, err := nativeAdminUserDeleteInput(parsed); err == nil {
			t.Fatal("duplicate accepted", field)
		}
	}
	for _, command := range []string{"DelPeople", "userdelallpeople", "Lock"} {
		values := url.Values{}
		for k, v := range base {
			values[k] = v
		}
		values.Set("CommandType", command)
		parsed, _ := legacy.ParseRequestValues("", []byte(values.Encode()), "utf-8")
		if _, err := nativeAdminUserDeleteInput(parsed); err == nil {
			t.Fatal(command)
		}
	}
}
