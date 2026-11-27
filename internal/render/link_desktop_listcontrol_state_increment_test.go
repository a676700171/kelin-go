package render

import (
	"errors"
	"reflect"
	"testing"
)

type linkDesktopListStateTripletFixture struct{ first, second, third any }
type linkDesktopListStateArrayFixture struct{ values []any }
type linkDesktopListStateBoxFixture struct{ value int32 }
type linkDesktopListStateItemFixture struct{ selected, enabled bool }
type linkDesktopListStateEnumeratorFixture struct {
	items []any
	index int
}
type linkDesktopListStateFixture struct {
	control, events, selectedKey, textKey *int
	items                                 *[]*linkDesktopListStateItemFixture
	baseState, itemState                  any
	indices                               *linkDesktopListStateArrayFixture
	triplet                               *linkDesktopListStateTripletFixture
	cache, created                        *linkDesktopListStateArrayFixture
	enumerator                            *linkDesktopListStateEnumeratorFixture
	types                                 map[string]*int
	runtimeType                           *int
	pages                                 []*int
	selectedEvent, textEvent              any
	saveIndices, enabled, visible         bool
	auto, javaScript, disposable          bool
	stateLoaded, baseLoaded, itemsLoaded  bool
	pageReads, typeReads, stores, boxes   int
	selectedInternal                      any
	trace                                 []string
	failAt                                string
	failure, castFailure, disposeFailure  error
}

func (f *linkDesktopListStateFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if stage == f.failAt {
		return f.failure
	}
	return nil
}

