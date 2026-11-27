package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic raw fields/constructors only, not a CLR StateBag/Dictionary oracle.
type desktopListItemReadonlyIncrementBag struct{ ignoreCase bool }
type desktopListItemReadonlyIncrementAttributes struct {
	bag   any
	count int32
}
type desktopListItemReadonlyIncrementItem struct {
	enabled, selected bool
	text, value       legacy.Text
	attributes        any
}
type desktopListItemReadonlyIncrementFixture struct {
	p            LinkDesktopListItemReadonlySteps
	item         *desktopListItemReadonlyIncrementItem
	events       []string
	hook         func(string) error
	fail         error
	failAt       string
	bag, created any
}

func desktopListItemReadonlyIncrementText(s string) legacy.Text { return legacy.TextFromString(s) }
func (f *desktopListItemReadonlyIncrementFixture) step(stage string) error {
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
func desktopListItemReadonlyIncrementTrace(t *testing.T, f *desktopListItemReadonlyIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func desktopListItemReadonlyIncrementResult(t *testing.T, got legacy.Text, err error, want string) {
	t.Helper()
	if err != nil || got == nil || got.String() != want {
		t.Fatal(got, err, "want", want)
	}
}
func desktopListItemReadonlyIncrementException(t *testing.T, err error, kind string) {
	t.Helper()
	var exception *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &exception) || exception.Kind != kind {
		t.Fatal(err, "want", kind)
	}
}
func desktopListItemReadonlyIncrementNew(t *testing.T) *desktopListItemReadonlyIncrementFixture {
	t.Helper()
	f := &desktopListItemReadonlyIncrementFixture{
		item: &desktopListItemReadonlyIncrementItem{enabled: true}, fail: errors.New("synthetic ListItem failure"),
	}
	field := func(item any) (*desktopListItemReadonlyIncrementItem, error) {
		if item == nil {
			return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		return item.(*desktopListItemReadonlyIncrementItem), nil
	}
	f.p = LinkDesktopListItemReadonlySteps{
		Item: f.item,
		EnabledField: func(item any) (bool, error) {
			object, err := field(item)
			if err != nil {
				return false, err
			}
			value := object.enabled
			return value, f.step("enabled")
		},
		SelectedField: func(item any) (bool, error) {
			object, err := field(item)
			if err != nil {
				return false, err
			}
			value := object.selected
			return value, f.step("selected")
		},
		TextField: func(item any) (legacy.Text, error) {
			object, err := field(item)
			if err != nil {
				return nil, err
			}
			value := object.text
			return value, f.step("text")
		},
		ValueField: func(item any) (legacy.Text, error) {
			object, err := field(item)
			if err != nil {
				return nil, err
			}
			value := object.value
			return value, f.step("value")
		},
		AttributesField: func(item any) (any, error) {
			object, err := field(item)
			if err != nil {
				return nil, err
			}
			value := object.attributes
			return value, f.step("attributes")
		},
		StoreAttributes: func(item, attributes any) error {
			object, err := field(item)
			if err != nil {
				return err
			}
			object.attributes = attributes
			return f.step("store-attributes")
		},
		NewStateBag: func(ignoreCase bool) (any, error) {
			if !ignoreCase {
				t.Fatal("StateBag constructor must receive true")
			}
			if err := f.step("new-bag:true"); err != nil {
				return nil, err
			}
			f.bag = &desktopListItemReadonlyIncrementBag{ignoreCase: ignoreCase}
			return f.bag, nil
		},
		NewAttributeCollection: func(bag any) (any, error) {
			if bag != f.bag {
				t.Fatal("bag identity", bag)
			}
			if err := f.step("new-attributes"); err != nil {
				return nil, err
			}
			f.created = &desktopListItemReadonlyIncrementAttributes{bag: bag}
			return f.created, nil
		},
		AttributeCount: func(attributes any) (int32, error) {
			if err := f.step("attribute-count"); err != nil {
				return 0, err
			}
			if attributes == nil {
				return 0, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			return attributes.(*desktopListItemReadonlyIncrementAttributes).count, nil
		},
	}
	return f
}

func TestDesktopListItemReadonlyIncrementEnabledRawFieldOnce(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.enabled = false
	f.hook = func(stage string) error {
		if stage == "enabled" {
			f.item.enabled = true
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemEnabled(f.p)
	if err != nil || got {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "enabled")
}
func TestDesktopListItemReadonlyIncrementSelectedRawFieldOnce(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.selected = true
	f.hook = func(stage string) error {
		if stage == "selected" {
			f.item.selected = false
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemSelected(f.p)
	if err != nil || !got {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "selected")
}
func TestDesktopListItemReadonlyIncrementRawBooleanMissingOrFailureNotDefault(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.failAt = "enabled"
	if _, err := ReadLinkDesktopListItemEnabled(f.p); err != f.fail {
		t.Fatal(err)
	}
	f.p.EnabledField = nil
	if _, err := ReadLinkDesktopListItemEnabled(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	f.p.SelectedField = nil
	if _, err := ReadLinkDesktopListItemSelected(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopListItemReadonlyIncrementNullOwnerFailsThroughFieldHost(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.p.Item = nil
	_, err := ReadLinkDesktopListItemText(f.p)
	desktopListItemReadonlyIncrementException(t, err, "NullReferenceException")
	if len(f.events) != 0 {
		t.Fatal(f.events)
	}
}
func TestDesktopListItemReadonlyIncrementBooleanDispatcherExactProperties(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.selected = true
	for _, property := range []string{"Enabled", "Selected"} {
		got, err := ReadLinkDesktopListItemBoolean(f.p, property)
		if err != nil || !got {
			t.Fatal(property, got, err)
		}
	}
	got, err := ReadLinkDesktopListItemBoolean(f.p, "HasAttributes")
	if err != nil || got {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "enabled", "selected", "attributes")
}
func TestDesktopListItemReadonlyIncrementUnknownBooleanDoesNotReadItem(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	if _, err := ReadLinkDesktopListItemBoolean(f.p, "enabled"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if len(f.events) != 0 {
		t.Fatal(f.events)
	}
}

func TestDesktopListItemReadonlyIncrementTextPrefersNonNullText(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text = desktopListItemReadonlyIncrementText("label")
	f.p.ValueField = nil
	got, err := ReadLinkDesktopListItemText(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "label")
	desktopListItemReadonlyIncrementTrace(t, f, "text", "text")
}
func TestDesktopListItemReadonlyIncrementValuePrefersNonNullValue(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.value = desktopListItemReadonlyIncrementText("value")
	f.p.TextField = nil
	got, err := ReadLinkDesktopListItemValue(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "value")
	desktopListItemReadonlyIncrementTrace(t, f, "value", "value")
}
func TestDesktopListItemReadonlyIncrementEmptyTextDoesNotFallBack(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text, f.item.value = legacy.Text{}, desktopListItemReadonlyIncrementText("value")
	f.p.ValueField = nil
	got, err := ReadLinkDesktopListItemText(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "")
	desktopListItemReadonlyIncrementTrace(t, f, "text", "text")
}
func TestDesktopListItemReadonlyIncrementEmptyValueDoesNotFallBack(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.value, f.item.text = legacy.Text{}, desktopListItemReadonlyIncrementText("label")
	f.p.TextField = nil
	got, err := ReadLinkDesktopListItemValue(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "")
	desktopListItemReadonlyIncrementTrace(t, f, "value", "value")
}
func TestDesktopListItemReadonlyIncrementTextNullFallsBackToValueTwice(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.value = desktopListItemReadonlyIncrementText("fallback")
	got, err := ReadLinkDesktopListItemText(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "fallback")
	desktopListItemReadonlyIncrementTrace(t, f, "text", "value", "value")
}
func TestDesktopListItemReadonlyIncrementValueNullFallsBackToTextTwice(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text = desktopListItemReadonlyIncrementText("fallback")
	got, err := ReadLinkDesktopListItemValue(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "fallback")
	desktopListItemReadonlyIncrementTrace(t, f, "value", "text", "text")
}
func TestDesktopListItemReadonlyIncrementBothNullReturnNonNullEmpty(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	got, err := ReadLinkDesktopListItemText(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "")
	desktopListItemReadonlyIncrementTrace(t, f, "text", "value")
	f.events = nil
	got, err = ReadLinkDesktopListItemValue(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "")
	desktopListItemReadonlyIncrementTrace(t, f, "value", "text")
}
func TestDesktopListItemReadonlyIncrementTextPrimaryRereadMayReturnNull(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text, f.item.value = desktopListItemReadonlyIncrementText("first"), desktopListItemReadonlyIncrementText("unused")
	f.hook = func(stage string) error {
		if stage == "text" {
			f.item.text = nil
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemText(f.p)
	if err != nil || got != nil {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "text", "text")
}
func TestDesktopListItemReadonlyIncrementValuePrimaryRereadMayReturnNull(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.value, f.item.text = desktopListItemReadonlyIncrementText("first"), desktopListItemReadonlyIncrementText("unused")
	f.hook = func(stage string) error {
		if stage == "value" {
			f.item.value = nil
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemValue(f.p)
	if err != nil || got != nil {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "value", "value")
}
func TestDesktopListItemReadonlyIncrementSecondaryRereadReturnsFreshField(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.value = desktopListItemReadonlyIncrementText("old")
	f.hook = func(stage string) error {
		if stage == "value" {
			f.item.value = desktopListItemReadonlyIncrementText("fresh")
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemText(f.p)
	desktopListItemReadonlyIncrementResult(t, got, err, "fresh")
	desktopListItemReadonlyIncrementTrace(t, f, "text", "value", "value")
}
func TestDesktopListItemReadonlyIncrementSelectedSecondaryCanBecomeNull(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text = desktopListItemReadonlyIncrementText("first")
	f.hook = func(stage string) error {
		if stage == "text" {
			f.item.text = nil
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemValue(f.p)
	if err != nil || got != nil {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "value", "text", "text")
}
func TestDesktopListItemReadonlyIncrementTextReturnRetainsRawUtf16View(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text = legacy.Text{0xD800, 0, 'x', 0xDC00}
	got, err := ReadLinkDesktopListItemText(f.p)
	if err != nil || !reflect.DeepEqual(got, f.item.text) || &got[0] != &f.item.text[0] {
		t.Fatal(got, err)
	}
}
func TestDesktopListItemReadonlyIncrementTextFieldFailureStopsBeforeFallback(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.failAt = "text"
	if _, err := ReadLinkDesktopListItemText(f.p); err != f.fail {
		t.Fatal(err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "text")
}
func TestDesktopListItemReadonlyIncrementSecondSelectedFieldFailureIsNotIgnored(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.value = desktopListItemReadonlyIncrementText("value")
	reads := 0
	f.hook = func(stage string) error {
		if stage == "value" {
			reads++
			if reads == 2 {
				return f.fail
			}
		}
		return nil
	}
	if _, err := ReadLinkDesktopListItemValue(f.p); err != f.fail {
		t.Fatal(err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "value", "value")
}
func TestDesktopListItemReadonlyIncrementTextMissingFallbackIsLazy(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.p.ValueField = nil
	if _, err := ReadLinkDesktopListItemText(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "text")
}

func TestDesktopListItemReadonlyIncrementHasAttributesNullDoesNotConstruct(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.p.NewStateBag, f.p.NewAttributeCollection, f.p.AttributeCount = nil, nil, nil
	got, err := ReadLinkDesktopListItemHasAttributes(f.p)
	if err != nil || got {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "attributes")
}
func TestDesktopListItemReadonlyIncrementHasAttributesSignedCountGreaterThanZero(t *testing.T) {
	for _, count := range []int32{-1, 0, 1, 7} {
		f := desktopListItemReadonlyIncrementNew(t)
		f.item.attributes = &desktopListItemReadonlyIncrementAttributes{count: count}
		got, err := ReadLinkDesktopListItemHasAttributes(f.p)
		if err != nil || got != (count > 0) {
			t.Fatal(count, got, err)
		}
		desktopListItemReadonlyIncrementTrace(t, f, "attributes", "attributes", "attribute-count")
	}
}
func TestDesktopListItemReadonlyIncrementHasAttributesFreshCollectionForCount(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.attributes = &desktopListItemReadonlyIncrementAttributes{count: 0}
	f.hook = func(stage string) error {
		if stage == "attributes" {
			f.item.attributes = &desktopListItemReadonlyIncrementAttributes{count: 2}
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemHasAttributes(f.p)
	if err != nil || !got {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "attributes", "attributes", "attribute-count")
}
func TestDesktopListItemReadonlyIncrementHasAttributesFieldBecomesNullThenCountThrows(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.attributes = &desktopListItemReadonlyIncrementAttributes{count: 1}
	f.hook = func(stage string) error {
		if stage == "attributes" {
			f.item.attributes = nil
		}
		return nil
	}
	_, err := ReadLinkDesktopListItemHasAttributes(f.p)
	desktopListItemReadonlyIncrementException(t, err, "NullReferenceException")
	desktopListItemReadonlyIncrementTrace(t, f, "attributes", "attributes", "attribute-count")
}
func TestDesktopListItemReadonlyIncrementHasAttributesMissingCountAfterFreshField(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.attributes = &desktopListItemReadonlyIncrementAttributes{}
	f.p.AttributeCount = nil
	if _, err := ReadLinkDesktopListItemHasAttributes(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "attributes", "attributes")
}
func TestDesktopListItemReadonlyIncrementAttributesConstructorOrderAndBagIdentity(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	got, err := ReadLinkDesktopListItemAttributes(f.p)
	if err != nil || got != f.created || f.item.attributes != f.created || !f.bag.(*desktopListItemReadonlyIncrementBag).ignoreCase {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "attributes", "new-bag:true", "new-attributes", "store-attributes", "attributes")
}
func TestDesktopListItemReadonlyIncrementAttributesExistingFieldStillFreshRead(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	attributes := &desktopListItemReadonlyIncrementAttributes{}
	f.item.attributes = attributes
	f.p.NewStateBag, f.p.NewAttributeCollection, f.p.StoreAttributes = nil, nil, nil
	got, err := ReadLinkDesktopListItemAttributes(f.p)
	if err != nil || got != attributes {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "attributes", "attributes")
}
func TestDesktopListItemReadonlyIncrementAttributesReturnsFieldAfterStoreNotLocal(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	replacement := &desktopListItemReadonlyIncrementAttributes{count: 4}
	f.hook = func(stage string) error {
		if stage == "store-attributes" {
			f.item.attributes = replacement
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemAttributes(f.p)
	if err != nil || got != replacement || got == f.created {
		t.Fatal(got, err)
	}
}
func TestDesktopListItemReadonlyIncrementAttributesExistingGateCanLaterReturnNull(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.attributes = &desktopListItemReadonlyIncrementAttributes{}
	f.hook = func(stage string) error {
		if stage == "attributes" {
			f.item.attributes = nil
		}
		return nil
	}
	got, err := ReadLinkDesktopListItemAttributes(f.p)
	if err != nil || got != nil || f.bag != nil {
		t.Fatal(got, err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "attributes", "attributes")
}
func TestDesktopListItemReadonlyIncrementAttributesCtorFailuresDoNotStore(t *testing.T) {
	for _, stage := range []string{"new-bag:true", "new-attributes"} {
		f := desktopListItemReadonlyIncrementNew(t)
		f.failAt = stage
		if _, err := ReadLinkDesktopListItemAttributes(f.p); err != f.fail {
			t.Fatal(err)
		}
		if f.item.attributes != nil || f.created != nil || f.events[len(f.events)-1] != stage {
			t.Fatal(f.events, f.created)
		}
	}
}
func TestDesktopListItemReadonlyIncrementAttributesMissingCtorAndStoreKeepPrefixes(t *testing.T) {
	for _, c := range []struct {
		clear  func(*LinkDesktopListItemReadonlySteps)
		prefix int
	}{
		{func(p *LinkDesktopListItemReadonlySteps) { p.NewStateBag = nil }, 1},
		{func(p *LinkDesktopListItemReadonlySteps) { p.NewAttributeCollection = nil }, 2},
		{func(p *LinkDesktopListItemReadonlySteps) { p.StoreAttributes = nil }, 3},
	} {
		f := desktopListItemReadonlyIncrementNew(t)
		c.clear(&f.p)
		if _, err := ReadLinkDesktopListItemAttributes(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err)
		}
		want := []string{"attributes", "new-bag:true", "new-attributes"}
		desktopListItemReadonlyIncrementTrace(t, f, want[:c.prefix]...)
	}
}
func TestDesktopListItemReadonlyIncrementAttributesStoreFailureKeepsHostEffect(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.failAt = "store-attributes"
	if _, err := ReadLinkDesktopListItemAttributes(f.p); err != f.fail || f.item.attributes != f.created {
		t.Fatal(err)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "attributes", "new-bag:true", "new-attributes", "store-attributes")
}

func TestDesktopListItemReadonlyIncrementRenderBindingUsesPassedItem(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	other := &desktopListItemReadonlyIncrementItem{enabled: false, selected: true, text: desktopListItemReadonlyIncrementText("other")}
	p := LinkDesktopListItemStandardRenderSteps(LinkDesktopStandardListRenderSteps{}, f.p)
	got, err := p.ItemText(other)
	desktopListItemReadonlyIncrementResult(t, got, err, "other")
	enabled, err := p.ItemBoolean(other, "Enabled")
	if err != nil || enabled {
		t.Fatal(enabled, err)
	}
	selected, err := p.ItemBoolean(other, "Selected")
	if err != nil || !selected || f.p.Item != f.item {
		t.Fatal(selected, err)
	}
}
func TestDesktopListItemReadonlyIncrementRenderBindingPreservesUnrelatedCallbacks(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	calls := []string{}
	old := LinkDesktopStandardListRenderSteps{
		Control: "control", Writer: "writer",
		Page:                       func(any) (any, error) { calls = append(calls, "page"); return nil, nil },
		Items:                      func(any) (any, error) { calls = append(calls, "items"); return nil, nil },
		RegisterForEventValidation: func(any, legacy.Text, legacy.Text) error { calls = append(calls, "register"); return nil },
		RenderItemAttributes:       func(any, any) error { calls = append(calls, "attrs"); return nil },
		ItemText:                   func(any) (legacy.Text, error) { calls = append(calls, "old-text"); return nil, nil },
	}
	p := LinkDesktopListItemStandardRenderSteps(old, f.p)
	if p.Control != old.Control || p.Writer != old.Writer {
		t.Fatal("object identities replaced")
	}
	_, _ = p.Page(p.Control)
	_, _ = p.Items(p.Control)
	_ = p.RegisterForEventValidation(nil, nil, nil)
	_ = p.RenderItemAttributes(nil, nil)
	_, _ = old.ItemText(nil)
	if !reflect.DeepEqual(calls, []string{"page", "items", "register", "attrs", "old-text"}) {
		t.Fatal(calls)
	}
}
func TestDesktopListItemReadonlyIncrementActualListDisabledItemSkipsEverythingElse(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.enabled = false
	s := desktopStandardListIncrementFixtureNew()
	s.p.Item = func(any, int32) (any, error) { return f.item, nil }
	p := LinkDesktopListItemStandardRenderSteps(s.p, f.p)
	if err := RenderLinkDesktopListControlContents(p); err != nil || len(s.output) != 0 || len(s.registered) != 0 {
		t.Fatal(err, s.output)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "enabled")
}
func TestDesktopListItemReadonlyIncrementActualListRegistersFreshSecondValue(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.value = desktopListItemReadonlyIncrementText("first")
	s := desktopStandardListIncrementFixtureNew()
	s.p.Item = func(any, int32) (any, error) { return f.item, nil }
	write := s.p.Output.WriteEncodedAttribute
	s.p.Output.WriteEncodedAttribute = func(writer any, name, value legacy.Text, encode bool) error {
		err := write(writer, name, value, encode)
		f.item.value = desktopListItemReadonlyIncrementText("second")
		return err
	}
	p := LinkDesktopListItemStandardRenderSteps(s.p, f.p)
	if err := RenderLinkDesktopListControlContents(p); err != nil || len(s.registered) != 1 || s.registered[0].String() != "second" || s.output.String() != "<option value=\"first\">[fixture-encoded]</option>\r\n" {
		t.Fatal(err, s.output.String(), s.registered)
	}
	desktopListItemReadonlyIncrementTrace(t, f, "enabled", "selected", "value", "value", "attributes", "value", "value", "text", "value", "value")
}
func TestDesktopListItemReadonlyIncrementActualListNullAttributesNeverAllocate(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text = legacy.Text{}
	f.p.NewStateBag = nil
	s := desktopStandardListIncrementFixtureNew()
	s.p.Item = func(any, int32) (any, error) { return f.item, nil }
	s.p.Page = func(any) (any, error) { return nil, nil }
	p := LinkDesktopListItemStandardRenderSteps(s.p, f.p)
	if err := RenderLinkDesktopListControlContents(p); err != nil || f.bag != nil {
		t.Fatal(err, f.bag)
	}
}
func TestDesktopListItemReadonlyIncrementActualListAttributeFieldRereadAtRender(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text = desktopListItemReadonlyIncrementText("text")
	first := &desktopListItemReadonlyIncrementAttributes{count: 1}
	second := &desktopListItemReadonlyIncrementAttributes{count: 2}
	f.item.attributes = first
	f.hook = func(stage string) error {
		if stage == "attribute-count" {
			f.item.attributes = second
		}
		return nil
	}
	s := desktopStandardListIncrementFixtureNew()
	s.p.Item = func(any, int32) (any, error) { return f.item, nil }
	s.p.Page = func(any) (any, error) { return nil, nil }
	s.p.RenderItemAttributes = func(attributes, writer any) error {
		if attributes != second {
			t.Fatal(attributes)
		}
		return nil
	}
	p := LinkDesktopListItemStandardRenderSteps(s.p, f.p)
	if err := RenderLinkDesktopListControlContents(p); err != nil {
		t.Fatal(err)
	}
}

func desktopListItemReadonlyIncrementActualWriter(t *testing.T, f *desktopListItemReadonlyIncrementFixture) (LinkDesktopStandardListRenderSteps, *legacy.Text) {
	t.Helper()
	output := legacy.Text{}
	host := LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(any) (any, error) { return nil, nil },
		Sink: func(inner any, method, sig string, args ...any) error {
			if inner != "inner" {
				t.Fatal(inner)
			}
			if len(args) == 1 {
				switch value := args[0].(type) {
				case legacy.Text:
					output = append(output, value...)
				case uint16:
					output = append(output, value)
				}
			}
			if method == "WriteLine" {
				output = append(output, 13, 10)
			}
			return nil
		},
	}
	host = LinkDesktopHttpUtilityHtmlWriterHost(host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: host.Sink})
	w, err := NewLinkDesktopHtmlTextWriter(host, "inner", legacy.Text{9}, false)
	if err != nil {
		t.Fatal(err)
	}
	s := desktopStandardListIncrementFixtureNew()
	s.p.Writer, s.p.Output = w, LinkDesktopHtmlTextWriterStandardOutput()
	s.p.Item = func(any, int32) (any, error) { return f.item, nil }
	s.p.Page = func(any) (any, error) { return nil, nil }
	return LinkDesktopListItemStandardRenderSteps(s.p, f.p), &output
}
func TestDesktopListItemReadonlyIncrementActualWriterFallbackTextEncodesTwice(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.value = desktopListItemReadonlyIncrementText("&<")
	p, output := desktopListItemReadonlyIncrementActualWriter(t, f)
	if err := RenderLinkDesktopListControlContents(p); err != nil || output.String() != "<option value=\"&amp;&lt;\">&amp;&lt;</option>\r\n" {
		t.Fatal(err, output.String())
	}
}
func TestDesktopListItemReadonlyIncrementActualWriterEmptyLabelDoesNotFallback(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.item.text, f.item.value = legacy.Text{}, desktopListItemReadonlyIncrementText("v")
	p, output := desktopListItemReadonlyIncrementActualWriter(t, f)
	if err := RenderLinkDesktopListControlContents(p); err != nil || output.String() != "<option value=\"v\"></option>\r\n" {
		t.Fatal(err, output.String())
	}
}
func TestDesktopListItemReadonlyIncrementActualWriterGetterFailureKeepsBeginPrefix(t *testing.T) {
	f := desktopListItemReadonlyIncrementNew(t)
	f.failAt = "value"
	p, output := desktopListItemReadonlyIncrementActualWriter(t, f)
	if err := RenderLinkDesktopListControlContents(p); err != f.fail || output.String() != "<option" {
		t.Fatal(err, output.String())
	}
	desktopListItemReadonlyIncrementTrace(t, f, "enabled", "selected", "value")
}
