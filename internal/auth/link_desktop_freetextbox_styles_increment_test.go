package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFTBStylesIncrementFixture struct {
	config     *desktopFTBConfigurationIncrementFixture
	steps      LinkDesktopFreeTextBoxStylesSteps
	contexts   []map[string]any
	styleReads int
}

func desktopFTBStylesIncrementFixtureNew() *desktopFTBStylesIncrementFixture {
	f := &desktopFTBStylesIncrementFixture{config: desktopFTBConfigurationIncrementFixtureNew()}
	f.steps = LinkDesktopFreeTextBoxStylesSteps{
		Configuration: f.config.steps,
		NewBaseStyle: func(kind string) (any, error) {
			f.config.trace = append(f.config.trace, "base:"+kind)
			context := map[string]any{}
			f.contexts = append(f.contexts, context)
			return context, nil
		},
		StyleViewState: func(style *LinkDesktopFreeTextBoxDerivedStyle) (any, error) {
			f.config.trace = append(f.config.trace, "style-state:"+style.Kind)
			f.styleReads++
			return style.Context, nil
		},
		SetBaseBorderColor: func(style *LinkDesktopFreeTextBoxDerivedStyle, color LinkDesktopFreeTextBoxToolbarColor) error {
			f.config.trace = append(f.config.trace, "base-border")
			// This models the callback result only, not base Style bit tracking.
			style.Context.(map[string]any)["BorderColor"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color", Color: color}
			return nil
		},
		IsTrackingViewState: func() (bool, error) { f.config.trace = append(f.config.trace, "tracking"); return false, nil },
		TrackViewState: func(style *LinkDesktopFreeTextBoxDerivedStyle) error {
			f.config.trace = append(f.config.trace, "track:"+style.Kind)
			return nil
		},
	}
	return f
}

func desktopFTBStylesIncrementColors() [8]LinkDesktopFreeTextBoxToolbarColor {
	var colors [8]LinkDesktopFreeTextBoxToolbarColor
	for index := range colors {
		colors[index] = LinkDesktopFreeTextBoxToolbarColor{Value: int64(index + 1), Name: legacy.TextFromString("color" + strconv.Itoa(index))}
	}
	return colors
}

func TestLinkDesktopFreeTextBoxStylesDefaultConstructorsOnlyBaseIncrement(t *testing.T) {
	for _, kind := range []string{"ScrollbarStyle", "ToolbarButtonStyle"} {
		f := desktopFTBStylesIncrementFixtureNew()
		f.steps.StyleViewState = nil
		f.steps.Configuration.Box = nil
		style, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, kind)
		if err != nil || style == nil || style.Kind != kind || !reflect.DeepEqual(f.config.trace, []string{"base:" + kind}) {
			t.Fatal(kind, style, err, f.config.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxStylesScrollbarConstructorOrderIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	colors := desktopFTBStylesIncrementColors()
	style, err := NewLinkDesktopFreeTextBoxScrollbarStyle(f.steps, colors)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{"ThreeDLightColor", "ArrowColor", "BaseColor", "DarkShadowColor", "FaceColor", "HighlightColor", "ShadowColor", "TrackColor"}
	want := []string{"base:ScrollbarStyle"}
	for index, key := range keys {
		want = append(want, "style-state:ScrollbarStyle", "box:System.Drawing.Color", "set:"+key)
		value := style.Context.(map[string]any)[key].(*LinkDesktopFreeTextBoxConfigurationValue)
		if value.Type != "System.Drawing.Color" || value.Color.Value != colors[index].Value {
			t.Fatal(key, value)
		}
	}
	if !reflect.DeepEqual(f.config.trace, want) || f.styleReads != 8 || len(style.Context.(map[string]any)) != 8 {
		t.Fatal(f.config.trace, f.styleReads)
	}
}

func TestLinkDesktopFreeTextBoxStylesButtonColorConstructorIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	colors := desktopFTBStylesIncrementColors()
	style, err := NewLinkDesktopFreeTextBoxButtonStyleColors(f.steps, colors)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{"BorderColorLight", "BorderColorDark", "OverBackColor", "OverBorderColorLight", "OverBorderColorDark", "DownBackColor", "DownBorderColorLight", "DownBorderColorDark"}
	for index, key := range keys {
		value := style.Context.(map[string]any)[key].(*LinkDesktopFreeTextBoxConfigurationValue)
		if value.Color.Value != colors[index].Value {
			t.Fatal(key, value)
		}
	}
	if f.styleReads != 8 || len(style.Context.(map[string]any)) != 8 || style.Context.(map[string]any)["OverBackgroundImage"] != nil {
		t.Fatal(style, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxStylesButtonImageConstructorIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	colors := desktopFTBStylesIncrementColors()
	args := LinkDesktopFreeTextBoxButtonStyleImages{
		BorderColorLight: colors[0], BorderColorDark: colors[1], OverBackgroundImage: legacy.TextFromString("over.gif"),
		OverBorderColorLight: colors[3], OverBorderColorDark: colors[4], DownBackgroundImage: nil,
		DownBorderColorLight: colors[6], DownBorderColorDark: colors[7],
	}
	style, err := NewLinkDesktopFreeTextBoxButtonStyleImages(f.steps, args)
	if err != nil {
		t.Fatal(err)
	}
	state := style.Context.(map[string]any)
	if state["OverBackgroundImage"].(legacy.Text).String() != "over.gif" || state["DownBackgroundImage"] != nil || state["OverBackColor"] != nil || len(state) != 8 || f.styleReads != 8 {
		t.Fatal(state)
	}
	boxes := 0
	for _, stage := range f.config.trace {
		if stage == "box:System.Drawing.Color" {
			boxes++
		}
	}
	if boxes != 6 || state["DownBorderColorDark"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Value != 8 {
		t.Fatal(f.config.trace, state)
	}
}

func TestLinkDesktopFreeTextBoxStylesConstructorFailurePreservesPrefixIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	originalBox := f.steps.Configuration.Box
	calls := 0
	f.steps.Configuration.Box = func(value LinkDesktopFreeTextBoxConfigurationValue) (any, error) {
		calls++
		if calls == 3 {
			return nil, f.config.failure
		}
		return originalBox(value)
	}
	if style, err := NewLinkDesktopFreeTextBoxScrollbarStyle(f.steps, desktopFTBStylesIncrementColors()); err != f.config.failure || style != nil || len(f.contexts) != 1 || len(f.contexts[0]) != 2 || f.styleReads != 3 {
		t.Fatal(style, err, f.contexts, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxStylesAll19GetterDefaultsIncrement(t *testing.T) {
	count := 0
	for kind, properties := range linkDesktopFreeTextBoxStyleProperties {
		for property, typeName := range properties {
			count++
			f := desktopFTBStylesIncrementFixtureNew()
			style, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, kind)
			if err != nil {
				t.Fatal(err)
			}
			f.config.trace = nil
			value, err := ReadLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, property)
			if err != nil || value.Type != typeName || len(style.Context.(map[string]any)) != 0 {
				t.Fatal(property, value, err)
			}
			if typeName == "System.String" {
				if value.Text == nil || len(value.Text) != 0 || len(f.config.trace) != 2 {
					t.Fatal(property, value, f.config.trace)
				}
			} else if len(f.config.trace) != 3 || f.config.trace[2] != "Color.Empty" {
				t.Fatal(property, value, f.config.trace)
			}
		}
	}
	if count != 19 {
		t.Fatal(count)
	}
}

func TestLinkDesktopFreeTextBoxStylesStoredValuesUseExactCastIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	style, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, "ToolbarButtonStyle")
	if err != nil {
		t.Fatal(err)
	}
	state := style.Context.(map[string]any)
	state["OverBackgroundImage"] = legacy.Text{}
	state["BorderColorLight"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color", Color: LinkDesktopFreeTextBoxToolbarColor{Value: 71}}
	image, err := ReadLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, "OverBackgroundImage")
	if err != nil || image.Text == nil || len(image.Text) != 0 {
		t.Fatal(image, err)
	}
	value, err := ReadLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, "BorderColorLight")
	if err != nil || value.Color.Value != 71 {
		t.Fatal(value, err)
	}
	state["BorderColorLight"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Int32", Int32: 71}
	if _, err := ReadLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, "BorderColorLight"); err != f.config.failure {
		t.Fatal("Color is not numeric conversion", err)
	}
}

func TestLinkDesktopFreeTextBoxStylesAll19SettersIncrement(t *testing.T) {
	for kind, properties := range linkDesktopFreeTextBoxStyleProperties {
		for property, typeName := range properties {
			f := desktopFTBStylesIncrementFixtureNew()
			style, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, kind)
			if err != nil {
				t.Fatal(err)
			}
			f.config.trace = nil
			if err := SetLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, property, LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.Text{}, Color: LinkDesktopFreeTextBoxToolbarColor{Value: 81}}); err != nil {
				t.Fatal(kind, property, err)
			}
			state := style.Context.(map[string]any)
			if typeName == "System.String" {
				if text, ok := state[property].(legacy.Text); !ok || text == nil || len(text) != 0 {
					t.Fatal(property, state)
				}
			} else if state[property].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Value != 81 {
				t.Fatal(property, state)
			}
			if property == "BorderColor" && (!slices.Contains(f.config.trace, "base-border") || len(state) != 3) {
				t.Fatal("base BorderColor + light/dark propagation required", state, f.config.trace)
			}
		}
	}
}

