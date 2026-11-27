package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopTextBoxValueIncrementEnum struct{ value int32 }
type desktopTextBoxValueIncrementFixture struct {
	p       LinkDesktopTextBoxValueReadonlySteps
	owner   any
	state   any
	values  map[string]any
	trace   []string
	failure error
	hook    func(string) error
}

func (f *desktopTextBoxValueIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}

// Distinct synthetic boxes expose enum and Int32 ownership in SOURCE traces.
func desktopTextBoxValueIncrementNew(t *testing.T) *desktopTextBoxValueIncrementFixture {
	t.Helper()
	f := &desktopTextBoxValueIncrementFixture{owner: "control", state: &struct{ tag int }{1}, values: map[string]any{}, failure: errors.New("synthetic textbox value failure")}
	f.p = LinkDesktopTextBoxValueReadonlySteps{
		Control: f.owner,
		ViewState: func(owner any) (any, error) {
			if owner != f.owner {
				t.Fatal(owner, f.owner)
			}
			return f.state, f.step("viewstate")
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			if state != f.state {
				t.Fatal(state, f.state)
			}
			return f.values[key.String()], f.step("item:" + key.String())
		},
		UnboxInt32: func(value any) (int32, error) {
			if err := f.step("unbox-int"); err != nil {
				return 9, err
			}
			result, ok := value.(int32)
			if !ok {
				return 0, f.failure
			}
			return result, nil
		},
		UnboxAutoCompleteType: func(value any) (int32, error) {
			if err := f.step("unbox-auto"); err != nil {
				return 9, err
			}
			result, ok := value.(desktopTextBoxValueIncrementEnum)
			if !ok {
				return 0, f.failure
			}
			return result.value, nil
		},
		UnboxBoolean: func(value any) (bool, error) {
			if err := f.step("unbox-bool"); err != nil {
				return true, err
			}
			result, ok := value.(bool)
			if !ok {
				return false, f.failure
			}
			return result, nil
		},
	}
	return f
}

func desktopTextBoxValueIncrementRender(t *testing.T, f *desktopStandardTextBoxIncrementFixture, properties *desktopTextBoxValueIncrementFixture) (LinkDesktopStandardTextBoxRenderSteps, *LinkDesktopHtmlTextWriter, *legacy.Text) {
	t.Helper()
	w, output := desktopHtmlContentIncrementActualWriter(t)
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	p := LinkDesktopTextBoxValueRenderSteps(f.p, LinkDesktopTextBoxValueBaseSlots(properties.p))
	p.Writer, p.Output = w, LinkDesktopHtmlTextWriterStandardOutput()
	return p, w, output
}

func TestDesktopTextBoxValueIncrementFourNumericNullDefaults(t *testing.T) {
	for _, property := range []string{"Columns", "Rows", "MaxLength", "AutoCompleteType"} {
		f := desktopTextBoxValueIncrementNew(t)
		value, err := ReadLinkDesktopTextBoxValueInt32(f.p, property)
		if err != nil || value != 0 || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:" + property}) {
			t.Fatal(property, value, err, f.trace)
		}
	}
}

func TestDesktopTextBoxValueIncrementSignedDimensionsNotClamped(t *testing.T) {
	for _, property := range []string{"Columns", "Rows", "MaxLength"} {
		for _, value := range []int32{-2147483648, -1, 0, 1, 2147483647} {
			f := desktopTextBoxValueIncrementNew(t)
			f.values[property] = value
			if actual, err := ReadLinkDesktopTextBoxValueInt32(f.p, property); err != nil || actual != value || f.trace[len(f.trace)-1] != "unbox-int" {
				t.Fatal(property, value, actual, err, f.trace)
			}
		}
	}
}

func TestDesktopTextBoxValueIncrementUnknownEnumValueRetained(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	f.values["AutoCompleteType"] = desktopTextBoxValueIncrementEnum{999}
	if value, err := ReadLinkDesktopTextBoxValueInt32(f.p, "AutoCompleteType"); err != nil || value != 999 || f.trace[len(f.trace)-1] != "unbox-auto" {
		t.Fatal(value, err, f.trace)
	}
}

func TestDesktopTextBoxValueIncrementBoxedInt32IsNotBoxedAutoCompleteEnum(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	f.values["AutoCompleteType"] = int32(0)
	if value, err := ReadLinkDesktopTextBoxValueInt32(f.p, "AutoCompleteType"); value != 0 || err != f.failure || f.trace[len(f.trace)-1] != "unbox-auto" {
		t.Fatal(value, err, f.trace)
	}
}

