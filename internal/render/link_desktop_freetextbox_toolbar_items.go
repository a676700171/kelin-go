package render

import (
	"fmt"

	"kelin-go/internal/legacy"
)

type LinkDesktopFreeTextBoxToolbarItemSteps struct {
	TextProperty             func(name string) (legacy.Text, error)
	BoolProperty             func(name string) (bool, error)
	IntProperty              func(name string) (int32, error)
	UnitProperty             func(name string) (LinkDesktopFreeTextBoxUnit, error)
	ItemTextProperty         func(item any, name string) (legacy.Text, error)
	ItemBoolProperty         func(item any, name string) (bool, error)
	ItemUnitProperty         func(item any, name string) (LinkDesktopFreeTextBoxUnit, error)
	ItemButtonTitleModeField func(item any) (int32, error)
	UnitToString             func(LinkDesktopFreeTextBoxUnit) (legacy.Text, error)
	// These operations must preserve CLR culture, null receivers, and UTF16.
	StringToLower        func(legacy.Text) (legacy.Text, error)
	StringLength         func(legacy.Text) (int32, error)
	StringReplace        func(value, old, replacement legacy.Text) (legacy.Text, error)
	DropdownItems        func(item any) (any, error)
	GetEnumerator        func(items any) (any, error)
	MoveNext             func(enumerator any) (bool, error)
	Current              func(enumerator any) (any, error)
	CastToolbarListItem  func(value any) (any, error)
	DisposeIfImplemented func(enumerator any) error
	// Each callback performs a separate fresh BackColor read. Brightness is the
	// original Single result, widened before comparison with the Double 0.4.
	ItemBackColorIsEmpty    func(item any) (bool, error)
	ItemBackColorToHTML     func(item any) (legacy.Text, error)
	ItemBackColorBrightness func(item any) (float32, error)
}

type linkDesktopFreeTextBoxToolbarItemPart struct {
	literal, control, item, boolean, cachedText, cachedUnit string
	lower                                                   bool
}

func linkDesktopFreeTextBoxToolbarItemPending(name string) error {
	return fmt.Errorf("%w: FreeTextBox toolbar item %s", ErrLinkDesktopAddUserRenderPending, name)
}

func linkDesktopFreeTextBoxToolbarItemProgram(p LinkDesktopFreeTextBoxToolbarItemSteps, item any, parts []linkDesktopFreeTextBoxToolbarItemPart, texts map[string]legacy.Text, units map[string]LinkDesktopFreeTextBoxUnit) (legacy.Text, error) {
	out := legacy.Text{}
	for _, part := range parts {
		var value legacy.Text
		var err error
		switch {
		case part.control != "":
			if p.TextProperty == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending(part.control)
			}
			value, err = p.TextProperty(part.control)
		case part.item != "":
			if p.ItemTextProperty == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarItem." + part.item)
			}
			value, err = p.ItemTextProperty(item, part.item)
		case part.boolean != "":
			if p.BoolProperty == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending(part.boolean)
			}
			flag, e := p.BoolProperty(part.boolean)
			if e != nil {
				return nil, e
			}
			// Original BoolToNumber RVA41844 returns strings, not Boolean.ToString.
			value = legacy.TextFromString("0")
			if flag {
				value = legacy.TextFromString("1")
			}
		case part.cachedText != "":
			var exists bool
			value, exists = texts[part.cachedText]
			if !exists {
				return nil, linkDesktopFreeTextBoxToolbarItemPending("cached " + part.cachedText)
			}
		case part.cachedUnit != "":
			unit, exists := units[part.cachedUnit]
			if !exists || p.UnitToString == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending("cached Unit.ToString")
			}
			value, err = p.UnitToString(unit)
		default:
			value = legacy.TextFromString(part.literal)
		}
		if err != nil {
			return nil, err
		}
		if part.lower {
			if p.StringToLower == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending("String.ToLower")
			}
			value, err = p.StringToLower(value)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, value...)
	}
	return out, nil
}