func TestLinkDesktopFreeTextBoxStylesBorderSetterPartialFailureIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	style, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, "ToolbarButtonStyle")
	if err != nil {
		t.Fatal(err)
	}
	originalSet := f.steps.Configuration.StateSet
	f.steps.Configuration.StateSet = func(bag any, key legacy.Text, value any) error {
		if key.String() == "BorderColorDark" {
			f.config.trace = append(f.config.trace, "failed-set:BorderColorDark")
			return f.config.failure
		}
		return originalSet(bag, key, value)
	}
	f.config.trace = nil
	if err := SetLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, "BorderColor", LinkDesktopFreeTextBoxConfigurationValue{Color: LinkDesktopFreeTextBoxToolbarColor{Value: 82}}); err != f.config.failure {
		t.Fatal(err)
	}
	state := style.Context.(map[string]any)
	want := []string{"base-border", "style-state:ToolbarButtonStyle", "box:System.Drawing.Color", "set:BorderColorLight", "style-state:ToolbarButtonStyle", "box:System.Drawing.Color", "failed-set:BorderColorDark"}
	if len(state) != 2 || state["BorderColorLight"] == nil || state["BorderColor"] == nil || !reflect.DeepEqual(f.config.trace, want) {
		t.Fatal(state, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxStylesScrollbarCacheIdentityAndOrderIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	owner := &LinkDesktopFreeTextBoxStyleOwner{}
	f.steps.IsTrackingViewState = func() (bool, error) {
		f.config.trace = append(f.config.trace, "tracking")
		if owner.Scrollbar == nil {
			t.Fatal("cache assignment precedes tracking")
		}
		return true, nil
	}
	f.steps.TrackViewState = func(style *LinkDesktopFreeTextBoxDerivedStyle) error {
		f.config.trace = append(f.config.trace, "track")
		if style != owner.Scrollbar {
			t.Fatal(style)
		}
		return nil
	}
	style, err := ReadLinkDesktopFreeTextBoxScrollbarStyle(f.steps, owner)
	if err != nil || style != owner.Scrollbar {
		t.Fatal(style, err)
	}
	wantColors := []string{"color:#D4D0C8", "color:#000000", "color:#D4D0C8", "color:#D4D0C8", "color:#D4D0C8", "color:#808080", "color:#808080", "color:#D4D0C8"}
	if !reflect.DeepEqual(f.config.trace[:8], wantColors) || !reflect.DeepEqual(f.config.trace[len(f.config.trace)-2:], []string{"tracking", "track"}) {
		t.Fatal(f.config.trace)
	}
	before := len(f.config.trace)
	again, err := ReadLinkDesktopFreeTextBoxScrollbarStyle(LinkDesktopFreeTextBoxStylesSteps{}, owner)
	if err != nil || again != style || len(f.config.trace) != before {
		t.Fatal("existing cache skips all adapters and never retracks", again, err)
	}
}

func TestLinkDesktopFreeTextBoxStylesCacheFreshFieldAfterCallbacksIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	owner := &LinkDesktopFreeTextBoxStyleOwner{}
	second := &LinkDesktopFreeTextBoxDerivedStyle{Kind: "ScrollbarStyle", Context: "second"}
	third := &LinkDesktopFreeTextBoxDerivedStyle{Kind: "ScrollbarStyle", Context: "third"}
	f.steps.IsTrackingViewState = func() (bool, error) {
		if owner.Scrollbar == nil {
			t.Fatal("constructor assigned first")
		}
		owner.Scrollbar = second
		return true, nil
	}
	f.steps.TrackViewState = func(style *LinkDesktopFreeTextBoxDerivedStyle) error {
		if style != second {
			t.Fatal("fresh field for Track, not constructor local", style)
		}
		owner.Scrollbar = third
		return nil
	}
	style, err := ReadLinkDesktopFreeTextBoxScrollbarStyle(f.steps, owner)
	if err != nil || style != third {
		t.Fatal("fresh field at final return", style, err)
	}
	owner.Scrollbar = nil
	f.steps.IsTrackingViewState = func() (bool, error) { owner.Scrollbar = nil; return false, nil }
	style, err = ReadLinkDesktopFreeTextBoxScrollbarStyle(f.steps, owner)
	if err != nil || style != nil {
		t.Fatal("final ldfld may be null after callback", style, err)
	}
}

