package render

import (
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type LinkDesktopFreeTextBoxMshtmlSteps struct {
	// Style color getters must preserve the fresh original style receiver and
	// ColorTranslator.ToHtml calls; InitialButtonStyleBackColor is read and popped.
	InitialButtonStyleBackColor                                        func() error
	TextProperty                                                       func(name string) (legacy.Text, error)
	BoolProperty                                                       func(name string) (bool, error)
	IntProperty                                                        func(name string) (int32, error)
	UnitProperty                                                       func(name string) (LinkDesktopFreeTextBoxUnit, error)
	UnitToString                                                       func(LinkDesktopFreeTextBoxUnit) (legacy.Text, error)
	EnumToString                                                       func(name string, value int32) (legacy.Text, error)
	SetButtonPath                                                      func() error
	WriteToolbarHTML, WriteChangeToDesignModeJavaScript, WriteHTMLMode func() (legacy.Text, error)
	Page                                                               func() (any, error)
	RegisterStartup                                                    func(page any, key, script legacy.Text) error
}

type linkDesktopFreeTextBoxMshtmlPart struct {
	literal, field, boolean, integer, unit        string
	falseLiteral, trueLiteral                     string
	quoteOnly, zeroBoolean, enumText, booleanText bool
}

// Mirrors the original WriteMshtmlEditor; the startup script is registered at
// this render stage, not in OnPreRender or inline in the returned editor markup.
// Toolbar/style/helper adapters retain complete original objects and semantics.
func RenderLinkDesktopFreeTextBoxMshtml(p LinkDesktopFreeTextBoxMshtmlSteps) (legacy.Text, error) {
	pending := func(stage string) error {
		return fmt.Errorf("%w: FreeTextBox MSHTML %s", ErrLinkDesktopAddUserRenderPending, stage)
	}
	text := func(name string) (legacy.Text, error) {
		if p.TextProperty == nil {
			return nil, pending(name)
		}
		value, err := p.TextProperty(name)
		if value == nil {
			return nil, err
		}
		return append(legacy.Text{}, value...), err
	}
	boolean := func(name string) (bool, error) {
		if p.BoolProperty == nil {
			return false, pending(name)
		}
		return p.BoolProperty(name)
	}
	integer := func(name string) (int32, error) {
		if p.IntProperty == nil {
			return 0, pending(name)
		}
		return p.IntProperty(name)
	}
	nonempty := func(value legacy.Text) bool { return value == nil || len(value) != 0 }
	css := func() (bool, error) {
		value, err := text("HtmlModeCss")
		if err != nil || nonempty(value) {
			return nonempty(value), err
		}
		value, err = text("DesignModeCss")
		return nonempty(value), err
	}
	mono := func() (bool, error) {
		use, err := boolean("HtmlModeDefaultsToMonoSpaceFont")
		if err != nil || !use {
			return false, err
		}
		value, err := text("HtmlModeCss")
		return value != nil && len(value) == 0, err
	}
	program := func(parts []linkDesktopFreeTextBoxMshtmlPart) (legacy.Text, error) {
		out := legacy.Text{}
		for _, part := range parts {
			value := legacy.Text{}
			var err error
			switch {
			case part.field != "":
				value, err = text(part.field)
				if err == nil && part.quoteOnly {
					if value == nil {
						return nil, pending("ViewStateText must be the original nonnull getter result")
					}
					value = value.Replace("\"", "&quot;")
				}
			case part.boolean != "":
				flag, e := boolean(part.boolean)
				if e != nil {
					return nil, e
				}
				if part.booleanText {
					value = legacy.TextFromString(strconv.FormatBool(flag))
				} else if flag {
					value = legacy.TextFromString(part.trueLiteral)
				} else {
					value = legacy.TextFromString(part.falseLiteral)
				}
			case part.integer != "":
				number, e := integer(part.integer)
				if e != nil {
					return nil, e
				}
				if part.zeroBoolean {
					value = legacy.TextFromString(strconv.FormatBool(number == 0))
				} else {
					if p.EnumToString == nil {
						return nil, pending("Enum.ToString")
					}
					value, err = p.EnumToString(part.integer, number)
				}
			case part.unit != "":
				if p.UnitProperty == nil || p.UnitToString == nil {
					return nil, pending("Unit.ToString")
				}
				unit, e := p.UnitProperty(part.unit)
				if e != nil {
					return nil, e
				}
				value, err = p.UnitToString(unit)
			default:
				value = legacy.TextFromString(part.literal)
			}
			if err != nil {
				return nil, err
			}
			out = append(out, value...)
		}
		return out, nil
	}
	if p.InitialButtonStyleBackColor == nil {
		return nil, pending("ButtonStyle.BackColor")
	}
	if err := p.InitialButtonStyleBackColor(); err != nil {
		return nil, err
	}
	path, err := text("ButtonPath")
	if err != nil {
		return nil, err
	}
	if path != nil && slices.Equal(path, legacy.Text{}) {
		if p.SetButtonPath == nil {
			return nil, pending("SetButtonPath")
		}
		if err := p.SetButtonPath(); err != nil {
			return nil, err
		}
	}
	out := legacy.Text{}
	appendProgram := func(target *legacy.Text, parts []linkDesktopFreeTextBoxMshtmlPart) error {
		value, err := program(parts)
		if err == nil {
			*target = append(*target, value...)
		}
		return err
	}
	for _, parts := range [][]linkDesktopFreeTextBoxMshtmlPart{linkDesktopFreeTextBoxMshtmlHidden, linkDesktopFreeTextBoxMshtmlTemporaryFrame, linkDesktopFreeTextBoxMshtmlHeader, linkDesktopFreeTextBoxMshtmlToolbarOpen} {
		if err := appendProgram(&out, parts); err != nil {
			return nil, err
		}
	}
	if p.WriteToolbarHTML == nil {
		return nil, pending("WriteToolbarHtml")
	}
	toolbar, err := p.WriteToolbarHTML()
	if err != nil {
		return nil, err
	}
	out = append(out, toolbar...)
	out = append(out, legacy.TextFromString("\r\n\t</TD></TR></TABLE>")...)
	if err := appendProgram(&out, linkDesktopFreeTextBoxMshtmlEditorFrame); err != nil {
		return nil, err
	}
	script, err := program(linkDesktopFreeTextBoxMshtmlInitialize)
	if err != nil {
		return nil, err
	}
	hasCSS, err := css()
	if err != nil {
		return nil, err
	}
	if hasCSS {
		if err := appendProgram(&script, linkDesktopFreeTextBoxMshtmlCSS); err != nil {
			return nil, err
		}
	}
	if err := appendProgram(&script, linkDesktopFreeTextBoxMshtmlEditable); err != nil {
		return nil, err
	}
	scrollbar, err := integer("ScrollbarMode")
	if err != nil {
		return nil, err
	}
	if scrollbar == 1 {
		if err := appendProgram(&script, linkDesktopFreeTextBoxMshtmlScrollbar); err != nil {
			return nil, err
		}
	}
	script = append(script, legacy.TextFromString("\r\n\tbs.border='0';\r\n}\r\nfunction ")...)
	id, err := text("ID")
	if err != nil {
		return nil, err
	}
	script = append(script, id...)
	script = append(script, legacy.TextFromString("_ChangeMode(editor,tempframe,toolbarname,goToHtmlMode,autohide) {\r\n\tvar toolbar = document.getElementById(toolbarname);\r\n\tvar sTmp;\r\n\tif (goToHtmlMode) {\r\n\t\tsTmp=editor.document.body.innerHTML;\t\t\t\t\r\n")...)
	hasCSS, err = css()
	if err != nil {
		return nil, err
	}
	if hasCSS {
		script = append(script, legacy.TextFromString("\r\n\t\teditor.document.styleSheets[0].disabled = true;\r\n\t\teditor.document.styleSheets[1].disabled = false;")...)
	}
	useMono, err := mono()
	if err != nil {
		return nil, err
	}
	if useMono {
		script = append(script, legacy.TextFromString("\r\n\t\teditor.document.body.style.fontFamily = 'Courier New, Courier New';\r\n\t\teditor.document.body.style.fontSize = '10pt';")...)
	}
	script = append(script, legacy.TextFromString("\r\n\t\tif (toolbar != null && autohide) {\r\n\t\t\ttoolbar.style.display = 'none';\r\n\t\t}\r\n\t\teditor.document.body.innerText=sTmp;\r\n\t\treturn true;\r\n\t} else {\r\n\t\t// go to Design Mode\r\n\t\tsTmp=editor.document.body.innerText;")...)
	alert, err := boolean("AlertClientToChangesInDesignMode")
	if err != nil {
		return nil, err
	}
	if alert {
		script = append(script, legacy.TextFromString("\r\n\t\ttempframe.document.body.innerHTML=sTmp;\r\n\t\t\t\t\r\n\t\tif(tempframe.document.body.innerHTML != sTmp) {\r\n\t\t\tif (confirm(\"\u5982\u679c\u5207\u6362\u5230\u8bbe\u8ba1\u89c6\u56fe\uff0c\u60a8\u5f53\u524d\u7684 HTML \u5185\u5bb9\u53ef\u80fd\u4f1a\u88ab\u6539\u53d8\u6216\u88ab\u81ea\u52a8\u6dfb\u52a0\u4e00\u4e9b\u989d\u5916\u7684 HTML \u4ee3\u7801\u3002\u60a8\u786e\u5b9a\u8981\u5207\u6362\u5230\u8bbe\u8ba1\u89c6\u56fe\u5417\uff1f\")) {\r\n")...)
		if p.WriteChangeToDesignModeJavaScript == nil {
			return nil, pending("WriteChangeToDesignModeJavaScript")
		}
		change, err := p.WriteChangeToDesignModeJavaScript()
		if err != nil {
			return nil, err
		}
		script = append(script, change...)
		script = append(script, legacy.TextFromString("\r\n\t\t\t} else {\r\n\t\t\t\treturn false;\r\n\t\t\t}\r\n\t\t} else {\r\n")...)
		change, err = p.WriteChangeToDesignModeJavaScript()
		if err != nil {
			return nil, err
		}
		script = append(script, change...)
		script = append(script, legacy.TextFromString("\r\n\t\t}\r\n")...)
	} else {
		useMono, err := mono()
		if err != nil {
			return nil, err
		}
		if useMono {
			script = append(script, legacy.TextFromString("\r\n\t\teditor.document.body.style.fontFamily = '';\r\n\t\teditor.document.body.style.fontSize = '';")...)
		}
		hasCSS, err := css()
		if err != nil {
			return nil, err
		}
		if hasCSS {
			script = append(script, legacy.TextFromString("\r\n\t\teditor.document.styleSheets[0].disabled = false;\r\n\t\teditor.document.styleSheets[1].disabled = true;")...)
		}
		script = append(script, legacy.TextFromString("\r\n\t\tif (toolbar != null && autohide) {\r\n\t\t\ttoolbar.style.display = 'inline';\r\n\t\t}\r\n\t\teditor.document.body.innerHTML=sTmp;\t\t\t\t\r\n\t\t")...)
		id, err := text("ID")
		if err != nil {
			return nil, err
		}
		script = append(script, id...)
		script = append(script, legacy.TextFromString("_ApplyEditorStyles(editor);\r\n\t\teditor.focus(); \r\n\t\treturn true;")...)
	}
	script = append(script, legacy.TextFromString("\r\n\t}\r\n}")...)
	if err := appendProgram(&script, linkDesktopFreeTextBoxMshtmlStartup); err != nil {
		return nil, err
	}
	mode, err := integer("StartMode")
	if err != nil {
		return nil, err
	}
	if mode == 0 {
		if err := appendProgram(&script, linkDesktopFreeTextBoxMshtmlHTMLStartup); err != nil {
			return nil, err
		}
	}
	if err := appendProgram(&script, linkDesktopFreeTextBoxMshtmlStartupTail); err != nil {
		return nil, err
	}
	if p.Page == nil {
		return nil, pending("Control.Page")
	}
	page, err := p.Page()
	if err != nil {
		return nil, err
	}
	id, err = text("ID")
	if err != nil {
		return nil, err
	}
	key := append(id, legacy.TextFromString("_StartUpScript")...)
	if p.RegisterStartup == nil {
		return nil, pending("Page.RegisterStartupScript")
	}
	if err := p.RegisterStartup(page, key, script); err != nil {
		return nil, err
	}
	out = append(out, legacy.TextFromString("\r\n\t</TD></TR>")...)
	html, err := boolean("AllowHtmlMode")
	if err != nil {
		return nil, err
	}
	if html {
		if p.WriteHTMLMode == nil {
			return nil, pending("WriteHtmlMode")
		}
		value, err := p.WriteHTMLMode()
		if err != nil {
			return nil, err
		}
		out = append(out, value...)
	}
	out = append(out, legacy.TextFromString("\t\r\n\t</TABLE>")...)
	return out, nil
}

type LinkDesktopFreeTextBoxToolbarSteps struct {
	// These are full native-list/item adapters, not materialized row snapshots.
	List                       func() (any, error)
	ListCount                  func(any) (int32, error)
	ListAt                     func(any, int32) (any, error)
	Name                       func(any) (legacy.Text, error)
	Items                      func(any) (any, error)
	ItemCount                  func(any) (int32, error)
	ItemAt                     func(any, int32) (any, error)
	ExactItemType              func(any) (string, error)
	TextProperty               func(string) (legacy.Text, error)
	ToolbarBackColorIsEmpty    func() (bool, error)
	WriteButton, WriteDropdown func(any) (legacy.Text, error)
	WriteSeparator             func() (legacy.Text, error)
}

// Original WriteToolbarHtml RVA40252: each list/items Count is fresh. Exact type
// equality deliberately ignores subclasses; unknown types are not rendered.
func RenderLinkDesktopFreeTextBoxToolbar(p LinkDesktopFreeTextBoxToolbarSteps) (legacy.Text, error) {
	pending := func(name string) error {
		return fmt.Errorf("%w: FreeTextBox toolbar %s", ErrLinkDesktopAddUserRenderPending, name)
	}
	get := func(name string) (legacy.Text, error) {
		if p.TextProperty == nil {
			return nil, pending(name)
		}
		return p.TextProperty(name)
	}
	out := legacy.Text{}
	appendLiteral := func(s string) { out = append(out, legacy.TextFromString(s)...) }
	appendProperty := func(name string) error {
		value, err := get(name)
		if err == nil {
			out = append(out, value...)
		}
		return err
	}
	for index := int32(0); ; index++ {
		if p.List == nil {
			return nil, pending("Toolbars field")
		}
		list, err := p.List()
		if err != nil {
			return nil, err
		}
		if p.ListCount == nil {
			return nil, pending("ToolbarList.Count")
		}
		count, err := p.ListCount(list)
		if err != nil {
			return nil, err
		}
		if index >= count {
			break
		}
		list, err = p.List()
		if err != nil {
			return nil, err
		}
		if p.ListAt == nil {
			return nil, pending("ToolbarList.Item")
		}
		toolbar, err := p.ListAt(list, index)
		if err != nil {
			return nil, err
		}
		appendLiteral("\r\n\t<DIV ID=\"")
		if err := appendProperty("ID"); err != nil {
			return nil, err
		}
		appendLiteral("_Toolbar_")
		if p.Name == nil {
			return nil, pending("Toolbar.Name")
		}
		name, err := p.Name(toolbar)
		if err != nil {
			return nil, err
		}
		out = append(out, name...)
		appendLiteral("\" CLASS=\"")
		if err := appendProperty("ID"); err != nil {
			return nil, err
		}
		appendLiteral("_Toolbar\">\r\n\t\t<TABLE border=0 cellpadding=0 cellspacing=0><TR>\r\n\t\t<TD><img src=\"")
		if err := appendProperty("ButtonPath"); err != nil {
			return nil, err
		}
		appendLiteral("toolbar.start.")
		if err := appendProperty("ButtonFileExtention"); err != nil {
			return nil, err
		}
		appendLiteral("\" border=0 unselectable=\"on\"></TD>\r\n\t\t<TD>\r\n\t\t<table border=0 cellpadding=0 cellspacing=0 ")
		if p.ToolbarBackColorIsEmpty == nil {
			return nil, pending("ToolbarBackColor != Color.Empty")
		}
		empty, err := p.ToolbarBackColorIsEmpty()
		if err != nil {
			return nil, err
		}
		if !empty {
			appendLiteral("BGCOLOR=\"")
			if err := appendProperty("ToolbarBackColorHtml"); err != nil {
				return nil, err
			}
			appendLiteral("\"")
		}
		appendLiteral("><TR>")
		for itemIndex := int32(0); ; itemIndex++ {
			if p.Items == nil {
				return nil, pending("Toolbar.Items")
			}
			items, err := p.Items(toolbar)
			if err != nil {
				return nil, err
			}
			if p.ItemCount == nil {
				return nil, pending("ToolbarItemsList.Count")
			}
			count, err := p.ItemCount(items)
			if err != nil {
				return nil, err
			}
			if itemIndex >= count {
				break
			}
			items, err = p.Items(toolbar)
			if err != nil {
				return nil, err
			}
			if p.ItemAt == nil {
				return nil, pending("ToolbarItemsList.Item")
			}
			item, err := p.ItemAt(items, itemIndex)
			if err != nil {
				return nil, err
			}
			if p.ExactItemType == nil {
				return nil, pending("item.GetType")
			}
			kind, err := p.ExactItemType(item)
			if err != nil {
				return nil, err
			}
			var value legacy.Text
			if kind == "FreeTextBoxControls.ToolbarButton" {
				if p.WriteButton == nil {
					return nil, pending("WriteToolbarButtonHtml")
				}
				value, err = p.WriteButton(item)
			} else {
				kind, err = p.ExactItemType(item)
				if err != nil {
					return nil, err
				}
				if kind == "FreeTextBoxControls.ToolbarDropDownList" {
					if p.WriteDropdown == nil {
						return nil, pending("WriteToolbarDropDownHtml")
					}
					value, err = p.WriteDropdown(item)
				} else {
					kind, err = p.ExactItemType(item)
					if err != nil {
						return nil, err
					}
					if kind == "FreeTextBoxControls.ToolbarSeparator" {
						if p.WriteSeparator == nil {
							return nil, pending("WriteToolbarSeparatorHtml")
						}
						value, err = p.WriteSeparator()
					}
				}
			}
			if err != nil {
				return nil, err
			}
			out = append(out, value...)
		}
		appendLiteral("\r\n\t\t</tr></table>\r\n\t\t</TD>\r\n\t\t<TD><img src=\"")
		if err := appendProperty("ButtonPath"); err != nil {
			return nil, err
		}
		appendLiteral("toolbar.end.")
		if err := appendProperty("ButtonFileExtention"); err != nil {
			return nil, err
		}
		appendLiteral("\" border=0 unselectable=\"on\"></TD>\r\n\t\t</TR></TABLE>\r\n\t</DIV>")
	}
	return out, nil
}

// Mirrors WriteChangeToDesignModeJavaScript RVA40740, including its shorter
// mono-space restoration (fontFamily only) and independent fresh CSS reads.
func RenderLinkDesktopFreeTextBoxChangeToDesign(p LinkDesktopFreeTextBoxMshtmlSteps) (legacy.Text, error) {
	pending := func(name string) error {
		return fmt.Errorf("%w: FreeTextBox change-to-design %s", ErrLinkDesktopAddUserRenderPending, name)
	}
	get := func(name string) (legacy.Text, error) {
		if p.TextProperty == nil {
			return nil, pending(name)
		}
		return p.TextProperty(name)
	}
	if p.BoolProperty == nil {
		return nil, pending("HtmlModeDefaultsToMonoSpaceFont")
	}
	mono, err := p.BoolProperty("HtmlModeDefaultsToMonoSpaceFont")
	if err != nil {
		return nil, err
	}
	out := legacy.Text{}
	if mono {
		css, err := get("HtmlModeCss")
		if err != nil {
			return nil, err
		}
		if css != nil && len(css) == 0 {
			out = append(out, legacy.TextFromString("\r\n\t\t\t\t\teditor.document.body.style.fontFamily = '';")...)
		}
	}
	css, err := get("HtmlModeCss")
	if err != nil {
		return nil, err
	}
	stylesheet := css == nil || len(css) != 0
	if !stylesheet {
		css, err = get("DesignModeCss")
		if err != nil {
			return nil, err
		}
		stylesheet = css == nil || len(css) != 0
	}
	if stylesheet {
		out = append(out, legacy.TextFromString("\r\n\t\t\t\t\teditor.document.styleSheets[0].disabled = false;\r\n\t\t\t\t\teditor.document.styleSheets[1].disabled = true;")...)
	}
	out = append(out, legacy.TextFromString("\r\n\t\t\t\t\tif (toolbar != null && autohide) {\r\n\t\t\t\t\t\ttoolbar.style.display = 'inline';\r\n\t\t\t\t\t}\r\n\t\t\t\t\teditor.document.body.innerHTML=sTmp;\r\n\t\t\t\t\t")...)
	id, err := get("ID")
	if err != nil {
		return nil, err
	}
	out = append(out, id...)
	return append(out, legacy.TextFromString("_ApplyEditorStyles(editor);\r\n\t\t\t\t\teditor.focus(); \r\n\t\t\t\t\treturn true;")...), nil
}

// Mirrors the original Tab/Checkbox HtmlMode switch, not the browser's DOM
// interpretation. Original malformed tags/attributes and raw IDs stay intact.
func RenderLinkDesktopFreeTextBoxHTMLMode(p LinkDesktopFreeTextBoxMshtmlSteps) (legacy.Text, error) {
	pending := func(name string) error {
		return fmt.Errorf("%w: FreeTextBox HTML-mode %s", ErrLinkDesktopAddUserRenderPending, name)
	}
	get := func(name string) (legacy.Text, error) {
		if p.TextProperty == nil {
			return nil, pending(name)
		}
		value, err := p.TextProperty(name)
		if value == nil {
			return nil, err
		}
		return append(legacy.Text{}, value...), err
	}
	number := func(name string) (int32, error) {
		if p.IntProperty == nil {
			return 0, pending(name)
		}
		return p.IntProperty(name)
	}
	mode, err := number("HtmlMode")
	if err != nil {
		return nil, err
	}
	out := legacy.TextFromString("\r\n\t<TR><TD>")
	classes := map[string]legacy.Text{}
	assign := func(name, suffix string) error {
		id, err := get("ID")
		if err != nil {
			return err
		}
		classes[name] = append(id, legacy.TextFromString(suffix)...)
		return nil
	}
	if mode == 0 {
		for _, item := range []struct{ name, suffix string }{{"__DesignTab", "_TabOn"}, {"__HtmlTab", "_TabOffRight"}, {"__StartTab", "_StartTabOn"}} {
			if err := assign(item.name, item.suffix); err != nil {
				return nil, err
			}
		}
		start, err := number("StartMode")
		if err != nil {
			return nil, err
		}
		if start == 0 {
			for _, item := range []struct{ name, suffix string }{{"__StartTab", "_StartTabOff"}, {"__DesignTab", "_TabOffLeft"}, {"__HtmlTab", "_TabOn"}} {
				if err := assign(item.name, item.suffix); err != nil {
					return nil, err
				}
			}
		}
	}
	write := func(parts []linkDesktopFreeTextBoxMshtmlPart) error {
		for _, part := range parts {
			var value legacy.Text
			var err error
			switch {
			case part.boolean != "":
				if p.BoolProperty == nil {
					return pending(part.boolean)
				}
				flag, err := p.BoolProperty(part.boolean)
				if err != nil {
					return err
				}
				value = legacy.TextFromString(strconv.FormatBool(flag))
			case part.field == "__Checked":
				start, err := number("StartMode")
				if err != nil {
					return err
				}
				if start == 0 {
					value = legacy.TextFromString("checked=true")
				}
			case part.field != "":
				var cached bool
				value, cached = classes[part.field]
				if !cached {
					value, err = get(part.field)
				}
			default:
				value = legacy.TextFromString(part.literal)
			}
			if err != nil {
				return err
			}
			out = append(out, value...)
		}
		return nil
	}
	if mode == 0 {
		if err := write(linkDesktopFreeTextBoxHtmlModeTabs); err != nil {
			return nil, err
		}
		if p.BoolProperty == nil {
			return nil, pending("ShowStatusArea")
		}
		status, err := p.BoolProperty("ShowStatusArea")
		if err != nil {
			return nil, err
		}
		if status {
			out = append(out, legacy.TextFromString("\r\n\t\t<DIV ALIGN=right CLASS=\"FTB_StatusBar\" ID=\"")...)
			id, err := get("ID")
			if err != nil {
				return nil, err
			}
			out = append(out, id...)
			out = append(out, legacy.TextFromString("_Status\"></DIV>")...)
		}
		out = append(out, legacy.TextFromString("\r\n\t\t\t</TD>\r\n\t\t</TR>\r\n\t</TABLE>\r\n\t")...)
	} else if mode == 1 {
		if err := write(linkDesktopFreeTextBoxHtmlModeCheckbox); err != nil {
			return nil, err
		}
	}
	return append(out, legacy.TextFromString("\r\n\t</TD></TR>")...), nil
}

// Original WriteHtmlMode RVA42516, IL 162..772.
var linkDesktopFreeTextBoxHtmlModeTabs = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n\t<TABLE CELLPADDING=0 CELLSPACING=0 BORDER=0 STYLE=\"border-collapse:collapse;\">\r\n\t\t<TR ID=\"mainrow\">\r\n\t\t\t<TD CLASS=\""},
	{field: "__StartTab"},
	{literal: "\">\r\n\t\t\t\t&nbsp;\r\n\t\t\t</TD>\r\n\t\t\t<TD CLASS=\""},
	{field: "__DesignTab"},
	{literal: "\" ID=\""},
	{field: "ID"},
	{literal: "_DesignModeTab\" onClick=\"if ("},
	{field: "ID"},
	{literal: "_HtmlMode) { if ("},
	{field: "ID"},
	{literal: "_ChangeMode("},
	{field: "ID"},
	{literal: "_editor,"},
	{field: "ID"},
	{literal: "_TempFrame,'"},
	{field: "ID"},
	{literal: "_Toolbar',false,"},
	{boolean: "AutoHideToolbar", booleanText: true},
	{literal: ")) { FTB_SetActiveTab(this,'"},
	{field: "ID"},
	{literal: "');"},
	{field: "ID"},
	{literal: "_HtmlMode = !"},
	{field: "ID"},
	{literal: "_HtmlMode;}}\" onMouseOver=\"FTB_TabOver();\" onMouseOut=\"FTB_TabOut();\" nowrap=\"true\">\r\n\t\t\t\t<IMG unselectable=\"on\" SRC=\""},
	{field: "ButtonPath"},
	{literal: "mode.design."},
	{field: "ButtonFileExtention"},
	{literal: "\" ALIGN=\"absmiddle\" width=21 height=20>&nbsp;\u8bbe\u8ba1\r\n\t\t\t</TD>\r\n\t\t\t<TD CLASS=\""},
	{field: "__HtmlTab"},
	{literal: "\" ID=\""},
	{field: "ID"},
	{literal: "_HtmlModeTab\" onClick=\"if (!"},
	{field: "ID"},
	{literal: "_HtmlMode) { if ("},
	{field: "ID"},
	{literal: "_ChangeMode("},
	{field: "ID"},
	{literal: "_editor,"},
	{field: "ID"},
	{literal: "_TempFrame,'"},
	{field: "ID"},
	{literal: "_Toolbar',true,"},
	{boolean: "AutoHideToolbar", booleanText: true},
	{literal: ")) { FTB_SetActiveTab(this,'"},
	{field: "ID"},
	{literal: "'); "},
	{field: "ID"},
	{literal: "_HtmlMode = !"},
	{field: "ID"},
	{literal: "_HtmlMode;}}\" unselectable=\"on\" onMouseOver=\"FTB_TabOver();\" onMouseOut=\"FTB_TabOut();\" nowrap=\"true\">\r\n\t\t\t\t<IMG unselectable=\"on\" SRC=\""},
	{field: "ButtonPath"},
	{literal: "mode.html."},
	{field: "ButtonFileExtention"},
	{literal: "\" ALIGN=\"absmiddle\" width=21 height=20>&nbsp;HTML\r\n\t\t\t</TD>\r\n\t\t\t<TD CLASS=\""},
	{field: "ID"},
	{literal: "_EndTab\" ALIGN=right>"},
}

