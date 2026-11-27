package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeWaBaoRealMemberGateNeedsPasswordAndPreservesCookie(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	manager := NativeWaBaoMemberManager{Gate: auth.NativeMemberPasswordGate{CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.TextFromString("0"), Now: func() (time.Time, error) { return now, nil }}}
	identity := &auth.NativeMemberPasswordIdentity{UserID: 1001, UserIDText: legacy.TextFromString("01001"), Password: legacy.TextFromString("password"), ManagerLevel: legacy.TextFromString("01")}
	values, err := legacy.ParseRequestValues("", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	p := NativeWaBaoRequest{Actor: auth.NativeWaBaoActor{UserID: 1001, Manager: true}, PasswordIdentity: identity, Values: values}
	r := httptest.NewRequest(http.MethodGet, "/games/waBao/rank_list_back.html", nil)
	_, err = manager.AuthorizeWaBaoManager(context.Background(), r, p)
	var failure *NativeWaBaoManagerFailure
	if !errors.As(err, &failure) || failure.Outcome != auth.NativeMemberPasswordRequired {
		t.Fatal("role-only gate incorrectly approved", err)
	}
	p.Values, err = legacy.ParseRequestValues("needpassword=password", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	headers, err := manager.AuthorizeWaBaoManager(context.Background(), r, p)
	if err != nil || len(headers) != 1 {
		t.Fatal(headers, err)
	}
	response := httptest.NewRecorder()
	response.Header().Add("Set-Cookie", headers[0])
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "GET01001" {
		t.Fatal("original userid text was normalized away", cookies)
	}
	r.AddCookie(cookies[0])
	p.Values = values
	if headers, err = manager.AuthorizeWaBaoManager(context.Background(), r, p); err != nil || len(headers) != 0 {
		t.Fatal("daily-cookie approval must not renew", headers, err)
	}
	p.Actor.Manager = false
	if _, err = manager.AuthorizeWaBaoManager(context.Background(), r, p); err == nil {
		t.Fatal("daily cookie bypassed role")
	}
	p.Actor.Manager = true
	p.Actor.UserID = 1002
	if _, err = manager.AuthorizeWaBaoManager(context.Background(), r, p); err == nil {
		t.Fatal("different verified identity approved")
	}
}

func TestNativeWaBaoRealMemberGateNoFixedApprovalFallback(t *testing.T) {
	p := NativeWaBaoRequest{Actor: auth.NativeWaBaoActor{UserID: 1001, Manager: true}, PasswordIdentity: &auth.NativeMemberPasswordIdentity{UserID: 1001, UserIDText: legacy.TextFromString("1001")}}
	p.Values, _ = legacy.ParseRequestValues("", nil, "utf-8")
	r := httptest.NewRequest(http.MethodGet, "/games/waBao/rank_list_back.html", nil)
	if _, err := (NativeWaBaoMemberManager{}).AuthorizeWaBaoManager(context.Background(), r, p); err == nil {
		t.Fatal("missing original gate prerequisites became success")
	}
}
