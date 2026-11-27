package auth

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func bookListPendingFixture(t *testing.T) (*WAPBookListState, WAPBookListNewSteps, *WAPBBSList, *WAPAdShowModel) {
	t.Helper()
	text := legacy.TextFromString
	s, err := NewWAPBookListState(func() (legacy.Text, error) { return text("original-instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.ClassID, s.SiteID, s.HTTPStart = text("0"), text("1000"), text("http://site.test/")
	s.Site = &WAPUserModel{MaxPerPageDefault: 10}
	s.ERROR = text("untouched-error")
	s.List = &WAPBBSList{Rows: []*WAPBBSModel{NewWAPBBSModel()}}
	list, ad := &WAPBBSList{Rows: []*WAPBBSModel{NewWAPBBSModel()}}, NewWAPAdShowModel()
	owner := &struct{ name string }{"saved-owner"}
	p := WAPBookListNewSteps{
		Model: WAPBodyUserSteps{UserNumber: func(model any, name string) (int64, error) {
			return model.(*WAPUserModel).MaxPerPageDefault, nil
		}},
		RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
		NewBBS:       func(legacy.Text) (any, error) { return owner, nil },
		Count:        func(any, legacy.Text) (int32, error) { return 27, nil },
		GetList: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSList, error) {
			return list, nil
		},
		CheckCurrentPage: func(int64, int64, int64) (int64, error) { return 2, nil },
		LinkTOP: func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			return text("top"), nil
		},
		Link: func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			return text("link"), nil
		},
		NewAd:   func(legacy.Text) (any, error) { return owner, nil },
		AdModel: func(any, legacy.Text) (*WAPAdShowModel, error) { return ad, nil },
		Query:   func() (legacy.Text, error) { return text("bbs/book_list.aspx?action=new&siteid=1000"), nil },
		Visit:   func(legacy.Text) error { return nil },
	}
	return s, p, list, ad
}

func TestWAPBookListMissingDependenciesBypassExceptionFormatter(t *testing.T) {
	for _, name := range []string{"NewBBS", "Count", "GetList", "Visit"} {
		t.Run(name, func(t *testing.T) {
			s, p, returnedList, returnedAd := bookListPendingFixture(t)
			initialList, initialAd, initialError := s.List, s.Ad, s.ERROR
			stage := ""
			switch name {
			case "NewBBS":
				p.NewBBS, stage = nil, "bbs-new"
			case "Count":
				p.Count, stage = nil, "bbs-count"
			case "GetList":
				p.GetList, stage = nil, "bbs-list"
			case "Visit":
				p.Visit, stage = nil, "visit"
			}
			formatterCalls := 0
			p.ExceptionString = func(error) (legacy.Text, error) {
				formatterCalls++
				return legacy.TextFromString("must-not-render-pending"), nil
			}
			var events []*WAPBookListEvent
			p.Observe = func(e *WAPBookListEvent) error { events = append(events, e); return nil }
			err := ShowWAPBookListNew(s, p)
			if !errors.Is(err, ErrWAPBookListPending) || formatterCalls != 0 || !reflect.DeepEqual(s.ERROR, initialError) {
				t.Fatalf("pending was caught/formatted: error=%v formatter=%d ERROR=%v", err, formatterCalls, s.ERROR)
			}
			if len(events) == 0 || events[len(events)-1].Stage != stage || events[len(events)-1].Completed {
				t.Fatalf("continued beyond incomplete %s boundary", stage)
			}
			for _, event := range events {
				if event.Stage == "exception-text" || event.Stage == "field-set" && event.Name == "ERROR" {
					t.Fatal("pending entered the original exception formatter/ERROR assignment")
				}
			}
			if name == "Visit" {
				if s.List != returnedList || s.Ad != returnedAd {
					t.Fatal("pending Visit discarded already assigned list/ad partial state")
				}
			} else if s.List != initialList || s.Ad != initialAd {
				t.Fatal("an unreached list/ad assignment ran after pending")
			}
		})
	}
}

