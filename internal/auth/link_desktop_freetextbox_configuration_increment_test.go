package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFTBConfigurationIncrementFixture struct {
	steps   LinkDesktopFreeTextBoxConfigurationSteps
	state   map[string]any
	trace   []string
	failure error
}

func desktopFTBConfigurationIncrementFixtureNew() *desktopFTBConfigurationIncrementFixture {
	f := &desktopFTBConfigurationIncrementFixture{
		state: map[string]any{}, failure: errors.New("original CLR configuration failure fixture"),
	}
	show := func(value legacy.Text) string {
		if value == nil {
			return "<null>"
		}
		return value.String()
	}
	f.steps = LinkDesktopFreeTextBoxConfigurationSteps{
		ViewState: func() (any, error) { f.trace = append(f.trace, "state"); return f.state, nil },
		StateItem: func(bag any, key legacy.Text) (any, error) {
			f.trace = append(f.trace, "get:"+key.String())
			return bag.(map[string]any)[key.String()], nil
		},
		StateSet: func(bag any, key legacy.Text, value any) error {
			f.trace = append(f.trace, "set:"+key.String())
			bag.(map[string]any)[key.String()] = value
			return nil
		},
		CastString: func(value any) (legacy.Text, error) {
			f.trace = append(f.trace, "cast:System.String")
			text, ok := value.(legacy.Text)
			if !ok {
				return nil, f.failure
			}
			return text, nil
		},
		Unbox: func(value any, typeName string) (any, error) {
			f.trace = append(f.trace, "unbox:"+typeName)
			boxed, ok := value.(*LinkDesktopFreeTextBoxConfigurationValue)
			if !ok || boxed == nil || boxed.Type != typeName {
				return nil, f.failure
			}
			return boxed, nil
		},
		ReadUnboxed: func(address any, opcode, typeName string) (LinkDesktopFreeTextBoxConfigurationValue, error) {
			f.trace = append(f.trace, "load:"+opcode+":"+typeName)
			return *address.(*LinkDesktopFreeTextBoxConfigurationValue), nil
		},
		Box: func(value LinkDesktopFreeTextBoxConfigurationValue) (any, error) {
			f.trace = append(f.trace, "box:"+value.Type)
			return &value, nil
		},
		NewUnit: func(value legacy.Text) (LinkDesktopFreeTextBoxToolbarUnit, error) {
			f.trace = append(f.trace, "unit:"+value.String())
			switch value.String() {
			case "610px":
				return LinkDesktopFreeTextBoxToolbarUnit{Type: 1, Value: 610}, nil
			case "300px":
				return LinkDesktopFreeTextBoxToolbarUnit{Type: 1, Value: 300}, nil
			default:
				return LinkDesktopFreeTextBoxToolbarUnit{}, f.failure
			}
		},
		ColorFromHtml: func(value legacy.Text) (LinkDesktopFreeTextBoxToolbarColor, error) {
			f.trace = append(f.trace, "color:"+value.String())
			// Preserve the call/string boundary, not an ARGB/native oracle.
			return LinkDesktopFreeTextBoxToolbarColor{Name: value}, nil
		},
		EmptyColor: func() (LinkDesktopFreeTextBoxToolbarColor, error) {
			f.trace = append(f.trace, "Color.Empty")
			return LinkDesktopFreeTextBoxToolbarColor{}, nil
		},
		StringEqual: func(left, right legacy.Text) (bool, error) {
			f.trace = append(f.trace, "equal:"+show(left)+":"+show(right))
			return (left == nil) == (right == nil) && slices.Equal(left, right), nil
		},
		StringLength: func(value legacy.Text) (int32, error) {
			f.trace = append(f.trace, "length:"+show(value))
			if value == nil {
				return 0, f.failure
			}
			return int32(len(value)), nil
		},
		SubstringFrom: func(value legacy.Text, start int32) (legacy.Text, error) {
			f.trace = append(f.trace, "substring-from:"+show(value)+":"+strconv.Itoa(int(start)))
			if value == nil || start < 0 || int(start) > len(value) {
				return nil, f.failure
			}
			return append(legacy.Text{}, value[start:]...), nil
		},
		Substring: func(value legacy.Text, start, length int32) (legacy.Text, error) {
			f.trace = append(f.trace, "substring:"+show(value)+":"+strconv.Itoa(int(start))+":"+strconv.Itoa(int(length)))
			if value == nil || start < 0 || length < 0 || int64(start)+int64(length) > int64(len(value)) {
				return nil, f.failure
			}
			return append(legacy.Text{}, value[start:start+length]...), nil
		},
		StringReplace: func(value, old, replacement legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "replace:"+show(value)+":"+old.String()+":"+replacement.String())
			if value == nil {
				return nil, f.failure
			}
			return value.Replace(old.String(), replacement.String()), nil
		},
		StringConcat: func(left, right legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "concat:"+show(left)+":"+show(right))
			return append(append(legacy.Text{}, left...), right...), nil
		},
	}
	return f
}

