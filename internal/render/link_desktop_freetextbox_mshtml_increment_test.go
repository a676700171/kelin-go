package render

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFTBMshtmlIncrementFixture struct {
	trace       []string
	texts       map[string]legacy.Text
	bools       map[string]bool
	ints        map[string]int32
	modes       []int32
	modeAt      int
	page        any
	key, script legacy.Text
	fail        string
	err         error
}

func newDesktopFTBMshtmlIncrementFixture() *desktopFTBMshtmlIncrementFixture {
	return &desktopFTBMshtmlIncrementFixture{
		texts: map[string]legacy.Text{
			"ID":                  legacy.TextFromString("FreeTextBox1"),
			"ButtonPath":          legacy.TextFromString("../images/ftb/office2003/"),
			"ButtonFileExtention": legacy.TextFromString("gif"),
			"ViewStateText":       {'<', '&', '"', '>', 0xd800},
			"BackColorHtml":       legacy.TextFromString("#D4D0C8"),
			"HtmlModeCss":         {}, "DesignModeCss": {},
			"HelperFilesPath":                 legacy.TextFromString("../images/ftb/"),
			"HelperFilesParameters":           {},
			"ButtonStyle.OverBackgroundImage": legacy.TextFromString("over.gif"),
			"ButtonStyle.DownBackgroundImage": legacy.TextFromString("down.gif"),
		},
		bools: map[string]bool{
			"EnableSsl": false, "ReadOnly": false,
			"HtmlModeDefaultsToMonoSpaceFont":  true,
			"AlertClientToChangesInDesignMode": false,
			"AllowHtmlMode":                    true, "AutoHideToolbar": true,
			"ShowStatusArea": false,
		},
		ints:  map[string]int32{"ScrollbarMode": 0, "BreakMode": 0, "HtmlMode": 0},
		modes: []int32{1, 1}, page: &struct{ tag int }{1}, err: errors.New("original adapter failure"),
	}
}

func (f *desktopFTBMshtmlIncrementFixture) record(stage string) error {
	f.trace = append(f.trace, stage)
	if stage == f.fail {
		return f.err
	}
	return nil
}

func (f *desktopFTBMshtmlIncrementFixture) steps() LinkDesktopFreeTextBoxMshtmlSteps {
	return LinkDesktopFreeTextBoxMshtmlSteps{
		InitialButtonStyleBackColor: func() error { return f.record("style-pop") },
		TextProperty: func(name string) (legacy.Text, error) {
			if err := f.record(name); err != nil {
				return nil, err
			}
			value, exists := f.texts[name]
			if !exists {
				return nil, errors.New("unmapped text getter: " + name)
			}
			return value, nil
		},
		BoolProperty: func(name string) (bool, error) {
			if err := f.record(name); err != nil {
				return false, err
			}
			value, exists := f.bools[name]
			if !exists {
				return false, errors.New("unmapped bool getter: " + name)
			}
			return value, nil
		},
		IntProperty: func(name string) (int32, error) {
			if err := f.record(name); err != nil {
				return 0, err
			}
			if name == "StartMode" {
				if f.modeAt >= len(f.modes) {
					return 0, errors.New("extra StartMode read")
				}
				value := f.modes[f.modeAt]
				f.modeAt++
				return value, nil
			}
			value, exists := f.ints[name]
			if !exists {
				return 0, errors.New("unmapped int getter: " + name)
			}
			return value, nil
		},
		UnitProperty: func(name string) (LinkDesktopFreeTextBoxUnit, error) {
			if err := f.record(name); err != nil {
				return LinkDesktopFreeTextBoxUnit{}, err
			}
			if name == "Width" {
				return LinkDesktopFreeTextBoxUnit{Type: 1, Value: 610}, nil
			}
			if name == "Height" {
				return LinkDesktopFreeTextBoxUnit{Type: 1, Value: 300}, nil
			}
			return LinkDesktopFreeTextBoxUnit{}, errors.New("unmapped unit: " + name)
		},
		UnitToString: func(unit LinkDesktopFreeTextBoxUnit) (legacy.Text, error) {
			if err := f.record("unit-string"); err != nil {
				return nil, err
			}
			return legacy.TextFromString(strconv.FormatFloat(unit.Value, 'f', -1, 64) + "px"), nil
		},
		EnumToString: func(name string, value int32) (legacy.Text, error) {
			if err := f.record("enum-string"); err != nil {
				return nil, err
			}
			if name != "BreakMode" || value != 0 {
				return nil, errors.New("unmapped enum")
			}
			return legacy.TextFromString("Paragraph"), nil
		},
		SetButtonPath: func() error {
			if err := f.record("set-path"); err != nil {
				return err
			}
			f.texts["ButtonPath"] = legacy.TextFromString("/images/ftb/officeXP/")
			return nil
		},
		WriteToolbarHTML: func() (legacy.Text, error) {
			return legacy.TextFromString("<toolbar-marker>"), f.record("toolbar")
		},
		WriteChangeToDesignModeJavaScript: func() (legacy.Text, error) {
			return legacy.TextFromString("/*change-helper*/"), f.record("change-helper")
		},
		WriteHTMLMode: func() (legacy.Text, error) {
			return legacy.TextFromString("<htmlmode-marker>"), f.record("htmlmode")
		},
		Page: func() (any, error) { return f.page, f.record("page") },
		RegisterStartup: func(page any, key, script legacy.Text) error {
			if page != f.page {
				return errors.New("different Page receiver")
			}
			if err := f.record("register"); err != nil {
				return err
			}
			f.key = append(legacy.Text{}, key...)
			f.script = append(legacy.Text{}, script...)
			return nil
		},
	}
}

