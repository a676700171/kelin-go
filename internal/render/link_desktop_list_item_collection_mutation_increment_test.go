package render

import (
	"errors"
	"reflect"
	"testing"
)

type linkDesktopListCollectionMutationFixture struct {
	base                    *linkDesktopListCollectionLifeFixture
	boundsFailure           error
	lastNewItem, indexInput any
}

func linkDesktopNewListCollectionMutationFixture(t *testing.T) (*linkDesktopListCollectionMutationFixture, LinkDesktopListItemCollectionMutationSteps) {
	t.Helper()
	base, lifecycle := linkDesktopNewListCollectionLifeFixture(t)
	f := &linkDesktopListCollectionMutationFixture{base: base, boundsFailure: errors.New("managed ArrayList bounds failure")}
	base.collection.list.items = []any{base.item}
	newText := lifecycle.NewTextItem
	lifecycle.NewTextItem = func(text any) (any, error) { value, err := newText(text); f.lastNewItem = value; return value, err }
	p := LinkDesktopListItemCollectionMutationSteps{
		Lifecycle: lifecycle,
		ListSetItem: func(value any, index int32, item any) error {
			list := value.(*linkDesktopListCollectionLifeList)
			if index < 0 || index >= int32(len(list.items)) {
				return f.boundsFailure
			}
			list.items[index] = item
			return base.hit("list.set")
		},
		ListClear: func(value any) error {
			value.(*linkDesktopListCollectionLifeList).items = nil
			return base.hit("list.clear")
		},
		ListInsert: func(value any, index int32, item any) error {
			list := value.(*linkDesktopListCollectionLifeList)
			if index < 0 || index > int32(len(list.items)) {
				return f.boundsFailure
			}
			at := int(index)
			list.items = append(list.items, nil)
			copy(list.items[at+1:], list.items[at:])
			list.items[at] = item
			return base.hit("list.insert")
		},
		ListRemoveAt: func(value any, index int32) error {
			list := value.(*linkDesktopListCollectionLifeList)
			if index < 0 || index >= int32(len(list.items)) {
				return f.boundsFailure
			}
			at := int(index)
			list.items = append(list.items[:at], list.items[at+1:]...)
			return base.hit("list.removeat")
		},
		ListIndexOf: func(value, item any) (int32, error) {
			f.indexInput = item
			if err := base.hit("list.indexof"); err != nil {
				return 0, err
			}
			// A declared pointer/null fixture,not the production ObjectEquals host.
			for index, candidate := range value.(*linkDesktopListCollectionLifeList).items {
				if candidate == item {
					return int32(index), nil
				}
			}
			return -1, nil
		},
	}
	return f, p
}

func linkDesktopAssertListCollectionMutationTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopListCollectionMutationSetItemReadsListBeforeCastWithoutFlags(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked, f.base.collection.saveAll = true, false
	replacement := &linkDesktopListCollectionLifeItem{}
	p.Lifecycle.ReadFlag, p.Lifecycle.StoreFlag = nil, nil
	if err := WriteLinkDesktopListItemCollectionInterfaceItem(p, 0, replacement); err != nil || f.base.collection.list.items[0] != replacement || f.base.collection.saveAll || replacement.marked || replacement.dirty[0] {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "item.cast", "list.set"})
}

