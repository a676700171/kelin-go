package render

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFTBScriptIncrementEntry struct {
	page       int
	key, value string
	onSubmit   bool
}

type desktopFTBScriptIncrementFixture struct {
	trace      []string
	entries    []desktopFTBScriptIncrementEntry
	texts      map[string]legacy.Text
	bools      map[string]bool
	ints       map[string]int32
	registered map[string]bool
	colorEmpty map[string][]bool
	colorAt    map[string]int
	types      []string
	typeCalls  []int
	pageAt     int
	fail       string
	err        error
}

func newDesktopFTBScriptIncrementFixture() *desktopFTBScriptIncrementFixture {
	return &desktopFTBScriptIncrementFixture{
		texts:      map[string]legacy.Text{"ID": legacy.TextFromString("ftb"), "ButtonPath": legacy.TextFromString("/buttons/skin/"), "ButtonFileExtention": legacy.TextFromString("gif")},
		bools:      map[string]bool{"IsMshtmlEditorCapable": true, "IsBasicEditorCapable": false, "ButtonOverImage": true, "AutoHideToolbar": true, "EnableCurlyQuotes": false, "ToolbarBackGroundImage": false},
		ints:       map[string]int32{"ButtonType": 0, "DownlevelMode": 0, "BreakMode": 0, "PasteMode": 0, "ScrollbarMode": 0},
		registered: map[string]bool{}, colorEmpty: map[string][]bool{}, colorAt: map[string]int{},
		types:     []string{"FreeTextBoxControls.ToolbarButton", "FreeTextBoxControls.ToolbarDropDownList", "FreeTextBoxControls.ToolbarSeparator", "DerivedToolbarButton"},
		typeCalls: make([]int, 4), err: errors.New("original script adapter failure"),
	}
}

func (f *desktopFTBScriptIncrementFixture) record(name string) error {
	f.trace = append(f.trace, name)
	if f.fail == name {
		return f.err
	}
	return nil
}

func desktopFTBScriptIncrementIndex(value, search legacy.Text, start int32) int32 {
	for at := int(start); at+len(search) <= len(value); at++ {
		if slices.Equal(value[at:at+len(search)], search) {
			return int32(at)
		}
	}
	return -1
}

