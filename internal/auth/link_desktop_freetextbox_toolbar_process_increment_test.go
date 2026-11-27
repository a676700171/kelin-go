package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFTBToolbarProcessIncrementFixture struct {
	steps  LinkDesktopFreeTextBoxToolbarProcessSteps
	trace  []string
	arrays map[string]any
	pool   map[string]*LinkDesktopFreeTextBoxInternedString
	bounds error
}

func desktopFTBToolbarProcessIncrementNew() *desktopFTBToolbarProcessIncrementFixture {
	f := &desktopFTBToolbarProcessIncrementFixture{
		arrays: map[string]any{}, pool: map[string]*LinkDesktopFreeTextBoxInternedString{},
		bounds: errors.New("original array failure fixture"),
	}
	base := LinkDesktopFreeTextBoxToolbarProcessSteps{}
	f.steps = LinkDesktopFreeTextBoxToolbarProcessSteps{
		Control: &struct{ ID string }{ID: "control-owner"},
		ControlText: func(property string) (legacy.Text, error) {
			f.trace = append(f.trace, "control:"+property)
			return legacy.TextFromString("value:" + property), nil
		},
		ItemText: func(item any, property string) (legacy.Text, error) {
			f.trace = append(f.trace, "get:"+property)
			return base.itemText(item, property)
		},
		SetItemText: func(item any, property string, value legacy.Text) error {
			f.trace = append(f.trace, "set:"+property)
			return base.setItemText(item, property, value)
		},
		StringReplace: func(value, old, replacement legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "replace:"+old.String())
			if value == nil {
				return nil, f.bounds
			}
			return value.Replace(old.String(), replacement.String()), nil
		},
		StringToLower: func(value legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "lower")
			// ASCII fixture only; no assertion about current CLR culture.
			return desktopFTBToolbarFactoryIncrementSteps(nil).StringToLower(value)
		},
		LoadInternedLiteral: func(value legacy.Text) (*LinkDesktopFreeTextBoxInternedString, error) {
			key := value.String()
			f.trace = append(f.trace, "literal:"+key)
			if f.pool[key] == nil {
				f.pool[key] = &LinkDesktopFreeTextBoxInternedString{Value: value}
			}
			return f.pool[key], nil
		},
		StringIsInterned: func(value legacy.Text) (*LinkDesktopFreeTextBoxInternedString, error) {
			f.trace = append(f.trace, "intern:"+value.String())
			return f.pool[value.String()], nil
		},
		Page: func() (any, error) {
			f.trace = append(f.trace, "page")
			return "page-owner", nil
		},
		GetPostBackEventReference: func(page, control any, argument legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "postback:"+argument.String())
			if page != "page-owner" || control != f.steps.Control || argument.String() != "${command}" {
				return nil, errors.New("wrong Page/control/argument fixture")
			}
			return legacy.TextFromString("__doPostBack('ftb-owner','${command}')"), nil
		},
		RegexReplace: func(input, pattern, replacement legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "regex")
			if pattern.String() != "<POSTBACK>(?<command>[^<]+)</POSTBACK>" {
				return nil, errors.New("wrong default-overload pattern fixture")
			}
			// A single Save-marker fixture, not an implementation of CLR Regex.
			replacement = replacement.Replace("${command}", "Save")
			return input.Replace("<POSTBACK>Save</POSTBACK>", replacement.String()), nil
		},
		Array: func(property string) (any, error) {
			f.trace = append(f.trace, "array:"+property)
			return f.arrays[property], nil
		},
		ArrayLength: func(array any) (int32, error) {
			switch array := array.(type) {
			case []legacy.Text:
				if array != nil {
					return int32(len(array)), nil
				}
			case []LinkDesktopFreeTextBoxToolbarColor:
				if array != nil {
					return int32(len(array)), nil
				}
			}
			return 0, f.bounds
		},
		StringElement: func(array any, index int32) (legacy.Text, error) {
			values, ok := array.([]legacy.Text)
			if !ok || index < 0 || int(index) >= len(values) {
				return nil, f.bounds
			}
			return values[index], nil
		},
		ColorElement: func(array any, index int32) (LinkDesktopFreeTextBoxToolbarColor, error) {
			values, ok := array.([]LinkDesktopFreeTextBoxToolbarColor)
			if !ok || index < 0 || int(index) >= len(values) {
				return LinkDesktopFreeTextBoxToolbarColor{}, f.bounds
			}
			return values[index], nil
		},
		ColorToHtml: func(value LinkDesktopFreeTextBoxToolbarColor) (legacy.Text, error) {
			f.trace = append(f.trace, "FreeTextBox.ColorToHtml")
			return legacy.TextFromString("fixture-color"), nil
		},
		NewException: func(message legacy.Text) error {
			f.trace = append(f.trace, "exception:"+message.String())
			return errors.New(message.String())
		},
	}
	return f
}