// Original WriteHtmlMode RVA42516, IL 821..1086.
var linkDesktopFreeTextBoxHtmlModeCheckbox = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n\t<TABLE CELLPADDING=0 CELLSPACING=0 BORDER=0 STYLE=\"border-collapse:collapse;\" WIDTH=\"100%\">\r\n\t\t<TR>\r\n\t\t\t<TD>\r\n\t\t\t\t<label unselectable=on for=\""},
	{field: "ID"},
	{literal: "_HtmlMode_Check\" style=\"font: 8pt MS Sans Serif;\">HTML</label><input id=\""},
	{field: "ID"},
	{literal: "_HtmlMode_Check\" type=\"checkbox\" "},
	{field: "__Checked"},
	{literal: " onclick=\""},
	{field: "ID"},
	{literal: "_ChangeMode("},
	{field: "ID"},
	{literal: "_editor,document.getElementById('"},
	{field: "ID"},
	{literal: "_TempFrame'),'"},
	{field: "ID"},
	{literal: "_Toolbar',this.checked,"},
	{boolean: "AutoHideToolbar", booleanText: true},
	{literal: ");"},
	{field: "ID"},
	{literal: "_HtmlMode = !"},
	{field: "ID"},
	{literal: "_HtmlMode;\"></input></td>\r\n\t\t\t</TD>\r\n\t\t</TR>\r\n\t</TABLE>\r\n\t"},
}

