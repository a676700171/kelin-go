package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookViewContentGateRetainsPermissionsWithoutReloadingAttachment(t *testing.T) {
	for _, typ := range []int64{0, 1, 6, 7} {
		t.Run(wapBookViewChargeNumber(typ).String(), func(t *testing.T) {
			text := legacy.TextFromString
			s, err := NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return text("1"), nil })
			if err != nil {
				t.Fatal(err)
			}
			s.Book.IsDown, s.Book.ViewType, s.Book.ViewMoney, s.Book.BookPub = 1, typ, 3, text("2")
			s.UserID, s.SiteID, s.ID, s.ClassID = text("0"), text("1000"), text("101"), text("42")
			s.SID, s.HTTPStart, s.Content = text("sid"), text("/"), text("intro[go]secret<br/>attachment")
			s.Class = NewWAPClassModel()
			s.Class.SmallImg = text("")
			site := NewWAPUserModel()
			site.Version, site.SiteMoneyName = text(""), text("coin")
			s.Site = site
			owner, user, ad := new(int), new(int), new(int)
			stop := errors.New("reply/cache boundary")
			calls := 0
			p := WAPBookViewChargeSteps{
				BBS: owner,
				IndexOf: func(source, value legacy.Text) (int, error) {
					return wapBookListIndexOfForBodyTest(t, source, value), nil
				},
				BookNumber: func(b *WAPBBSModel, name string) (int64, error) {
					if b != s.Book || name == "isdown" {
						t.Fatal("common gate repeated attachment dispatch")
					}
					if name == "viewtype" {
						return b.ViewType, nil
					}
					if name == "viewmoney" {
						return b.ViewMoney, nil
					}
					t.Fatal("unexpected book getter", name)
					return 0, nil
				},
				Attachment:   func(*WAPBookViewState, any, any, legacy.Text) error { t.Fatal("attachment loaded twice"); return nil },
				FcountFlag:   func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return text(""), nil },
				RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
				CachePolicy: func(frame *WAPBookViewState, gotUser, gotAd any) error {
					if frame != s || gotUser != user || gotAd != ad {
						t.Fatal("common gate copied frame/owners")
					}
					calls++
					return stop
				},
			}
			if err := LoadWAPBookViewContentGate(s, user, ad, p); err != stop || calls != 1 {
				t.Fatal("common gate did not reach original downstream boundary", err, calls)
			}
			switch typ {
			case 0:
				if s.Content.String() != "introsecret<br/>attachment" {
					t.Fatal("ordinary attachment content changed", s.Content)
				}
			case 1:
				if s.Content.String() != "intro<br/>{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u767b\u5f55\u624d\u80fd\u67e5\u770b}" {
					t.Fatal("attachment bypassed login restriction", s.Content)
				}
			case 6, 7:
				if strings.Contains(s.Content.String(), "secret") || strings.Contains(s.Content.String(), "attachment") || !strings.Contains(s.Content.String(), "waplogin.aspx") {
					t.Fatal("attachment bypassed original paid-content restriction", s.Content)
				}
			}
		})
	}
}

func TestWAPBookViewContentGateInvalidSharedFrame(t *testing.T) {
	for _, s := range []*WAPBookViewState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookViewContentGate(s, nil, nil, WAPBookViewChargeSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid shared frame was accepted", err)
		}
	}
}