func TestLinkDesktopFreeTextBoxStylesTrackingFailureKeepsCacheIncrement(t *testing.T) {
	for _, stage := range []string{"is-tracking", "track"} {
		f := desktopFTBStylesIncrementFixtureNew()
		owner := &LinkDesktopFreeTextBoxStyleOwner{}
		f.steps.IsTrackingViewState = func() (bool, error) {
			if stage == "is-tracking" {
				return false, f.config.failure
			}
			return true, nil
		}
		f.steps.TrackViewState = func(*LinkDesktopFreeTextBoxDerivedStyle) error { return f.config.failure }
		style, err := ReadLinkDesktopFreeTextBoxScrollbarStyle(f.steps, owner)
		if err != f.config.failure || style != nil || owner.Scrollbar == nil {
			t.Fatal(stage, style, err, owner)
		}
		again, err := ReadLinkDesktopFreeTextBoxScrollbarStyle(LinkDesktopFreeTextBoxStylesSteps{}, owner)
		if err != nil || again != owner.Scrollbar {
			t.Fatal("failure does not clear or reinitialize cache", stage, again, err)
		}
	}
}

func TestLinkDesktopFreeTextBoxStylesButtonFreshPathAndArgumentsIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	owner := &LinkDesktopFreeTextBoxStyleOwner{}
	paths := []legacy.Text{legacy.Text{}, legacy.TextFromString("/over/"), legacy.TextFromString("/down/")}
	calls := 0
	f.steps.ButtonPath = func() (legacy.Text, error) {
		f.config.trace = append(f.config.trace, "path:"+strconv.Itoa(calls))
		value := paths[calls]
		calls++
		return value, nil
	}
	f.steps.SetButtonPath = func() error { f.config.trace = append(f.config.trace, "set-path"); return nil }
	f.steps.NewButtonStyleImages = func(args LinkDesktopFreeTextBoxButtonStyleImages) (*LinkDesktopFreeTextBoxDerivedStyle, error) {
		f.config.trace = append(f.config.trace, "image-ctor")
		if args.OverBackgroundImage.String() != "/over/toolbarbutton.over.gif" || args.DownBackgroundImage.String() != "/down/toolbarbutton.down.gif" || args.OverBorderColorLight.Name.String() != "#000080" || args.DownBorderColorDark.Name.String() != "#000080" {
			t.Fatal(args)
		}
		return &LinkDesktopFreeTextBoxDerivedStyle{Kind: "ToolbarButtonStyle", Context: "fixture"}, nil
	}
	style, err := ReadLinkDesktopFreeTextBoxButtonStyle(f.steps, owner)
	want := []string{
		"path:0", "equal::", "set-path", "Color.Empty", "Color.Empty", "path:1", "concat:/over/:toolbarbutton.over.gif",
		"color:#000080", "color:#000080", "path:2", "concat:/down/:toolbarbutton.down.gif", "color:#000080", "color:#000080", "image-ctor", "tracking",
	}
	if err != nil || style != owner.Button || calls != 3 || !reflect.DeepEqual(f.config.trace, want) {
		t.Fatal(style, err, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxStylesButtonNullPathIsNotEmptyIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	owner := &LinkDesktopFreeTextBoxStyleOwner{}
	f.steps.ButtonPath = func() (legacy.Text, error) { return nil, nil }
	f.steps.SetButtonPath = func() error { t.Fatal("null path is not empty"); return nil }
	style, err := ReadLinkDesktopFreeTextBoxButtonStyle(f.steps, owner)
	if err != nil {
		t.Fatal(err)
	}
	state := style.Context.(map[string]any)
	if state["OverBackgroundImage"].(legacy.Text).String() != "toolbarbutton.over.gif" || state["DownBackgroundImage"].(legacy.Text).String() != "toolbarbutton.down.gif" {
		t.Fatal(state)
	}
}

func TestLinkDesktopFreeTextBoxStylesButtonDefaultPathUsesConfigurationIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	owner := &LinkDesktopFreeTextBoxStyleOwner{}
	style, err := ReadLinkDesktopFreeTextBoxButtonStyle(f.steps, owner)
	if err != nil {
		t.Fatal(err)
	}
	state := style.Context.(map[string]any)
	path := "/images/ftb/office2003/"
	if f.config.state["ButtonPath"].(legacy.Text).String() != path || state["OverBackgroundImage"].(legacy.Text).String() != path+"toolbarbutton.over.gif" {
		t.Fatal(state, f.config.state)
	}
	f.steps.IsTrackingViewState = nil
	again, err := ReadLinkDesktopFreeTextBoxButtonStyle(LinkDesktopFreeTextBoxStylesSteps{}, owner)
	if err != nil || again != style {
		t.Fatal(again, err)
	}
}

