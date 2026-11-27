package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic fields, Unit/enum boxes and constructor owners; not CLR evidence.
type desktopStyleReadonlyIncrementUnit struct{ name string }
type desktopStyleReadonlyIncrementBorder int32
type desktopStyleReadonlyIncrementOwner struct {
	bits  int32
	class legacy.Text
	state map[string]any
	font  any
}
type desktopStyleReadonlyIncrementFont struct{ owner any }
type desktopStyleReadonlyIncrementFixture struct {
	p       LinkDesktopStyleReadonlySteps
	owner   *desktopStyleReadonlyIncrementOwner
	empty   *desktopStyleReadonlyIncrementUnit
	created *desktopStyleReadonlyIncrementFont
	trace   []string
	hook    func(string) error
	failure error
}

func (f *desktopStyleReadonlyIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopStyleReadonlyIncrementNew() *desktopStyleReadonlyIncrementFixture {
	f := &desktopStyleReadonlyIncrementFixture{
		owner:   &desktopStyleReadonlyIncrementOwner{state: map[string]any{}},
		empty:   &desktopStyleReadonlyIncrementUnit{name: "static Empty"},
		failure: errors.New("synthetic style readonly failure"),
	}
	f.p = LinkDesktopStyleReadonlySteps{
		Style: f.owner,
		SetBits: func(style any) (int32, error) {
			return style.(*desktopStyleReadonlyIncrementOwner).bits, f.step("bits")
		},
		RegisteredCssClassField: func(style any) (legacy.Text, error) {
			return style.(*desktopStyleReadonlyIncrementOwner).class, f.step("class")
		},
		StringLength: func(value legacy.Text) (int32, error) {
			if err := f.step("length"); err != nil {
				return 0, err
			}
			if value == nil {
				return 0, f.failure
			}
			return int32(len(value)), nil
		},
		ViewState: func(style any) (any, error) {
			return style.(*desktopStyleReadonlyIncrementOwner).state, f.step("state")
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			return state.(map[string]any)[key.String()], f.step("item:" + key.String())
		},
		UnboxUnit: func(value any) (any, error) {
			if err := f.step("unbox-unit"); err != nil {
				return nil, err
			}
			unit, ok := value.(*desktopStyleReadonlyIncrementUnit)
			if !ok || unit == nil {
				return nil, f.failure
			}
			return unit, nil
		},
		UnitEmpty: func() (any, error) { return f.empty, f.step("static-empty") },
		UnboxBorderStyle: func(value any) (int32, error) {
			if err := f.step("unbox-border"); err != nil {
				return 0, err
			}
			border, ok := value.(desktopStyleReadonlyIncrementBorder)
			if !ok {
				return 0, f.failure
			}
			return int32(border), nil
		},
		FontField: func(style any) (any, error) {
			return style.(*desktopStyleReadonlyIncrementOwner).font, f.step("font-field")
		},
		NewFontInfo: func(style any) (any, error) {
			if err := f.step("new-font"); err != nil {
				return nil, err
			}
			f.created = &desktopStyleReadonlyIncrementFont{owner: style}
			return f.created, nil
		},
		StoreFont: func(style, font any) error {
			style.(*desktopStyleReadonlyIncrementOwner).font = font
			return f.step("store-font")
		},
	}
	return f
}
func desktopStyleReadonlyIncrementTrace(t *testing.T, f *desktopStyleReadonlyIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatal(f.trace, "want", want)
	}
}