func TestDesktopTextBoxValueIncrementWrongDimensionBoxDoesNotCoerce(t *testing.T) {
	for _, value := range []any{int(1), int64(1), "1", true, desktopTextBoxValueIncrementEnum{1}} {
		f := desktopTextBoxValueIncrementNew(t)
		f.values["Columns"] = value
		if _, err := ReadLinkDesktopTextBoxValueInt32(f.p, "Columns"); err != f.failure {
			t.Fatal(value, err)
		}
	}
}

func TestDesktopTextBoxValueIncrementWrapNullTrueAndBoxedFalse(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	if value, err := ReadLinkDesktopTextBoxWrap(f.p); err != nil || !value || len(f.trace) != 2 {
		t.Fatal(value, err, f.trace)
	}
	f.values["Wrap"] = false
	if value, err := ReadLinkDesktopTextBoxWrap(f.p); err != nil || value || f.trace[len(f.trace)-1] != "unbox-bool" {
		t.Fatal(value, err, f.trace)
	}
}

func TestDesktopTextBoxValueIncrementWrapWrongBoxDoesNotUseTrueDefault(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	f.values["Wrap"] = int32(0)
	if value, err := ReadLinkDesktopTextBoxWrap(f.p); value || err != f.failure {
		t.Fatal(value, err)
	}
}

func TestDesktopTextBoxValueIncrementNullValuesDoNotRequireUnboxes(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	f.p.UnboxInt32, f.p.UnboxAutoCompleteType, f.p.UnboxBoolean = nil, nil, nil
	for _, property := range []string{"Columns", "AutoCompleteType"} {
		if value, err := ReadLinkDesktopTextBoxValueInt32(f.p, property); value != 0 || err != nil {
			t.Fatal(property, value, err)
		}
	}
	if value, err := ReadLinkDesktopTextBoxWrap(f.p); err != nil || !value {
		t.Fatal(value, err)
	}
	f.values["AutoCompleteType"] = desktopTextBoxValueIncrementEnum{0}
	if _, err := ReadLinkDesktopTextBoxValueInt32(f.p, "AutoCompleteType"); err == nil {
		t.Fatal("nonnull enum skipped missing unbox")
	}
}

func TestDesktopTextBoxValueIncrementNullStateReachesItem(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	f.state = nil
	f.p.StateItem = func(state any, key legacy.Text) (any, error) {
		if state != nil || key.String() != "Rows" {
			t.Fatal(state, key)
		}
		return nil, f.failure
	}
	if _, err := ReadLinkDesktopTextBoxValueInt32(f.p, "Rows"); err != f.failure {
		t.Fatal(err)
	}
}

