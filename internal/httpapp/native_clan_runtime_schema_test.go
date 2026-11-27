package httpapp

import (
	"errors"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

func clanOrdinaryPinsFixture() repository.NativeClanSchemaPins {
	pins := repository.NativeClanSchemaPins{Objects: map[string][32]byte{}}
	for _, name := range []string{"wap_clan_setting", "wap_clan_list", "wap_clan_user", "wap_clan_request", "wap_clan_user_view", "wap_clan_request_view"} {
		pins.Objects[name] = [32]byte{1}
	}
	return pins
}

func TestNativeClanOrdinarySchemaDoesNotRequireMissingPKView(t *testing.T) {
	observed := clanOrdinaryPinsFixture()
	pins, err := nativeClanRuntimeSchema(observed)
	if err != nil || len(pins) != 6 || pins["wap_clan_pk_view"] != ([32]byte{}) {
		t.Fatalf("ordinary six-object boundary changed: %v", err)
	}
	observed.Objects["wap_clan_list"] = [32]byte{2}
	if pins["wap_clan_list"] != ([32]byte{1}) {
		t.Fatal("captured pin snapshot aliases caller map")
	}
}

func TestNativeClanOrdinarySchemaStillRequiresEachOriginalView(t *testing.T) {
	for _, name := range []string{"wap_clan_setting", "wap_clan_list", "wap_clan_user", "wap_clan_request", "wap_clan_user_view", "wap_clan_request_view"} {
		observed := clanOrdinaryPinsFixture()
		delete(observed.Objects, name)
		if _, err := nativeClanRuntimeSchema(observed); !errors.Is(err, ErrNativeClanRuntime) {
			t.Fatalf("missing %s admitted: %v", name, err)
		}
	}
}

func TestNativeClanRemainingPinsAreRetainedNotSynthesized(t *testing.T) {
	observed := clanOrdinaryPinsFixture()
	observed.Objects["wap_clan_pk_message"] = [32]byte{7}
	pins, err := nativeClanRuntimeSchema(observed)
	if err != nil || pins["wap_clan_pk_message"] != ([32]byte{7}) || pins["wap_clan_pk_view"] != ([32]byte{}) {
		t.Fatalf("remaining dependencies changed: %v", err)
	}
}

func TestNativeClanHTMLSpellingsMatchDeliveredFrontendOnly(t *testing.T) {
	for kind, path := range map[frontend.ClanPageKind]string{
		frontend.ClanList: "/clan/Book_List.html", frontend.ClanCreate: "/clan/addClan.html",
		frontend.ClanJoin: "/clan/joinClan.html", frontend.ClanSetup: "/clan/setClan.html",
		frontend.ClanMembers: "/clan/user_List.html", frontend.ClanRequests: "/clan/user_join_List.html",
		frontend.ClanArena: "/clan/user_pk_List.html", frontend.ClanBuyMembers: "/clan/buyMember.html",
		frontend.ClanBuyAdminPower: "/clan/buyPowerAdmin.html", frontend.ClanConfig: "/clan/ClassConfigAll.html",
	} {
		if !nativeClanPathMatches(kind, path) || !nativeClanPathMatches(kind, nativeClanPath(kind)) {
			t.Fatalf("delivered path rejected: %s", path)
		}
		if nativeClanPathMatches(kind, path[:len(path)-5]+".aspx") || nativeClanPathMatches(frontend.ClanHome, path) {
			t.Fatalf("wrong producer or ASPX path admitted: %s", path)
		}
	}
	if nativeClanPathMatches(frontend.ClanHome, "/clan/MY.html") || nativeClanPathMatches("unknown", "") {
		t.Fatal("undeclared spelling admitted")
	}
}