// Original WriteToolbarButtonHtml RVA40880. Size/title getters run even when
// Visible is false; positive style Height selects a fresh style WIDTH, as in IL.
func RenderLinkDesktopFreeTextBoxToolbarButton(p LinkDesktopFreeTextBoxToolbarItemSteps, item any) (legacy.Text, error) {
	integer := func(name string) (int32, error) {
		if p.IntProperty == nil {
			return 0, linkDesktopFreeTextBoxToolbarItemPending(name)
		}
		return p.IntProperty(name)
	}
	itemMode := func() (int32, error) {
		if p.ItemButtonTitleModeField == nil {
			return 0, linkDesktopFreeTextBoxToolbarItemPending("ToolbarButton.ButtonTitleMode field")
		}
		return p.ItemButtonTitleModeField(item)
	}
	mode, err := integer("ButtonTitleMode")
	if err != nil {
		return nil, err
	}
	showTitle := false
	if mode == 1 {
		value, err := itemMode()
		if err != nil {
			return nil, err
		}
		showTitle = value == 1
	}
	if !showTitle {
		mode, err = integer("ButtonTitleMode")
		if err != nil {
			return nil, err
		}
		if mode == 2 {
			if p.ItemTextProperty == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarItem.Title")
			}
			title, err := p.ItemTextProperty(item, "Title")
			if err != nil {
				return nil, err
			}
			if p.StringLength == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending("String.Length")
			}
			length, err := p.StringLength(title)
			if err != nil {
				return nil, err
			}
			showTitle = length > 0
		}
		if !showTitle {
			value, err := itemMode()
			if err != nil {
				return nil, err
			}
			showTitle = value == 2
		}
	}
	styleUnit := func(name string) (LinkDesktopFreeTextBoxUnit, error) {
		if p.UnitProperty == nil {
			return LinkDesktopFreeTextBoxUnit{}, linkDesktopFreeTextBoxToolbarItemPending(name)
		}
		return p.UnitProperty(name)
	}
	itemUnit := func(name string) (LinkDesktopFreeTextBoxUnit, error) {
		if p.ItemUnitProperty == nil {
			return LinkDesktopFreeTextBoxUnit{}, linkDesktopFreeTextBoxToolbarItemPending("ToolbarItem." + name)
		}
		return p.ItemUnitProperty(item, name)
	}
	width, err := styleUnit("ButtonStyle.Width")
	if err != nil {
		return nil, err
	}
	if width.Value > 0 {
		width, err = styleUnit("ButtonStyle.Width")
	} else {
		width, err = itemUnit("Width")
	}
	if err != nil {
		return nil, err
	}
	height, err := styleUnit("ButtonStyle.Height")
	if err != nil {
		return nil, err
	}
	if height.Value > 0 {
		height, err = styleUnit("ButtonStyle.Width")
	} else {
		height, err = itemUnit("Height")
	}
	if err != nil {
		return nil, err
	}
	if p.ItemBoolProperty == nil {
		return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarItem.Visible")
	}
	visible, err := p.ItemBoolProperty(item, "Visible")
	if err != nil {
		return nil, err
	}
	if !visible {
		return legacy.Text{}, nil
	}
	buttonType, err := integer("ButtonType")
	if err != nil {
		return nil, err
	}
	if buttonType == 1 {
		return linkDesktopFreeTextBoxToolbarItemProgram(p, item, linkDesktopFreeTextBoxToolbarInputButton, nil, nil)
	}
	out, err := linkDesktopFreeTextBoxToolbarItemProgram(p, item, linkDesktopFreeTextBoxToolbarImageButtonOpen, nil, nil)
	if err != nil {
		return nil, err
	}
	image, err := linkDesktopFreeTextBoxToolbarItemProgram(p, item, linkDesktopFreeTextBoxToolbarImageButtonImage, nil, map[string]LinkDesktopFreeTextBoxUnit{"width": width, "height": height})
	if err != nil {
		return nil, err
	}
	out = append(out, image...)
	if showTitle {
		title, err := p.ItemTextProperty(item, "Title")
		if err != nil {
			return nil, err
		}
		out = append(out, legacy.TextFromString("<SPAN UNSELECTABLE=\"on\">")...)
		out = append(out, title...)
		out = append(out, legacy.TextFromString("</SPAN>&nbsp;")...)
	}
	return append(out, legacy.TextFromString("</TD>")...), nil
}

