package render

import (
	"errors"
	"reflect"
	"testing"
)

type linkDesktopListCollectionLifeItem struct {
	text, value     any
	enabled, marked bool
	dirty           [3]bool
}
type linkDesktopListCollectionLifeList struct{ items []any }
type linkDesktopListCollectionLifeCollection struct {
	list            *linkDesktopListCollectionLifeList
	marked, saveAll bool
}
type linkDesktopListCollectionLifeArray struct{ items []any }
type linkDesktopListCollectionLifeFixture struct {
	collection                        *linkDesktopListCollectionLifeCollection
	item                              *linkDesktopListCollectionLifeItem
	lastAllocated                     *linkDesktopListCollectionLifeCollection
	trace                             []string
	failAt                            string
	failure, nullFailure, castFailure error
	argumentNull                      any
}

func (f *linkDesktopListCollectionLifeFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func linkDesktopNewListCollectionLifeFixture(t *testing.T) (*linkDesktopListCollectionLifeFixture, LinkDesktopListItemCollectionLifecycleSteps) {
	t.Helper()
	f := &linkDesktopListCollectionLifeFixture{
		collection: &linkDesktopListCollectionLifeCollection{list: &linkDesktopListCollectionLifeList{}, marked: false, saveAll: true},
		item:       &linkDesktopListCollectionLifeItem{},
		failure:    errors.New("collection host failure"), nullFailure: errors.New("managed null receiver"), castFailure: errors.New("managed cast failure"),
		argumentNull: new(int),
	}
	owner := func(value any) (*linkDesktopListCollectionLifeCollection, error) {
		collection, ok := value.(*linkDesktopListCollectionLifeCollection)
		if !ok || collection == nil {
			return nil, f.nullFailure
		}
		return collection, nil
	}
	item := func(value any) (*linkDesktopListCollectionLifeItem, error) {
		typed, ok := value.(*linkDesktopListCollectionLifeItem)
		if !ok || typed == nil {
			return nil, f.nullFailure
		}
		return typed, nil
	}
	p := LinkDesktopListItemCollectionLifecycleSteps{
		Collection: f.collection,
		Allocate: func() (any, error) {
			f.lastAllocated = &linkDesktopListCollectionLifeCollection{}
			return f.lastAllocated, f.hit("allocate.collection")
		},
		ObjectCtor:   func(collection any) error { return f.hit("object.ctor") },
		NewArrayList: func() (any, error) { return &linkDesktopListCollectionLifeList{}, f.hit("new.list") },
		StoreList: func(value, list any) error {
			collection, err := owner(value)
			if err != nil {
				return err
			}
			collection.list = list.(*linkDesktopListCollectionLifeList)
			return f.hit("list.store")
		},
		ReadList: func(value any) (any, error) {
			collection, err := owner(value)
			if err != nil {
				return nil, err
			}
			return collection.list, f.hit("list.read")
		},
		ReadFlag: func(value any, field string) (bool, error) {
			collection, err := owner(value)
			if err != nil {
				return false, err
			}
			err = f.hit(field + ".read")
			switch field {
			case "marked":
				return collection.marked, err
			case "saveAll":
				return collection.saveAll, err
			}
			t.Fatal("unknown collection flag")
			return false, nil
		},
		StoreFlag: func(value any, field string, bit bool) error {
			collection, err := owner(value)
			if err != nil {
				return err
			}
			switch field {
			case "marked":
				collection.marked = bit
			case "saveAll":
				collection.saveAll = bit
			default:
				t.Fatal("unknown collection flag store")
			}
			return f.hit(field + ".store")
		},
		ListAdd: func(value, item any) (int32, error) {
			list, ok := value.(*linkDesktopListCollectionLifeList)
			if !ok || list == nil {
				return 0, f.nullFailure
			}
			index := int32(len(list.items))
			list.items = append(list.items, item)
			return index, f.hit("list.add")
		},
		CastItem: func(value any) (any, error) {
			if err := f.hit("item.cast"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*linkDesktopListCollectionLifeItem); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		NewTextItem: func(text any) (any, error) {
			return &linkDesktopListCollectionLifeItem{text: text, enabled: true}, f.hit("new.item.text")
		},
		ItemDirty: func(value any, bit bool) error {
			typed, err := item(value)
			if err != nil {
				return err
			}
			typed.dirty = [3]bool{bit, bit, bit}
			return f.hit("item.dirty")
		},
		Count: func(value any) (int32, error) {
			collection, err := owner(value)
			if err != nil {
				return 0, err
			}
			return int32(len(collection.list.items)), f.hit("count")
		},
		Item: func(value any, index int32) (any, error) {
			collection, err := owner(value)
			if err != nil {
				return nil, err
			}
			if err := f.hit("item"); err != nil {
				return nil, err
			}
			if index < 0 || index >= int32(len(collection.list.items)) {
				return nil, f.failure
			}
			return collection.list.items[index], nil
		},
		ItemTrack: func(value any) error {
			typed, err := item(value)
			if err != nil {
				return err
			}
			typed.marked = true
			return f.hit("item.track")
		},
		CheckItemReceiver: func(value any) error {
			if err := f.hit("item.receiver"); err != nil {
				return err
			}
			_, err := item(value)
			return err
		},
		ArrayLength: func(value any) (int32, error) {
			return int32(len(value.(*linkDesktopListCollectionLifeArray).items)), f.hit("array.length")
		},
		ArrayItem: func(value any, index int32) (any, error) {
			if err := f.hit("array.item"); err != nil {
				return nil, err
			}
			return value.(*linkDesktopListCollectionLifeArray).items[index], nil
		},
		NewArgumentNull: func(parameter string) (any, error) {
			if parameter != "items" {
				t.Fatal("wrong ArgumentNullException parameter")
			}
			return f.argumentNull, f.hit("new.argumentnull")
		},
		Throw: func(exception any) error {
			if exception != f.argumentNull {
				t.Fatal("exception identity replaced")
			}
			if err := f.hit("throw"); err != nil {
				return err
			}
			return f.nullFailure
		},
	}
	return f, p
}

func linkDesktopAssertListCollectionLifeTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopListCollectionLifeConstructorOrdersListAndFalseFlags(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.collection.marked, f.collection.saveAll = true, true
	f.collection.list.items = []any{f.item}
	if err := ConstructLinkDesktopListItemCollection(p); err != nil || f.collection.marked || f.collection.saveAll || len(f.collection.list.items) != 0 {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"object.ctor", "new.list", "list.store", "marked.store", "saveAll.store"})
}

func TestLinkDesktopListCollectionLifeNewFactoryReturnsAllocatedOwner(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	value, err := NewLinkDesktopListItemCollection(p)
	if err != nil || value != f.lastAllocated || f.lastAllocated.list == nil || p.Collection != f.collection {
		t.Fatalf("value=%v error=%v", value, err)
	}
	if f.collection.saveAll != true {
		t.Fatal("template collection mutated")
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"allocate.collection", "object.ctor", "new.list", "list.store", "marked.store", "saveAll.store"})
}

