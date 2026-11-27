package httpapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeClanAll27PathsAreDistinctHTMLButNotInventedCapabilities(t *testing.T) {
	kinds := []frontend.ClanPageKind{frontend.ClanIndex, frontend.ClanInfo, frontend.ClanMain, frontend.ClanList, frontend.ClanHome, frontend.ClanProfile, frontend.ClanRule, frontend.ClanApp, frontend.ClanCreate, frontend.ClanJoin, frontend.ClanSetup, frontend.ClanAdmins, frontend.ClanMembers, frontend.ClanRequests, frontend.ClanDeleteMember, frontend.ClanDissolve, frontend.ClanQuit, frontend.ClanArena, frontend.ClanArenaChat, frontend.ClanChat, frontend.ClanPrivateChat, frontend.ClanDeleteChat, frontend.ClanAttack, frontend.ClanBuyMembers, frontend.ClanBuyPower, frontend.ClanBuyAdminPower, frontend.ClanConfig}
	paths := map[string]bool{}
	ready := 0
	for _, kind := range kinds {
		path := nativeClanPath(kind)
		if path == "" || !strings.HasSuffix(path, ".html") || paths[path] {
			t.Fatal(kind, path)
		}
		paths[path] = true
		if nativeClanSourceKindImplemented(kind) {
			ready++
		}
	}
	if len(paths) != 27 || ready != 27 {
		t.Fatal(paths, ready)
	}
	if nativeClanPath("not-original") != "" || nativeClanSourceKindImplemented("not-original") {
		t.Fatal("foreign producer falsely enabled")
	}
}

func TestNativeClanPasswordOnlyFourActualSourceKinds(t *testing.T) {
	for _, kind := range []frontend.ClanPageKind{frontend.ClanSetup, frontend.ClanDeleteMember, frontend.ClanDissolve, frontend.ClanQuit} {
		if !nativeClanNeedsPassword(kind) {
			t.Fatal(kind)
		}
	}
	for _, kind := range []frontend.ClanPageKind{frontend.ClanCreate, frontend.ClanJoin, frontend.ClanRequests, frontend.ClanConfig, frontend.ClanBuyMembers, frontend.ClanChat, frontend.ClanMembers, frontend.ClanAdmins} {
		if nativeClanNeedsPassword(kind) {
			t.Fatal("new gate added", kind)
		}
	}
}

func TestNativeClanPasswordPublicUserIsNotSealedAuthority(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/user_out.html", nil)
	values, err := legacy.ParseRequestValues("", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	page := nativeMemberResolvedPage{user: &auth.UserInfo{UserID: 1000, ManagerLevel: "00"}}
	decision, err := (&NativeClanService{}).password(r, page, values, frontend.ClanQuit)
	if err != nil || decision.Gate.Outcome != auth.NativeMemberPasswordLoginRequired || len(decision.Cookies) != 0 {
		t.Fatal(decision, err)
	}
}

func TestNativeClanBusinessClockNeverUsesHostLocalFallback(t *testing.T) {
	if _, err := (&NativeClanService{}).now(); err == nil {
		t.Fatal("nil clock silently fell back")
	}
}
