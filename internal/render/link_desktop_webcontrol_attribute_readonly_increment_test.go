package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopWebAttributeIncrementFixture struct {
	p       LinkDesktopWebControlAttributeReadonlySteps
	state   any
	flags   map[int32]bool
	values  map[string]any
	trace   []string
	failure error
	failAt  string
}

func (f *desktopWebAttributeIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func desktopWebAttributeIncrementNew(t *testing.T) *desktopWebAttributeIncrementFixture {
	t.Helper()
	f := &desktopWebAttributeIncrementFixture{state: &struct{ tag int }{1}, flags: map[int32]bool{}, values: map[string]any{}, failure: errors.New("synthetic WebControl attribute failure")}
	f.p = LinkDesktopWebControlAttributeReadonlySteps{
		Control: "control",
		WebControlFlag: func(control any, mask int32) (bool, error) {
			if control != "control" {
				t.Fatal(control)
			}
			return f.flags[mask], f.step("flag:" + strconv.Itoa(int(mask)))
		},
		ViewState: func(control any) (any, error) {
			if control != "control" {
				t.Fatal(control)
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
				return nil, err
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
		UnboxInt16: func(value any) (int16, error) {
			if err := f.step("unbox-int16"); err != nil {
				return 9, err
			}
			index, ok := value.(int16)
			if !ok {
				return 0, f.failure
			}
			return index, nil
		},
	}
	return f
}

func TestDesktopWebAttributeIncrementClearStringFlagsAvoidStateAndCast(t *testing.T) {
	for _, property := range []string{"AccessKey", "ToolTip"} {
		f := desktopWebAttributeIncrementNew(t)
		f.p.ViewState, f.p.StateItem, f.p.CastString = nil, nil, nil
		f.values[property] = int32(1)
		text, err := ReadLinkDesktopWebControlAttributeText(f.p, property)
		if err != nil || text == nil || len(text) != 0 || len(f.trace) != 1 {
			t.Fatal(property, text, err, f.trace)
		}
	}
}

func TestDesktopWebAttributeIncrementClearTabFlagAvoidsStateAndUnbox(t *testing.T) {
	f := desktopWebAttributeIncrementNew(t)
	f.p.ViewState, f.p.StateItem, f.p.UnboxInt16 = nil, nil, nil
	if value, err := ReadLinkDesktopWebControlTabIndex(f.p); err != nil || value != 0 || !reflect.DeepEqual(f.trace, []string{"flag:16"}) {
		t.Fatal(value, err, f.trace)
	}
}

func TestDesktopWebAttributeIncrementStringMasksAndKeysAreDistinct(t *testing.T) {
	for _, tc := range []struct {
		property string
		mask     int32
	}{{"AccessKey", 4}, {"ToolTip", 8}} {
		f := desktopWebAttributeIncrementNew(t)
		f.flags[tc.mask], f.values[tc.property] = true, legacy.TextFromString(tc.property)
		text, err := ReadLinkDesktopWebControlAttributeText(f.p, tc.property)
		want := []string{"flag:" + strconv.Itoa(int(tc.mask)), "viewstate", "item:" + tc.property, "cast-string"}
		if err != nil || text.String() != tc.property || !reflect.DeepEqual(f.trace, want) {
			t.Fatal(tc, text, err, f.trace)
		}
	}
}

func TestDesktopWebAttributeIncrementSetStringFlagCastsNullBeforeEmpty(t *testing.T) {
	for _, property := range []string{"AccessKey", "ToolTip"} {
		f := desktopWebAttributeIncrementNew(t)
		f.flags[4], f.flags[8] = true, true
		text, err := ReadLinkDesktopWebControlAttributeText(f.p, property)
		if err != nil || text == nil || len(text) != 0 || len(f.trace) != 4 || f.trace[3] != "cast-string" {
			t.Fatal(property, text, err, f.trace)
		}
	}
}

func TestDesktopWebAttributeIncrementRawUTF16IsNotNormalizedOrEncoded(t *testing.T) {
	f := desktopWebAttributeIncrementNew(t)
	f.flags[4] = true
	raw := legacy.Text{32, '<', '&', 0, 0xD800, 0xDC00, 0xDFFF, 32}
	f.values["AccessKey"] = raw
	text, err := ReadLinkDesktopWebControlAttributeText(f.p, "AccessKey")
	if err != nil || !reflect.DeepEqual(text, raw) {
		t.Fatal(text, err)
	}
}

func TestDesktopWebAttributeIncrementWrongStringBoxIsNotEmptyDefault(t *testing.T) {
	f := desktopWebAttributeIncrementNew(t)
	f.flags[8], f.values["ToolTip"] = true, int16(1)
	if text, err := ReadLinkDesktopWebControlAttributeText(f.p, "ToolTip"); text != nil || err != f.failure || len(f.trace) != 4 {
		t.Fatal(text, err, f.trace)
	}
}

func TestDesktopWebAttributeIncrementTabNullDoesNotRequireUnbox(t *testing.T) {
	f := desktopWebAttributeIncrementNew(t)
	f.flags[16], f.p.UnboxInt16 = true, nil
	if value, err := ReadLinkDesktopWebControlTabIndex(f.p); value != 0 || err != nil || !reflect.DeepEqual(f.trace, []string{"flag:16", "viewstate", "item:TabIndex"}) {
		t.Fatal(value, err, f.trace)
	}
}

func TestDesktopWebAttributeIncrementTabInt16RangeNotClamped(t *testing.T) {
	for _, index := range []int16{-32768, -1, 0, 1, 32767} {
		f := desktopWebAttributeIncrementNew(t)
		f.flags[16], f.values["TabIndex"] = true, index
		if value, err := ReadLinkDesktopWebControlTabIndex(f.p); value != index || err != nil || f.trace[3] != "unbox-int16" {
			t.Fatal(index, value, err, f.trace)
		}
	}
}

func TestDesktopWebAttributeIncrementBoxedInt32IsNotInt16(t *testing.T) {
	f := desktopWebAttributeIncrementNew(t)
	f.flags[16], f.values["TabIndex"] = true, int32(1)
	if value, err := ReadLinkDesktopWebControlTabIndex(f.p); value != 0 || err != f.failure {
		t.Fatal(value, err)
	}
}

func TestDesktopWebAttributeIncrementFreshFlagsStateAndValues(t *testing.T) {
	f := desktopWebAttributeIncrementNew(t)
	if _, err := ReadLinkDesktopWebControlAttributeText(f.p, "AccessKey"); err != nil {
		t.Fatal(err)
	}
	f.flags[4], f.values["AccessKey"] = true, legacy.TextFromString("one")
	for _, text := range []string{"one", "two"} {
		f.state, f.values["AccessKey"] = &struct{ tag int }{len(f.trace)}, legacy.TextFromString(text)
		if value, err := ReadLinkDesktopWebControlAttributeText(f.p, "AccessKey"); value.String() != text || err != nil {
			t.Fatal(value, err)
		}
	}
	if len(f.trace) != 9 {
		t.Fatal(f.trace)
	}
}

func TestDesktopWebAttributeIncrementStringErrorsStopAtExactStage(t *testing.T) {
	stages := []string{"flag:4", "viewstate", "item:AccessKey", "cast-string"}
	for i, stage := range stages {
		f := desktopWebAttributeIncrementNew(t)
		f.flags[4], f.failAt = true, stage
		if text, err := ReadLinkDesktopWebControlAttributeText(f.p, "AccessKey"); text != nil || err != f.failure || !reflect.DeepEqual(f.trace, stages[:i+1]) {
			t.Fatal(stage, text, err, f.trace)
		}
	}
}

func TestDesktopWebAttributeIncrementTabErrorsStopAtExactStage(t *testing.T) {
	stages := []string{"flag:16", "viewstate", "item:TabIndex", "unbox-int16"}
	for i, stage := range stages {
		f := desktopWebAttributeIncrementNew(t)
		f.flags[16], f.values["TabIndex"], f.failAt = true, int16(2), stage
		if value, err := ReadLinkDesktopWebControlTabIndex(f.p); value != 0 || err != f.failure || !reflect.DeepEqual(f.trace, stages[:i+1]) {
			t.Fatal(stage, value, err, f.trace)
		}
	}
}

func TestDesktopWebAttributeIncrementUnknownPropertyNeverReadsFlag(t *testing.T) {
	f := desktopWebAttributeIncrementNew(t)
	if _, err := ReadLinkDesktopWebControlAttributeText(f.p, "Text"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopWebAttributeIncrementMissingProvidersRemainPending(t *testing.T) {
	for _, missing := range []string{"flag", "viewstate", "item", "cast", "unbox"} {
		f := desktopWebAttributeIncrementNew(t)
		f.flags[4], f.flags[16], f.values["TabIndex"] = true, true, int16(1)
		switch missing {
		case "flag":
			f.p.WebControlFlag = nil
		case "viewstate":
			f.p.ViewState = nil
		case "item":
			f.p.StateItem = nil
		case "cast":
			f.p.CastString = nil
		case "unbox":
			f.p.UnboxInt16 = nil
		}
		var err error
		if missing == "unbox" {
			_, err = ReadLinkDesktopWebControlTabIndex(f.p)
		} else {
			_, err = ReadLinkDesktopWebControlAttributeText(f.p, "AccessKey")
		}
		if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(missing, err)
		}
	}
}

func TestDesktopWebAttributeIncrementBaseSlotsUseActualOwnerWithoutTemplateMutation(t *testing.T) {
	seen := []any{}
	p := LinkDesktopWebControlAttributeReadonlySteps{Control: "template", WebControlFlag: func(owner any, mask int32) (bool, error) { seen = append(seen, owner); return false, nil }}
	slots := LinkDesktopWebControlAttributeBaseSlots(p)
	if _, err := slots.AccessKey("one"); err != nil {
		t.Fatal(err)
	}
	if _, err := slots.ToolTip("two"); err != nil {
		t.Fatal(err)
	}
	if _, err := slots.TabIndex("three"); err != nil {
		t.Fatal(err)
	}
	if p.Control != "template" || !reflect.DeepEqual(seen, []any{"one", "two", "three"}) {
		t.Fatal(p.Control, seen)
	}
}

func TestDesktopWebAttributeIncrementResolvedTextSlotWinsAndFailureNeverFallsBack(t *testing.T) {
	failure := errors.New("derived property failure")
	slots := LinkDesktopWebControlAttributeSlots{AccessKey: func(owner any) (legacy.Text, error) {
		if owner != "derived" {
			t.Fatal(owner)
		}
		return nil, failure
	}}
	reader := LinkDesktopWebControlAttributeTextReader(slots, func(any, string) (legacy.Text, error) { t.Fatal("fallback"); return nil, nil })
	if _, err := reader("derived", "AccessKey"); err != failure {
		t.Fatal(err)
	}
}

func TestDesktopWebAttributeIncrementResolvedTabSlotSignExtends(t *testing.T) {
	for _, index := range []int16{-32768, -1, 0, 32767} {
		slots := LinkDesktopWebControlAttributeSlots{TabIndex: func(any) (int16, error) { return index, nil }}
		reader := LinkDesktopWebControlAttributeInt32Reader(slots, func(any, string) (int32, error) { t.Fatal("fallback"); return 0, nil })
		if got, err := reader(nil, "TabIndex"); got != int32(index) || err != nil {
			t.Fatal(index, got, err)
		}
	}
}

func TestDesktopWebAttributeIncrementResolvedTabErrorNeverFallsBack(t *testing.T) {
	failure := errors.New("derived TabIndex failure")
	slots := LinkDesktopWebControlAttributeSlots{TabIndex: func(any) (int16, error) { return -1, failure }}
	reader := LinkDesktopWebControlAttributeInt32Reader(slots, func(any, string) (int32, error) { t.Fatal("fallback"); return 0, nil })
	if got, err := reader(nil, "TabIndex"); got != -1 || err != failure {
		t.Fatal(got, err)
	}
}

func TestDesktopWebAttributeIncrementMissingSlotsAndOtherPropertiesUseFallback(t *testing.T) {
	text := LinkDesktopWebControlAttributeTextReader(LinkDesktopWebControlAttributeSlots{}, func(owner any, property string) (legacy.Text, error) {
		if owner != "owner" {
			t.Fatal(owner)
		}
		return legacy.TextFromString(property), nil
	})
	for _, property := range []string{"ID", "AccessKey", "ToolTip"} {
		if got, err := text("owner", property); got.String() != property || err != nil {
			t.Fatal(got, err)
		}
	}
	integer := LinkDesktopWebControlAttributeInt32Reader(LinkDesktopWebControlAttributeSlots{}, func(any, string) (int32, error) { return 456, nil })
	for _, property := range []string{"TabIndex", "BorderStyle"} {
		if got, err := integer(nil, property); got != 456 || err != nil {
			t.Fatal(got, err)
		}
	}
}

func TestDesktopWebAttributeIncrementMissingSlotsAndFallbackRemainPending(t *testing.T) {
	if _, err := LinkDesktopWebControlAttributeTextReader(LinkDesktopWebControlAttributeSlots{}, nil)(nil, "AccessKey"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := LinkDesktopWebControlAttributeInt32Reader(LinkDesktopWebControlAttributeSlots{}, nil)(nil, "TabIndex"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopWebAttributeIncrementBindingDoesNotReadOrReplaceOtherSteps(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	p := LinkDesktopWebControlAttributeRenderSteps(f.p, LinkDesktopWebControlAttributeSlots{})
	if p.Control != f.p.Control || p.Writer != f.p.Writer || len(f.trace) != 0 {
		t.Fatal(p.Control, p.Writer, f.trace)
	}
	if value, err := p.Boolean("control", "Enabled"); !value || err != nil {
		t.Fatal(value, err)
	}
	if value, err := p.WebControlFlag("control", 4); value || err != nil {
		t.Fatal(value, err)
	}
}

func TestDesktopWebAttributeIncrementRendererReadsOuterAndGetterFlagsSeparately(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	raw := desktopWebAttributeIncrementNew(t)
	raw.flags[4], raw.flags[8], raw.flags[16] = true, true, true
	raw.values["AccessKey"], raw.values["ToolTip"], raw.values["TabIndex"] = legacy.TextFromString("a"), legacy.TextFromString("tip"), int16(-1)
	f.p.WebControlFlag = raw.p.WebControlFlag
	p := LinkDesktopWebControlAttributeRenderSteps(f.p, LinkDesktopWebControlAttributeBaseSlots(raw.p))
	if err := AddLinkDesktopWebControlAttributes(p); err != nil || len(f.writes) != 3 {
		t.Fatal(err, f.writes, f.trace, raw.trace)
	}
	want := []string{"flag:4", "flag:4", "viewstate", "item:AccessKey", "cast-string", "flag:16", "flag:16", "viewstate", "item:TabIndex", "unbox-int16", "flag:8", "flag:8", "viewstate", "item:ToolTip", "cast-string"}
	if !reflect.DeepEqual(raw.trace, want) || f.writes[0].value.String() != "a" || f.writes[1].value.String() != "-1" || f.writes[2].value.String() != "tip" {
		t.Fatal(raw.trace, f.writes)
	}
}

func TestDesktopWebAttributeIncrementGetterRechecksFlagAfterOuterRendererGate(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	raw := desktopWebAttributeIncrementNew(t)
	accessReads := 0
	raw.p.WebControlFlag = func(_ any, int32Mask int32) (bool, error) {
		if int32Mask != 4 {
			return false, nil
		}
		accessReads++
		return accessReads == 1, nil
	}
	raw.p.ViewState = func(any) (any, error) { t.Fatal("flag cleared before getter state read"); return nil, nil }
	f.p.WebControlFlag = raw.p.WebControlFlag
	p := LinkDesktopWebControlAttributeRenderSteps(f.p, LinkDesktopWebControlAttributeBaseSlots(raw.p))
	if err := AddLinkDesktopWebControlAttributes(p); err != nil || accessReads != 2 || len(f.writes) != 0 {
		t.Fatal(err, accessReads, f.writes)
	}
}

func TestDesktopWebAttributeIncrementOriginalGettersIntoProductionWriter(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	w.w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.w.Host.Sink})
	raw := desktopWebAttributeIncrementNew(t)
	raw.flags[4], raw.flags[8], raw.flags[16] = true, true, true
	raw.values["AccessKey"], raw.values["ToolTip"], raw.values["TabIndex"] = legacy.TextFromString("&"), legacy.TextFromString("<\"&>"), int16(-32768)
	f.p.Writer, f.p.WebControlFlag = w.w, raw.p.WebControlFlag
	p := LinkDesktopWebControlAttributeRenderSteps(f.p, LinkDesktopWebControlAttributeBaseSlots(raw.p))
	p = LinkDesktopDropDownListHtmlWriterSteps(p)
	if err := AddLinkDesktopWebControlAttributes(p); err != nil {
		t.Fatal(err)
	}
	if err := w.w.RenderBeginTag(47); err != nil {
		t.Fatal(err)
	}
	want := "<input accesskey=\"&amp;\" tabindex=\"-32768\" title=\"&lt;&quot;&amp;>\" />"
	if w.output.String() != want {
		t.Fatal(w.output.String())
	}
}

func TestDesktopWebAttributeIncrementGetterFailurePreservesPreviouslyQueuedAttributes(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	raw := desktopWebAttributeIncrementNew(t)
	raw.flags[4], raw.flags[16] = true, true
	raw.values["AccessKey"], raw.values["TabIndex"] = legacy.TextFromString("a"), int32(1)
	f.p.Writer, f.p.WebControlFlag = w.w, raw.p.WebControlFlag
	p := LinkDesktopDropDownListHtmlWriterSteps(LinkDesktopWebControlAttributeRenderSteps(f.p, LinkDesktopWebControlAttributeBaseSlots(raw.p)))
	if err := AddLinkDesktopWebControlAttributes(p); err != raw.failure || w.w.attrCount != 1 || len(w.output) != 0 || w.w.endTagCount != 0 {
		t.Fatal(err, w.w.attrCount, w.output, w.w.endTagCount)
	}
}
