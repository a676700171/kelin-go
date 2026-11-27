package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopInputPropertyIncrementFixture struct {
	p       LinkDesktopInputPropertyReadonlySteps
	owner   any
	state   any
	values  map[string]any
	trace   []string
	failure error
	hook    func(string) error
}

func (f *desktopInputPropertyIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}

// Cast/unbox/state/exception callbacks are synthetic, not CLR observations.
func desktopInputPropertyIncrementNew(t *testing.T, body string) *desktopInputPropertyIncrementFixture {
	t.Helper()
	f := &desktopInputPropertyIncrementFixture{owner: "control", state: &struct{}{}, values: map[string]any{}, failure: errors.New("synthetic input property failure")}
	f.p = LinkDesktopInputPropertyReadonlySteps{
		Control: f.owner, BaseType: body,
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

func TestDesktopInputPropertyIncrementFourStringNullDefaultsCastFirst(t *testing.T) {
	for _, row := range [][2]string{{"Button", "Text"}, {"Button", "OnClientClick"}, {"Button", "PostBackUrl"}, {"TextBox", "Text"}} {
		f := desktopInputPropertyIncrementNew(t, row[0])
		text, err := ReadLinkDesktopInputPropertyText(f.p, row[1])
		if err != nil || text == nil || len(text) != 0 || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:" + row[1], "cast-string"}) {
			t.Fatal(row, text, err, f.trace)
		}
	}
}

func TestDesktopInputPropertyIncrementBooleanNullDefaultsDiffer(t *testing.T) {
	for _, row := range []struct {
		body, property string
		want           bool
	}{{"Button", "UseSubmitBehavior", true}, {"TextBox", "ReadOnly", false}} {
		f := desktopInputPropertyIncrementNew(t, row.body)
		value, err := ReadLinkDesktopInputPropertyBoolean(f.p, row.property)
		if err != nil || value != row.want || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:" + row.property}) {
			t.Fatal(row, value, err, f.trace)
		}
	}
}

func TestDesktopInputPropertyIncrementBoxedFalseAndTrueAlwaysUnbox(t *testing.T) {
	for _, row := range [][2]string{{"Button", "UseSubmitBehavior"}, {"TextBox", "ReadOnly"}} {
		for _, value := range []bool{false, true} {
			f := desktopInputPropertyIncrementNew(t, row[0])
			f.values[row[1]] = value
			actual, err := ReadLinkDesktopInputPropertyBoolean(f.p, row[1])
			if err != nil || actual != value || f.trace[len(f.trace)-1] != "unbox-bool" {
				t.Fatal(row, value, actual, err, f.trace)
			}
		}
	}
}

func TestDesktopInputPropertyIncrementRawStringViewAndEmptyPreserved(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "Button")
	value := legacy.Text{' ', '<', '&', 0xD800}
	f.values["Text"] = value
	text, err := ReadLinkDesktopInputPropertyText(f.p, "Text")
	if err != nil || !reflect.DeepEqual(text, value) || &text[0] != &value[0] {
		t.Fatal(text, err)
	}
	f.values["Text"] = legacy.Text{}
	text, err = ReadLinkDesktopInputPropertyText(f.p, "Text")
	if err != nil || text == nil || len(text) != 0 {
		t.Fatal(text, err)
	}
}

func TestDesktopInputPropertyIncrementNullStringStillRequiresCast(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "Button")
	f.p.CastString = nil
	if text, err := ReadLinkDesktopInputPropertyText(f.p, "OnClientClick"); err == nil || text != nil {
		t.Fatal(text, err)
	}
}

func TestDesktopInputPropertyIncrementWrongStringIsNotToStringOrEmpty(t *testing.T) {
	for _, value := range []any{"go-string", false, int32(0), &struct{}{}, []byte{}} {
		f := desktopInputPropertyIncrementNew(t, "TextBox")
		f.values["Text"] = value
		if text, err := ReadLinkDesktopInputPropertyText(f.p, "Text"); err != f.failure || text != nil {
			t.Fatal(value, text, err)
		}
	}
}