func TestDesktopTextBoxValueIncrementMissingStateProvidersRemainPending(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	p := f.p
	p.ViewState = nil
	if _, err := ReadLinkDesktopTextBoxValueInt32(p, "Columns"); err == nil || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
	p = f.p
	p.StateItem = nil
	if _, err := ReadLinkDesktopTextBoxWrap(p); err == nil || !reflect.DeepEqual(f.trace, []string{"viewstate"}) {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopTextBoxValueIncrementErrorsStopAndDiscardReturnedValue(t *testing.T) {
	for _, stage := range []string{"viewstate", "item:Rows", "unbox-int"} {
		f := desktopTextBoxValueIncrementNew(t)
		f.values["Rows"] = int32(3)
		f.hook = func(actual string) error {
			if actual == stage {
				return f.failure
			}
			return nil
		}
		if value, err := ReadLinkDesktopTextBoxValueInt32(f.p, "Rows"); value != 0 || err != f.failure || f.trace[len(f.trace)-1] != stage {
			t.Fatal(value, err, f.trace)
		}
	}
}

func TestDesktopTextBoxValueIncrementFreshStateAndValuesEachCall(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	f.values["Columns"] = int32(2)
	if value, err := ReadLinkDesktopTextBoxValueInt32(f.p, "Columns"); err != nil || value != 2 {
		t.Fatal(value, err)
	}
	f.state = &struct{ tag int }{2}
	f.values["Columns"] = int32(7)
	if value, err := ReadLinkDesktopTextBoxValueInt32(f.p, "Columns"); err != nil || value != 7 || len(f.trace) != 6 {
		t.Fatal(value, err, f.trace)
	}
}

func TestDesktopTextBoxValueIncrementUnsupportedPropertyDoesNotReadState(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	if _, err := ReadLinkDesktopTextBoxValueInt32(f.p, "TextMode"); err == nil || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopTextBoxValueIncrementResolvedVirtualSlotsHavePriority(t *testing.T) {
	owner := &struct{ tag int }{1}
	slots := LinkDesktopTextBoxValueSlots{
		Columns: func(actual any) (int32, error) {
			if actual != owner {
				t.Fatal(actual)
			}
			return 17, nil
		},
		Wrap: func(actual any) (bool, error) {
			if actual != owner {
				t.Fatal(actual)
			}
			return false, nil
		},
	}
	if value, err := LinkDesktopTextBoxValueInt32Reader(slots, nil)(owner, "Columns"); err != nil || value != 17 {
		t.Fatal(value, err)
	}
	if value, err := LinkDesktopTextBoxValueBooleanReader(slots, nil)(owner, "Wrap"); err != nil || value {
		t.Fatal(value, err)
	}
}

func TestDesktopTextBoxValueIncrementMissingSlotsPreserveModeAndOtherFlags(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"], f.ints["Columns"], f.booleans["Wrap"] = 2, 7, false
	p := LinkDesktopTextBoxValueRenderSteps(f.p, LinkDesktopTextBoxValueSlots{})
	if value, err := p.Int32("control", "TextMode"); err != nil || value != 2 {
		t.Fatal(value, err)
	}
	if value, err := p.Int32("control", "Columns"); err != nil || value != 7 {
		t.Fatal(value, err)
	}
	if value, err := p.Boolean("control", "Wrap"); err != nil || value {
		t.Fatal(value, err)
	}
	if value, err := p.Boolean("control", "Enabled"); err != nil || !value {
		t.Fatal(value, err)
	}
}

func TestDesktopTextBoxValueIncrementUnresolvedSlotsDoNotDefault(t *testing.T) {
	if _, err := LinkDesktopTextBoxValueInt32Reader(LinkDesktopTextBoxValueSlots{}, nil)("actual", "Columns"); err == nil {
		t.Fatal("unknown virtual numeric getter defaulted")
	}
	if _, err := LinkDesktopTextBoxValueBooleanReader(LinkDesktopTextBoxValueSlots{}, nil)("actual", "Wrap"); err == nil {
		t.Fatal("unknown virtual Wrap defaulted")
	}
}

func TestDesktopTextBoxValueIncrementBaseSlotsAreLazyAndRebindOwner(t *testing.T) {
	f := desktopTextBoxValueIncrementNew(t)
	slots := LinkDesktopTextBoxValueBaseSlots(f.p)
	if len(f.trace) != 0 {
		t.Fatal("factory read state")
	}
	for _, owner := range []any{&struct{ tag int }{1}, &struct{ tag int }{2}} {
		f.owner = owner
		if value, err := slots.Wrap(owner); err != nil || !value || f.p.Control != "control" {
			t.Fatal(value, err, f.p.Control)
		}
	}
}

func TestDesktopTextBoxValueIncrementModernMultilineUsesRenderDefaults(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	properties := desktopTextBoxValueIncrementNew(t)
	p, w, output := desktopTextBoxValueIncrementRender(t, f, properties)
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderBeginTag(85); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderEndTag(); err != nil || !strings.Contains(output.String(), "<textarea") || !strings.Contains(output.String(), "rows=\"2\"") || !strings.Contains(output.String(), "cols=\"20\"") || strings.Contains(output.String(), "wrap=\"off\"") {
		t.Fatal(err, output.String())
	}
	if value, err := ReadLinkDesktopTextBoxValueInt32(properties.p, "Rows"); err != nil || value != 0 {
		t.Fatal("render defaults changed getter state", value, err)
	}
}

func TestDesktopTextBoxValueIncrementLegacyMultilineOmitsZeroDimensions(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"], f.booleans["EnableLegacyRendering"] = 1, true
	properties := desktopTextBoxValueIncrementNew(t)
	p, w, _ := desktopTextBoxValueIncrementRender(t, f, properties)
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil || w.attrCount != 1 || w.attrList[0].name.String() != "name" {
		t.Fatal(err, w.attrCount, w.attrList)
	}
}

func TestDesktopTextBoxValueIncrementNegativeMultilineNotReplacedByDefaults(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	properties := desktopTextBoxValueIncrementNew(t)
	properties.values["Rows"], properties.values["Columns"], properties.values["Wrap"] = int32(-4), int32(-5), false
	p, w, output := desktopTextBoxValueIncrementRender(t, f, properties)
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderBeginTag(85); err != nil || strings.Contains(output.String(), "rows=") || strings.Contains(output.String(), "cols=") || !strings.Contains(output.String(), "wrap=\"off\"") {
		t.Fatal(err, output.String())
	}
}

func TestDesktopTextBoxValueIncrementSingleLineUsesSizeAndMaxLengthNotRowsOrWrap(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	properties := desktopTextBoxValueIncrementNew(t)
	properties.values["Columns"], properties.values["MaxLength"] = int32(7), int32(12)
	properties.values["Rows"], properties.values["Wrap"], properties.values["AutoCompleteType"] = "invalid-unused", int32(0), desktopTextBoxValueIncrementEnum{0}
	p, w, output := desktopTextBoxValueIncrementRender(t, f, properties)
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil {
		t.Fatal(err, properties.trace)
	}
	if err := w.RenderBeginTag(47); err != nil || !strings.Contains(output.String(), "<input") || !strings.Contains(output.String(), "maxlength=\"12\"") || !strings.Contains(output.String(), "size=\"7\"") {
		t.Fatal(err, output.String())
	}
	trace := strings.Join(properties.trace, ",")
	if strings.Contains(trace, "item:Rows") || strings.Contains(trace, "item:Wrap") || !strings.Contains(trace, "unbox-auto") {
		t.Fatal(properties.trace)
	}
}

func TestDesktopTextBoxValueIncrementMultilineSkipsUnusedAutoAndMaxLength(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	properties := desktopTextBoxValueIncrementNew(t)
	properties.values["AutoCompleteType"], properties.values["MaxLength"] = int32(0), "wrong-int"
	p := LinkDesktopTextBoxValueRenderSteps(f.p, LinkDesktopTextBoxValueBaseSlots(properties.p))
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil || strings.Contains(strings.Join(properties.trace, ","), "item:AutoCompleteType") || strings.Contains(strings.Join(properties.trace, ","), "item:MaxLength") {
		t.Fatal(err, properties.trace)
	}
}

func TestDesktopTextBoxValueIncrementRowsFailureKeepsQueuedNameOnly(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	properties := desktopTextBoxValueIncrementNew(t)
	properties.values["Rows"] = true
	p, w, output := desktopTextBoxValueIncrementRender(t, f, properties)
	if err := AddLinkDesktopTextBoxAttributes(p); err != properties.failure || w.attrCount != 1 || w.attrList[0].name.String() != "name" || len(*output) != 0 || strings.Contains(strings.Join(properties.trace, ","), "item:Columns") {
		t.Fatal(err, w.attrCount, *output, properties.trace)
	}
}

func TestDesktopTextBoxValueIncrementColumnsFailureKeepsPreviouslyQueuedRows(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	properties := desktopTextBoxValueIncrementNew(t)
	properties.values["Rows"], properties.values["Columns"] = int32(3), "wrong-int"
	p, w, _ := desktopTextBoxValueIncrementRender(t, f, properties)
	if err := AddLinkDesktopTextBoxAttributes(p); err != properties.failure || w.attrCount != 2 || w.attrList[1].name.String() != "rows" || w.attrList[1].value.String() != "3" || strings.Contains(strings.Join(properties.trace, ","), "item:Wrap") {
		t.Fatal(err, w.attrCount, w.attrList, properties.trace)
	}
}

func TestDesktopTextBoxValueIncrementDerivedWrapDoesNotReadBaseState(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	properties := desktopTextBoxValueIncrementNew(t)
	properties.values["Wrap"] = int32(0)
	slots := LinkDesktopTextBoxValueBaseSlots(properties.p)
	slots.Wrap = func(owner any) (bool, error) {
		if owner != "control" {
			t.Fatal(owner)
		}
		return false, nil
	}
	p := LinkDesktopTextBoxValueRenderSteps(f.p, slots)
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil || f.added[39].String() != "off" || strings.Contains(strings.Join(properties.trace, ","), "item:Wrap") {
		t.Fatal(err, f.added, properties.trace)
	}
}

func TestDesktopTextBoxValueIncrementCachedRenderModeAndFreshTagModeRemainDistinct(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	properties := desktopTextBoxValueIncrementNew(t)
	properties.hook = func(stage string) error {
		if stage == "item:Rows" {
			f.ints["TextMode"] = 0
		}
		return nil
	}
	p := LinkDesktopTextBoxValueRenderSteps(f.p, LinkDesktopTextBoxValueBaseSlots(properties.p))
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil || f.added[25].String() != "2" || f.added[11].String() != "20" {
		t.Fatal(err, f.added)
	}
	if tag, err := ReadLinkDesktopTextBoxTagKey(p); err != nil || tag != 47 {
		t.Fatal(tag, err)
	}
}