func linkDesktopNewListStateFixture(t *testing.T) (*linkDesktopListStateFixture, LinkDesktopListControlStateSteps) {
	t.Helper()
	items := []*linkDesktopListStateItemFixture{{selected: true, enabled: true}, {selected: false, enabled: true}, {selected: true, enabled: true}}
	f := &linkDesktopListStateFixture{
		control: new(int), events: new(int), selectedKey: new(int), textKey: new(int), items: &items,
		baseState: new(int), itemState: new(int), indices: &linkDesktopListStateArrayFixture{},
		types: map[string]*int{"DropDownList": new(int), "ListBox": new(int), "CheckBoxList": new(int), "RadioButtonList": new(int)},
		pages: []*int{new(int), new(int)}, saveIndices: true, enabled: true, visible: true, javaScript: true, disposable: true,
		failure: errors.New("state host failure"), castFailure: errors.New("Triplet/ListItem cast failure"),
	}
	f.runtimeType = f.types["DropDownList"]
	f.triplet = &linkDesktopListStateTripletFixture{f.baseState, f.itemState, f.indices}
	f.enumerator = &linkDesktopListStateEnumeratorFixture{items: []any{items[0], items[1], items[2]}, index: -1}
	owner := func(control any) {
		t.Helper()
		if control != f.control {
			t.Fatal("wrong control owner")
		}
	}
	p := LinkDesktopListControlStateSteps{
		Control:  f.control,
		BaseLoad: func(control, state any) error { owner(control); f.baseLoaded = true; return f.hit("base.load") },
		BaseSave: func(control any) (any, error) { owner(control); return f.baseState, f.hit("base.save") },
		CastTriplet: func(state any) (any, error) {
			if err := f.hit("triplet.cast"); err != nil {
				return nil, err
			}
			if _, ok := state.(*linkDesktopListStateTripletFixture); !ok {
				return nil, f.castFailure
			}
			return state, nil
		},
		TripletField: func(value any, field string) (any, error) {
			triplet := value.(*linkDesktopListStateTripletFixture)
			err := f.hit("field." + field)
			switch field {
			case "First":
				return triplet.first, err
			case "Second":
				return triplet.second, err
			case "Third":
				return triplet.third, err
			}
			t.Fatal("unknown raw Triplet field")
			return nil, nil
		},
		NewTriplet: func(first, second, third any) (any, error) {
			return &linkDesktopListStateTripletFixture{first, second, third}, f.hit("triplet.new")
		},
		Items: func(control any) (any, error) { owner(control); return f.items, f.hit("items") },
		Count: func(items any) (int32, error) {
			return int32(len(*items.(*[]*linkDesktopListStateItemFixture))), f.hit("count")
		},
		Item: func(items any, index int32) (any, error) {
			return (*items.(*[]*linkDesktopListStateItemFixture))[index], f.hit("item")
		},
		ItemSelected: func(item any) (bool, error) {
			return item.(*linkDesktopListStateItemFixture).selected, f.hit("selected")
		},
		CollectionLoad: func(items, state any) error { f.itemsLoaded = true; return f.hit("collection.load") },
		CollectionSave: func(items any) (any, error) { return f.itemState, f.hit("collection.save") },
		IsArrayList: func(value any) (any, error) {
			if err := f.hit("array.isinst"); err != nil {
				return nil, err
			}
			if array, ok := value.(*linkDesktopListStateArrayFixture); ok {
				return array, nil
			}
			return nil, nil
		},
		SelectInternal: func(control, indices any) error { owner(control); f.selectedInternal = indices; return f.hit("select") },
		StoreStateLoaded: func(control any, loaded bool) error {
			owner(control)
			if !loaded {
				t.Fatal("_stateLoaded false store invented")
			}
			f.stateLoaded = loaded
			return f.hit("state.loaded")
		},
		SaveSelectedIndices: func(control any) (bool, error) { owner(control); return f.saveIndices, f.hit("save.predicate") },
		SelectedIndices:     func(control any) (any, error) { owner(control); return f.indices, f.hit("indices.virtual") },
		NewArrayList: func(capacity int32) (any, error) {
			if capacity != 3 {
				t.Fatal("wrong ArrayList initial capacity")
			}
			f.created = &linkDesktopListStateArrayFixture{}
			return f.created, f.hit("array.new")
		},
		CachedIndices: func(control any) (any, error) { owner(control); return f.cache, f.hit("cache") },
		StoreCachedIndices: func(control, indices any) error {
			owner(control)
			f.cache = indices.(*linkDesktopListStateArrayFixture)
			f.stores++
			return f.hit("cache.store")
		},
		BoxInt32: func(value int32) (any, error) { f.boxes++; return &linkDesktopListStateBoxFixture{value}, f.hit("box") },
		ArrayListAdd: func(list, value any) (int32, error) {
			array := list.(*linkDesktopListStateArrayFixture)
			array.values = append(array.values, value)
			return 987, f.hit("array.add")
		},
		Events:           func(control any) (any, error) { owner(control); return f.events, f.hit("events") },
		EventSelectedKey: func() (any, error) { return f.selectedKey, f.hit("key.selected") },
		EventTextKey:     func() (any, error) { return f.textKey, f.hit("key.text") },
		EventItem: func(events, key any) (any, error) {
			if events != f.events {
				t.Fatal("wrong fresh Events receiver")
			}
			if key == f.selectedKey {
				return f.selectedEvent, f.hit("event.selected")
			}
			if key == f.textKey {
				return f.textEvent, f.hit("event.text")
			}
			t.Fatal("wrong ListControl static key")
			return nil, nil
		},
		IsEnabled:    func(control any) (bool, error) { owner(control); return f.enabled, f.hit("enabled") },
		Visible:      func(control any) (bool, error) { owner(control); return f.visible, f.hit("visible") },
		AutoPostBack: func(control any) (bool, error) { owner(control); return f.auto, f.hit("auto") },
		Page: func(control any) (any, error) {
			owner(control)
			index := f.pageReads
			f.pageReads++
			if index >= len(f.pages) {
				t.Fatal("extra Page read")
			}
			return f.pages[index], f.hit("page")
		},
		ClientJavaScript: func(page any) (bool, error) {
			if page != f.pages[1] {
				t.Fatal("JavaScript used first rather than fresh Page")
			}
			return f.javaScript, f.hit("javascript")
		},
		GetEnumerator: func(items any) (any, error) { return f.enumerator, f.hit("enumerator") },
		MoveNext: func(enumerator any) (bool, error) {
			if enumerator != f.enumerator {
				t.Fatal("wrong enumerator")
			}
			f.enumerator.index++
			return f.enumerator.index < len(f.enumerator.items), f.hit("next")
		},
		Current: func(enumerator any) (any, error) {
			if enumerator != f.enumerator {
				t.Fatal("wrong Current receiver")
			}
			return f.enumerator.items[f.enumerator.index], f.hit("current")
		},
		CastListItem: func(value any) (any, error) {
			if err := f.hit("item.cast"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*linkDesktopListStateItemFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		ItemEnabled: func(item any) (bool, error) {
			return item.(*linkDesktopListStateItemFixture).enabled, f.hit("item.enabled")
		},
		IsDisposable: func(value any) (any, error) {
			if value != f.enumerator {
				t.Fatal("wrong finally receiver")
			}
			err := f.hit("disposable.isinst")
			if f.disposable {
				return value, err
			}
			return nil, err
		},
		Dispose: func(value any) error {
			if value != f.enumerator {
				t.Fatal("wrong Dispose receiver")
			}
			err := f.hit("dispose")
			if f.disposeFailure != nil {
				return f.disposeFailure
			}
			return err
		},
		RuntimeType: func(control any) (any, error) { owner(control); f.typeReads++; return f.runtimeType, f.hit("type") },
		FrameworkType: func(name string) (any, error) {
			value, exists := f.types[name]
			if !exists {
				t.Fatal("unknown original type token")
			}
			return value, f.hit("type." + name)
		},
		ReferenceEqual: func(left, right any) (bool, error) { return left == right, f.hit("type.equal") },
	}
	return f, p
}

func linkDesktopAssertListStateTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopListStateSaveOriginalTripletOrder(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	value, err := SaveLinkDesktopListControlViewState(p)
	if err != nil {
		t.Fatal(err)
	}
	triplet := value.(*linkDesktopListStateTripletFixture)
	if triplet.first != f.baseState || triplet.second != f.itemState || triplet.third != f.indices {
		t.Fatal("base/items/indices field order or identity changed")
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"base.save", "items", "collection.save", "save.predicate", "indices.virtual", "triplet.new"})
}

func TestLinkDesktopListStateSaveAllNullReturnsNullAfterAllProviders(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.baseState, f.itemState, f.saveIndices = nil, nil, false
	p.SelectedIndices, p.NewTriplet = nil, nil
	if value, err := SaveLinkDesktopListControlViewState(p); value != nil || err != nil {
		t.Fatalf("value=%v error=%v", value, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"base.save", "items", "collection.save", "save.predicate"})
}

func TestLinkDesktopListStateSaveEmptyNonNullIndicesStillCreatesTriplet(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.baseState, f.itemState = nil, nil
	value, err := SaveLinkDesktopListControlViewState(p)
	if err != nil || value == nil || value.(*linkDesktopListStateTripletFixture).third != f.indices {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListStateSavePredicateFalseSkipsOnlyIndices(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.saveIndices = false
	p.SelectedIndices = nil
	value, err := SaveLinkDesktopListControlViewState(p)
	if err != nil || value.(*linkDesktopListStateTripletFixture).third != nil {
		t.Fatalf("value=%v error=%v", value, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"base.save", "items", "collection.save", "save.predicate", "triplet.new"})
}

func TestLinkDesktopListStateSaveErrorsStopOriginalSequence(t *testing.T) {
	stages := []string{"base.save", "items", "collection.save", "save.predicate", "indices.virtual", "triplet.new"}
	for index, stage := range stages {
		f, p := linkDesktopNewListStateFixture(t)
		f.failAt = stage
		if _, err := SaveLinkDesktopListControlViewState(p); err != f.failure {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
		linkDesktopAssertListStateTrace(t, f.trace, stages[:index+1])
	}
}

func TestLinkDesktopListStateLoadNullOnlyCallsBaseAndStoresLoaded(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	p.CastTriplet, p.Items, p.CollectionLoad, p.IsArrayList, p.SelectInternal = nil, nil, nil, nil, nil
	p.BaseLoad = func(control, state any) error {
		if control != f.control || state != nil {
			t.Fatal("null base-load arguments changed")
		}
		f.baseLoaded = true
		return f.hit("base.load")
	}
	if err := LoadLinkDesktopListControlViewState(p, nil); err != nil || !f.stateLoaded {
		t.Fatalf("loaded=%v error=%v", f.stateLoaded, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"base.load", "state.loaded"})
}

func TestLinkDesktopListStateLoadOriginalOrderAndIdentity(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	p.BaseLoad = func(control, state any) error {
		if control != f.control || state != f.baseState {
			t.Fatal("base state replaced")
		}
		f.baseLoaded = true
		return f.hit("base.load")
	}
	p.CollectionLoad = func(items, state any) error {
		if items != f.items || state != f.itemState {
			t.Fatal("item receiver/state replaced")
		}
		f.itemsLoaded = true
		return f.hit("collection.load")
	}
	if err := LoadLinkDesktopListControlViewState(p, f.triplet); err != nil || !f.stateLoaded || f.selectedInternal != f.indices {
		t.Fatalf("loaded=%v selected=%v error=%v", f.stateLoaded, f.selectedInternal, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"triplet.cast", "field.First", "base.load", "items", "field.Second", "collection.load", "field.Third", "array.isinst", "select", "state.loaded"})
}

func TestLinkDesktopListStateLoadWrongThirdIsInstSkipsSelect(t *testing.T) {
	for _, value := range []any{nil, int32(3), new(int)} {
		f, p := linkDesktopNewListStateFixture(t)
		f.triplet.third = value
		p.SelectInternal = nil
		if err := LoadLinkDesktopListControlViewState(p, f.triplet); err != nil || !f.stateLoaded || f.selectedInternal != nil {
			t.Fatalf("third=%v loaded=%v error=%v", value, f.stateLoaded, err)
		}
	}
}

func TestLinkDesktopListStateLoadCapturesItemsBeforeSecondField(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	captured := f.items
	second := new(int)
	field := p.TripletField
	p.TripletField = func(triplet any, name string) (any, error) {
		if name == "Second" {
			replacement := []*linkDesktopListStateItemFixture{}
			f.items = &replacement
			f.triplet.second = second
		}
		return field(triplet, name)
	}
	p.CollectionLoad = func(items, state any) error {
		if items != captured || items == f.items || state != second {
			t.Fatal("Items recaptured or Second read early")
		}
		return nil
	}
	if err := LoadLinkDesktopListControlViewState(p, f.triplet); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopListStateLoadErrorsRetainEarlierEffects(t *testing.T) {
	stages := []string{"triplet.cast", "field.First", "base.load", "items", "field.Second", "collection.load", "field.Third", "array.isinst", "select", "state.loaded"}
	for index, stage := range stages {
		f, p := linkDesktopNewListStateFixture(t)
		f.failAt = stage
		if err := LoadLinkDesktopListControlViewState(p, f.triplet); err != f.failure {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
		if f.baseLoaded != (index >= 2) || f.itemsLoaded != (index >= 5) || f.stateLoaded != (stage == "state.loaded") {
			t.Fatalf("stage=%s prior effects lost or loaded early", stage)
		}
		linkDesktopAssertListStateTrace(t, f.trace, stages[:index+1])
	}
}

func TestLinkDesktopListStateLoadWrongObjectFailsBeforeBase(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	if err := LoadLinkDesktopListControlViewState(p, int32(1)); err != f.castFailure || f.baseLoaded || f.stateLoaded {
		t.Fatalf("base=%v loaded=%v error=%v", f.baseLoaded, f.stateLoaded, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"triplet.cast"})
}

func TestLinkDesktopListStateSelectedIndicesFreshScanAndBoxedOrder(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	value, err := ReadLinkDesktopListControlSelectedIndices(p)
	if err != nil || value != f.cache || value != f.created || f.boxes != 2 {
		t.Fatalf("value=%v boxes=%d error=%v", value, f.boxes, err)
	}
	got := []int32{}
	for _, boxed := range f.cache.values {
		got = append(got, boxed.(*linkDesktopListStateBoxFixture).value)
	}
	if !reflect.DeepEqual(got, []int32{0, 2}) {
		t.Fatalf("indices=%v", got)
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"array.new", "cache.store", "items", "count", "items", "item", "selected", "cache", "box", "array.add", "items", "count", "items", "item", "selected", "items", "count", "items", "item", "selected", "cache", "box", "array.add", "items", "count", "cache"})
}

func TestLinkDesktopListStateSelectedIndicesAlwaysOverwritesCache(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	*f.items = nil
	first, err := ReadLinkDesktopListControlSelectedIndices(p)
	if err != nil || first == nil {
		t.Fatalf("first=%v error=%v", first, err)
	}
	second, err := ReadLinkDesktopListControlSelectedIndices(p)
	if err != nil || first == second || f.stores != 2 || f.boxes != 0 {
		t.Fatalf("stores=%d boxes=%d error=%v", f.stores, f.boxes, err)
	}
}

func TestLinkDesktopListStateSelectedIndicesCapturesCacheBeforeBox(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	*f.items = (*f.items)[:1]
	box := p.BoxInt32
	replacement := &linkDesktopListStateArrayFixture{}
	p.BoxInt32 = func(value int32) (any, error) {
		f.cache = replacement
		return box(value)
	}
	result, err := ReadLinkDesktopListControlSelectedIndices(p)
	if err != nil || result != replacement || len(f.created.values) != 1 || len(replacement.values) != 0 {
		t.Fatalf("result=%v original=%v replacement=%v error=%v", result, f.created.values, replacement.values, err)
	}
}

func TestLinkDesktopListStateSelectedIndicesFreshCacheOnReturn(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	*f.items = nil
	replacement := &linkDesktopListStateArrayFixture{}
	count := p.Count
	p.Count = func(items any) (int32, error) { f.cache = replacement; return count(items) }
	if result, err := ReadLinkDesktopListControlSelectedIndices(p); result != replacement || err != nil {
		t.Fatalf("result=%v error=%v", result, err)
	}
}

func TestLinkDesktopListStateSelectedIndicesErrorsKeepStoredCache(t *testing.T) {
	for _, stage := range []string{"array.new", "cache.store", "items", "count", "item", "selected", "cache", "box", "array.add"} {
		f, p := linkDesktopNewListStateFixture(t)
		f.failAt = stage
		if _, err := ReadLinkDesktopListControlSelectedIndices(p); err != f.failure {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
		if (f.cache != nil) != (stage != "array.new") || (stage == "array.add" && len(f.cache.values) != 1) {
			t.Fatalf("stage=%s stored/added effects lost", stage)
		}
	}
}

func TestLinkDesktopListStatePredicateSelectedRawEventShortCircuitsWithoutCast(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.selectedEvent = int32(7)
	p.EventTextKey, p.IsEnabled, p.GetEnumerator = nil, nil, nil
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); !save || err != nil {
		t.Fatalf("save=%v error=%v", save, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"events", "key.selected", "event.selected"})
}

func TestLinkDesktopListStatePredicateTextUsesFreshEvents(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.textEvent = new(int)
	item := p.EventItem
	p.EventItem = func(events, key any) (any, error) {
		value, err := item(events, key)
		if key == f.selectedKey {
			f.events = new(int)
		}
		return value, err
	}
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); !save || err != nil {
		t.Fatalf("save=%v error=%v", save, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace, []string{"events", "key.selected", "event.selected", "events", "key.text", "event.text"})
}

func TestLinkDesktopListStatePredicateDisabledAndInvisibleShortCircuit(t *testing.T) {
	for _, disabled := range []bool{true, false} {
		f, p := linkDesktopNewListStateFixture(t)
		f.enabled, f.visible = !disabled, disabled
		p.AutoPostBack, p.GetEnumerator = nil, nil
		if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); !save || err != nil {
			t.Fatalf("disabled=%v save=%v error=%v", disabled, save, err)
		}
	}
}

func TestLinkDesktopListStatePredicateAutoNullPageStillEnumerates(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.auto = true
	p.Page = func(control any) (any, error) { f.pageReads++; return nil, f.hit("page") }
	p.ClientJavaScript = nil
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); save || err != nil || f.pageReads != 1 || f.typeReads != 1 {
		t.Fatalf("save=%v pages=%d types=%d error=%v", save, f.pageReads, f.typeReads, err)
	}
}

func TestLinkDesktopListStatePredicateAutoJavaScriptFalseReadsTwoPagesThenReturns(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.auto, f.javaScript = true, false
	p.GetEnumerator = nil
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); !save || err != nil || f.pageReads != 2 || f.typeReads != 0 {
		t.Fatalf("save=%v pages=%d error=%v", save, f.pageReads, err)
	}
}

func TestLinkDesktopListStatePredicateExactFourTypesReturnFalse(t *testing.T) {
	for _, name := range []string{"DropDownList", "ListBox", "CheckBoxList", "RadioButtonList"} {
		f, p := linkDesktopNewListStateFixture(t)
		f.runtimeType = f.types[name]
		if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); save || err != nil || f.typeReads != 1 {
			t.Fatalf("name=%s save=%v types=%d error=%v", name, save, f.typeReads, err)
		}
	}
}

func TestLinkDesktopListStatePredicateDerivedTypeIsNotFrameworkIdentity(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.runtimeType = new(int)
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); !save || err != nil || f.typeReads != 1 {
		t.Fatalf("save=%v types=%d error=%v", save, f.typeReads, err)
	}
	last := f.trace[len(f.trace)-8:]
	linkDesktopAssertListStateTrace(t, last, []string{"type.DropDownList", "type.equal", "type.ListBox", "type.equal", "type.CheckBoxList", "type.equal", "type.RadioButtonList", "type.equal"})
}