// Original WriteToolbarDropDownHtml RVA41872 enumerates the live native list.
// Its finally runs on Current/cast/getter failures too; a Dispose failure replaces
// the pending failure, rather than being joined or suppressed.
func RenderLinkDesktopFreeTextBoxToolbarDropdown(p LinkDesktopFreeTextBoxToolbarItemSteps, item any) (result legacy.Text, resultErr error) {
	if p.ItemBoolProperty == nil {
		return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarItem.Visible")
	}
	visible, err := p.ItemBoolProperty(item, "Visible")
	if err != nil {
		return nil, err
	}
	if !visible {
		return legacy.Text{}, nil
	}
	if p.ItemUnitProperty == nil {
		return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarItem.Width")
	}
	width, err := p.ItemUnitProperty(item, "Width")
	if err != nil {
		return nil, err
	}
	widthStyle := legacy.Text{}
	if width.Value > 0 {
		width, err = p.ItemUnitProperty(item, "Width")
		if err != nil {
			return nil, err
		}
		if p.UnitToString == nil {
			return nil, linkDesktopFreeTextBoxToolbarItemPending("Unit.ToString")
		}
		value, err := p.UnitToString(width)
		if err != nil {
			return nil, err
		}
		widthStyle = append(legacy.TextFromString("width: "), value...)
		widthStyle = append(widthStyle, legacy.TextFromString(";")...)
	}
	out, err := linkDesktopFreeTextBoxToolbarItemProgram(p, item, linkDesktopFreeTextBoxToolbarDropdownOpen, map[string]legacy.Text{"widthStyle": widthStyle}, nil)
	if err != nil {
		return nil, err
	}
	if p.DropdownItems == nil {
		return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarDropDownList.Items field")
	}
	items, err := p.DropdownItems(item)
	if err != nil {
		return nil, err
	}
	if p.GetEnumerator == nil {
		return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarDropDownListItems.GetEnumerator")
	}
	enumerator, err := p.GetEnumerator(items)
	if err != nil {
		return nil, err
	}
	disposed := false
	dispose := func() error {
		if p.DisposeIfImplemented == nil {
			return linkDesktopFreeTextBoxToolbarItemPending("IEnumerator isinst IDisposable / Dispose")
		}
		return p.DisposeIfImplemented(enumerator)
	}
	defer func() {
		if disposed {
			return
		}
		disposeErr := dispose()
		if disposeErr != nil {
			result, resultErr = nil, disposeErr
		}
	}()
	for {
		if p.MoveNext == nil {
			return nil, linkDesktopFreeTextBoxToolbarItemPending("IEnumerator.MoveNext")
		}
		more, err := p.MoveNext(enumerator)
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
		if p.Current == nil {
			return nil, linkDesktopFreeTextBoxToolbarItemPending("IEnumerator.Current")
		}
		current, err := p.Current(enumerator)
		if err != nil {
			return nil, err
		}
		if p.CastToolbarListItem == nil {
			return nil, linkDesktopFreeTextBoxToolbarItemPending("castclass ToolbarListItem")
		}
		current, err = p.CastToolbarListItem(current)
		if err != nil {
			return nil, err
		}
		if p.ItemTextProperty == nil {
			return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarListItem.Value")
		}
		value, err := p.ItemTextProperty(current, "Value")
		if err != nil {
			return nil, err
		}
		if p.StringReplace == nil {
			return nil, linkDesktopFreeTextBoxToolbarItemPending("String.Replace")
		}
		value, err = p.StringReplace(value, legacy.TextFromString("\""), legacy.TextFromString("'"))
		if err != nil {
			return nil, err
		}
		out = append(out, legacy.TextFromString("\t\t\t\t<OPTION VALUE=\"")...)
		out = append(out, value...)
		out = append(out, legacy.TextFromString("\"")...)
		if p.ItemBackColorIsEmpty == nil {
			return nil, linkDesktopFreeTextBoxToolbarItemPending("ToolbarListItem.BackColor != Color.Empty")
		}
		empty, err := p.ItemBackColorIsEmpty(current)
		if err != nil {
			return nil, err
		}
		if !empty {
			if p.ItemBackColorToHTML == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending("fresh ToolbarListItem.BackColor / ColorTranslator.ToHtml")
			}
			color, err := p.ItemBackColorToHTML(current)
			if err != nil {
				return nil, err
			}
			out = append(out, legacy.TextFromString(" style=\"background-color: ")...)
			out = append(out, color...)
			out = append(out, legacy.TextFromString(";")...)
			if p.ItemBackColorBrightness == nil {
				return nil, linkDesktopFreeTextBoxToolbarItemPending("fresh ToolbarListItem.BackColor / GetBrightness")
			}
			brightness, err := p.ItemBackColorBrightness(current)
			if err != nil {
				return nil, err
			}
			if float64(brightness) < 0.4 {
				out = append(out, legacy.TextFromString("color: #FFFFFF;")...)
			}
			out = append(out, legacy.TextFromString("\"")...)
		}
		name, err := p.ItemTextProperty(current, "Name")
		if err != nil {
			return nil, err
		}
		out = append(out, legacy.TextFromString(">")...)
		out = append(out, name...)
		out = append(out, legacy.TextFromString("</OPTION>\n")...)
	}
	// The native finally completes before the closing SELECT is appended.
	disposed = true
	if err := dispose(); err != nil {
		return nil, err
	}
	return append(out, legacy.TextFromString("\t\t\t\t</SELECT>\n\t\t\t</TD>")...), nil
}

func RenderLinkDesktopFreeTextBoxToolbarSeparator(p LinkDesktopFreeTextBoxToolbarItemSteps) (legacy.Text, error) {
	return linkDesktopFreeTextBoxToolbarItemProgram(p, nil, linkDesktopFreeTextBoxToolbarSeparator, nil, nil)
}