// Original WriteMshtmlEditor RVA38168, IL 42..135.
var linkDesktopFreeTextBoxMshtmlHidden = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "<input type=\"hidden\" name=\""},
	{field: "ID"},
	{literal: "\" id=\""},
	{field: "ID"},
	{literal: "\" value=\""},
	{field: "ViewStateText", quoteOnly: true},
	{literal: "\">"},
}

// Original WriteMshtmlEditor RVA38168, IL 136..228.
var linkDesktopFreeTextBoxMshtmlTemporaryFrame = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "<iframe "},
	{boolean: "EnableSsl", falseLiteral: "", trueLiteral: " SRC=\"./\""},
	{literal: " name=\""},
	{field: "ID"},
	{literal: "\" id=\""},
	{field: "ID"},
	{literal: "_TempFrame\" style=\"display:none;\"></iframe>"},
}

// Original WriteMshtmlEditor RVA38168, IL 229..328.
var linkDesktopFreeTextBoxMshtmlHeader = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "<table style=\"background-color:"},
	{field: "BackColorHtml"},
	{literal: ";width:"},
	{unit: "Width"},
	{literal: ";height:"},
	{unit: "Height"},
	{literal: ";\" BORDER=0><TR><TD>"},
}

// Original WriteMshtmlEditor RVA38168, IL 329..356.
var linkDesktopFreeTextBoxMshtmlToolbarOpen = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n\t<!-- Start Toolbar -->\r\n\t<table id=\""},
	{field: "ID"},
	{literal: "_Toolbar\" border=0 cellpadding=0 cellspacing=0><TR><TD>\r\n\t"},
}

