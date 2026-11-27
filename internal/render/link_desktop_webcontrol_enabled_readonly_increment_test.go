package render

import (
	"errors"
	"reflect"
	"testing"
)

type desktopWebEnabledIncrementFixture struct {
	p       LinkDesktopWebControlEnabledReadonlySteps
	flags   map[string]bool
	parents map[string]any
	trace   []string
	failure error
	failAt  string
}

func (f *desktopWebEnabledIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func desktopWebEnabledIncrementNew(t *testing.T) *desktopWebEnabledIncrementFixture {
	t.Helper()
	f := &desktopWebEnabledIncrementFixture{flags: map[string]bool{}, parents: map[string]any{}, failure: errors.New("synthetic raw Control field failure")}
	f.p = LinkDesktopWebControlEnabledReadonlySteps{
		Control: "self",
		ControlFlag: func(control any, mask int32) (bool, error) {
			if mask != 524288 {
				t.Fatal(mask)
			}
			if control == nil {
				return false, f.failure
			}
			name := control.(string)
			return f.flags[name], f.step("flag:" + name)
		},
		Parent: func(control any) (any, error) {
			name := control.(string)
			return f.parents[name], f.step("parent:" + name)
		},
	}
	return f
}

func TestDesktopWebEnabledIncrementEnabledInvertsOnlyOwnRawBit(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		f := desktopWebEnabledIncrementNew(t)
		f.flags["self"], f.parents["self"] = disabled, "disabled-parent"
		f.flags["disabled-parent"] = true
		if enabled, err := ReadLinkDesktopWebControlEnabled(f.p); enabled == disabled || err != nil || !reflect.DeepEqual(f.trace, []string{"flag:self"}) {
			t.Fatal(disabled, enabled, err, f.trace)
		}
	}
}

