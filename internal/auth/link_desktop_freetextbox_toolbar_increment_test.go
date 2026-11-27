package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func desktopFTBToolbarFactoryIncrementSteps(trace *[]string) LinkDesktopFreeTextBoxToolbarGeneratorSteps {
	add := func(stage string) {
		if trace != nil {
			*trace = append(*trace, stage)
		}
	}
	return LinkDesktopFreeTextBoxToolbarGeneratorSteps{
		StringReplace: func(value, old, replacement legacy.Text) (legacy.Text, error) {
			add("replace:" + old.String() + ":" + replacement.String())
			if value == nil {
				return nil, errors.New("native null fixture")
			}
			return value.Replace(old.String(), replacement.String()), nil
		},
		StringToLower: func(value legacy.Text) (legacy.Text, error) {
			add("lower")
			if value == nil {
				return nil, errors.New("native null fixture")
			}
			// These fixture tokens are ASCII; this does not establish CLR culture.
			out := append(legacy.Text{}, value...)
			for at, unit := range out {
				if unit >= 'A' && unit <= 'Z' {
					out[at] = unit + ('a' - 'A')
				}
			}
			return out, nil
		},
		StringSplit: func(value legacy.Text, separators []uint16) ([]legacy.Text, error) {
			add("split:" + string(rune(separators[0])))
			if value == nil {
				return nil, errors.New("native null fixture")
			}
			out := []legacy.Text{}
			start := 0
			for at, unit := range value {
				if slices.Contains(separators, unit) {
					out = append(out, append(legacy.Text{}, value[start:at]...))
					start = at + 1
				}
			}
			return append(out, append(legacy.Text{}, value[start:]...)), nil
		},
		Int32ToString: func(value int32) (legacy.Text, error) {
			add("integer")
			return legacy.TextFromString(strconv.Itoa(int(value))), nil
		},
		NewItem: func(canonical string) (any, error) {
			add("new:" + canonical)
			item, exists := NewLinkDesktopFreeTextBoxToolbarItem(canonical)
			if !exists {
				return nil, errors.New("unknown canonical fixture")
			}
			return item, nil
		},
	}
}

func desktopFTBToolbarFactoryIncrementBase(item any) *LinkDesktopFreeTextBoxToolbarItem {
	switch item := item.(type) {
	case *LinkDesktopFreeTextBoxToolbarButton:
		return &item.LinkDesktopFreeTextBoxToolbarItem
	case *LinkDesktopFreeTextBoxToolbarDropdown:
		return &item.LinkDesktopFreeTextBoxToolbarItem
	case *LinkDesktopFreeTextBoxToolbarSeparator:
		return &item.LinkDesktopFreeTextBoxToolbarItem
	default:
		return nil
	}
}

func TestLinkDesktopFreeTextBoxToolbarItemConstructorsIncrement(t *testing.T) {
	if len(linkDesktopFreeTextBoxToolbarItemTemplates) != 45 || len(linkDesktopFreeTextBoxToolbarTokenNames) != 45 {
		t.Fatal("all original45 getters/aliases required")
	}
	buttons, dropdowns := 0, 0
	for name, template := range linkDesktopFreeTextBoxToolbarItemTemplates {
		first, ok := NewLinkDesktopFreeTextBoxToolbarItem(name)
		if !ok {
			t.Fatal(name)
		}
		second, _ := NewLinkDesktopFreeTextBoxToolbarItem(name)
		base, other := desktopFTBToolbarFactoryIncrementBase(first), desktopFTBToolbarFactoryIncrementBase(second)
		if base == other || !base.Visible || base.Width.Type != 1 || base.Width.Value != 21 || base.Height.Value != 20 || base.ScriptBlockBasic == nil || len(base.ScriptBlockBasic) != 0 {
			t.Fatal(name, base)
		}
		if base.Title.String() != template.title || base.Name.String() != template.name || base.Function.String() != template.function || base.ScriptBlock.String() != template.script || base.CommandIdentifier.String() != template.command {
			t.Fatal(name, base)
		}
		if len(base.ScriptBlock) > 0 {
			base.ScriptBlock[0] = 'X'
			if other.ScriptBlock[0] == 'X' {
				t.Fatal("getter must not share mutable UTF16", name)
			}
		}
		switch item := first.(type) {
		case *LinkDesktopFreeTextBoxToolbarButton:
			buttons++
			if item.TitleVisible || item.ButtonTitleMode != template.titleMode || item.Href == nil || item.Target == nil {
				t.Fatal(name, item)
			}
		case *LinkDesktopFreeTextBoxToolbarDropdown:
			dropdowns++
			if item.Items == nil || item.Items == second.(*LinkDesktopFreeTextBoxToolbarDropdown).Items || item.Items.Values == nil || len(item.Items.Values) != 0 {
				t.Fatal("menu starts empty before ProcessToolbarDropDownList", name)
			}
		default:
			t.Fatal(name, first)
		}
	}
	if buttons != 37 || dropdowns != 8 {
		t.Fatal(buttons, dropdowns)
	}
	if _, exists := NewLinkDesktopFreeTextBoxToolbarItem("Unknown"); exists {
		t.Fatal("constructor API is not the unknown-token fallback")
	}
}

