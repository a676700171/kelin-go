package httpapp

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceNavigationPageLoadReadsOnceAndPreservesGateOrder(t *testing.T) {
	x := legacy.TextFromString
	s, err := auth.NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return x(""), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.ClassID, s.SiteID = x("0"), x("1000")
	s.Site, s.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.Class = auth.NewWAPClassModel()
	var requests, order []string
	p := (LegacyFlow{}).bindReferenceBookNavigation(auth.WAPBookViewPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			requests = append(requests, name.String())
			switch name.String() {
			case "id":
				return x("568"), nil
			case "vpage":
				return x("1001"), nil
			case "view", "viewleave":
				return x("unchanged"), nil
			default:
				return x(""), nil
			}
		},
		Model: auth.WAPBodyUserSteps{
			UserText: func(any, string) (legacy.Text, error) { return x(""), nil },
			UserNumber: func(owner any, name string) (int64, error) {
				if owner != s.User || name != "MaxPerPage_Content" {
					t.Fatal("unexpected site fallback", name)
				}
				order = append(order, "pagination")
				return 0, nil
			},
		},
		ArrayPart:   func(legacy.Text, uint16, int) (legacy.Text, error) { return x(""), nil },
		SiteDefault: func(legacy.Text, int32) (legacy.Text, error) { return x("0"), nil },
		Query:       func() (legacy.Text, error) { return x(""), nil },
		CheckViewSubMoney: func(key, _, _ legacy.Text) error {
			if key.String() != "BBS568" || s.LPage.String() != "1" {
				t.Fatal(key, s.LPage)
			}
			order = append(order, "charge")
			return nil
		},
		CheckFunction: func(feature legacy.Text, page int64) error {
			if feature.String() != "bbs" || page != 1000 || s.PageSize != 100 {
				t.Fatal(feature, page, s.PageSize)
			}
			order = append(order, "function")
			return nil
		},
		Body: func(current *auth.WAPBookViewState) error {
			if current != s || s.View.String() != "unchanged" || s.ViewLeave.String() != "unchanged" {
				t.Fatal("unrelated fields or page identity changed")
			}
			order = append(order, "body")
			return nil
		},
	})
	if err := auth.LoadWAPBookViewPage(s, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(requests, []string{"id", "lpage", "view", "viewleave", "stype", "vpage"}) || !reflect.DeepEqual(order, []string{"charge", "pagination", "function", "body"}) {
		t.Fatal(requests, order)
	}
}

func TestWAPReferenceNavigationPreservesOverridesAndPendingClassification(t *testing.T) {
	marker := errors.New("prior pending")
	var calls []string
	p := auth.WAPBookViewPageSteps{
		SetListPage: func(*auth.WAPBookViewState, legacy.Text, auth.WAPBookViewPageSteps) error {
			calls = append(calls, "list")
			return nil
		},
		Pagination: func(*auth.WAPBookViewState, auth.WAPBookViewPageSteps) error {
			calls = append(calls, "page")
			return nil
		},
		Business: auth.WAPBookViewBodySteps{
			IsPending: func(err error) bool { return err == marker },
			TitleAuthor: auth.WAPBookViewTitleAuthorSteps{PrepareURL: func(*auth.WAPBookViewState, auth.WAPBookViewTitleAuthorSteps) error {
				calls = append(calls, "url")
				return nil
			}},
			Content: auth.WAPBookViewContentSteps{BuildPageLink: func(*auth.WAPBookViewState, auth.WAPBookViewContentSteps) (legacy.Text, error) {
				calls = append(calls, "link")
				return nil, nil
			}},
			Navigation: auth.WAPBookViewNavigationSteps{GetPreNextTitle: func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (*legacy.Text, error) {
				calls = append(calls, "next")
				return nil, nil
			}},
		},
	}
	p = (LegacyFlow{}).bindReferenceBookNavigation(p)
	_ = p.SetListPage(nil, nil, p)
	_ = p.Pagination(nil, p)
	_ = p.Business.TitleAuthor.PrepareURL(nil, p.Business.TitleAuthor)
	_, _ = p.Business.Content.BuildPageLink(nil, p.Business.Content)
	_, _ = p.Business.Navigation.GetPreNextTitle(nil, nil, nil, nil, nil, nil, nil, nil)
	if !reflect.DeepEqual(calls, []string{"list", "page", "url", "link", "next"}) || !p.Business.IsPending(marker) || !p.Business.IsPending(auth.ErrWAPReferenceChromePending) || p.Business.IsPending(errors.New("ordinary")) {
		t.Fatal(calls)
	}
}