func TestWAPBookListCallerPendingClassificationIsRetained(t *testing.T) {
	s, p, _, _ := bookListPendingFixture(t)
	initialList, initialAd, initialError := s.List, s.Ad, s.ERROR
	ownerError := errors.New("unverified owner boundary")
	wrapped := fmt.Errorf("saved owner: %w", ownerError)
	classifierCalls, formatterCalls := 0, 0
	p.IsPending = func(err error) bool { classifierCalls++; return errors.Is(err, ownerError) }
	p.GetList = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSList, error) {
		return nil, wrapped
	}
	p.ExceptionString = func(error) (legacy.Text, error) { formatterCalls++; return legacy.TextFromString("wrong"), nil }
	var events []*WAPBookListEvent
	p.Observe = func(e *WAPBookListEvent) error { events = append(events, e); return nil }
	err := ShowWAPBookListNew(s, p)
	if err != wrapped || classifierCalls != 1 || formatterCalls != 0 || !reflect.DeepEqual(s.ERROR, initialError) {
		t.Fatalf("caller pending classification lost: %v classifier=%d formatter=%d", err, classifierCalls, formatterCalls)
	}
	if s.List != initialList || s.Ad != initialAd || events[len(events)-1].Stage != "bbs-list" || events[len(events)-1].Completed {
		t.Fatal("custom owner pending executed later assignments")
	}
}

func TestWAPBookListNonPendingExceptionStillUsesOriginalCatch(t *testing.T) {
	s, p, _, _ := bookListPendingFixture(t)
	actualError := errors.New("original dependency failure")
	classifierCalls, formatterCalls := 0, 0
	p.NewBBS = func(legacy.Text) (any, error) { return nil, actualError }
	p.IsPending = func(error) bool { classifierCalls++; return false }
	p.ExceptionString = func(err error) (legacy.Text, error) {
		formatterCalls++
		if err != actualError {
			t.Fatal("original error identity was replaced")
		}
		return legacy.TextFromString("original-exception-text"), nil
	}
	if err := ShowWAPBookListNew(s, p); err != nil || classifierCalls != 1 || formatterCalls != 1 || !textEqual(s.ERROR, "original-exception-text") {
		t.Fatalf("nonpending exception stopped using original catch: %v classifier=%d formatter=%d", err, classifierCalls, formatterCalls)
	}
}

func TestWAPBookListClassAuthorityPendingBypassesOriginalCatch(t *testing.T) {
	s, common, _, _ := bookListPendingFixture(t)
	s.ClassID = legacy.TextFromString("42")
	initialList, initialAd, initialError := s.List, s.Ad, s.ERROR
	wrapped := fmt.Errorf("self authority decision: %w", ErrWAPCheckFunctionPending)
	formatterCalls := 0
	common.ExceptionString = func(error) (legacy.Text, error) {
		formatterCalls++
		return legacy.TextFromString("must-not-render-pending"), nil
	}
	var events []*WAPBookListEvent
	common.Observe = func(e *WAPBookListEvent) error { events = append(events, e); return nil }
	err := ShowWAPBookListClass(s, WAPBookListClassSteps{
		Common:    common,
		Numeric:   func(legacy.Text) (bool, error) { return false, nil },
		OpenCache: func() (legacy.Text, error) { return legacy.TextFromString("0"), nil },
		CheckFunction: func(fun legacy.Text, page int64) error {
			if fun.String() != "bbs" || page != 1 || s.Total != 27 {
				t.Fatal("function gate moved before original count or page read", fun, page, s.Total)
			}
			return wrapped
		},
	})
	if err != wrapped || formatterCalls != 0 || !reflect.DeepEqual(s.ERROR, initialError) {
		t.Fatal("authority decision pending was rendered as a business exception", err, formatterCalls, s.ERROR)
	}
	if s.List != initialList || s.Ad != initialAd || events[len(events)-1].Stage != "func-check" || events[len(events)-1].Completed {
		t.Fatal("authority pending continued into pagination/list/ad/Visit")
	}
}
