package httpapp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestNativeClanQuitAndDissolveOriginalLoginPrecedesIDParseAndDatabase(t *testing.T) {
	for _, kind := range []frontend.ClanPageKind{frontend.ClanQuit, frontend.ClanDissolve} {
		r := httptest.NewRequest(http.MethodGet, "http://fixture.test"+nativeClanPath(kind), nil)
		view := frontend.ClanPageView{Kind: kind, PageContext: frontend.PageContext{SiteID: "1000", ClassID: "0"}}
		page := nativeMemberResolvedPage{user: &auth.UserInfo{UserID: 1000, ManagerLevel: "00"}}
		read := func(name string) (legacy.Text, error) {
			if name == "id" {
				return legacy.TextFromString("not-an-int32"), nil
			}
			return legacy.Text{}, nil
		}
		var receipts []repository.NativeClanReceipt
		step, err := (&NativeClanService{}).administrationPage(r, view, page, nil, legacy.RequestValues{}, read, nil, &receipts)
		if err != nil || step.Terminal != nativeClanAdminLogin || step.Password != nil || len(receipts) != 0 {
			t.Fatal(kind, step, err)
		}
	}
}

func TestNativeClanPasswordContinuationTokenSupportsOnlyOneOriginalSource(t *testing.T) {
	store, err := NewASPNETSessionStore(time.Hour, func() time.Time { return time.Date(2026, 11, 20, 4, 0, 0, 0, time.UTC) }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	page := nativeMemberResolvedPage{}
	view := frontend.ClanPageView{Kind: frontend.ClanQuit, ID: "3", PageContext: frontend.PageContext{SiteID: "1000", ClassID: "0"}}
	token, err := nativeClanToken(session, page, view, "godel", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []struct {
		query, form string
		valid       bool
	}{
		{"csrf=" + token, "", true},
		{"", "csrf=" + token, true},
		{"csrf=" + token, "csrf=" + token, false},
		{"csrf=" + token + "&CSRF=" + token, "", false},
		{"", "csrf=" + token + "&CSRF=" + token, false},
		{"", "", false},
	} {
		values, e := legacy.ParseRequestValues(input.query, []byte(input.form), "utf-8")
		if e != nil {
			t.Fatal(e)
		}
		e = nativeClanContinuationToken(session, page, view, "godel", values)
		if (e == nil) != input.valid {
			t.Fatalf("valid=%v got=%v", input.valid, e)
		}
	}
}