func TestLinkDesktopFreeTextBoxToolbarOriginalPlaceholdersIncrement(t *testing.T) {
	save, _ := NewLinkDesktopFreeTextBoxToolbarItem("Save")
	base := desktopFTBToolbarFactoryIncrementBase(save)
	if base.Function.String() != "FTB_Save_CLIENTID" || !strings.Contains(base.ScriptBlock.String(), "<POSTBACK>Save</POSTBACK>") {
		t.Fatal("leave Save markers for the original ProcessToolbarButton stage", base)
	}
	for _, name := range []string{"InsertDate", "InsertTime", "WordCount"} {
		item, _ := NewLinkDesktopFreeTextBoxToolbarItem(name)
		if item.(*LinkDesktopFreeTextBoxToolbarButton).ButtonTitleMode != 1 {
			t.Fatal(name)
		}
	}
	menu, _ := NewLinkDesktopFreeTextBoxToolbarItem("FontFacesMenu")
	if desktopFTBToolbarFactoryIncrementBase(menu).CommandIdentifier.String() != "fontname" || len(menu.(*LinkDesktopFreeTextBoxToolbarDropdown).Items.Values) != 0 {
		t.Fatal(menu)
	}
}

func TestLinkDesktopFreeTextBoxToolbarTokenFallbackIncrement(t *testing.T) {
	for token, canonical := range linkDesktopFreeTextBoxToolbarTokenNames {
		var trace []string
		got, err := LinkDesktopFreeTextBoxToolbarItemFromString(desktopFTBToolbarFactoryIncrementSteps(&trace), legacy.TextFromString(token))
		if err != nil || desktopFTBToolbarFactoryIncrementBase(got) == nil || !reflect.DeepEqual(trace, []string{"lower", "new:" + canonical}) {
			t.Fatal(token, err, trace)
		}
	}
	for _, token := range []legacy.Text{legacy.Text{}, legacy.TextFromString(";"), legacy.TextFromString(" not-a-command "), {0xd800}} {
		got, err := LinkDesktopFreeTextBoxToolbarItemFromString(desktopFTBToolbarFactoryIncrementSteps(nil), token)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := got.(*LinkDesktopFreeTextBoxToolbarSeparator); !ok {
			t.Fatal(token, got)
		}
	}
	p := desktopFTBToolbarFactoryIncrementSteps(nil)
	p.StringToLower = nil
	if _, err := LinkDesktopFreeTextBoxToolbarItemFromString(p, legacy.TextFromString("bold")); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal(err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarParserOrderIncrement(t *testing.T) {
	var trace []string
	list, err := LinkDesktopFreeTextBoxToolbarsFromString(desktopFTBToolbarFactoryIncrementSteps(&trace), legacy.TextFromString(" Bold ; Italic | Unknown,,Save "))
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Values) != 2 || list.Values[0].Name.String() != "Toolbar0" || list.Values[1].Name.String() != "Toolbar1" || !list.Values[0].Visible || list.Values[0].Moveable {
		t.Fatal(list)
	}
	if len(list.Values[0].Items.Values) != 3 || len(list.Values[1].Items.Values) != 2 {
		t.Fatal(list.Values)
	}
	if _, ok := list.Values[0].Items.Values[1].(*LinkDesktopFreeTextBoxToolbarSeparator); !ok {
		t.Fatal("semicolon is an item separator, not a toolbar boundary")
	}
	if _, ok := list.Values[1].Items.Values[0].(*LinkDesktopFreeTextBoxToolbarSeparator); !ok {
		t.Fatal("unknown command is retained as separator")
	}
	want := []string{"replace: :", "replace:;:,;,", "replace:" + ",," + ":" + ",", "lower", "split:|", "integer", "split:,", "lower", "new:Bold", "lower", "new:Separator", "lower", "new:Italic", "integer", "split:,", "lower", "new:Separator", "lower", "new:Save"}
	if !reflect.DeepEqual(trace, want) {
		t.Fatal(trace)
	}
}

func TestLinkDesktopFreeTextBoxToolbarParserEmptyTokensIncrement(t *testing.T) {
	for _, example := range []struct {
		layout        string
		groups, items int
	}{{"", 1, 1}, {"|", 2, 2}, {",,,", 1, 3}, {";;", 1, 4}} {
		list, err := LinkDesktopFreeTextBoxToolbarsFromString(desktopFTBToolbarFactoryIncrementSteps(nil), legacy.TextFromString(example.layout))
		if err != nil {
			t.Fatal(err)
		}
		total := 0
		for _, toolbar := range list.Values {
			total += len(toolbar.Items.Values)
		}
		if len(list.Values) != example.groups || total != example.items {
			t.Fatal("one non-overlapping ,, replacement; don't collapse to fixed point or remove empty entries", example, list)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarParserReceiverIncrement(t *testing.T) {
	p := desktopFTBToolbarFactoryIncrementSteps(nil)
	var toolbar *LinkDesktopFreeTextBoxToolbar
	var first, replacement *LinkDesktopFreeTextBoxToolbarItems
	p.NewToolbar = func(name legacy.Text) (*LinkDesktopFreeTextBoxToolbar, error) {
		toolbar = NewLinkDesktopFreeTextBoxToolbar(name)
		first = toolbar.Items
		replacement = &LinkDesktopFreeTextBoxToolbarItems{Values: []any{}}
		return toolbar, nil
	}
	p.NewItem = func(name string) (any, error) {
		toolbar.Items = replacement
		item, _ := NewLinkDesktopFreeTextBoxToolbarItem(name)
		return item, nil
	}
	list, err := LinkDesktopFreeTextBoxToolbarsFromString(p, legacy.TextFromString("Bold,Italic"))
	if err != nil || len(first.Values) != 1 || len(replacement.Values) != 1 || list.Values[0].Items != replacement {
		t.Fatal("Items receiver must be evaluated before item getter", list, err, first, replacement)
	}
}

func TestLinkDesktopFreeTextBoxToolbarParserCatchIncrement(t *testing.T) {
	native, wrapped, formatFailure := errors.New("native original fixture"), errors.New("original new Exception"), errors.New("original ToString failure")
	p := desktopFTBToolbarFactoryIncrementSteps(nil)
	var observed legacy.Text
	conversions := 0
	p.StringReplace = func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, native }
	p.ExceptionToString = func(err error) (legacy.Text, bool, error) {
		conversions++
		if !errors.Is(err, native) {
			t.Fatal(err)
		}
		return legacy.TextFromString("native exception+stack"), true, nil
	}
	p.NewException = func(message legacy.Text) error { observed = append(legacy.Text{}, message...); return wrapped }
	if got, err := LinkDesktopFreeTextBoxToolbarsFromString(p, nil); got != nil || !errors.Is(err, wrapped) || observed.String() != "Invalid ToolbarLayout -> native exception+stack" || conversions != 1 {
		t.Fatal(got, err, observed, conversions)
	}
	p.NewList = func() (*LinkDesktopFreeTextBoxToolbarList, error) { return nil, native }
	if _, err := LinkDesktopFreeTextBoxToolbarsFromString(p, nil); !errors.Is(err, native) || conversions != 1 {
		t.Fatal("new ToolbarList is outside the original try", err, conversions)
	}
	p.NewList = nil
	p.ExceptionToString = func(error) (legacy.Text, bool, error) { return nil, true, formatFailure }
	if _, err := LinkDesktopFreeTextBoxToolbarsFromString(p, nil); !errors.Is(err, formatFailure) {
		t.Fatal(err)
	}
	p.StringReplace = nil
	if _, err := LinkDesktopFreeTextBoxToolbarsFromString(p, nil); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal("missing dependency is not a native catch", err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarInitializeIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 2, 3, 99} {
		defaults := NewLinkDesktopFreeTextBoxToolbarLayouts()
		defaults.Minimal = legacy.TextFromString("Save")
		var trace []string
		var generated *LinkDesktopFreeTextBoxToolbarList
		var input legacy.Text
		steps := LinkDesktopFreeTextBoxToolbarSetupSteps{
			Toolbars: func() (*LinkDesktopFreeTextBoxToolbarList, error) {
				trace = append(trace, "list")
				return &LinkDesktopFreeTextBoxToolbarList{}, nil
			},
			Count:         func(*LinkDesktopFreeTextBoxToolbarList) (int32, error) { trace = append(trace, "count"); return 0, nil },
			ToolbarLayout: func() (legacy.Text, error) { trace = append(trace, "layout"); return legacy.Text{}, nil },
			AutoConfigure: func() (int32, error) { trace = append(trace, "auto"); return mode, nil },
			DefaultLayouts: func() (*LinkDesktopFreeTextBoxToolbarLayouts, error) {
				trace = append(trace, "defaults")
				return defaults, nil
			},
			Generate: func(value legacy.Text) (*LinkDesktopFreeTextBoxToolbarList, error) {
				trace = append(trace, "generate")
				input = append(legacy.Text{}, value...)
				return LinkDesktopFreeTextBoxToolbarsFromString(desktopFTBToolbarFactoryIncrementSteps(nil), value)
			},
			SetToolbars: func(list *LinkDesktopFreeTextBoxToolbarList) error {
				trace = append(trace, "assign")
				generated = list
				return nil
			},
		}
		if err := InitializeLinkDesktopFreeTextBoxToolbars(steps); err != nil {
			t.Fatal(err)
		}
		want := defaults.Default
		if mode == 1 {
			want = defaults.Minimal
		} else if mode == 2 {
			want = defaults.EnableAll
		} else if mode == 3 {
			want = defaults.Alternate
		}
		if !slices.Equal(input, want) || generated == nil || !reflect.DeepEqual(trace, []string{"list", "count", "layout", "auto", "defaults", "generate", "assign"}) {
			t.Fatal(mode, input, trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarInitializeFreshNullIncrement(t *testing.T) {
	for _, first := range []legacy.Text{nil, legacy.TextFromString("first")} {
		reads, autos := 0, 0
		var generatedInput legacy.Text
		steps := LinkDesktopFreeTextBoxToolbarSetupSteps{
			Toolbars: func() (*LinkDesktopFreeTextBoxToolbarList, error) { return &LinkDesktopFreeTextBoxToolbarList{}, nil },
			Count:    func(*LinkDesktopFreeTextBoxToolbarList) (int32, error) { return 0, nil },
			ToolbarLayout: func() (legacy.Text, error) {
				reads++
				if reads == 1 {
					return first, nil
				}
				return legacy.TextFromString("second"), nil
			},
			AutoConfigure: func() (int32, error) { autos++; return 0, nil },
			Generate: func(value legacy.Text) (*LinkDesktopFreeTextBoxToolbarList, error) {
				generatedInput = value
				return &LinkDesktopFreeTextBoxToolbarList{}, nil
			},
			SetToolbars: func(*LinkDesktopFreeTextBoxToolbarList) error { return nil },
		}
		if err := InitializeLinkDesktopFreeTextBoxToolbars(steps); err != nil || reads != 2 || autos != 0 || generatedInput.String() != "second" {
			t.Fatal(err, reads, autos, generatedInput)
		}
		steps.Count = func(*LinkDesktopFreeTextBoxToolbarList) (int32, error) { return 1, nil }
		reads = 0
		if err := InitializeLinkDesktopFreeTextBoxToolbars(steps); err != nil || reads != 0 {
			t.Fatal("existing toolbars short-circuit all configuration getters", err, reads)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarPathDefaultsIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 2, 99} {
		var got legacy.Text
		var trace []string
		steps := LinkDesktopFreeTextBoxToolbarSetupSteps{ToolbarType: func() (int32, error) { trace = append(trace, "type"); return mode, nil }, SetButtonPath: func(value legacy.Text) error { trace = append(trace, "set"); got = value; return nil }}
		if err := SetLinkDesktopFreeTextBoxButtonPath(steps); err != nil {
			t.Fatal(err)
		}
		want := "/images/ftb/office2003/"
		if mode == 0 {
			want = "/images/ftb/officeXP/"
		} else if mode == 1 {
			want = "/images/ftb/office2000/"
		}
		if got.String() != want || !reflect.DeepEqual(trace, []string{"type", "set"}) {
			t.Fatal(mode, got, trace)
		}
	}
	colorName := legacy.TextFromString("color")
	color := LinkDesktopFreeTextBoxToolbarColor{Name: colorName, State: 1, KnownColor: 2, Value: 3}
	item := NewLinkDesktopFreeTextBoxToolbarListItem(nil, legacy.Text{}, color)
	colorName[0] = 'X'
	if item.Name != nil || item.Value == nil || item.BackColor.Name.String() != "color" || item.BackColor.Value != 3 {
		t.Fatal("preserve null-vs-empty and clone color name", item)
	}
}
