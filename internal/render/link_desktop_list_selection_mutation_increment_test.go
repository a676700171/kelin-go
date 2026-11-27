package render

import (
	"errors"
	"reflect"
	"testing"
)

type linkDesktopListMutationItemFixture struct {
	selected, enabled bool
}

type linkDesktopListMutationFixture struct {
	control      *int
	items        *[]*linkDesktopListMutationItemFixture
	trace        []string
	failAt       string
	failure      error
	stores       int
	lastItem     any
	lastSelected bool
}

func (f *linkDesktopListMutationFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if stage == f.failAt {
		return f.failure
	}
	return nil
}

func linkDesktopNewListMutationFixture(t *testing.T, count int) (*linkDesktopListMutationFixture, LinkDesktopListSelectionMutationSteps) {
	t.Helper()
	items := make([]*linkDesktopListMutationItemFixture, count)
	for index := range items {
		items[index] = &linkDesktopListMutationItemFixture{selected: true, enabled: index%2 == 0}
	}
	f := &linkDesktopListMutationFixture{control: new(int), items: &items, failure: errors.New("mutation host failure")}
	p := LinkDesktopListSelectionMutationSteps{
		Control: f.control,
		Items: func(control any) (any, error) {
			if control != f.control {
				t.Fatal("wrong control owner")
			}
			return f.items, f.hit("items")
		},
		Count: func(items any) (int32, error) {
			if items != f.items {
				t.Fatal("wrong Count receiver")
			}
			return int32(len(*items.(*[]*linkDesktopListMutationItemFixture))), f.hit("count")
		},
		Item: func(items any, index int32) (any, error) {
			if items != f.items {
				t.Fatal("wrong Item receiver")
			}
			return (*items.(*[]*linkDesktopListMutationItemFixture))[index], f.hit("item")
		},
		StoreSelected: func(item any, selected bool) error {
			f.lastItem, f.lastSelected = item, selected
			f.stores++
			item.(*linkDesktopListMutationItemFixture).selected = selected
			return f.hit("store")
		},
	}
	return f, LinkDesktopListSelectionMutationSelectedBinding(p)
}

func linkDesktopAssertListMutationTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopListMutationClearOriginalLoopOrder(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 2)
	if err := ClearLinkDesktopListSelection(p); err != nil || f.stores != 2 {
		t.Fatalf("stores=%d error=%v", f.stores, err)
	}
	for _, item := range *f.items {
		if item.selected {
			t.Fatal("selected flag not cleared")
		}
	}
	linkDesktopAssertListMutationTrace(t, f.trace, []string{"items", "count", "items", "item", "store", "items", "count", "items", "item", "store", "items", "count"})
}

func TestLinkDesktopListMutationEmptyCollectionDoesNotNeedItemOrSetter(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 0)
	p.Item, p.SetItemSelected = nil, nil
	if err := ClearLinkDesktopListSelection(p); err != nil || f.stores != 0 {
		t.Fatalf("stores=%d error=%v", f.stores, err)
	}
	linkDesktopAssertListMutationTrace(t, f.trace, []string{"items", "count"})
}

func TestLinkDesktopListMutationSignedNegativeCountSkipsBody(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 1)
	p.Count = func(any) (int32, error) { return -1, f.hit("count") }
	p.Item, p.SetItemSelected = nil, nil
	if err := ClearLinkDesktopListSelection(p); err != nil || f.stores != 0 {
		t.Fatalf("stores=%d error=%v", f.stores, err)
	}
	linkDesktopAssertListMutationTrace(t, f.trace, []string{"items", "count"})
}

func TestLinkDesktopListMutationAlreadyFalseAndDisabledItemsStillStored(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 2)
	(*f.items)[0].selected, (*f.items)[0].enabled = false, false
	(*f.items)[1].enabled = false
	if err := ClearLinkDesktopListSelection(p); err != nil || f.stores != 2 {
		t.Fatalf("stores=%d error=%v", f.stores, err)
	}
	for _, item := range *f.items {
		if item.selected || item.enabled {
			t.Fatal("clear skipped a flag or altered Enabled")
		}
	}
}

func TestLinkDesktopListMutationCountReceiverDiffersFromItemReceiver(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 1)
	old := (*f.items)[0]
	replacement := []*linkDesktopListMutationItemFixture{{selected: true}}
	count := p.Count
	p.Count = func(items any) (int32, error) {
		value, err := count(items)
		f.items = &replacement
		return value, err
	}
	if err := ClearLinkDesktopListSelection(p); err != nil || !old.selected || replacement[0].selected || f.lastItem != replacement[0] {
		t.Fatalf("old=%v replacement=%v error=%v", old.selected, replacement[0].selected, err)
	}
}

