package render

import (
	"errors"
	"reflect"
	"testing"
)

// Synthetic fields/static value/callvirt providers, not CLR runtime oracles.
type desktopWebStyleReadonlyIncrementToken struct{ name string }
type desktopWebStyleReadonlyIncrementFixture struct {
	p       LinkDesktopWebControlStyleReadonlySteps
	created bool
	style   any
	empty   *desktopWebStyleReadonlyIncrementToken
	values  map[string]any
	border  int32
	seen    []any
	trace   []string
	hook    func(string) error
	failure error
}

func (f *desktopWebStyleReadonlyIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopWebStyleReadonlyIncrementNew() *desktopWebStyleReadonlyIncrementFixture {
	f := &desktopWebStyleReadonlyIncrementFixture{
		style:  &desktopWebStyleReadonlyIncrementToken{name: "style"},
		empty:  &desktopWebStyleReadonlyIncrementToken{name: "Unit.Empty"},
		values: map[string]any{}, failure: errors.New("synthetic WebControl style readonly failure"),
	}
	f.p = LinkDesktopWebControlStyleReadonlySteps{
		Control: "control",
		ControlStyleCreated: func(control any) (bool, error) {
			if control != "control" {
				panic("control identity")
			}
			return f.created, f.step("created")
		},
		ControlStyle: func(control any) (any, error) {
			if control != "control" {
				panic("control identity")
			}
			return f.style, f.step("style")
		},
		StyleUnit: func(style any, property string) (any, error) {
			f.seen = append(f.seen, style)
			return f.values[property], f.step("unit:" + property)
		},
		StyleBorderStyle: func(style any) (int32, error) { f.seen = append(f.seen, style); return f.border, f.step("border") },
		UnitEmpty:        func() (any, error) { return f.empty, f.step("static-empty") },
	}
	return f
}
func desktopWebStyleReadonlyIncrementTrace(t *testing.T, f *desktopWebStyleReadonlyIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatal(f.trace, "want", want)
	}
}