func TestLinkDesktopFreeTextBoxStylesButtonCtorFailureKeepsPathNotCacheIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	owner := &LinkDesktopFreeTextBoxStyleOwner{}
	f.steps.NewButtonStyleImages = func(LinkDesktopFreeTextBoxButtonStyleImages) (*LinkDesktopFreeTextBoxDerivedStyle, error) {
		return nil, f.config.failure
	}
	if style, err := ReadLinkDesktopFreeTextBoxButtonStyle(f.steps, owner); err != f.config.failure || style != nil || owner.Button != nil || f.config.state["ButtonPath"].(legacy.Text).String() != "/images/ftb/office2003/" || slices.Contains(f.config.trace, "tracking") {
		t.Fatal(style, err, owner, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxStylesConversionFailurePrecedesAllocationIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	owner := &LinkDesktopFreeTextBoxStyleOwner{}
	calls := 0
	f.steps.Configuration.ColorFromHtml = func(legacy.Text) (LinkDesktopFreeTextBoxToolbarColor, error) {
		calls++
		if calls == 3 {
			return LinkDesktopFreeTextBoxToolbarColor{}, f.config.failure
		}
		return LinkDesktopFreeTextBoxToolbarColor{}, nil
	}
	if _, err := ReadLinkDesktopFreeTextBoxScrollbarStyle(f.steps, owner); err != f.config.failure || owner.Scrollbar != nil || len(f.contexts) != 0 || calls != 3 {
		t.Fatal(err, owner, calls)
	}
}

func TestLinkDesktopFreeTextBoxStylesMissingTrackingAdapterRetainsCacheIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	owner := &LinkDesktopFreeTextBoxStyleOwner{}
	f.steps.IsTrackingViewState = nil
	if _, err := ReadLinkDesktopFreeTextBoxScrollbarStyle(f.steps, owner); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) || owner.Scrollbar == nil {
		t.Fatal(err, owner)
	}
	if value, err := ReadLinkDesktopFreeTextBoxScrollbarStyle(LinkDesktopFreeTextBoxStylesSteps{}, owner); err != nil || value != owner.Scrollbar {
		t.Fatal(value, err)
	}
}

