package httpapp

import (
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

func TestNativeGamesTodayStateOriginalConfigLookup(t *testing.T) {
	rows := []auth.NativeWaBaoConfig{{GameEN: "waBao", TodayTimes: 17, TodayMoney: -23}, {GameEN: "waBao", TodayTimes: 91, TodayMoney: 99}, {GameEN: "wabao", TodayTimes: 4, TodayMoney: 8}}
	count, amount := nativeGamesTodayState(rows, "waBao")
	if count != "17" || amount != "-23" {
		t.Fatalf("first exact source match differs: %s %s", count, amount)
	}
	count, amount = nativeGamesTodayState(rows, "happyTen")
	if count != "0" || amount != "0" {
		t.Fatal("successful list with no source match must preserve original zero")
	}
	count, amount = nativeGamesTodayState(nil, "stone")
	if count != "0" || amount != "0" {
		t.Fatal("original null configList fallback changed")
	}
}

func TestNativeGamesDirectoryOriginalVisibleDescriptors(t *testing.T) {
	keys := []string{"waBao", "happyTen", "stone", "touzi", "apple", "quankun", "chuiniu", "war", "lucky28", "shoot", "horse", "egg", "clan"}
	if len(nativeGamesDirectoryModules) != len(keys) {
		t.Fatal("not the thirteen visible original games")
	}
	for i, key := range keys {
		if nativeGamesDirectoryModules[i].key != key {
			t.Fatalf("original order changed at %d", i)
		}
	}
	if nativeGamesDirectoryModules[0].extra[0] != "/games/waBao/book_list.html" {
		t.Fatal("must use actual waBao history handler, not lower-case alias")
	}
}

func TestNativeGamesDirectoryClassZeroUsesEmptyOriginalClass(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{ClassID: "0"}}
	page.envelope.Site = &auth.SiteInfo{SiteID: 1000, SiteName: "do-not-copy", SiteImg: "do-not-copy.gif", SiteUpTip: "do-not-copy-introduction", SiteDownTip: "do-not-copy-footer"}
	class, err := nativeGamesClass(page)
	if err != nil || class.Name != "\u6e38\u620f\u5927\u5385" || class.ClassID != 0 || class.ParentID != 0 || class.Introduce != "" || class.DownTip != "" || class.SiteImg != "" {
		t.Fatalf("gamesindex classid=0 branch changed: %#v %v", class, err)
	}
}
