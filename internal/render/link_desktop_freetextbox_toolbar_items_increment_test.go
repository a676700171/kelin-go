package render

import (
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFTBToolbarItemIncrementFixture struct {
	trace                       []string
	item                        int
	modes, itemModes            []int32
	modeAt, itemModeAt          int
	buttonType                  int32
	visible                     bool
	title                       legacy.Text
	styleWidth, styleHeight     []float64
	styleWidthAt, styleHeightAt int
	itemWidth                   []float64
	itemWidthAt                 int
	fail                        string
	err                         error
}

func newDesktopFTBToolbarItemIncrementFixture() *desktopFTBToolbarItemIncrementFixture {
	return &desktopFTBToolbarItemIncrementFixture{
		item: 100, modes: []int32{1}, itemModes: []int32{1}, visible: true,
		title: legacy.TextFromString(`<B&"title>`), styleWidth: []float64{0}, styleHeight: []float64{0},
		itemWidth: []float64{21}, err: errors.New("original toolbar item failure"),
	}
}

func (f *desktopFTBToolbarItemIncrementFixture) record(stage string) error {
	f.trace = append(f.trace, stage)
	if f.fail == stage {
		return f.err
	}
	return nil
}

func (f *desktopFTBToolbarItemIncrementFixture) steps() LinkDesktopFreeTextBoxToolbarItemSteps {
	return LinkDesktopFreeTextBoxToolbarItemSteps{
		TextProperty: func(name string) (legacy.Text, error) {
			if err := f.record(name); err != nil {
				return nil, err
			}
			switch name {
			case "ID":
				return legacy.TextFromString("ftb"), nil
			case "ButtonPath":
				return legacy.TextFromString("/buttons/"), nil
			case "ButtonFileExtention":
				return legacy.TextFromString("gif"), nil
			default:
				return nil, errors.New("unknown control text " + name)
			}
		},
		BoolProperty: func(name string) (bool, error) {
			if err := f.record(name); err != nil {
				return false, err
			}
			if name == "ButtonOverImage" {
				return true, nil
			}
			if name == "ButtonDownImage" {
				return false, nil
			}
			return false, errors.New("unknown control bool " + name)
		},
		IntProperty: func(name string) (int32, error) {
			if err := f.record(name); err != nil {
				return 0, err
			}
			if name == "ButtonType" {
				return f.buttonType, nil
			}
			if name != "ButtonTitleMode" || f.modeAt >= len(f.modes) {
				return 0, errors.New("extra control title mode read")
			}
			value := f.modes[f.modeAt]
			f.modeAt++
			return value, nil
		},
		ItemButtonTitleModeField: func(item any) (int32, error) {
			if err := f.record("item-title-mode"); err != nil {
				return 0, err
			}
			if item != f.item || f.itemModeAt >= len(f.itemModes) {
				return 0, errors.New("extra item title mode read")
			}
			value := f.itemModes[f.itemModeAt]
			f.itemModeAt++
			return value, nil
		},
		ItemTextProperty: func(item any, name string) (legacy.Text, error) {
			if item != f.item {
				return nil, errors.New("wrong item receiver")
			}
			if err := f.record("item-" + name); err != nil {
				return nil, err
			}
			switch name {
			case "Title":
				return f.title, nil
			case "Name":
				return legacy.TextFromString("CULTURE-DEPENDENT"), nil
			case "Function":
				return legacy.TextFromString("FTB_Save"), nil
			default:
				return nil, errors.New("unknown item text " + name)
			}
		},
		ItemBoolProperty: func(item any, name string) (bool, error) {
			if err := f.record("item-" + name); err != nil {
				return false, err
			}
			if item != f.item || name != "Visible" {
				return false, errors.New("wrong item bool receiver")
			}
			return f.visible, nil
		},
		UnitProperty: func(name string) (LinkDesktopFreeTextBoxUnit, error) {
			if err := f.record(name); err != nil {
				return LinkDesktopFreeTextBoxUnit{}, err
			}
			var value float64
			if name == "ButtonStyle.Width" {
				if f.styleWidthAt >= len(f.styleWidth) {
					return LinkDesktopFreeTextBoxUnit{}, errors.New("extra style Width read")
				}
				value = f.styleWidth[f.styleWidthAt]
				f.styleWidthAt++
			} else if name == "ButtonStyle.Height" {
				if f.styleHeightAt >= len(f.styleHeight) {
					return LinkDesktopFreeTextBoxUnit{}, errors.New("extra style Height read")
				}
				value = f.styleHeight[f.styleHeightAt]
				f.styleHeightAt++
			} else {
				return LinkDesktopFreeTextBoxUnit{}, errors.New("unknown style unit")
			}
			return LinkDesktopFreeTextBoxUnit{Type: 1, Value: value}, nil
		},
		ItemUnitProperty: func(item any, name string) (LinkDesktopFreeTextBoxUnit, error) {
			if err := f.record("item-" + name); err != nil {
				return LinkDesktopFreeTextBoxUnit{}, err
			}
			if item != f.item {
				return LinkDesktopFreeTextBoxUnit{}, errors.New("wrong unit receiver")
			}
			if name == "Width" {
				if f.itemWidthAt >= len(f.itemWidth) {
					return LinkDesktopFreeTextBoxUnit{}, errors.New("extra item Width read")
				}
				value := f.itemWidth[f.itemWidthAt]
				f.itemWidthAt++
				return LinkDesktopFreeTextBoxUnit{Type: 1, Value: value}, nil
			}
			if name == "Height" {
				return LinkDesktopFreeTextBoxUnit{Type: 1, Value: 20}, nil
			}
			return LinkDesktopFreeTextBoxUnit{}, errors.New("unknown item unit")
		},
		UnitToString: func(unit LinkDesktopFreeTextBoxUnit) (legacy.Text, error) {
			if err := f.record("unit-string"); err != nil {
				return nil, err
			}
			return legacy.TextFromString(strconv.FormatFloat(unit.Value, 'f', -1, 64) + "px"), nil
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
		StringToLower: func(value legacy.Text) (legacy.Text, error) {
			if err := f.record("lower"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, f.err
			}
			return legacy.TextFromString("culture-lower"), nil
		},
		StringReplace: func(value, old, replacement legacy.Text) (legacy.Text, error) {
			if err := f.record("replace"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, f.err
			}
			if old.String() != `"` || replacement.String() != "'" {
				return nil, errors.New("wrong original replacement")
			}
			return value.Replace(`"`, "'"), nil
		},
	}
}

func TestLinkDesktopFreeTextBoxToolbarButtonOutputIncrement(t *testing.T) {
	f := newDesktopFTBToolbarItemIncrementFixture()
	got, err := RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{
		`<TD NOWRAP class="ftb_ButtonNormal" onClick="FTB_Save(ftb_editor, ftb_HtmlMode);"`,
		`onMouseOver="FTB_ButtonOver(this,'ftb',1,0);"`,
		`onMouseUp="FTB_ButtonUp(this,'ftb',1,0);">`,
		`<IMG UNSELECTABLE="on"  SRC="/buttons/culture-lower.gif" ALT="<B&"title>" WIDTH=21px HEIGHT=20px align=absmiddle>`,
		`<SPAN UNSELECTABLE="on"><B&"title></SPAN>&nbsp;</TD>`,
	} {
		if !strings.Contains(got.String(), marker) {
			t.Fatal(marker, got.String())
		}
	}
	for name, want := range map[string]int{"ButtonTitleMode": 1, "item-title-mode": 1, "ButtonOverImage": 4, "ButtonDownImage": 4, "ID": 7, "item-Title": 2, "lower": 1, "unit-string": 2} {
		if desktopFTBMshtmlIncrementCount(f.trace, name) != want {
			t.Fatal(name, f.trace)
		}
	}
	if strings.Contains(got.String(), "__doPostBack") || strings.Contains(got.String(), "bt_ok") || strings.Contains(got.String(), "&lt;") {
		t.Fatal("toolbar Save is raw client command, not page save handler")
	}
}

func TestLinkDesktopFreeTextBoxToolbarButtonFreshSizeTitleIncrement(t *testing.T) {
	f := newDesktopFTBToolbarItemIncrementFixture()
	f.modes, f.itemModes = []int32{1, 2}, []int32{0}
	f.styleWidth, f.styleHeight = []float64{10, 31, 47}, []float64{99}
	got, err := RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.String(), "WIDTH=31px HEIGHT=47px") || !strings.Contains(got.String(), "<SPAN") {
		t.Fatal("preserve original Height->fresh Width bug", got.String())
	}
	for name, want := range map[string]int{"ButtonTitleMode": 2, "item-title-mode": 1, "item-Title": 3, "length": 1, "ButtonStyle.Width": 3, "ButtonStyle.Height": 1, "item-Width": 0, "item-Height": 0} {
		if desktopFTBMshtmlIncrementCount(f.trace, name) != want {
			t.Fatal(name, f.trace)
		}
	}
	f = newDesktopFTBToolbarItemIncrementFixture()
	f.modes, f.itemModes, f.title = []int32{0, 2}, []int32{2}, legacy.Text{}
	got, err = RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item)
	if err != nil || !strings.Contains(got.String(), `<SPAN UNSELECTABLE="on"></SPAN>`) {
		t.Fatal("item mode2 still shows empty title", got, err)
	}
	f = newDesktopFTBToolbarItemIncrementFixture()
	f.modes, f.itemModes = []int32{1, 0}, []int32{0, 0}
	got, err = RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item)
	if err != nil || strings.Contains(got.String(), "<SPAN") || desktopFTBMshtmlIncrementCount(f.trace, "item-title-mode") != 2 {
		t.Fatal("field mode re-read", got, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxToolbarButtonVisibilityInputIncrement(t *testing.T) {
	f := newDesktopFTBToolbarItemIncrementFixture()
	f.visible = false
	got, err := RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item)
	want := []string{"ButtonTitleMode", "item-title-mode", "ButtonStyle.Width", "item-Width", "ButtonStyle.Height", "item-Height", "item-Visible"}
	if err != nil || got == nil || len(got) != 0 || !reflect.DeepEqual(f.trace, want) {
		t.Fatal(got, err, f.trace)
	}
	f = newDesktopFTBToolbarItemIncrementFixture()
	f.buttonType = 1
	got, err = RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item)
	if err != nil || got.String() != "\r\n\t\t\t<TD><INPUT TYPE=\"button\" onClick=\"FTB_Save(ftb_editor, ftb_HtmlMode);\" SRC=\"/buttons/culture-lower.gif\" VALUE=\"<B&\"title>\" ></TD>" {
		t.Fatal(got.String(), err)
	}
	if desktopFTBMshtmlIncrementCount(f.trace, "unit-string") != 0 || desktopFTBMshtmlIncrementCount(f.trace, "ButtonOverImage") != 0 {
		t.Fatal(f.trace)
	}
	f = newDesktopFTBToolbarItemIncrementFixture()
	f.styleWidth, f.styleHeight = []float64{math.NaN()}, []float64{math.NaN()}
	f.buttonType = 99
	got, err = RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item)
	if err != nil || !strings.Contains(got.String(), "WIDTH=21px HEIGHT=20px") || !strings.Contains(got.String(), "<IMG") {
		t.Fatal("ble.un uses item fallback for NaN; non1 type is image", got, err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarButtonFailureIncrement(t *testing.T) {
	for _, stage := range []string{"ButtonTitleMode", "item-title-mode", "ButtonStyle.Width", "item-Visible", "ButtonOverImage", "lower", "unit-string"} {
		f := newDesktopFTBToolbarItemIncrementFixture()
		f.fail = stage
		got, err := RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item)
		if got != nil || !errors.Is(err, f.err) || f.trace[len(f.trace)-1] != stage {
			t.Fatal(stage, got, err, f.trace)
		}
	}
	f := newDesktopFTBToolbarItemIncrementFixture()
	f.modes, f.title = []int32{0, 2}, nil
	if got, err := RenderLinkDesktopFreeTextBoxToolbarButton(f.steps(), f.item); got != nil || !errors.Is(err, f.err) || f.trace[len(f.trace)-1] != "length" {
		t.Fatal("null title Length must fail before sizes", got, err, f.trace)
	}
	f = newDesktopFTBToolbarItemIncrementFixture()
	p := f.steps()
	p.StringToLower = nil
	if _, err := RenderLinkDesktopFreeTextBoxToolbarButton(p, f.item); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

type desktopFTBDropdownIncrementFixture struct {
	*desktopFTBToolbarItemIncrementFixture
	values, names []legacy.Text
	empty         []bool
	brightness    []float32
	index         int
	disposeErr    error
}

func newDesktopFTBDropdownIncrementFixture() *desktopFTBDropdownIncrementFixture {
	return &desktopFTBDropdownIncrementFixture{
		desktopFTBToolbarItemIncrementFixture: newDesktopFTBToolbarItemIncrementFixture(),
		values:                                []legacy.Text{legacy.TextFromString(`<"&>`), legacy.TextFromString("second")},
		names:                                 []legacy.Text{legacy.TextFromString("<raw&name>"), legacy.TextFromString("second name")},
		empty:                                 []bool{false, true}, brightness: []float32{0.3, 0.9}, index: -1,
	}
}

func (f *desktopFTBDropdownIncrementFixture) dropdownSteps() LinkDesktopFreeTextBoxToolbarItemSteps {
	p := f.steps()
	original := p.ItemTextProperty
	p.ItemTextProperty = func(item any, name string) (legacy.Text, error) {
		if item == f.item {
			return original(item, name)
		}
		at, ok := item.(int)
		if !ok || at != f.index {
			return nil, errors.New("wrong current list item")
		}
		if err := f.record("row-" + name); err != nil {
			return nil, err
		}
		if name == "Value" {
			return f.values[at], nil
		}
		if name == "Name" {
			return f.names[at], nil
		}
		return nil, errors.New("unknown row text")
	}
	p.DropdownItems = func(item any) (any, error) {
		if item != f.item {
			return nil, f.err
		}
		return "items", f.record("items-field")
	}
	p.GetEnumerator = func(items any) (any, error) {
		if items != "items" {
			return nil, f.err
		}
		return "enumerator", f.record("get-enumerator")
	}
	p.MoveNext = func(e any) (bool, error) {
		if e != "enumerator" {
			return false, f.err
		}
		if err := f.record("move-next"); err != nil {
			return false, err
		}
		f.index++
		return f.index < len(f.values), nil
	}
	p.Current = func(e any) (any, error) {
		if e != "enumerator" {
			return nil, f.err
		}
		return f.index, f.record("current")
	}
	p.CastToolbarListItem = func(item any) (any, error) {
		if item != f.index {
			return nil, f.err
		}
		return item, f.record("cast")
	}
	p.ItemBackColorIsEmpty = func(item any) (bool, error) {
		if item != f.index {
			return false, f.err
		}
		return f.empty[f.index], f.record("color-empty")
	}
	p.ItemBackColorToHTML = func(item any) (legacy.Text, error) {
		if item != f.index {
			return nil, f.err
		}
		return legacy.TextFromString("second-fresh-color"), f.record("color-html")
	}
	p.ItemBackColorBrightness = func(item any) (float32, error) {
		if item != f.index {
			return 0, f.err
		}
		return f.brightness[f.index], f.record("brightness")
	}
	p.DisposeIfImplemented = func(e any) error {
		if e != "enumerator" {
			return f.err
		}
		if err := f.record("dispose"); err != nil {
			return err
		}
		return f.disposeErr
	}
	return p
}

func TestLinkDesktopFreeTextBoxToolbarDropdownOutputIncrement(t *testing.T) {
	f := newDesktopFTBDropdownIncrementFixture()
	f.itemWidth = []float64{1, 90}
	got, err := RenderLinkDesktopFreeTextBoxToolbarDropdown(f.dropdownSteps(), f.item)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{
		`STYLE="padding-left:4px;width: 90px;"`, `NAME="ftb_CULTURE-DEPENDENT"`,
		`onChange="FTB_Save(ftb_editor,ftb_HtmlMode,this[this.selectedIndex].innerText,this[this.selectedIndex].value);this.selectedIndex=0;"`,
		`<OPTION VALUE=""><B&"title></OPTION>`,
		`<OPTION VALUE="<'&>" style="background-color: second-fresh-color;color: #FFFFFF;"><raw&name></OPTION>`,
		"<OPTION VALUE=\"second\">second name</OPTION>\n", "\t\t\t\t</SELECT>\n\t\t\t</TD>",
	} {
		if !strings.Contains(got.String(), marker) {
			t.Fatal(marker, got.String())
		}
	}
	for name, want := range map[string]int{"item-Width": 2, "move-next": 3, "current": 2, "cast": 2, "color-empty": 2, "color-html": 1, "brightness": 1, "replace": 2, "dispose": 1, "lower": 0} {
		if desktopFTBMshtmlIncrementCount(f.trace, name) != want {
			t.Fatal(name, f.trace)
		}
	}
	start := 0
	for at, name := range f.trace {
		if name == "get-enumerator" {
			start = at + 1
			break
		}
	}
	want := []string{"move-next", "current", "cast", "row-Value", "replace", "color-empty", "color-html", "brightness", "row-Name", "move-next", "current", "cast", "row-Value", "replace", "color-empty", "row-Name", "move-next", "dispose"}
	if !reflect.DeepEqual(f.trace[start:], want) {
		t.Fatal(f.trace[start:])
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownBrightnessIncrement(t *testing.T) {
	for _, brightness := range []float32{0.399, 0.4, float32(math.NaN())} {
		f := newDesktopFTBDropdownIncrementFixture()
		f.brightness[0] = brightness
		// A nonpositive width omits inline width and a second getter read.
		f.itemWidth = []float64{math.NaN()}
		got, err := RenderLinkDesktopFreeTextBoxToolbarDropdown(f.dropdownSteps(), f.item)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got.String(), "color: #FFFFFF;") != (float64(brightness) < 0.4) || strings.Contains(got.String(), "width:") || desktopFTBMshtmlIncrementCount(f.trace, "item-Width") != 1 {
			t.Fatal(brightness, got.String(), f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownFinallyIncrement(t *testing.T) {
	for _, stage := range []string{"move-next", "current", "cast", "row-Value", "replace", "color-empty", "color-html", "brightness", "row-Name"} {
		f := newDesktopFTBDropdownIncrementFixture()
		f.itemWidth = []float64{0}
		f.fail = stage
		got, err := RenderLinkDesktopFreeTextBoxToolbarDropdown(f.dropdownSteps(), f.item)
		if got != nil || !errors.Is(err, f.err) || !reflect.DeepEqual(f.trace[len(f.trace)-2:], []string{stage, "dispose"}) {
			t.Fatal(stage, got, err, f.trace)
		}
	}
	f := newDesktopFTBDropdownIncrementFixture()
	f.itemWidth = []float64{0}
	f.fail = "current"
	f.disposeErr = errors.New("Dispose replaces Current")
	if got, err := RenderLinkDesktopFreeTextBoxToolbarDropdown(f.dropdownSteps(), f.item); got != nil || !errors.Is(err, f.disposeErr) || errors.Is(err, f.err) {
		t.Fatal(got, err)
	}
	f = newDesktopFTBDropdownIncrementFixture()
	f.itemWidth = []float64{0}
	f.values[0] = nil
	if got, err := RenderLinkDesktopFreeTextBoxToolbarDropdown(f.dropdownSteps(), f.item); got != nil || !errors.Is(err, f.err) || !reflect.DeepEqual(f.trace[len(f.trace)-2:], []string{"replace", "dispose"}) {
		t.Fatal("null Value invokes original Replace and finally", got, err, f.trace)
	}
	f = newDesktopFTBDropdownIncrementFixture()
	f.itemWidth = []float64{0}
	f.disposeErr = errors.New("Dispose failure after normal loop")
	if got, err := RenderLinkDesktopFreeTextBoxToolbarDropdown(f.dropdownSteps(), f.item); got != nil || !errors.Is(err, f.disposeErr) {
		t.Fatal(got, err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarDropdownEarlyFailureIncrement(t *testing.T) {
	f := newDesktopFTBDropdownIncrementFixture()
	f.visible = false
	got, err := RenderLinkDesktopFreeTextBoxToolbarDropdown(f.dropdownSteps(), f.item)
	if err != nil || got == nil || len(got) != 0 || !reflect.DeepEqual(f.trace, []string{"item-Visible"}) {
		t.Fatal(got, err, f.trace)
	}
	for _, stage := range []string{"item-Width", "item-Title", "items-field", "get-enumerator"} {
		f = newDesktopFTBDropdownIncrementFixture()
		f.itemWidth = []float64{0}
		f.fail = stage
		got, err = RenderLinkDesktopFreeTextBoxToolbarDropdown(f.dropdownSteps(), f.item)
		if got != nil || !errors.Is(err, f.err) || desktopFTBMshtmlIncrementCount(f.trace, "dispose") != 0 {
			t.Fatal(stage, got, err, f.trace)
		}
	}
	f = newDesktopFTBDropdownIncrementFixture()
	f.itemWidth = []float64{0}
	p := f.dropdownSteps()
	p.DisposeIfImplemented = nil
	if got, err := RenderLinkDesktopFreeTextBoxToolbarDropdown(p, f.item); got != nil || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(got, err)
	}
}

func TestLinkDesktopFreeTextBoxToolbarSeparatorIncrement(t *testing.T) {
	f := newDesktopFTBToolbarItemIncrementFixture()
	got, err := RenderLinkDesktopFreeTextBoxToolbarSeparator(f.steps())
	if err != nil || got.String() != "\r\n\t\t\t<TD class=\"ftb_None\"><IMG UNSELECTABLE=\"on\" SRC=\"/buttons/separator.gif\" WIDTH=5 HEIGHT=20></TD>" || !reflect.DeepEqual(f.trace, []string{"ID", "ButtonPath", "ButtonFileExtention"}) {
		t.Fatal(got.String(), err, f.trace)
	}
	f = newDesktopFTBToolbarItemIncrementFixture()
	f.fail = "ButtonPath"
	if got, err := RenderLinkDesktopFreeTextBoxToolbarSeparator(f.steps()); got != nil || !errors.Is(err, f.err) || f.trace[len(f.trace)-1] != "ButtonPath" {
		t.Fatal(got, err, f.trace)
	}
}