func TestLinkDesktopListCollectionLifeConstructorFailureRetainsEarlierEffects(t *testing.T) {
	for _, stage := range []string{"object.ctor", "new.list", "list.store", "marked.store", "saveAll.store"} {
		f, p := linkDesktopNewListCollectionLifeFixture(t)
		f.failAt = stage
		f.collection.marked = true
		oldList := f.collection.list
		if err := ConstructLinkDesktopListItemCollection(p); err != f.failure {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
		if f.trace[len(f.trace)-1] != stage {
			t.Fatal("constructor continued after error")
		}
		if stage == "list.store" && (f.collection.list == oldList || !f.collection.marked || !f.collection.saveAll) {
			t.Fatal("raw list store or flag ordering lost")
		}
		if stage == "marked.store" && (f.collection.marked || !f.collection.saveAll) {
			t.Fatal("partial marked store lost")
		}
	}
}

func TestLinkDesktopListCollectionLifeAllocationFailureReturnsNoObject(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.failAt = "allocate.collection"
	if value, err := NewLinkDesktopListItemCollection(p); value != nil || err != f.failure {
		t.Fatalf("value=%v error=%v", value, err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"allocate.collection"})
}

func TestLinkDesktopListCollectionLifeUnboundConstructorRemainsPending(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.NewArrayList = nil
	if err := ConstructLinkDesktopListItemCollection(p); err == nil || !f.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"object.ctor"})
	p.Allocate = nil
	if value, err := NewLinkDesktopListItemCollection(p); value != nil || err == nil {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListCollectionLifeUntrackedAddAppendsWithoutItemCalls(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.ItemDirty, p.ItemTrack = nil, nil
	if err := AddLinkDesktopListItemCollectionItem(p, f.item); err != nil || len(f.collection.list.items) != 1 || f.collection.list.items[0] != f.item || !f.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"list.read", "list.add", "marked.read"})
}

