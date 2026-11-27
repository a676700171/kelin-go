package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopPostBackPropertyIncrementFixture struct {
	p       LinkDesktopPostBackPropertyReadonlySteps
	owner   any
	state   any
	values  map[string]any
	trace   []string
	failure error
	hook    func(stage string) error
}

func (f *desktopPostBackPropertyIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}

func desktopPostBackPropertyIncrementNew(t *testing.T, baseType string) *desktopPostBackPropertyIncrementFixture {
	t.Helper()
	f := &desktopPostBackPropertyIncrementFixture{owner: "control", state: &struct{ tag string }{"state"}, values: map[string]any{}, failure: errors.New("synthetic postback property failure")}
	f.p = LinkDesktopPostBackPropertyReadonlySteps{
		Control: f.owner, BaseType: baseType,
		ViewState: func(control any) (any, error) {
			if control != f.owner {
				t.Fatal("wrong actual control", control, f.owner)
			}
			return f.state, f.step("viewstate")
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			if state != f.state {
				t.Fatal("wrong actual state", state, f.state)
			}
			return f.values[key.String()], f.step("item:" + key.String())
		},
		UnboxBoolean: func(value any) (bool, error) {
			if err := f.step("unbox-bool"); err != nil {
				return true, err
			}
			boolean, ok := value.(bool)
			if !ok {
				return false, f.failure
			}
			return boolean, nil
		},
		CastString: func(value any) (legacy.Text, error) {
			if err := f.step("cast-string"); err != nil {
				return legacy.TextFromString("ignored"), err
			}
			if value == nil {
				return nil, nil
			}
			text, ok := value.(legacy.Text)
			if !ok {
				return nil, f.failure
			}
			return text, nil
		},
	}
	return f
}

func TestDesktopPostBackPropertyIncrementFiveBooleanNullDefaults(t *testing.T) {
	for _, row := range []struct {
		body, property string
		want           bool
	}{{"ListControl", "AutoPostBack", false}, {"ListControl", "CausesValidation", false}, {"TextBox", "AutoPostBack", false}, {"TextBox", "CausesValidation", false}, {"Button", "CausesValidation", true}} {
		f := desktopPostBackPropertyIncrementNew(t, row.body)
		value, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, row.property)
		if err != nil || value != row.want || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:" + row.property}) {
			t.Fatal(row, value, err, f.trace)
		}
	}
}

func TestDesktopPostBackPropertyIncrementBoxedFalseNeverUsesTrueDefault(t *testing.T) {
	for _, body := range []string{"Button", "TextBox", "ListControl"} {
		f := desktopPostBackPropertyIncrementNew(t, body)
		f.values["CausesValidation"] = false
		value, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "CausesValidation")
		if err != nil || value || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:CausesValidation", "unbox-bool"}) {
			t.Fatal(body, value, err, f.trace)
		}
	}
}

func TestDesktopPostBackPropertyIncrementBoxedTrueUsesExactUnbox(t *testing.T) {
	for _, body := range []string{"TextBox", "ListControl"} {
		f := desktopPostBackPropertyIncrementNew(t, body)
		f.values["AutoPostBack"] = true
		value, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "AutoPostBack")
		if err != nil || !value || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:AutoPostBack", "unbox-bool"}) {
			t.Fatal(body, value, err, f.trace)
		}
	}
}

func TestDesktopPostBackPropertyIncrementWrongBooleanDoesNotCoerce(t *testing.T) {
	for _, value := range []any{int32(0), "false", legacy.Text{}, &struct{}{}, []byte{1}} {
		f := desktopPostBackPropertyIncrementNew(t, "Button")
		f.values["CausesValidation"] = value
		if got, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "CausesValidation"); err != f.failure || got {
			t.Fatal(value, got, err)
		}
	}
}