func TestDesktopInputPropertyIncrementWrongBooleanCannotSelectDefault(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "Button")
	f.values["UseSubmitBehavior"] = int32(0)
	if value, err := ReadLinkDesktopInputPropertyBoolean(f.p, "UseSubmitBehavior"); err != f.failure || value {
		t.Fatal(value, err)
	}
}

func TestDesktopInputPropertyIncrementFreshStateAndItemPerRead(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "Button")
	f.values["Text"] = legacy.TextFromString("first")
	first, err := ReadLinkDesktopInputPropertyText(f.p, "Text")
	if err != nil || first.String() != "first" {
		t.Fatal(first, err)
	}
	f.state = &struct{ id int }{2}
	f.values["Text"] = legacy.TextFromString("second")
	second, err := ReadLinkDesktopInputPropertyText(f.p, "Text")
	if err != nil || second.String() != "second" || len(f.trace) != 6 {
		t.Fatal(second, err, f.trace)
	}
}

func TestDesktopInputPropertyIncrementNullStateReachesActualItem(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "TextBox")
	f.state = nil
	f.p.StateItem = func(state any, key legacy.Text) (any, error) {
		if state != nil || key.String() != "ReadOnly" {
			t.Fatal(state, key)
		}
		return nil, f.failure
	}
	if value, err := ReadLinkDesktopInputPropertyBoolean(f.p, "ReadOnly"); value || err != f.failure {
		t.Fatal(value, err)
	}
}

func TestDesktopInputPropertyIncrementMissingProvidersStopAtOriginalStage(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "Button")
	p := f.p
	p.ViewState = nil
	if _, err := ReadLinkDesktopInputPropertyText(p, "Text"); err == nil || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
	p = f.p
	p.StateItem = nil
	if _, err := ReadLinkDesktopInputPropertyText(p, "Text"); err == nil || !reflect.DeepEqual(f.trace, []string{"viewstate"}) {
		t.Fatal(err, f.trace)
	}
	f.p.UnboxBoolean = nil
	if value, err := ReadLinkDesktopInputPropertyBoolean(f.p, "UseSubmitBehavior"); err != nil || !value {
		t.Fatal(value, err)
	}
	f.values["UseSubmitBehavior"] = false
	if _, err := ReadLinkDesktopInputPropertyBoolean(f.p, "UseSubmitBehavior"); err == nil {
		t.Fatal("nonnull Boolean skipped missing unbox")
	}
}

func TestDesktopInputPropertyIncrementErrorIgnoresSimultaneousValue(t *testing.T) {
	for _, stage := range []string{"viewstate", "item:Text", "cast-string"} {
		f := desktopInputPropertyIncrementNew(t, "Button")
		f.values["Text"] = legacy.TextFromString("ignored")
		f.hook = func(actual string) error {
			if actual == stage {
				return f.failure
			}
			return nil
		}
		if text, err := ReadLinkDesktopInputPropertyText(f.p, "Text"); text != nil || err != f.failure || f.trace[len(f.trace)-1] != stage {
			t.Fatal(stage, text, err, f.trace)
		}
	}
	f := desktopInputPropertyIncrementNew(t, "Button")
	f.values["UseSubmitBehavior"] = true
	f.hook = func(stage string) error {
		if stage == "unbox-bool" {
			return f.failure
		}
		return nil
	}
	if value, err := ReadLinkDesktopInputPropertyBoolean(f.p, "UseSubmitBehavior"); value || err != f.failure {
		t.Fatal(value, err)
	}
}