func desktopFTBToolbarProcessIncrementButton(t *testing.T, name string) *LinkDesktopFreeTextBoxToolbarButton {
	t.Helper()
	item, ok := NewLinkDesktopFreeTextBoxToolbarItem(name)
	if !ok {
		t.Fatal(name)
	}
	return item.(*LinkDesktopFreeTextBoxToolbarButton)
}

func desktopFTBToolbarProcessIncrementDropdown(t *testing.T, name string) *LinkDesktopFreeTextBoxToolbarDropdown {
	t.Helper()
	item, ok := NewLinkDesktopFreeTextBoxToolbarItem(name)
	if !ok {
		t.Fatal(name)
	}
	return item.(*LinkDesktopFreeTextBoxToolbarDropdown)
}

func TestLinkDesktopFreeTextBoxToolbarProcessSaveOrderIncrement(t *testing.T) {
	f := desktopFTBToolbarProcessIncrementNew()
	idCalls := 0
	f.steps.ControlText = func(property string) (legacy.Text, error) {
		f.trace = append(f.trace, "control:"+property)
		if property != "ID" {
			t.Fatal(property)
		}
		idCalls++
		if idCalls == 1 {
			return legacy.TextFromString("function-id"), nil
		}
		return legacy.TextFromString("script-id"), nil
	}
	button := desktopFTBToolbarProcessIncrementButton(t, "Save")
	if err := ProcessLinkDesktopFreeTextBoxToolbarButton(f.steps, button); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"get:Function", "control:ID", "replace:CLIENTID", "set:Function",
		"get:ScriptBlock", "control:ID", "replace:CLIENTID", "set:ScriptBlock",
		"get:ScriptBlock", "page", "postback:${command}", "regex", "set:ScriptBlock",
		"literal:insertimagefromgallery", "get:Name", "lower", "intern:save",
	}
	if !reflect.DeepEqual(f.trace, want) || idCalls != 2 || button.Function.String() != "FTB_Save_function-id" {
		t.Fatal(f.trace, button.Function.String())
	}
	script := button.ScriptBlock.String()
	if !strings.Contains(script, "FTB_Save_script-id") || !strings.Contains(script, "document.getElementById('script-id')") || !strings.Contains(script, "__doPostBack('ftb-owner','Save')") || strings.Contains(script, "<POSTBACK>") {
		t.Fatal(script)
	}
}

