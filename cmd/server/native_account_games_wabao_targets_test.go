package main

import (
	"context"
	"net/url"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeGamesWaBaoDescriptorQueryPreservesOriginalFields(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "882", SID: "confirmed-native"}
	query, err := nativeAccountWaBaoModuleQuery("/games/waBao/book_list_bet.aspx?TOUSERID=42&toyear=2026&content=7&tostate=3&page=2&getTotal=18", page)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"siteid": "1000", "classid": "882", "sid": "confirmed-native", "touserid": "42", "toyear": "2026", "content": "7", "tostate": "3", "page": "2", "gettotal": "18"} {
		if query.Get(key) != want {
			t.Fatal(key, query)
		}
	}
	again, err := url.ParseQuery(query.Encode())
	if err != nil || len(again) != len(query) {
		t.Fatal(again, err)
	}
	for _, raw := range []string{"?siteid=1001", "?classid=-1", "?classid=00", "?sid=other", "?siteid=1000&SITEID=1000", "?unknown=x", "?page=1&page=2"} {
		if _, err := nativeAccountWaBaoModuleQuery("/games/waBao/index.aspx"+raw, page); err == nil {
			t.Fatal("different scope or ambiguous fields accepted", raw)
		}
	}
}

func TestNativeGamesWaBaoDescriptorNeedsRealInstalledHandler(t *testing.T) {
	var registrar *nativeAccountGamesDirectoryRegistrar
	if _, err := registrar.ResolveNativeWaBaoModuleTarget(context.Background(), "/games/waBao/index.aspx", frontend.PageContext{SiteID: "1000", ClassID: "0"}); err == nil {
		t.Fatal("absent registrar exposed a real control")
	}
}