func (f *desktopFTBScriptIncrementFixture) steps() LinkDesktopFreeTextBoxScriptSteps {
	return LinkDesktopFreeTextBoxScriptSteps{
		ControlType: func() (any, error) { return "type", f.record("type") },
		AssemblyOfType: func(value any) (any, error) {
			if value != "type" {
				return nil, f.err
			}
			return "assembly", f.record("assembly")
		},
		AssemblyFullName: func(value any) (legacy.Text, error) {
			if value != "assembly" {
				return nil, f.err
			}
			return legacy.TextFromString("FreeTextBox, Version=1.6.3.26073, Culture=neutral, PublicKeyToken=null"), f.record("full-name")
		},
		Page: func() (any, error) { f.pageAt++; return f.pageAt, f.record("page") },
		TextProperty: func(name string) (legacy.Text, error) {
			if err := f.record(name); err != nil {
				return nil, err
			}
			if value, ok := f.texts[name]; ok {
				return value, nil
			}
			if strings.HasSuffix(name, "Html") {
				return legacy.TextFromString("#" + strings.TrimSuffix(name, "Html")), nil
			}
			return nil, errors.New("unknown script text getter " + name)
		},
		BoolProperty: func(name string) (bool, error) {
			if err := f.record(name); err != nil {
				return false, err
			}
			value, ok := f.bools[name]
			if !ok {
				return false, errors.New("unknown script bool " + name)
			}
			return value, nil
		},
		IntProperty: func(name string) (int32, error) {
			if err := f.record(name); err != nil {
				return 0, err
			}
			value, ok := f.ints[name]
			if !ok {
				return 0, errors.New("unknown script int " + name)
			}
			return value, nil
		},
		SetStartMode: func(value int32) error {
			if value != 0 {
				return f.err
			}
			return f.record("set-start0")
		},
		StringIndexOf: func(value, search legacy.Text) (int32, error) {
			if err := f.record("index"); err != nil {
				return 0, err
			}
			if value == nil {
				return 0, f.err
			}
			return desktopFTBScriptIncrementIndex(value, search, 0), nil
		},
		StringIndexOfFrom: func(value, search legacy.Text, start int32) (int32, error) {
			if err := f.record("index-from"); err != nil {
				return 0, err
			}
			if value == nil || start < 0 || int(start) > len(value) {
				return 0, f.err
			}
			return desktopFTBScriptIncrementIndex(value, search, start), nil
		},
		StringLastIndexOf: func(value, search legacy.Text) (int32, error) {
			if err := f.record("last-index"); err != nil {
				return 0, err
			}
			if value == nil {
				return 0, f.err
			}
			for at := len(value) - len(search); at >= 0; at-- {
				if slices.Equal(value[at:at+len(search)], search) {
					return int32(at), nil
				}
			}
			return -1, nil
		},
		StringLength: func(value legacy.Text) (int32, error) {
			if err := f.record("length"); err != nil {
				return 0, err
			}
			if value == nil {
				return 0, f.err
			}
			return int32(len(value)), nil
		},
		StringSubstring: func(value legacy.Text, start, length int32) (legacy.Text, error) {
			if err := f.record("substring"); err != nil {
				return nil, err
			}
			if value == nil || start < 0 || length < 0 || int64(start)+int64(length) > int64(len(value)) {
				return nil, f.err
			}
			return append(legacy.Text{}, value[start:start+length]...), nil
		},
		StringToLower: func(value legacy.Text) (legacy.Text, error) {
			if err := f.record("lower"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, f.err
			}
			return legacy.TextFromString(strings.ToLower(value.String())), nil
		},
		BooleanToString: func(value bool) (legacy.Text, error) {
			if err := f.record("bool-string"); err != nil {
				return nil, err
			}
			if value {
				return legacy.TextFromString("True"), nil
			}
			return legacy.TextFromString("False"), nil
		},
		IsRegistered: func(page any, key legacy.Text) (bool, error) {
			if page != f.pageAt {
				return false, f.err
			}
			if err := f.record("is:" + key.String()); err != nil {
				return false, err
			}
			return f.registered[key.String()], nil
		},
		RegisterBlock: func(page any, key, script legacy.Text) error {
			if page != f.pageAt {
				return f.err
			}
			if err := f.record("register:" + key.String()); err != nil {
				return err
			}
			f.entries = append(f.entries, desktopFTBScriptIncrementEntry{page: page.(int), key: key.String(), value: script.String()})
			f.registered[key.String()] = true
			return nil
		},
		RegisterOnSubmit: func(page any, key, statement legacy.Text) error {
			if page != f.pageAt {
				return f.err
			}
			if err := f.record("submit:" + key.String()); err != nil {
				return err
			}
			f.entries = append(f.entries, desktopFTBScriptIncrementEntry{page: page.(int), key: key.String(), value: statement.String(), onSubmit: true})
			return nil
		},
		GetResourceString: func(key legacy.Text) (legacy.Text, error) {
			if err := f.record("resource:" + key.String()); err != nil {
				return nil, err
			}
			value, ok := LinkDesktopFreeTextBoxNeutralResource(key.String())
			if !ok {
				return nil, f.err
			}
			return value, nil
		},
		BasicResourceString: func() (legacy.Text, error) {
			if err := f.record("basic-resource"); err != nil {
				return nil, err
			}
			value, _ := LinkDesktopFreeTextBoxNeutralResource("FreeTextBoxBasicEditorBase")
			return value, nil
		},
		BreakModeScript: func() (legacy.Text, error) { return legacy.TextFromString("/*break*/"), f.record("break-helper") },
		OnPasteScript:   func() (legacy.Text, error) { return legacy.TextFromString("/*paste*/"), f.record("paste-helper") },
		EditorStyles:    func() (legacy.Text, error) { return legacy.TextFromString("/*styles*/"), f.record("styles-helper") },
		Toolbars:        func() (any, error) { return "list", f.record("list") },
		ToolbarCount: func(value any) (int32, error) {
			if value != "list" {
				return 0, f.err
			}
			return 1, f.record("list-count")
		},
		ToolbarAt: func(value any, index int32) (any, error) {
			if value != "list" || index != 0 {
				return nil, f.err
			}
			return "toolbar", f.record("toolbar-at")
		},
		ToolbarItemsField: func(value any) (any, error) {
			if value != "toolbar" {
				return nil, f.err
			}
			return "items", f.record("items-field")
		},
		ItemCount: func(value any) (int32, error) {
			if value != "items" {
				return 0, f.err
			}
			return int32(len(f.types)), f.record("item-count")
		},
		ItemAt: func(value any, index int32) (any, error) {
			if value != "items" {
				return nil, f.err
			}
			return int(index), f.record("item-at")
		},
		ExactItemType: func(value any) (string, error) {
			index := value.(int)
			f.typeCalls[index]++
			return f.types[index], f.record("get-type")
		},
		CastItem: func(value any, kind string) (any, error) {
			if kind != f.types[value.(int)] {
				return nil, f.err
			}
			return value, f.record("cast")
		},
		ItemTextProperty: func(value any, name string) (legacy.Text, error) {
			index := value.(int)
			if err := f.record("item" + strconv.Itoa(index) + ":" + name); err != nil {
				return nil, err
			}
			switch name {
			case "Function":
				return legacy.TextFromString("Function" + strconv.Itoa(index)), nil
			case "Name":
				return legacy.TextFromString("Name" + strconv.Itoa(index)), nil
			case "ScriptBlock":
				return legacy.TextFromString("/*script" + strconv.Itoa(index) + "*/"), nil
			default:
				return nil, f.err
			}
		},
		ColorIsEmpty: func(name string) (bool, error) {
			if err := f.record("empty:" + name); err != nil {
				return false, err
			}
			values := f.colorEmpty[name]
			index := f.colorAt[name]
			f.colorAt[name]++
			if len(values) == 0 {
				return false, nil
			}
			if index >= len(values) {
				return false, f.err
			}
			return values[index], nil
		},
	}
}

