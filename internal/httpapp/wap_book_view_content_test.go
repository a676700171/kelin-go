package httpapp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookViewBodyBindsContentOnSameFrame(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState(), ID: text("101"), CurrentPage: 2, PageSize: 4, ViewLeave: text("")}
	s.ClassID, s.SiteID, s.WML = text("42"), text("1000"), &auth.WAPWMLContext{}
	s.Ver, s.LPage, s.HTTPStart = text("2"), text("1"), text("/")
	book := auth.NewWAPBBSModel()
	book.ID, book.BookClassID, book.BookTitle, book.BookPub, book.BookContent = 77, 42, text("title"), text("23"), text("abcdefghij")
	user, ad := new(int), new(int)
	author, advertisement := auth.NewWAPUserModel(), auth.NewWAPAdShowModel()
	stop := errors.New("original isdown boundary")
	called := 0
	p := f.bindBookViewBody(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{
		NewBBS:       func(legacy.Text) (any, error) { return &struct{}{}, nil },
		RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
		GetModel:     func(any, int64) (*auth.WAPBBSModel, error) { return book, nil },
		IsPending:    func(err error) bool { return errors.Is(err, stop) },
		TitleAuthor: auth.WAPBookViewTitleAuthorSteps{
			NewUser:  func(legacy.Text) (any, error) { return user, nil },
			UserInfo: func(any, legacy.Text, legacy.Text) (any, error) { return author, nil },
			NewAd:    func(legacy.Text) (any, error) { return ad, nil },
			AdModel:  func(any, legacy.Text) (*auth.WAPAdShowModel, error) { return advertisement, nil },
		},
		Content: auth.WAPBookViewContentSteps{
			Next: func(frame *auth.WAPBookViewState, authorOwner, adOwner any) error {
				called++
				if frame != s || frame.Book != book || frame.Ad != advertisement || frame.ToUser != author || authorOwner != user || adOwner != ad {
					t.Fatal("content continuation copied models or changed captured owners")
				}
				if frame.Content.String() != "efgh" || frame.TotalPage != 3 || frame.CurrentPage != 2 || frame.WML.ID != 77 {
					t.Fatal("content pagination or model/route id changed")
				}
				if !strings.Contains(frame.LinkURL.String(), "&amp;id=101&amp;vpage=3") || !strings.Contains(frame.LinkURL.String(), `name="vpage"`) {
					t.Fatal("real content link did not retain raw route id and original vpage form")
				}
				return stop
			},
		},
	})
	if err := auth.LoadWAPBookViewBodyGate(s, p); !errors.Is(err, stop) || called != 1 {
		t.Fatal("content/isdown boundary became a catch or blank-page success", err, called)
	}
}

func TestBookViewContentPendingDiagnosticCannotBecomeVisibleGoError(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState(), ID: text("101"), CurrentPage: 0, PageSize: 4, ViewLeave: text("")}
	s.ClassID, s.SiteID, s.WML = text("42"), text("1000"), &auth.WAPWMLContext{}
	book := auth.NewWAPBBSModel()
	book.BookClassID, book.BookTitle, book.BookPub, book.BookContent = 42, text("title"), text("23"), text("abcdefghij")
	later := 0
	p := f.bindBookViewBody(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{
		NewBBS:       func(legacy.Text) (any, error) { return &struct{}{}, nil },
		RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
		GetModel:     func(any, int64) (*auth.WAPBBSModel, error) { return book, nil },
		TitleAuthor: auth.WAPBookViewTitleAuthorSteps{
			NewUser:  func(legacy.Text) (any, error) { return new(int), nil },
			UserInfo: func(any, legacy.Text, legacy.Text) (any, error) { return auth.NewWAPUserModel(), nil },
			NewAd:    func(legacy.Text) (any, error) { return new(int), nil },
			AdModel:  func(any, legacy.Text) (*auth.WAPAdShowModel, error) { return auth.NewWAPAdShowModel(), nil },
		},
		Content: auth.WAPBookViewContentSteps{Next: func(*auth.WAPBookViewState, any, any) error { later++; return nil }},
	})
	if err := auth.LoadWAPBookViewBodyGate(s, p); !errors.Is(err, auth.ErrWAPBookViewPending) || later != 0 || s.Content.String() != "abcdefghij" {
		t.Fatal("missing CLR diagnostic was fabricated/swallowed or ran later stage", err, later)
	}
}
