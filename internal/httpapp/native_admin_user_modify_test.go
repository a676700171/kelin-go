package httpapp

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestNativeAdminUserModifyNativeAuxiliaryURLsRejectFakeContext(t *testing.T) {
	if !nativeAdminUserModifyURL("/admin/modifyusername00.html?siteid=1000", 1000, "/admin/modifyusername00.html") {
		t.Fatal("real admitted native path rejected")
	}
	for _, raw := range []string{"/admin/user-modify.html?siteid=1000", "/admin/modifyusername00.aspx?siteid=1000", "/admin/modifyusername00.html?siteid=2000", "/admin/modifyusername00.html?siteid=1000&siteid=1000", "/admin/modifyusername00.html?siteid=1000&SID=x", "https://fixture.invalid/admin/modifyusername00.html?siteid=1000"} {
		if nativeAdminUserModifyURL(raw, 1000, "/admin/modifyusername00.html") {
			t.Fatal("unadmitted auxiliary link accepted", raw)
		}
	}
}

func TestNativeAdminUserModifyInputClosedAndFormOnlyCSRF(t *testing.T) {
	for _, body := range []string{"siteid=1000&userid=1007&bt_ok=save", "siteid=1000&userid=1007&csrf=x&bt_ok=save&ddl_right=02&DDL_RIGHT=00", "siteid=1000&userid=1007&csrf=x&bt_ok=save&CommandType=delete", "siteid=1000&userid=1007&csrf=x&bt_ok=save&SidTimeOut=forged"} {
		values, err := legacy.ParseRequestValues("csrf=x", []byte(body), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		if err := nativeAdminUserModifyInput(values, true); err == nil {
			t.Fatal("invalid original editor submission admitted", body)
		}
	}
	values, err := legacy.ParseRequestValues("", []byte("siteid=1000&userid=1007&csrf=x&bt_ok=save&tb_money=not-a-number&tb_rmb=forged"), "utf-8")
	if err != nil || nativeAdminUserModifyInput(values, true) != nil {
		t.Fatal("readonly submitted fields must be ignored, not written", err)
	}
}

func TestNativeAdminUserModifyOriginalReturnBranchAllowsIndependentControls(t *testing.T) {
	values, err := legacy.ParseRequestValues("", []byte("siteid=1000&userid=not-a-number&csrf=x&bt_return=return&bt_ok=save&tb_password=forged"), "utf-8")
	if err != nil || nativeAdminUserModifyInput(values, true) != nil {
		t.Fatal("return was coupled to save validation", err)
	}
}

func TestNativeAdminUserModifyOriginalValidationOrderAndFallbacks(t *testing.T) {
	values, err := legacy.ParseRequestValues("", []byte("tb_nickname=x&tb_password=a&tb_repw=b&tb_mybankmoney=bad&tb_age=bad&tb_logintimes=bad&tb_shenggao=bad&tb_tizhong=bad"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	_, notice := nativeAdminUserModifyValidateOriginal(values.Form)
	if notice != "\u4e24\u6b21\u5bc6\u7801\u4e0d\u4e00\u81f4,\u8bf7\u91cd\u8f93\uff01" {
		t.Fatal("password validation no longer precedes numeric/filter work", notice)
	}
	values, err = legacy.ParseRequestValues("", []byte("tb_nickname=x&tb_password=&tb_repw=&tb_mybankmoney=19&tb_age=bad&tb_logintimes=8&tb_shenggao=bad&tb_tizhong=bad"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	validated, notice := nativeAdminUserModifyValidateOriginal(values.Form)
	if notice != "" || validated.Get("tb_age").String() != "20" || validated.Get("tb_shenggao").String() != "180" || validated.Get("tb_tizhong").String() != "120" || values.Form.Get("tb_age").String() != "bad" {
		t.Fatal(validated, notice)
	}
}

func TestNativeAdminUserModifyFieldsPreserveOriginalCardOverrideAndStoredMoney(t *testing.T) {
	user := repository.AdminManagedUser{UserID: 1007, SiteID: 1000, Values: map[string]string{"username": "member", "nickname": "original", "managerlvl": "02", "SessionTimeout": "0", "RMB": "3.1250", "money": "17", "myBankMoney": "19", "aihao": "hobby_qq_ignored", "zhiye": "user-job", "mobile": "user-mobile", "email": "user-email", "fenfuo": "unknown", "RegTime": "2026-11-18 09:20:30.000", "LastLoginTime": "2026-11-19 08:30:00.000"}}
	fields, err := nativeAdminUserModifyFields(user, map[string]string{"zhiye": "card-job", "mobile": "card-mobile", "email": "card-email", "realname": "actual-name"}, "actual-expiry")
	if err != nil || fields.Username != "member" || fields.Occupation != "card-job" || fields.Mobile != "card-mobile" || fields.Email != "card-email" || fields.Hobby != "hobby" || fields.QQ != "qq" || fields.Money != "17" || fields.RegisteredAt != "2026/11/18" || fields.LastLoginAt != "2026/11/19" || fields.AccessExpiry != "actual-expiry" {
		t.Fatal(fields, err)
	}
	if fields.RMB != "3.13" || fields.MaritalStatus != "\u5df2\u5a5a" {
		t.Fatal("original CLR f2 or first-item fallback changed", fields)
	}
}

func TestNativeAdminUserModifyOriginalRoleAndNoMoneyMutationHelpers(t *testing.T) {
	user := repository.AdminManagedUser{UserID: 1007, SiteID: 1000, Values: map[string]string{"managerlvl": "02", "money": "17"}}
	if adminUserRightCode("01", 1000, 1001, &user, "01") != "07" {
		t.Fatal("deputy granted role assignment")
	}
	user.Values["managerlvl"] = "04"
	if adminUserRightCode("01", 1000, 1001, &user, "04") != "06" {
		t.Fatal("deputy edited another administrator")
	}
	values, err := legacy.ParseRequestValues("", []byte("tb_nickname=changed&tb_money=invalid&tb_rmb=forged&tb_username=rename&tb_password=&tb_repw=&ddl_right=02"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	changes, message, err := adminUserProfileChanges(values, &user, legacy.InputFilter{})
	if err != nil || message != "" || changes["nickname"] != "changed" || changes["money"] != nil || changes["RMB"] != nil || changes["username"] != nil || changes["password"] != nil {
		t.Fatal(changes, message, err)
	}
}

func TestNativeAdminUserModifyRegistrarNeverClaimsUnregisteredNavigation(t *testing.T) {
	service := &NativeAdminUserModifyService{}
	if _, ready := service.NativeAdminUserModifyNavigation(1000); ready {
		t.Fatal("unregistered editor advertised")
	}
	if service.RegisterNativeRoutes(gin.New()) == nil {
		t.Fatal("empty services registered")
	}
	if _, err := service.LoadAdminUserModifyPage(context.Background(), &http.Request{Method: http.MethodDelete}); err == nil {
		t.Fatal("unsupported method admitted")
	}
	service.registered = true
	navigation, ready := service.NativeAdminUserModifyNavigation(1000)
	if !ready || navigation.SelectionParameter != "userid" || !navigation.SingleSelection || !strings.HasPrefix(navigation.URL, frontend.AdminUserModifyPath+"?") {
		t.Fatal(navigation, ready)
	}
}

func TestNativeAdminUserModifyConstructorRequiresRealPopupAndExpiryDependencies(t *testing.T) {
	if _, err := NewNativeAdminUserModifyService(&NativeAdminReads{}, &repository.NativeAdminUserModifyRepository{}, nil); err == nil {
		t.Fatal("missing original popup services qualified")
	}
}

func TestNativeAdminUserModifyValidationEchoDoesNotLeakPasswordOrTrustReadOnly(t *testing.T) {
	fields := frontend.AdminUserModifyFields{Username: "original", Money: "17", RMB: "3.13", Nickname: "stored", Role: "02", BankMoney: "19", LockState: "0"}
	values, err := legacy.ParseRequestValues("", []byte("tb_nickname=invalid-current&tb_mybankmoney=bad-number&tb_money=999&tb_rmb=888&tb_username=forged&tb_password=secret&ddl_right=unknown&ddl_LockUser=1"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	nativeAdminUserModifyEcho(&fields, values.Form)
	if fields.Username != "original" || fields.Money != "17" || fields.RMB != "3.13" || fields.Role != "02" || fields.BankMoney != "bad-number" || fields.Nickname != "invalid-current" || fields.LockState != "1" {
		t.Fatal(fields)
	}
}

func TestNativeAdminUserModifySaveRequiresOriginalNumericAndSelectionControls(t *testing.T) {
	values, err := legacy.ParseRequestValues("", []byte("tb_nickname=x&ddl_right=02"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if nativeAdminUserModifySaveControls(values.Form) == nil {
		t.Fatal("partial request bypassed original numeric validation")
	}
}
