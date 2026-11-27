package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

func TestNativeAdminAssignedMenuUsesExplicitNativeDestinations(t *testing.T) {
	menu := &auth.NativeAdminMenu{ID: 2, SiteID: 7, UserIDs: ",72,", Content: `[{"name":"assigned","smalllistVo":[{"name":"user","url":"/hjw/UserManage.aspx?sid=[sid]&x=1","img":"/NetImages/me.gif","rank":9,"HangBiaoShi":1},{"name":"unknown","url":"/bbs/unmigrated.aspx"}]}]`}
	groups, err := nativeAssignedAdminMenu(menu, 7, 72, "sid&raw")
	if err != nil || len(groups) != 1 || len(groups[0].Items) != 2 {
		t.Fatal("stored JSON menu was not preserved", err)
	}
	item := groups[0].Items[0]
	target, err := url.Parse(item.URL)
	if err != nil || target.Path != "/admin/usermanage.html" || target.Query().Get("sid") != "sid&raw" || target.Query().Get("x") != "1" || item.Pending || item.Image != "/NetImages/me.gif" {
		t.Fatal("native target/context changed", item, err)
	}
	if item := groups[0].Items[1]; item.Label != "unknown" || !item.Pending || item.URL != "" {
		t.Fatal("unmigrated item was discarded or activated", item)
	}
	routes := nativeAdminRoutes(LegacyFlow{})
	for _, target := range nativeAssignedAdminDestinations {
		if _, exists := routes[target]; !exists {
			t.Fatal("menu target is not a registered native route", target)
		}
	}
	for _, value := range []string{"javascript:alert(1)", "https://outside.test/admin/usermanage.html?sid=[sid]", "//outside.test/admin/usermanage.html", "../admin/usermanage.html", "/admin/../admin/usermanage.html", "/admin\\usermanage.html", "/admin/usermanage.html#x", "/admin/usermanage.html?x=%zz"} {
		if target := nativeAssignedAdminMenuURL(value, "private-sid"); target != "" {
			t.Fatal("unknown or external configuration became a menu target", value, target)
		}
	}
}

func TestNativeAdminAssignedMenuRejectsMalformedAndForeignConfiguration(t *testing.T) {
	for _, content := range []string{"", "null", "{}", "[null]", `[{"name":"x"}]`, `[{"smalllistVo":[null]}]`, `[{"smalllistVo":[]}] trailing`} {
		menu := &auth.NativeAdminMenu{ID: 2, SiteID: 7, UserIDs: ",72,", Content: content}
		if groups, err := nativeAssignedAdminMenu(menu, 7, 72, ""); err == nil || groups != nil {
			t.Fatal("invalid JSON silently became the default menu", content)
		}
	}
	for _, menu := range []*auth.NativeAdminMenu{nil, {ID: 2, SiteID: 8, UserIDs: ",72,", Content: "[]"}, {ID: 2, SiteID: 7, UserIDs: ",172,", Content: "[]"}} {
		if groups, err := nativeAssignedAdminMenu(menu, 7, 72, ""); err == nil || groups != nil {
			t.Fatal("foreign menu accepted")
		}
	}
}

func TestNativeAdminAssignedMenuOriginalSessionAndOwnerIsolation(t *testing.T) {
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	session.SetString("Cache:ManagerLvl", "01")
	session.SetString("Cache:UserID", "72")
	session.SetString("Cache:SiteId", "7")
	session.SetString("Cache:SID", "same-sid")
	session.SetAdminMenu(&auth.NativeAdminMenu{ID: 2, SiteID: 7, UserIDs: ",72,", Content: `[{"name":"only assigned","smalllistVo":[{"name":"profile","url":"UserModify.aspx?UserID=72"}]}]`})
	flow := LegacyFlow{Sessions: store}
	request := httptest.NewRequest(http.MethodGet, "/admin/left.html", nil)
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	response, err := flow.ServeNativeAdminLeft(context.Background(), request)
	body := string(response.Body)
	if err != nil || response.Status != 200 || !strings.Contains(body, "only assigned") || !strings.Contains(body, "/admin/usermodify.html?UserID=72") || strings.Contains(body, "shortcuts\"") || strings.Contains(body, "系统管理") || strings.Contains(body, ".aspx") {
		t.Fatal("assigned Session menu was ignored or expanded", err)
	}
	session.SetString("Cache:UserID", "7")
	response, err = flow.ServeNativeAdminLeft(context.Background(), request)
	if err != nil || !strings.Contains(string(response.Body), "系统管理") || strings.Contains(string(response.Body), "only assigned") {
		t.Fatal("owner consumed deputy configuration", err)
	}
	session.SetString("Cache:ManagerLvl", "02")
	response, err = flow.ServeNativeAdminLeft(context.Background(), request)
	if err != nil || response.Header.Get("Location") != "/admin/login.html" {
		t.Fatal("member opened a management menu", err)
	}
}