func TestDesktopInputPropertyIncrementUnsupportedSelectorsDoNotTouchState(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "UnknownSubclass")
	if _, err := ReadLinkDesktopInputPropertyText(f.p, "Text"); err == nil {
		t.Fatal("unknown body inferred")
	}
	f.p.BaseType = "TextBox"
	if _, err := ReadLinkDesktopInputPropertyText(f.p, "OnClientClick"); err == nil {
		t.Fatal("unobserved TextBox property inferred")
	}
	f.p.BaseType = "Button"
	if _, err := ReadLinkDesktopInputPropertyBoolean(f.p, "ReadOnly"); err == nil || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopInputPropertyIncrementBaseSlotShapeDoesNotInventButtonTextOverride(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "Button")
	s := LinkDesktopInputPropertyBaseSlots(f.p)
	if s.Text != nil || s.ReadOnly != nil || s.UseSubmitBehavior == nil || s.OnClientClick == nil || s.PostBackUrl == nil || len(f.trace) != 0 {
		t.Fatal("Button shape/eager state")
	}
	f.p.BaseType = "TextBox"
	s = LinkDesktopInputPropertyBaseSlots(f.p)
	if s.Text == nil || s.ReadOnly == nil || s.UseSubmitBehavior != nil || s.OnClientClick != nil || s.PostBackUrl != nil {
		t.Fatal("TextBox shape")
	}
	f.p.BaseType = "UnknownSubclass"
	s = LinkDesktopInputPropertyBaseSlots(f.p)
	if s.Text != nil || s.ReadOnly != nil || s.UseSubmitBehavior != nil || s.OnClientClick != nil || s.PostBackUrl != nil {
		t.Fatal("unknown descendant received base slots")
	}
}

func TestDesktopInputPropertyIncrementButtonFinalTextIgnoresHidingSlotAndFallback(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "WrongTemplateSelector")
	f.values["Text"] = legacy.TextFromString("original-final")
	p := LinkDesktopButtonInputPropertySteps(LinkDesktopStandardButtonRenderSteps{
		Text: func(any, string) (legacy.Text, error) { t.Fatal("aggregate hidden Text reached"); return nil, nil },
	}, f.p, LinkDesktopInputPropertySlots{
		Text: func(any) (legacy.Text, error) { t.Fatal("invented Button Text override reached"); return nil, nil },
	})
	if text, err := p.Text(f.owner, "Text"); err != nil || text.String() != "original-final" || f.p.BaseType != "WrongTemplateSelector" {
		t.Fatal(text, err, f.p.BaseType)
	}
}

func TestDesktopInputPropertyIncrementTextBoxActualVirtualTextHasPriority(t *testing.T) {
	owner := &struct{}{}
	text := legacy.Text{'<', 0xD800}
	p := LinkDesktopTextBoxInputPropertySteps(LinkDesktopStandardTextBoxRenderSteps{
		Text: func(any, string) (legacy.Text, error) { t.Fatal("virtual Text fell back"); return nil, nil },
	}, LinkDesktopInputPropertySlots{
		Text: func(actual any) (legacy.Text, error) {
			if actual != owner {
				t.Fatal(actual)
			}
			return text, nil
		},
	})
	if got, err := p.Text(owner, "Text"); err != nil || !reflect.DeepEqual(got, text) {
		t.Fatal(got, err)
	}
}

func TestDesktopInputPropertyIncrementAbsentVirtualSlotsRetainOtherReaders(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.booleans["AutoPostBack"] = true
	p := LinkDesktopTextBoxInputPropertySteps(f.p, LinkDesktopInputPropertySlots{})
	if value, err := p.Boolean("control", "AutoPostBack"); err != nil || !value {
		t.Fatal(value, err)
	}
	if text, err := p.Text("control", "ValidationGroup"); err != nil || text.String() != "group" {
		t.Fatal(text, err)
	}
	if text, err := p.Text("control", "Text"); err != nil || text.String() != "hello" {
		t.Fatal(text, err)
	}
}

func TestDesktopInputPropertyIncrementMissingVirtualSlotsArePending(t *testing.T) {
	if _, err := LinkDesktopInputPropertyBooleanReader(LinkDesktopInputPropertySlots{}, nil)("actual", "UseSubmitBehavior"); err == nil {
		t.Fatal("unresolved Boolean defaulted")
	}
	if _, err := LinkDesktopInputPropertyTextReader(LinkDesktopInputPropertySlots{}, nil)("actual", "Text"); err == nil {
		t.Fatal("unresolved Text defaulted")
	}
}

