package render

import (
	"errors"
	"reflect"
	"testing"
)

type linkDesktopItemsGetterFixture struct {
	control    *int
	collection *int
	field      any
	tracking   bool
	trace      []string
}

func linkDesktopNewItemsGetterFixture(t *testing.T, tracking bool) (*linkDesktopItemsGetterFixture, LinkDesktopListControlItemsReadonlySteps) {
	t.Helper()
	f := &linkDesktopItemsGetterFixture{control: new(int), collection: new(int), tracking: tracking}
	checkOwner := func(control any) {
		t.Helper()
		if control != f.control {
			t.Fatalf("unexpected control %v", control)
		}
	}
	p := LinkDesktopListControlItemsReadonlySteps{
		Control: f.control,
		ItemsField: func(control any) (any, error) {
			checkOwner(control)
			f.trace = append(f.trace, "field")
			return f.field, nil
		},
		NewCollection: func() (any, error) {
			f.trace = append(f.trace, "new")
			return f.collection, nil
		},
		StoreItemsField: func(control, collection any) error {
			checkOwner(control)
			f.trace = append(f.trace, "store")
			f.field = collection
			return nil
		},
		IsTrackingViewState: func(control any) (bool, error) {
			checkOwner(control)
			f.trace = append(f.trace, "tracking")
			if f.field != f.collection {
				t.Fatal("tracking queried before field store")
			}
			return f.tracking, nil
		},
		TrackViewState: func(collection any) error {
			f.trace = append(f.trace, "track")
			if collection != f.collection {
				t.Fatalf("unexpected collection %v", collection)
			}
			return nil
		},
	}
	return f, p
}

func linkDesktopAssertItemsGetterTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace = %v, want %v", got, want)
	}
}

func TestLinkDesktopItemsGetterCreateUntrackedOrder(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, false)
	p.TrackViewState = nil
	got, err := ReadLinkDesktopListControlItems(p)
	if err != nil || got != f.collection || f.field != f.collection {
		t.Fatalf("result=%v field=%v error=%v", got, f.field, err)
	}
	linkDesktopAssertItemsGetterTrace(t, f.trace, []string{"field", "new", "store", "tracking", "field"})
}

func TestLinkDesktopItemsGetterCreateTrackedOrder(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	got, err := ReadLinkDesktopListControlItems(p)
	if err != nil || got != f.collection {
		t.Fatalf("result=%v error=%v", got, err)
	}
	linkDesktopAssertItemsGetterTrace(t, f.trace, []string{"field", "new", "store", "tracking", "field", "track", "field"})
}

func TestLinkDesktopItemsGetterExistingSkipsAllLazyProviders(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	f.field = f.collection
	p.NewCollection, p.StoreItemsField, p.IsTrackingViewState, p.TrackViewState = nil, nil, nil, nil
	got, err := ReadLinkDesktopListControlItems(p)
	if err != nil || got != f.collection {
		t.Fatalf("result=%v error=%v", got, err)
	}
	linkDesktopAssertItemsGetterTrace(t, f.trace, []string{"field", "field"})
}

func TestLinkDesktopItemsGetterExistingReturnsFreshField(t *testing.T) {
	first, final := new(int), new(int)
	reads := 0
	p := LinkDesktopListControlItemsReadonlySteps{ItemsField: func(any) (any, error) {
		reads++
		if reads == 1 {
			return first, nil
		}
		return final, nil
	}}
	got, err := ReadLinkDesktopListControlItems(p)
	if err != nil || got != final || reads != 2 {
		t.Fatalf("result=%v reads=%d error=%v", got, reads, err)
	}
}

func TestLinkDesktopItemsGetterExistingMayReturnFreshNull(t *testing.T) {
	reads := 0
	p := LinkDesktopListControlItemsReadonlySteps{ItemsField: func(any) (any, error) {
		reads++
		if reads == 1 {
			return new(int), nil
		}
		return nil, nil
	}}
	got, err := ReadLinkDesktopListControlItems(p)
	if err != nil || got != nil || reads != 2 {
		t.Fatalf("result=%v reads=%d error=%v", got, reads, err)
	}
}

