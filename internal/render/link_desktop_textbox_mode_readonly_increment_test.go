package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopTextBoxModeIncrementBox struct{ mode int32 }

type desktopTextBoxModeIncrementFixture struct {
	p       LinkDesktopTextBoxModeReadonlySteps
	state   any
	value   any
	trace   []string
	failure error
	failAt  string
}

func (f *desktopTextBoxModeIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func desktopTextBoxModeIncrementNew(t *testing.T) *desktopTextBoxModeIncrementFixture {
	t.Helper()
	f := &desktopTextBoxModeIncrementFixture{state: &struct{ tag int }{1}, failure: errors.New("synthetic TextBoxMode failure")}
	f.p = LinkDesktopTextBoxModeReadonlySteps{
		Control: "owner",
		ViewState: func(control any) (any, error) {
			if control != "owner" {
				t.Fatal(control)
			}
			return f.state, f.step("viewstate")
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			if state != f.state || !reflect.DeepEqual(key, legacy.TextFromString("Mode")) {
				t.Fatal(state, key)
			}
			return f.value, f.step("item:Mode")
		},
		UnboxTextBoxMode: func(value any) (int32, error) {
			if err := f.step("unbox-mode"); err != nil {
				return 999, err
			}
			box, ok := value.(desktopTextBoxModeIncrementBox)
			if !ok {
				return 0, f.failure
			}
			return box.mode, nil
		},
	}
	return f
}

func TestDesktopTextBoxModeIncrementNullUsesModeKeyAndNoUnbox(t *testing.T) {
	f := desktopTextBoxModeIncrementNew(t)
	f.p.UnboxTextBoxMode = nil
	if mode, err := ReadLinkDesktopTextBoxMode(f.p); err != nil || mode != 0 || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:Mode"}) {
		t.Fatal(mode, err, f.trace)
	}
}

func TestDesktopTextBoxModeIncrementEnumRangeNotValidated(t *testing.T) {
	for _, mode := range []int32{-2147483648, -1, 0, 1, 2, 3, 2147483647} {
		f := desktopTextBoxModeIncrementNew(t)
		f.value = desktopTextBoxModeIncrementBox{mode}
		if got, err := ReadLinkDesktopTextBoxMode(f.p); err != nil || got != mode || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:Mode", "unbox-mode"}) {
			t.Fatal(mode, got, err, f.trace)
		}
	}
}

func TestDesktopTextBoxModeIncrementBoxedInt32IsNotModeEnum(t *testing.T) {
	f := desktopTextBoxModeIncrementNew(t)
	f.value = int32(1)
	if mode, err := ReadLinkDesktopTextBoxMode(f.p); mode != 0 || err != f.failure || len(f.trace) != 3 {
		t.Fatal(mode, err, f.trace)
	}
}

func TestDesktopTextBoxModeIncrementWrongObjectDoesNotUseNullDefault(t *testing.T) {
	for _, value := range []any{false, "1", int64(1), desktopTextBoxValueIncrementEnum{1}} {
		f := desktopTextBoxModeIncrementNew(t)
		f.value = value
		if mode, err := ReadLinkDesktopTextBoxMode(f.p); mode != 0 || err != f.failure || len(f.trace) != 3 {
			t.Fatal(value, mode, err, f.trace)
		}
	}
}

func TestDesktopTextBoxModeIncrementReadsFreshStateAndValue(t *testing.T) {
	f := desktopTextBoxModeIncrementNew(t)
	for _, mode := range []int32{1, 2, -1} {
		f.state = &struct{ tag int }{int(mode)}
		f.value = desktopTextBoxModeIncrementBox{mode}
		if got, err := ReadLinkDesktopTextBoxMode(f.p); err != nil || got != mode {
			t.Fatal(got, err)
		}
	}
	if len(f.trace) != 9 {
		t.Fatal(f.trace)
	}
}

func TestDesktopTextBoxModeIncrementErrorsStopAtExactStage(t *testing.T) {
	stages := []string{"viewstate", "item:Mode", "unbox-mode"}
	for i, stage := range stages {
		f := desktopTextBoxModeIncrementNew(t)
		f.value, f.failAt = desktopTextBoxModeIncrementBox{1}, stage
		if mode, err := ReadLinkDesktopTextBoxMode(f.p); mode != 0 || err != f.failure || !reflect.DeepEqual(f.trace, stages[:i+1]) {
			t.Fatal(stage, mode, err, f.trace)
		}
	}
}

