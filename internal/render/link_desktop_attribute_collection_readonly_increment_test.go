package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic raw StateItem/enumerator objects, not a CLR Dictionary oracle.
type desktopAttributeReadonlyIncrementItem struct{ value any }
type desktopAttributeReadonlyIncrementEntry struct{ key, value any }
type desktopAttributeReadonlyIncrementBag struct {
	name    string
	count   int32
	items   map[string]any
	keys    any
	entries []desktopAttributeReadonlyIncrementEntry
}
type desktopAttributeReadonlyIncrementStyle struct{ text legacy.Text }
type desktopAttributeReadonlyIncrementCollection struct {
	bag   *desktopAttributeReadonlyIncrementBag
	style any
}
type desktopAttributeReadonlyIncrementEnum struct {
	bag   *desktopAttributeReadonlyIncrementBag
	index int
}
type desktopAttributeReadonlyIncrementWrite struct {
	writer      any
	name, value legacy.Text
	encode, add bool
}
type desktopAttributeReadonlyIncrementFixture struct {
	p          LinkDesktopAttributeCollectionReadonlySteps
	collection *desktopAttributeReadonlyIncrementCollection
	a, b       *desktopAttributeReadonlyIncrementBag
	events     []string
	hook       func(string) error
	failAt     string
	fail       error
	equal      bool
	created    any
	writes     []desktopAttributeReadonlyIncrementWrite
}