func TestDesktopPostBackPropertyIncrementNullStateStillReachesItem(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "TextBox")
	f.state = nil
	f.p.StateItem = func(state any, key legacy.Text) (any, error) {
		if state != nil || key.String() != "AutoPostBack" {
			t.Fatal(state, key)
		}
		return nil, f.failure
	}
	if value, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "AutoPostBack"); err != f.failure || value {
		t.Fatal(value, err)
	}
}

func TestDesktopPostBackPropertyIncrementFreshVirtualStateEachGetter(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "TextBox")
	f.values["AutoPostBack"] = true
	first, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "AutoPostBack")
	if err != nil || !first {
		t.Fatal(first, err)
	}
	f.state = &struct{ tag string }{"replacement"}
	f.values["AutoPostBack"] = false
	second, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "AutoPostBack")
	if err != nil || second || strings.Count(strings.Join(f.trace, ","), "viewstate") != 2 {
		t.Fatal(second, err, f.trace)
	}
}

func TestDesktopPostBackPropertyIncrementNullBooleanDoesNotRequireUnbox(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "Button")
	f.p.UnboxBoolean = nil
	if value, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "CausesValidation"); err != nil || !value {
		t.Fatal(value, err)
	}
	f.values["CausesValidation"] = true
	if _, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "CausesValidation"); err == nil {
		t.Fatal("nonnull Boolean skipped missing unbox")
	}
}

func TestDesktopPostBackPropertyIncrementAllThreeGroupBodiesCastNullFirst(t *testing.T) {
	for _, body := range []string{"ListControl", "Button", "TextBox"} {
		f := desktopPostBackPropertyIncrementNew(t, body)
		text, err := ReadLinkDesktopPostBackValidationGroup(f.p)
		if err != nil || text == nil || len(text) != 0 || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:ValidationGroup", "cast-string"}) {
			t.Fatal(body, text, err, f.trace)
		}
	}
}

func TestDesktopPostBackPropertyIncrementNullGroupStillRequiresCast(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "TextBox")
	f.p.CastString = nil
	if text, err := ReadLinkDesktopPostBackValidationGroup(f.p); err == nil || text != nil {
		t.Fatal(text, err)
	}
}

func TestDesktopPostBackPropertyIncrementWrongGroupIsNotEmptyOrToString(t *testing.T) {
	for _, object := range []any{"go-string", false, int32(0), &struct{}{}, []byte{}} {
		f := desktopPostBackPropertyIncrementNew(t, "ListControl")
		f.values["ValidationGroup"] = object
		if text, err := ReadLinkDesktopPostBackValidationGroup(f.p); err != f.failure || text != nil {
			t.Fatal(object, text, err)
		}
	}
}

func TestDesktopPostBackPropertyIncrementRawGroupAndEmptyPreserved(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "Button")
	value := legacy.Text{' ', '<', '&', 0xD800, 0xDC00, 0xD800}
	f.values["ValidationGroup"] = value
	text, err := ReadLinkDesktopPostBackValidationGroup(f.p)
	if err != nil || !reflect.DeepEqual(text, value) || &text[0] != &value[0] {
		t.Fatal(text, value, err)
	}
	f.values["ValidationGroup"] = legacy.Text{}
	text, err = ReadLinkDesktopPostBackValidationGroup(f.p)
	if err != nil || text == nil || len(text) != 0 {
		t.Fatal(text, err)
	}
}

func TestDesktopPostBackPropertyIncrementErrorsStopBeforeLaterStage(t *testing.T) {
	for _, stage := range []string{"viewstate", "item:CausesValidation", "unbox-bool"} {
		f := desktopPostBackPropertyIncrementNew(t, "Button")
		f.values["CausesValidation"] = true
		f.hook = func(actual string) error {
			if actual == stage {
				return f.failure
			}
			return nil
		}
		if value, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "CausesValidation"); value || err != f.failure || f.trace[len(f.trace)-1] != stage {
			t.Fatal(stage, value, err, f.trace)
		}
	}
	f := desktopPostBackPropertyIncrementNew(t, "Button")
	f.hook = func(stage string) error {
		if stage == "cast-string" {
			return f.failure
		}
		return nil
	}
	if text, err := ReadLinkDesktopPostBackValidationGroup(f.p); text != nil || err != f.failure {
		t.Fatal(text, err)
	}
}

