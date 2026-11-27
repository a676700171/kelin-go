package main

import (
	"context"
	"net/url"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeGamesHomepageOriginalEmptySIDMenu(t *testing.T) {
	for _, sid := range []string{"", "guest-generated", "confirmed-member"} {
		page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: sid}
		query, err := nativeAccountGamesModuleQuery("siteid=1000&classid=882&sid=", page)
		if err != nil || query.Get("siteid") != "1000" || query.Get("classid") != "882" || !query.Has("sid") || query.Get("sid") != "" {
			t.Fatalf("original menu changed or rejected: query=%v err=%v", query, err)
		}
		target, err := frontend.NativePageURL(frontend.NativeGamesDirectoryPath + "?" + query.Encode())
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(target)
		if err != nil || u.Path != frontend.NativeGamesDirectoryPath || u.Query().Get("classid") != "882" {
			t.Fatal("original destination lost", target, err)
		}
	}
}

func TestNativeGamesHomepageMenuRejectsForeignScope(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "confirmed-member"}
	for _, raw := range []string{"siteid=1001&classid=882&sid=", "siteid=1000&classid=-1", "siteid=1000&classid=0882", "siteid=1000&classid=882&sid=foreign", "siteid=1000&SITEID=1000&classid=882", "siteid=1000&classid=882&sid=&SID=", "siteid=1000&classid=882&unknown=1", "siteid=1000&classid=882&sid=%"} {
		if _, err := nativeAccountGamesModuleQuery(raw, page); err == nil {
			t.Fatal("foreign or ambiguous descriptor accepted", raw)
		}
	}
	query, err := nativeAccountGamesModuleQuery("SITEID=1000&CLASSID=882&SID=confirmed-member", page)
	if err != nil || query.Get("sid") != page.SID {
		t.Fatal("same identity rejected", query, err)
	}
}

func TestNativeGamesHomepageEmptySIDStillRequiresInstalledOwner(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "guest-generated"}
	var registrar *nativeAccountGamesDirectoryRegistrar
	if target, err := registrar.ResolveNativeHomepageModuleTarget(context.Background(), "/Games/gamesindex.aspx?siteid=1000&classid=882&sid=", page); err == nil || target != "" {
		t.Fatal("missing real owner exposed a link", target, err)
	}
}