func TestLinkDesktopListCollectionLifeTrackedAddOnlyDirtyNotTrackOrSaveAll(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.collection.marked, f.collection.saveAll = true, false
	p.ItemTrack = nil
	if err := AddLinkDesktopListItemCollectionItem(p, f.item); err != nil || f.item.marked || f.item.dirty != [3]bool{true, true, true} || f.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"list.read", "list.add", "marked.read", "item.dirty"})
}

func TestLinkDesktopListCollectionLifeAddReadsMarkedAfterListMutation(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	add := p.ListAdd
	p.ListAdd = func(list, item any) (int32, error) {
		index, err := add(list, item)
		f.collection.marked = true
		return index, err
	}
	if err := AddLinkDesktopListItemCollectionItem(p, f.item); err != nil || !f.item.dirty[0] {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionLifeAddFailureStopsBeforeMarkedRead(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.failAt = "list.add"
	if err := AddLinkDesktopListItemCollectionItem(p, f.item); err != f.failure || len(f.collection.list.items) != 1 || f.item.dirty[0] {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"list.read", "list.add"})
}

func TestLinkDesktopListCollectionLifeMarkedReadFailureKeepsAppendedItem(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.failAt = "marked.read"
	if err := AddLinkDesktopListItemCollectionItem(p, f.item); err != f.failure || len(f.collection.list.items) != 1 || f.item.dirty[0] {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionLifeDirtyFailureDoesNotRollbackAppend(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.collection.marked, f.failAt = true, "item.dirty"
	if err := AddLinkDesktopListItemCollectionItem(p, f.item); err != f.failure || len(f.collection.list.items) != 1 || !f.item.dirty[2] {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionLifeInterfaceCastPrecedesCollectionAccess(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.Collection, p.ReadList = nil, nil
	if _, err := AddLinkDesktopListItemCollectionInterface(p, int32(3)); err != f.castFailure {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"item.cast"})
}

func TestLinkDesktopListCollectionLifeInterfaceAddKeepsExactReturnedIndex(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.collection.marked = true
	add := p.ListAdd
	p.ListAdd = func(list, item any) (int32, error) { _, err := add(list, item); return 73, err }
	dirty := p.ItemDirty
	p.ItemDirty = func(item any, bit bool) error {
		f.collection.list.items = append(f.collection.list.items, nil)
		return dirty(item, bit)
	}
	if index, err := AddLinkDesktopListItemCollectionInterface(p, f.item); err != nil || index != 73 || len(f.collection.list.items) != 2 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"item.cast", "list.read", "list.add", "marked.read", "item.dirty"})
}

func TestLinkDesktopListCollectionLifeNullUntrackedItemIsAppended(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.ItemDirty = nil
	if index, err := AddLinkDesktopListItemCollectionInterface(p, nil); err != nil || index != 0 || len(f.collection.list.items) != 1 || f.collection.list.items[0] != nil {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListCollectionLifeNullTrackedItemFailsAfterAppend(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.collection.marked = true
	if err := AddLinkDesktopListItemCollectionItem(p, nil); err != f.nullFailure || len(f.collection.list.items) != 1 || f.collection.list.items[0] != nil {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"list.read", "list.add", "marked.read"})
}

func TestLinkDesktopListCollectionLifeTextItemConstructedBeforeNullCollectionRead(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.Collection = nil
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	if err := AddLinkDesktopListItemCollectionText(p, nil); err != f.nullFailure {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"new.item.text"})
}

func TestLinkDesktopListCollectionLifeTextAddKeepsStringNullAndConstructorDefaults(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	if err := AddLinkDesktopListItemCollectionText(p, nil); err != nil {
		t.Fatal(err)
	}
	item := f.collection.list.items[0].(*linkDesktopListCollectionLifeItem)
	if item.text != nil || item.value != nil || !item.enabled || item.marked {
		t.Fatal("String constructor arguments/defaults changed")
	}
}

func TestLinkDesktopListCollectionLifeTextConstructorErrorDoesNotAdd(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.failAt = "new.item.text"
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	if err := AddLinkDesktopListItemCollectionText(p, new(int)); err != f.failure || len(f.collection.list.items) != 0 {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"new.item.text"})
}

func TestLinkDesktopListCollectionLifeRangeNullThrowsExactParameterBeforeOwner(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.Collection, p.ReadList, p.AddItem = nil, nil, nil
	if err := AddLinkDesktopListItemCollectionRange(p, nil); err != f.nullFailure {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"new.argumentnull", "throw"})
}