func TestLinkDesktopFreeTextBoxToolbarProcessNoMatchStillPageIncrement(t *testing.T) {
	f := desktopFTBToolbarProcessIncrementNew()
	button := desktopFTBToolbarProcessIncrementButton(t, "Bold")
	before := button.ScriptBlock.String()
	if err := ProcessLinkDesktopFreeTextBoxToolbarButton(f.steps, button); err != nil || before != button.ScriptBlock.String() {
		t.Fatal(err, button)
	}
	for _, stage := range []string{"page", "postback:${command}", "regex"} {
		if !strings.Contains(strings.Join(f.trace, "|"), stage) {
			t.Fatal(f.trace)
		}
	}
	f.steps.Page = nil
	if err := ProcessLinkDesktopFreeTextBoxToolbarButton(f.steps, button); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal("no-match does not skip missing Page", err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarProcessGalleryInternIdentityIncrement(t *testing.T) {
	for _, shared := range []bool{true, false} {
		f := desktopFTBToolbarProcessIncrementNew()
		button := desktopFTBToolbarProcessIncrementButton(t, "InsertImageFromGallery")
		f.steps.StringIsInterned = func(value legacy.Text) (*LinkDesktopFreeTextBoxInternedString, error) {
			if shared {
				return f.pool[value.String()], nil
			}
			return &LinkDesktopFreeTextBoxInternedString{Value: value}, nil
		}
		if err := ProcessLinkDesktopFreeTextBoxToolbarButton(f.steps, button); err != nil {
			t.Fatal(err)
		}
		hasMarker := strings.Contains(button.ScriptBlock.String(), "IMAGEGALLERYPATH")
		if hasMarker == shared {
			t.Fatal("must use intern identity, not text equality", shared, button.ScriptBlock.String())
		}
		found := strings.Contains(strings.Join(f.trace, "|"), "control:ImageGalleryPath")
		if found != shared {
			t.Fatal(shared, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarProcessFailureKeepsSettersIncrement(t *testing.T) {
	f := desktopFTBToolbarProcessIncrementNew()
	button := desktopFTBToolbarProcessIncrementButton(t, "Save")
	failure := errors.New("original Regex failure fixture")
	f.steps.RegexReplace = func(_, _, _ legacy.Text) (legacy.Text, error) { return nil, failure }
	if err := ProcessLinkDesktopFreeTextBoxToolbarButton(f.steps, button); err != failure {
		t.Fatal(err)
	}
	if button.Function.String() != "FTB_Save_value:ID" || strings.Contains(button.ScriptBlock.String(), "CLIENTID") || !strings.Contains(button.ScriptBlock.String(), "<POSTBACK>Save</POSTBACK>") || strings.Contains(strings.Join(f.trace, "|"), "literal:") {
		t.Fatal(button, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownPopulatedSkipsEverythingIncrement(t *testing.T) {
	dropdown := desktopFTBToolbarProcessIncrementDropdown(t, "FontFacesMenu")
	title := dropdown.Title.String()
	dropdown.Items.Values = []any{"already populated"}
	if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(LinkDesktopFreeTextBoxToolbarProcessSteps{}, dropdown); err != nil || dropdown.Title.String() != title {
		t.Fatal(err, dropdown)
	}
	// IL brtrue includes any nonzero count, not merely positive values.
	dropdown.Items.Values = nil
	p := LinkDesktopFreeTextBoxToolbarProcessSteps{DropdownCount: func(*LinkDesktopFreeTextBoxToolbarDropdownItems) (int32, error) { return -1, nil }}
	if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(p, dropdown); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownEightMenusIncrement(t *testing.T) {
	canonical := []string{"FontFacesMenu", "FontSizesMenu", "FontForeColorsMenu", "FontBackColorsMenu", "StyleMenu", "InsertHtmlMenu", "SymbolsMenu", "ParagraphMenu"}
	for index, key := range canonical {
		f := desktopFTBToolbarProcessIncrementNew()
		menu := linkDesktopFreeTextBoxProcessMenus[index]
		f.arrays["FontForeColorsMenuNames"] = []legacy.Text{legacy.TextFromString("fore")}
		f.arrays["FontForeColorsMenuList"] = []LinkDesktopFreeTextBoxToolbarColor{{Value: 100}}
		f.arrays[menu.names] = []legacy.Text{legacy.TextFromString("name&")}
		if menu.colored {
			f.arrays[menu.values] = []LinkDesktopFreeTextBoxToolbarColor{{Value: 200}}
		} else {
			f.arrays[menu.values] = []legacy.Text{legacy.TextFromString("value&")}
		}
		dropdown := desktopFTBToolbarProcessIncrementDropdown(t, key)
		if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown); err != nil || len(dropdown.Items.Values) != 1 || dropdown.Title.String() != "value:"+menu.title {
			t.Fatal(key, err, dropdown)
		}
		item := dropdown.Items.Values[0].(*LinkDesktopFreeTextBoxToolbarListItem)
		wantName, wantValue := "name&", "value&"
		if menu.names == menu.values {
			wantName = wantValue
		}
		if menu.symbols {
			wantValue = "value&amp;"
		}
		if menu.colored {
			wantValue = "fixture-color"
			if item.BackColor.Value != 200 {
				t.Fatal(key, item)
			}
		} else if item.BackColor.Value != 0 || item.BackColor.State != 0 || item.BackColor.KnownColor != 0 || item.BackColor.Name != nil {
			t.Fatal(key, item)
		}
		if item.Name.String() != wantName || item.Value.String() != wantValue {
			t.Fatal(key, item)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownMismatchMessagesIncrement(t *testing.T) {
	cases := []struct{ key, message string }{
		{"FontForeColorsMenu", "\u5c5e\u6027 FontForeColorsMenuNames \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u548c\u5c5e\u6027 FontForeColorsMenuList \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u4e0d\u4e00\u81f4\u3002"},
		{"FontBackColorsMenu", "\u5c5e\u6027 FontBackColorsMenuNames \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u548c\u5c5e\u6027 FontBackColorsMenuList \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u4e0d\u4e00\u81f4\u3002"},
		{"ParagraphMenu", "\u5c5e\u6027 ParagraphNames \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u548c\u5c5e\u6027 ParagraphMenuList \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u4e0d\u4e00\u81f4\u3002"},
	}
	for _, test := range cases {
		f := desktopFTBToolbarProcessIncrementNew()
		f.arrays["FontForeColorsMenuNames"] = []legacy.Text{legacy.TextFromString("fore")}
		f.arrays["FontForeColorsMenuList"] = []LinkDesktopFreeTextBoxToolbarColor{}
		dropdown := desktopFTBToolbarProcessIncrementDropdown(t, test.key)
		title := dropdown.Title.String()
		err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown)
		if err == nil || err.Error() != test.message || dropdown.Title.String() != title || len(dropdown.Items.Values) != 0 {
			t.Fatal(test.key, err, dropdown)
		}
		want := []string{"array:FontForeColorsMenuNames", "array:FontForeColorsMenuList", "exception:" + test.message}
		if !reflect.DeepEqual(f.trace[len(f.trace)-3:], want) {
			t.Fatal(f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownWrongForeChecksIncrement(t *testing.T) {
	for _, key := range []string{"FontBackColorsMenu", "ParagraphMenu"} {
		f := desktopFTBToolbarProcessIncrementNew()
		f.arrays["FontForeColorsMenuNames"] = []legacy.Text{}
		f.arrays["FontForeColorsMenuList"] = []LinkDesktopFreeTextBoxToolbarColor{}
		dropdown := desktopFTBToolbarProcessIncrementDropdown(t, key)
		if key == "FontBackColorsMenu" {
			f.arrays["FontBackColorsMenuNames"] = []legacy.Text{legacy.TextFromString("back")}
			f.arrays["FontBackColorsMenuList"] = []LinkDesktopFreeTextBoxToolbarColor{}
		} else {
			f.arrays["ParagraphMenuNames"] = []legacy.Text{}
			f.arrays["ParagraphMenuList"] = []legacy.Text{legacy.TextFromString("<p>")}
		}
		err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown)
		if err != f.bounds || !strings.HasPrefix(dropdown.Title.String(), "value:") || strings.Contains(strings.Join(f.trace, "|"), "exception:") {
			t.Fatal("own mismatch is not validated; native element fails after Title", key, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownFreshArraysAndReceiverIncrement(t *testing.T) {
	f := desktopFTBToolbarProcessIncrementNew()
	dropdown := desktopFTBToolbarProcessIncrementDropdown(t, "FontFacesMenu")
	original := dropdown.Items
	replacement := &LinkDesktopFreeTextBoxToolbarDropdownItems{}
	calls := 0
	f.steps.Array = func(property string) (any, error) {
		if property != "FontFacesMenuList" {
			t.Fatal(property)
		}
		calls++
		switch calls {
		case 1:
			return []legacy.Text{legacy.TextFromString("length")}, nil
		case 2:
			dropdown.Items = replacement
			return []legacy.Text{legacy.TextFromString("display")}, nil
		case 3:
			return []legacy.Text{legacy.TextFromString("value")}, nil
		default:
			return []legacy.Text{}, nil
		}
	}
	if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown); err != nil || calls != 4 || len(original.Values) != 1 || len(replacement.Values) != 0 {
		t.Fatal(err, calls, original, replacement)
	}
	item := original.Values[0].(*LinkDesktopFreeTextBoxToolbarListItem)
	if item.Name.String() != "display" || item.Value.String() != "value" {
		t.Fatal(item)
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownFreshColorReadsIncrement(t *testing.T) {
	f := desktopFTBToolbarProcessIncrementNew()
	dropdown := desktopFTBToolbarProcessIncrementDropdown(t, "FontForeColorsMenu")
	f.arrays["FontForeColorsMenuNames"] = []legacy.Text{legacy.TextFromString("color")}
	f.arrays["FontForeColorsMenuList"] = []LinkDesktopFreeTextBoxToolbarColor{{Value: 10}}
	f.steps.ColorToHtml = func(value LinkDesktopFreeTextBoxToolbarColor) (legacy.Text, error) {
		if value.Value != 10 {
			t.Fatal(value)
		}
		f.arrays["FontForeColorsMenuList"] = []LinkDesktopFreeTextBoxToolbarColor{{Value: 20, Name: legacy.TextFromString("fresh")}}
		return legacy.TextFromString("first-value"), nil
	}
	if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown); err != nil {
		t.Fatal(err)
	}
	item := dropdown.Items.Values[0].(*LinkDesktopFreeTextBoxToolbarListItem)
	if item.Value.String() != "first-value" || item.BackColor.Value != 20 || item.BackColor.Name.String() != "fresh" {
		t.Fatal(item)
	}
	f.arrays["FontForeColorsMenuList"].([]LinkDesktopFreeTextBoxToolbarColor)[0].Name[0] = 'X'
	if item.BackColor.Name.String() != "fresh" {
		t.Fatal("Color value/name must be copied into the constructed item", item)
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownPartialItemsOnBoundsIncrement(t *testing.T) {
	for _, test := range []struct{ key, names, values string }{
		{"StyleMenu", "StyleMenuNames", "StyleMenuList"},
		{"InsertHtmlMenu", "InsertHtmlMenuNames", "InsertHtmlMenuList"},
	} {
		f := desktopFTBToolbarProcessIncrementNew()
		f.arrays[test.names] = []legacy.Text{legacy.TextFromString("first")}
		f.arrays[test.values] = []legacy.Text{legacy.TextFromString("one"), legacy.TextFromString("two")}
		dropdown := desktopFTBToolbarProcessIncrementDropdown(t, test.key)
		if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown); err != f.bounds || len(dropdown.Items.Values) != 1 || !strings.HasPrefix(dropdown.Title.String(), "value:") {
			t.Fatal(test.key, err, dropdown)
		}
		if strings.Contains(strings.Join(f.trace, "|"), "FontForeColors") || strings.Contains(strings.Join(f.trace, "|"), "exception:") {
			t.Fatal(f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownSymbolsOnlyValueEscapesIncrement(t *testing.T) {
	f := desktopFTBToolbarProcessIncrementNew()
	f.arrays["SymbolsMenuList"] = []legacy.Text{legacy.TextFromString("&amp;<raw>")}
	dropdown := desktopFTBToolbarProcessIncrementDropdown(t, "SymbolsMenu")
	if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown); err != nil {
		t.Fatal(err)
	}
	item := dropdown.Items.Values[0].(*LinkDesktopFreeTextBoxToolbarListItem)
	if item.Name.String() != "&amp;<raw>" || item.Value.String() != "&amp;amp;<raw>" {
		t.Fatal(item)
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownNullAndUnknownIncrement(t *testing.T) {
	f := desktopFTBToolbarProcessIncrementNew()
	dropdown := desktopFTBToolbarProcessIncrementDropdown(t, "FontForeColorsMenu")
	title := dropdown.Title.String()
	if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown); err != f.bounds || dropdown.Title.String() != title {
		t.Fatal("null array not empty and no title commit", err, dropdown)
	}
	dropdown.Name = legacy.TextFromString("unknown-menu")
	f.trace = nil
	if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown); err != nil || strings.Contains(strings.Join(f.trace, "|"), "array:") {
		t.Fatal(err, f.trace)
	}
	wantTail := []string{"get:Name", "lower", "intern:unknown-menu"}
	if len(f.trace) != 11 || !reflect.DeepEqual(f.trace[8:], wantTail) {
		t.Fatal("seed eight literals before fresh Name/ToLower/IsInterned", f.trace)
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownConstructorReceiverIncrement(t *testing.T) {
	f := desktopFTBToolbarProcessIncrementNew()
	dropdown := desktopFTBToolbarProcessIncrementDropdown(t, "FontSizesMenu")
	f.arrays["FontSizesMenuList"] = []legacy.Text{legacy.TextFromString("4")}
	original := dropdown.Items
	next := &LinkDesktopFreeTextBoxToolbarDropdownItems{}
	f.steps.NewListItem = func(name, value legacy.Text, color LinkDesktopFreeTextBoxToolbarColor) (any, error) {
		dropdown.Items = next
		return NewLinkDesktopFreeTextBoxToolbarListItem(name, value, color), nil
	}
	if err := ProcessLinkDesktopFreeTextBoxToolbarDropdown(f.steps, dropdown); err != nil || len(original.Values) != 1 || len(next.Values) != 0 {
		t.Fatal(err, original, next)
	}
}

func TestLinkDesktopFreeTextBoxToolbarTraversalFreshAndExactTypesIncrement(t *testing.T) {
	items := []any{"dropdown", "button", "derived"}
	typeCalls := map[string]int{}
	var reads, counts int
	var dispatched []string
	p := LinkDesktopFreeTextBoxToolbarProcessTraversal{
		Toolbars:     func() (any, error) { reads++; return "list", nil },
		ToolbarCount: func(list any) (int32, error) { return 1, nil },
		ToolbarAt:    func(list any, index int32) (any, error) { return "toolbar", nil },
		Items:        func(toolbar any) (any, error) { return "items", nil },
		ItemCount:    func(list any) (int32, error) { counts++; return int32(len(items)), nil },
		ItemAt:       func(list any, index int32) (any, error) { return items[index], nil },
		GetType: func(item any) (string, error) {
			name := item.(string)
			typeCalls[name]++
			switch name {
			case "dropdown":
				return "FreeTextBoxControls.ToolbarDropDownList", nil
			case "button":
				return "FreeTextBoxControls.ToolbarButton", nil
			default:
				return "Fixture.DerivedToolbarButton", nil
			}
		},
		ProcessDropdown: func(item any) error {
			dispatched = append(dispatched, "dropdown")
			items = append(items, "separator")
			return nil
		},
		ProcessButton: func(item any) error { dispatched = append(dispatched, "button"); return nil },
	}
	if err := SetUpLinkDesktopFreeTextBoxToolbarItems(p); err != nil || !reflect.DeepEqual(dispatched, []string{"dropdown", "button"}) || counts != 5 || reads != 11 {
		t.Fatal(err, dispatched, counts, reads)
	}
	if !reflect.DeepEqual(typeCalls, map[string]int{"dropdown": 1, "button": 2, "derived": 2, "separator": 2}) {
		t.Fatal(typeCalls)
	}
}

func TestLinkDesktopFreeTextBoxToolbarTraversalSecondTypeAndFailureIncrement(t *testing.T) {
	calls, dispatches, countCalls := 0, 0, 0
	failure := errors.New("original virtual ProcessToolbarButton failure fixture")
	p := LinkDesktopFreeTextBoxToolbarProcessTraversal{
		Toolbars:     func() (any, error) { return "list", nil },
		ToolbarCount: func(any) (int32, error) { return 1, nil },
		ToolbarAt:    func(any, int32) (any, error) { return "toolbar", nil },
		Items:        func(any) (any, error) { return "items", nil },
		ItemCount:    func(any) (int32, error) { countCalls++; return 2, nil },
		ItemAt:       func(any, int32) (any, error) { return "item", nil },
		GetType: func(any) (string, error) {
			calls++
			if calls == 1 {
				return "Fixture.Other", nil
			}
			return "FreeTextBoxControls.ToolbarButton", nil
		},
		ProcessButton: func(any) error { dispatches++; return failure },
	}
	if err := SetUpLinkDesktopFreeTextBoxToolbarItems(p); err != failure || calls != 2 || dispatches != 1 || countCalls != 1 {
		t.Fatal(err, calls, dispatches, countCalls)
	}
}