func TestLinkDesktopListStatePredicateDisabledItemDisposesBeforeTrue(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	(*f.items)[0].enabled = false
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); !save || err != nil || f.typeReads != 0 || f.enumerator.index != 0 {
		t.Fatalf("save=%v types=%d index=%d error=%v", save, f.typeReads, f.enumerator.index, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace[len(f.trace)-2:], []string{"disposable.isinst", "dispose"})
}

func TestLinkDesktopListStatePredicateNormalDisposePrecedesGetType(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	p.RuntimeType = func(control any) (any, error) {
		if len(f.trace) == 0 || f.trace[len(f.trace)-1] != "dispose" {
			t.Fatal("GetType ran before finally")
		}
		f.typeReads++
		return f.runtimeType, f.hit("type")
	}
	if _, err := ReadLinkDesktopListControlSaveSelectedIndices(p); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopListStatePredicateEnumerationErrorsAlwaysDispose(t *testing.T) {
	for _, stage := range []string{"next", "current", "item.cast", "item.enabled"} {
		f, p := linkDesktopNewListStateFixture(t)
		f.failAt = stage
		if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); save || err != f.failure || f.typeReads != 0 {
			t.Fatalf("stage=%s save=%v types=%d error=%v", stage, save, f.typeReads, err)
		}
		linkDesktopAssertListStateTrace(t, f.trace[len(f.trace)-2:], []string{"disposable.isinst", "dispose"})
	}
}

