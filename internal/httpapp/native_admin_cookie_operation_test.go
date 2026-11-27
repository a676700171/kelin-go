package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeCookieOperationFixture() (nativeAdminCookieOperation, *auth.NativeAdminOperationIdentity) {
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai())
	op := nativeAdminCookieOperation{
		Request: httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/sitedefaults.html", nil),
		Gate:    auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { return now, nil }, CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.Text{}},
		IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
	}
	identity := &auth.NativeAdminOperationIdentity{SiteID: 7, UserID: 9, ManagerLevel: legacy.TextFromString("01"), Password: legacy.TextFromString(legacy.MD5("pass")), ClassAdmins: legacy.Text{}}
	return op, identity
}

func TestNativeAdminCookieOperationPreservesLatestCredentialWithoutStorage(t *testing.T) {
	op, identity := nativeCookieOperationFixture()
	result, err := op.Authorize(context.Background(), identity, "192.0.2.1", legacy.Text{})
	if err != nil || result.Outcome != auth.NativeAdminOperationPasswordRequired || len(result.SetCookies) != 0 {
		t.Fatal("first request bypassed its password", result, err)
	}
	result, err = op.Authorize(context.Background(), identity, "192.0.2.1", legacy.TextFromString("pass"))
	if err != nil || result.Outcome != auth.NativeAdminOperationGranted || result.SiteID != 7 || result.UserID != 9 || len(result.SetCookies) != 1 {
		t.Fatal("correct password did not plan the actual Cookie", result, err)
	}
	response := &http.Response{Header: http.Header{"Set-Cookie": result.SetCookies}}
	cookies := response.Cookies()
	if len(cookies) != 1 || cookies[0].Name != "GET9" || cookies[0].Value != legacy.MD5(legacy.MD5(legacy.MD5("915"))) || cookies[0].Path != "/" || !cookies[0].Expires.Equal(time.Date(2026, 11, 15, 13, 0, 0, 0, legacy.Shanghai())) {
		t.Fatal("wrong daily Cookie", cookies)
	}
	op.Request.AddCookie(cookies[0])
	result, err = op.Authorize(context.Background(), identity, "different-IP", legacy.TextFromString("wrong"))
	if err != nil || result.Outcome != auth.NativeAdminOperationGranted || len(result.SetCookies) != 0 {
		t.Fatal("valid original Cookie was rejected or renewed", result, err)
	}
}

func TestNativeAdminCookieOperationRoleAndScopeRemainIndependent(t *testing.T) {
	for _, scenario := range []string{"missing", "locked", "scope", "ordinary", "class-admin", "disabled", "different-user-cookie"} {
		t.Run(scenario, func(t *testing.T) {
			op, identity := nativeCookieOperationFixture()
			want := auth.NativeAdminOperationForbidden
			switch scenario {
			case "missing":
				identity, want = nil, auth.NativeAdminOperationLoginRequired
			case "locked":
				identity.LockUser = 1
			case "scope":
				identity.ScopeDenied = true
			case "ordinary":
				identity.ManagerLevel = legacy.TextFromString("02")
			case "class-admin":
				identity.ManagerLevel, identity.ClassAdmins = legacy.TextFromString("02"), legacy.TextFromString("9")
				want = auth.NativeAdminOperationPasswordRequired
			case "disabled":
				op.Gate.PasswordPromptDisabled = legacy.TextFromString("1")
				want = auth.NativeAdminOperationGranted
			case "different-user-cookie":
				op.Request.AddCookie(&http.Cookie{Name: "GET8", Value: legacy.MD5(legacy.MD5(legacy.MD5("915")))})
				want = auth.NativeAdminOperationPasswordRequired
			}
			result, err := op.Authorize(context.Background(), identity, "192.0.2.1", legacy.Text{})
			if err != nil || result.Outcome != want || len(result.SetCookies) != 0 {
				t.Fatal("role/scope/cookie admission changed", result, err)
			}
		})
	}
}