func TestLinkDesktopItemsGetterTrackUsesFreshReceiverAndReturn(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	receiver, returned := new(int), new(int)
	reads := 0
	p.ItemsField = func(control any) (any, error) {
		if control != f.control {
			t.Fatal("wrong owner")
		}
		reads++
		switch reads {
		case 1:
			return nil, nil
		case 2:
			return receiver, nil
		default:
			return returned, nil
		}
	}
	p.TrackViewState = func(collection any) error {
		if collection != receiver {
			t.Fatal("tracking reused constructor result")
		}
		return nil
	}
	got, err := ReadLinkDesktopListControlItems(p)
	if err != nil || got != returned || reads != 3 || f.field != f.collection {
		t.Fatalf("result=%v reads=%d field=%v error=%v", got, reads, f.field, err)
	}
}

func TestLinkDesktopItemsGetterFreshNullReceiverReachesHost(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	reads := 0
	p.ItemsField = func(any) (any, error) { reads++; return nil, nil }
	failure := errors.New("original null receiver")
	p.TrackViewState = func(collection any) error {
		if collection != nil {
			t.Fatal("expected fresh null")
		}
		return failure
	}
	got, err := ReadLinkDesktopListControlItems(p)
	if got != nil || err != failure || reads != 2 || f.field != f.collection {
		t.Fatalf("result=%v reads=%d error=%v", got, reads, err)
	}
}

func TestLinkDesktopItemsGetterFirstFieldFailureStops(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	failure := errors.New("first field")
	p.ItemsField = func(any) (any, error) { return nil, failure }
	got, err := ReadLinkDesktopListControlItems(p)
	if got != nil || err != failure || f.field != nil || len(f.trace) != 0 {
		t.Fatalf("result=%v trace=%v error=%v", got, f.trace, err)
	}
}

func TestLinkDesktopItemsGetterConstructorFailureStopsBeforeStore(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	failure := errors.New("constructor")
	p.NewCollection = func() (any, error) { f.trace = append(f.trace, "new"); return nil, failure }
	got, err := ReadLinkDesktopListControlItems(p)
	if got != nil || err != failure || f.field != nil {
		t.Fatalf("result=%v field=%v error=%v", got, f.field, err)
	}
	linkDesktopAssertItemsGetterTrace(t, f.trace, []string{"field", "new"})
}

func TestLinkDesktopItemsGetterStoreFailureKeepsHostMutation(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	failure := errors.New("store provider")
	p.StoreItemsField = func(control, collection any) error {
		f.trace = append(f.trace, "store")
		f.field = collection
		return failure
	}
	got, err := ReadLinkDesktopListControlItems(p)
	if got != nil || err != failure || f.field != f.collection {
		t.Fatalf("result=%v field=%v error=%v", got, f.field, err)
	}
	linkDesktopAssertItemsGetterTrace(t, f.trace, []string{"field", "new", "store"})
}

func TestLinkDesktopItemsGetterTrackingQueryFailureLeavesStoredCollection(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	failure := errors.New("tracking query")
	p.IsTrackingViewState = func(any) (bool, error) { f.trace = append(f.trace, "tracking"); return false, failure }
	got, err := ReadLinkDesktopListControlItems(p)
	if got != nil || err != failure || f.field != f.collection {
		t.Fatalf("result=%v field=%v error=%v", got, f.field, err)
	}
	linkDesktopAssertItemsGetterTrace(t, f.trace, []string{"field", "new", "store", "tracking"})
}

func TestLinkDesktopItemsGetterTrackFailureDoesNotRetryOnNextGetter(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	failure := errors.New("track")
	tracks := 0
	p.TrackViewState = func(any) error { tracks++; return failure }
	got, err := ReadLinkDesktopListControlItems(p)
	if got != nil || err != failure || f.field != f.collection {
		t.Fatalf("first result=%v field=%v error=%v", got, f.field, err)
	}
	got, err = ReadLinkDesktopListControlItems(p)
	if got != f.collection || err != nil || tracks != 1 {
		t.Fatalf("second result=%v tracks=%d error=%v", got, tracks, err)
	}
}

func TestLinkDesktopItemsGetterTrackedFieldFailureStopsBeforeTrack(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	failure := errors.New("track receiver field")
	reads := 0
	p.ItemsField = func(any) (any, error) {
		reads++
		if reads == 2 {
			return nil, failure
		}
		return f.field, nil
	}
	got, err := ReadLinkDesktopListControlItems(p)
	if got != nil || err != failure || reads != 2 || f.field != f.collection {
		t.Fatalf("result=%v reads=%d error=%v", got, reads, err)
	}
	linkDesktopAssertItemsGetterTrace(t, f.trace, []string{"new", "store", "tracking"})
}

