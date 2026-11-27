package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic ArrayList/cast adapters; not an ArrayList implementation/oracle.
type desktopListCollectionReadonlyIncrementList struct {
	name       string
	values     []any
	enumerator any
}
type desktopListCollectionReadonlyIncrementCollection struct {
	list *desktopListCollectionReadonlyIncrementList
}
type desktopListCollectionReadonlyIncrementFixture struct {
	p          LinkDesktopListItemCollectionReadonlySteps
	collection *desktopListCollectionReadonlyIncrementCollection
	a, b       *desktopListCollectionReadonlyIncrementList
	events     []string
	hook       func(string) error
	fail       error
	failAt     string
}

func (f *desktopListCollectionReadonlyIncrementFixture) step(stage string) error {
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
func desktopListCollectionReadonlyIncrementTrace(t *testing.T, f *desktopListCollectionReadonlyIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func desktopListCollectionReadonlyIncrementException(t *testing.T, err error, kind string) {
	t.Helper()
	var exception *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &exception) || exception.Kind != kind {
		t.Fatal(err, "want", kind)
	}
}
func desktopListCollectionReadonlyIncrementNew(t *testing.T) *desktopListCollectionReadonlyIncrementFixture {
	t.Helper()
	f := &desktopListCollectionReadonlyIncrementFixture{
		a:    &desktopListCollectionReadonlyIncrementList{name: "a", enumerator: &struct{ name string }{"a-enum"}},
		b:    &desktopListCollectionReadonlyIncrementList{name: "b", enumerator: &struct{ name string }{"b-enum"}},
		fail: errors.New("synthetic ListItemCollection failure"),
	}
	f.collection = &desktopListCollectionReadonlyIncrementCollection{list: f.a}
	list := func(value any) (*desktopListCollectionReadonlyIncrementList, error) {
		if value == nil {
			return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		return value.(*desktopListCollectionReadonlyIncrementList), nil
	}
	f.p = LinkDesktopListItemCollectionReadonlySteps{
		Collection: f.collection,
		ListItemsField: func(collection any) (any, error) {
			if collection == nil {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			value := collection.(*desktopListCollectionReadonlyIncrementCollection).list
			name := "null"
			if value != nil {
				name = value.name
			}
			if err := f.step("list:" + name); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			return value, nil
		},
		ArrayListCount: func(value any) (int32, error) {
			object, err := list(value)
			if err != nil {
				return 0, err
			}
			count := int32(len(object.values))
			return count, f.step("count:" + object.name)
		},
		ArrayListItem: func(value any, index int32) (any, error) {
			object, err := list(value)
			if err != nil {
				return nil, err
			}
			if err := f.step("item:" + object.name + ":" + strconv.FormatInt(int64(index), 10)); err != nil {
				return nil, err
			}
			if index < 0 || int64(index) >= int64(len(object.values)) {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "ArgumentOutOfRangeException", Parameter: "index"}
			}
			return object.values[index], nil
		},
		CastListItem: func(value any) (any, error) {
			if err := f.step("cast-item"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			item, ok := value.(*desktopListItemReadonlyIncrementItem)
			if !ok {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "InvalidCastException"}
			}
			if item == nil {
				return nil, nil
			}
			return item, nil
		},
		ArrayListEnumerator: func(value any) (any, error) {
			object, err := list(value)
			if err != nil {
				return nil, err
			}
			return object.enumerator, f.step("enum:" + object.name)
		},
	}
	return f
}

func TestDesktopListCollectionReadonlyIncrementCountOriginalListFieldOnce(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.a.values = []any{nil, nil}
	got, err := ReadLinkDesktopListItemCollectionCount(f.p)
	if err != nil || got != 2 {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "count:a")
}
func TestDesktopListCollectionReadonlyIncrementCountDoesNotEnumerateOrCast(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.p.ArrayListEnumerator, f.p.ArrayListItem, f.p.CastListItem = nil, nil, nil
	got, err := ReadLinkDesktopListItemCollectionCount(f.p)
	if err != nil || got != 0 {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "count:a")
}
func TestDesktopListCollectionReadonlyIncrementCountForwardsSignedResult(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.p.ArrayListCount = func(list any) (int32, error) {
		if list != f.a {
			t.Fatal(list)
		}
		return -3, nil
	}
	got, err := ReadLinkDesktopListItemCollectionCount(f.p)
	if err != nil || got != -3 {
		t.Fatal(got, err)
	}
}
func TestDesktopListCollectionReadonlyIncrementItemCastRetainsOriginalIdentity(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := &desktopListItemReadonlyIncrementItem{}
	f.a.values = []any{item}
	got, err := ReadLinkDesktopListItemCollectionItem(f.p, 0)
	if err != nil || got != item {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "item:a:0", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementItemNullPassesCastUnchanged(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.a.values = []any{nil}
	got, err := ReadLinkDesktopListItemCollectionItem(f.p, 0)
	if err != nil || got != nil {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "item:a:0", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementItemWrongTypeThrowsNotSkip(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.a.values = []any{legacy.TextFromString("not-item")}
	_, err := ReadLinkDesktopListItemCollectionItem(f.p, 0)
	desktopListCollectionReadonlyIncrementException(t, err, "InvalidCastException")
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "item:a:0", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementBoundsAreArrayListBeforeCast(t *testing.T) {
	for _, index := range []int32{-1, 0, 2147483647, -2147483648} {
		f := desktopListCollectionReadonlyIncrementNew(t)
		f.p.CastListItem = nil
		_, err := ReadLinkDesktopListItemCollectionItem(f.p, index)
		desktopListCollectionReadonlyIncrementException(t, err, "ArgumentOutOfRangeException")
		desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "item:a:"+strconv.FormatInt(int64(index), 10))
	}
}
func TestDesktopListCollectionReadonlyIncrementItemUsesFreshListFieldEachCall(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	first, second := &desktopListItemReadonlyIncrementItem{}, &desktopListItemReadonlyIncrementItem{}
	f.a.values, f.b.values = []any{first}, []any{second}
	got, err := ReadLinkDesktopListItemCollectionItem(f.p, 0)
	if err != nil || got != first {
		t.Fatal(got, err)
	}
	f.collection.list = f.b
	got, err = ReadLinkDesktopListItemCollectionItem(f.p, 0)
	if err != nil || got != second {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "item:a:0", "cast-item", "list:b", "item:b:0", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementFieldReadIsCapturedBeforeVirtualCall(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.a.values = []any{nil, nil}
	f.b.values = []any{nil}
	f.hook = func(stage string) error {
		if stage == "list:a" {
			f.collection.list = f.b
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemCollectionCount(f.p)
	if err != nil || got != 2 {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "count:a")
}
func TestDesktopListCollectionReadonlyIncrementEnumeratorRetainsOriginalObjectEvenEmpty(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.p.ArrayListCount = nil
	got, err := ReadLinkDesktopListItemCollectionEnumerator(f.p)
	if err != nil || got != f.a.enumerator {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "enum:a")
}
func TestDesktopListCollectionReadonlyIncrementEnumeratorFailureIsPreserved(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.failAt = "enum:a"
	if _, err := ReadLinkDesktopListItemCollectionEnumerator(f.p); err != f.fail {
		t.Fatal(err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "enum:a")
}
func TestDesktopListCollectionReadonlyIncrementNullCollectionOrListDoesNotDefault(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.p.Collection = nil
	_, err := ReadLinkDesktopListItemCollectionCount(f.p)
	desktopListCollectionReadonlyIncrementException(t, err, "NullReferenceException")
	f.p.Collection = f.collection
	f.collection.list = nil
	_, err = ReadLinkDesktopListItemCollectionCount(f.p)
	desktopListCollectionReadonlyIncrementException(t, err, "NullReferenceException")
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:null")
}
func TestDesktopListCollectionReadonlyIncrementMissingFieldBeforeAnyVirtualCall(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.p.ListItemsField = nil
	if _, err := ReadLinkDesktopListItemCollectionCount(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if len(f.events) != 0 {
		t.Fatal(f.events)
	}
}
func TestDesktopListCollectionReadonlyIncrementMissingVirtualCallsAfterFieldRead(t *testing.T) {
	for _, c := range []struct {
		clear func(*LinkDesktopListItemCollectionReadonlySteps)
		call  func(LinkDesktopListItemCollectionReadonlySteps) error
	}{
		{func(p *LinkDesktopListItemCollectionReadonlySteps) { p.ArrayListCount = nil }, func(p LinkDesktopListItemCollectionReadonlySteps) error {
			_, err := ReadLinkDesktopListItemCollectionCount(p)
			return err
		}},
		{func(p *LinkDesktopListItemCollectionReadonlySteps) { p.ArrayListItem = nil }, func(p LinkDesktopListItemCollectionReadonlySteps) error {
			_, err := ReadLinkDesktopListItemCollectionItem(p, 0)
			return err
		}},
		{func(p *LinkDesktopListItemCollectionReadonlySteps) { p.ArrayListEnumerator = nil }, func(p LinkDesktopListItemCollectionReadonlySteps) error {
			_, err := ReadLinkDesktopListItemCollectionEnumerator(p)
			return err
		}},
	} {
		f := desktopListCollectionReadonlyIncrementNew(t)
		c.clear(&f.p)
		if err := c.call(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err)
		}
		desktopListCollectionReadonlyIncrementTrace(t, f, "list:a")
	}
}
func TestDesktopListCollectionReadonlyIncrementMissingCastAfterSuccessfulIndex(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	f.a.values = []any{nil}
	f.p.CastListItem = nil
	if _, err := ReadLinkDesktopListItemCollectionItem(f.p, 0); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:a", "item:a:0")
}
func TestDesktopListCollectionReadonlyIncrementFieldItemAndCastFailuresKeepPrefix(t *testing.T) {
	want := []string{"list:a", "item:a:0", "cast-item"}
	for index, stage := range want {
		f := desktopListCollectionReadonlyIncrementNew(t)
		f.a.values = []any{nil}
		f.failAt = stage
		if _, err := ReadLinkDesktopListItemCollectionItem(f.p, 0); err != f.fail {
			t.Fatal(err)
		}
		desktopListCollectionReadonlyIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopListCollectionReadonlyIncrementBindingUsesPassedCollection(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := &desktopListItemReadonlyIncrementItem{}
	f.b.values = []any{item}
	other := &desktopListCollectionReadonlyIncrementCollection{list: f.b}
	p := LinkDesktopListItemCollectionStandardRenderSteps(LinkDesktopStandardListRenderSteps{}, f.p)
	count, err := p.Count(other)
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	got, err := p.Item(other, 0)
	if err != nil || got != item || f.p.Collection != f.collection {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:b", "count:b", "list:b", "item:b:0", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementBindingPreservesOtherCallbacks(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	calls := []string{}
	old := LinkDesktopStandardListRenderSteps{Control: "control", Writer: "writer",
		Items:                func(any) (any, error) { calls = append(calls, "items"); return nil, nil },
		ItemValue:            func(any) (legacy.Text, error) { calls = append(calls, "value"); return nil, nil },
		Page:                 func(any) (any, error) { calls = append(calls, "page"); return nil, nil },
		RenderItemAttributes: func(any, any) error { calls = append(calls, "attributes"); return nil },
		Count:                func(any) (int32, error) { calls = append(calls, "old-count"); return 0, nil },
	}
	p := LinkDesktopListItemCollectionStandardRenderSteps(old, f.p)
	if p.Control != old.Control || p.Writer != old.Writer {
		t.Fatal("identities changed")
	}
	_, _ = p.Items(p.Control)
	_, _ = p.ItemValue(nil)
	_, _ = p.Page(p.Control)
	_ = p.RenderItemAttributes(nil, nil)
	_, _ = old.Count(nil)
	if !reflect.DeepEqual(calls, []string{"items", "value", "page", "attributes", "old-count"}) {
		t.Fatal(calls)
	}
}
func TestDesktopListCollectionReadonlyIncrementEnumeratorFactoryForwardsCollection(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	other := &desktopListCollectionReadonlyIncrementCollection{list: f.b}
	got, err := LinkDesktopListItemCollectionEnumeratorReader(f.p)(other)
	if err != nil || got != f.b.enumerator {
		t.Fatal(got, err)
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "list:b", "enum:b")
}

func desktopListCollectionReadonlyIncrementRender(t *testing.T, f *desktopListCollectionReadonlyIncrementFixture, item *desktopListItemReadonlyIncrementFixture) (LinkDesktopStandardListRenderSteps, *legacy.Text) {
	t.Helper()
	p, output := desktopListItemReadonlyIncrementActualWriter(t, item)
	p.Items = func(any) (any, error) { return f.collection, f.step("items") }
	return LinkDesktopListItemCollectionStandardRenderSteps(p, f.p), output
}
func TestDesktopListCollectionReadonlyIncrementActualRenderTwoLiveItems(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := desktopListItemReadonlyIncrementNew(t)
	item.item.value = legacy.TextFromString("one")
	second := &desktopListItemReadonlyIncrementItem{enabled: true, text: legacy.TextFromString("label"), value: legacy.TextFromString("two")}
	f.a.values = []any{item.item, second}
	p, output := desktopListCollectionReadonlyIncrementRender(t, f, item)
	if err := RenderLinkDesktopListControlContents(p); err != nil || output.String() != "<option value=\"one\">one</option>\r\n<option value=\"two\">label</option>\r\n" {
		t.Fatal(err, output.String())
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "items", "list:a", "count:a", "list:a", "item:a:0", "cast-item", "list:a", "item:a:1", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementActualRenderCountCapturedButListFresh(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := desktopListItemReadonlyIncrementNew(t)
	item.item.value = legacy.TextFromString("new")
	f.a.values = []any{nil}
	f.b.values = []any{item.item}
	f.hook = func(stage string) error {
		if stage == "count:a" {
			f.collection.list = f.b
		}
		return nil
	}
	p, output := desktopListCollectionReadonlyIncrementRender(t, f, item)
	if err := RenderLinkDesktopListControlContents(p); err != nil || output.String() != "<option value=\"new\">new</option>\r\n" {
		t.Fatal(err, output.String())
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "items", "list:a", "count:a", "list:b", "item:b:0", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementActualRenderGrowthDoesNotRecount(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := desktopListItemReadonlyIncrementNew(t)
	item.item.value = legacy.TextFromString("one")
	f.a.values = []any{item.item}
	f.hook = func(stage string) error {
		if stage == "cast-item" {
			f.a.values = append(f.a.values, item.item)
		}
		return nil
	}
	p, output := desktopListCollectionReadonlyIncrementRender(t, f, item)
	if err := RenderLinkDesktopListControlContents(p); err != nil || output.String() != "<option value=\"one\">one</option>\r\n" || len(f.a.values) != 2 {
		t.Fatal(err, output.String())
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "items", "list:a", "count:a", "list:a", "item:a:0", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementActualRenderShrinkKeepsEarlierOutput(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := desktopListItemReadonlyIncrementNew(t)
	item.item.value = legacy.TextFromString("one")
	f.a.values = []any{item.item, item.item}
	f.hook = func(stage string) error {
		if stage == "cast-item" {
			f.a.values = f.a.values[:1]
		}
		return nil
	}
	p, output := desktopListCollectionReadonlyIncrementRender(t, f, item)
	err := RenderLinkDesktopListControlContents(p)
	desktopListCollectionReadonlyIncrementException(t, err, "ArgumentOutOfRangeException")
	if output.String() != "<option value=\"one\">one</option>\r\n" {
		t.Fatal(output.String())
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "items", "list:a", "count:a", "list:a", "item:a:0", "cast-item", "list:a", "item:a:1")
}
func TestDesktopListCollectionReadonlyIncrementActualRenderNullItemFailsBeforeBegin(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := desktopListItemReadonlyIncrementNew(t)
	f.a.values = []any{nil}
	p, output := desktopListCollectionReadonlyIncrementRender(t, f, item)
	err := RenderLinkDesktopListControlContents(p)
	desktopListCollectionReadonlyIncrementException(t, err, "NullReferenceException")
	if len(*output) != 0 {
		t.Fatal(output.String())
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "items", "list:a", "count:a", "list:a", "item:a:0", "cast-item")
}
func TestDesktopListCollectionReadonlyIncrementActualRenderWrongItemFailsAtCast(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := desktopListItemReadonlyIncrementNew(t)
	f.a.values = []any{legacy.TextFromString("wrong")}
	p, output := desktopListCollectionReadonlyIncrementRender(t, f, item)
	err := RenderLinkDesktopListControlContents(p)
	desktopListCollectionReadonlyIncrementException(t, err, "InvalidCastException")
	if len(*output) != 0 || len(item.events) != 0 {
		t.Fatal(output.String(), item.events)
	}
}
func TestDesktopListCollectionReadonlyIncrementActualRenderDisabledItemStillAdvancesIndex(t *testing.T) {
	f := desktopListCollectionReadonlyIncrementNew(t)
	item := desktopListItemReadonlyIncrementNew(t)
	item.item.value = legacy.TextFromString("visible")
	f.a.values = []any{&desktopListItemReadonlyIncrementItem{enabled: false}, item.item}
	p, output := desktopListCollectionReadonlyIncrementRender(t, f, item)
	if err := RenderLinkDesktopListControlContents(p); err != nil || output.String() != "<option value=\"visible\">visible</option>\r\n" {
		t.Fatal(err, output.String())
	}
	desktopListCollectionReadonlyIncrementTrace(t, f, "items", "list:a", "count:a", "list:a", "item:a:0", "cast-item", "list:a", "item:a:1", "cast-item")
}