// Original WriteToolbarButtonHtml IL 187..341.
var linkDesktopFreeTextBoxToolbarInputButton = []linkDesktopFreeTextBoxToolbarItemPart{
	{literal: "\r\n\t\t\t<TD><INPUT TYPE=\"button\" onClick=\""},
	{item: "Function"},
	{literal: "("},
	{control: "ID"},
	{literal: "_editor, "},
	{control: "ID"},
	{literal: "_HtmlMode);\" SRC=\""},
	{control: "ButtonPath"},
	{item: "Name", lower: true},
	{literal: "."},
	{control: "ButtonFileExtention"},
	{literal: "\" VALUE=\""},
	{item: "Title"},
	{literal: "\" ></TD>"},
}

// Original WriteToolbarButtonHtml IL 352..748.
var linkDesktopFreeTextBoxToolbarImageButtonOpen = []linkDesktopFreeTextBoxToolbarItemPart{
	{literal: "\r\n\t\t\t<TD NOWRAP class=\""},
	{control: "ID"},
	{literal: "_ButtonNormal\" onClick=\""},
	{item: "Function"},
	{literal: "("},
	{control: "ID"},
	{literal: "_editor, "},
	{control: "ID"},
	{literal: "_HtmlMode);\"\r\n\t\t\tonMouseOver=\"FTB_ButtonOver(this,'"},
	{control: "ID"},
	{literal: "',"},
	{boolean: "ButtonOverImage"},
	{literal: ","},
	{boolean: "ButtonDownImage"},
	{literal: ");\" \r\n\t\t\tonMouseOut=\"FTB_ButtonOut(this,'"},
	{control: "ID"},
	{literal: "',"},
	{boolean: "ButtonOverImage"},
	{literal: ","},
	{boolean: "ButtonDownImage"},
	{literal: ");\" \r\n\t\t\tonMouseDown=\"FTB_ButtonDown(this,'"},
	{control: "ID"},
	{literal: "',"},
	{boolean: "ButtonOverImage"},
	{literal: ","},
	{boolean: "ButtonDownImage"},
	{literal: ");\" \r\n\t\t\tonMouseUp=\"FTB_ButtonUp(this,'"},
	{control: "ID"},
	{literal: "',"},
	{boolean: "ButtonOverImage"},
	{literal: ","},
	{boolean: "ButtonDownImage"},
	{literal: ");\">"},
}

// Original WriteToolbarButtonHtml IL 754..899.
var linkDesktopFreeTextBoxToolbarImageButtonImage = []linkDesktopFreeTextBoxToolbarItemPart{
	{literal: "<IMG UNSELECTABLE=\"on\"  SRC=\""},
	{control: "ButtonPath"},
	{item: "Name", lower: true},
	{literal: "."},
	{control: "ButtonFileExtention"},
	{literal: "\" ALT=\""},
	{item: "Title"},
	{literal: "\" WIDTH="},
	{cachedUnit: "width"},
	{literal: " HEIGHT="},
	{cachedUnit: "height"},
	{literal: " align=absmiddle>"},
}

// Original WriteToolbarDropDownHtml IL 78..233.
var linkDesktopFreeTextBoxToolbarDropdownOpen = []linkDesktopFreeTextBoxToolbarItemPart{
	{literal: "\r\n\t\t\t<TD class=\"FTB_None\" STYLE=\"padding-left:4px;"},
	{cachedText: "widthStyle"},
	{literal: "\" unselectable=\"on\">\r\n\t\t\t\t<SELECT NAME=\""},
	{control: "ID"},
	{literal: "_"},
	{item: "Name"},
	{literal: "\" onChange=\""},
	{item: "Function"},
	{literal: "("},
	{control: "ID"},
	{literal: "_editor,"},
	{control: "ID"},
	{literal: "_HtmlMode,this[this.selectedIndex].innerText,this[this.selectedIndex].value);this.selectedIndex=0;\" CLASS=\"FTB_Select\">\r\n\t\t\t\t<OPTION VALUE=\"\">"},
	{item: "Title"},
	{literal: "</OPTION>\r\n"},
}

// Original WriteToolbarSeparatorHtml IL 0..67.
var linkDesktopFreeTextBoxToolbarSeparator = []linkDesktopFreeTextBoxToolbarItemPart{
	{literal: "\r\n\t\t\t<TD class=\""},
	{control: "ID"},
	{literal: "_None\"><IMG UNSELECTABLE=\"on\" SRC=\""},
	{control: "ButtonPath"},
	{literal: "separator."},
	{control: "ButtonFileExtention"},
	{literal: "\" WIDTH=5 HEIGHT=20></TD>"},
}