func TestDesktopPostBackPropertyIncrementMissingStateProvidersRemainPending(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "ListControl")
	p := f.p
	p.ViewState = nil
	if _, err := ReadLinkDesktopPostBackPropertyBoolean(p, "AutoPostBack"); err == nil || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
	p = f.p
	p.StateItem = nil
	if _, err := ReadLinkDesktopPostBackValidationGroup(p); err == nil || !reflect.DeepEqual(f.trace, []string{"viewstate"}) {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopPostBackPropertyIncrementUnsupportedBodyDoesNotReadState(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "UnknownSubclass")
	if _, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "CausesValidation"); err == nil {
		t.Fatal("guessed unknown body")
	}
	if _, err := ReadLinkDesktopPostBackValidationGroup(f.p); err == nil || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
	f.p.BaseType = "Button"
	if _, err := ReadLinkDesktopPostBackPropertyBoolean(f.p, "AutoPostBack"); err == nil || len(f.trace) != 0 {
		t.Fatal("invented Button.AutoPostBack", err, f.trace)
	}
}

func TestDesktopPostBackPropertyIncrementBaseSlotsRequireExplicitBodySelection(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "UnknownSubclass")
	slots := LinkDesktopPostBackPropertyBaseSlots(f.p)
	if slots.AutoPostBack != nil || slots.CausesValidation != nil || slots.ValidationGroup != nil || len(f.trace) != 0 {
		t.Fatal("unresolved subtype received original slots")
	}
	f.p.BaseType = "Button"
	slots = LinkDesktopPostBackPropertyBaseSlots(f.p)
	if slots.AutoPostBack != nil || slots.CausesValidation == nil || slots.ValidationGroup == nil || len(f.trace) != 0 {
		t.Fatal("Button slot shape or eager getter")
	}
}

func TestDesktopPostBackPropertyIncrementResolvedVirtualSlotsHavePriority(t *testing.T) {
	owner := &struct{}{}
	group := legacy.Text{'<', 0xD800}
	slots := LinkDesktopPostBackPropertySlots{
		AutoPostBack: func(actual any) (bool, error) {
			if actual != owner {
				t.Fatal(actual)
			}
			return true, nil
		},
		ValidationGroup: func(actual any) (legacy.Text, error) {
			if actual != owner {
				t.Fatal(actual)
			}
			return group, nil
		},
	}
	boolReader := LinkDesktopPostBackPropertyBooleanReader(slots, func(any, string) (bool, error) { t.Fatal("resolved slot fell back"); return false, nil })
	textReader := LinkDesktopPostBackPropertyTextReader(slots, func(any, string) (legacy.Text, error) { t.Fatal("resolved slot fell back"); return nil, nil })
	if value, err := boolReader(owner, "AutoPostBack"); err != nil || !value {
		t.Fatal(value, err)
	}
	if value, err := textReader(owner, "ValidationGroup"); err != nil || !reflect.DeepEqual(value, group) {
		t.Fatal(value, err)
	}
}

