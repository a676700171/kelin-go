package main

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func clanCapturedPoolFixture() repository.NativeAdminDirectPool {
	return repository.NativeAdminDirectPool{Binding: repository.NativeMemberCommonEffectsBinding{
		ServerUUID: "9389647c-d2a4-11f1-92c6-e43a6e12ac2d",
		Schema:     "kelin_runtime_work_a996309d38784182af838919cb9d3ae6",
		Actor:      "kelin_actor_a996309d38784182@127.0.0.1",
	}}
}

func TestNativeAccountClanPinsKeepActualMissingPKView(t *testing.T) {
	pins, err := nativeAccountClanCapturedSchema(clanCapturedPoolFixture())
	if err != nil || len(pins.Objects) != 10 || pins.Objects["wap_clan_pk_view"] != ([32]byte{}) {
		t.Fatalf("observed metadata boundary changed: %v", err)
	}
	for _, name := range []string{"wap_clan_setting", "wap_clan_list", "wap_clan_user", "wap_clan_request", "wap_clan_user_view", "wap_clan_request_view"} {
		if pins.Objects[name] == ([32]byte{}) {
			t.Fatalf("ordinary object not bound: %s", name)
		}
	}
}

func TestNativeAccountClanPinsRejectDifferentDatabaseActor(t *testing.T) {
	for _, field := range []string{"server", "schema", "actor"} {
		pool := clanCapturedPoolFixture()
		switch field {
		case "server":
			pool.Binding.ServerUUID += "-other"
		case "schema":
			pool.Binding.Schema += "-other"
		case "actor":
			pool.Binding.Actor += "-other"
		}
		if _, err := nativeAccountClanCapturedSchema(pool); !errors.Is(err, httpapp.ErrNativeClanRuntime) {
			t.Fatalf("different %s admitted: %v", field, err)
		}
	}
}

func TestNativeAccountClanExactHTMLMethodInventory(t *testing.T) {
	gets, posts := 0, 0
	for name := range nativeAccountClanPages {
		path := "/clan/" + name + ".html"
		if nativeAccountClanMethod(http.MethodGet, path) {
			gets++
		}
		if nativeAccountClanMethod(http.MethodPost, path) {
			posts++
		}
		if nativeAccountClanMethod(http.MethodGet, "/clan/"+name+".aspx") || nativeAccountClanMethod(http.MethodDelete, path) {
			t.Fatalf("non-native method/path admitted: %s", name)
		}
	}
	if gets != 38 || posts != 20 {
		t.Fatalf("inventory GET=%d POST=%d", gets, posts)
	}
	if nativeAccountClanMethod(http.MethodPost, "/clan/index.html") || nativeAccountClanMethod(http.MethodGet, "/clan/MY.html") {
		t.Fatal("undeclared frontend route admitted")
	}
}

func TestNativeAccountClanFactoryRequiresActualGamesComposition(t *testing.T) {
	owner, err := nativeAccountClanRoutes(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, repository.Users{}, nil, auth.NativeMemberPasswordGate{}, time.Now, nil)
	if err != nil || owner != nil {
		t.Fatalf("absent games opt-in changed: %v", err)
	}
	owner, err = nativeAccountClanRoutes(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, repository.Users{}, nil, auth.NativeMemberPasswordGate{}, time.Now, &nativeAccountGamesDirectoryRegistrar{})
	if !errors.Is(err, httpapp.ErrNativeClanRuntime) || owner != nil {
		t.Fatalf("unbound games admitted: %v", err)
	}
	var missing *nativeAccountClanRegistrar
	if missing.active() || missing.OriginalGamesControlInstalled(http.MethodGet, "/clan/main.html") || !errors.Is(missing.RegisterNativeRoutes(nil), httpapp.ErrNativeClanRuntime) {
		t.Fatal("nil registrar claimed an installed route")
	}
}