func TestLinkDesktopFreeTextBoxStylesCtorFreshReceiverBeforeBoxIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	var styleSeen *LinkDesktopFreeTextBoxDerivedStyle
	originalState := f.steps.StyleViewState
	f.steps.StyleViewState = func(style *LinkDesktopFreeTextBoxDerivedStyle) (any, error) {
		styleSeen = style
		return originalState(style)
	}
	originalBox := f.steps.Configuration.Box
	next := map[string]any{}
	calls := 0
	f.steps.Configuration.Box = func(value LinkDesktopFreeTextBoxConfigurationValue) (any, error) {
		calls++
		if calls == 1 {
			styleSeen.Context = next
		}
		return originalBox(value)
	}
	if _, err := NewLinkDesktopFreeTextBoxScrollbarStyle(f.steps, desktopFTBStylesIncrementColors()); err != nil || len(f.contexts[0]) != 1 || f.contexts[0]["ThreeDLightColor"] == nil || len(next) != 7 || next["ArrowColor"] == nil {
		t.Fatal(err, f.contexts, next)
	}
}

func TestLinkDesktopFreeTextBoxStylesBaseBorderFailureStopsDerivedWritesIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	style, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, "ToolbarButtonStyle")
	if err != nil {
		t.Fatal(err)
	}
	f.config.trace = nil
	f.steps.SetBaseBorderColor = func(*LinkDesktopFreeTextBoxDerivedStyle, LinkDesktopFreeTextBoxToolbarColor) error {
		return f.config.failure
	}
	if err := SetLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, "BorderColor", LinkDesktopFreeTextBoxConfigurationValue{}); err != f.config.failure || f.styleReads != 0 || len(style.Context.(map[string]any)) != 0 {
		t.Fatal(err, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxStylesUnsupportedInheritedPropertyIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	style, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, "ToolbarButtonStyle")
	if err != nil {
		t.Fatal(err)
	}
	f.config.trace = nil
	if _, err := ReadLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, "Width"); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) || len(f.config.trace) != 0 {
		t.Fatal("inherited Style properties still require base runtime, not fake defaults", err, f.config.trace)
	}
	if _, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, "Style"); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal(err)
	}
}