func desktopAttributeReadonlyIncrementText(s string) legacy.Text { return legacy.TextFromString(s) }
func (f *desktopAttributeReadonlyIncrementFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		if err := f.hook(stage); err != nil {
			return err
		}
	}
	if stage == f.failAt {
		return f.fail
	}
	return nil
}
func desktopAttributeReadonlyIncrementTrace(t *testing.T, f *desktopAttributeReadonlyIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func desktopAttributeReadonlyIncrementResult(t *testing.T, got legacy.Text, err error, want string) {
	t.Helper()
	if err != nil || got == nil || got.String() != want {
		t.Fatal(got, err, "want", want)
	}
}
func desktopAttributeReadonlyIncrementNew(t *testing.T) *desktopAttributeReadonlyIncrementFixture {
	t.Helper()
	f := &desktopAttributeReadonlyIncrementFixture{
		a:    &desktopAttributeReadonlyIncrementBag{name: "a", items: map[string]any{}, keys: &struct{ name string }{"a-keys"}},
		b:    &desktopAttributeReadonlyIncrementBag{name: "b", items: map[string]any{}, keys: &struct{ name string }{"b-keys"}},
		fail: errors.New("synthetic AttributeCollection failure"), equal: true,
	}
	f.collection = &desktopAttributeReadonlyIncrementCollection{bag: f.a}
	f.p = LinkDesktopAttributeCollectionReadonlySteps{
		Collection: f.collection, Writer: "writer",
		Bag: func(collection any) (any, error) {
			object := collection.(*desktopAttributeReadonlyIncrementCollection)
			bag := object.bag
			label := "null"
			if bag != nil {
				label = bag.name
			}
			if err := f.step("bag:" + label); err != nil {
				return nil, err
			}
			if bag == nil {
				return nil, nil
			}
			return bag, nil
		},
		StyleCollection: func(collection any) (any, error) {
			style := collection.(*desktopAttributeReadonlyIncrementCollection).style
			return style, f.step("style")
		},
		StoreStyleCollection: func(collection, style any) error {
			collection.(*desktopAttributeReadonlyIncrementCollection).style = style
			return f.step("store-style")
		},
		NewCssStyleCollection: func(bag any) (any, error) {
			if bag != f.a && bag != f.b {
				t.Fatal("constructor bag", bag)
			}
			if err := f.step("new-css:" + bag.(*desktopAttributeReadonlyIncrementBag).name); err != nil {
				return nil, err
			}
			f.created = &desktopAttributeReadonlyIncrementStyle{text: desktopAttributeReadonlyIncrementText("new-css")}
			return f.created, nil
		},
		CssStyleValue: func(style any) (legacy.Text, error) {
			if err := f.step("css-value"); err != nil {
				return nil, err
			}
			if style == nil {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			return style.(*desktopAttributeReadonlyIncrementStyle).text, nil
		},
		EqualsIgnoreCase: func(left, right legacy.Text) (bool, error) {
			if right.String() != "style" {
				t.Fatal(right)
			}
			return f.equal, f.step("equals") // Deliberate branch fixture, not case-fold implementation.
		},
		BagItem: func(bag any, key legacy.Text) (any, error) {
			if err := f.step("bag-item:" + key.String()); err != nil {
				return nil, err
			}
			return bag.(*desktopAttributeReadonlyIncrementBag).items[key.String()], nil
		},
		BagKeys: func(bag any) (any, error) {
			object := bag.(*desktopAttributeReadonlyIncrementBag)
			return object.keys, f.step("keys:" + object.name)
		},
		BagCount: func(bag any) (int32, error) {
			if bag == nil {
				return 0, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			object := bag.(*desktopAttributeReadonlyIncrementBag)
			count := object.count
			return count, f.step("count:" + object.name)
		},
		BagEnumerator: func(bag any) (any, error) {
			object := bag.(*desktopAttributeReadonlyIncrementBag)
			if err := f.step("enum:" + object.name); err != nil {
				return nil, err
			}
			return &desktopAttributeReadonlyIncrementEnum{bag: object, index: -1}, nil
		},
		MoveNext: func(enumerator any) (bool, error) {
			object := enumerator.(*desktopAttributeReadonlyIncrementEnum)
			object.index++
			return object.index < len(object.bag.entries), f.step("next:" + strconv.Itoa(object.index))
		},
		EnumeratorValue: func(enumerator any) (any, error) {
			object := enumerator.(*desktopAttributeReadonlyIncrementEnum)
			if err := f.step("enum-value:" + strconv.Itoa(object.index)); err != nil {
				return nil, err
			}
			return object.bag.entries[object.index].value, nil
		},
		AsStateItem: func(value any) (any, error) {
			if err := f.step("as-state-item"); err != nil {
				return nil, err
			}
			item, ok := value.(*desktopAttributeReadonlyIncrementItem)
			if !ok || item == nil {
				return nil, nil
			}
			return item, nil
		},
		StateItemValue: func(item any) (any, error) {
			if err := f.step("state-item-value"); err != nil {
				return nil, err
			}
			return item.(*desktopAttributeReadonlyIncrementItem).value, nil
		},
		EnumeratorKey: func(enumerator any) (any, error) {
			object := enumerator.(*desktopAttributeReadonlyIncrementEnum)
			if err := f.step("enum-key:" + strconv.Itoa(object.index)); err != nil {
				return nil, err
			}
			return object.bag.entries[object.index].key, nil
		},
		AsString: func(value any) (legacy.Text, error) {
			if err := f.step("as-string"); err != nil {
				return nil, err
			}
			text, ok := value.(legacy.Text)
			if !ok {
				return nil, nil
			}
			return text, nil
		},
		WriteAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			f.writes = append(f.writes, desktopAttributeReadonlyIncrementWrite{writer, name, value, encode, false})
			return f.step("write:" + name.String())
		},
		AddAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			f.writes = append(f.writes, desktopAttributeReadonlyIncrementWrite{writer, name, value, encode, true})
			return f.step("add:" + name.String())
		},
	}
	return f
}
func desktopAttributeReadonlyIncrementEntries(f *desktopAttributeReadonlyIncrementFixture, entries ...desktopAttributeReadonlyIncrementEntry) {
	f.a.entries = entries
	f.a.count = int32(len(entries))
}
func desktopAttributeReadonlyIncrementEntryOf(name string, value any) desktopAttributeReadonlyIncrementEntry {
	return desktopAttributeReadonlyIncrementEntry{desktopAttributeReadonlyIncrementText(name), &desktopAttributeReadonlyIncrementItem{value}}
}
func desktopAttributeReadonlyIncrementOneTrace(add bool) []string {
	method := "write:x"
	if add {
		method = "add:x"
	}
	return []string{"bag:a", "count:a", "bag:a", "enum:a", "next:0", "enum-value:0", "as-state-item", "state-item-value", "as-string", "enum-key:0", "as-string", method, "next:1"}
}

func TestDesktopAttributeReadonlyIncrementItemAbsentCssSkipsCaseAndReadsBag(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.a.items["style"] = desktopAttributeReadonlyIncrementText("raw")
	f.p.EqualsIgnoreCase, f.p.NewCssStyleCollection = nil, nil
	got, err := ReadLinkDesktopAttributeCollectionItem(f.p, desktopAttributeReadonlyIncrementText("style"))
	desktopAttributeReadonlyIncrementResult(t, got, err, "raw")
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "bag:a", "bag-item:style", "as-string")
}
func TestDesktopAttributeReadonlyIncrementItemPresentCssRereadsStyle(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.collection.style = &desktopAttributeReadonlyIncrementStyle{text: desktopAttributeReadonlyIncrementText("first")}
	replacement := &desktopAttributeReadonlyIncrementStyle{text: desktopAttributeReadonlyIncrementText("second")}
	f.hook = func(stage string) error {
		if stage == "equals" {
			f.collection.style = replacement
		}
		return nil
	}
	f.p.Bag = nil
	got, err := ReadLinkDesktopAttributeCollectionItem(f.p, desktopAttributeReadonlyIncrementText("STYLE"))
	desktopAttributeReadonlyIncrementResult(t, got, err, "second")
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "equals", "style", "css-value")
}
func TestDesktopAttributeReadonlyIncrementItemCssBecomesNullThenValueFails(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.collection.style = &desktopAttributeReadonlyIncrementStyle{}
	f.hook = func(stage string) error {
		if stage == "equals" {
			f.collection.style = nil
		}
		return nil
	}
	_, err := ReadLinkDesktopAttributeCollectionItem(f.p, desktopAttributeReadonlyIncrementText("style"))
	var exception *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &exception) || exception.Kind != "NullReferenceException" {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "equals", "style", "css-value")
}
func TestDesktopAttributeReadonlyIncrementItemNonStyleUsesFreshBagAfterCompare(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.collection.style = &desktopAttributeReadonlyIncrementStyle{}
	f.equal = false
	f.b.items["x"] = desktopAttributeReadonlyIncrementText("bag-b")
	f.hook = func(stage string) error {
		if stage == "equals" {
			f.collection.bag = f.b
		}
		return nil
	}
	got, err := ReadLinkDesktopAttributeCollectionItem(f.p, desktopAttributeReadonlyIncrementText("x"))
	desktopAttributeReadonlyIncrementResult(t, got, err, "bag-b")
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "equals", "bag:b", "bag-item:x", "as-string")
}
func TestDesktopAttributeReadonlyIncrementItemIsinstWrongTypeReturnsNull(t *testing.T) {
	for _, value := range []any{nil, int32(2), &desktopAttributeReadonlyIncrementItem{desktopAttributeReadonlyIncrementText("nested")}} {
		f := desktopAttributeReadonlyIncrementNew(t)
		f.a.items["x"] = value
		got, err := ReadLinkDesktopAttributeCollectionItem(f.p, desktopAttributeReadonlyIncrementText("x"))
		if err != nil || got != nil {
			t.Fatal(got, err)
		}
	}
}
func TestDesktopAttributeReadonlyIncrementItemNullKeyIsNotRejectedUpfront(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.a.items[""] = desktopAttributeReadonlyIncrementText("host-null-key")
	got, err := ReadLinkDesktopAttributeCollectionItem(f.p, nil)
	desktopAttributeReadonlyIncrementResult(t, got, err, "host-null-key")
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "bag:a", "bag-item:", "as-string")
}
func TestDesktopAttributeReadonlyIncrementItemPendingAndFailureAreLazy(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.collection.style = &desktopAttributeReadonlyIncrementStyle{}
	f.p.EqualsIgnoreCase = nil
	if _, err := ReadLinkDesktopAttributeCollectionItem(f.p, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "style")
	f = desktopAttributeReadonlyIncrementNew(t)
	f.failAt = "as-string"
	if _, err := ReadLinkDesktopAttributeCollectionItem(f.p, nil); err != f.fail {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "bag:a", "bag-item:", "as-string")
}
func TestDesktopAttributeReadonlyIncrementKeysRetainOriginalKeysObject(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	keys, err := ReadLinkDesktopAttributeCollectionKeys(f.p)
	if err != nil || keys != f.a.keys {
		t.Fatal(keys, err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "bag:a", "keys:a")
}
func TestDesktopAttributeReadonlyIncrementCountForwardsRawInt32(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.a.count = -17
	got, err := ReadLinkDesktopAttributeCollectionCount(f.p)
	if err != nil || got != -17 {
		t.Fatal(got, err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "bag:a", "count:a")
}
func TestDesktopAttributeReadonlyIncrementCountNullBagUsesHostException(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.collection.bag = nil
	_, err := ReadLinkDesktopAttributeCollectionCount(f.p)
	var exception *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &exception) || exception.Kind != "NullReferenceException" {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "bag:null")
}
func TestDesktopAttributeReadonlyIncrementKeysAndCountPendingAfterFieldRead(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.p.BagKeys = nil
	if _, err := ReadLinkDesktopAttributeCollectionKeys(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "bag:a")
	f.events = nil
	f.p.BagCount = nil
	if _, err := ReadLinkDesktopAttributeCollectionCount(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "bag:a")
}
func TestDesktopAttributeReadonlyIncrementCssStyleLazyConstructorStoreFreshRead(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	got, err := ReadLinkDesktopAttributeCollectionCssStyle(f.p)
	if err != nil || got != f.created || f.collection.style != f.created {
		t.Fatal(got, err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "bag:a", "new-css:a", "store-style", "style")
}
func TestDesktopAttributeReadonlyIncrementCssStyleExistingStillRereadsField(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	style := &desktopAttributeReadonlyIncrementStyle{}
	f.collection.style = style
	f.p.Bag, f.p.NewCssStyleCollection, f.p.StoreStyleCollection = nil, nil, nil
	got, err := ReadLinkDesktopAttributeCollectionCssStyle(f.p)
	if err != nil || got != style {
		t.Fatal(got, err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "style")
}
func TestDesktopAttributeReadonlyIncrementCssStyleReturnsFieldAfterStoreNotLocal(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	replacement := &desktopAttributeReadonlyIncrementStyle{}
	f.hook = func(stage string) error {
		if stage == "store-style" {
			f.collection.style = replacement
		}
		return nil
	}
	got, err := ReadLinkDesktopAttributeCollectionCssStyle(f.p)
	if err != nil || got != replacement || got == f.created {
		t.Fatal(got, err)
	}
}
func TestDesktopAttributeReadonlyIncrementCssStyleCtorFailureDoesNotStore(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.failAt = "new-css:a"
	if _, err := ReadLinkDesktopAttributeCollectionCssStyle(f.p); err != f.fail {
		t.Fatal(err)
	}
	if f.collection.style != nil {
		t.Fatal(f.collection.style)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "bag:a", "new-css:a")
}
func TestDesktopAttributeReadonlyIncrementCssStylePendingStoreAfterAllocation(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.p.StoreStyleCollection = nil
	if _, err := ReadLinkDesktopAttributeCollectionCssStyle(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if f.created == nil || f.collection.style != nil {
		t.Fatal(f.created, f.collection.style)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "style", "bag:a", "new-css:a")
}

func TestDesktopAttributeReadonlyIncrementRenderAndAddExactSequenceTrueEncode(t *testing.T) {
	for _, add := range []bool{false, true} {
		f := desktopAttributeReadonlyIncrementNew(t)
		desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("v")))
		var err error
		if add {
			err = AddLinkDesktopAttributeCollectionAttributes(f.p)
		} else {
			err = RenderLinkDesktopAttributeCollection(f.p)
		}
		if err != nil || len(f.writes) != 1 || !f.writes[0].encode || f.writes[0].add != add || f.writes[0].writer != "writer" {
			t.Fatal(err, f.writes)
		}
		desktopAttributeReadonlyIncrementTrace(t, f, desktopAttributeReadonlyIncrementOneTrace(add)...)
	}
}
func TestDesktopAttributeReadonlyIncrementRenderNonpositiveCountSkipsWriterAndEnum(t *testing.T) {
	for _, count := range []int32{0, -1} {
		f := desktopAttributeReadonlyIncrementNew(t)
		f.a.count = count
		f.p.Writer, f.p.BagEnumerator, f.p.WriteAttribute = nil, nil, nil
		if err := RenderLinkDesktopAttributeCollection(f.p); err != nil {
			t.Fatal(err)
		}
		desktopAttributeReadonlyIncrementTrace(t, f, "bag:a", "count:a")
	}
}
func TestDesktopAttributeReadonlyIncrementRenderFreshBagAfterCount(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.a.count = 1
	f.b.entries = []desktopAttributeReadonlyIncrementEntry{desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("b"))}
	f.hook = func(stage string) error {
		if stage == "count:a" {
			f.collection.bag = f.b
		}
		return nil
	}
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil || f.writes[0].value.String() != "b" {
		t.Fatal(err, f.writes)
	}
	want := desktopAttributeReadonlyIncrementOneTrace(false)
	want[2], want[3] = "bag:b", "enum:b"
	desktopAttributeReadonlyIncrementTrace(t, f, want...)
}
func TestDesktopAttributeReadonlyIncrementRenderCachesEnumeratorNotBagEachItem(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("a")), desktopAttributeReadonlyIncrementEntryOf("y", desktopAttributeReadonlyIncrementText("a2")))
	f.hook = func(stage string) error {
		if stage == "write:x" {
			f.collection.bag = f.b
		}
		return nil
	}
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil || len(f.writes) != 2 || f.writes[1].name.String() != "y" {
		t.Fatal(err, f.writes)
	}
	for _, event := range f.events {
		if event == "bag:b" || event == "enum:b" {
			t.Fatal(f.events)
		}
	}
}
func TestDesktopAttributeReadonlyIncrementRenderWrongStateItemSkipsKeyAndValue(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntry{int32(7), desktopAttributeReadonlyIncrementText("not-StateItem")})
	f.p.StateItemValue, f.p.EnumeratorKey, f.p.AsString, f.p.WriteAttribute = nil, nil, nil, nil
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, "bag:a", "count:a", "bag:a", "enum:a", "next:0", "enum-value:0", "as-state-item", "next:1")
}
func TestDesktopAttributeReadonlyIncrementRenderWrongStringValueStillReadsKey(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", int32(5)))
	f.p.WriteAttribute = nil
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil || len(f.writes) != 0 {
		t.Fatal(err, f.writes)
	}
	want := desktopAttributeReadonlyIncrementOneTrace(false)
	want = append(want[:11], "next:1")
	desktopAttributeReadonlyIncrementTrace(t, f, want...)
}
func TestDesktopAttributeReadonlyIncrementRenderWrongKeyDoesNotThrowCast(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntry{int32(2), &desktopAttributeReadonlyIncrementItem{desktopAttributeReadonlyIncrementText("v")}})
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil || len(f.writes) != 0 {
		t.Fatal(err, f.writes)
	}
}
func TestDesktopAttributeReadonlyIncrementRenderNullTextAndKeySkipButEmptyEmit(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f,
		desktopAttributeReadonlyIncrementEntry{nil, &desktopAttributeReadonlyIncrementItem{desktopAttributeReadonlyIncrementText("v")}},
		desktopAttributeReadonlyIncrementEntryOf("x", legacy.Text(nil)),
		desktopAttributeReadonlyIncrementEntryOf("", legacy.Text{}),
	)
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil || len(f.writes) != 1 || f.writes[0].name == nil || f.writes[0].value == nil {
		t.Fatal(err, f.writes)
	}
}
func TestDesktopAttributeReadonlyIncrementRenderDuplicateNamesKeepEnumOrder(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("one")), desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("two")))
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil || len(f.writes) != 2 || f.writes[0].value.String() != "one" || f.writes[1].value.String() != "two" {
		t.Fatal(err, f.writes)
	}
}
func TestDesktopAttributeReadonlyIncrementRenderBypassesGetItemAndCachedCss(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.collection.style = &desktopAttributeReadonlyIncrementStyle{text: desktopAttributeReadonlyIncrementText("cached-css")}
	f.a.items["style"] = desktopAttributeReadonlyIncrementText("bag-item")
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("style", desktopAttributeReadonlyIncrementText("raw-enum")))
	f.p.StyleCollection, f.p.BagItem, f.p.CssStyleValue, f.p.EqualsIgnoreCase = nil, nil, nil, nil
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil || f.writes[0].value.String() != "raw-enum" {
		t.Fatal(err, f.writes)
	}
}
func TestDesktopAttributeReadonlyIncrementRenderKeyErrorWinsAfterNonStringValue(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", int32(9)))
	f.failAt = "enum-key:0"
	if err := RenderLinkDesktopAttributeCollection(f.p); err != f.fail {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, desktopAttributeReadonlyIncrementOneTrace(false)[:10]...)
}
func TestDesktopAttributeReadonlyIncrementRenderFailuresPreserveReachedPrefix(t *testing.T) {
	want := desktopAttributeReadonlyIncrementOneTrace(false)
	for _, index := range []int{1, 3, 4, 5, 6, 7, 8, 9, 11, 12} {
		f := desktopAttributeReadonlyIncrementNew(t)
		desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("v")))
		f.failAt = want[index]
		if err := RenderLinkDesktopAttributeCollection(f.p); err != f.fail {
			t.Fatal(err)
		}
		desktopAttributeReadonlyIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopAttributeReadonlyIncrementRenderMissingWriterAfterAllValueReads(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("v")))
	f.p.WriteAttribute = nil
	if err := RenderLinkDesktopAttributeCollection(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, desktopAttributeReadonlyIncrementOneTrace(false)[:11]...)
}
func TestDesktopAttributeReadonlyIncrementAddMissingWriterDoesNotUseWrite(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("v")))
	f.p.AddAttribute = nil
	if err := AddLinkDesktopAttributeCollectionAttributes(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if len(f.writes) != 0 {
		t.Fatal(f.writes)
	}
}
func TestDesktopAttributeReadonlyIncrementRenderFailureDoesNotRollbackHostCalls(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("v")), desktopAttributeReadonlyIncrementEntryOf("y", desktopAttributeReadonlyIncrementText("v2")))
	f.failAt = "write:y"
	if err := RenderLinkDesktopAttributeCollection(f.p); err != f.fail || len(f.writes) != 2 {
		t.Fatal(err, f.writes)
	}
	if f.events[len(f.events)-1] != "write:y" {
		t.Fatal(f.events)
	}
}
func TestDesktopAttributeReadonlyIncrementRenderUtf16PassesUnmodified(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	key, value := legacy.Text{0xD800, 0, 'x'}, legacy.Text{0xDC00, '&'}
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntry{key, &desktopAttributeReadonlyIncrementItem{value}})
	if err := RenderLinkDesktopAttributeCollection(f.p); err != nil || !reflect.DeepEqual(f.writes[0].name, key) || !reflect.DeepEqual(f.writes[0].value, value) {
		t.Fatal(err, f.writes)
	}
}

