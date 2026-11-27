package render

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"kelin-go/internal/repository"

	"golang.org/x/net/html"
)

func nativeAdminUserDeleteTestButton(t *testing.T, body string) *html.Node {
	t.Helper()
	for _, n := range nativeAdminUserReadTestNodes(t, body, "input") {
		if nativeAdminUserReadTestAttr(n, "id") == "Button2" {
			return n
		}
	}
	t.Fatal("original Button2 is missing")
	return nil
}

func TestNativeAdminUserDeleteButtonRequiresDedicatedToken00AndValidRead(t *testing.T) {
	row := nativeAdminUserReadTestRow()
	good := AdminUserManagePage{Users: []repository.AdminManagedUser{row}, Total: 1, Page: 1, PageSize: 15, Token: "fixture-lock-token"}
	allowed := NativeAdminUserReadScope{ActorRole: "00", SiteID: 7, UserDeleteToken: "fixture-delete-token"}
	cases := []struct {
		name  string
		page  AdminUserManagePage
		scope NativeAdminUserReadScope
		ready bool
	}{{"dedicated", good, allowed, true}}
	withoutLock := good
	withoutLock.Token = ""
	cases = append(cases, struct {
		name  string
		page  AdminUserManagePage
		scope NativeAdminUserReadScope
		ready bool
	}{"no-lock-token-required", withoutLock, allowed, true})
	for _, role := range []string{"", "01", "02", "03", "04"} {
		s := allowed
		s.ActorRole = role
		cases = append(cases, struct {
			name  string
			page  AdminUserManagePage
			scope NativeAdminUserReadScope
			ready bool
		}{"role-" + role, good, s, false})
	}
	noToken, noSite := allowed, allowed
	noToken.UserDeleteToken = ""
	noSite.SiteID = 0
	cases = append(cases,
		struct {
			name  string
			page  AdminUserManagePage
			scope NativeAdminUserReadScope
			ready bool
		}{"lock-is-not-delete", good, noToken, false},
		struct {
			name  string
			page  AdminUserManagePage
			scope NativeAdminUserReadScope
			ready bool
		}{"no-site", good, noSite, false})
	for _, mutate := range []func(*AdminUserManagePage){
		func(p *AdminUserManagePage) { p.ReadFailed = true },
		func(p *AdminUserManagePage) { p.Total = -1 },
		func(p *AdminUserManagePage) { p.Total = 0 },
		func(p *AdminUserManagePage) { p.Page = 2 },
		func(p *AdminUserManagePage) { p.Users = nil },
		func(p *AdminUserManagePage) {
			p.Users = []repository.AdminManagedUser{row, row}
			p.Total = 2
			p.PageSize = 1
		},
	} {
		p := good
		mutate(&p)
		cases = append(cases, struct {
			name  string
			page  AdminUserManagePage
			scope NativeAdminUserReadScope
			ready bool
		}{"invalid-current-read", p, allowed, false})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := NativeAdminUserReadWithScope(tc.page, tc.scope)
			if found, disabled := nativeAdminUserOriginalDisabled(body, "Button2"); !found || disabled == tc.ready {
				t.Fatal("delete readiness did not require its own capability and valid current read")
			}
			button := nativeAdminUserDeleteTestButton(t, body)
			if (nativeAdminUserReadTestAttr(button, "data-user-delete-token") != "") != tc.ready {
				t.Fatal("unavailable delete token was projected")
			}
			if !tc.ready && strings.Contains(body, "fixture-delete-token") {
				t.Fatal("unavailable dedicated token leaked into markup")
			}
		})
	}
}