func TestDesktopInputPropertyIncrementBaseSlotsRebindCurrentControl(t *testing.T) {
	f := desktopInputPropertyIncrementNew(t, "TextBox")
	s := LinkDesktopInputPropertyBaseSlots(f.p)
	for _, owner := range []any{&struct{ id int }{1}, &struct{ id int }{2}} {
		f.owner = owner
		if _, err := s.Text(owner); err != nil || f.p.Control != "control" {
			t.Fatal(err, f.p.Control)
		}
	}
}

func TestDesktopInputPropertyIncrementButtonActualStateToEncodedValueAndScript(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	properties := desktopInputPropertyIncrementNew(t, "Button")
	properties.owner = f.control
	properties.values["Text"] = legacy.TextFromString("<&\"")
	properties.values["OnClientClick"] = legacy.TextFromString("go()")
	w, output := desktopHtmlContentIncrementActualWriter(t)
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	p := LinkDesktopButtonInputPropertySteps(f.p, properties.p, LinkDesktopInputPropertyBaseSlots(properties.p))
	p.Writer, p.Output = w, LinkDesktopHtmlTextWriterStandardOutput()
	if err := AddLinkDesktopButtonAttributes(p); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderBeginTag(47); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderEndTag(); err != nil || !strings.Contains(output.String(), "type=\"submit\"") || !strings.Contains(output.String(), "value=\"&lt;&amp;&quot;\"") || !strings.Contains(output.String(), "go();postback;") {
		t.Fatal(err, output.String())
	}
}

func TestDesktopInputPropertyIncrementButtonFreshSubmitChangesOptionsNotQueuedType(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	properties := desktopInputPropertyIncrementNew(t, "Button")
	properties.owner = f.control
	constructor := f.p.NewPostBackOptions
	f.p.NewPostBackOptions = func(control any, argument legacy.Text) (any, error) {
		properties.values["UseSubmitBehavior"] = false
		return constructor(control, argument)
	}
	f.p.GetPostBackOptions = nil
	p := LinkDesktopButtonInputPropertySteps(f.p, properties.p, LinkDesktopInputPropertyBaseSlots(properties.p))
	if err := AddLinkDesktopButtonAttributes(p); err != nil || f.added[35].String() != "submit" || f.options.fields["ClientSubmit"] != true {
		t.Fatal(err, f.added, f.options.fields, properties.trace)
	}
}

func TestDesktopInputPropertyIncrementTextBoxStateToReadonlyAndEncodedText(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	properties := desktopInputPropertyIncrementNew(t, "TextBox")
	properties.values["ReadOnly"], properties.values["Text"] = true, legacy.TextFromString("<&\"")
	w, output := desktopHtmlContentIncrementActualWriter(t)
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	p := LinkDesktopTextBoxInputPropertySteps(f.p, LinkDesktopInputPropertyBaseSlots(properties.p))
	p.Writer, p.Output = w, LinkDesktopHtmlTextWriterStandardOutput()
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderBeginTag(47); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderEndTag(); err != nil || !strings.Contains(output.String(), "readonly=\"readonly\"") || !strings.Contains(output.String(), "value=\"&lt;&amp;&quot;\"") {
		t.Fatal(err, output.String())
	}
}

func TestDesktopInputPropertyIncrementPasswordBranchDoesNotForceTextGetter(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 2
	properties := desktopInputPropertyIncrementNew(t, "TextBox")
	properties.values["Text"] = int32(7)
	p := LinkDesktopTextBoxInputPropertySteps(f.p, LinkDesktopInputPropertyBaseSlots(properties.p))
	if err := AddLinkDesktopTextBoxAttributes(p); err != nil || strings.Contains(strings.Join(properties.trace, ","), "item:Text") {
		t.Fatal(err, properties.trace)
	}
}

func TestDesktopInputPropertyIncrementMissingFinalButtonBodyKeepsQueuedPrefix(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	p := LinkDesktopButtonInputPropertySteps(f.p, LinkDesktopInputPropertyReadonlySteps{}, LinkDesktopInputPropertySlots{})
	if err := AddLinkDesktopButtonAttributes(p); err == nil || f.added[35].String() != "submit" {
		t.Fatal(err, f.added)
	}
}
