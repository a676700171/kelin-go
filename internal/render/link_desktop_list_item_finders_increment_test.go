package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopListFinderItemFixture struct {
	text, value legacy.Text
	enabled     bool
}
type linkDesktopListFinderListFixture struct {
	items   []any
	version int
}
type linkDesktopListFinderCollectionFixture struct {
	list *linkDesktopListFinderListFixture
}
type linkDesktopListFinderEnumeratorFixture struct {
	list              *linkDesktopListFinderListFixture
	version, position int
}
type linkDesktopListFinderFixture struct {
	collection                                                                 *linkDesktopListFinderCollectionFixture
	item                                                                       *linkDesktopListFinderItemFixture
	trace                                                                      []string
	failAt                                                                     string
	failure, nullItem, nullString, castFailure, versionFailure, disposeFailure error
	disposable                                                                 bool
	disposes                                                                   int
	lastEnumerator                                                             *linkDesktopListFinderEnumeratorFixture
}

func (f *linkDesktopListFinderFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func linkDesktopNewListFinderFixture(t *testing.T) (*linkDesktopListFinderFixture, LinkDesktopListItemFinderSteps) {
	t.Helper()
	item := &linkDesktopListFinderItemFixture{text: legacy.Text{'T'}, value: legacy.Text{'V'}, enabled: true}
	f := &linkDesktopListFinderFixture{
		collection: &linkDesktopListFinderCollectionFixture{&linkDesktopListFinderListFixture{items: []any{item}}},
		item:       item, disposable: true,
		failure: errors.New("finder body failure"), nullItem: errors.New("managed null item"), nullString: errors.New("managed null String receiver"),
		castFailure: errors.New("managed cast failure"), versionFailure: errors.New("enumerator version failure"), disposeFailure: errors.New("dispose failure"),
	}
	typedItem := func(value any) (*linkDesktopListFinderItemFixture, error) {
		item, ok := value.(*linkDesktopListFinderItemFixture)
		if !ok || item == nil {
			return nil, f.nullItem
		}
		return item, nil
	}
	p := LinkDesktopListItemFinderSteps{
		Collection: f.collection,
		ReadList: func(value any) (any, error) {
			if err := f.hit("list.read"); err != nil {
				return nil, err
			}
			collection, ok := value.(*linkDesktopListFinderCollectionFixture)
			if !ok || collection == nil {
				return nil, f.failure
			}
			return collection.list, nil
		},
		GetEnumerator: func(value any) (any, error) {
			if err := f.hit("enumerator"); err != nil {
				return nil, err
			}
			list := value.(*linkDesktopListFinderListFixture)
			f.lastEnumerator = &linkDesktopListFinderEnumeratorFixture{list: list, version: list.version, position: -1}
			return f.lastEnumerator, nil
		},
		MoveNext: func(value any) (bool, error) {
			if err := f.hit("move"); err != nil {
				return false, err
			}
			if value == nil {
				return false, f.failure
			}
			enumerator := value.(*linkDesktopListFinderEnumeratorFixture)
			if enumerator.version != enumerator.list.version {
				return false, f.versionFailure
			}
			enumerator.position++
			return enumerator.position < len(enumerator.list.items), nil
		},
		Current: func(value any) (any, error) {
			if err := f.hit("current"); err != nil {
				return nil, err
			}
			enumerator := value.(*linkDesktopListFinderEnumeratorFixture)
			return enumerator.list.items[enumerator.position], nil
		},
		CastItem: func(value any) (any, error) {
			if err := f.hit("cast"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*linkDesktopListFinderItemFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		ItemText: func(value any) (legacy.Text, error) {
			item, err := typedItem(value)
			if err != nil {
				return nil, err
			}
			return item.text, f.hit("text")
		},
		ItemValue: func(value any) (legacy.Text, error) {
			item, err := typedItem(value)
			if err != nil {
				return nil, err
			}
			return item.value, f.hit("value")
		},
		ItemEnabled: func(value any) (bool, error) {
			item, err := typedItem(value)
			if err != nil {
				return false, err
			}
			return item.enabled, f.hit("enabled")
		},
		CheckItemReceiver: func(value any) error {
			if err := f.hit("item.receiver"); err != nil {
				return err
			}
			_, err := typedItem(value)
			return err
		},
		StringEquals: func(receiver, argument legacy.Text) (bool, error) {
			if err := f.hit("equals"); err != nil {
				return false, err
			}
			if receiver == nil {
				return false, f.nullString
			}
			if argument == nil || len(receiver) != len(argument) {
				return false, nil
			}
			for index, unit := range receiver {
				if unit != argument[index] {
					return false, nil
				}
			}
			return true, nil
		},
		AsDisposable: func(value any) (any, error) {
			if err := f.hit("disposable"); err != nil {
				return nil, err
			}
			if value == nil || !f.disposable {
				return nil, nil
			}
			return value, nil
		},
		Dispose: func(value any) error {
			if value != f.lastEnumerator {
				t.Fatal("wrong captured enumerator disposed")
			}
			f.disposes++
			return f.hit("dispose")
		},
		ListItem: func(value any, index int32) (any, error) {
			if err := f.hit("list.item"); err != nil {
				return nil, err
			}
			list := value.(*linkDesktopListFinderListFixture)
			if index < 0 || index >= int32(len(list.items)) {
				return nil, f.failure
			}
			return list.items[index], nil
		},
	}
	return f, p
}

func linkDesktopAssertListFinderTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopListFinderValueMatchHasOriginalFinallyOrder(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, false); err != nil || index != 0 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"list.read", "enumerator", "move", "current", "cast", "value", "equals", "enabled", "disposable", "dispose"})
}