func TestDesktopStyleReadonlyIncrementAnyNonzeroBitShortCircuitsClass(t *testing.T) {
	for _, bits := range []int32{1, 32, 1 << 29, -2147483648, -1} {
		f := desktopStyleReadonlyIncrementNew()
		f.owner.bits = bits
		f.p.RegisteredCssClassField = nil
		f.p.StringLength = nil
		if empty, err := ReadLinkDesktopStyleIsEmpty(f.p); err != nil || empty {
			t.Fatal(bits, empty, err)
		}
		desktopStyleReadonlyIncrementTrace(t, f, "bits")
	}
}
func TestDesktopStyleReadonlyIncrementNullClassUsesPublicGetterEmpty(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	if empty, err := ReadLinkDesktopStyleIsEmpty(f.p); err != nil || !empty {
		t.Fatal(empty, err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "bits", "class", "length")
}
func TestDesktopStyleReadonlyIncrementNonNullClassRereadsField(t *testing.T) {
	for _, class := range []legacy.Text{{}, legacy.TextFromString("c")} {
		f := desktopStyleReadonlyIncrementNew()
		f.owner.class = class
		if empty, err := ReadLinkDesktopStyleIsEmpty(f.p); err != nil || empty != (len(class) == 0) {
			t.Fatal(empty, err)
		}
		desktopStyleReadonlyIncrementTrace(t, f, "bits", "class", "class", "length")
	}
}
func TestDesktopStyleReadonlyIncrementFreshNullClassFailsLength(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.class = legacy.TextFromString("c")
	f.hook = func(stage string) error {
		if stage == "class" {
			f.owner.class = nil
		}
		return nil
	}
	if _, err := ReadLinkDesktopStyleIsEmpty(f.p); err != f.failure {
		t.Fatal(err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "bits", "class", "class", "length")
}
func TestDesktopStyleReadonlyIncrementDoesNotRecheckBitsAfterClass(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.hook = func(stage string) error {
		if stage == "class" {
			f.owner.bits = 256
		}
		return nil
	}
	if empty, err := ReadLinkDesktopStyleIsEmpty(f.p); err != nil || !empty || f.owner.bits != 256 {
		t.Fatal(empty, err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "bits", "class", "length")
}
func TestDesktopStyleReadonlyIncrementUnsetUnitOnlyReadsStaticEmpty(t *testing.T) {
	for _, property := range []string{"BorderWidth", "Height", "Width"} {
		f := desktopStyleReadonlyIncrementNew()
		f.owner.bits = 64
		f.p.ViewState = nil
		f.p.StateItem = nil
		f.p.UnboxUnit = nil
		if unit, err := ReadLinkDesktopStyleUnit(f.p, property); err != nil || unit != f.empty {
			t.Fatal(property, unit, err)
		}
		desktopStyleReadonlyIncrementTrace(t, f, "bits", "static-empty")
	}
}
func TestDesktopStyleReadonlyIncrementUnitMasksKeysAndExactUnbox(t *testing.T) {
	for property, mask := range map[string]int32{"BorderWidth": 32, "Height": 128, "Width": 256} {
		f := desktopStyleReadonlyIncrementNew()
		f.owner.bits = mask
		unit := &desktopStyleReadonlyIncrementUnit{name: property}
		f.owner.state[property] = unit
		f.p.UnitEmpty = nil
		if value, err := ReadLinkDesktopStyleUnit(f.p, property); err != nil || value != unit {
			t.Fatal(property, value, err)
		}
		desktopStyleReadonlyIncrementTrace(t, f, "bits", "state", "item:"+property, "unbox-unit")
	}
}
func TestDesktopStyleReadonlyIncrementSetUnitDoesNotFallbackOnNullOrWrongType(t *testing.T) {
	for _, value := range []any{nil, "not Unit", int32(0)} {
		f := desktopStyleReadonlyIncrementNew()
		f.owner.bits = 32
		f.owner.state["BorderWidth"] = value
		if _, err := ReadLinkDesktopStyleUnit(f.p, "BorderWidth"); err != f.failure {
			t.Fatal(value, err)
		}
		desktopStyleReadonlyIncrementTrace(t, f, "bits", "state", "item:BorderWidth", "unbox-unit")
	}
}
func TestDesktopStyleReadonlyIncrementUnitBitReadIsNotRepeated(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.bits = 256
	unit := &desktopStyleReadonlyIncrementUnit{name: "width"}
	f.owner.state["Width"] = unit
	f.hook = func(stage string) error {
		if stage == "state" {
			f.owner.bits = 0
		}
		return nil
	}
	if value, err := ReadLinkDesktopStyleUnit(f.p, "Width"); err != nil || value != unit {
		t.Fatal(value, err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "bits", "state", "item:Width", "unbox-unit")
}
func TestDesktopStyleReadonlyIncrementUnitCachesReturnedStateOwner(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.bits = 128
	a := f.owner.state
	unit := &desktopStyleReadonlyIncrementUnit{name: "old state"}
	a["Height"] = unit
	f.hook = func(stage string) error {
		if stage == "state" {
			f.owner.state = map[string]any{"Height": &desktopStyleReadonlyIncrementUnit{name: "new state"}}
		}
		return nil
	}
	if value, err := ReadLinkDesktopStyleUnit(f.p, "Height"); err != nil || value != unit {
		t.Fatal(value, err)
	}
}
func TestDesktopStyleReadonlyIncrementUnknownUnitPropertyRemainsPending(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	if _, err := ReadLinkDesktopStyleUnit(f.p, "width"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
}
func TestDesktopStyleReadonlyIncrementUnsetBorderIsZeroWithoutState(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.bits = 32
	f.p.ViewState = nil
	f.p.UnitEmpty = nil
	f.p.UnboxBorderStyle = nil
	if value, err := ReadLinkDesktopStyleBorderStyle(f.p); err != nil || value != 0 {
		t.Fatal(value, err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "bits")
}
func TestDesktopStyleReadonlyIncrementUnknownBorderEnumIsPreserved(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.bits = 64
	f.owner.state["BorderStyle"] = desktopStyleReadonlyIncrementBorder(1999)
	if value, err := ReadLinkDesktopStyleBorderStyle(f.p); err != nil || value != 1999 {
		t.Fatal(value, err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "bits", "state", "item:BorderStyle", "unbox-border")
}
func TestDesktopStyleReadonlyIncrementBorderDoesNotAcceptInt32Box(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.bits = 64
	f.owner.state["BorderStyle"] = int32(1)
	if _, err := ReadLinkDesktopStyleBorderStyle(f.p); err != f.failure {
		t.Fatal(err)
	}
}
func TestDesktopStyleReadonlyIncrementFontConstructsWithSameOwnerThenFreshField(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	if font, err := ReadLinkDesktopStyleFont(f.p); err != nil || font != f.created || f.created.owner != f.owner || f.owner.font != f.created {
		t.Fatal(font, err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "font-field", "new-font", "store-font", "font-field")
}
func TestDesktopStyleReadonlyIncrementFontNonnullRereadsWithoutConstructor(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.font = &desktopStyleReadonlyIncrementFont{owner: f.owner}
	f.p.NewFontInfo = nil
	f.p.StoreFont = nil
	f.hook = func(stage string) error {
		if stage == "font-field" {
			f.owner.font = nil
		}
		return nil
	}
	if font, err := ReadLinkDesktopStyleFont(f.p); err != nil || font != nil {
		t.Fatal(font, err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "font-field", "font-field")
}
func TestDesktopStyleReadonlyIncrementFontStoreMayReplaceReturnedOwner(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	replacement := &desktopStyleReadonlyIncrementFont{owner: "replacement"}
	f.hook = func(stage string) error {
		if stage == "store-font" {
			f.owner.font = replacement
		}
		return nil
	}
	if font, err := ReadLinkDesktopStyleFont(f.p); err != nil || font != replacement || font == f.created {
		t.Fatal(font, err)
	}
}
func TestDesktopStyleReadonlyIncrementFontGetterDoesNotReadBitsOrState(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.p.SetBits = nil
	f.p.ViewState = nil
	f.p.StateItem = nil
	if _, err := ReadLinkDesktopStyleFont(f.p); err != nil {
		t.Fatal(err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "font-field", "new-font", "store-font", "font-field")
}
func TestDesktopStyleReadonlyIncrementFontCtorFailureDoesNotStore(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.hook = func(stage string) error {
		if stage == "new-font" {
			return f.failure
		}
		return nil
	}
	if _, err := ReadLinkDesktopStyleFont(f.p); err != f.failure || f.owner.font != nil {
		t.Fatal(err, f.owner.font)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "font-field", "new-font")
}
func TestDesktopStyleReadonlyIncrementFontStoreFailureDoesNotRollback(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.hook = func(stage string) error {
		if stage == "store-font" {
			return f.failure
		}
		return nil
	}
	if _, err := ReadLinkDesktopStyleFont(f.p); err != f.failure || f.owner.font != f.created {
		t.Fatal(err, f.owner.font)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "font-field", "new-font", "store-font")
}
func TestDesktopStyleReadonlyIncrementEveryUnitFailureKeepsPrefix(t *testing.T) {
	want := []string{"bits", "state", "item:Width", "unbox-unit"}
	for index := range want {
		f := desktopStyleReadonlyIncrementNew()
		f.owner.bits = 256
		f.owner.state["Width"] = &desktopStyleReadonlyIncrementUnit{}
		f.hook = func(string) error {
			if len(f.trace) == index+1 {
				return f.failure
			}
			return nil
		}
		if _, err := ReadLinkDesktopStyleUnit(f.p, "Width"); err != f.failure {
			t.Fatal(index, err)
		}
		desktopStyleReadonlyIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopStyleReadonlyIncrementEveryFontFailureKeepsPrefix(t *testing.T) {
	want := []string{"font-field", "new-font", "store-font", "font-field"}
	for index := range want {
		f := desktopStyleReadonlyIncrementNew()
		f.hook = func(string) error {
			if len(f.trace) == index+1 {
				return f.failure
			}
			return nil
		}
		if _, err := ReadLinkDesktopStyleFont(f.p); err != f.failure {
			t.Fatal(index, err)
		}
		desktopStyleReadonlyIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopStyleReadonlyIncrementStateBindingDoesNotReplaceExplicitFields(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	h := LinkDesktopStyleRenderSteps{
		SetBits:   func(any) (int32, error) { t.Fatal("raw bits overridden"); return 1, nil },
		ViewState: func(any) (any, error) { t.Fatal("state overridden"); return nil, nil },
	}
	p := LinkDesktopStyleReadonlyStateSteps(f.p, h)
	if empty, err := ReadLinkDesktopStyleIsEmpty(p); err != nil || !empty {
		t.Fatal(empty, err)
	}
}
func TestDesktopStyleReadonlyIncrementRenderBindingsForwardActualStyle(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	other := &desktopStyleReadonlyIncrementOwner{bits: 64, state: map[string]any{"BorderStyle": desktopStyleReadonlyIncrementBorder(4)}}
	p := LinkDesktopStyleReadonlyRenderSteps(LinkDesktopStyleRenderSteps{Style: "template"}, f.p)
	if value, err := p.BorderStyle(other); err != nil || value != 4 || p.Style != "template" || f.p.Style != f.owner {
		t.Fatal(value, err)
	}
}
func TestDesktopStyleReadonlyIncrementWebBindingPreservesDerivedVirtual(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	w := LinkDesktopWebControlRenderSteps{StyleIsEmpty: func(any) (bool, error) { return false, f.failure }}
	w = LinkDesktopStyleReadonlyWebControlSteps(w, f.p)
	if _, err := w.StyleIsEmpty(f.owner); err != f.failure || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
}

// Production renderers compose here, with synthetic state/dictionaries/units.
func TestDesktopStyleReadonlyIncrementActualFillAndWriterUseReadGetters(t *testing.T) {
	s := desktopStyleIncrementNew(t)
	w, output := desktopHtmlContentIncrementActualWriter(t)
	s.bits = 32 | 256
	s.state["bag:BorderWidth"] = &desktopStyleIncrementUnit{value: 2, text: legacy.TextFromString("2px")}
	s.state["bag:Width"] = &desktopStyleIncrementUnit{value: 185, text: legacy.TextFromString("185px")}
	h := LinkDesktopStyleReadonlyStateSteps(LinkDesktopStyleReadonlySteps{
		UnboxUnit: func(value any) (any, error) { return s.p.Unbox(value, "System.Web.UI.WebControls.Unit") },
		UnitEmpty: func() (any, error) { return s.borderWidth, nil },
		FontField: func(style any) (any, error) {
			if style != "style" {
				t.Fatal(style)
			}
			return s.font, nil
		},
	}, s.p)
	s.p = LinkDesktopStyleReadonlyRenderSteps(s.p, h)
	s.p.Writer = w
	s.p.CollectionHost.HtmlAddStyleAttribute = func(writer any, key int32, value legacy.Text) error {
		return writer.(*LinkDesktopHtmlTextWriter).AddStyleAttribute(key, value)
	}
	s.p.CollectionHost.HtmlAddNamedStyleAttribute = func(writer any, name, value legacy.Text) error {
		return writer.(*LinkDesktopHtmlTextWriter).AddNamedStyleAttribute(name, value)
	}
	if err := AddLinkDesktopStyleAttributesForOwner(s.p); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderBeginTag(76); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderEndTag(); err != nil {
		t.Fatal(err)
	}
	want := "<span style=\"border-width:2px;border-style:solid;width:185px;\"></span>"
	if output.String() != want {
		t.Fatal(output.String())
	}
}
func TestDesktopStyleReadonlyIncrementActualWebEmptySkipsFontAndStyleOutput(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	web := desktopWebControlIncrementFixtureNew()
	web.booleans["ControlStyleCreated"] = true
	web.p.ControlStyle = func(any) (any, error) { return f.owner, nil }
	web.p.StyleIsEmpty = nil
	web.p.StyleAddAttributesToRender = func(any, any, any) error { t.Fatal("empty Style emitted attributes"); return nil }
	web.p = LinkDesktopStyleReadonlyWebControlSteps(web.p, f.p)
	if err := AddLinkDesktopWebControlAttributes(web.p); err != nil || f.owner.font != nil {
		t.Fatal(err)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "bits", "class", "length")
}
func TestDesktopStyleReadonlyIncrementActualWebFreshStyleUsedForAttributes(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.bits = 256
	web := desktopWebControlIncrementFixtureNew()
	web.booleans["ControlStyleCreated"] = true
	other := &desktopStyleReadonlyIncrementOwner{}
	reads := 0
	added := false
	web.p.ControlStyle = func(any) (any, error) {
		reads++
		if reads == 1 {
			return f.owner, nil
		}
		return other, nil
	}
	web.p.StyleIsEmpty = nil
	web.p.StyleAddAttributesToRender = func(style, writer, owner any) error {
		if style != other || writer != "writer" || owner != "control" {
			t.Fatal(style, writer, owner)
		}
		added = true
		return nil
	}
	web.p = LinkDesktopStyleReadonlyWebControlSteps(web.p, f.p)
	if err := AddLinkDesktopWebControlAttributes(web.p); err != nil || reads != 2 || !added {
		t.Fatal(err, reads, added)
	}
	desktopStyleReadonlyIncrementTrace(t, f, "bits")
}
func TestDesktopStyleReadonlyIncrementActualWebClassLengthFailureStopsBeforeAttributes(t *testing.T) {
	f := desktopStyleReadonlyIncrementNew()
	f.owner.class = legacy.TextFromString("c")
	f.hook = func(stage string) error {
		if stage == "class" {
			f.owner.class = nil
		}
		return nil
	}
	web := desktopWebControlIncrementFixtureNew()
	web.booleans["ControlStyleCreated"] = true
	reads := 0
	web.p.ControlStyle = func(any) (any, error) { reads++; return f.owner, nil }
	web.p.StyleIsEmpty = nil
	web.p.StyleAddAttributesToRender = func(any, any, any) error { t.Fatal("attributes after getter failure"); return nil }
	web.p = LinkDesktopStyleReadonlyWebControlSteps(web.p, f.p)
	if err := AddLinkDesktopWebControlAttributes(web.p); err != f.failure || reads != 1 {
		t.Fatal(err, reads)
	}
}
func TestDesktopStyleReadonlyIncrementMissingHostsStayPending(t *testing.T) {
	if _, err := ReadLinkDesktopStyleIsEmpty(LinkDesktopStyleReadonlySteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := ReadLinkDesktopStyleUnit(LinkDesktopStyleReadonlySteps{}, "Width"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := ReadLinkDesktopStyleBorderStyle(LinkDesktopStyleReadonlySteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := ReadLinkDesktopStyleFont(LinkDesktopStyleReadonlySteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
