package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// These are adapter/lifecycle guards, not independent original-page evidence.
func bookViewPendingFixture(t *testing.T) (*WAPBookViewState, WAPBookViewPageSteps) {
	t.Helper()
	text := legacy.TextFromString
	s, err := NewWAPBookViewState(func(key legacy.Text) (legacy.Text, error) { return key, nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.ClassID = text("1000"), text("42")
	s.Class.TypePath = text("bbs/index.aspx")
	s.Site = &WAPUserModel{Version: text(""), MaxPerPageContent: 1000}
	s.User = &WAPUserModel{MaxPerPageContent: 200}
	s.ERROR = text("untouched-error")
	p := WAPBookViewPageSteps{
		Model: WAPBodyUserSteps{
			UserText: func(v any, key string) (legacy.Text, error) { return v.(*WAPUserModel).Version, nil },
			UserNumber: func(v any, key string) (int64, error) {
				return v.(*WAPUserModel).MaxPerPageContent, nil
			},
		},
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			if textEqual(key, "id") {
				return text("101"), nil
			}
			return text(""), nil
		},
		ShowTip:           func(legacy.Text, legacy.Text) error { t.Fatal("unreached tip"); return nil },
		Query:             func() (legacy.Text, error) { return text("bbs/book_view.aspx?siteid=1000&id=101"), nil },
		CheckViewSubMoney: func(legacy.Text, legacy.Text, legacy.Text) error { return nil },
		CheckFunction:     func(legacy.Text, int64) error { return nil },
	}
	return s, p
}

func TestWAPBookViewMissingDependenciesRetainPreparedState(t *testing.T) {
	for _, boundary := range []string{"RequestValue", "SiteDefault", "Query", "CheckViewSubMoney", "CheckFunction", "Body"} {
		t.Run(boundary, func(t *testing.T) {
			s, p := bookViewPendingFixture(t)
			initialBook, initialAd, initialError := s.Book, s.Ad, s.ERROR
			called := false
			p.Body = func(*WAPBookViewState) error { called = true; return nil }
			var sentinel error
			switch boundary {
			case "RequestValue":
				p.RequestValue = nil
			case "SiteDefault":
				sentinel = errors.New("unverified site-default adapter")
				p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return nil, sentinel }
			case "Query":
				p.Query = nil
			case "CheckViewSubMoney":
				p.CheckViewSubMoney = nil
			case "CheckFunction":
				p.CheckFunction = nil
			case "Body":
				p.Body = nil
			}
			err := LoadWAPBookViewPage(s, p)
			if sentinel != nil && err != sentinel || sentinel == nil && !errors.Is(err, ErrWAPBookViewPending) {
				t.Fatalf("pending/failure converted to success: %v", err)
			}
			if called || s.Book != initialBook || s.Ad != initialAd || !reflect.DeepEqual(s.ERROR, initialError) {
				t.Fatal("unreached body/ERROR ran or prepared model reference replaced")
			}
		})
	}
}

func TestWAPBookViewPreludeHandsOffSameFrameOnlyAfterAuthorization(t *testing.T) {
	s, p := bookViewPendingFixture(t)
	base, class, user, site := s.WAPLoadBodyState, s.Class, s.User, s.Site
	var stages []string
	p.CheckViewSubMoney = func(legacy.Text, legacy.Text, legacy.Text) error {
		stages = append(stages, "charge")
		return nil
	}
	p.CheckFunction = func(feature legacy.Text, page int64) error {
		if !textEqual(feature, "bbs") || page != 1 {
			t.Fatal("changed authorization arguments")
		}
		stages = append(stages, "function")
		return nil
	}
	stop := errors.New("business implementation pending")
	p.Body = func(current *WAPBookViewState) error {
		if current != s || current.WAPLoadBodyState != base || current.Class != class || current.User != user || current.Site != site {
			t.Fatal("copied or replaced PageWap/model frame")
		}
		stages = append(stages, "body")
		return stop
	}
	if err := LoadWAPBookViewPage(s, p); err != stop || !reflect.DeepEqual(stages, []string{"charge", "function", "body"}) {
		t.Fatal("same-frame handoff/termination order changed", err, stages)
	}
}

func TestWAPBookViewPreparationTerminalStopsBeforeBody(t *testing.T) {
	for _, boundary := range []string{"tip", "charge", "function"} {
		t.Run(boundary, func(t *testing.T) {
			s, p := bookViewPendingFixture(t)
			stop := errors.New("transport response ended")
			if boundary == "tip" {
				s.Class.TypePath = legacy.TextFromString("article/index.aspx")
				p.ShowTip = func(legacy.Text, legacy.Text) error { return stop }
			} else if boundary == "charge" {
				p.CheckViewSubMoney = func(legacy.Text, legacy.Text, legacy.Text) error { return stop }
			} else {
				p.CheckFunction = func(legacy.Text, int64) error { return stop }
			}
			p.Body = func(*WAPBookViewState) error { t.Fatal("continued after terminal response"); return nil }
			before := append(legacy.Text{}, s.ERROR...)
			if err := LoadWAPBookViewPage(s, p); err != stop || !reflect.DeepEqual(s.ERROR, before) {
				t.Fatal("prelude error entered business catch or continued", err, s.ERROR)
			}
		})
	}
}