// Original WriteMshtmlEditor RVA38168, IL 382..549.
var linkDesktopFreeTextBoxMshtmlEditorFrame = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n\t</TD></TR><TR><TD HEIGHT=\"100%\">\r\n\t<iframe "},
	{boolean: "EnableSsl", falseLiteral: "", trueLiteral: " SRC=\"./\""},
	{literal: " id=\""},
	{field: "ID"},
	{literal: "_editor\" CLASS=\""},
	{field: "ID"},
	{literal: "_iframe\" name=\""},
	{field: "ID"},
	{literal: "_editor\" onBlur=\"FTB_CopyHtmlToHidden("},
	{field: "ID"},
	{literal: "_editor,document.getElementById('"},
	{field: "ID"},
	{literal: "'),"},
	{field: "ID"},
	{literal: "_HtmlMode);\"></IFRAME>"},
}

// Original WriteMshtmlEditor RVA38168, IL 550..619.
var linkDesktopFreeTextBoxMshtmlInitialize = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n<script language=\"JavaScript\">\r\nfunction "},
	{field: "ID"},
	{literal: "_Initialize(editor,hiddenHtml) {\r\n\t"},
	{boolean: "ReadOnly", falseLiteral: "editor.document.designMode = 'On';", trueLiteral: "editor.document.designMode = 'Off';"},
	{literal: "\t\r\n\teditor.document.open();\r\n\teditor.document.write(hiddenHtml.value);\r\n\teditor.document.close();"},
}