func TestLinkDesktopListFinderTextUsesTextNotValue(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.ItemValue = nil
	if index, err := FindLinkDesktopListItemTextInternal(p, f.item.text, true); err != nil || index != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"list.read", "enumerator", "move", "current", "cast", "text", "equals", "disposable", "dispose"})
}

func TestLinkDesktopListFinderCompareBeforeEnabledAndSkipMismatches(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.ItemEnabled = func(any) (bool, error) { t.Fatal("Enabled entered for mismatch"); return false, f.failure }
	if index, err := FindLinkDesktopListItemValueInternal(p, legacy.Text{'X'}, false); err != nil || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"list.read", "enumerator", "move", "current", "cast", "value", "equals", "move", "disposable", "dispose"})
}

func TestLinkDesktopListFinderIncludeDisabledBypassesEnabledGetter(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.item.enabled = false
	p.ItemEnabled = nil
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err != nil || index != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderDisabledMatchesStillIncrementOriginalIndex(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.item.enabled = false
	mismatch := &linkDesktopListFinderItemFixture{value: legacy.Text{'X'}, enabled: true}
	last := &linkDesktopListFinderItemFixture{value: f.item.value, enabled: true}
	f.collection.list.items = []any{f.item, mismatch, last}
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, false); err != nil || index != 2 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderEmptyEnumerationStillRunsFinally(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.collection.list.items = nil
	p.Current, p.CastItem, p.ItemValue, p.StringEquals = nil, nil, nil, nil
	if index, err := FindLinkDesktopListItemValueInternal(p, nil, false); err != nil || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"list.read", "enumerator", "move", "disposable", "dispose"})
}

func TestLinkDesktopListFinderReadListAndEnumeratorFailuresAreOutsideFinally(t *testing.T) {
	for _, stage := range []string{"list.read", "enumerator"} {
		f, p := linkDesktopNewListFinderFixture(t)
		f.failAt = stage
		if index, err := FindLinkDesktopListItemValueInternal(p, nil, false); err != f.failure || index != -1 || f.disposes != 0 {
			t.Fatalf("stage=%s index=%d error=%v", stage, index, err)
		}
		if f.trace[len(f.trace)-1] != stage {
			t.Fatal("finally entered before try")
		}
	}
}

func TestLinkDesktopListFinderProtectedFailuresEachRunFinally(t *testing.T) {
	for _, stage := range []string{"move", "current", "cast", "value", "equals", "enabled"} {
		f, p := linkDesktopNewListFinderFixture(t)
		f.failAt = stage
		if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, false); err != f.failure || index != -1 || f.disposes != 1 {
			t.Fatalf("stage=%s index=%d error=%v", stage, index, err)
		}
		if f.trace[len(f.trace)-1] != "dispose" {
			t.Fatal("protected error skipped finally")
		}
	}
}

func TestLinkDesktopListFinderWrongCurrentTypeThrowsRatherThanSkips(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.collection.list.items = []any{int32(1), f.item}
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err != f.castFailure || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"list.read", "enumerator", "move", "current", "cast", "disposable", "dispose"})
}