func TestLinkDesktopListCollectionLifeRangeNullCtorFailureAndNormalThrowStayErrors(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.failAt = "new.argumentnull"
	if err := AddLinkDesktopListItemCollectionRange(p, nil); err != f.failure {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"new.argumentnull"})
	p.Throw = func(any) error { return nil }
	f.failAt = ""
	if err := AddLinkDesktopListItemCollectionRange(p, nil); err == nil {
		t.Fatal("normal-returning throw became success")
	}
}

func TestLinkDesktopListCollectionLifeRangeEmptyDoesNotTouchCollectionOrAdd(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.Collection, p.AddItem, p.ArrayItem = nil, nil, nil
	if err := AddLinkDesktopListItemCollectionRange(p, &linkDesktopListCollectionLifeArray{}); err != nil {
		t.Fatal(err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"array.length"})
}

func TestLinkDesktopListCollectionLifeRangePreservesDuplicateAndNullElements(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	array := &linkDesktopListCollectionLifeArray{[]any{f.item, nil, f.item}}
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	if err := AddLinkDesktopListItemCollectionRange(p, array); err != nil || !reflect.DeepEqual(f.collection.list.items, array.items) {
		t.Fatalf("error=%v", err)
	}
	if f.item.marked || f.item.dirty[0] {
		t.Fatal("untracked range item modified")
	}
}