func TestLinkDesktopListCollectionMutationSetItemCapturesListAcrossCastSideEffect(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	oldList := f.base.collection.list
	newList := &linkDesktopListCollectionLifeList{items: []any{nil}}
	replacement := &linkDesktopListCollectionLifeItem{}
	cast := p.Lifecycle.CastItem
	p.Lifecycle.CastItem = func(value any) (any, error) {
		item, err := cast(value)
		f.base.collection.list = newList
		return item, err
	}
	if err := WriteLinkDesktopListItemCollectionInterfaceItem(p, 0, replacement); err != nil || oldList.items[0] != replacement || newList.items[0] != nil {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationSetItemNullOwnerFailsBeforeWrongTypeCast(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.Lifecycle.Collection = nil
	if err := WriteLinkDesktopListItemCollectionInterfaceItem(p, 0, int32(4)); err != f.base.nullFailure || len(f.base.trace) != 0 {
		t.Fatalf("error=%v trace=%v", err, f.base.trace)
	}
}

func TestLinkDesktopListCollectionMutationSetItemCastFailurePrecedesBounds(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	if err := WriteLinkDesktopListItemCollectionInterfaceItem(p, -1, int32(4)); err != f.base.castFailure || f.base.collection.list.items[0] != f.base.item {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "item.cast"})
}

func TestLinkDesktopListCollectionMutationSetNullItemDoesNotMarkTrackedCollection(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked, f.base.collection.saveAll = true, false
	if err := WriteLinkDesktopListItemCollectionInterfaceItem(p, 0, nil); err != nil || f.base.collection.list.items[0] != nil || f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationSetFailureKeepsRawCellEffect(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.failAt = "list.set"
	if err := WriteLinkDesktopListItemCollectionInterfaceItem(p, 0, nil); err != f.base.failure || f.base.collection.list.items[0] != nil {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationTrackedClearMutatesBeforeSaveAll(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked, f.base.collection.saveAll = true, false
	if err := ClearLinkDesktopListItemCollection(p); err != nil || len(f.base.collection.list.items) != 0 || !f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "list.clear", "marked.read", "saveAll.store"})
}

func TestLinkDesktopListCollectionMutationUntrackedClearKeepsExistingSaveAll(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.Lifecycle.StoreFlag = nil
	if err := ClearLinkDesktopListItemCollection(p); err != nil || !f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "list.clear", "marked.read"})
}

func TestLinkDesktopListCollectionMutationEmptyRepeatedClearDoesNotSkipStores(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked = true
	f.base.collection.list.items = nil
	for i := 0; i < 2; i++ {
		if err := ClearLinkDesktopListItemCollection(p); err != nil {
			t.Fatal(err)
		}
	}
	clears, stores := 0, 0
	for _, stage := range f.base.trace {
		if stage == "list.clear" {
			clears++
		}
		if stage == "saveAll.store" {
			stores++
		}
	}
	if clears != 2 || stores != 2 {
		t.Fatalf("clears=%d stores=%d", clears, stores)
	}
}

func TestLinkDesktopListCollectionMutationClearFailureKeepsEffectButSkipsFlags(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.failAt, f.base.collection.saveAll = "list.clear", false
	if err := ClearLinkDesktopListItemCollection(p); err != f.base.failure || len(f.base.collection.list.items) != 0 || f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "list.clear"})
}

func TestLinkDesktopListCollectionMutationReadsMarkedAfterCollectionMutation(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.saveAll = false
	clear := p.ListClear
	p.ListClear = func(list any) error { err := clear(list); f.base.collection.marked = true; return err }
	if err := ClearLinkDesktopListItemCollection(p); err != nil || !f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationMarkedReadFailureRetainsInsert(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.failAt, f.base.collection.saveAll = "marked.read", false
	if err := InsertLinkDesktopListItemCollectionItem(p, 0, nil); err != f.base.failure || len(f.base.collection.list.items) != 2 || f.base.collection.list.items[0] != nil || f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationSaveAllFailureRetainsRemoveAt(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.failAt, f.base.collection.marked, f.base.collection.saveAll = "saveAll.store", true, false
	if err := RemoveLinkDesktopListItemCollectionAt(p, 0); err != f.base.failure || len(f.base.collection.list.items) != 0 || !f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationInsertIsFullSaveNotItemDirtyOrTrack(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked, f.base.collection.saveAll = true, false
	p.Lifecycle.ItemDirty = func(any, bool) error { t.Fatal("Insert called item Dirty"); return nil }
	p.Lifecycle.ItemTrack = func(any) error { t.Fatal("Insert called item Track"); return nil }
	if err := InsertLinkDesktopListItemCollectionItem(p, 0, f.base.item); err != nil || !f.base.collection.saveAll || f.base.item.dirty[0] || f.base.item.marked {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "list.insert", "marked.read", "saveAll.store"})
}

func TestLinkDesktopListCollectionMutationTrackedNullInsertSucceedsUnlikeTrackedAdd(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked, f.base.collection.saveAll = true, false
	if err := InsertLinkDesktopListItemCollectionItem(p, 1, nil); err != nil || len(f.base.collection.list.items) != 2 || f.base.collection.list.items[1] != nil || !f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	if err := AddLinkDesktopListItemCollectionItem(p.Lifecycle, nil); err != f.base.nullFailure || len(f.base.collection.list.items) != 3 {
		t.Fatalf("add error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationInsertBoundsDoNotQueryMarked(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	if err := InsertLinkDesktopListItemCollectionItem(p, -1, f.base.item); err != f.boundsFailure || len(f.base.collection.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read"})
}

func TestLinkDesktopListCollectionMutationInsertStringConstructsBeforeBounds(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	text := new(int)
	if err := InsertLinkDesktopListItemCollectionText(p, 9, text); err != f.boundsFailure || f.lastNewItem == nil || len(f.base.collection.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
	item := f.lastNewItem.(*linkDesktopListCollectionLifeItem)
	if item.text != text || item.value != nil || !item.enabled {
		t.Fatal("original String constructor arguments replaced")
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"new.item.text", "list.read"})
}

func TestLinkDesktopListCollectionMutationInsertStringCtorFailurePreventsHost(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.failAt = "new.item.text"
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := InsertLinkDesktopListItemCollectionText(p, 0, nil); err != f.base.failure || len(f.base.collection.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"new.item.text"})
}

func TestLinkDesktopListCollectionMutationInterfaceInsertCastsBeforeCollection(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.Lifecycle.Collection = nil
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := InsertLinkDesktopListItemCollectionInterface(p, -1, int32(3)); err != f.base.castFailure {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"item.cast"})
}