// Original WriteMshtmlEditor RVA38168, IL 658..719.
var linkDesktopFreeTextBoxMshtmlCSS = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n\teditor.document.createStyleSheet('"},
	{field: "DesignModeCss"},
	{literal: "');\r\n\teditor.document.createStyleSheet('"},
	{field: "HtmlModeCss"},
	{literal: "');\r\n\teditor.document.styleSheets[1].disabled = true;"},
}

// Original WriteMshtmlEditor RVA38168, IL 720..812.
var linkDesktopFreeTextBoxMshtmlEditable = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n\t"},
	{boolean: "ReadOnly", falseLiteral: "editor.document.contentEditable = 'True';", trueLiteral: "editor.document.contentEditable = 'False';"},
	{literal: "\t\r\n\t//editor.document.body.style.margin=\"6 px\";\r\n\t//editor.document.body.style.border=\"0\";\t\r\n\t"},
	{field: "ID"},
	{literal: "_ApplyEditorStyles(editor);\r\n}\r\nfunction "},
	{field: "ID"},
	{literal: "_ApplyEditorStyles(editor) {\r\n\tbs = editor.document.body.style;"},
}

// Original WriteMshtmlEditor RVA38168, IL 826..1082.
var linkDesktopFreeTextBoxMshtmlScrollbar = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n\tbs.scrollbar3dLightColor= '"},
	{field: "ScrollbarStyle.ThreeDLightColorHtml"},
	{literal: "';\r\n\tbs.scrollbarArrowColor= '"},
	{field: "ScrollbarStyle.ArrowColorHtml"},
	{literal: "';\r\n\tbs.scrollbarBaseColor= '"},
	{field: "ScrollbarStyle.BaseColorHtml"},
	{literal: "';\r\n\tbs.scrollbarDarkShadowColor= '"},
	{field: "ScrollbarStyle.DarkShadowColorHtml"},
	{literal: "';\r\n\tbs.scrollbarFaceColor= '"},
	{field: "ScrollbarStyle.FaceColorHtml"},
	{literal: "';\r\n\tbs.scrollbarHighlightColor= '"},
	{field: "ScrollbarStyle.HighlightColorHtml"},
	{literal: "';\r\n\tbs.scrollbarShadowColor= '"},
	{field: "ScrollbarStyle.ShadowColorHtml"},
	{literal: "';\r\n\tbs.scrollbarTrackColor= '"},
	{field: "ScrollbarStyle.TrackColorHtml"},
	{literal: "';"},
}

