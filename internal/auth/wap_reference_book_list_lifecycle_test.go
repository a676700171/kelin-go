package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceBookListPageFixture(t *testing.T) (*WAPBookListState, WAPBookListPageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookListState(func() (legacy.Text, error) { return x("source-instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.ClassID = x("875")
	s.Class = &WAPClassModel{TypePath: x("bbs/index.aspx"), SmallImg: x("settings")}
	var trace []string
	p := WAPBookListPageSteps{
		New: WAPBookListNewSteps{RequestValue: func(name legacy.Text) (legacy.Text, error) {
			if name.String() != "action" {
				t.Fatal("unexpected request", name)
			}
			trace = append(trace, "request")
			return x("class"), nil
		}},
		IsManager: func(legacy.Text, legacy.Text) (bool, error) { trace = append(trace, "board-gate"); return true, nil },
		Class: func(current *WAPBookListState) error {
			if current != s {
				t.Fatal("copied dispatcher frame")
			}
			trace = append(trace, "old-action")
			current.SType = x("topic")
			return nil
		},
		ArrayPart: func(_ legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			if delimiter != '|' || index != 19 {
				t.Fatal("changed original footer slot")
			}
			trace = append(trace, "old-footer")
			return x(" [stype] "), nil
		},
	}
	p.Presentation = &WAPBookListPresentationLifecycle{
		Begin: func(current *WAPBookListState) error {
			if current != s {
				t.Fatal("copied beginning frame")
			}
			trace = append(trace, "hots")
			return nil
		},
		BeforeAction: func(*WAPBookListState) error { trace = append(trace, "title-color"); return nil },
		AfterPage: func(current *WAPBookListState) error {
			if current.DownLink.String() != "topic" {
				t.Fatal("user batch ran before retained footer assignment")
			}
			trace = append(trace, "users")
			return nil
		},
	}
	return s, p, &trace
}

func TestWAPReferenceBookListPresentationRetainsDispatcherOrder(t *testing.T) {
	s, p, trace := referenceBookListPageFixture(t)
	if err := LoadWAPBookListPage(s, p); err != nil {
		t.Fatal(err)
	}
	if want := []string{"hots", "request", "board-gate", "title-color", "old-action", "old-footer", "users"}; !reflect.DeepEqual(*trace, want) {
		t.Fatalf("source display/retained business sequence=%v", *trace)
	}
	s, p, trace = referenceBookListPageFixture(t)
	p.Presentation = nil
	if err := LoadWAPBookListPage(s, p); err != nil {
		t.Fatal(err)
	}
	if want := []string{"request", "board-gate", "old-action", "old-footer"}; !reflect.DeepEqual(*trace, want) {
		t.Fatalf("nil path changed=%v", *trace)
	}
}

func TestWAPReferenceBookListPresentationStopsAtFailedStage(t *testing.T) {
	for _, phase := range []string{"begin", "gate", "before-action", "action", "after-page"} {
		t.Run(phase, func(t *testing.T) {
			s, p, trace := referenceBookListPageFixture(t)
			stop := errors.New("source stage stopped")
			fail := func(*WAPBookListState) error { return stop }
			want := []string{}
			switch phase {
			case "begin":
				p.Presentation.Begin = fail
			case "gate":
				p.IsManager = func(legacy.Text, legacy.Text) (bool, error) { return false, stop }
				want = []string{"hots", "request"}
			case "before-action":
				p.Presentation.BeforeAction = fail
				want = []string{"hots", "request", "board-gate"}
			case "action":
				p.Class = fail
				want = []string{"hots", "request", "board-gate", "title-color"}
			case "after-page":
				p.Presentation.AfterPage = fail
				want = []string{"hots", "request", "board-gate", "title-color", "old-action", "old-footer"}
			}
			if err := LoadWAPBookListPage(s, p); !errors.Is(err, stop) || !reflect.DeepEqual(append([]string{}, (*trace)...), want) {
				t.Fatalf("failed phase=%s err=%v trace=%v want=%v", phase, err, *trace, want)
			}
		})
	}
}

func TestWAPReferenceBookListPresentationMissingStageIsPending(t *testing.T) {
	s, p, _ := referenceBookListPageFixture(t)
	p.Presentation.BeforeAction = nil
	if err := LoadWAPBookListPage(s, p); !errors.Is(err, ErrWAPBookListPending) {
		t.Fatal("incomplete display adapter silently selected old rendering", err)
	}
}

func TestWAPReferenceBookListSelectorRunsAfterOneAuthorizedBase(t *testing.T) {
	x := legacy.TextFromString
	body, base, _ := referenceLayoutLifecycleFixture(t, "2")
	page, err := NewWAPBookListState(func() (legacy.Text, error) { return x("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	page.WAPLoadBodyState = body
	bll, constructed, selected, requests, randoms := body.BLL, 0, 0, 0, 0
	base.Bootstrap.CloseTip = func() (legacy.Text, error) { return x(""), nil }
	base.Bootstrap.Config = func(string) (legacy.Text, error) { return x("instance"), nil }
	base.Bootstrap.NewBLL = func(legacy.Text) (any, error) { constructed++; return bll, nil }
	base.Input.NewRandom = func() (WAPChromeRandom, error) {
		randoms++
		return chromeTestRandom(func(int, int) (int, error) { return 54321, nil }), nil
	}
	stop := errors.New("retained action boundary")
	choose := func(current *WAPBookListState, old WAPBookListPageSteps) (WAPBookListPageSteps, error) {
		selected++
		if current != page || current.WAPLoadBodyState != body || current.Ver.String() != "2" || !current.SelfAuthorization.Active {
			t.Fatal("selector ran before effective version/authorization or copied frame")
		}
		old.New.RequestValue = func(legacy.Text) (legacy.Text, error) { requests++; return x("class"), nil }
		old.IsManager = func(legacy.Text, legacy.Text) (bool, error) { return true, nil }
		old.Class = func(*WAPBookListState) error { return stop }
		return old, nil
	}
	if err := LoadWAPBookListSelected(page, base, WAPBookListPageSteps{}, choose); !errors.Is(err, stop) || constructed != 1 || selected != 1 || requests != 1 || randoms != 1 {
		t.Fatalf("err=%v constructors=%d selectors=%d requests=%d randoms=%d", err, constructed, selected, requests, randoms)
	}
}

func TestWAPReferenceBookListSelectorCannotBypassFailedBase(t *testing.T) {
	s, p, _ := referenceBookListPageFixture(t)
	called := false
	err := LoadWAPBookListSelected(s, WAPHomepageSteps{}, p, func(*WAPBookListState, WAPBookListPageSteps) (WAPBookListPageSteps, error) {
		called = true
		return p, nil
	})
	if !errors.Is(err, ErrWAPBootstrapPending) || called {
		t.Fatalf("failed base selected presentation: err=%v called=%v", err, called)
	}
}
