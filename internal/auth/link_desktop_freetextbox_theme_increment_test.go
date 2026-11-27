package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func desktopFTBThemeIncrementFixture(mode int32) (*desktopFTBStylesIncrementFixture, LinkDesktopFreeTextBoxThemeSteps, *LinkDesktopFreeTextBoxStyleOwner) {
	f := desktopFTBStylesIncrementFixtureNew()
	f.config.state["ToolbarType"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "FreeTextBoxControls.ToolbarType", Int32: mode}
	f.config.state["ButtonPath"] = legacy.TextFromString("custom/")
	f.config.state["ToolbarBackColor"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color", Color: LinkDesktopFreeTextBoxToolbarColor{Value: 113}}
	style := &LinkDesktopFreeTextBoxDerivedStyle{Kind: "ToolbarButtonStyle", Context: map[string]any{
		"OverBackgroundImage": legacy.TextFromString("old-over"), "DownBackgroundImage": legacy.TextFromString("old-down"),
		"BorderColorLight": &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color", Color: LinkDesktopFreeTextBoxToolbarColor{Value: 114}},
	}}
	return f, LinkDesktopFreeTextBoxThemeSteps{Styles: f.steps}, &LinkDesktopFreeTextBoxStyleOwner{Button: style}
}

func TestLinkDesktopFreeTextBoxThemeAbsentStateDoesNotApplyDefaultEnumIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	p := LinkDesktopFreeTextBoxThemeSteps{Styles: f.steps}
	p.Styles.Configuration.ColorFromHtml = nil
	p.Styles.Configuration.EmptyColor = nil
	p.ToolbarType = func() (int32, error) { t.Fatal("do not use getter default for missing gate"); return 2, nil }
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, nil); err != nil || !reflect.DeepEqual(f.config.trace, []string{"state", "get:ToolbarType"}) || len(f.config.state) != 0 {
		t.Fatal(err, f.config.trace)
	}
	f.config.state["ToolbarType"] = nil
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, nil); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopFreeTextBoxThemeThreeOriginalBranchesIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 2} {
		f, p, owner := desktopFTBThemeIncrementFixture(mode)
		if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != nil {
			t.Fatal(mode, err)
		}
		back, gutter := "#D4D0C8", "#BFBCB6"
		if mode == 2 {
			back, gutter = "#9EBEF5", "#81A9E2"
		}
		if f.config.state["BackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Name.String() != back || f.config.state["GutterBackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Name.String() != gutter {
			t.Fatal(mode, f.config.state)
		}
		for property, want := range map[string]bool{
			"ButtonOverStyle": true, "ButtonOverImage": mode == 0, "ButtonDownStyle": true, "ButtonDownImage": false, "ToolbarBackGroundImage": mode == 2,
		} {
			if f.config.state[property].(*LinkDesktopFreeTextBoxConfigurationValue).Boolean != want {
				t.Fatal(mode, property, f.config.state)
			}
		}
		style := owner.Button.Context.(map[string]any)
		if style["BorderColorLight"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Value != 114 {
			t.Fatal("theme does not set base button border", mode, style)
		}
		wantColors := map[string]string{}
		switch mode {
		case 0:
			wantColors = map[string]string{"OverBackColor": "#B6BDD2", "OverBorderColorLight": "#3169C6", "OverBorderColorDark": "#3169C6", "DownBackColor": "#8592B5", "DownBorderColorLight": "#3169C6", "DownBorderColorDark": "#3169C6"}
		case 1:
			wantColors = map[string]string{"OverBackColor": "#D4D0C8", "OverBorderColorLight": "#FFFFFF", "OverBorderColorDark": "#808080", "DownBackColor": "#D4D0C8", "DownBorderColorLight": "#808080", "DownBorderColorDark": "#FFFFFF"}
		case 2:
			wantColors = map[string]string{"OverBorderColorLight": "#000080", "OverBorderColorDark": "#000080", "DownBorderColorLight": "#000080", "DownBorderColorDark": "#000080"}
			if style["OverBackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Name != nil || style["DownBackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Name != nil || style["OverBackgroundImage"].(legacy.Text).String() != "custom/toolbarbutton.over.gif" || style["DownBackgroundImage"].(legacy.Text).String() != "custom/toolbarbutton.down.gif" {
				t.Fatal(mode, style)
			}
		}
		for property, color := range wantColors {
			if style[property].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Name.String() != color {
				t.Fatal(mode, property, style)
			}
		}
		if mode < 2 {
			if style["OverBackgroundImage"].(legacy.Text).String() != "old-over" || style["DownBackgroundImage"].(legacy.Text).String() != "old-down" || f.config.state["ToolbarBackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Value != 113 {
				t.Fatal("modes0/1 preserve prior image/color fields", mode, style, f.config.state)
			}
		} else if f.config.state["ToolbarBackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Value != 0 {
			t.Fatal(mode, f.config.state)
		}
	}
}

func TestLinkDesktopFreeTextBoxThemeUnknownModesStillInitializePathIncrement(t *testing.T) {
	for _, mode := range []int32{3, 99, -1} {
		f := desktopFTBStylesIncrementFixtureNew()
		f.config.state["ToolbarType"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "FreeTextBoxControls.ToolbarType", Int32: mode}
		p := LinkDesktopFreeTextBoxThemeSteps{Styles: f.steps}
		p.Styles.Configuration.ColorFromHtml = nil
		if err := SetLinkDesktopFreeTextBoxButtonTheme(p, nil); err != nil || f.config.state["ButtonPath"].(legacy.Text).String() != "/images/ftb/office2003/" || len(f.config.state) != 2 {
			t.Fatal(mode, err, f.config.state)
		}
	}
}

func TestLinkDesktopFreeTextBoxThemeFreshTypeAfterPresenceGateIncrement(t *testing.T) {
	f, p, owner := desktopFTBThemeIncrementFixture(2)
	p.Styles.ButtonPath = func() (legacy.Text, error) {
		f.config.state["ToolbarType"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "FreeTextBoxControls.ToolbarType", Int32: 0}
		return legacy.TextFromString("fresh/"), nil
	}
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != nil || f.config.state["BackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Name.String() != "#D4D0C8" {
		t.Fatal("do not switch on gate snapshot enum2", err, f.config.state)
	}
}

func TestLinkDesktopFreeTextBoxThemeWrongGateTypeFailsAtTypedGetterIncrement(t *testing.T) {
	f, p, owner := desktopFTBThemeIncrementFixture(0)
	f.config.state["ToolbarType"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Int32", Int32: 0}
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != f.config.failure || f.config.state["BackColor"] != nil || !slices.Contains(f.config.trace, "get:ButtonPath") || !slices.Contains(f.config.trace, "unbox:FreeTextBoxControls.ToolbarType") {
		t.Fatal("gate only checks object presence; no early Int32 conversion", err, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxThemePathSetupFailurePrecedesSwitchIncrement(t *testing.T) {
	f, p, owner := desktopFTBThemeIncrementFixture(2)
	f.config.state["ButtonPath"] = legacy.Text{}
	p.Styles.SetButtonPath = func() error { return f.config.failure }
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != f.config.failure || f.config.state["BackColor"] != nil || slices.Contains(f.config.trace, "unbox:FreeTextBoxControls.ToolbarType") {
		t.Fatal(err, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxThemeControlFailureKeepsPriorWritesIncrement(t *testing.T) {
	f, p, owner := desktopFTBThemeIncrementFixture(2)
	original := p.Styles.Configuration.StateSet
	p.Styles.Configuration.StateSet = func(bag any, key legacy.Text, value any) error {
		if key.String() == "GutterBackColor" {
			return f.config.failure
		}
		return original(bag, key, value)
	}
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != f.config.failure || f.config.state["BackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Name.String() != "#9EBEF5" || f.config.state["ButtonOverStyle"] != nil || f.styleReads != 0 {
		t.Fatal(err, f.config.state, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxThemeStyleFailureKeepsControlAndStylePrefixIncrement(t *testing.T) {
	f, p, owner := desktopFTBThemeIncrementFixture(0)
	original := p.Styles.Configuration.StateSet
	p.Styles.Configuration.StateSet = func(bag any, key legacy.Text, value any) error {
		if key.String() == "OverBorderColorLight" {
			return f.config.failure
		}
		return original(bag, key, value)
	}
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != f.config.failure {
		t.Fatal(err)
	}
	state := owner.Button.Context.(map[string]any)
	if state["OverBackColor"].(*LinkDesktopFreeTextBoxConfigurationValue).Color.Name.String() != "#B6BDD2" || f.config.state["ButtonOverImage"].(*LinkDesktopFreeTextBoxConfigurationValue).Boolean != true || f.config.state["ToolbarBackGroundImage"] != nil || state["DownBackColor"] != nil {
		t.Fatal(state, f.config.state)
	}
}

func TestLinkDesktopFreeTextBoxThemeStyleGetterBeforeParameterIncrement(t *testing.T) {
	f, p, owner := desktopFTBThemeIncrementFixture(0)
	calls := 0
	original := p.Styles.Configuration.ColorFromHtml
	p.Styles.Configuration.ColorFromHtml = func(value legacy.Text) (LinkDesktopFreeTextBoxToolbarColor, error) {
		calls++
		return original(value)
	}
	p.ButtonStyle = func() (*LinkDesktopFreeTextBoxDerivedStyle, error) { return nil, f.config.failure }
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != f.config.failure || calls != 2 || f.config.state["ButtonDownStyle"] == nil {
		t.Fatal("first style getter failure precedes its third color conversion", err, calls, f.config.state)
	}
}

func TestLinkDesktopFreeTextBoxThemeNilStyleStillConvertsArgumentIncrement(t *testing.T) {
	f, p, owner := desktopFTBThemeIncrementFixture(0)
	p.ButtonStyle = func() (*LinkDesktopFreeTextBoxDerivedStyle, error) { return nil, nil }
	original := p.Styles.Configuration.ColorFromHtml
	p.Styles.Configuration.ColorFromHtml = func(value legacy.Text) (LinkDesktopFreeTextBoxToolbarColor, error) {
		if value.String() == "#B6BDD2" {
			return LinkDesktopFreeTextBoxToolbarColor{}, f.config.failure
		}
		return original(value)
	}
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != f.config.failure {
		t.Fatal("argument failure occurs before later null receiver setter", err)
	}
}

func TestLinkDesktopFreeTextBoxThemeFreshStyleReceiverEveryAssignmentIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 2} {
		_, p, owner := desktopFTBThemeIncrementFixture(mode)
		ids := []int{}
		calls := 0
		p.ButtonStyle = func() (*LinkDesktopFreeTextBoxDerivedStyle, error) {
			calls++
			return &LinkDesktopFreeTextBoxDerivedStyle{Kind: "ToolbarButtonStyle", Context: calls}, nil
		}
		p.SetStyle = func(style *LinkDesktopFreeTextBoxDerivedStyle, property string, value LinkDesktopFreeTextBoxConfigurationValue) error {
			ids = append(ids, style.Context.(int))
			return nil
		}
		if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != nil {
			t.Fatal(mode, err)
		}
		want := []int{1, 2, 3, 4, 5, 6}
		if mode == 2 {
			want = append(want, 7, 8)
		}
		if !reflect.DeepEqual(ids, want) {
			t.Fatal(mode, ids)
		}
	}
}

func TestLinkDesktopFreeTextBoxThemeImagesUseFreshPathsAndFixedGifIncrement(t *testing.T) {
	f, p, owner := desktopFTBThemeIncrementFixture(2)
	f.config.state["ButtonFileExtention"] = legacy.TextFromString("png")
	paths := []legacy.Text{legacy.TextFromString("initial/"), legacy.TextFromString("over/"), legacy.TextFromString("down/")}
	calls := 0
	p.Styles.ButtonPath = func() (legacy.Text, error) { value := paths[calls]; calls++; return value, nil }
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != nil || calls != 3 {
		t.Fatal(err, calls)
	}
	state := owner.Button.Context.(map[string]any)
	if state["OverBackgroundImage"].(legacy.Text).String() != "over/toolbarbutton.over.gif" || state["DownBackgroundImage"].(legacy.Text).String() != "down/toolbarbutton.down.gif" || slices.Contains(f.config.trace, "get:ButtonFileExtention") {
		t.Fatal(state, f.config.trace)
	}
}

func TestLinkDesktopFreeTextBoxThemeNullPathSkipsSetupAndConcatsSuffixIncrement(t *testing.T) {
	_, p, owner := desktopFTBThemeIncrementFixture(2)
	p.Styles.ButtonPath = func() (legacy.Text, error) { return nil, nil }
	p.Styles.SetButtonPath = func() error { t.Fatal("null path not empty"); return nil }
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, owner); err != nil {
		t.Fatal(err)
	}
	state := owner.Button.Context.(map[string]any)
	if state["OverBackgroundImage"].(legacy.Text).String() != "toolbarbutton.over.gif" || state["DownBackgroundImage"].(legacy.Text).String() != "toolbarbutton.down.gif" {
		t.Fatal(state)
	}
}

func TestLinkDesktopFreeTextBoxThemeMissingGateAdapterIsPendingIncrement(t *testing.T) {
	f := desktopFTBStylesIncrementFixtureNew()
	p := LinkDesktopFreeTextBoxThemeSteps{Styles: f.steps}
	p.Styles.Configuration.StateItem = nil
	if err := SetLinkDesktopFreeTextBoxButtonTheme(p, nil); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal(err)
	}
}