func TestLinkDesktopListStatePredicateFinallyErrorReplacesBodyAndEarlyTrue(t *testing.T) {
	for _, body := range []string{"next", "disabled", "normal"} {
		f, p := linkDesktopNewListStateFixture(t)
		final := errors.New("Dispose failure")
		f.disposeFailure = final
		if body == "next" {
			f.failAt = "next"
		} else if body == "disabled" {
			(*f.items)[0].enabled = false
		}
		if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); save || err != final || f.typeReads != 0 {
			t.Fatalf("body=%s save=%v types=%d error=%v", body, save, f.typeReads, err)
		}
	}
}

func TestLinkDesktopListStatePredicateGetEnumeratorFailureDoesNotDispose(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.failAt = "enumerator"
	p.IsDisposable, p.Dispose = nil, nil
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); save || err != f.failure {
		t.Fatalf("save=%v error=%v", save, err)
	}
	if f.trace[len(f.trace)-1] != "enumerator" {
		t.Fatal("finally entered before enumerator acquisition")
	}
}

func TestLinkDesktopListStatePredicateNonDisposableStillChecksType(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.disposable = false
	p.Dispose = nil
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); save || err != nil || f.typeReads != 1 {
		t.Fatalf("save=%v types=%d error=%v", save, f.typeReads, err)
	}
}