func TestDesktopPostBackPropertyIncrementAbsentSlotsPreserveExistingFallback(t *testing.T) {
	var trace []string
	boolean := LinkDesktopPostBackPropertyBooleanReader(LinkDesktopPostBackPropertySlots{}, func(actual any, property string) (bool, error) {
		if actual != "actual" {
			t.Fatal(actual)
		}
		trace = append(trace, property)
		return true, nil
	})
	text := LinkDesktopPostBackPropertyTextReader(LinkDesktopPostBackPropertySlots{}, func(actual any, property string) (legacy.Text, error) {
		trace = append(trace, property)
		return legacy.TextFromString("host"), nil
	})
	for _, property := range []string{"AutoPostBack", "CausesValidation", "Enabled"} {
		if value, err := boolean("actual", property); err != nil || !value {
			t.Fatal(property, value, err)
		}
	}
	for _, property := range []string{"ValidationGroup", "Text"} {
		if value, err := text("actual", property); err != nil || value.String() != "host" {
			t.Fatal(property, value, err)
		}
	}
	if !reflect.DeepEqual(trace, []string{"AutoPostBack", "CausesValidation", "Enabled", "ValidationGroup", "Text"}) {
		t.Fatal(trace)
	}
}

func TestDesktopPostBackPropertyIncrementMissingSlotsAndFallbackArePending(t *testing.T) {
	boolean := LinkDesktopPostBackPropertyBooleanReader(LinkDesktopPostBackPropertySlots{}, nil)
	text := LinkDesktopPostBackPropertyTextReader(LinkDesktopPostBackPropertySlots{}, nil)
	for _, property := range []string{"AutoPostBack", "CausesValidation", "Unknown"} {
		if _, err := boolean("actual", property); err == nil {
			t.Fatal("missing virtual Boolean defaulted", property)
		}
	}
	if _, err := text("actual", "ValidationGroup"); err == nil {
		t.Fatal("missing virtual String defaulted")
	}
}

func TestDesktopPostBackPropertyIncrementBaseSlotRebindsActualOwnerEachCall(t *testing.T) {
	f := desktopPostBackPropertyIncrementNew(t, "TextBox")
	slots := LinkDesktopPostBackPropertyBaseSlots(f.p)
	for _, owner := range []any{&struct{ tag int }{1}, &struct{ tag int }{2}} {
		f.owner = owner
		if value, err := slots.AutoPostBack(owner); err != nil || value || f.p.Control != "control" {
			t.Fatal(owner, value, err, f.p.Control)
		}
	}
}

func TestDesktopPostBackPropertyIncrementListNullDefaultsSkipPostBackOptions(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	properties := desktopPostBackPropertyIncrementNew(t, "ListControl")
	p := LinkDesktopListPostBackPropertySteps(f.p, LinkDesktopPostBackPropertyBaseSlots(properties.p))
	if err := AddLinkDesktopDropDownListAttributes(p); err != nil || len(f.options) != 0 || strings.Contains(strings.Join(f.trace, ","), "new-options") {
		t.Fatal(err, f.trace, f.options)
	}
	if !reflect.DeepEqual(properties.trace, []string{"viewstate", "item:AutoPostBack"}) {
		t.Fatal(properties.trace)
	}
}

func TestDesktopPostBackPropertyIncrementListActualStateToProductionWriter(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	properties := desktopPostBackPropertyIncrementNew(t, "ListControl")
	group := legacy.Text{' ', '&', 0xD800}
	properties.values["AutoPostBack"], properties.values["CausesValidation"], properties.values["ValidationGroup"] = true, true, group
	w, output := desktopHtmlContentIncrementActualWriter(t)
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	p := LinkDesktopListPostBackPropertySteps(f.p, LinkDesktopPostBackPropertyBaseSlots(properties.p))
	p.Writer, p.Output = w, LinkDesktopHtmlTextWriterStandardOutput()
	if err := AddLinkDesktopDropDownListAttributes(p); err != nil || !reflect.DeepEqual(f.options["ValidationGroup"], group) || f.options["PerformValidation"] != true || f.options["AutoPostBack"] != true {
		t.Fatal(err, f.options)
	}
	if err := w.RenderBeginTag(74); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderEndTag(); err != nil || !strings.Contains(output.String(), "name=\"ddl_type\"") || !strings.Contains(output.String(), "onchange=\"postback;\"") {
		t.Fatal(err, output.String())
	}
	if !reflect.DeepEqual(properties.trace, []string{"viewstate", "item:AutoPostBack", "unbox-bool", "viewstate", "item:CausesValidation", "unbox-bool", "viewstate", "item:ValidationGroup", "cast-string"}) {
		t.Fatal(properties.trace)
	}
}