func desktopFTBMshtmlIncrementCount(trace []string, name string) int {
	n := 0
	for _, stage := range trace {
		if stage == name {
			n++
		}
	}
	return n
}

func TestLinkDesktopFreeTextBoxMshtmlMarkupIncrement(t *testing.T) {
	f := newDesktopFTBMshtmlIncrementFixture()
	got, err := RenderLinkDesktopFreeTextBoxMshtml(f.steps())
	if err != nil {
		t.Fatal(err)
	}
	if !desktopAddUserIncrementContains(got, legacy.Text{'<', '&', '&', 'q', 'u', 'o', 't', ';', '>', 0xd800}) {
		t.Fatal("raw ViewState text only replaces double quotes; UTF16 must survive")
	}
	for _, marker := range []string{
		`<input type="hidden" name="FreeTextBox1" id="FreeTextBox1" value="`,
		`<iframe  name="FreeTextBox1" id="FreeTextBox1_TempFrame" style="display:none;"></iframe>`,
		`<table style="background-color:#D4D0C8;width:610px;height:300px;" BORDER=0>`,
		`<toolbar-marker>`, `<htmlmode-marker>`,
		`onBlur="FTB_CopyHtmlToHidden(FreeTextBox1_editor,document.getElementById('FreeTextBox1'),FreeTextBox1_HtmlMode);"`,
	} {
		if !strings.Contains(got.String(), marker) {
			t.Fatal(marker)
		}
	}
	if strings.Contains(got.String(), "<script") || strings.Contains(got.String(), "_Initialize(") || strings.Contains(got.String(), "__VIEWSTATE") {
		t.Fatal("startup belongs to Page registry, not returned markup or fabricated form state")
	}
	if f.key.String() != "FreeTextBox1_StartUpScript" {
		t.Fatal(f.key.String())
	}
	for _, marker := range []string{
		"editor.document.designMode = 'On';", "editor.document.contentEditable = 'True';",
		"FreeTextBox1_HtmlMode = false;", "FreeTextBox1_editor.document.onkeydown = FTB_FreeTextBox1_onKeyDown_Paragraph;",
		"editor.document.body.style.fontFamily = 'Courier New, Courier New';", "editor.document.body.style.fontSize = '';",
	} {
		if !strings.Contains(f.script.String(), marker) {
			t.Fatal(marker)
		}
	}
	if strings.Contains(f.script.String(), "createStyleSheet") || strings.Contains(f.script.String(), "scrollbar") {
		t.Fatal("default branch")
	}
	if !reflect.DeepEqual(f.trace[:2], []string{"style-pop", "ButtonPath"}) || !reflect.DeepEqual(f.trace[len(f.trace)-5:], []string{"page", "ID", "register", "AllowHtmlMode", "htmlmode"}) {
		t.Fatal(f.trace)
	}
	for name, want := range map[string]int{"EnableSsl": 2, "ReadOnly": 2, "StartMode": 2, "HtmlModeCss": 5, "DesignModeCss": 3, "unit-string": 2} {
		if desktopFTBMshtmlIncrementCount(f.trace, name) != want {
			t.Fatal(name, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxMshtmlBranchesIncrement(t *testing.T) {
	f := newDesktopFTBMshtmlIncrementFixture()
	f.bools["EnableSsl"], f.bools["ReadOnly"], f.bools["AllowHtmlMode"] = true, true, false
	f.bools["AlertClientToChangesInDesignMode"] = true
	f.texts["HtmlModeCss"], f.texts["DesignModeCss"] = legacy.TextFromString("html.css"), legacy.TextFromString("design.css")
	f.ints["ScrollbarMode"] = 1
	for _, name := range []string{"ThreeDLight", "Arrow", "Base", "DarkShadow", "Face", "Highlight", "Shadow", "Track"} {
		f.texts["ScrollbarStyle."+name+"ColorHtml"] = legacy.TextFromString(name)
	}
	f.modes = []int32{1, 0}
	got, err := RenderLinkDesktopFreeTextBoxMshtml(f.steps())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(got.String(), ` SRC="./"`) != 2 || strings.Contains(got.String(), "htmlmode-marker") {
		t.Fatal(got.String())
	}
	for _, marker := range []string{
		"editor.document.designMode = 'Off';", "editor.document.contentEditable = 'False';",
		"createStyleSheet('design.css');", "createStyleSheet('html.css');", "bs.scrollbar3dLightColor= 'ThreeDLight';",
		"bs.scrollbarTrackColor= 'Track';", "FreeTextBox1_HtmlMode = false;",
		"FreeTextBox1_ChangeMode(FreeTextBox1_editor,FreeTextBox1_TempFrame,'FreeTextBox1_Toolbar',true,true);",
	} {
		if !strings.Contains(f.script.String(), marker) {
			t.Fatal(marker)
		}
	}
	if strings.Count(f.script.String(), "/*change-helper*/") != 2 || strings.Contains(f.script.String(), "Courier New") {
		t.Fatal("alert helper / CSS mono condition")
	}
	f = newDesktopFTBMshtmlIncrementFixture()
	f.modes = []int32{0, 1}
	if _, err := RenderLinkDesktopFreeTextBoxMshtml(f.steps()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.script.String(), "FreeTextBox1_HtmlMode = true;") || strings.Contains(f.script.String(), "_Toolbar',true,true);") {
		t.Fatal("both StartMode reads must be independent")
	}
}

func TestLinkDesktopFreeTextBoxMshtmlNullEmptyIncrement(t *testing.T) {
	for _, null := range []bool{false, true} {
		f := newDesktopFTBMshtmlIncrementFixture()
		if null {
			f.texts["ButtonPath"], f.texts["HtmlModeCss"], f.texts["DesignModeCss"] = nil, nil, nil
		} else {
			f.texts["ButtonPath"] = legacy.Text{}
		}
		if _, err := RenderLinkDesktopFreeTextBoxMshtml(f.steps()); err != nil {
			t.Fatal(err)
		}
		if (desktopFTBMshtmlIncrementCount(f.trace, "set-path") == 1) == null {
			t.Fatal("null is not empty ButtonPath")
		}
		if strings.Contains(f.script.String(), "createStyleSheet") != null || strings.Contains(f.script.String(), "Courier New") == null {
			t.Fatal("CLR null != empty stylesheet condition")
		}
	}
	f := newDesktopFTBMshtmlIncrementFixture()
	f.texts["ViewStateText"] = nil
	if _, err := RenderLinkDesktopFreeTextBoxMshtml(f.steps()); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if desktopFTBMshtmlIncrementCount(f.trace, "page") != 0 {
		t.Fatal("missing raw getter adapter must not be silently converted to empty")
	}
}

func TestLinkDesktopFreeTextBoxMshtmlFailureOrderIncrement(t *testing.T) {
	for _, stage := range []string{"style-pop", "ButtonPath", "ViewStateText", "toolbar", "ReadOnly", "page", "register", "htmlmode"} {
		t.Run(stage, func(t *testing.T) {
			f := newDesktopFTBMshtmlIncrementFixture()
			f.fail = stage
			got, err := RenderLinkDesktopFreeTextBoxMshtml(f.steps())
			if got != nil || !errors.Is(err, f.err) || f.trace[len(f.trace)-1] != stage {
				t.Fatal(got, err, f.trace)
			}
			if stage == "register" && desktopFTBMshtmlIncrementCount(f.trace, "AllowHtmlMode") != 0 {
				t.Fatal("must stop before AllowHtmlMode after registry failure")
			}
		})
	}
	f := newDesktopFTBMshtmlIncrementFixture()
	p := f.steps()
	p.RegisterStartup = nil
	if _, err := RenderLinkDesktopFreeTextBoxMshtml(p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.trace[len(f.trace)-2:], []string{"page", "ID"}) {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopFreeTextBoxHtmlModeCacheIncrement(t *testing.T) {
	for _, start := range []int32{0, 1, 2} {
		f := newDesktopFTBMshtmlIncrementFixture()
		f.modes = []int32{start}
		f.bools["ShowStatusArea"] = true
		p := f.steps()
		original := p.TextProperty
		id := 0
		p.TextProperty = func(name string) (legacy.Text, error) {
			value, err := original(name)
			if name == "ID" && err == nil {
				id++
				value = legacy.TextFromString("id" + strconv.Itoa(id))
			}
			return value, err
		}
		got, err := RenderLinkDesktopFreeTextBoxHTMLMode(p)
		if err != nil {
			t.Fatal(err)
		}
		classes := []string{`CLASS="id3_StartTabOn"`, `CLASS="id1_TabOn"`, `CLASS="id2_TabOffRight"`}
		if start == 0 {
			classes = []string{`CLASS="id4_StartTabOff"`, `CLASS="id5_TabOffLeft"`, `CLASS="id6_TabOn"`}
		}
		for _, marker := range classes {
			if !strings.Contains(got.String(), marker) {
				t.Fatal(start, marker, got.String())
			}
		}
		if !strings.Contains(got.String(), `CLASS="FTB_StatusBar"`) || desktopFTBMshtmlIncrementCount(f.trace, "ShowStatusArea") != 1 || desktopFTBMshtmlIncrementCount(f.trace, "AutoHideToolbar") != 2 {
			t.Fatal(f.trace)
		}
		if len(linkDesktopFreeTextBoxHtmlModeTabs) != 57 {
			t.Fatal("original concat array has 58 slots including incoming row")
		}
	}
}

func TestLinkDesktopFreeTextBoxHtmlModeCheckboxIncrement(t *testing.T) {
	for _, start := range []int32{0, 1, 2} {
		f := newDesktopFTBMshtmlIncrementFixture()
		f.ints["HtmlMode"] = 1
		f.modes = []int32{start}
		f.bools["AutoHideToolbar"] = false
		got, err := RenderLinkDesktopFreeTextBoxHTMLMode(f.steps())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got.String(), "checked=true") != (start == 0) || !strings.Contains(got.String(), `_Toolbar',this.checked,false);`) || !strings.Contains(got.String(), "</input></td>\r\n\t\t\t</TD>") {
			t.Fatal(got.String())
		}
		if desktopFTBMshtmlIncrementCount(f.trace, "ShowStatusArea") != 0 || desktopFTBMshtmlIncrementCount(f.trace, "StartMode") != 1 {
			t.Fatal(f.trace)
		}
	}
	f := newDesktopFTBMshtmlIncrementFixture()
	f.ints["HtmlMode"] = 99
	got, err := RenderLinkDesktopFreeTextBoxHTMLMode(f.steps())
	if err != nil || got.String() != "\r\n\t<TR><TD>\r\n\t</TD></TR>" || !reflect.DeepEqual(f.trace, []string{"HtmlMode"}) {
		t.Fatal(got.String(), err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxChangeToDesignIncrement(t *testing.T) {
	f := newDesktopFTBMshtmlIncrementFixture()
	got, err := RenderLinkDesktopFreeTextBoxChangeToDesign(f.steps())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.String(), "editor.document.body.style.fontFamily = '';") || strings.Contains(got.String(), "fontSize") || strings.Contains(got.String(), "styleSheets") {
		t.Fatal("original shorter helper", got.String())
	}
	if !reflect.DeepEqual(f.trace, []string{"HtmlModeDefaultsToMonoSpaceFont", "HtmlModeCss", "HtmlModeCss", "DesignModeCss", "ID"}) {
		t.Fatal(f.trace)
	}
	f = newDesktopFTBMshtmlIncrementFixture()
	f.texts["HtmlModeCss"] = nil
	got, err = RenderLinkDesktopFreeTextBoxChangeToDesign(f.steps())
	if err != nil || strings.Contains(got.String(), "fontFamily") || !strings.Contains(got.String(), "styleSheets[1].disabled = true;") || desktopFTBMshtmlIncrementCount(f.trace, "DesignModeCss") != 0 {
		t.Fatal(got.String(), err, f.trace)
	}
	f = newDesktopFTBMshtmlIncrementFixture()
	f.fail = "ID"
	if got, err = RenderLinkDesktopFreeTextBoxChangeToDesign(f.steps()); got != nil || !errors.Is(err, f.err) {
		t.Fatal(got, err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarFreshObjectsIncrement(t *testing.T) {
	types := []string{"FreeTextBoxControls.ToolbarButton", "FreeTextBoxControls.ToolbarDropDownList", "FreeTextBoxControls.ToolbarSeparator", "DerivedToolbarButton", "Unknown"}
	counts := map[string]int{}
	typeCalls := make([]int, len(types))
	list, toolbar, items := &struct{ tag int }{1}, &struct{ tag int }{2}, &struct{ tag int }{3}
	errMarker := errors.New("wrong receiver")
	p := LinkDesktopFreeTextBoxToolbarSteps{
		List: func() (any, error) { counts["list"]++; return list, nil },
		ListCount: func(value any) (int32, error) {
			counts["list-count"]++
			if value != list {
				return 0, errMarker
			}
			return 1, nil
		},
		ListAt: func(value any, index int32) (any, error) {
			counts["list-at"]++
			if value != list || index != 0 {
				return nil, errMarker
			}
			return toolbar, nil
		},
		Name: func(value any) (legacy.Text, error) {
			if value != toolbar {
				return nil, errMarker
			}
			return legacy.TextFromString("Main"), nil
		},
		Items: func(value any) (any, error) {
			counts["items"]++
			if value != toolbar {
				return nil, errMarker
			}
			return items, nil
		},
		ItemCount: func(value any) (int32, error) {
			counts["item-count"]++
			if value != items {
				return 0, errMarker
			}
			return int32(len(types)), nil
		},
		ItemAt: func(value any, index int32) (any, error) {
			if value != items {
				return nil, errMarker
			}
			return int(index), nil
		},
		ExactItemType: func(value any) (string, error) { at := value.(int); typeCalls[at]++; return types[at], nil },
		TextProperty: func(name string) (legacy.Text, error) {
			counts[name]++
			switch name {
			case "ID":
				return legacy.TextFromString("ftb"), nil
			case "ButtonPath":
				return legacy.TextFromString("/buttons/"), nil
			case "ButtonFileExtention":
				return legacy.TextFromString("gif"), nil
			case "ToolbarBackColorHtml":
				if counts["color-check"] != 1 {
					return nil, errMarker
				}
				return legacy.TextFromString("second-fresh-color"), nil
			default:
				return nil, errMarker
			}
		},
		ToolbarBackColorIsEmpty: func() (bool, error) { counts["color-check"]++; return false, nil },
		WriteButton: func(value any) (legacy.Text, error) {
			if value != 0 {
				return nil, errMarker
			}
			return legacy.TextFromString("[button]"), nil
		},
		WriteDropdown: func(value any) (legacy.Text, error) {
			if value != 1 {
				return nil, errMarker
			}
			return legacy.TextFromString("[dropdown]"), nil
		},
		WriteSeparator: func() (legacy.Text, error) { return legacy.TextFromString("[separator]"), nil },
	}
	got, err := RenderLinkDesktopFreeTextBoxToolbar(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(typeCalls, []int{1, 2, 3, 3, 3}) || counts["list"] != 3 || counts["list-count"] != 2 || counts["items"] != 11 || counts["item-count"] != 6 {
		t.Fatal(typeCalls, counts)
	}
	for _, marker := range []string{`ID="ftb_Toolbar_Main" CLASS="ftb_Toolbar"`, `BGCOLOR="second-fresh-color"><TR>[button][dropdown][separator]`, `/buttons/toolbar.end.gif`} {
		if !strings.Contains(got.String(), marker) {
			t.Fatal(marker)
		}
	}
	counts = map[string]int{}
	p.ItemCount = func(value any) (int32, error) {
		counts["item-count"]++
		if value != items {
			return 0, errMarker
		}
		if counts["item-count"] == 1 {
			return 5, nil
		}
		return 0, nil
	}
	got, err = RenderLinkDesktopFreeTextBoxToolbar(p)
	if err != nil || !strings.Contains(got.String(), "[button]") || strings.Contains(got.String(), "[dropdown]") || counts["items"] != 3 || counts["item-count"] != 2 {
		t.Fatal("changing Items.Count must be observed, not materialized once", got, err, counts)
	}
	counts = map[string]int{}
	p.ToolbarBackColorIsEmpty = func() (bool, error) { return true, nil }
	if _, err := RenderLinkDesktopFreeTextBoxToolbar(p); err != nil || counts["ToolbarBackColorHtml"] != 0 {
		t.Fatal("empty color must avoid ToHtml", err, counts)
	}
	p.WriteButton = func(any) (legacy.Text, error) { return nil, errMarker }
	if got, err := RenderLinkDesktopFreeTextBoxToolbar(p); got != nil || !errors.Is(err, errMarker) {
		t.Fatal(got, err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarDynamicCountIncrement(t *testing.T) {
	listReads, countReads, itemReads := 0, 0, 0
	p := LinkDesktopFreeTextBoxToolbarSteps{
		List: func() (any, error) { listReads++; return listReads, nil },
		ListCount: func(value any) (int32, error) {
			countReads++
			if value != 1 {
				t.Fatal(value)
			}
			return 0, nil
		},
		ListAt: func(any, int32) (any, error) { itemReads++; return nil, nil },
	}
	got, err := RenderLinkDesktopFreeTextBoxToolbar(p)
	if err != nil || got == nil || len(got) != 0 || listReads != 1 || countReads != 1 || itemReads != 0 {
		t.Fatal(got, err, listReads, countReads, itemReads)
	}
	p.List = nil
	if _, err := RenderLinkDesktopFreeTextBoxToolbar(p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
