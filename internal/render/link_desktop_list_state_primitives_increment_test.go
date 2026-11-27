package render

import (
	"errors"
	"reflect"
	"testing"
)

type linkDesktopListPrimitiveStringFixture struct{ units []uint16 }
type linkDesktopListPrimitiveBoolFixture struct{ value bool }
type linkDesktopListPrimitiveIntFixture struct{ value int32 }
type linkDesktopListPrimitivePairFixture struct{ first, second any }
type linkDesktopListPrimitiveTripletFixture struct{ first, second, third any }
type linkDesktopListPrimitiveArrayFixture struct {
	kind   string
	values []any
}
type linkDesktopListPrimitiveListFixture struct{ values []any }
type linkDesktopListPrimitiveItemFixture struct {
	text, value                         any
	enabled, selected                   bool
	textDirty, valueDirty, enabledDirty bool
}
type linkDesktopListPrimitiveCollectionFixture struct {
	items   []*linkDesktopListPrimitiveItemFixture
	saveAll bool
	list    any
}
type linkDesktopListPrimitiveFixture struct {
	control                                          *int
	collection                                       *linkDesktopListPrimitiveCollectionFixture
	item                                             *linkDesktopListPrimitiveItemFixture
	cached                                           any
	allocatedLists                                   []*linkDesktopListPrimitiveListFixture
	allocatedArrays                                  []*linkDesktopListPrimitiveArrayFixture
	trace                                            []string
	failAt                                           string
	failure, castFailure, boundsFailure, nullFailure error
	clear, cacheStored                               bool
	newItems, setText, setValue, setEnabled          int
}

func (f *linkDesktopListPrimitiveFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if stage == f.failAt {
		return f.failure
	}
	return nil
}