func (f *desktopFTBScriptIncrementFixture) value(key string) string {
	for _, entry := range f.entries {
		if entry.key == key {
			return entry.value
		}
	}
	return ""
}

func TestLinkDesktopFreeTextBoxClientRegistryOrderIncrement(t *testing.T) {
	f := newDesktopFTBScriptIncrementFixture()
	if err := RegisterLinkDesktopFreeTextBoxClientScript(f.steps()); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, entry := range f.entries {
		keys = append(keys, entry.key)
	}
	want := []string{"ftb_Info", "FreeTextBoxMshtmlBaseScript", "FreeTextBoxMshtmlStyles", "ftb_BreakMode", "ftb_OnPaste", "ftbEditorStyles", "Function0", "Function1", "skin_images", "ftb_OnSubmit"}
	if !reflect.DeepEqual(keys, want) || f.pageAt != 15 || !f.entries[len(f.entries)-1].onSubmit {
		t.Fatal(keys, f.pageAt)
	}
	if !strings.Contains(f.value("ftb_Info"), "* FreeTextBox 1.6.3.26073\r\n") || f.value("ftb_OnSubmit") != "FTB_CopyHtmlToHidden(ftb_editor,document.getElementById('ftb'),ftb_HtmlMode);" {
		t.Fatal(f.entries)
	}
	if !reflect.DeepEqual(f.typeCalls, []int{1, 2, 2, 2}) {
		t.Fatal(f.typeCalls)
	}
	for stage, want := range map[string]int{"list": 11, "list-count": 2, "toolbar-at": 9, "items-field": 9, "item-count": 5, "cast": 2, "ButtonPath": 6, "ButtonFileExtention": 4, "ButtonOverImage": 1, "item0:Name": 6, "item0:Function": 2, "item1:Function": 2, "lower": 2} {
		if desktopFTBMshtmlIncrementCount(f.trace, stage) != want {
			t.Fatal(stage, f.trace)
		}
	}
	if desktopFTBMshtmlIncrementCount(f.trace, "IsBasicEditorCapable") != 0 || desktopFTBMshtmlIncrementCount(f.trace, "ButtonDownImage") != 0 || strings.Contains(f.value("skin_images"), "Name0_down") {
		t.Fatal("no added basic/down-image branch", f.trace)
	}
	for _, marker := range []string{
		"img_skin_ButtonOverImage.src = \"/buttons/skin/toolbarbutton.over.gif\";\n",
		"img_skin_ButtonDownImage = new Image();\n",
		"img_skin_Name0.src = \"/buttons/skin/name0.gif\";\n",
		"img_skin_Name0_over.src = \"/buttons/skin/name0.over.gif\";",
	} {
		if !strings.Contains(f.value("skin_images"), marker) {
			t.Fatal(marker, f.value("skin_images"))
		}
	}
	for at, name := range f.trace {
		if name == "resource:FreeTextBoxMshtmlBaseScript" && (at == 0 || f.trace[at-1] != "page" || f.trace[at+1] != "register:FreeTextBoxMshtmlBaseScript") {
			t.Fatal("Page must be evaluated before MSHTML resource helper", f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxClientRegistrySharingIncrement(t *testing.T) {
	f := newDesktopFTBScriptIncrementFixture()
	for _, key := range []string{"FreeTextBoxMshtmlBaseScript", "FreeTextBoxMshtmlStyles", "Function0", "Function1", "skin_images"} {
		f.registered[key] = true
	}
	if err := RegisterLinkDesktopFreeTextBoxClientScript(f.steps()); err != nil {
		t.Fatal(err)
	}
	if len(f.entries) != 5 || f.value("skin_images") != "" || f.pageAt != 10 {
		t.Fatal(f.entries, f.pageAt)
	}
	if desktopFTBMshtmlIncrementCount(f.trace, "item0:Name") != 6 || desktopFTBMshtmlIncrementCount(f.trace, "ButtonPath") != 6 || desktopFTBMshtmlIncrementCount(f.trace, "item0:ScriptBlock") != 0 {
		t.Fatal("shared images still build/walk toolbars; existing functions skip script getter", f.trace)
	}
	f = newDesktopFTBScriptIncrementFixture()
	f.ints["ButtonType"] = 1
	f.bools["ButtonOverImage"] = false
	f.fail = "styles-helper"
	if err := RegisterLinkDesktopFreeTextBoxClientScript(f.steps()); err != nil {
		t.Fatal(err)
	}
	if f.value("ftbEditorStyles") != "" || strings.Contains(f.value("skin_images"), "Name0_over") || !strings.Contains(f.value("skin_images"), "_ButtonOverImage") {
		t.Fatal("Input type skips styles, not global preload", f.entries)
	}
}

func TestLinkDesktopFreeTextBoxClientRegistryFreshFunctionIncrement(t *testing.T) {
	f := newDesktopFTBScriptIncrementFixture()
	p := f.steps()
	original := p.ItemTextProperty
	reads := 0
	p.ItemTextProperty = func(item any, name string) (legacy.Text, error) {
		value, err := original(item, name)
		if item == 0 && name == "Function" && err == nil {
			reads++
			if reads == 1 {
				return legacy.TextFromString("checked-function"), nil
			}
			return legacy.TextFromString("registered-function"), nil
		}
		return value, err
	}
	if err := RegisterLinkDesktopFreeTextBoxClientScript(p); err != nil {
		t.Fatal(err)
	}
	if f.value("registered-function") != "/*script0*/" || desktopFTBMshtmlIncrementCount(f.trace, "is:checked-function") != 1 || desktopFTBMshtmlIncrementCount(f.trace, "register:checked-function") != 0 {
		t.Fatal(f.entries, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxClientRegistryFreshPathIncrement(t *testing.T) {
	f := newDesktopFTBScriptIncrementFixture()
	p := f.steps()
	original := p.TextProperty
	reads := 0
	p.TextProperty = func(name string) (legacy.Text, error) {
		value, err := original(name)
		if name == "ButtonPath" && err == nil {
			reads++
			if reads == 2 {
				return legacy.TextFromString("short"), nil
			}
		}
		return value, err
	}
	if err := RegisterLinkDesktopFreeTextBoxClientScript(p); err != nil {
		t.Fatal(err)
	}
	if f.value("but_images") == "" || f.value("skin_images") != "" {
		t.Fatal("substring uses first path receiver and second path Length", f.entries)
	}
	f = newDesktopFTBScriptIncrementFixture()
	f.texts["ButtonPath"] = legacy.Text{}
	if err := RegisterLinkDesktopFreeTextBoxClientScript(f.steps()); !errors.Is(err, f.err) || f.trace[len(f.trace)-1] != "substring" || desktopFTBMshtmlIncrementCount(f.trace, "list") != 0 {
		t.Fatal("do not normalize empty path instead of original negative length", err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxClientRegistryBasicIncrement(t *testing.T) {
	for _, already := range []bool{false, true} {
		f := newDesktopFTBScriptIncrementFixture()
		f.bools["IsMshtmlEditorCapable"], f.bools["IsBasicEditorCapable"] = false, true
		f.registered["FreeTextBoxBasicEditorBase"] = already
		if err := RegisterLinkDesktopFreeTextBoxClientScript(f.steps()); err != nil {
			t.Fatal(err)
		}
		if desktopFTBMshtmlIncrementCount(f.trace, "set-start0") != 1 || desktopFTBMshtmlIncrementCount(f.trace, "basic-resource") != 1-boolIntDesktopFTBScriptIncrement(already) || desktopFTBMshtmlIncrementCount(f.trace, "list") != 0 {
			t.Fatal(f.trace)
		}
		for at, stage := range f.trace {
			if stage == "set-start0" && f.trace[at+1] != "page" {
				t.Fatal("set StartMode even when already registered", f.trace)
			}
			if stage == "basic-resource" && f.trace[at+1] != "page" {
				t.Fatal("basic resource before fresh register Page", f.trace)
			}
		}
	}
	for _, mode := range []int32{1, 2, 3} {
		f := newDesktopFTBScriptIncrementFixture()
		f.bools["IsMshtmlEditorCapable"], f.bools["IsBasicEditorCapable"] = false, true
		f.ints["DownlevelMode"] = mode
		if err := RegisterLinkDesktopFreeTextBoxClientScript(f.steps()); err != nil || len(f.entries) != 1 || desktopFTBMshtmlIncrementCount(f.trace, "set-start0") != 0 {
			t.Fatal(err, f.entries, f.trace)
		}
	}
}

func boolIntDesktopFTBScriptIncrement(value bool) int {
	if value {
		return 1
	}
	return 0
}

func TestLinkDesktopFreeTextBoxClientRegistryFailureIncrement(t *testing.T) {
	for _, stage := range []string{"type", "assembly", "full-name", "index", "index-from", "substring", "register:ftb_Info", "resource:FreeTextBoxMshtmlBaseScript", "break-helper", "last-index", "item-count", "get-type", "cast", "item0:ScriptBlock", "register:skin_images", "submit:ftb_OnSubmit"} {
		f := newDesktopFTBScriptIncrementFixture()
		f.fail = stage
		err := RegisterLinkDesktopFreeTextBoxClientScript(f.steps())
		if !errors.Is(err, f.err) || f.trace[len(f.trace)-1] != stage {
			t.Fatal(stage, err, f.trace)
		}
	}
	f := newDesktopFTBScriptIncrementFixture()
	p := f.steps()
	p.StringSubstring = nil
	if err := RegisterLinkDesktopFreeTextBoxClientScript(p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || f.pageAt != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxBreakScriptIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 99} {
		f := newDesktopFTBScriptIncrementFixture()
		f.ints["BreakMode"] = mode
		f.bools["EnableCurlyQuotes"] = true
		p := f.steps()
		original := p.TextProperty
		ids := 0
		p.TextProperty = func(name string) (legacy.Text, error) {
			value, err := original(name)
			if name == "ID" && err == nil {
				ids++
				return legacy.TextFromString("id" + strconv.Itoa(ids)), nil
			}
			return value, err
		}
		got, err := RenderLinkDesktopFreeTextBoxBreakModeScript(p)
		if err != nil {
			t.Fatal(err)
		}
		if mode == 99 {
			if got == nil || len(got) != 0 || !reflect.DeepEqual(f.trace, []string{"ID", "BreakMode"}) {
				t.Fatal(got, f.trace)
			}
			continue
		}
		name, wantIDs := "LineBreak", 15
		if mode == 1 {
			name, wantIDs = "ParagraphBreak", 17
		}
		if !strings.Contains(got.String(), "function FTB_id2_onKeyDown_"+name+"()") || !strings.Contains(got.String(), "editor.event.shiftKey && !id1_HtmlMode") || ids != wantIDs {
			t.Fatal(mode, ids, got.String())
		}
		if desktopFTBMshtmlIncrementCount(f.trace, "AutoHideToolbar") != 2 || desktopFTBMshtmlIncrementCount(f.trace, "bool-string") != 2 || desktopFTBMshtmlIncrementCount(f.trace, "lower") != 2 || desktopFTBMshtmlIncrementCount(f.trace, "EnableCurlyQuotes") != 1 {
			t.Fatal(f.trace)
		}
	}
	f := newDesktopFTBScriptIncrementFixture()
	got, err := RenderLinkDesktopFreeTextBoxBreakModeScript(f.steps())
	if err != nil || strings.Contains(got.String(), "editor.event.shiftKey") || desktopFTBMshtmlIncrementCount(f.trace, "ID") != 15 {
		t.Fatal("snippet computed but omitted with curly quotes disabled", got, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxPasteScriptIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 2, 99} {
		f := newDesktopFTBScriptIncrementFixture()
		f.ints["PasteMode"] = mode
		got, err := RenderLinkDesktopFreeTextBoxOnPasteScript(f.steps())
		if err != nil {
			t.Fatal(err)
		}
		marker, ids := "function FTB_ftb_onPaste() {}", 1
		if mode == 0 {
			marker, ids = "editor = eval(FreeTextBox1_editor);", 3
		} else if mode == 1 {
			marker, ids = "ftb.document.selection.createRange();", 3
		} else if mode == 2 {
			marker = "return false;"
		}
		if !strings.Contains(got.String(), marker) || desktopFTBMshtmlIncrementCount(f.trace, "ID") != ids || f.trace[0] != "PasteMode" {
			t.Fatal(mode, got.String(), f.trace)
		}
		if mode == 0 && !strings.Contains(got.String(), "[\\w|\\t|\\r|\\W]*<\\/script>") {
			t.Fatal("preserve original greedy regexp", got.String())
		}
	}
}

func TestLinkDesktopFreeTextBoxEditorStylesFreshIncrement(t *testing.T) {
	f := newDesktopFTBScriptIncrementFixture()
	f.colorEmpty["ToolbarBackColor"] = []bool{true, false}
	f.colorEmpty["ButtonStyle.OverBackColor"], f.colorEmpty["ButtonStyle.DownBackColor"] = []bool{true}, []bool{false}
	f.ints["ScrollbarMode"] = 1
	got, err := RenderLinkDesktopFreeTextBoxEditorStyles(f.steps())
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{
		"ftb_ButtonNormal {\r\n\tpadding: 1px;\r\n\tbackground-color:  #ToolbarBackColor;",
		"background-color: #ButtonStyle.DownBackColor;", "scrollbar-face-color: ##ScrollbarStyle.FaceColor;",
		"border-right: 1 solid #GutterBorderColorLight;", "frameBorder: 0;",
	} {
		if !strings.Contains(got.String(), marker) {
			t.Fatal(marker, got.String())
		}
	}
	if desktopFTBMshtmlIncrementCount(f.trace, "ID") != 12 || desktopFTBMshtmlIncrementCount(f.trace, "ToolbarBackColorHtml") != 2 || desktopFTBMshtmlIncrementCount(f.trace, "empty:ToolbarBackColor") != 2 || desktopFTBMshtmlIncrementCount(f.trace, "ButtonStyle.OverBackColorHtml") != 0 {
		t.Fatal(f.trace)
	}
	if len(linkDesktopFreeTextBoxEditorStylesProgram) != 119 || len(linkDesktopFreeTextBoxEditorStylesScrollbar) != 17 {
		t.Fatal("full original concat arrays")
	}
	f = newDesktopFTBScriptIncrementFixture()
	f.bools["ToolbarBackGroundImage"] = true
	got, err = RenderLinkDesktopFreeTextBoxEditorStyles(f.steps())
	if err != nil || !strings.Contains(got.String(), "background-image: url(/buttons/skin/toolbar.background.gif);") || strings.Contains(got.String(), "scrollbar-face-color") || desktopFTBMshtmlIncrementCount(f.trace, "ToolbarBackColorHtml") != 2 {
		t.Fatal(got, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxScriptHelperFailureIncrement(t *testing.T) {
	for _, stage := range []string{"ID", "BreakMode", "AutoHideToolbar", "bool-string", "lower", "EnableCurlyQuotes"} {
		f := newDesktopFTBScriptIncrementFixture()
		f.fail = stage
		got, err := RenderLinkDesktopFreeTextBoxBreakModeScript(f.steps())
		if got != nil || !errors.Is(err, f.err) || f.trace[len(f.trace)-1] != stage {
			t.Fatal(stage, got, err, f.trace)
		}
	}
	f := newDesktopFTBScriptIncrementFixture()
	f.fail = "empty:ToolbarBackColor"
	if got, err := RenderLinkDesktopFreeTextBoxEditorStyles(f.steps()); got != nil || !errors.Is(err, f.err) || f.trace[len(f.trace)-1] != f.fail {
		t.Fatal(got, err, f.trace)
	}
	f = newDesktopFTBScriptIncrementFixture()
	f.fail = "PasteMode"
	if got, err := RenderLinkDesktopFreeTextBoxOnPasteScript(f.steps()); got != nil || !errors.Is(err, f.err) {
		t.Fatal(got, err)
	}
}

func TestLinkDesktopFreeTextBoxScriptCompositionIncrement(t *testing.T) {
	f := newDesktopFTBScriptIncrementFixture()
	p := f.steps()
	p.BreakModeScript, p.OnPasteScript, p.EditorStyles = nil, nil, nil
	if err := RegisterLinkDesktopFreeTextBoxClientScript(p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.value("ftb_BreakMode"), "_onKeyDown_LineBreak()") || !strings.Contains(f.value("ftb_OnPaste"), "eval(FreeTextBox1_editor)") || !strings.Contains(f.value("ftbEditorStyles"), "ftb_ButtonNormal") {
		t.Fatal("real helper implementations must compose, not pending callbacks", f.entries)
	}
}