func TestLinkDesktopListMutationSetterCollectionReplacementAffectsNextCondition(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 2)
	second := (*f.items)[1]
	store := p.StoreSelected
	p.StoreSelected = func(item any, selected bool) error {
		err := store(item, selected)
		replacement := []*linkDesktopListMutationItemFixture{}
		f.items = &replacement
		return err
	}
	p.SetItemSelected = LinkDesktopListItemSelectedWriter(p)
	if err := ClearLinkDesktopListSelection(p); err != nil || f.stores != 1 || !second.selected {
		t.Fatalf("stores=%d second=%v error=%v", f.stores, second.selected, err)
	}
	linkDesktopAssertListMutationTrace(t, f.trace, []string{"items", "count", "items", "item", "store", "items", "count"})
}

func TestLinkDesktopListMutationCollectionGrowthIsNotSnapshot(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 1)
	store := p.StoreSelected
	added := &linkDesktopListMutationItemFixture{selected: true}
	p.StoreSelected = func(item any, selected bool) error {
		err := store(item, selected)
		if f.stores == 1 {
			*f.items = append(*f.items, added)
		}
		return err
	}
	p.SetItemSelected = LinkDesktopListItemSelectedWriter(p)
	if err := ClearLinkDesktopListSelection(p); err != nil || f.stores != 2 || added.selected {
		t.Fatalf("stores=%d added=%v error=%v", f.stores, added.selected, err)
	}
}

func TestLinkDesktopListMutationReachedFailuresStopWithoutRollback(t *testing.T) {
	stages := []string{"items", "count", "item", "store"}
	for _, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewListMutationFixture(t, 2)
			f.failAt = stage
			if err := ClearLinkDesktopListSelection(p); err != f.failure {
				t.Fatalf("stage=%s error=%v", stage, err)
			}
			if (*f.items)[0].selected != (stage != "store") || !(*f.items)[1].selected {
				t.Fatalf("stage=%s flags changed or rolled back", stage)
			}
			if stage == "store" && f.stores != 1 {
				t.Fatal("setter failure replayed")
			}
		})
	}
}

func TestLinkDesktopListMutationSecondCountFailureRetainsFirstWrite(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 2)
	count := p.Count
	p.Count = func(items any) (int32, error) {
		if f.stores == 1 {
			return 0, f.failure
		}
		return count(items)
	}
	if err := ClearLinkDesktopListSelection(p); err != f.failure || f.stores != 1 || (*f.items)[0].selected || !(*f.items)[1].selected {
		t.Fatalf("stores=%d error=%v", f.stores, err)
	}
}

func TestLinkDesktopListMutationSecondItemsFailureRetainsFirstWrite(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 2)
	items := p.Items
	p.Items = func(control any) (any, error) {
		if f.stores == 1 {
			return nil, f.failure
		}
		return items(control)
	}
	if err := ClearLinkDesktopListSelection(p); err != f.failure || f.stores != 1 || (*f.items)[0].selected || !(*f.items)[1].selected {
		t.Fatalf("stores=%d error=%v", f.stores, err)
	}
}