func TestDesktopWebEnabledIncrementIsEnabledScansAllControlAncestors(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.parents["self"], f.parents["plain-Control"] = "plain-Control", "root"
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); !enabled || err != nil || !reflect.DeepEqual(f.trace, []string{"flag:self", "parent:self", "flag:plain-Control", "parent:plain-Control", "flag:root", "parent:root"}) {
		t.Fatal(enabled, err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementPlainControlAncestorRawBitDisables(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.parents["self"], f.flags["plain-Control"] = "plain-Control", true
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); enabled || err != nil || !reflect.DeepEqual(f.trace, []string{"flag:self", "parent:self", "flag:plain-Control"}) {
		t.Fatal(enabled, err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementSelfDisabledSkipsParentProvider(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.flags["self"], f.p.Parent = true, nil
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); enabled || err != nil || !reflect.DeepEqual(f.trace, []string{"flag:self"}) {
		t.Fatal(enabled, err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementNullStartIsEnabledBodyDoesNotReadProviders(t *testing.T) {
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(LinkDesktopWebControlEnabledReadonlySteps{}); !enabled || err != nil {
		t.Fatal(enabled, err)
	}
}

func TestDesktopWebEnabledIncrementEnabledNullFieldReadUsesHostFailure(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.p.Control = nil
	if enabled, err := ReadLinkDesktopWebControlEnabled(f.p); enabled || err != f.failure {
		t.Fatal(enabled, err)
	}
}

func TestDesktopWebEnabledIncrementFlagAndParentFailuresStopTraversal(t *testing.T) {
	stages := []string{"flag:self", "parent:self", "flag:parent", "parent:parent"}
	for i, stage := range stages {
		f := desktopWebEnabledIncrementNew(t)
		f.parents["self"], f.failAt = "parent", stage
		if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); enabled || err != f.failure || !reflect.DeepEqual(f.trace, stages[:i+1]) {
			t.Fatal(stage, enabled, err, f.trace)
		}
	}
}

func TestDesktopWebEnabledIncrementEnabledFlagErrorIsNotTrueDefault(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.failAt = "flag:self"
	if enabled, err := ReadLinkDesktopWebControlEnabled(f.p); enabled || err != f.failure {
		t.Fatal(enabled, err)
	}
}

func TestDesktopWebEnabledIncrementMissingFlagIsPending(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.p.ControlFlag = nil
	if _, err := ReadLinkDesktopWebControlEnabled(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := ReadLinkDesktopWebControlIsEnabled(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopWebEnabledIncrementMissingParentPendingAfterClearOwnFlag(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.p.Parent = nil
	if _, err := ReadLinkDesktopWebControlIsEnabled(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || !reflect.DeepEqual(f.trace, []string{"flag:self"}) {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementRepeatedControlNotDeduplicated(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	reads := 0
	f.p.Parent = func(control any) (any, error) {
		if control != "self" {
			t.Fatal(control)
		}
		reads++
		if err := f.step("parent:self"); err != nil {
			return nil, err
		}
		if reads == 1 {
			return "self", nil
		}
		return nil, nil
	}
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); !enabled || err != nil || !reflect.DeepEqual(f.trace, []string{"flag:self", "parent:self", "flag:self", "parent:self"}) {
		t.Fatal(enabled, err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementParentMutationChangesNextRawFlagRead(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.p.Parent = func(control any) (any, error) {
		f.flags["self"] = true
		return "self", f.step("parent:self")
	}
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); enabled || err != nil || !reflect.DeepEqual(f.trace, []string{"flag:self", "parent:self", "flag:self"}) {
		t.Fatal(enabled, err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementEveryInvocationReadsFreshFlagsAndParents(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); !enabled || err != nil {
		t.Fatal(enabled, err)
	}
	f.parents["self"], f.flags["parent"] = "parent", true
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); enabled || err != nil || len(f.trace) != 5 {
		t.Fatal(enabled, err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementRequiresLegacyBaseReturnsFalseWithoutOwnerRead(t *testing.T) {
	if ReadLinkDesktopWebControlRequiresLegacyRendering() {
		t.Fatal("base legacy getter")
	}
	slots := LinkDesktopWebControlEnabledBaseSlots(LinkDesktopWebControlEnabledReadonlySteps{})
	if legacy, err := slots.RequiresLegacyRendering(nil); legacy || err != nil {
		t.Fatal(legacy, err)
	}
}

func TestDesktopWebEnabledIncrementBaseEnabledSlotUsesActualOwner(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.flags["actual"] = true
	slots := LinkDesktopWebControlEnabledBaseSlots(f.p)
	if enabled, err := slots.Enabled("actual"); enabled || err != nil || f.p.Control != "self" || !reflect.DeepEqual(f.trace, []string{"flag:actual"}) {
		t.Fatal(enabled, err, f.p.Control, f.trace)
	}
}

func TestDesktopWebEnabledIncrementVirtualEnabledOverrideDoesNotChangeIsEnabled(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	calls := 0
	slots := LinkDesktopWebControlEnabledSlots{Enabled: func(any) (bool, error) { calls++; return false, nil }}
	reader := LinkDesktopWebControlEnabledBooleanReader(f.p, slots, nil)
	if enabled, err := reader("self", "Enabled"); enabled || err != nil {
		t.Fatal(enabled, err)
	}
	if enabled, err := reader("self", "IsEnabled"); !enabled || err != nil || calls != 1 {
		t.Fatal(enabled, err, calls)
	}
}

func TestDesktopWebEnabledIncrementVirtualParentOverridesStoredTraversal(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.flags["derived-parent"] = true
	f.p.Parent = func(owner any) (any, error) { return "derived-parent", f.step("virtual-parent") }
	if enabled, err := ReadLinkDesktopWebControlIsEnabled(f.p); enabled || err != nil || !reflect.DeepEqual(f.trace, []string{"flag:self", "virtual-parent", "flag:derived-parent"}) {
		t.Fatal(enabled, err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementNonvirtualIsEnabledNeverUsesAggregateFallback(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	reader := LinkDesktopWebControlEnabledBooleanReader(f.p, LinkDesktopWebControlEnabledSlots{}, func(any, string) (bool, error) { t.Fatal("virtual IsEnabled fallback"); return false, nil })
	if enabled, err := reader("self", "IsEnabled"); !enabled || err != nil || len(f.trace) != 2 {
		t.Fatal(enabled, err, f.trace)
	}
}

func TestDesktopWebEnabledIncrementNonvirtualIsEnabledFailureNeverFallsBack(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	f.failAt = "flag:self"
	reader := LinkDesktopWebControlEnabledBooleanReader(f.p, LinkDesktopWebControlEnabledSlots{}, func(any, string) (bool, error) { t.Fatal("fallback"); return true, nil })
	if enabled, err := reader("self", "IsEnabled"); enabled || err != f.failure {
		t.Fatal(enabled, err)
	}
}

func TestDesktopWebEnabledIncrementVirtualSlotsWinAndFailuresNeverFallBack(t *testing.T) {
	failure := errors.New("synthetic virtual enabled failure")
	for _, property := range []string{"Enabled", "RequiresLegacyRendering"} {
		read := func(owner any) (bool, error) {
			if owner != "actual" {
				t.Fatal(owner)
			}
			return true, failure
		}
		slots := LinkDesktopWebControlEnabledSlots{Enabled: read, RequiresLegacyRendering: read}
		reader := LinkDesktopWebControlEnabledBooleanReader(LinkDesktopWebControlEnabledReadonlySteps{}, slots, func(any, string) (bool, error) { t.Fatal("fallback"); return false, nil })
		if value, err := reader("actual", property); !value || err != failure {
			t.Fatal(property, value, err)
		}
	}
}

func TestDesktopWebEnabledIncrementMissingVirtualSlotsKeepFallback(t *testing.T) {
	seen := []string{}
	reader := LinkDesktopWebControlEnabledBooleanReader(LinkDesktopWebControlEnabledReadonlySteps{}, LinkDesktopWebControlEnabledSlots{}, func(owner any, property string) (bool, error) {
		if owner != "actual" {
			t.Fatal(owner)
		}
		seen = append(seen, property)
		return true, nil
	})
	for _, property := range []string{"Enabled", "RequiresLegacyRendering", "AutoPostBack"} {
		if value, err := reader("actual", property); !value || err != nil {
			t.Fatal(property, value, err)
		}
	}
	if !reflect.DeepEqual(seen, []string{"Enabled", "RequiresLegacyRendering", "AutoPostBack"}) {
		t.Fatal(seen)
	}
}

func TestDesktopWebEnabledIncrementMissingVirtualSlotsAndFallbackArePending(t *testing.T) {
	reader := LinkDesktopWebControlEnabledBooleanReader(LinkDesktopWebControlEnabledReadonlySteps{}, LinkDesktopWebControlEnabledSlots{}, nil)
	for _, property := range []string{"Enabled", "RequiresLegacyRendering", "AutoPostBack"} {
		if _, err := reader(nil, property); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(property, err)
		}
	}
}

func TestDesktopWebEnabledIncrementAllBindersPreserveOwnersAndOtherProperties(t *testing.T) {
	f := desktopWebEnabledIncrementNew(t)
	slots := LinkDesktopWebControlEnabledBaseSlots(f.p)
	fallback := func(owner any, property string) (bool, error) { return property == "ReadOnly", nil }
	web := LinkDesktopWebControlEnabledRenderSteps(LinkDesktopWebControlRenderSteps{Control: "template", Writer: "writer", Boolean: fallback}, f.p, slots)
	textbox := LinkDesktopTextBoxEnabledRenderSteps(LinkDesktopStandardTextBoxRenderSteps{Control: "template", Writer: "writer", Boolean: fallback}, f.p, slots)
	button := LinkDesktopButtonEnabledRenderSteps(LinkDesktopStandardButtonRenderSteps{Control: "template", Writer: "writer", Boolean: fallback}, f.p, slots)
	list := LinkDesktopListEnabledRenderSteps(LinkDesktopStandardListRenderSteps{Control: "template", Writer: "writer", Boolean: fallback}, f.p, slots)
	for _, read := range []func(any, string) (bool, error){web.Boolean, textbox.Boolean, button.Boolean, list.Boolean} {
		if enabled, err := read("actual", "Enabled"); !enabled || err != nil {
			t.Fatal(enabled, err)
		}
		if value, err := read("actual", "ReadOnly"); !value || err != nil {
			t.Fatal(value, err)
		}
	}
	if web.Control != "template" || textbox.Control != "template" || button.Control != "template" || list.Control != "template" || web.Writer != "writer" || textbox.Writer != "writer" || button.Writer != "writer" || list.Writer != "writer" || f.p.Control != "self" {
		t.Fatal("template mutated")
	}
}

func TestDesktopWebEnabledIncrementTextBoxRendererShortCircuitsOwnDisabledBit(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	raw := desktopWebEnabledIncrementNew(t)
	raw.flags["control"] = true
	raw.p.Parent = func(any) (any, error) { t.Fatal("disabled owner parent read"); return nil, nil }
	p := LinkDesktopTextBoxEnabledRenderSteps(f.p, raw.p, LinkDesktopWebControlEnabledBaseSlots(raw.p))
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil || !reflect.DeepEqual(raw.trace, []string{"flag:control"}) {
		t.Fatal(err, raw.trace, f.trace)
	}
}

func TestDesktopWebEnabledIncrementTextBoxOwnEnabledAndAncestorDisabledRemainDistinct(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	raw := desktopWebEnabledIncrementNew(t)
	raw.parents["control"], raw.flags["plain-Control"] = "plain-Control", true
	p := LinkDesktopTextBoxEnabledRenderSteps(f.p, raw.p, LinkDesktopWebControlEnabledBaseSlots(raw.p))
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil || !reflect.DeepEqual(raw.trace, []string{"flag:control", "flag:control", "parent:control", "flag:plain-Control"}) {
		t.Fatal(err, raw.trace, f.trace)
	}
}

func TestDesktopWebEnabledIncrementWebRendererBaseEnabledIgnoresDisabledAncestor(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	raw := desktopWebEnabledIncrementNew(t)
	raw.parents["control"], raw.flags["parent"] = "parent", true
	p := LinkDesktopWebControlEnabledRenderSteps(f.p, raw.p, LinkDesktopWebControlEnabledBaseSlots(raw.p))
	if err := AddLinkDesktopWebControlAttributes(p); err != nil || len(f.writes) != 0 || !reflect.DeepEqual(raw.trace, []string{"flag:control"}) {
		t.Fatal(err, raw.trace, f.writes)
	}
}

func TestDesktopWebEnabledIncrementAncestorDisabledIntoProductionTextBoxWriter(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	raw := desktopWebEnabledIncrementNew(t)
	raw.parents["control"], raw.flags["plain-Control"] = "plain-Control", true
	slots := LinkDesktopWebControlEnabledBaseSlots(raw.p)
	textbox := LinkDesktopTextBoxEnabledRenderSteps(f.p, raw.p, slots)
	web = LinkDesktopWebControlEnabledRenderSteps(web, raw.p, slots)
	want := "<input name=\"tb_title\" type=\"text\" value=\"hello\" disabled=\"disabled\" />"
	wantTrace := []string{"flag:control", "flag:control", "parent:control", "flag:plain-Control", "flag:control"}
	if err := LinkDesktopTextBoxReadonlyTagRenderer(textbox, web)("control", w.w); err != nil || w.output.String() != want || !reflect.DeepEqual(raw.trace, wantTrace) || w.w.endTagCount != 0 {
		t.Fatal(err, w.output.String(), raw.trace, w.w.endTagCount)
	}
}

func TestDesktopWebEnabledIncrementBaseRequiresLegacyFalseSkipsLegacyModeGetter(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.p.Boolean = func(control any, property string) (bool, error) {
		if property == "EnableLegacyRendering" {
			t.Fatal("base RequiresLegacyRendering=false must skip the legacy mode getter")
		}
		return false, nil
	}
	p := LinkDesktopWebControlEnabledRenderSteps(f.p, LinkDesktopWebControlEnabledReadonlySteps{}, LinkDesktopWebControlEnabledBaseSlots(LinkDesktopWebControlEnabledReadonlySteps{}))
	if err := AddLinkDesktopWebControlDisplayInlineBlock(p); err != nil || len(f.writes) != 0 {
		t.Fatal(err, f.writes)
	}
}
