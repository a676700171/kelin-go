package httpapp

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Explicit synthetic helper implementations isolate constructor statement
// order. They do not qualify the unresolved CLR helpers or a running Page.
func linkDesktopOrderedProviderNewFixture(t *testing.T) *linkDesktopAddUserOrderedProvider {
	t.Helper()
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	p, err := newLinkDesktopAddUserOrderedProvider(&linkDesktopControlRuntimeOwner{Lifecycle: life}, linkDesktopAddUserOrderedProviderSteps{
		ObjectConstructor: func(*linkDesktopAddUserOrderedObject) error { return nil },
		InstallCompleted:  func(*linkDesktopAddUserOrderedObject) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLinkDesktopOrderedProviderNewDirectFieldsAndSharedDropdown(t *testing.T) {
	p := linkDesktopOrderedProviderNewFixture(t)
	dispatch := &linkDesktopPageDispatchOwner{Runtime: p.Owner, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopDispatchHandlers)}
	dropdowns := &linkDesktopDropDownStateOwner{Dispatch: dispatch, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopDropDownStateBinding), Events: make(map[*linkDesktopControlRuntime]*linkDesktopButtonEventList)}
	p.Steps.InstallCompleted = func(object *linkDesktopAddUserOrderedObject) error {
		if !object.ConstructorDone || object.AdapterInstalled {
			t.Fatal("adapter installed at wrong constructor stage")
		}
		if object.Kind == linkDesktopAddUserOrderedDropdown {
			_, err := dropdowns.bindOrderedDropDownList(object)
			return err
		}
		return nil
	}
	for _, kind := range []linkDesktopAddUserOrderedObjectKind{linkDesktopAddUserOrderedTextBox, linkDesktopAddUserOrderedButton, linkDesktopAddUserOrderedDropdown} {
		value, err := p.construct(kind.class(), nil)
		if err != nil {
			t.Fatal(err)
		}
		o := p.Objects[value.Runtime]
		if o == nil || o.Web == nil || o.Web.Runtime != value.Runtime || !o.ConstructorDone || !o.AdapterInstalled || o.Runtime.Life.Loading.RawID != nil || o.Runtime.Life.PageField != nil || o.Runtime.Life.Loading.Parent != nil || o.Runtime.Life.Loading.Node.Children != nil || o.Runtime.Life.Loading.Node.Control.Bag != nil {
			t.Fatal("constructor supplied markup/Page/collection/StateBag work")
		}
		if kind == linkDesktopAddUserOrderedDropdown {
			b := dropdowns.Controls[value.Runtime]
			if o.TagKey != 76 || o.CachedIndex != -1 || b == nil || b.Web != o.Web || b.CachedSelectedIndex != -1 || b.ItemsField != nil || b.StateLoaded || b.StateRuntimeTypeSlot != nil {
				t.Fatal("dropdown constructor fields or same Web binding lost")
			}
		} else if o.TagKey != 47 {
			t.Fatal("input constructor tag key changed")
		}
	}
	var events []string
	toolbars := &auth.LinkDesktopFreeTextBoxToolbarList{}
	p.Steps.NewToolbarList = func() (*auth.LinkDesktopFreeTextBoxToolbarList, error) {
		events = append(events, "toolbars")
		return toolbars, nil
	}
	p.Steps.ObjectConstructor = func(object *linkDesktopAddUserOrderedObject) error {
		if object.Toolbars != toolbars {
			t.Fatal("FTB base constructor preceded toolbar field initializer")
		}
		events = append(events, "object")
		return nil
	}
	p.Steps.SetFlags = func(control *linkDesktopControlState, mask uint32) error {
		if mask != 128 {
			t.Fatal("wrong naming-container helper operand")
		}
		events = append(events, "naming")
		return nil
	}
	if _, err := p.construct(linkDesktopAddUserOrderedEditor.class(), nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, []string{"toolbars", "object", "naming"}) {
		t.Fatalf("FTB constructor order: %#v", events)
	}
}

func TestLinkDesktopOrderedProviderNewResourcePartialWrites(t *testing.T) {
	p := linkDesktopOrderedProviderNewFixture(t)
	pageObject, err := p.allocate(linkDesktopAddUserOrderedHtmlForm)
	if err != nil {
		t.Fatal(err)
	}
	page := pageObject.Runtime // Synthetic TemplateControl receiver only.
	var events []string
	p.Steps.ObjectConstructor = func(*linkDesktopAddUserOrderedObject) error { events = append(events, "object"); return nil }
	p.Steps.PreventAutoID = func(*linkDesktopControlRuntime) error { events = append(events, "prevent"); return nil }
	p.Steps.SetEnableViewStateBase = func(_ *linkDesktopControlRuntime, enabled bool) error {
		if enabled {
			t.Fatal("literal base viewstate enabled")
		}
		events = append(events, "base-viewstate")
		return nil
	}
	p.Steps.MaxResourceOffset = func(actual *linkDesktopControlRuntime) (int32, error) {
		if actual != page {
			t.Fatal("resource template identity changed")
		}
		events = append(events, "maximum")
		return 10, nil
	}
	boom := errors.New("synthetic resource virtual failure")
	p.Steps.SetEnableViewState = func(_ *linkDesktopControlRuntime, enabled bool) error {
		if enabled {
			t.Fatal("literal virtual viewstate enabled")
		}
		events = append(events, "virtual-viewstate")
		return boom
	}
	value, err := p.resourceLiteral(page, math.MaxInt32, 1, true)
	o := p.Objects[value.Runtime]
	if err != boom || value.Class != linkDesktopAddUserOrderedResourceLiteral.class() || o == nil || o.Template != page || o.Offset != math.MaxInt32 || o.Size != 1 || !o.ASCIIOnly || o.LiteralText != nil || o.ConstructorDone || o.AdapterInstalled {
		t.Fatal("unchecked range/actual subtype or late partial writes changed")
	}
	if !reflect.DeepEqual(events, []string{"object", "prevent", "base-viewstate", "maximum", "prevent", "virtual-viewstate"}) {
		t.Fatalf("resource constructor sequence: %#v", events)
	}
	events = nil
	if _, err := p.resourceLiteral(page, -1, 2, false); err == nil || !reflect.DeepEqual(events, []string{"object", "prevent", "base-viewstate"}) {
		t.Fatal("negative offset checked after maximum or skipped base constructor")
	}
	fields := &linkDesktopAddUserOrderedTemplateFields{MaxResourceOffset: 41}
	if err := p.registerTemplateFields(page, fields); err != nil {
		t.Fatal(err)
	}
	resource, pointer := new(int), new(int)
	events = nil
	p.Steps.CastSafeStringResource = func(actual any) (any, error) {
		if actual != resource {
			t.Fatal("resource cast operand")
		}
		events = append(events, "cast")
		return actual, nil
	}
	p.Steps.StringResourcePointer = func(actual any) (any, error) {
		if actual != resource {
			t.Fatal("pointer getter operand")
		}
		events = append(events, "pointer")
		return pointer, nil
	}
	p.Steps.ResourceSize = func(any) (int32, error) {
		if fields.StringResourcePointer != pointer {
			t.Fatal("size getter ran before pointer store")
		}
		events = append(events, "size")
		return 0, boom
	}
	if err := p.setStringResourcePointer(page, resource, -1234); err != boom || fields.StringResourcePointer != pointer || fields.MaxResourceOffset != 41 || !reflect.DeepEqual(events, []string{"cast", "pointer", "size"}) {
		t.Fatal("pointer partial writes or unused Int32 argument changed")
	}
}

func TestLinkDesktopOrderedProviderNewDoubleUnitBoundary(t *testing.T) {
	p := linkDesktopOrderedProviderNewFixture(t)
	for _, vector := range []struct {
		input float64
		kind  int32
		want  float64
	}{
		{185, 1, 185}, {294, 1, 294}, {70, 1, 70}, {185.99, 1, 185}, {-185.99, 1, -185}, {-32768, 1, -32768}, {32767, 1, 32767}, {45.25, 7, 45.25}, {12.5, -88, 12.5},
	} {
		unit, err := p.newUnitDouble(vector.input, vector.kind)
		if err != nil || unit.Value != vector.want || unit.Type != vector.kind {
			t.Fatalf("Double Unit %g/%d: %#v/%v", vector.input, vector.kind, unit, err)
		}
	}
	if unit, err := p.newUnitDouble(math.NaN(), 7); err != nil || !math.IsNaN(unit.Value) || unit.Type != 7 {
		t.Fatal("non-Pixel unordered branch rejected NaN")
	}
	if _, err := p.newUnitDouble(math.NaN(), 1); err == nil {
		t.Fatal("unqualified NaN conv.i4 fabricated")
	}
	primitiveCalls := 0
	p.Steps.UnitConvertI4 = func(value float64) (int32, error) {
		if !math.IsNaN(value) {
			t.Fatal("finite Pixel used NaN primitive")
		}
		primitiveCalls++
		return -77, nil // Synthetic primitive, not a native CLR2 result.
	}
	if unit, err := p.newUnitDouble(math.NaN(), 1); err != nil || unit.Value != -77 || primitiveCalls != 1 {
		t.Fatal("NaN primitive callback lost")
	}
	boom := errors.New("synthetic range exception")
	p.Steps.UnitRangeFailure = func(name legacy.Text) error {
		if name.String() != "value" {
			t.Fatal("Unit exception parameter name")
		}
		return boom
	}
	for _, value := range []float64{-32768.01, 32767.01, math.Inf(-1), math.Inf(1)} {
		if _, err := p.newUnitDouble(value, 1); err != boom {
			t.Fatal("range failure callback identity changed")
		}
	}
}