func TestLinkDesktopListMutationNullItemReachesSetterHost(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 1)
	p.Item = func(any, int32) (any, error) { return nil, nil }
	p.SetItemSelected = func(item any, selected bool) error {
		if item != nil || selected {
			t.Fatal("null item or false argument replaced")
		}
		return f.failure
	}
	if err := ClearLinkDesktopListSelection(p); err != f.failure {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListMutationMissingReachedProvidersStayPending(t *testing.T) {
	for _, stage := range []string{"items", "count", "item", "setter", "field"} {
		f, p := linkDesktopNewListMutationFixture(t, 1)
		switch stage {
		case "items":
			p.Items = nil
		case "count":
			p.Count = nil
		case "item":
			p.Item = nil
		case "setter":
			p.SetItemSelected = nil
		case "field":
			p.StoreSelected = nil
			p.SetItemSelected = LinkDesktopListItemSelectedWriter(p)
		}
		if err := ClearLinkDesktopListSelection(p); err == nil || !(*f.items)[0].selected {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
	}
}

func TestLinkDesktopListMutationSelectedSetterWritesBothValuesEveryTime(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 1)
	item := (*f.items)[0]
	for _, selected := range []bool{true, true, false, false} {
		if err := WriteLinkDesktopListItemSelected(p, item, selected); err != nil || f.lastItem != item || item.selected != selected || f.lastSelected != selected {
			t.Fatalf("selected=%v error=%v", selected, err)
		}
	}
	if f.stores != 4 || !item.enabled {
		t.Fatal("raw store skipped, duplicated or altered Enabled")
	}
}

func TestLinkDesktopListMutationSelectedSetterNullAndErrorIdentity(t *testing.T) {
	failure := errors.New("stfld null")
	calls := 0
	p := LinkDesktopListSelectionMutationSteps{
		StoreSelected: func(item any, selected bool) error {
			if item != nil || !selected {
				t.Fatal("stfld input replaced")
			}
			calls++
			return failure
		},
	}
	if err := WriteLinkDesktopListItemSelected(p, nil, true); err != failure || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}

func TestLinkDesktopListMutationExplicitBaseReaderUsesLiveControl(t *testing.T) {
	f, p := linkDesktopNewListMutationFixture(t, 1)
	p.Control = "template"
	reader := LinkDesktopListClearSelectionBaseReader(p)
	if err := reader(f.control); err != nil || f.stores != 1 || p.Control != "template" {
		t.Fatalf("stores=%d template=%v error=%v", f.stores, p.Control, err)
	}
}

func TestLinkDesktopListMutationSelectedBindingPreservesExactSuppliedWriter(t *testing.T) {
	failure := errors.New("exact host")
	item := new(int)
	calls := 0
	p := LinkDesktopListSelectionMutationSteps{
		SetItemSelected: func(got any, selected bool) error {
			if got != item || selected {
				t.Fatal("supplied writer inputs changed")
			}
			calls++
			return failure
		},
	}
	p = LinkDesktopListSelectionMutationSelectedBinding(p)
	if err := p.SetItemSelected(item, false); err != failure || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}

func TestLinkDesktopListMutationRendererBindingSharesLiveCollectionOnly(t *testing.T) {
	f, m := linkDesktopNewListMutationFixture(t, 1)
	h := LinkDesktopStandardListRenderSteps{Items: m.Items, Count: m.Count, Item: m.Item}
	p := LinkDesktopListSelectionMutationRenderBindings(LinkDesktopListSelectionMutationSteps{Control: f.control}, h)
	if p.StoreSelected != nil || p.SetItemSelected != nil {
		t.Fatal("renderer invented a mutation provider")
	}
	current := f.items
	if got, err := p.Items(f.control); got != current || err != nil {
		t.Fatalf("items=%v error=%v", got, err)
	}
	replacement := []*linkDesktopListMutationItemFixture{}
	f.items = &replacement
	if got, err := p.Items(f.control); got != f.items || got == current || err != nil {
		t.Fatalf("items=%v error=%v", got, err)
	}
	p.Count = func(any) (int32, error) { return 7, nil }
	p = LinkDesktopListSelectionMutationRenderBindings(p, h)
	if count, _ := p.Count(nil); count != 7 {
		t.Fatal("explicit Count provider replaced")
	}
}

func TestLinkDesktopListMutationPostDataBinderDoesNotInventVirtualSlot(t *testing.T) {
	m := LinkDesktopListSelectionMutationSelectedBinding(LinkDesktopListSelectionMutationSteps{})
	p := LinkDesktopDropDownPostDataMutationBindings(LinkDesktopDropDownPostDataSteps{}, m, nil)
	if p.ClearSelection != nil || p.SetItemSelected == nil || p.SelectedIndex != nil || p.FindByValueInternal != nil || p.SetPostDataSelection != nil {
		t.Fatal("binder invented virtual selection/finder or lost explicit writer")
	}
}

func TestLinkDesktopListMutationPostDataSelectionComposesExactClearAndRawStore(t *testing.T) {
	f, m := linkDesktopNewListMutationFixture(t, 3)
	p := LinkDesktopDropDownPostDataSteps{Control: f.control, Items: m.Items, Count: m.Count, Item: m.Item}
	p = LinkDesktopDropDownPostDataMutationBindings(p, m, LinkDesktopListClearSelectionBaseReader(m))
	p = LinkDesktopDropDownPostDataSelectionBinding(p)
	if err := p.SetPostDataSelection(f.control, 1); err != nil || f.stores != 4 {
		t.Fatalf("stores=%d error=%v", f.stores, err)
	}
	for index, item := range *f.items {
		if item.selected != (index == 1) {
			t.Fatalf("index=%d selected=%v", index, item.selected)
		}
	}
}

func TestLinkDesktopListMutationPostDataBinderPreservesResolvedVirtualAndSetter(t *testing.T) {
	control, item := new(int), new(int)
	failure := errors.New("resolved")
	clearCalls, setterCalls := 0, 0
	p := LinkDesktopDropDownPostDataSteps{
		ClearSelection: func(got any) error {
			if got != control {
				t.Fatal("derived control changed")
			}
			clearCalls++
			return failure
		},
		SetItemSelected: func(got any, selected bool) error {
			if got != item || !selected {
				t.Fatal("exact setter inputs changed")
			}
			setterCalls++
			return failure
		},
	}
	p = LinkDesktopDropDownPostDataMutationBindings(p, LinkDesktopListSelectionMutationSteps{}, func(any) error {
		t.Fatal("resolved virtual slot replaced with base")
		return nil
	})
	if err := p.ClearSelection(control); err != failure || clearCalls != 1 {
		t.Fatalf("clearCalls=%d error=%v", clearCalls, err)
	}
	if err := p.SetItemSelected(item, true); err != failure || setterCalls != 1 {
		t.Fatalf("setterCalls=%d error=%v", setterCalls, err)
	}
}