func TestLinkDesktopListCollectionLifeRangeReadsNextElementAfterPriorAdd(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	next := &linkDesktopListCollectionLifeItem{}
	array := &linkDesktopListCollectionLifeArray{[]any{f.item, f.item}}
	add := p.ListAdd
	p.ListAdd = func(list, item any) (int32, error) {
		index, err := add(list, item)
		array.items[1] = next
		return index, err
	}
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	if err := AddLinkDesktopListItemCollectionRange(p, array); err != nil || f.collection.list.items[1] != next {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionLifeRangeErrorKeepsEarlierAppendAndDirty(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.collection.marked = true
	array := &linkDesktopListCollectionLifeArray{[]any{f.item, nil, new(linkDesktopListCollectionLifeItem)}}
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	if err := AddLinkDesktopListItemCollectionRange(p, array); err != f.nullFailure || len(f.collection.list.items) != 2 || !f.item.dirty[2] || f.collection.list.items[1] != nil {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionLifeTrackUsesMarkedThenFreshCountAndItem(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	second := &linkDesktopListCollectionLifeItem{}
	f.collection.list.items = []any{f.item, second}
	if err := TrackLinkDesktopListItemCollectionViewState(p); err != nil || !f.collection.marked || !f.item.marked || !second.marked || f.item.dirty[0] || !f.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"marked.store", "count", "item", "item.track", "count", "item", "item.track", "count"})
}

func TestLinkDesktopListCollectionLifeTrackSeesGrowthAfterEachItem(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	second := &linkDesktopListCollectionLifeItem{}
	f.collection.list.items = []any{f.item}
	track := p.ItemTrack
	p.ItemTrack = func(item any) error {
		err := track(item)
		if len(f.collection.list.items) == 1 {
			f.collection.list.items = append(f.collection.list.items, second)
		}
		return err
	}
	if err := TrackLinkDesktopListItemCollectionViewState(p); err != nil || !second.marked {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionLifeTrackNullFailureRetainsPriorMarks(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	last := &linkDesktopListCollectionLifeItem{}
	f.collection.list.items = []any{f.item, nil, last}
	if err := TrackLinkDesktopListItemCollectionViewState(p); err != f.nullFailure || !f.collection.marked || !f.item.marked || last.marked {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"marked.store", "count", "item", "item.track", "count", "item"})
}

func TestLinkDesktopListCollectionLifeTrackCountFailureRetainsMarkedStore(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.failAt = "count"
	if err := TrackLinkDesktopListItemCollectionViewState(p); err != f.failure || !f.collection.marked {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"marked.store", "count"})
}

func TestLinkDesktopListCollectionLifeRepeatedTrackDoesNotSkipItemCalls(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.collection.list.items = []any{f.item}
	for i := 0; i < 2; i++ {
		if err := TrackLinkDesktopListItemCollectionViewState(p); err != nil {
			t.Fatal(err)
		}
	}
	stores, calls := 0, 0
	for _, event := range f.trace {
		if event == "marked.store" {
			stores++
		}
		if event == "item.track" {
			calls++
		}
	}
	if stores != 2 || calls != 2 || f.item.dirty[0] {
		t.Fatalf("stores=%d calls=%d", stores, calls)
	}
}

func TestLinkDesktopListCollectionLifeTrackInterfacePreservesExactBodyOnce(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	body := p.TrackBody
	calls := 0
	p.TrackBody = func(owner any) error {
		calls++
		if err := body(owner); err != nil {
			return err
		}
		return f.failure
	}
	if err := TrackLinkDesktopListItemCollectionViewStateInterface(p); err != f.failure || calls != 1 || !f.collection.marked {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
	p.TrackBody = nil
	if err := TrackLinkDesktopListItemCollectionViewStateInterface(p); err == nil {
		t.Fatal("unresolved exact Track body became success")
	}
}

func TestLinkDesktopListCollectionLifeTrackingGetterReadsOnlyRawMarked(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	f.collection.marked = true
	p.Count, p.Item, p.ItemTrack = nil, nil, nil
	if marked, err := ReadLinkDesktopListItemCollectionTracking(p); !marked || err != nil {
		t.Fatalf("marked=%v error=%v", marked, err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"marked.read"})
}

func TestLinkDesktopListCollectionLifeBodyBinderKeepsProvidedHostsAndActualOwner(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	owner := &linkDesktopListCollectionLifeCollection{list: &linkDesktopListCollectionLifeList{}}
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	if err := p.AddItem(owner, f.item); err != nil || len(owner.list.items) != 1 || len(f.collection.list.items) != 0 {
		t.Fatalf("error=%v", err)
	}
	p.AddItem = func(collection, item any) error { return f.failure }
	p = LinkDesktopListItemCollectionLifecycleBodyBindings(p)
	if err := p.AddItem(owner, f.item); err != f.failure || len(owner.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionLifeItemBinderChecksCallvirtReceiverBeforeRawBody(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.ItemDirty, p.ItemTrack = nil, nil
	life := LinkDesktopListItemLifecycleSteps{StoreFlag: func(value any, field string, bit bool) error {
		item := value.(*linkDesktopListCollectionLifeItem)
		switch field {
		case "marked":
			item.marked = bit
		case "textisdirty":
			item.dirty[0] = bit
		case "valueisdirty":
			item.dirty[1] = bit
		case "enabledisdirty":
			item.dirty[2] = bit
		default:
			t.Fatal("wrong item raw field")
		}
		return f.hit("raw." + field)
	}}
	p = LinkDesktopListItemCollectionLifecycleItemBindings(p, life)
	if err := p.ItemTrack(nil); err != f.nullFailure {
		t.Fatalf("error=%v", err)
	}
	if err := p.ItemDirty(nil, true); err != f.nullFailure {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"item.receiver", "item.receiver"})
	f.trace = nil
	if err := p.ItemDirty(f.item, true); err != nil || f.item.dirty != [3]bool{true, true, true} {
		t.Fatalf("error=%v", err)
	}
	if err := p.ItemTrack(f.item); err != nil || !f.item.marked {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"item.receiver", "raw.textisdirty", "raw.valueisdirty", "raw.enabledisdirty", "item.receiver", "raw.marked"})
}

func TestLinkDesktopListCollectionLifeItemBinderMissingReceiverCheckStaysPending(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.ItemDirty, p.ItemTrack, p.CheckItemReceiver = nil, nil, nil
	life := LinkDesktopListItemLifecycleSteps{StoreFlag: func(any, string, bool) error { t.Fatal("raw body entered before callvirt check"); return nil }}
	p = LinkDesktopListItemCollectionLifecycleItemBindings(p, life)
	if err := p.ItemDirty(f.item, true); err == nil {
		t.Fatal("missing callvirt receiver host accepted")
	}
	if err := p.ItemTrack(f.item); err == nil {
		t.Fatal("missing callvirt receiver host accepted")
	}
}

func TestLinkDesktopListCollectionLifeItemBinderNewTextUsesOriginalConstructorChain(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.NewTextItem = nil
	var allocated *linkDesktopListCollectionLifeItem
	life := LinkDesktopListItemLifecycleSteps{
		Allocate: func() (any, error) {
			allocated = &linkDesktopListCollectionLifeItem{}
			return allocated, f.hit("allocate.item")
		},
		ObjectCtor: func(any) error { return f.hit("object.item.ctor") },
		StoreString: func(value any, field string, text any) error {
			item := value.(*linkDesktopListCollectionLifeItem)
			if field == "text" {
				item.text = text
			} else if field == "value" {
				item.value = text
			} else {
				t.Fatal("wrong constructor String field")
			}
			return f.hit("raw." + field)
		},
		StoreFlag: func(value any, field string, bit bool) error {
			if field != "enabled" {
				t.Fatal("constructor wrote dirty/marked")
			}
			value.(*linkDesktopListCollectionLifeItem).enabled = bit
			return f.hit("raw.enabled")
		},
	}
	life = LinkDesktopListItemConstructorBodyBindings(life)
	p = LinkDesktopListItemCollectionLifecycleItemBindings(p, life)
	text := &linkDesktopListPrimitiveStringFixture{[]uint16{0xD800, 0}}
	value, err := p.NewTextItem(text)
	if err != nil || value != allocated || allocated.text != text || allocated.value != nil || !allocated.enabled {
		t.Fatalf("value=%v error=%v", value, err)
	}
	linkDesktopAssertListCollectionLifeTrace(t, f.trace, []string{"allocate.item", "object.item.ctor", "raw.text", "raw.value", "raw.enabled"})
}

func TestLinkDesktopListCollectionLifeItemBinderPreservesProvidedNonvirtualHost(t *testing.T) {
	f, p := linkDesktopNewListCollectionLifeFixture(t)
	p.CheckItemReceiver = nil
	p = LinkDesktopListItemCollectionLifecycleItemBindings(p, LinkDesktopListItemLifecycleSteps{})
	if err := p.ItemDirty(f.item, true); err != nil || !f.item.dirty[1] {
		t.Fatalf("error=%v", err)
	}
	if err := p.ItemTrack(f.item); err != nil || !f.item.marked {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionLifePrimitiveBridgeUsesActualCollectionAndKeepsExistingHost(t *testing.T) {
	f, collection := linkDesktopNewListCollectionLifeFixture(t)
	actual := &linkDesktopListCollectionLifeCollection{list: &linkDesktopListCollectionLifeList{}, marked: true}
	primitive := LinkDesktopListStatePrimitiveCollectionLifecycleBindings(LinkDesktopListStatePrimitiveSteps{}, collection)
	if err := primitive.AddItem(actual, f.item); err != nil || len(actual.list.items) != 1 || len(f.collection.list.items) != 0 || !f.item.dirty[0] {
		t.Fatalf("error=%v", err)
	}
	primitive.AddItem = func(any, any) error { return f.failure }
	primitive = LinkDesktopListStatePrimitiveCollectionLifecycleBindings(primitive, LinkDesktopListItemCollectionLifecycleSteps{})
	if err := primitive.AddItem(actual, nil); err != f.failure || len(actual.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
}