func TestDesktopTextBoxModeIncrementMissingViewStateIsPending(t *testing.T) {
	f := desktopTextBoxModeIncrementNew(t)
	f.p.ViewState = nil
	if _, err := ReadLinkDesktopTextBoxMode(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopTextBoxModeIncrementMissingStateItemAfterViewState(t *testing.T) {
	f := desktopTextBoxModeIncrementNew(t)
	f.p.StateItem = nil
	if _, err := ReadLinkDesktopTextBoxMode(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || !reflect.DeepEqual(f.trace, []string{"viewstate"}) {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopTextBoxModeIncrementMissingEnumUnboxAfterNonNullItem(t *testing.T) {
	f := desktopTextBoxModeIncrementNew(t)
	f.value, f.p.UnboxTextBoxMode = desktopTextBoxModeIncrementBox{0}, nil
	if _, err := ReadLinkDesktopTextBoxMode(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || !reflect.DeepEqual(f.trace, []string{"viewstate", "item:Mode"}) {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopTextBoxModeIncrementNullStateReachesItemProvider(t *testing.T) {
	f := desktopTextBoxModeIncrementNew(t)
	f.state = nil
	f.p.StateItem = func(state any, key legacy.Text) (any, error) {
		if state != nil || key.String() != "Mode" {
			t.Fatal(state, key)
		}
		return nil, f.failure
	}
	if mode, err := ReadLinkDesktopTextBoxMode(f.p); mode != 0 || err != f.failure {
		t.Fatal(mode, err)
	}
}

func TestDesktopTextBoxModeIncrementBaseSlotUsesActualOwner(t *testing.T) {
	seen := []any{}
	p := LinkDesktopTextBoxModeReadonlySteps{
		Control:   "template",
		ViewState: func(control any) (any, error) { seen = append(seen, control); return nil, nil },
		StateItem: func(any, legacy.Text) (any, error) { return nil, nil },
	}
	slot := LinkDesktopTextBoxModeBaseSlot(p)
	for _, owner := range []any{"one", "two"} {
		if mode, err := slot(owner); mode != 0 || err != nil {
			t.Fatal(mode, err)
		}
	}
	if p.Control != "template" || !reflect.DeepEqual(seen, []any{"one", "two"}) {
		t.Fatal(p.Control, seen)
	}
}

func TestDesktopTextBoxModeIncrementResolvedSlotTakesPriority(t *testing.T) {
	fallbackCalls := 0
	reader := LinkDesktopTextBoxModeInt32Reader(func(owner any) (int32, error) {
		if owner != "derived" {
			t.Fatal(owner)
		}
		return 123, nil
	}, func(any, string) (int32, error) { fallbackCalls++; return 0, nil })
	if mode, err := reader("derived", "TextMode"); mode != 123 || err != nil || fallbackCalls != 0 {
		t.Fatal(mode, err, fallbackCalls)
	}
}

func TestDesktopTextBoxModeIncrementSlotFailureNeverFallsBack(t *testing.T) {
	failure := errors.New("derived mode failure")
	reader := LinkDesktopTextBoxModeInt32Reader(func(any) (int32, error) { return 17, failure }, func(any, string) (int32, error) { t.Fatal("fallback"); return 0, nil })
	if mode, err := reader(nil, "TextMode"); mode != 17 || err != failure {
		t.Fatal(mode, err)
	}
}

func TestDesktopTextBoxModeIncrementMissingSlotUsesExistingFallback(t *testing.T) {
	reader := LinkDesktopTextBoxModeInt32Reader(nil, func(owner any, property string) (int32, error) {
		if owner != "owner" || property != "TextMode" {
			t.Fatal(owner, property)
		}
		return 2, nil
	})
	if mode, err := reader("owner", "TextMode"); mode != 2 || err != nil {
		t.Fatal(mode, err)
	}
}

func TestDesktopTextBoxModeIncrementMissingSlotAndFallbackIsPending(t *testing.T) {
	reader := LinkDesktopTextBoxModeInt32Reader(nil, nil)
	if _, err := reader(nil, "TextMode"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopTextBoxModeIncrementOtherPropertiesUseFallback(t *testing.T) {
	reader := LinkDesktopTextBoxModeInt32Reader(func(any) (int32, error) { t.Fatal("mode slot"); return 0, nil }, func(owner any, property string) (int32, error) {
		if owner != "owner" || property != "Columns" {
			t.Fatal(owner, property)
		}
		return -4, nil
	})
	if columns, err := reader("owner", "Columns"); columns != -4 || err != nil {
		t.Fatal(columns, err)
	}
}

func TestDesktopTextBoxModeIncrementOtherPropertyWithoutFallbackIsPending(t *testing.T) {
	reader := LinkDesktopTextBoxModeInt32Reader(func(any) (int32, error) { t.Fatal("mode slot"); return 0, nil }, nil)
	if _, err := reader(nil, "AutoCompleteType"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopTextBoxModeIncrementBindingPreservesOtherSteps(t *testing.T) {
	stringCalls, boolCalls := 0, 0
	p := LinkDesktopStandardTextBoxRenderSteps{
		Control: "owner", Writer: "writer",
		Text:    func(any, string) (legacy.Text, error) { stringCalls++; return legacy.TextFromString("text"), nil },
		Boolean: func(any, string) (bool, error) { boolCalls++; return true, nil },
	}
	bound := LinkDesktopTextBoxModeRenderSteps(p, func(any) (int32, error) { return 1, nil })
	text, textErr := bound.Text(nil, "Text")
	value, boolErr := bound.Boolean(nil, "ReadOnly")
	if textErr != nil || boolErr != nil || text.String() != "text" || !value || stringCalls != 1 || boolCalls != 1 || bound.Control != p.Control || bound.Writer != p.Writer || p.Int32 != nil {
		t.Fatal(text, textErr, value, boolErr, stringCalls, boolCalls, bound)
	}
}

func TestDesktopTextBoxModeIncrementTagKeyReadsBoundOriginalGetter(t *testing.T) {
	f := desktopTextBoxModeIncrementNew(t)
	p := LinkDesktopTextBoxModeRenderSteps(LinkDesktopStandardTextBoxRenderSteps{Control: "owner"}, LinkDesktopTextBoxModeBaseSlot(f.p))
	for _, mode := range []int32{1, 2, 0, -1} {
		f.value = desktopTextBoxModeIncrementBox{mode}
		want := int32(47)
		if mode == 1 {
			want = 85
		}
		if tag, err := ReadLinkDesktopTextBoxTagKey(p); err != nil || tag != want {
			t.Fatal(mode, tag, err)
		}
	}
	if len(f.trace) != 12 {
		t.Fatal(f.trace)
	}
}

func TestDesktopTextBoxModeIncrementValueAndModeBindingsComposeBothOrders(t *testing.T) {
	for _, modeFirst := range []bool{true, false} {
		mode := desktopTextBoxModeIncrementNew(t)
		mode.value = desktopTextBoxModeIncrementBox{1}
		value := desktopTextBoxValueIncrementNew(t)
		value.values["Columns"] = int32(-9)
		p := LinkDesktopStandardTextBoxRenderSteps{Control: "control", Int32: func(any, string) (int32, error) { return 777, nil }}
		// The mode fixture expects its owner, so use the actual owner for each base slot.
		mode.p.ViewState = func(owner any) (any, error) {
			if owner != "control" {
				t.Fatal(owner)
			}
			return mode.state, mode.step("viewstate")
		}
		if modeFirst {
			p = LinkDesktopTextBoxValueRenderSteps(LinkDesktopTextBoxModeRenderSteps(p, LinkDesktopTextBoxModeBaseSlot(mode.p)), LinkDesktopTextBoxValueBaseSlots(value.p))
		} else {
			p = LinkDesktopTextBoxModeRenderSteps(LinkDesktopTextBoxValueRenderSteps(p, LinkDesktopTextBoxValueBaseSlots(value.p)), LinkDesktopTextBoxModeBaseSlot(mode.p))
		}
		if got, err := p.Int32(p.Control, "TextMode"); got != 1 || err != nil {
			t.Fatal(modeFirst, got, err)
		}
		if got, err := p.Int32(p.Control, "Columns"); got != -9 || err != nil {
			t.Fatal(modeFirst, got, err)
		}
		if got, err := p.Int32(p.Control, "unknown"); got != 777 || err != nil {
			t.Fatal(modeFirst, got, err)
		}
	}
}

func TestDesktopTextBoxModeIncrementOriginalGetterIntoProductionRenderer(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{nil, "<input name=\"tb_title\" type=\"text\" value=\"hello\" />"},
		{desktopTextBoxModeIncrementBox{1}, "<textarea name=\"tb_title\" rows=\"2\" cols=\"20\">hello</textarea>"},
		{desktopTextBoxModeIncrementBox{2}, "<input name=\"tb_title\" type=\"password\" />"},
		{desktopTextBoxModeIncrementBox{-7}, "<input name=\"tb_title\" />"},
	}
	for _, tc := range cases {
		f, w, web := desktopTextBoxTagIncrementActual(t)
		mode := desktopTextBoxModeIncrementNew(t)
		mode.value = tc.value
		mode.p.ViewState = func(owner any) (any, error) {
			if owner != "control" {
				t.Fatal(owner)
			}
			return mode.state, mode.step("viewstate")
		}
		p := LinkDesktopTextBoxModeRenderSteps(f.p, LinkDesktopTextBoxModeBaseSlot(mode.p))
		if err := LinkDesktopTextBoxReadonlyTagRenderer(p, web)("control", w.w); err != nil || w.output.String() != tc.want || w.w.endTagCount != 0 || desktopStyleIncrementCount(mode.trace, "viewstate") != 5 || desktopStyleIncrementCount(f.trace, "int:TextMode") != 0 {
			t.Fatal(tc.value, err, w.output.String(), mode.trace, f.trace)
		}
	}
}

func TestDesktopTextBoxModeIncrementProductionRendererDoesNotCacheModeState(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	reads := 0
	mode := LinkDesktopTextBoxModeReadonlySteps{
		ViewState: func(owner any) (any, error) {
			if owner != "control" {
				t.Fatal(owner)
			}
			reads++
			value := int32(1)
			if reads == 1 {
				value = 0
			}
			return desktopTextBoxModeIncrementBox{value}, nil
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			if key.String() != "Mode" {
				t.Fatal(key)
			}
			return state, nil
		},
		UnboxTextBoxMode: func(value any) (int32, error) { return value.(desktopTextBoxModeIncrementBox).mode, nil },
	}
	p := LinkDesktopTextBoxModeRenderSteps(f.p, LinkDesktopTextBoxModeBaseSlot(mode))
	want := "<textarea name=\"tb_title\" type=\"text\" value=\"hello\">hello</textarea>"
	if err := LinkDesktopTextBoxReadonlyTagRenderer(p, web)("control", w.w); err != nil || w.output.String() != want || reads != 5 {
		t.Fatal(err, w.output.String(), reads)
	}
}

func TestDesktopTextBoxModeIncrementProductionGetterFailurePreservesWriterState(t *testing.T) {
	for _, failAt := range []int{2, 5} {
		f, w, web := desktopTextBoxTagIncrementActual(t)
		reads := 0
		failure := errors.New("synthetic mode ViewState failure")
		mode := LinkDesktopTextBoxModeReadonlySteps{
			ViewState: func(owner any) (any, error) {
				if owner != "control" {
					t.Fatal(owner)
				}
				reads++
				if reads == failAt {
					return nil, failure
				}
				return nil, nil
			},
			StateItem: func(any, legacy.Text) (any, error) { return nil, nil },
		}
		p := LinkDesktopTextBoxModeRenderSteps(f.p, LinkDesktopTextBoxModeBaseSlot(mode))
		if err := LinkDesktopTextBoxReadonlyTagRenderer(p, web)("control", w.w); err != failure || reads != failAt {
			t.Fatal(failAt, err, reads)
		}
		if failAt == 2 {
			if len(w.output) != 0 || w.w.attrCount != 3 || w.w.endTagCount != 0 {
				t.Fatal(w.output, w.w.attrCount, w.w.endTagCount)
			}
		} else if w.output.String() != "<input name=\"tb_title\" type=\"text\" value=\"hello\" />" || w.w.endTagCount != 1 {
			t.Fatal(w.output.String(), w.w.endTagCount)
		}
	}
}