func TestLinkDesktopFreeTextBoxConfigurationAll54DefaultsIncrement(t *testing.T) {
	if len(linkDesktopFreeTextBoxConfigurationSpecs) != 54 {
		t.Fatal("all54 scalar getters required")
	}
	for property, spec := range linkDesktopFreeTextBoxConfigurationSpecs {
		f := desktopFTBConfigurationIncrementFixtureNew()
		value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, property)
		if err != nil || value.Type != spec.typeName || len(f.state) != 0 || f.trace[0] != "state" || f.trace[1] != "get:"+property {
			t.Fatal(property, value, err, f.trace)
		}
		switch spec.defaultKind {
		case "text":
			if value.Text == nil || value.Text.String() != spec.literal {
				t.Fatal(property, value)
			}
		case "bool":
			if value.Boolean != (spec.number != 0) {
				t.Fatal(property, value)
			}
		case "int":
			if value.Int32 != spec.number {
				t.Fatal(property, value)
			}
		case "unit":
			if value.Unit.Type != 1 || value.Unit.Value <= 0 {
				t.Fatal(property, value)
			}
		case "html-color":
			if value.Color.Name.String() != spec.literal {
				t.Fatal(property, value)
			}
		case "empty-color":
			if value.Color.Value != 0 || value.Color.Name != nil {
				t.Fatal(property, value)
			}
		default:
			t.Fatal(property, spec)
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationGoldenFlagsAndModesIncrement(t *testing.T) {
	bools := map[string]bool{
		"ReadOnly": false, "RemoveServerNameFromUrls": true, "RemoveScriptNameFromBookmarks": true,
		"EnableSsl": false, "ConvertHtmlSymbolsToHtmlCodes": true, "AlertClientToChangesInDesignMode": false,
		"EnableCurlyQuotes": true, "AutoHideToolbar": true, "AllowHtmlMode": true, "ShowStatusArea": false,
		"ToolbarBackGroundImage": true, "HtmlModeDefaultsToMonoSpaceFont": true,
		"ButtonOverStyle": true, "ButtonOverImage": false, "ButtonDownStyle": true, "ButtonDownImage": false,
	}
	ints := map[string]int32{
		"PasteMode": 0, "ButtonTitleMode": 0, "HtmlMode": 0, "BreakMode": 1, "DownlevelMode": 0,
		"DownlevelColumns": 0, "DownlevelRows": 0, "StartMode": 1, "AutoConfigure": 0,
		"ScrollbarMode": 1, "ToolbarType": 2, "ButtonType": 0,
	}
	f := desktopFTBConfigurationIncrementFixtureNew()
	for property, want := range bools {
		value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, property)
		if err != nil || value.Boolean != want {
			t.Fatal(property, value, err)
		}
	}
	for property, want := range ints {
		value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, property)
		if err != nil || value.Int32 != want {
			t.Fatal(property, value, err)
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationGoldenTitlesAndPathsIncrement(t *testing.T) {
	want := map[string]string{
		"FontFacesMenuTitle": "\u5b57\u4f53", "FontSizesMenuTitle": "\u5b57\u53f7",
		"FontForeColorsMenuTitle": "\u5b57\u4f53\u989c\u8272", "FontBackColorsMenuTitle": "\u80cc\u666f\u8272",
		"SymbolsMenuTitle": "\u7b26\u53f7", "StyleMenuTitle": "\u6837\u5f0f",
		"InsertHtmlMenuTitle": "\u63d2\u5165 HTML", "ParagraphMenuTitle": "\u6bb5\u843d\u6837\u5f0f",
		"ButtonPath": "", "ButtonFileExtention": "gif", "HelperFilesPath": "", "HelperFilesParameters": "", "ImageGalleryPath": "images",
	}
	f := desktopFTBConfigurationIncrementFixtureNew()
	for property, text := range want {
		value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, property)
		if err != nil || value.Text.String() != text {
			t.Fatal(property, value, err)
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationFreshUnitAndColorDefaultsIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	for _, property := range []string{"Width", "Width", "Height", "BackColor", "GutterBackColor", "EditorBorderColorLight", "EditorBorderColorDark", "GutterBorderColorLight", "GutterBorderColorDark", "ToolbarBackColor"} {
		if _, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, property); err != nil {
			t.Fatal(property, err)
		}
	}
	calls := []string{}
	for _, stage := range f.trace {
		if stage != "state" && len(stage) >= 4 && stage[:4] == "get:" {
			continue
		}
		if stage != "state" {
			calls = append(calls, stage)
		}
	}
	want := []string{"unit:610px", "unit:610px", "unit:300px", "color:#9EBEF5", "color:#81A9E2", "color:#808080", "color:#808080", "color:#FFFFFF", "color:#808080", "Color.Empty"}
	if !reflect.DeepEqual(calls, want) || len(f.state) != 0 {
		t.Fatal(calls, f.state)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationStoredValuesCastAndUnboxIncrement(t *testing.T) {
	for property, spec := range linkDesktopFreeTextBoxConfigurationSpecs {
		f := desktopFTBConfigurationIncrementFixtureNew()
		if spec.typeName == "System.String" {
			f.state[property] = legacy.Text{}
		} else {
			f.state[property] = &LinkDesktopFreeTextBoxConfigurationValue{Type: spec.typeName, Int32: -271, Boolean: false, Unit: LinkDesktopFreeTextBoxToolbarUnit{Type: 4, Value: 27}, Color: LinkDesktopFreeTextBoxToolbarColor{Value: 18}}
		}
		value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, property)
		if err != nil {
			t.Fatal(property, err)
		}
		if spec.typeName == "System.String" {
			if value.Text == nil || len(value.Text) != 0 || !reflect.DeepEqual(f.trace, []string{"state", "get:" + property, "cast:System.String"}) {
				t.Fatal(property, value, f.trace)
			}
		} else if value.Int32 != -271 || !reflect.DeepEqual(f.trace, []string{"state", "get:" + property, "unbox:" + spec.typeName, "load:" + spec.loadOpcode + ":" + spec.typeName}) {
			t.Fatal(property, value, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationWrongEnumBoxIsNotNumericConversionIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	f.state["PasteMode"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Int32", Int32: 0}
	if _, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "PasteMode"); err != f.failure || len(f.trace) != 3 {
		t.Fatal("unbox cannot accept Int32 as enum even when zero", err, f.trace)
	}
	f.trace = nil
	f.state["ReadOnly"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.String", Text: legacy.TextFromString("true")}
	if _, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "ReadOnly"); err != f.failure || len(f.trace) != 3 {
		t.Fatal("no Convert.ToBoolean", err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationSetterFormalTypeAndNoRangeChecksIncrement(t *testing.T) {
	for property, spec := range linkDesktopFreeTextBoxConfigurationSpecs {
		f := desktopFTBConfigurationIncrementFixtureNew()
		argument := LinkDesktopFreeTextBoxConfigurationValue{Type: "ignored Go caller tag", Text: legacy.TextFromString("cfg"), Int32: -2147483648, Boolean: false, Unit: LinkDesktopFreeTextBoxToolbarUnit{Type: 1, Value: -10}}
		if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, property, argument); err != nil {
			t.Fatal(property, err)
		}
		if spec.typeName == "System.String" {
			if _, ok := f.state[spec.setterKey].(legacy.Text); !ok {
				t.Fatal(property, f.state[spec.setterKey])
			}
		} else {
			stored, ok := f.state[spec.setterKey].(*LinkDesktopFreeTextBoxConfigurationValue)
			if !ok || stored.Type != spec.typeName || stored.Int32 != -2147483648 || stored.Unit.Value != -10 || !reflect.DeepEqual(f.trace, []string{"state", "box:" + spec.typeName, "set:" + spec.setterKey}) {
				t.Fatal(property, stored, f.trace)
			}
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationNullVersusEmptyStringIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ButtonFileExtention", LinkDesktopFreeTextBoxConfigurationValue{}); err != nil || f.state["ButtonFileExtention"] != nil {
		t.Fatal(err, f.state)
	}
	value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "ButtonFileExtention")
	if err != nil || value.Text.String() != "gif" {
		t.Fatal(value, err)
	}
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ButtonFileExtention", LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.Text{}}); err != nil {
		t.Fatal(err)
	}
	value, err = ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "ButtonFileExtention")
	if err != nil || value.Text == nil || len(value.Text) != 0 {
		t.Fatal(value, err)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationAll13ArraySetterIdentityIncrement(t *testing.T) {
	for property := range linkDesktopFreeTextBoxMenuDefaults {
		f := desktopFTBConfigurationIncrementFixtureNew()
		array := &struct{ Name string }{Name: property}
		if err := SetLinkDesktopFreeTextBoxMenuArray(f.steps, property, array); err != nil || f.state[property] != array || !reflect.DeepEqual(f.trace, []string{"state", "set:" + property}) {
			t.Fatal(property, err, f.trace)
		}
		if err := SetLinkDesktopFreeTextBoxMenuArray(f.steps, property, nil); err != nil || f.state[property] != nil {
			t.Fatal(property, err, f.state)
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationReceiverBeforeBoxIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	f.steps.ViewState = func() (any, error) { f.trace = append(f.trace, "state:null"); return nil, nil }
	f.steps.StateSet = func(bag any, key legacy.Text, value any) error {
		f.trace = append(f.trace, "set:null")
		if bag != nil || value.(*LinkDesktopFreeTextBoxConfigurationValue).Type != "System.Boolean" {
			t.Fatal(bag, value)
		}
		return f.failure
	}
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ReadOnly", LinkDesktopFreeTextBoxConfigurationValue{}); err != f.failure || !reflect.DeepEqual(f.trace, []string{"state:null", "box:System.Boolean", "set:null"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationFailuresDoNotDefaultOrWriteIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	f.steps.StateItem = func(any, legacy.Text) (any, error) { return nil, f.failure }
	if _, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "Width"); err != f.failure || !reflect.DeepEqual(f.trace, []string{"state"}) {
		t.Fatal(err, f.trace)
	}
	f = desktopFTBConfigurationIncrementFixtureNew()
	f.steps.Box = func(LinkDesktopFreeTextBoxConfigurationValue) (any, error) { return nil, f.failure }
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ToolbarType", LinkDesktopFreeTextBoxConfigurationValue{}); err != f.failure || len(f.state) != 0 {
		t.Fatal(err, f.state)
	}
	f.steps.Box = func(LinkDesktopFreeTextBoxConfigurationValue) (any, error) { return nil, nil }
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ToolbarType", LinkDesktopFreeTextBoxConfigurationValue{}); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) || len(f.state) != 0 {
		t.Fatal(err, f.state)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationUnboxedLoadFailureIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	f.state["Width"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Web.UI.WebControls.Unit"}
	f.steps.ReadUnboxed = func(address any, opcode, typeName string) (LinkDesktopFreeTextBoxConfigurationValue, error) {
		f.trace = append(f.trace, "failed-load:"+opcode+":"+typeName)
		return LinkDesktopFreeTextBoxConfigurationValue{}, f.failure
	}
	want := []string{"state", "get:Width", "unbox:System.Web.UI.WebControls.Unit", "failed-load:ldobj:System.Web.UI.WebControls.Unit"}
	if _, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "Width"); err != f.failure || !reflect.DeepEqual(f.trace, want) {
		t.Fatal("load failure must not become a default Unit", err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationAdaptersAreLazyIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	f.steps.CastString = nil
	if value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "ToolbarLayout"); err != nil || value.Text == nil || len(value.Text) != 0 {
		t.Fatal(value, err)
	}
	f.state["ToolbarLayout"] = legacy.Text{}
	if _, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "ToolbarLayout"); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal(err)
	}
	f.steps.EmptyColor = nil
	if _, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "ToolbarBackColor"); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal(err)
	}
	f.steps.StringLength = nil
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "HelperFilesPath", LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.Text{}}); err != nil {
		t.Fatal("empty helper path does not call Length", err)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationHelperPathAppendsEvenSlashIncrement(t *testing.T) {
	for _, test := range []struct{ input, output string }{
		{"", ""}, {"helpers", "helpers/"}, {"/helpers/", "/helpers//"}, {"/", "//"},
	} {
		f := desktopFTBConfigurationIncrementFixtureNew()
		if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "HelperFilesPath", LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.TextFromString(test.input)}); err != nil || f.state["HelperFilesPath"].(legacy.Text).String() != test.output {
			t.Fatal(test, err, f.state, f.trace)
		}
	}
	f := desktopFTBConfigurationIncrementFixtureNew()
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "HelperFilesPath", LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.TextFromString("a/")}); err != nil {
		t.Fatal(err)
	}
	want := []string{"equal:a/:", "length:a/", "substring-from:a/:2", "equal::/", "concat:a/:/", "state", "set:HelperFilesPath"}
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationHelperNullFailsBeforeStateIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "HelperFilesPath", LinkDesktopFreeTextBoxConfigurationValue{}); err != f.failure || !reflect.DeepEqual(f.trace, []string{"equal:<null>:", "length:<null>"}) || len(f.state) != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationGalleryDiscardReplaceAndTrimOnceIncrement(t *testing.T) {
	for _, test := range []struct{ input, output string }{
		{"images", "images"}, {"/images/", "images"}, {"//images//", "/images/"}, {"//", ""}, {"///", "/"},
		{"\\images\\leaf\\", "\\images\\leaf\\"},
	} {
		f := desktopFTBConfigurationIncrementFixtureNew()
		if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ImageGalleryPath", LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.TextFromString(test.input)}); err != nil || f.state["ImageGalleryPath"].(legacy.Text).String() != test.output {
			t.Fatal(test, err, f.state, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationGalleryNullEmptySlashFailuresIncrement(t *testing.T) {
	for _, input := range []legacy.Text{nil, legacy.Text{}, legacy.TextFromString("/")} {
		f := desktopFTBConfigurationIncrementFixtureNew()
		if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ImageGalleryPath", LinkDesktopFreeTextBoxConfigurationValue{Text: input}); err != f.failure || len(f.state) != 0 || slices.Contains(f.trace, "state") {
			t.Fatal(input, err, f.trace)
		}
	}
	f := desktopFTBConfigurationIncrementFixtureNew()
	err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ImageGalleryPath", LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.TextFromString("/")})
	want := []string{"replace:/:\\:/", "substring:/:0:1", "equal:/:/", "length:/", "substring:/:1:0", "length:", "substring::-1:1"}
	if err != f.failure || !reflect.DeepEqual(f.trace, want) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationGalleryGetterStateAfterTransformsIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ImageGalleryPath", LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.TextFromString("/a/")}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"replace:/a/:\\:/", "substring:/a/:0:1", "equal:/:/", "length:/a/",
		"substring:/a/:1:2", "length:a/", "substring:a/:1:1", "equal:/:/", "length:a/",
		"substring:a/:0:1", "state", "set:ImageGalleryPath",
	}
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationFreshStateAndUnsupportedNamesIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	f.state["ToolbarType"] = &LinkDesktopFreeTextBoxConfigurationValue{Type: "FreeTextBoxControls.ToolbarType", Int32: 1}
	value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "ToolbarType")
	if err != nil || value.Int32 != 1 {
		t.Fatal(value, err)
	}
	f.state = map[string]any{"ToolbarType": &LinkDesktopFreeTextBoxConfigurationValue{Type: "FreeTextBoxControls.ToolbarType", Int32: 27}}
	value, err = ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "ToolbarType")
	if err != nil || value.Int32 != 27 {
		t.Fatal("do not cache bag/value", value, err)
	}
	for _, property := range []string{"ButtonFileExtension", "ToolbarBackgroundImage", "toolbarType", "FontFacesMenuList"} {
		f.trace = nil
		if _, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, property); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) || len(f.trace) != 0 {
			t.Fatal("no corrected spelling/alias or array misdispatch", property, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationPathsPreserveUTF16Increment(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	helper := legacy.Text{0xd800, 'x', '/'}
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "HelperFilesPath", LinkDesktopFreeTextBoxConfigurationValue{Text: helper}); err != nil || !slices.Equal(f.state["HelperFilesPath"].(legacy.Text), legacy.Text{0xd800, 'x', '/', '/'}) {
		t.Fatal(err, f.state)
	}
	gallery := legacy.Text{0xd800, '\\', 0xdc00}
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "ImageGalleryPath", LinkDesktopFreeTextBoxConfigurationValue{Text: gallery}); err != nil || !slices.Equal(f.state["ImageGalleryPath"].(legacy.Text), gallery) {
		t.Fatal("discarded Replace must not erase backslash or surrogate units", err, f.state)
	}
}

func TestLinkDesktopFreeTextBoxConfigurationStringOperatorNullSemanticsIncrement(t *testing.T) {
	p := LinkDesktopFreeTextBoxConfigurationSteps{}
	for _, test := range []struct {
		left, right legacy.Text
		want        bool
	}{
		{nil, nil, true}, {nil, legacy.Text{}, false}, {legacy.Text{}, nil, false},
		{legacy.Text{}, legacy.Text{}, true}, {legacy.Text{0xd800}, legacy.Text{0xd800}, true},
		{legacy.Text{0xd800}, legacy.Text{0xfffd}, false},
	} {
		if equal, err := p.equal(test.left, test.right); err != nil || equal != test.want {
			t.Fatal(test, equal, err)
		}
	}
}

func TestLinkDesktopFreeTextBoxConfigurationInsertHtmlSetterWrongKeyIncrement(t *testing.T) {
	f := desktopFTBConfigurationIncrementFixtureNew()
	if err := SetLinkDesktopFreeTextBoxConfiguration(f.steps, "InsertHtmlMenuTitle", LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.TextFromString("custom")}); err != nil {
		t.Fatal(err)
	}
	if _, exists := f.state["InsertHtmlMenuTitle"]; exists || f.state["InsertHtmlTitle"].(legacy.Text).String() != "custom" {
		t.Fatal("native setter writes InsertHtmlTitle, not the getter key", f.state)
	}
	value, err := ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "InsertHtmlMenuTitle")
	if err != nil || value.Text.String() != "\u63d2\u5165 HTML" || !reflect.DeepEqual(f.trace, []string{"state", "set:InsertHtmlTitle", "state", "get:InsertHtmlMenuTitle"}) {
		t.Fatal(value, err, f.trace)
	}
	f.state["InsertHtmlMenuTitle"] = legacy.TextFromString("restored")
	value, err = ReadLinkDesktopFreeTextBoxConfiguration(f.steps, "InsertHtmlMenuTitle")
	if err != nil || value.Text.String() != "restored" {
		t.Fatal("getter must keep its original, separate key", value, err)
	}
}