func linkDesktopNewListPrimitiveFixture(t *testing.T) (*linkDesktopListPrimitiveFixture, LinkDesktopListStatePrimitiveSteps) {
	t.Helper()
	text := &linkDesktopListPrimitiveStringFixture{[]uint16{0xD800, 0, 65}}
	value := &linkDesktopListPrimitiveStringFixture{[]uint16{66}}
	item := &linkDesktopListPrimitiveItemFixture{text: text, value: value, enabled: true, selected: true}
	second := &linkDesktopListPrimitiveItemFixture{text: value, value: text, enabled: false, selected: true}
	f := &linkDesktopListPrimitiveFixture{
		control: new(int), collection: &linkDesktopListPrimitiveCollectionFixture{items: []*linkDesktopListPrimitiveItemFixture{item, second}}, item: item,
		cached: new(int), failure: errors.New("managed host failure"), castFailure: errors.New("managed cast failure"),
		boundsFailure: errors.New("managed bounds failure"), nullFailure: errors.New("managed null failure"),
	}
	itemValue := func(value any) (*linkDesktopListPrimitiveItemFixture, error) {
		item, ok := value.(*linkDesktopListPrimitiveItemFixture)
		if !ok || item == nil {
			return nil, f.nullFailure
		}
		return item, nil
	}
	p := LinkDesktopListStatePrimitiveSteps{
		Control: f.control, Collection: f.collection, ItemOwner: f.item,
		ClearSelection: func(control any) error {
			if control != f.control {
				t.Fatal("wrong ClearSelection owner")
			}
			f.clear = true
			for _, item := range f.collection.items {
				item.selected = false
			}
			return f.hit("clear")
		},
		ControlItems: func(control any) (any, error) {
			if control != f.control {
				t.Fatal("wrong Items owner")
			}
			return f.collection, f.hit("items")
		},
		CollectionCount: func(collection any) (int32, error) {
			return int32(len(collection.(*linkDesktopListPrimitiveCollectionFixture).items)), f.hit("collection.count")
		},
		CollectionItem: func(collection any, index int32) (any, error) {
			if err := f.hit("collection.item"); err != nil {
				return nil, err
			}
			items := collection.(*linkDesktopListPrimitiveCollectionFixture).items
			if index < 0 || index >= int32(len(items)) {
				return nil, f.boundsFailure
			}
			return items[index], nil
		},
		SetSelected: func(value any, selected bool) error {
			item, err := itemValue(value)
			if err != nil {
				return err
			}
			item.selected = selected
			return f.hit("selected.store")
		},
		ArrayListCount: func(value any) (int32, error) {
			if err := f.hit("list.count"); err != nil {
				return 0, err
			}
			list, ok := value.(*linkDesktopListPrimitiveListFixture)
			if !ok || list == nil {
				return 0, f.nullFailure
			}
			return int32(len(list.values)), nil
		},
		ArrayListItem: func(value any, index int32) (any, error) {
			if err := f.hit("list.item"); err != nil {
				return nil, err
			}
			list, ok := value.(*linkDesktopListPrimitiveListFixture)
			if !ok || list == nil {
				return nil, f.nullFailure
			}
			if index < 0 || index >= int32(len(list.values)) {
				return nil, f.boundsFailure
			}
			return list.values[index], nil
		},
		ArrayListAdd: func(value, element any) (int32, error) {
			list := value.(*linkDesktopListPrimitiveListFixture)
			list.values = append(list.values, element)
			return 999, f.hit("list.add")
		},
		UnboxInt32: func(value any) (int32, error) {
			if err := f.hit("unbox.int"); err != nil {
				return 0, err
			}
			boxed, ok := value.(*linkDesktopListPrimitiveIntFixture)
			if !ok || boxed == nil {
				return 0, f.castFailure
			}
			return boxed.value, nil
		},
		StoreCachedIndices: func(control, value any) error {
			if control != f.control {
				t.Fatal("wrong cache owner")
			}
			f.cached, f.cacheStored = value, true
			return f.hit("cache.store")
		},
		IsTriplet: func(value any) (any, error) {
			err := f.hit("triplet.isinst")
			if _, ok := value.(*linkDesktopListPrimitiveTripletFixture); ok {
				return value, err
			}
			return nil, err
		},
		IsPair: func(value any) (any, error) {
			err := f.hit("pair.isinst")
			if _, ok := value.(*linkDesktopListPrimitivePairFixture); ok {
				return value, err
			}
			return nil, err
		},
		CastTriplet: func(value any) (any, error) {
			if err := f.hit("triplet.cast"); err != nil {
				return nil, err
			}
			if _, ok := value.(*linkDesktopListPrimitiveTripletFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		CastPair: func(value any) (any, error) {
			if err := f.hit("pair.cast"); err != nil {
				return nil, err
			}
			if _, ok := value.(*linkDesktopListPrimitivePairFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		CastArrayList: func(value any) (any, error) {
			if err := f.hit("list.cast"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*linkDesktopListPrimitiveListFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		Field: func(owner any, field string) (any, error) {
			err := f.hit("field." + field)
			switch value := owner.(type) {
			case *linkDesktopListPrimitiveTripletFixture:
				switch field {
				case "First":
					return value.first, err
				case "Second":
					return value.second, err
				case "Third":
					return value.third, err
				}
			case *linkDesktopListPrimitivePairFixture:
				switch field {
				case "First":
					return value.first, err
				case "Second":
					return value.second, err
				}
			}
			t.Fatal("wrong raw state field")
			return nil, nil
		},
		CastString: func(value any) (any, error) {
			if err := f.hit("string.cast"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*linkDesktopListPrimitiveStringFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		SetText: func(value, text any) error {
			item, err := itemValue(value)
			if err != nil {
				return err
			}
			item.text = text
			f.setText++
			return f.hit("text.store")
		},
		SetValue: func(value, text any) error {
			item, err := itemValue(value)
			if err != nil {
				return err
			}
			item.value = text
			f.setValue++
			return f.hit("value.store")
		},
		UnboxBool: func(value any) (bool, error) {
			if err := f.hit("unbox.bool"); err != nil {
				return false, err
			}
			boxed, ok := value.(*linkDesktopListPrimitiveBoolFixture)
			if !ok || boxed == nil {
				return false, f.castFailure
			}
			return boxed.value, nil
		},
		SetEnabled: func(value any, enabled bool) error {
			item, err := itemValue(value)
			if err != nil {
				return err
			}
			item.enabled = enabled
			f.setEnabled++
			return f.hit("enabled.store")
		},
		CatchObjectFailure: func(failure error) (bool, error) {
			return failure == f.failure || failure == f.castFailure || failure == f.boundsFailure || failure == f.nullFailure, f.hit("catch.object")
		},
		DirtyField: func(value any, field string) (bool, error) {
			item, err := itemValue(value)
			if err != nil {
				return false, err
			}
			err = f.hit("dirty." + field)
			switch field {
			case "textisdirty":
				return item.textDirty, err
			case "valueisdirty":
				return item.valueDirty, err
			case "enabledisdirty":
				return item.enabledDirty, err
			}
			t.Fatal("wrong private dirty field")
			return false, nil
		},
		GetText: func(value any) (any, error) {
			item, err := itemValue(value)
			if err != nil {
				return nil, err
			}
			return item.text, f.hit("text.get")
		},
		GetValue: func(value any) (any, error) {
			item, err := itemValue(value)
			if err != nil {
				return nil, err
			}
			return item.value, f.hit("value.get")
		},
		GetEnabled: func(value any) (bool, error) {
			item, err := itemValue(value)
			if err != nil {
				return false, err
			}
			return item.enabled, f.hit("enabled.get")
		},
		BoxBool:  func(value bool) (any, error) { return &linkDesktopListPrimitiveBoolFixture{value}, f.hit("box.bool") },
		BoxInt32: func(value int32) (any, error) { return &linkDesktopListPrimitiveIntFixture{value}, f.hit("box.int") },
		NewPair: func(first, second any) (any, error) {
			return &linkDesktopListPrimitivePairFixture{first, second}, f.hit("pair.new")
		},
		NewTriplet: func(first, second, third any) (any, error) {
			return &linkDesktopListPrimitiveTripletFixture{first, second, third}, f.hit("triplet.new")
		},
		CollectionSaveAll: func(collection any) (bool, error) {
			return collection.(*linkDesktopListPrimitiveCollectionFixture).saveAll, f.hit("saveall.get")
		},
		NewArray: func(kind string, length int32) (any, error) {
			array := &linkDesktopListPrimitiveArrayFixture{kind: kind, values: make([]any, length)}
			if kind == "Boolean" {
				for i := range array.values {
					array.values[i] = false
				}
			}
			f.allocatedArrays = append(f.allocatedArrays, array)
			return array, f.hit("array.new." + kind)
		},
		ArrayStoreRef: func(value any, index int32, element any) error {
			array := value.(*linkDesktopListPrimitiveArrayFixture)
			array.values[index] = element
			return f.hit("array.store.ref")
		},
		ArrayStoreBool: func(value any, index int32, element bool) error {
			array := value.(*linkDesktopListPrimitiveArrayFixture)
			array.values[index] = element
			return f.hit("array.store.bool")
		},
		ArrayItemRef: func(value any, index int32) (any, error) {
			if err := f.hit("array.item.ref"); err != nil {
				return nil, err
			}
			array := value.(*linkDesktopListPrimitiveArrayFixture)
			if index < 0 || index >= int32(len(array.values)) {
				return nil, f.boundsFailure
			}
			return array.values[index], nil
		},
		ArrayItemBool: func(value any, index int32) (bool, error) {
			if err := f.hit("array.item.bool"); err != nil {
				return false, err
			}
			array := value.(*linkDesktopListPrimitiveArrayFixture)
			if index < 0 || index >= int32(len(array.values)) {
				return false, f.boundsFailure
			}
			return array.values[index].(bool), nil
		},
		ArrayLength: func(value any) (int32, error) {
			if err := f.hit("array.length"); err != nil {
				return 0, err
			}
			array, ok := value.(*linkDesktopListPrimitiveArrayFixture)
			if !ok || array == nil {
				return 0, f.nullFailure
			}
			return int32(len(array.values)), nil
		},
		CastStringArray: func(value any) (any, error) {
			if err := f.hit("array.cast.string"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			array, ok := value.(*linkDesktopListPrimitiveArrayFixture)
			if !ok || array.kind != "String" {
				return nil, f.castFailure
			}
			return array, nil
		},
		CastBoolArray: func(value any) (any, error) {
			if err := f.hit("array.cast.bool"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			array, ok := value.(*linkDesktopListPrimitiveArrayFixture)
			if !ok || array.kind != "Boolean" {
				return nil, f.castFailure
			}
			return array, nil
		},
		NewArrayListDefault: func() (any, error) {
			list := &linkDesktopListPrimitiveListFixture{}
			f.allocatedLists = append(f.allocatedLists, list)
			return list, f.hit("list.new.default")
		},
		NewArrayList: func(capacity int32) (any, error) {
			if capacity != 4 {
				t.Fatal("wrong sparse ArrayList capacity")
			}
			list := &linkDesktopListPrimitiveListFixture{}
			f.allocatedLists = append(f.allocatedLists, list)
			return list, f.hit("list.new.4")
		},
		NewDefaultItem: func() (any, error) {
			f.newItems++
			return &linkDesktopListPrimitiveItemFixture{enabled: true}, f.hit("item.new.default")
		},
		NewItem: func(text, value any, enabled bool) (any, error) {
			f.newItems++
			return &linkDesktopListPrimitiveItemFixture{text: text, value: value, enabled: enabled}, f.hit("item.new.full")
		},
		AddItem: func(collection, value any) error {
			items := collection.(*linkDesktopListPrimitiveCollectionFixture)
			items.items = append(items.items, value.(*linkDesktopListPrimitiveItemFixture))
			return f.hit("item.add")
		},
		StoreCollectionList: func(collection, list any) error {
			items := collection.(*linkDesktopListPrimitiveCollectionFixture)
			items.items = nil
			items.list = list
			return f.hit("collection.reset")
		},
		StoreCollectionSaveAll: func(collection any, value bool) error {
			collection.(*linkDesktopListPrimitiveCollectionFixture).saveAll = value
			return f.hit("saveall.store")
		},
	}
	return f, LinkDesktopListStatePrimitiveItemBodyBindings(p)
}

func linkDesktopListPrimitiveIndices(values ...int32) *linkDesktopListPrimitiveListFixture {
	list := &linkDesktopListPrimitiveListFixture{}
	for _, value := range values {
		list.values = append(list.values, &linkDesktopListPrimitiveIntFixture{value})
	}
	return list
}

func linkDesktopListPrimitiveFullState(texts, values []any, enabled []bool) *linkDesktopListPrimitiveTripletFixture {
	bits := []any{}
	for _, bit := range enabled {
		bits = append(bits, bit)
	}
	return &linkDesktopListPrimitiveTripletFixture{
		&linkDesktopListPrimitiveArrayFixture{"String", texts},
		&linkDesktopListPrimitiveArrayFixture{"String", values},
		&linkDesktopListPrimitiveArrayFixture{"Boolean", bits},
	}
}

func linkDesktopAssertListPrimitiveTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopListPrimitiveSelectSkipsInvalidsButKeepsOriginalCache(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	indices := linkDesktopListPrimitiveIndices(-1, 1, 99, 1)
	if err := SelectLinkDesktopListControlInternal(p, indices); err != nil || !f.clear || f.cached != indices || f.collection.items[0].selected || !f.collection.items[1].selected {
		t.Fatalf("clear=%v cache=%v error=%v", f.clear, f.cached, err)
	}
	if f.trace[0] != "clear" || f.trace[len(f.trace)-1] != "cache.store" {
		t.Fatal("clear/cache order changed")
	}
	stores := 0
	for _, stage := range f.trace {
		if stage == "selected.store" {
			stores++
		}
	}
	if stores != 2 {
		t.Fatal("duplicate selection store skipped")
	}
}

func TestLinkDesktopListPrimitiveSelectNullListFailsAfterClear(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	original := f.cached
	if err := SelectLinkDesktopListControlInternal(p, nil); err != f.nullFailure || !f.clear || f.cached != original || f.cacheStored {
		t.Fatalf("clear=%v cacheStored=%v error=%v", f.clear, f.cacheStored, err)
	}
	linkDesktopAssertListPrimitiveTrace(t, f.trace, []string{"clear", "list.count"})
}

func TestLinkDesktopListPrimitiveSelectUnboxFailureKeepsEarlierSelection(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	indices := linkDesktopListPrimitiveIndices(0)
	indices.values = append(indices.values, int64(1))
	if err := SelectLinkDesktopListControlInternal(p, indices); err != f.castFailure || !f.collection.items[0].selected || f.cacheStored {
		t.Fatalf("cacheStored=%v error=%v", f.cacheStored, err)
	}
}

func TestLinkDesktopListPrimitiveSelectFreshCountSeesListGrowth(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	indices := linkDesktopListPrimitiveIndices(0)
	store := p.SetSelected
	p.SetSelected = func(item any, selected bool) error {
		err := store(item, selected)
		if len(indices.values) == 1 {
			indices.values = append(indices.values, &linkDesktopListPrimitiveIntFixture{1})
		}
		return err
	}
	if err := SelectLinkDesktopListControlInternal(p, indices); err != nil || !f.collection.items[1].selected {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveSelectNegativeSkipsItemsAndCaches(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	p.ControlItems, p.CollectionCount, p.CollectionItem, p.SetSelected = nil, nil, nil, nil
	indices := linkDesktopListPrimitiveIndices(-1)
	if err := SelectLinkDesktopListControlInternal(p, indices); err != nil || f.cached != indices {
		t.Fatalf("cache=%v error=%v", f.cached, err)
	}
	linkDesktopAssertListPrimitiveTrace(t, f.trace, []string{"clear", "list.count", "list.item", "unbox.int", "list.count", "cache.store"})
}

func TestLinkDesktopListPrimitiveSelectClearFailureStopsBeforeList(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.failAt = "clear"
	if err := SelectLinkDesktopListControlInternal(p, linkDesktopListPrimitiveIndices(1)); err != f.failure || f.cacheStored {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListPrimitiveTrace(t, f.trace, []string{"clear"})
}

func TestLinkDesktopListPrimitiveItemTripletFreshFieldReadsAndIdentity(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	original := f.item.text
	replacement := &linkDesktopListPrimitiveStringFixture{[]uint16{0, 0xDFFF}}
	state := &linkDesktopListPrimitiveTripletFixture{original, nil, nil}
	field := p.Field
	reads := 0
	p.Field = func(owner any, name string) (any, error) {
		if name == "First" {
			reads++
			if reads == 2 {
				state.first = replacement
			}
		}
		return field(owner, name)
	}
	if err := LoadLinkDesktopListItemViewState(p, state); err != nil || f.item.text != replacement || f.setText != 1 || f.setValue != 0 {
		t.Fatalf("error=%v", err)
	}
	if reads != 2 {
		t.Fatal("Triplet.First gate/value collapsed")
	}
}

func TestLinkDesktopListPrimitiveItemPairNullSecondStillCallsValueSetter(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	state := &linkDesktopListPrimitivePairFixture{nil, nil}
	if err := LoadLinkDesktopListItemViewState(p, state); err != nil || f.setText != 0 || f.setValue != 1 || f.item.value != nil {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListPrimitiveTrace(t, f.trace, []string{"triplet.isinst", "pair.isinst", "pair.cast", "field.First", "field.Second", "string.cast", "value.store"})
}

func TestLinkDesktopListPrimitiveItemStringOnlySetsText(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	state := &linkDesktopListPrimitiveStringFixture{[]uint16{0xD800, 0}}
	if err := LoadLinkDesktopListItemViewState(p, state); err != nil || f.item.text != state || f.setValue != 0 || f.setEnabled != 0 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveItemTextFailureNotCaught(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	state := &linkDesktopListPrimitiveTripletFixture{int32(1), nil, &linkDesktopListPrimitiveBoolFixture{false}}
	p.CatchObjectFailure = nil
	if err := LoadLinkDesktopListItemViewState(p, state); err != f.castFailure || f.setEnabled != 0 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveItemThirdGateOutsideCatch(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.failAt = "field.Third"
	p.CatchObjectFailure = nil
	if err := LoadLinkDesktopListItemViewState(p, &linkDesktopListPrimitiveTripletFixture{nil, nil, new(int)}); err != f.failure {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveItemEnabledManagedFailuresSwallowedOnlyInsideTry(t *testing.T) {
	for _, stage := range []string{"unbox.bool", "enabled.store"} {
		f, p := linkDesktopNewListPrimitiveFixture(t)
		f.failAt = stage
		state := &linkDesktopListPrimitiveTripletFixture{nil, nil, &linkDesktopListPrimitiveBoolFixture{false}}
		if err := LoadLinkDesktopListItemViewState(p, state); err != nil {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
		if stage == "enabled.store" && f.item.enabled {
			t.Fatal("caught setter failure rolled back effect")
		}
		if f.trace[len(f.trace)-1] != "catch.object" {
			t.Fatal("original catch not reached")
		}
	}
}

func TestLinkDesktopListPrimitiveItemWrongBooleanCaughtWithoutTouchingEnabled(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	if err := LoadLinkDesktopListItemViewState(p, &linkDesktopListPrimitiveTripletFixture{nil, nil, int32(0)}); err != nil || !f.item.enabled || f.setEnabled != 0 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveItemMissingProviderNotSyntheticCaughtSuccess(t *testing.T) {
	_, p := linkDesktopNewListPrimitiveFixture(t)
	p.UnboxBool = nil
	if err := LoadLinkDesktopListItemViewState(p, &linkDesktopListPrimitiveTripletFixture{nil, nil, new(int)}); err == nil {
		t.Fatal("pending host became caught success")
	}
}

func TestLinkDesktopListPrimitiveItemSaveDirtyShapesAndRawIdentity(t *testing.T) {
	for _, shape := range []string{"none", "text", "value", "enabled"} {
		f, p := linkDesktopNewListPrimitiveFixture(t)
		f.item.textDirty = shape == "text" || shape == "enabled"
		f.item.valueDirty = shape == "value" || shape == "enabled"
		f.item.enabledDirty = shape == "enabled"
		value, err := SaveLinkDesktopListItemViewState(p)
		if err != nil {
			t.Fatal(err)
		}
		switch shape {
		case "none":
			if value != nil {
				t.Fatal("clean item emitted state")
			}
		case "text":
			if value != f.item.text {
				t.Fatal("Text state normalized/copied")
			}
		case "value":
			pair := value.(*linkDesktopListPrimitivePairFixture)
			if pair.first != nil || pair.second != f.item.value {
				t.Fatal("Pair field order changed")
			}
		case "enabled":
			triplet := value.(*linkDesktopListPrimitiveTripletFixture)
			if triplet.first != f.item.text || triplet.second != f.item.value || !triplet.third.(*linkDesktopListPrimitiveBoolFixture).value {
				t.Fatal("Triplet shape changed")
			}
		}
	}
}

func TestLinkDesktopListPrimitiveItemSaveFreshDirtyFlagsRetainNullLocals(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	counts := map[string]int{}
	dirty := p.DirtyField
	p.DirtyField = func(item any, field string) (bool, error) {
		counts[field]++
		if field == "valueisdirty" && counts[field] == 2 {
			return true, nil
		}
		return dirty(item, field)
	}
	value, err := SaveLinkDesktopListItemViewState(p)
	if err != nil {
		t.Fatal(err)
	}
	pair := value.(*linkDesktopListPrimitivePairFixture)
	if pair.first != nil || pair.second != nil || counts["valueisdirty"] != 2 {
		t.Fatal("dirty reread or null local lost")
	}
	_ = f
}

func TestLinkDesktopListPrimitiveItemSaveFalseEnabledBoxAndNoSelectedState(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.item.enabledDirty, f.item.enabled, f.item.selected = true, false, true
	value, err := SaveLinkDesktopListItemViewState(p)
	if err != nil {
		t.Fatal(err)
	}
	triplet := value.(*linkDesktopListPrimitiveTripletFixture)
	if triplet.first != nil || triplet.second != nil || triplet.third.(*linkDesktopListPrimitiveBoolFixture).value {
		t.Fatal("false Boolean or untouched locals changed")
	}
	if !f.item.selected {
		t.Fatal("save mutated Selected")
	}
}

func TestLinkDesktopListPrimitiveSparseCollectionLoadsExistingAndAppendsOneHighIndex(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	first := &linkDesktopListPrimitiveStringFixture{[]uint16{1}}
	last := &linkDesktopListPrimitiveStringFixture{[]uint16{2}}
	state := &linkDesktopListPrimitivePairFixture{linkDesktopListPrimitiveIndices(0, 100), &linkDesktopListPrimitiveListFixture{[]any{first, last}}}
	if err := LoadLinkDesktopListItemCollectionViewState(p, state); err != nil || len(f.collection.items) != 3 || f.newItems != 1 || f.collection.items[0].text != first || f.collection.items[2].text != last {
		t.Fatalf("len=%d new=%d error=%v", len(f.collection.items), f.newItems, err)
	}
}

func TestLinkDesktopListPrimitiveSparseNegativeIndexReachesItemError(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	state := &linkDesktopListPrimitivePairFixture{linkDesktopListPrimitiveIndices(-1), &linkDesktopListPrimitiveListFixture{[]any{f.item.text}}}
	if err := LoadLinkDesktopListItemCollectionViewState(p, state); err != f.boundsFailure || f.newItems != 0 || f.setText != 0 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveSparseShortStatesKeepsEarlierLoad(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	replacement := &linkDesktopListPrimitiveStringFixture{[]uint16{9}}
	state := &linkDesktopListPrimitivePairFixture{linkDesktopListPrimitiveIndices(0, 5), &linkDesktopListPrimitiveListFixture{[]any{replacement}}}
	if err := LoadLinkDesktopListItemCollectionViewState(p, state); err != f.boundsFailure || f.item.text != replacement || f.newItems != 1 || len(f.collection.items) != 2 {
		t.Fatalf("new=%d len=%d error=%v", f.newItems, len(f.collection.items), err)
	}
}

func TestLinkDesktopListPrimitiveSparseItemReceiverCapturedBeforeStateRead(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	captured := f.item
	saved := &linkDesktopListPrimitiveStringFixture{[]uint16{8}}
	states := &linkDesktopListPrimitiveListFixture{[]any{saved}}
	read := p.ArrayListItem
	p.ArrayListItem = func(list any, index int32) (any, error) {
		if list == states {
			f.collection.items[0] = &linkDesktopListPrimitiveItemFixture{}
		}
		return read(list, index)
	}
	if err := LoadLinkDesktopListItemCollectionViewState(p, &linkDesktopListPrimitivePairFixture{linkDesktopListPrimitiveIndices(0), states}); err != nil || captured.text != saved || f.collection.items[0].text != nil {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveFullCollectionResetBeforeCastFailure(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	state := &linkDesktopListPrimitiveTripletFixture{int32(7), nil, nil}
	if err := LoadLinkDesktopListItemCollectionViewState(p, state); err != f.castFailure || len(f.collection.items) != 0 || !f.collection.saveAll || len(f.allocatedLists) != 1 {
		t.Fatalf("saveAll=%v error=%v", f.collection.saveAll, err)
	}
	linkDesktopAssertListPrimitiveTrace(t, f.trace[:6], []string{"pair.isinst", "triplet.cast", "list.new.default", "collection.reset", "saveall.store", "field.First"})
}

func TestLinkDesktopListPrimitiveFullCollectionLoadsTypedArraysAndConstructorArgs(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	text, value := f.item.text, f.item.value
	state := linkDesktopListPrimitiveFullState([]any{text, nil}, []any{value, text}, []bool{false, true})
	if err := LoadLinkDesktopListItemCollectionViewState(p, state); err != nil || len(f.collection.items) != 2 || !f.collection.saveAll || f.newItems != 2 {
		t.Fatalf("error=%v", err)
	}
	first, second := f.collection.items[0], f.collection.items[1]
	if first.text != text || first.value != value || first.enabled || second.text != nil || second.value != text || !second.enabled {
		t.Fatal("typed constructor inputs changed")
	}
}

func TestLinkDesktopListPrimitiveFullCollectionMismatchedLengthsKeepPartialAppend(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	state := linkDesktopListPrimitiveFullState([]any{f.item.text, f.item.text}, []any{f.item.value}, []bool{true, false})
	if err := LoadLinkDesktopListItemCollectionViewState(p, state); err != f.boundsFailure || len(f.collection.items) != 1 || !f.collection.saveAll {
		t.Fatalf("len=%d saveAll=%v error=%v", len(f.collection.items), f.collection.saveAll, err)
	}
}

func TestLinkDesktopListPrimitiveNullItemAndCollectionLoadDoNothing(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	if err := LoadLinkDesktopListItemViewState(p, nil); err != nil {
		t.Fatal(err)
	}
	if err := LoadLinkDesktopListItemCollectionViewState(p, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.trace) != 0 {
		t.Fatal("null state added host calls")
	}
}

func TestLinkDesktopListPrimitiveFullSaveCountSnapshotAndThreeFreshItems(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.collection.saveAll = true
	f.collection.items = f.collection.items[:1]
	text := f.item.text
	value := f.item.value
	second := &linkDesktopListPrimitiveItemFixture{value: value}
	third := &linkDesktopListPrimitiveItemFixture{enabled: false}
	reads, counts := 0, 0
	count := p.CollectionCount
	p.CollectionCount = func(items any) (int32, error) { counts++; return count(items) }
	p.CollectionItem = func(items any, index int32) (any, error) {
		reads++
		switch reads {
		case 1:
			return f.item, nil
		case 2:
			return second, nil
		default:
			return third, nil
		}
	}
	saved, err := SaveLinkDesktopListItemCollectionViewState(p)
	if err != nil || reads != 3 || counts != 1 {
		t.Fatalf("reads=%d counts=%d error=%v", reads, counts, err)
	}
	state := saved.(*linkDesktopListPrimitiveTripletFixture)
	if state.first.(*linkDesktopListPrimitiveArrayFixture).values[0] != text || state.second.(*linkDesktopListPrimitiveArrayFixture).values[0] != value || state.third.(*linkDesktopListPrimitiveArrayFixture).values[0] != false {
		t.Fatal("per-property item receivers collapsed")
	}
}

func TestLinkDesktopListPrimitiveFullSaveEmptyStillReturnsTypedTriplet(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.collection.saveAll, f.collection.items = true, nil
	saved, err := SaveLinkDesktopListItemCollectionViewState(p)
	if err != nil || saved == nil || len(f.allocatedArrays) != 3 {
		t.Fatalf("saved=%v error=%v", saved, err)
	}
	state := saved.(*linkDesktopListPrimitiveTripletFixture)
	if state.first.(*linkDesktopListPrimitiveArrayFixture).kind != "String" || state.second.(*linkDesktopListPrimitiveArrayFixture).kind != "String" || state.third.(*linkDesktopListPrimitiveArrayFixture).kind != "Boolean" {
		t.Fatal("array element types changed")
	}
}

func TestLinkDesktopListPrimitiveFullSavePartialArrayStoresRetained(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.collection.saveAll = true
	f.failAt = "array.store.ref"
	if _, err := SaveLinkDesktopListItemCollectionViewState(p); err != f.failure || len(f.allocatedArrays) != 3 || f.allocatedArrays[0].values[0] != f.item.text || f.allocatedArrays[1].values[0] != nil {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveSparseSavePairContainsExactIndicesAndPayloads(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.item.textDirty = true
	saved, err := SaveLinkDesktopListItemCollectionViewState(p)
	if err != nil {
		t.Fatal(err)
	}
	pair := saved.(*linkDesktopListPrimitivePairFixture)
	indices, states := pair.first.(*linkDesktopListPrimitiveListFixture), pair.second.(*linkDesktopListPrimitiveListFixture)
	if len(indices.values) != 1 || indices.values[0].(*linkDesktopListPrimitiveIntFixture).value != 0 || len(states.values) != 1 || states.values[0] != f.item.text {
		t.Fatal("sparse index/state identity changed")
	}
}

func TestLinkDesktopListPrimitiveSparseSaveCleanStillAllocatesBothLists(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.collection.items = nil
	saved, err := SaveLinkDesktopListItemCollectionViewState(p)
	if err != nil || saved != nil || len(f.allocatedLists) != 2 {
		t.Fatalf("saved=%v lists=%d error=%v", saved, len(f.allocatedLists), err)
	}
	linkDesktopAssertListPrimitiveTrace(t, f.trace, []string{"saveall.get", "list.new.4", "list.new.4", "collection.count", "list.count"})
}

func TestLinkDesktopListPrimitiveSparseSaveFreshCountSeesGrowth(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.collection.items = f.collection.items[:1]
	f.item.textDirty = true
	added := &linkDesktopListPrimitiveItemFixture{text: f.item.value, textDirty: true}
	save := p.SaveItem
	p.SaveItem = func(item any) (any, error) {
		value, err := save(item)
		if len(f.collection.items) == 1 {
			f.collection.items = append(f.collection.items, added)
		}
		return value, err
	}
	saved, err := SaveLinkDesktopListItemCollectionViewState(p)
	if err != nil || len(saved.(*linkDesktopListPrimitivePairFixture).first.(*linkDesktopListPrimitiveListFixture).values) != 2 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveSparseSaveStatesAddFailureKeepsIndexAppend(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	f.item.textDirty = true
	add := p.ArrayListAdd
	p.ArrayListAdd = func(list, value any) (int32, error) {
		if len(f.allocatedLists) == 2 && list == f.allocatedLists[1] {
			return 0, f.failure
		}
		return add(list, value)
	}
	if _, err := SaveLinkDesktopListItemCollectionViewState(p); err != f.failure || len(f.allocatedLists[0].values) != 1 || len(f.allocatedLists[1].values) != 0 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveWrongOuterCollectionStateDoesNotReset(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	if err := LoadLinkDesktopListItemCollectionViewState(p, int32(1)); err != f.castFailure || len(f.collection.items) != 2 || f.collection.saveAll || len(f.allocatedLists) != 0 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListPrimitiveBindingsPreserveSuppliedExactCallbacks(t *testing.T) {
	failure := errors.New("exact host")
	owner := new(int)
	calls := 0
	state := LinkDesktopListControlStateSteps{CollectionSave: func(collection any) (any, error) {
		if collection != owner {
			t.Fatal("owner changed")
		}
		calls++
		return nil, failure
	}}
	state = LinkDesktopListControlStatePrimitiveBindings(state, LinkDesktopListStatePrimitiveSteps{})
	if _, err := state.CollectionSave(owner); err != failure || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
	if state.SelectedIndices != nil {
		t.Fatal("unrelated virtual body invented")
	}
}

func TestLinkDesktopListPrimitiveItemBodyBindingPreservesTemplateAndUsesActualItem(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	p.ItemOwner = "template"
	p.LoadItem, p.SaveItem = nil, nil
	p = LinkDesktopListStatePrimitiveItemBodyBindings(p)
	actual := &linkDesktopListPrimitiveItemFixture{textDirty: true}
	if err := p.LoadItem(actual, f.item.text); err != nil || actual.text != f.item.text || p.ItemOwner != "template" {
		t.Fatalf("error=%v", err)
	}
	if value, err := p.SaveItem(actual); err != nil || value != f.item.text {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListPrimitiveStateBinderComposesSameControlSelection(t *testing.T) {
	f, p := linkDesktopNewListPrimitiveFixture(t)
	p.Control, p.Collection = "template", "collection template"
	state := LinkDesktopListControlStatePrimitiveBindings(LinkDesktopListControlStateSteps{}, p)
	indices := linkDesktopListPrimitiveIndices(1)
	if err := state.SelectInternal(f.control, indices); err != nil || f.cached != indices || p.Control != "template" {
		t.Fatalf("error=%v", err)
	}
	if err := state.CollectionLoad(f.collection, nil); err != nil || p.Collection != "collection template" {
		t.Fatalf("error=%v", err)
	}
}