func TestNativeAdminUserDeleteButtonPreservesOriginalPositionAndCheckboxOrder(t *testing.T) {
	first, second := nativeAdminUserReadTestRow(), nativeAdminUserReadTestRow()
	second.UserID = 31
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{first, second, first}, Total: 3, Page: 1, PageSize: 15, Token: "fixture-lock-token", Fields: map[string]string{"DropDownList2": "00_01"}}
	body := NativeAdminUserReadWithScope(p, NativeAdminUserReadScope{ActorRole: "00", SiteID: 7, UserDeleteToken: "fixture-delete-token"})
	if !(strings.Index(body, `id="Button5"`) < strings.Index(body, `id="Button2"`) && strings.Index(body, `id="Button2"`) < strings.Index(body, `id="Button4"`)) {
		t.Fatal("original Button2 toolbar position changed")
	}
	var rows []string
	for _, n := range nativeAdminUserReadTestNodes(t, body, "input") {
		if nativeAdminUserReadTestAttr(n, "name") == "chkSelect" {
			rows = append(rows, nativeAdminUserReadTestAttr(n, "value"))
		}
	}
	if !reflect.DeepEqual(rows, []string{"72", "31", "72"}) || len(nativeAdminUserReadTestNodes(t, body, "th")) != 15 {
		t.Fatal("ordered duplicate checkbox entries or original columns changed")
	}
	if len(nativeAdminUserReadTestNodes(t, body, "form")) != 1 || len(nativeAdminUserReadTestNodes(t, body, "script")) != 1 {
		t.Fatal("delete added a row form or another script element")
	}
	button := nativeAdminUserDeleteTestButton(t, body)
	if nativeAdminUserReadTestAttr(button, "data-user-command") != "" || nativeAdminUserReadTestAttr(button, "data-user-navigation") != "" {
		t.Fatal("delete reused generic unlock/navigation handling")
	}
}

func TestNativeAdminUserDeleteButtonEscapesItsTokenWithoutReplacingLockCsrf(t *testing.T) {
	token := `fixture-delete<&"'>`
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 1, Page: 1, PageSize: 15, Token: "fixture-lock-token"}
	body := NativeAdminUserReadWithScope(p, NativeAdminUserReadScope{ActorRole: "00", SiteID: 7, UserDeleteToken: token})
	if nativeAdminUserReadTestAttr(nativeAdminUserDeleteTestButton(t, body), "data-user-delete-token") != token || strings.Contains(body, token) {
		t.Fatal("dedicated attribute token was not escaped exactly")
	}
	var csrf string
	for _, n := range nativeAdminUserReadTestNodes(t, body, "input") {
		if nativeAdminUserReadTestAttr(n, "name") == "csrf" {
			csrf = nativeAdminUserReadTestAttr(n, "value")
		}
	}
	if csrf != p.Token {
		t.Fatal("delete replaced the original lock/read csrf default")
	}
	for _, id := range []string{"Button3", "Button13"} {
		if found, disabled := nativeAdminUserOriginalDisabled(body, id); !found || disabled {
			t.Fatal("dedicated capability disabled the existing lock controls")
		}
	}
}

func TestNativeAdminUserDeleteButtonLeavesReadSearchPagerAndOtherControlsByteExact(t *testing.T) {
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 31, Page: 2, PageSize: 15, Token: "fixture-lock-token", Fields: map[string]string{"TextBox2": "query&amp;value", "sort": "userid", "direction": "asc"}}
	scope := NativeAdminUserReadScope{ActorRole: "00", SiteID: 7}
	before := NativeAdminUserReadWithScope(p, scope)
	scope.UserDeleteToken = "fixture-delete-token"
	after := NativeAdminUserReadWithScope(p, scope)
	button := regexp.MustCompile(`<input\b[^>]*\bid="Button2"[^>]*>`)
	if len(button.FindAllString(before, -1)) != 1 || len(button.FindAllString(after, -1)) != 1 || button.ReplaceAllString(before, "<Button2>") != button.ReplaceAllString(after, "<Button2>") {
		t.Fatal("delete capability changed read fields, paging, lock token, rows or another control")
	}
}

func TestNativeAdminUserDeleteButtonDedicatedScriptKeepsOneUseReadBoundaries(t *testing.T) {
	for _, want := range []string{"#Button2[data-user-delete-token]", "command.value='UserDelAllPeople';csrf.value=token", "csrf.value=csrf.defaultValue", "HTMLFormElement.prototype.submit.call(form)", "chosen.map(function(row){return row.value;}).join(',')", "window.addEventListener('pageshow'"} {
		if !strings.Contains(nativeAdminUserDeleteButtonScript, want) {
			t.Fatal("dedicated deletion boundary missing", want)
		}
	}
	for _, forbidden := range []string{"data-user-command", "fetch(", "XMLHttpRequest", "setInterval", "new Set(", ".sort(", "parseInt(", "document.cookie", ".aspx"} {
		if strings.Contains(nativeAdminUserDeleteButtonScript, forbidden) {
			t.Fatal("delete script invented normalization, replay or generic unlock handling", forbidden)
		}
	}
	if strings.Contains(nativeAdminUserReadSelectionScript, "UserDelAllPeople") {
		t.Fatal("the original generic lock/unlock handler was reused for deletion")
	}
}