func TestLinkDesktopItemsGetterFinalFieldFailureKeepsTrackEffect(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	failure := errors.New("final field")
	reads, tracks := 0, 0
	p.ItemsField = func(any) (any, error) {
		reads++
		if reads == 3 {
			return nil, failure
		}
		return f.field, nil
	}
	p.TrackViewState = func(any) error { tracks++; return nil }
	got, err := ReadLinkDesktopListControlItems(p)
	if got != nil || err != failure || tracks != 1 || f.field != f.collection {
		t.Fatalf("result=%v tracks=%d error=%v", got, tracks, err)
	}
}

func TestLinkDesktopItemsGetterMissingReachedProvidersRemainPending(t *testing.T) {
	for _, stage := range []string{"field", "new", "store", "tracking", "track"} {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewItemsGetterFixture(t, true)
			switch stage {
			case "field":
				p.ItemsField = nil
			case "new":
				p.NewCollection = nil
			case "store":
				p.StoreItemsField = nil
			case "tracking":
				p.IsTrackingViewState = nil
			case "track":
				p.TrackViewState = nil
			}
			got, err := ReadLinkDesktopListControlItems(p)
			if got != nil || err == nil {
				t.Fatalf("result=%v error=%v", got, err)
			}
			if stage == "tracking" || stage == "track" {
				if f.field != f.collection {
					t.Fatal("lost stored collection")
				}
			} else if f.field != nil {
				t.Fatal("stored before reached provider")
			}
		})
	}
}

func TestLinkDesktopItemsGetterLaterTrackingDoesNotRetroactivelyTrack(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, false)
	if _, err := ReadLinkDesktopListControlItems(p); err != nil {
		t.Fatal(err)
	}
	f.tracking = true
	f.trace = nil
	if _, err := ReadLinkDesktopListControlItems(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopAssertItemsGetterTrace(t, f.trace, []string{"field", "field"})
}

func TestLinkDesktopItemsGetterExplicitBaseReaderUsesCallOwner(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, true)
	p.Control = "unused template owner"
	reader := LinkDesktopListControlItemsBaseReader(p)
	got, err := reader(f.control)
	if err != nil || got != f.collection || p.Control != "unused template owner" {
		t.Fatalf("result=%v template=%v error=%v", got, p.Control, err)
	}
}

func TestLinkDesktopItemsGetterBindersKeepExistingVirtualOverrides(t *testing.T) {
	owner, overridden := new(int), new(int)
	override := func(control any) (any, error) {
		if control != owner {
			t.Fatal("wrong virtual owner")
		}
		return overridden, nil
	}
	base := func(any) (any, error) { t.Fatal("base replaced override"); return nil, nil }
	standard := LinkDesktopListControlItemsStandardRenderSteps(LinkDesktopStandardListRenderSteps{Items: override}, base)
	selection := LinkDesktopListControlItemsSelectionSteps(LinkDesktopDropDownListSelectionSteps{Items: override}, base)
	for _, reader := range []func(any) (any, error){standard.Items, selection.Items} {
		got, err := reader(owner)
		if err != nil || got != overridden {
			t.Fatalf("result=%v error=%v", got, err)
		}
	}
}

func TestLinkDesktopItemsGetterBindersUseExplicitResolvedReader(t *testing.T) {
	f, p := linkDesktopNewItemsGetterFixture(t, false)
	reader := LinkDesktopListControlItemsBaseReader(p)
	standard := LinkDesktopListControlItemsStandardRenderSteps(LinkDesktopStandardListRenderSteps{}, reader)
	selection := LinkDesktopListControlItemsSelectionSteps(LinkDesktopDropDownListSelectionSteps{}, reader)
	for _, read := range []func(any) (any, error){standard.Items, selection.Items} {
		got, err := read(f.control)
		if err != nil || got != f.collection {
			t.Fatalf("result=%v error=%v", got, err)
		}
	}
}

func TestLinkDesktopItemsGetterUnresolvedBindersDoNotInventBase(t *testing.T) {
	standard := LinkDesktopListControlItemsStandardRenderSteps(LinkDesktopStandardListRenderSteps{}, nil)
	selection := LinkDesktopListControlItemsSelectionSteps(LinkDesktopDropDownListSelectionSteps{}, nil)
	if standard.Items != nil || selection.Items != nil {
		t.Fatal("unresolved virtual getter silently received base body")
	}
}
