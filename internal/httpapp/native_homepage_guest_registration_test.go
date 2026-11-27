package httpapp

import (
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

func TestNativeHomepageGuestRegistrationUsesExistingNativeRoute(t *testing.T) {
	page := nativeHomepageTestPage()
	page.context.SID = "guest-sid"
	content, err := (NativeHomepageService{HTTPStart: "/"}).content(page, auth.ClassInfo{UserID: 1000, Name: "Actual site", SiteList: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	items := content.Lists["member"]
	wantKeys := []string{"member", "login", "register", "skin", "language", "mobile-agent"}
	if len(items) != len(wantKeys) {
		t.Fatalf("guest navigation count=%d items=%+v", len(items), items)
	}
	for i, key := range wantKeys {
		if items[i].Key != key {
			t.Fatalf("guest navigation order[%d]=%q, want %q", i, items[i].Key, key)
		}
	}
	if items[2].URL != frontend.RegistrationPath+"?classid=0&sid=guest-sid&siteid=1000" || items[2].PendingReason != "" {
		t.Fatalf("registration route/context = %+v", items[2])
	}
	for _, item := range items[3:] {
		if item.URL != "" || item.PendingReason == "" {
			t.Fatalf("unbound homepage preference became active: %+v", item)
		}
	}
}