func TestLinkDesktopFreeTextBoxStylesButtonTrackingFreshFieldAndFailureIncrement(t *testing.T) {
	for _, fail := range []bool{false, true} {
		f := desktopFTBStylesIncrementFixtureNew()
		owner := &LinkDesktopFreeTextBoxStyleOwner{}
		second := &LinkDesktopFreeTextBoxDerivedStyle{Kind: "ToolbarButtonStyle", Context: "second"}
		third := &LinkDesktopFreeTextBoxDerivedStyle{Kind: "ToolbarButtonStyle", Context: "third"}
		f.steps.IsTrackingViewState = func() (bool, error) {
			if owner.Button == nil {
				t.Fatal("cache already assigned")
			}
			owner.Button = second
			return true, nil
		}
		f.steps.TrackViewState = func(style *LinkDesktopFreeTextBoxDerivedStyle) error {
			if style != second {
				t.Fatal("Track uses fresh Button field", style)
			}
			if fail {
				return f.config.failure
			}
			owner.Button = third
			return nil
		}
		value, err := ReadLinkDesktopFreeTextBoxButtonStyle(f.steps, owner)
		if fail {
			if err != f.config.failure || value != nil || owner.Button != second {
				t.Fatal(err, value, owner)
			}
			value, err = ReadLinkDesktopFreeTextBoxButtonStyle(LinkDesktopFreeTextBoxStylesSteps{}, owner)
			if err != nil || value != second {
				t.Fatal("failed Track does not clear or retry cache", value, err)
			}
		} else if err != nil || value != third {
			t.Fatal("final return is fresh Button field", value, err)
		}
	}
}

func TestLinkDesktopFreeTextBoxStylesStateGetterFailureNotDefaultIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	style, err := NewLinkDesktopFreeTextBoxDerivedStyle(f.steps, "ScrollbarStyle")
	if err != nil {
		t.Fatal(err)
	}
	f.config.trace = nil
	f.steps.Configuration.StateItem = func(any, legacy.Text) (any, error) { return nil, f.config.failure }
	if _, err := ReadLinkDesktopFreeTextBoxDerivedStyle(f.steps, style, "FaceColor"); err != f.config.failure || !reflect.DeepEqual(f.config.trace, []string{"style-state:ScrollbarStyle"}) {
		t.Fatal("failed state lookup cannot become Color.Empty", err, f.config.trace)
	}
}
