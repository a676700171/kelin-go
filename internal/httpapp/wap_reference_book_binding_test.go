package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookPageBindingLazySamePagePreparation(t *testing.T) {
	x := legacy.TextFromString
	r, err := auth.NewWAPReferenceBookViewPreparation(func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s := r.Page
	s.Class = auth.NewWAPClassModel()
	s.Class.TopicID = x("")
	s.UserID = x("0")
	frame := &wapReferenceBookViewFrame{Preparation: r}
	parts := []int{}
	p, err := (LegacyFlow{}).bindReferenceBookViewPage(context.Background(), frame, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewPageSteps{ArrayPart: func(_ legacy.Text, _ uint16, i int) (legacy.Text, error) {
		parts = append(parts, i)
		return x("1"), nil
	}})
	if err != nil || len(parts) != 0 || frame.Book != nil {
		t.Fatal("binder executed dependency", err, parts)
	}
	if err := p.AfterType(s); err != nil || r.ShowAjax.String() != "1" || r.ReplyBeforeLogin.String() != "1" || len(parts) != 2 || parts[0] != 47 || parts[1] != 12 {
		t.Fatal(err, parts, r)
	}
	if err := p.BeforeCharge(s); err != nil || r.IsNeedSecret {
		t.Fatal(err)
	}
	r.Page = bookViewLifecycleState(t)
	if err := p.AfterType(s); !errors.Is(err, auth.ErrWAPBookViewPending) {
		t.Fatal("page identity was not retained", err)
	}
	if _, err := (LegacyFlow{}).bindReferenceBookViewPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewPageSteps{}); !errors.Is(err, auth.ErrWAPBookViewPending) {
		t.Fatal(err)
	}
}

func TestWAPReferenceBookBodyCapturesReplyUserPreparation(t *testing.T) {
	x := legacy.TextFromString
	f := runtimeWAPRender(t)
	f.WAPReferenceChrome = &wapReferenceChromeStaticOwner{}
	r, err := auth.NewWAPReferenceBookViewPreparation(func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s := r.Page
	s.CurrentPage, s.PageSize = 1, 100
	s.ShowPreNextTitle = x("1")
	s.ClassID, s.SiteID, s.UserID, s.ID = x("42"), x("1000"), x("23"), x("77")
	s.Site = &auth.WAPUserModel{Version: x("")}
	s.Class.BBSFace, s.Class.BBSType = x("_"), x("_")
	s.ReplyList = &auth.WAPBBSReplyList{}
	book := auth.NewWAPBBSModel()
	book.ID, book.BookClassID = 77, 42
	book.BookTitle, book.BookPub, book.BookContent = x("title"), x("23"), x("prepared by existing content pipeline")
	frame := &wapReferenceBookViewFrame{Preparation: r}
	bbs, user, ad := new(int), new(int), new(int)
	visits, defaults := 0, 0
	p, err := f.bindReferenceBookViewPage(context.Background(), frame, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewPageSteps{
		SiteDefault: func(legacy.Text, int32) (legacy.Text, error) { defaults++; return x("1"), nil },
		Business: auth.WAPBookViewBodySteps{
			NewBBS:       func(legacy.Text) (any, error) { return bbs, nil },
			RequestValue: func(legacy.Text) (legacy.Text, error) { return x(""), nil },
			UpdateXiNuHan: func(owner any, site, id, kind legacy.Text) error {
				if owner != bbs || site.String() != "1000" || id.String() != "77" || kind.String() != "0" {
					t.Fatal("first-page counter owner or inputs changed")
				}
				return nil
			},
			GetModel: func(any, int64) (*auth.WAPBBSModel, error) { return book, nil },
			TitleAuthor: auth.WAPBookViewTitleAuthorSteps{
				NewUser:  func(legacy.Text) (any, error) { return user, nil },
				UserInfo: func(any, legacy.Text, legacy.Text) (any, error) { return auth.NewWAPUserModel(), nil },
				NewAd:    func(legacy.Text) (any, error) { return ad, nil },
				AdModel:  func(any, legacy.Text) (*auth.WAPAdShowModel, error) { return auth.NewWAPAdShowModel(), nil },
			},
			Navigation: auth.WAPBookViewNavigationSteps{
				ReplyCache: auth.WAPBookViewReplyCacheSteps{OpenCache: func() (legacy.Text, error) { return x("0"), nil }},
				Tail: auth.WAPBookViewTailSteps{Visit: func(legacy.Text) error {
					visits++
					if frame.ReplyUsers == nil || !frame.ReplyUsers.Prepared || defaults != 1 {
						t.Fatal("captured body skipped preparation")
					}
					return nil
				}},
			},
		},
	})
	if err != nil || defaults != 0 {
		t.Fatal(err, defaults)
	}
	if err := auth.LoadWAPBookViewBodyGate(s, p.Business); err != nil || visits != 1 || defaults != 1 {
		t.Fatal("real body continuation did not reach prepared nickname tail", err, visits, defaults)
	}
}