func TestDesktopAttributeReadonlyIncrementCallbackFactoriesUsePassedCollection(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.b.items["x"] = desktopAttributeReadonlyIncrementText("b")
	other := &desktopAttributeReadonlyIncrementCollection{bag: f.b}
	got, err := LinkDesktopAttributeCollectionItemReader(f.p)(other, desktopAttributeReadonlyIncrementText("x"))
	desktopAttributeReadonlyIncrementResult(t, got, err, "b")
	keys, err := LinkDesktopAttributeCollectionKeysReader(f.p)(other)
	if err != nil || keys != f.b.keys || f.p.Collection != f.collection {
		t.Fatal(keys, err)
	}
}
func TestDesktopAttributeReadonlyIncrementRendererFactoryUsesPassedWriter(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	f.b.count = 1
	f.b.entries = []desktopAttributeReadonlyIncrementEntry{desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("b"))}
	other := &desktopAttributeReadonlyIncrementCollection{bag: f.b}
	if err := LinkDesktopAttributeCollectionRenderer(f.p)(other, "other-writer"); err != nil || f.writes[0].writer != "other-writer" || f.p.Writer != "writer" {
		t.Fatal(err, f.writes)
	}
}
func TestDesktopAttributeReadonlyIncrementWriterBindingExactVirtualOverloads(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("v")))
	w, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{AsHttpWriter: func(any) (any, error) { return nil, nil }}, "inner", legacy.Text{9}, true)
	if err != nil {
		t.Fatal(err)
	}
	calls := []string{}
	w.Overrides.WriteAttribute = func(writer *LinkDesktopHtmlTextWriter, name, value legacy.Text, encode bool) error {
		if writer != w || !encode || name.String() != "x" || value.String() != "v" {
			t.Fatal(writer, name, value, encode)
		}
		calls = append(calls, "write-true")
		return nil
	}
	w.Host.HtmlAttributeEncode = func(value legacy.Text) (legacy.Text, error) { calls = append(calls, "encode"); return value, nil }
	w.Overrides.AddAttribute = func(writer *LinkDesktopHtmlTextWriter, name, value legacy.Text, key int32) error {
		calls = append(calls, "add")
		return nil
	}
	w.Host.LowerInvariant = func(value legacy.Text) (legacy.Text, error) { return value, nil }
	p := LinkDesktopAttributeCollectionHtmlWriterSteps(f.p)
	p.Writer = w
	if err := RenderLinkDesktopAttributeCollection(p); err != nil {
		t.Fatal(err)
	}
	if err := AddLinkDesktopAttributeCollectionAttributes(p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"write-true", "encode", "add"}) {
		t.Fatal(calls)
	}
	if len(f.writes) != 0 {
		t.Fatal("old writer callbacks used")
	}
}
func TestDesktopAttributeReadonlyIncrementActualWriterRenderEncodesRawStyle(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("style", desktopAttributeReadonlyIncrementText("raw&\"")))
	f.collection.style = &desktopAttributeReadonlyIncrementStyle{text: desktopAttributeReadonlyIncrementText("cached")}
	output := legacy.Text{}
	w, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(any) (any, error) { return nil, nil },
		Sink: func(inner any, method, sig string, args ...any) error {
			if len(args) == 1 {
				switch value := args[0].(type) {
				case legacy.Text:
					output = append(output, value...)
				case uint16:
					output = append(output, value)
				}
			}
			return nil
		},
	}, "inner", legacy.Text{9}, false)
	if err != nil {
		t.Fatal(err)
	}
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	p := LinkDesktopAttributeCollectionHtmlWriterSteps(f.p)
	p.Writer = w
	if err := RenderLinkDesktopAttributeCollection(p); err != nil || output.String() != " style=\"raw&amp;&quot;\"" {
		t.Fatal(err, output.String())
	}
}
func TestDesktopAttributeReadonlyIncrementActualWriterAddQueuesEncodedNames(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("id", desktopAttributeReadonlyIncrementText("a&b")))
	w, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{
		AsHttpWriter:   func(any) (any, error) { return nil, nil },
		LowerInvariant: func(value legacy.Text) (legacy.Text, error) { return value, nil },
	}, "inner", legacy.Text{9}, false)
	if err != nil {
		t.Fatal(err)
	}
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{})
	p := LinkDesktopAttributeCollectionHtmlWriterSteps(f.p)
	p.Writer = w
	if err := AddLinkDesktopAttributeCollectionAttributes(p); err != nil || w.attrCount != 1 || w.attrList[0].value.String() != "a&amp;b" {
		t.Fatal(err, w.attrCount)
	}
}
func TestDesktopAttributeReadonlyIncrementWriterBindingInvalidTargetIsPendingAtCall(t *testing.T) {
	f := desktopAttributeReadonlyIncrementNew(t)
	desktopAttributeReadonlyIncrementEntries(f, desktopAttributeReadonlyIncrementEntryOf("x", desktopAttributeReadonlyIncrementText("v")))
	p := LinkDesktopAttributeCollectionHtmlWriterSteps(f.p)
	p.Writer = nil
	if err := RenderLinkDesktopAttributeCollection(p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopAttributeReadonlyIncrementTrace(t, f, desktopAttributeReadonlyIncrementOneTrace(false)[:11]...)
}
