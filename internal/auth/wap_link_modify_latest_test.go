package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func latestLinkModifyDisplayFixture() (*WAPLinkModifyState, *WAPLinkModifyLatestDisplay) {
	x := legacy.TextFromString
	s := NewWAPLinkModifyState(x("fixture"))
	s.SiteID, s.ClassID, s.ID, s.Ver = x("1000"), x("8"), x("73"), x("2")
	s.LinkPaths = WAPLinkPagePaths{AdminList: "/link/admin_userlistwap.html", AdminModify: "/link/admin_wapmodify.html", Return: "/link/gourl.html"}
	s.Book = &WAPLinkModel{ID: 73, UserID: 1000, ClassID: 8, Title: x("title"), Author: x(""), Pub: x(""), Content: x("body"), Image: x("images/logo.png"), File: x("a.png|b.png"), RedirectURL: x("")}
	return s, &WAPLinkModifyLatestDisplay{CSRF: x(strings.Repeat("a", 64)), ImageEditorPath: "/link/admin_wapmodifyadd.html"}
}

func TestWAPLinkModifyLatestDisplayRequiresExplicitCapabilities(t *testing.T) {
	s, p := latestLinkModifyDisplayFixture()
	if err := ValidateWAPLinkModifyLatestDisplay(s, p); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*WAPLinkModifyState, *WAPLinkModifyLatestDisplay){
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.Ver = legacy.TextFromString("1") },
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.LinkPaths.AdminModify = "" },
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.LinkPaths.AdminList = "/link/admin.aspx" },
		func(_ *WAPLinkModifyState, p *WAPLinkModifyLatestDisplay) {
			p.ImageEditorPath = "https://other.test/edit.html"
		},
		func(_ *WAPLinkModifyState, p *WAPLinkModifyLatestDisplay) { p.CSRF = legacy.TextFromString("short") },
		func(_ *WAPLinkModifyState, p *WAPLinkModifyLatestDisplay) { p.CSRF[0] = 'G' },
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.Book.ID++ },
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.Book.UserID++ },
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.Book.ClassID++ },
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.Book.Image = nil },
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.Book.File = nil },
		func(s *WAPLinkModifyState, _ *WAPLinkModifyLatestDisplay) { s.Book.RedirectURL = nil },
	} {
		s, p := latestLinkModifyDisplayFixture()
		mutate(s, p)
		if err := ValidateWAPLinkModifyLatestDisplay(s, p); !errors.Is(err, ErrWAPLinkPending) {
			t.Errorf("incomplete display was accepted: %v", err)
		}
	}
}

func TestWAPLinkModifyLatestDisplayPreservesEmptyImageValues(t *testing.T) {
	s, p := latestLinkModifyDisplayFixture()
	s.Book.Image, s.Book.File, s.Book.RedirectURL = legacy.Text{}, legacy.Text{}, legacy.Text{}
	if err := ValidateWAPLinkModifyLatestDisplay(s, p); err != nil {
		t.Fatal("explicit empty data is different from missing model columns", err)
	}
}