func TestLinkDesktopListCollectionMutationInterfaceInsertKeepsCapturedIndexAndNull(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.InsertItem = func(owner any, index int32, item any) error {
		if owner != f.base.collection || index != -7 || item != nil {
			t.Fatal("IList.Insert host arguments replaced")
		}
		return f.base.failure
	}
	if err := InsertLinkDesktopListItemCollectionInterface(p, -7, nil); err != f.base.failure {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationRemoveAtBoundsLeaveSaveAllUnchanged(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked, f.base.collection.saveAll = true, false
	if err := RemoveLinkDesktopListItemCollectionAt(p, 9); err != f.boundsFailure || f.base.collection.saveAll || len(f.base.collection.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read"})
}

func TestLinkDesktopListCollectionMutationIndexOfReturnsExactArrayListHostResult(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.ListIndexOf = func(list, item any) (int32, error) {
		if list != f.base.collection.list || item != f.base.item {
			t.Fatal("IndexOf arguments changed")
		}
		return -5, nil
	}
	if index, err := IndexLinkDesktopListItemCollectionItem(p, f.base.item); err != nil || index != -5 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListCollectionMutationIndexOfMissingEqualityHostRemainsPending(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.ListIndexOf = nil
	if _, err := IndexLinkDesktopListItemCollectionItem(p, f.base.item); err == nil {
		t.Fatal("missing actual ArrayList.IndexOf became a finder/equality default")
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read"})
}

func TestLinkDesktopListCollectionMutationRemoveMissingItemDoesNotMarkFullSave(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked, f.base.collection.saveAll = true, false
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := RemoveLinkDesktopListItemCollectionItem(p, &linkDesktopListCollectionLifeItem{}); err != nil || f.base.collection.saveAll || len(f.base.collection.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "list.indexof"})
}

func TestLinkDesktopListCollectionMutationRemoveSkipsEveryNegativeIndex(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.IndexOf = func(any, any) (int32, error) { return -2, nil }
	p.RemoveAt = nil
	if err := RemoveLinkDesktopListItemCollectionItem(p, f.base.item); err != nil || len(f.base.collection.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationRemoveFoundItemCallsFreshRemoveAt(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.marked, f.base.collection.saveAll = true, false
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := RemoveLinkDesktopListItemCollectionItem(p, f.base.item); err != nil || len(f.base.collection.list.items) != 0 || !f.base.collection.saveAll {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "list.indexof", "list.read", "list.removeat", "marked.read", "saveAll.store"})
}

func TestLinkDesktopListCollectionMutationRemoveStringUsesNewItemIndexOfNotRemoveHost(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	text := new(int)
	p.ListIndexOf = func(list, item any) (int32, error) {
		if list != f.base.collection.list || item != f.lastNewItem || item.(*linkDesktopListCollectionLifeItem).text != text {
			t.Fatal("Remove(String) did not pass new item to IndexOf")
		}
		return 0, f.base.hit("list.indexof")
	}
	p.RemoveItem = func(any, any) error { t.Fatal("Remove(String) called Remove(ListItem) instead of IndexOf"); return nil }
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := RemoveLinkDesktopListItemCollectionText(p, text); err != nil || len(f.base.collection.list.items) != 0 {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"new.item.text", "list.read", "list.indexof", "list.read", "list.removeat", "marked.read"})
}

func TestLinkDesktopListCollectionMutationRemoveStringConstructsBeforeNullOwner(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.Lifecycle.Collection = nil
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := RemoveLinkDesktopListItemCollectionText(p, nil); err != f.base.nullFailure || f.lastNewItem == nil {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"new.item.text"})
}

func TestLinkDesktopListCollectionMutationRemoveIndexFailurePreventsRemoveAt(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.failAt = "list.indexof"
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := RemoveLinkDesktopListItemCollectionItem(p, f.base.item); err != f.base.failure || len(f.base.collection.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"list.read", "list.indexof"})
}

func TestLinkDesktopListCollectionMutationRemoveAtReadsListAfterIndexOfSideEffect(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	oldList := f.base.collection.list
	newList := &linkDesktopListCollectionLifeList{items: []any{nil, f.base.item}}
	p.ListIndexOf = func(list, item any) (int32, error) {
		if list != oldList {
			t.Fatal("IndexOf failed to capture original list")
		}
		f.base.collection.list = newList
		return 1, nil
	}
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := RemoveLinkDesktopListItemCollectionItem(p, f.base.item); err != nil || len(oldList.items) != 1 || !reflect.DeepEqual(newList.items, []any{nil}) {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationInterfaceRemoveCastsBeforeNonvirtualHost(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.Lifecycle.Collection = nil
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := RemoveLinkDesktopListItemCollectionInterface(p, int32(3)); err != f.base.castFailure {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListCollectionMutationTrace(t, f.base.trace, []string{"item.cast"})
}

func TestLinkDesktopListCollectionMutationInterfaceRemoveNullFindsNullEntry(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	f.base.collection.list.items = []any{nil, f.base.item}
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := RemoveLinkDesktopListItemCollectionInterface(p, nil); err != nil || len(f.base.collection.list.items) != 1 || f.base.collection.list.items[0] != f.base.item {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationLeafFirstBodyBindingUsesActualOwner(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	actual := &linkDesktopListCollectionLifeCollection{list: &linkDesktopListCollectionLifeList{items: []any{f.base.item}}, marked: true}
	p.Lifecycle.Collection = "template"
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := p.RemoveItem(actual, f.base.item); err != nil || len(actual.list.items) != 0 || !actual.saveAll || len(f.base.collection.list.items) != 1 || p.Lifecycle.Collection != "template" {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationBodyBindingPreservesSuppliedRemoveAt(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	p.IndexOf = func(any, any) (int32, error) { return 71, nil }
	p.RemoveAt = func(owner any, index int32) error {
		if owner != f.base.collection || index != 71 {
			t.Fatal("provided RemoveAt arguments replaced")
		}
		return f.base.failure
	}
	p = LinkDesktopListItemCollectionMutationBodyBindings(p)
	if err := p.RemoveItem(f.base.collection, f.base.item); err != f.base.failure || len(f.base.collection.list.items) != 1 {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationReadonlyBindingFillsOnlyAbsentRawHosts(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	raw := LinkDesktopListItemCollectionReadonlySteps{ListItemsField: p.Lifecycle.ReadList, CastListItem: p.Lifecycle.CastItem}
	p.Lifecycle.ReadList, p.Lifecycle.CastItem = nil, nil
	p = LinkDesktopListItemCollectionMutationReadonlyBindings(p, raw)
	if err := WriteLinkDesktopListItemCollectionInterfaceItem(p, 0, nil); err != nil || f.base.collection.list.items[0] != nil {
		t.Fatalf("error=%v", err)
	}
	p.Lifecycle.ReadList = func(any) (any, error) { return nil, f.base.failure }
	p = LinkDesktopListItemCollectionMutationReadonlyBindings(p, LinkDesktopListItemCollectionReadonlySteps{})
	if err := ClearLinkDesktopListItemCollection(p); err != f.base.failure {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListCollectionMutationMissingSelectedNonvirtualHostDoesNotDefault(t *testing.T) {
	f, p := linkDesktopNewListCollectionMutationFixture(t)
	if err := RemoveLinkDesktopListItemCollectionItem(p, f.base.item); err == nil {
		t.Fatal("missing nonvirtual IndexOf accepted")
	}
	if err := InsertLinkDesktopListItemCollectionInterface(p, 0, f.base.item); err == nil {
		t.Fatal("missing nonvirtual Insert accepted")
	}
	if err := RemoveLinkDesktopListItemCollectionInterface(p, f.base.item); err == nil {
		t.Fatal("missing nonvirtual Remove accepted")
	}
}