func TestLinkDesktopListFinderNullCurrentPassesCastThenFailsGetter(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.collection.list.items = []any{nil, f.item}
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err != f.nullItem || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderNullStringReceiverUsesInstanceEqualsFailure(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.item.value = nil
	if index, err := FindLinkDesktopListItemValueInternal(p, nil, true); err != f.nullString || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderNullArgumentIsNotEmptyString(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.item.value = legacy.Text{}
	if index, err := FindLinkDesktopListItemValueInternal(p, nil, true); err != nil || index != -1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	if index, err := FindLinkDesktopListItemValueInternal(p, legacy.Text{}, true); err != nil || index != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderEqualsPreservesExactUTF16WithoutCaseOrEncodingChanges(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.item.value = legacy.Text{0xD800, 0, 'A'}
	if index, err := FindLinkDesktopListItemValueInternal(p, legacy.Text{0xD800, 0, 'a'}, true); err != nil || index != -1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	if index, err := FindLinkDesktopListItemValueInternal(p, legacy.Text{0xD800, 0, 'A'}, true); err != nil || index != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderNonDisposableEnumeratorIsNotDisposed(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.disposable, p.Dispose = false, nil
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err != nil || index != 0 || f.disposes != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	if f.trace[len(f.trace)-1] != "disposable" {
		t.Fatal("finally skipped isinst")
	}
}

func TestLinkDesktopListFinderCapturedDisposableObjectIsForwardedExactly(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	exact := new(int)
	p.AsDisposable = func(enumerator any) (any, error) {
		if enumerator != f.lastEnumerator {
			t.Fatal("isinst used another enumerator")
		}
		return exact, f.hit("disposable")
	}
	p.Dispose = func(value any) error {
		if value != exact {
			t.Fatal("IDisposable identity replaced")
		}
		return f.hit("dispose")
	}
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err != nil || index != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderFinallyDisposeFailureReplacesMatch(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.Dispose = func(any) error { f.disposes++; return f.disposeFailure }
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err != f.disposeFailure || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderFinallyFailureReplacesBodyErrorWithoutJoining(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.failAt = "equals"
	p.Dispose = func(any) error { return f.disposeFailure }
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err != f.disposeFailure || index != -1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	if errors.Is(f.disposeFailure, f.failure) {
		t.Fatal("fixture exceptions were merged")
	}
}

func TestLinkDesktopListFinderFinallyIsInstErrorReplacesBodyFailure(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.failAt = "value"
	p.AsDisposable = func(any) (any, error) { return nil, f.disposeFailure }
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, false); err != f.disposeFailure || index != -1 || f.disposes != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderVersionErrorIsNotHiddenBySnapshotIteration(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.item.value = legacy.Text{'X'}
	getter := p.ItemValue
	p.ItemValue = func(item any) (legacy.Text, error) {
		value, err := getter(item)
		f.collection.list.version++
		return value, err
	}
	if index, err := FindLinkDesktopListItemValueInternal(p, legacy.Text{'Y'}, true); err != f.versionFailure || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderNullEnumeratorFirstMoveStillEntersFinally(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.GetEnumerator = func(any) (any, error) { return nil, f.hit("enumerator") }
	if index, err := FindLinkDesktopListItemValueInternal(p, nil, true); err != f.failure || index != -1 || f.disposes != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"list.read", "enumerator", "move", "disposable"})
}

func TestLinkDesktopListFinderUnresolvedProtectedProviderDoesNotBecomeSuccess(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.StringEquals = nil
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err == nil || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	p.AsDisposable = nil
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err == nil || index != -1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderPublicTextIncludesDisabledAndFetchesAfterFinally(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	f.item.enabled = false
	p.ItemEnabled = nil
	p = LinkDesktopListItemFinderBodyBindings(p)
	if value, err := FindLinkDesktopListItemByText(p, f.item.text); err != nil || value != f.item || f.disposes != 1 {
		t.Fatalf("value=%v error=%v", value, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"list.read", "enumerator", "move", "current", "cast", "text", "equals", "disposable", "dispose", "list.read", "list.item", "cast"})
}

func TestLinkDesktopListFinderPublicUsesFreshListChangedInFinally(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	replacement := &linkDesktopListFinderItemFixture{}
	p.Dispose = func(any) error {
		f.collection.list = &linkDesktopListFinderListFixture{items: []any{replacement}}
		return f.hit("dispose")
	}
	p = LinkDesktopListItemFinderBodyBindings(p)
	if value, err := FindLinkDesktopListItemByValue(p, f.item.value); err != nil || value != replacement {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListFinderPublicOnlyMinusOneIsNullWithoutListAccess(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.ValueInternal = func(owner any, key legacy.Text, includeDisabled bool) (int32, error) {
		if owner != f.collection || !includeDisabled {
			t.Fatal("public finder host arguments changed")
		}
		return -1, nil
	}
	p.ReadList = nil
	if value, err := FindLinkDesktopListItemByValue(p, nil); err != nil || value != nil {
		t.Fatalf("value=%v error=%v", value, err)
	}
	p.ReadList = func(any) (any, error) { return f.collection.list, f.hit("list.read") }
	p.ValueInternal = func(any, legacy.Text, bool) (int32, error) { return -2, nil }
	if value, err := FindLinkDesktopListItemByValue(p, nil); err != f.failure || value != nil {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListFinderPublicReturnedCellCastKeepsNullAndWrongType(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.ValueInternal = func(any, legacy.Text, bool) (int32, error) { return 0, nil }
	f.collection.list.items = []any{nil}
	if value, err := FindLinkDesktopListItemByValue(p, nil); value != nil || err != nil {
		t.Fatalf("value=%v error=%v", value, err)
	}
	f.collection.list.items = []any{int32(7)}
	if value, err := FindLinkDesktopListItemByValue(p, nil); value != nil || err != f.castFailure {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListFinderPublicDoesNotFetchOnFinallyFailure(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.Dispose = func(any) error { return f.disposeFailure }
	p.ListItem = func(any, int32) (any, error) {
		t.Fatal("public cell fetched despite finder finally error")
		return nil, nil
	}
	p = LinkDesktopListItemFinderBodyBindings(p)
	if value, err := FindLinkDesktopListItemByValue(p, f.item.value); value != nil || err != f.disposeFailure {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListFinderBodyBindingKeepsActualCollectionAndProvidedHost(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	actual := &linkDesktopListFinderCollectionFixture{&linkDesktopListFinderListFixture{items: []any{f.item}}}
	p.Collection = "template"
	p = LinkDesktopListItemFinderBodyBindings(p)
	if index, err := p.ValueInternal(actual, f.item.value, false); err != nil || index != 0 || p.Collection != "template" {
		t.Fatalf("index=%d error=%v", index, err)
	}
	p.ValueInternal = func(any, legacy.Text, bool) (int32, error) { return 41, f.failure }
	p = LinkDesktopListItemFinderBodyBindings(p)
	if index, err := p.ValueInternal(actual, nil, false); err != f.failure || index != 41 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderItemBindingChecksReceiverBeforeRawGetter(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.ItemText, p.ItemValue, p.ItemEnabled = nil, nil, nil
	raw := LinkDesktopListItemReadonlySteps{
		ValueField: func(owner any) (legacy.Text, error) {
			if owner != f.item {
				t.Fatal("wrong raw item owner")
			}
			return f.item.value, f.hit("value.field")
		},
		TextField: func(owner any) (legacy.Text, error) {
			if owner != f.item {
				t.Fatal("wrong raw item owner")
			}
			return f.item.text, f.hit("text.field")
		},
		EnabledField: func(owner any) (bool, error) { return f.item.enabled, f.hit("enabled.field") },
	}
	p = LinkDesktopListItemFinderItemBindings(p, raw)
	if value, err := p.ItemValue(nil); err != f.nullItem || value != nil {
		t.Fatalf("value=%v error=%v", value, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"item.receiver"})
	f.trace = nil
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, false); err != nil || index != 0 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	linkDesktopAssertListFinderTrace(t, f.trace, []string{"list.read", "enumerator", "move", "current", "cast", "item.receiver", "value.field", "value.field", "equals", "item.receiver", "enabled.field", "disposable", "dispose"})
}

func TestLinkDesktopListFinderItemBindingMissingCallvirtReceiverStaysPending(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	p.ItemValue, p.CheckItemReceiver = nil, nil
	raw := LinkDesktopListItemReadonlySteps{ValueField: func(any) (legacy.Text, error) { t.Fatal("raw getter entered without receiver check"); return nil, nil }}
	p = LinkDesktopListItemFinderItemBindings(p, raw)
	if index, err := FindLinkDesktopListItemValueInternal(p, f.item.value, true); err == nil || index != -1 || f.disposes != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderCollectionBindingComposesExistingRawHosts(t *testing.T) {
	f, p := linkDesktopNewListFinderFixture(t)
	raw := LinkDesktopListItemCollectionReadonlySteps{ListItemsField: p.ReadList, ArrayListEnumerator: p.GetEnumerator, ArrayListItem: p.ListItem, CastListItem: p.CastItem}
	p.ReadList, p.GetEnumerator, p.ListItem, p.CastItem = nil, nil, nil, nil
	p = LinkDesktopListItemFinderCollectionBindings(p, raw)
	p = LinkDesktopListItemFinderBodyBindings(p)
	if value, err := FindLinkDesktopListItemByValue(p, f.item.value); err != nil || value != f.item {
		t.Fatalf("value=%v error=%v", value, err)
	}
	p.ReadList = func(any) (any, error) { return nil, f.failure }
	p = LinkDesktopListItemFinderCollectionBindings(p, LinkDesktopListItemCollectionReadonlySteps{})
	if index, err := FindLinkDesktopListItemValueInternal(p, nil, true); err != f.failure || index != -1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
}

func TestLinkDesktopListFinderDropDownBridgeSelectsEnabledDuplicateInOriginalPostFlow(t *testing.T) {
	f, finder := linkDesktopNewListFinderFixture(t)
	f.item.enabled = false
	enabled := &linkDesktopListFinderItemFixture{value: f.item.value, enabled: true}
	f.collection.list.items = []any{f.item, enabled}
	control := new(int)
	key, posted := legacy.Text{'k'}, f.item.value
	selected := int32(-1)
	p := LinkDesktopDropDownPostDataSteps{
		Control:         control,
		GetValues:       func(any, legacy.Text) (any, error) { return []legacy.Text{posted}, f.hit("post.values") },
		EnsureDataBound: func(any) error { return f.hit("post.bound") },
		StringArrayItem: func(array any, index int32) (legacy.Text, error) {
			return array.([]legacy.Text)[index], f.hit("post.first")
		},
		ValidateEvent: func(owner any, gotKey, value legacy.Text) error {
			if owner != control || !reflect.DeepEqual(gotKey, key) || !reflect.DeepEqual(value, posted) {
				t.Fatal("original event arguments changed")
			}
			return f.hit("post.validate")
		},
		Items: func(owner any) (any, error) {
			if owner != control {
				t.Fatal("wrong control owner")
			}
			return f.collection, f.hit("post.items")
		},
		SelectedIndex: func(any) (int32, error) { return -1, f.hit("post.selected") },
		SetPostDataSelection: func(owner any, index int32) error {
			if owner != control {
				t.Fatal("wrong selection owner")
			}
			selected = index
			return f.hit("post.set")
		},
	}
	p = LinkDesktopDropDownPostDataFinderBindings(p, finder)
	if changed, err := LoadLinkDesktopDropDownPostData(p, key, new(int)); err != nil || !changed || selected != 1 {
		t.Fatalf("changed=%v selected=%d error=%v", changed, selected, err)
	}
	wantPrefix := []string{"post.values", "post.bound", "post.first", "post.validate", "post.items", "post.first", "list.read", "enumerator"}
	linkDesktopAssertListFinderTrace(t, f.trace[:len(wantPrefix)], wantPrefix)
	if f.trace[len(f.trace)-1] != "post.set" || f.disposes != 1 {
		t.Fatal("original finder/selection tail changed")
	}
}

func TestLinkDesktopListFinderDropDownBridgePreservesProvidedExactFinder(t *testing.T) {
	f, _ := linkDesktopNewListFinderFixture(t)
	calls := 0
	p := LinkDesktopDropDownPostDataSteps{FindByValueInternal: func(collection any, value legacy.Text, includeDisabled bool) (int32, error) {
		calls++
		return 29, f.failure
	}}
	p = LinkDesktopDropDownPostDataFinderBindings(p, LinkDesktopListItemFinderSteps{})
	if index, err := p.FindByValueInternal(f.collection, nil, false); err != f.failure || index != 29 || calls != 1 {
		t.Fatalf("index=%d calls=%d error=%v", index, calls, err)
	}
}