func TestLinkDesktopListStatePredicateWrongItemCastDisposes(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	f.enumerator.items[0] = int32(8)
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); save || err != f.castFailure || f.typeReads != 0 {
		t.Fatalf("save=%v types=%d error=%v", save, f.typeReads, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace[len(f.trace)-2:], []string{"disposable.isinst", "dispose"})
}

func TestLinkDesktopListStatePredicateMissingLoopProviderStillRunsFinally(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	p.MoveNext = nil
	if save, err := ReadLinkDesktopListControlSaveSelectedIndices(p); save || err == nil || f.typeReads != 0 {
		t.Fatalf("save=%v types=%d error=%v", save, f.typeReads, err)
	}
	linkDesktopAssertListStateTrace(t, f.trace[len(f.trace)-2:], []string{"disposable.isinst", "dispose"})
}

func TestLinkDesktopListStateBaseFactoriesUseActualOwnerAndResolvedIndices(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	p.Control = "template"
	p.SelectedIndices = LinkDesktopListControlSelectedIndicesBaseReader(p)
	save := LinkDesktopListControlStateBaseSaveReader(p)
	value, err := save(f.control)
	if err != nil || value.(*linkDesktopListStateTripletFixture).third != f.cache || p.Control != "template" {
		t.Fatalf("value=%v template=%v error=%v", value, p.Control, err)
	}
	load := LinkDesktopListControlStateBaseLoadReader(p)
	if err := load(f.control, value); err != nil || !f.stateLoaded {
		t.Fatalf("loaded=%v error=%v", f.stateLoaded, err)
	}
}

func TestLinkDesktopListStatePredicateBodyBindingPreservesSuppliedProvider(t *testing.T) {
	control := new(int)
	failure := errors.New("exact internal provider")
	calls := 0
	p := LinkDesktopListControlStateSteps{
		SaveSelectedIndices: func(got any) (bool, error) {
			if got != control {
				t.Fatal("owner changed")
			}
			calls++
			return true, failure
		},
	}
	p = LinkDesktopListControlSaveIndicesBodyBinding(p)
	if save, err := p.SaveSelectedIndices(control); !save || err != failure || calls != 1 {
		t.Fatalf("save=%v calls=%d error=%v", save, calls, err)
	}
}

func TestLinkDesktopListStatePredicateBodyBindingUsesPassedOwner(t *testing.T) {
	f, p := linkDesktopNewListStateFixture(t)
	p.Control, p.SaveSelectedIndices = "template", nil
	f.selectedEvent = new(int)
	p = LinkDesktopListControlSaveIndicesBodyBinding(p)
	if save, err := p.SaveSelectedIndices(f.control); !save || err != nil || p.Control != "template" {
		t.Fatalf("save=%v template=%v error=%v", save, p.Control, err)
	}
}