// Original WriteMshtmlEditor RVA38168, IL 1399..1716.
var linkDesktopFreeTextBoxMshtmlStartup = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\nFTB_HelperFilesPath = '"},
	{field: "HelperFilesPath"},
	{literal: "';\r\nFTB_HelperFilesParameters = '"},
	{field: "HelperFilesParameters"},
	{literal: "';\r\n"},
	{field: "ID"},
	{literal: "_OverImage = new Image();\r\n"},
	{field: "ID"},
	{literal: "_OverImage.src = '"},
	{field: "ButtonStyle.OverBackgroundImage"},
	{literal: "';\r\n"},
	{field: "ID"},
	{literal: "_DownImage = new Image();\r\n"},
	{field: "ID"},
	{literal: "_DownImage.src = '"},
	{field: "ButtonStyle.DownBackgroundImage"},
	{literal: "';\r\n"},
	{field: "ID"},
	{literal: "_Initialize("},
	{field: "ID"},
	{literal: "_editor,document.getElementById('"},
	{field: "ID"},
	{literal: "')); \r\n"},
	{field: "ID"},
	{literal: "_HtmlMode = "},
	{integer: "StartMode", zeroBoolean: true},
	{literal: ";\r\n"},
	{field: "ID"},
	{literal: "_HasFocus = false;"},
}

// Original WriteMshtmlEditor RVA38168, IL 1727..1859.
var linkDesktopFreeTextBoxMshtmlHTMLStartup = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: " \r\n"},
	{field: "ID"},
	{literal: "_ChangeMode("},
	{field: "ID"},
	{literal: "_editor,"},
	{field: "ID"},
	{literal: "_TempFrame,'"},
	{field: "ID"},
	{literal: "_Toolbar',true,"},
	{boolean: "AutoHideToolbar", booleanText: true},
	{literal: ");"},
}

// Original WriteMshtmlEditor RVA38168, IL 1860..1988.
var linkDesktopFreeTextBoxMshtmlStartupTail = []linkDesktopFreeTextBoxMshtmlPart{
	{literal: "\r\n"},
	{field: "ID"},
	{literal: "_editor.document.onkeydown = FTB_"},
	{field: "ID"},
	{literal: "_onKeyDown_"},
	{integer: "BreakMode", enumText: true},
	{literal: ";\r\n"},
	{field: "ID"},
	{literal: "_editor.document.body.onpaste = FTB_"},
	{field: "ID"},
	{literal: "_onPaste;\r\n</script>"},
}