func TestDesktopWebStyleReadonlyIncrementUnsetUnitsNeverCallStyle(t *testing.T) {
	for _, property := range []string{"BorderWidth", "Height", "Width"} {
		f := desktopWebStyleReadonlyIncrementNew()
		f.p.ControlStyle = nil
		f.p.StyleUnit = nil
		if value, err := ReadLinkDesktopWebControlStyleUnit(f.p, property); err != nil || value != f.empty {
			t.Fatal(property, value, err)
		}
		desktopWebStyleReadonlyIncrementTrace(t, f, "created", "static-empty")
	}
}
func TestDesktopWebStyleReadonlyIncrementUnsetBorderReturnsZeroWithoutStatic(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	f.p.ControlStyle = nil
	f.p.StyleBorderStyle = nil
	f.p.UnitEmpty = nil
	if border, err := ReadLinkDesktopWebControlBorderStyle(f.p); err != nil || border != 0 {
		t.Fatal(border, err)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created")
}
func TestDesktopWebStyleReadonlyIncrementCreatedUnitsUseActualStyleAndProperty(t *testing.T) {
	for _, property := range []string{"BorderWidth", "Height", "Width"} {
		f := desktopWebStyleReadonlyIncrementNew()
		f.created = true
		f.values[property] = &desktopWebStyleReadonlyIncrementToken{name: property}
		f.p.UnitEmpty = nil
		if value, err := ReadLinkDesktopWebControlStyleUnit(f.p, property); err != nil || value != f.values[property] || f.seen[0] != f.style {
			t.Fatal(property, value, err)
		}
		desktopWebStyleReadonlyIncrementTrace(t, f, "created", "style", "unit:"+property)
	}
}
func TestDesktopWebStyleReadonlyIncrementCreatedBorderPreservesUnknownEnum(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	f.created = true
	f.border = -321
	if border, err := ReadLinkDesktopWebControlBorderStyle(f.p); err != nil || border != -321 || f.seen[0] != f.style {
		t.Fatal(border, err)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "style", "border")
}
func TestDesktopWebStyleReadonlyIncrementFalseGateDoesNotRecheckAfterMutation(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	f.hook = func(stage string) error {
		if stage == "created" {
			f.created = true
		}
		return nil
	}
	if value, err := ReadLinkDesktopWebControlStyleUnit(f.p, "Width"); err != nil || value != f.empty || !f.created {
		t.Fatal(value, err)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "static-empty")
}
func TestDesktopWebStyleReadonlyIncrementTrueGateDoesNotRecheckAfterMutation(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	f.created = true
	f.values["Height"] = "height"
	f.hook = func(stage string) error {
		if stage == "created" {
			f.created = false
		}
		return nil
	}
	if value, err := ReadLinkDesktopWebControlStyleUnit(f.p, "Height"); err != nil || value != "height" {
		t.Fatal(value, err)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "style", "unit:Height")
}
func TestDesktopWebStyleReadonlyIncrementStyleIsReadAfterCreatedCallback(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	f.created = true
	replacement := &desktopWebStyleReadonlyIncrementToken{name: "replacement"}
	f.hook = func(stage string) error {
		if stage == "created" {
			f.style = replacement
		}
		return nil
	}
	if _, err := ReadLinkDesktopWebControlStyleUnit(f.p, "BorderWidth"); err != nil || f.seen[0] != replacement {
		t.Fatal(err, f.seen)
	}
}
func TestDesktopWebStyleReadonlyIncrementReturnedStyleOwnerIsCaptured(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	f.created = true
	first := f.style
	f.hook = func(stage string) error {
		if stage == "style" {
			f.style = &desktopWebStyleReadonlyIncrementToken{name: "after field read"}
		}
		return nil
	}
	if _, err := ReadLinkDesktopWebControlStyleUnit(f.p, "Width"); err != nil || f.seen[0] != first {
		t.Fatal(err, f.seen)
	}
}
func TestDesktopWebStyleReadonlyIncrementUnknownUnitPropertyIsPending(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	if _, err := ReadLinkDesktopWebControlStyleUnit(f.p, "width"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
}
func TestDesktopWebStyleReadonlyIncrementEveryUnitFailureStopsAtPrefix(t *testing.T) {
	want := []string{"created", "style", "unit:Width"}
	for index := range want {
		f := desktopWebStyleReadonlyIncrementNew()
		f.created = true
		f.hook = func(string) error {
			if len(f.trace) == index+1 {
				return f.failure
			}
			return nil
		}
		if _, err := ReadLinkDesktopWebControlStyleUnit(f.p, "Width"); err != f.failure {
			t.Fatal(index, err)
		}
		desktopWebStyleReadonlyIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopWebStyleReadonlyIncrementEveryBorderFailureStopsAtPrefix(t *testing.T) {
	want := []string{"created", "style", "border"}
	for index := range want {
		f := desktopWebStyleReadonlyIncrementNew()
		f.created = true
		f.hook = func(string) error {
			if len(f.trace) == index+1 {
				return f.failure
			}
			return nil
		}
		if _, err := ReadLinkDesktopWebControlBorderStyle(f.p); err != f.failure {
			t.Fatal(index, err)
		}
		desktopWebStyleReadonlyIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopWebStyleReadonlyIncrementStaticFailureDoesNotCallStyle(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	f.hook = func(stage string) error {
		if stage == "static-empty" {
			return f.failure
		}
		return nil
	}
	if _, err := ReadLinkDesktopWebControlStyleUnit(f.p, "Width"); err != f.failure || len(f.seen) != 0 {
		t.Fatal(err, f.seen)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "static-empty")
}
func TestDesktopWebStyleReadonlyIncrementControlBindingFillsOwnerCallbacks(t *testing.T) {
	trace := []string{}
	web := LinkDesktopWebControlRenderSteps{
		Boolean: func(control any, property string) (bool, error) {
			if control != "control" || property != "ControlStyleCreated" {
				t.Fatal(control, property)
			}
			trace = append(trace, "created")
			return true, nil
		},
		ControlStyle: func(control any) (any, error) {
			if control != "control" {
				t.Fatal(control)
			}
			trace = append(trace, "style")
			return "style-owner", nil
		},
	}
	p := LinkDesktopWebControlStyleReadonlyControlSteps(LinkDesktopWebControlStyleReadonlySteps{Control: "control", StyleBorderStyle: func(style any) (int32, error) {
		if style != "style-owner" {
			t.Fatal(style)
		}
		return 4, nil
	}}, web)
	if value, err := ReadLinkDesktopWebControlBorderStyle(p); err != nil || value != 4 || !reflect.DeepEqual(trace, []string{"created", "style"}) {
		t.Fatal(value, err, trace)
	}
}
func TestDesktopWebStyleReadonlyIncrementControlBindingPreservesExplicitAdapters(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	p := LinkDesktopWebControlStyleReadonlyControlSteps(f.p, LinkDesktopWebControlRenderSteps{Boolean: func(any, string) (bool, error) { t.Fatal("raw created replaced"); return true, nil }, ControlStyle: func(any) (any, error) { t.Fatal("raw style replaced"); return nil, nil }})
	if _, err := ReadLinkDesktopWebControlStyleUnit(p, "Width"); err != nil {
		t.Fatal(err)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "static-empty")
}

// The following composition uses active Style getters, with synthetic boxes.
func TestDesktopWebStyleReadonlyIncrementActualStyleUnitChain(t *testing.T) {
	for property, mask := range map[string]int32{"BorderWidth": 32, "Height": 128, "Width": 256} {
		f := desktopWebStyleReadonlyIncrementNew()
		s := desktopStyleReadonlyIncrementNew()
		f.created = true
		f.style = s.owner
		s.owner.bits = mask
		unit := &desktopStyleReadonlyIncrementUnit{name: property}
		s.owner.state[property] = unit
		p := LinkDesktopWebControlStyleReadonlyStyleSteps(f.p, s.p)
		if value, err := ReadLinkDesktopWebControlStyleUnit(p, property); err != nil || value != unit {
			t.Fatal(property, value, err)
		}
		desktopWebStyleReadonlyIncrementTrace(t, f, "created", "style")
		desktopStyleReadonlyIncrementTrace(t, s, "bits", "state", "item:"+property, "unbox-unit")
	}
}
func TestDesktopWebStyleReadonlyIncrementActualStyleBorderChain(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	s := desktopStyleReadonlyIncrementNew()
	f.created = true
	f.style = s.owner
	s.owner.bits = 64
	s.owner.state["BorderStyle"] = desktopStyleReadonlyIncrementBorder(7)
	p := LinkDesktopWebControlStyleReadonlyStyleSteps(f.p, s.p)
	if value, err := ReadLinkDesktopWebControlBorderStyle(p); err != nil || value != 7 {
		t.Fatal(value, err)
	}
	desktopStyleReadonlyIncrementTrace(t, s, "bits", "state", "item:BorderStyle", "unbox-border")
}
func TestDesktopWebStyleReadonlyIncrementActualStyleUnboxErrorNeverFallsBack(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	s := desktopStyleReadonlyIncrementNew()
	f.created = true
	f.style = s.owner
	s.owner.bits = 256
	s.owner.state["Width"] = "wrong Unit box"
	p := LinkDesktopWebControlStyleReadonlyStyleSteps(f.p, s.p)
	if _, err := ReadLinkDesktopWebControlStyleUnit(p, "Width"); err != s.failure {
		t.Fatal(err)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "style")
	desktopStyleReadonlyIncrementTrace(t, s, "bits", "state", "item:Width", "unbox-unit")
}
func TestDesktopWebStyleReadonlyIncrementCallvirtNullFailsBeforeStyleBody(t *testing.T) {
	for _, border := range []bool{false, true} {
		f := desktopWebStyleReadonlyIncrementNew()
		s := desktopStyleReadonlyIncrementNew()
		f.created = true
		f.style = nil
		p := LinkDesktopWebControlStyleReadonlyStyleSteps(f.p, s.p)
		var err error
		if border {
			_, err = ReadLinkDesktopWebControlBorderStyle(p)
		} else {
			_, err = ReadLinkDesktopWebControlStyleUnit(p, "Width")
		}
		var exception *LinkDesktopHtmlTextWriterException
		if !errors.As(err, &exception) || exception.Kind != "NullReferenceException" || len(s.trace) != 0 {
			t.Fatal(err, s.trace)
		}
		desktopWebStyleReadonlyIncrementTrace(t, f, "created", "style")
	}
}
func TestDesktopWebStyleReadonlyIncrementStyleBindingSharesMissingStaticProvider(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	s := desktopStyleReadonlyIncrementNew()
	f.p.UnitEmpty = nil
	p := LinkDesktopWebControlStyleReadonlyStyleSteps(f.p, s.p)
	if value, err := ReadLinkDesktopWebControlStyleUnit(p, "Width"); err != nil || value != s.empty {
		t.Fatal(value, err)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created")
	desktopStyleReadonlyIncrementTrace(t, s, "static-empty")
}
func TestDesktopWebStyleReadonlyIncrementInt32BaseReaderPreservesOtherProperties(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	f.created = true
	f.border = 9
	fallbackCalls := 0
	read := LinkDesktopWebControlStyleReadonlyInt32Reader(f.p, func(control any, property string) (int32, error) {
		if control != "other" || property != "TabIndex" {
			t.Fatal(control, property)
		}
		fallbackCalls++
		return -32768, nil
	})
	if value, err := read("control", "BorderStyle"); err != nil || value != 9 || fallbackCalls != 0 {
		t.Fatal(value, err)
	}
	if value, err := read("other", "TabIndex"); err != nil || value != -32768 || fallbackCalls != 1 {
		t.Fatal(value, err)
	}
}
func TestDesktopWebStyleReadonlyIncrementRenderBindingPreservesVirtualProviders(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	web := LinkDesktopWebControlRenderSteps{Unit: func(any, string) (any, error) { return "derived-unit", nil }, Int32: func(any, string) (int32, error) { return 123, nil }}
	web = LinkDesktopWebControlStyleReadonlyRenderSteps(web, f.p)
	if value, err := web.Unit("derived", "Width"); err != nil || value != "derived-unit" {
		t.Fatal(value, err)
	}
	if value, err := web.Int32("derived", "BorderStyle"); err != nil || value != 123 || len(f.trace) != 0 {
		t.Fatal(value, err, f.trace)
	}
}
func TestDesktopWebStyleReadonlyIncrementRenderBindingForwardsControlAndKeepsTemplate(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	template := f.p
	template.Control = "template"
	web := LinkDesktopWebControlStyleReadonlyRenderSteps(LinkDesktopWebControlRenderSteps{}, template)
	if value, err := web.Unit("control", "Width"); err != nil || value != f.empty || template.Control != "template" {
		t.Fatal(value, err)
	}
	if value, err := web.Int32("control", "BorderStyle"); err != nil || value != 0 {
		t.Fatal(value, err)
	}
}

// Active WebControl inline helper composes with the new base-property readers.
func TestDesktopWebStyleReadonlyIncrementActualInlineNeverCreatesUncreatedStyle(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	web := desktopWebControlIncrementFixtureNew()
	web.p.Unit = nil
	web.p.Int32 = nil
	web.p.UnitIsEmpty = func(unit any) (bool, error) { return unit == f.empty, nil }
	web.p = LinkDesktopWebControlStyleReadonlyRenderSteps(web.p, f.p)
	if err := AddLinkDesktopWebControlDisplayInlineBlock(web.p); err != nil || len(web.writes) != 0 || len(f.seen) != 0 {
		t.Fatal(err, web.writes, f.seen)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "created", "static-empty", "created", "static-empty", "created", "static-empty")
}
func TestDesktopWebStyleReadonlyIncrementActualInlineUsesWidthAfterOtherDefaults(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	web := desktopWebControlIncrementFixtureNew()
	f.created = true
	f.values["BorderWidth"], f.values["Height"], f.values["Width"] = f.empty, f.empty, &desktopWebStyleReadonlyIncrementToken{name: "185px"}
	web.p.Unit = nil
	web.p.Int32 = nil
	web.p.UnitIsEmpty = func(unit any) (bool, error) { return unit == f.empty, nil }
	web.p = LinkDesktopWebControlStyleReadonlyRenderSteps(web.p, f.p)
	if err := AddLinkDesktopWebControlDisplayInlineBlock(web.p); err != nil || len(web.writes) != 1 || web.writes[0].key != 18 || web.writes[0].value.String() != "inline-block" {
		t.Fatal(err, web.writes)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "style", "border", "created", "style", "unit:BorderWidth", "created", "style", "unit:Height", "created", "style", "unit:Width")
}
func TestDesktopWebStyleReadonlyIncrementActualInlineBorderShortCircuitsUnits(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	web := desktopWebControlIncrementFixtureNew()
	f.created = true
	f.border = 1
	web.p.Unit = nil
	web.p.Int32 = nil
	web.p = LinkDesktopWebControlStyleReadonlyRenderSteps(web.p, f.p)
	if err := AddLinkDesktopWebControlDisplayInlineBlock(web.p); err != nil || len(web.writes) != 1 {
		t.Fatal(err, web.writes)
	}
	desktopWebStyleReadonlyIncrementTrace(t, f, "created", "style", "border")
}
func TestDesktopWebStyleReadonlyIncrementActualLegacyGateDoesNotReadStyle(t *testing.T) {
	f := desktopWebStyleReadonlyIncrementNew()
	web := desktopWebControlIncrementFixtureNew()
	web.booleans["RequiresLegacyRendering"], web.booleans["EnableLegacyRendering"] = true, true
	web.p.Unit = nil
	web.p.Int32 = nil
	web.p = LinkDesktopWebControlStyleReadonlyRenderSteps(web.p, f.p)
	if err := AddLinkDesktopWebControlDisplayInlineBlock(web.p); err != nil || len(f.trace) != 0 || len(web.writes) != 0 {
		t.Fatal(err, f.trace, web.writes)
	}
}
func TestDesktopWebStyleReadonlyIncrementMissingHostsRemainPending(t *testing.T) {
	if _, err := ReadLinkDesktopWebControlStyleUnit(LinkDesktopWebControlStyleReadonlySteps{}, "Width"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := ReadLinkDesktopWebControlBorderStyle(LinkDesktopWebControlStyleReadonlySteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	read := LinkDesktopWebControlStyleReadonlyInt32Reader(LinkDesktopWebControlStyleReadonlySteps{}, nil)
	if _, err := read(nil, "TabIndex"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