func TestDesktopPostBackPropertyIncrementListCastFailureKeepsRemovalAndOptionPrefix(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.booleans["HasAttributes"], f.change = true, legacy.TextFromString("old()")
	properties := desktopPostBackPropertyIncrementNew(t, "ListControl")
	properties.values["AutoPostBack"], properties.values["CausesValidation"], properties.values["ValidationGroup"] = true, true, int32(7)
	w, _ := desktopHtmlContentIncrementActualWriter(t)
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	p := LinkDesktopListPostBackPropertySteps(f.p, LinkDesktopPostBackPropertyBaseSlots(properties.p))
	p.Writer, p.Output = w, LinkDesktopHtmlTextWriterStandardOutput()
	if err := AddLinkDesktopDropDownListAttributes(p); err != properties.failure || !f.removed || f.options["PerformValidation"] != true || f.options["ValidationGroup"] != nil || f.options["AutoPostBack"] != nil || w.attrCount != 1 {
		t.Fatal(err, f.removed, f.options, w.attrCount)
	}
}

func TestDesktopPostBackPropertyIncrementButtonDefaultValidatesEmptyGroup(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.validatorCount = 1
	properties := desktopPostBackPropertyIncrementNew(t, "Button")
	properties.owner = f.control
	p := LinkDesktopButtonPostBackPropertySteps(f.p, LinkDesktopPostBackPropertyBaseSlots(properties.p))
	options, err := GetLinkDesktopButtonPostBackOptions(p)
	group, ok := f.options.fields["ValidationGroup"].(legacy.Text)
	if err != nil || options != f.options || f.options.fields["PerformValidation"] != true || !ok || group == nil || len(group) != 0 {
		t.Fatal(err, options, f.options.fields)
	}
	if !reflect.DeepEqual(properties.trace, []string{"viewstate", "item:CausesValidation", "viewstate", "item:ValidationGroup", "cast-string", "viewstate", "item:ValidationGroup", "cast-string"}) {
		t.Fatal(properties.trace)
	}
}

func TestDesktopPostBackPropertyIncrementButtonReadsGroupAgainAfterValidators(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.validatorCount = 1
	properties := desktopPostBackPropertyIncrementNew(t, "Button")
	properties.owner = f.control
	properties.values["ValidationGroup"] = legacy.TextFromString("first")
	f.p.GetValidators = func(_ any, group legacy.Text) (any, error) {
		if group.String() != "first" {
			t.Fatal(group)
		}
		properties.values["ValidationGroup"] = legacy.TextFromString("second")
		return "validators", nil
	}
	p := LinkDesktopButtonPostBackPropertySteps(f.p, LinkDesktopPostBackPropertyBaseSlots(properties.p))
	if _, err := GetLinkDesktopButtonPostBackOptions(p); err != nil || f.options.fields["ValidationGroup"].(legacy.Text).String() != "second" {
		t.Fatal(err, f.options.fields)
	}
}

func TestDesktopPostBackPropertyIncrementTextBoxAutoUsesOriginalFalseValidationDefault(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	properties := desktopPostBackPropertyIncrementNew(t, "TextBox")
	properties.values["AutoPostBack"] = true
	p := LinkDesktopTextBoxPostBackPropertySteps(f.p, LinkDesktopPostBackPropertyBaseSlots(properties.p))
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil || f.options["PerformValidation"] != nil || f.options["ValidationGroup"] != nil || f.options["AutoPostBack"] != true {
		t.Fatal(err, f.options, f.trace)
	}
	if !reflect.DeepEqual(properties.trace, []string{"viewstate", "item:AutoPostBack", "unbox-bool", "viewstate", "item:CausesValidation"}) {
		t.Fatal(properties.trace)
	}
}
