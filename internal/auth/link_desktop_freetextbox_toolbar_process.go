package auth

import (
	"kelin-go/internal/legacy"
)

// Pointer identity represents the CLR intern pool, not string-value equality.
// LoadInternedLiteral and StringIsInterned must share the same runtime owner.
type LinkDesktopFreeTextBoxInternedString struct {
	Value legacy.Text
}

type LinkDesktopFreeTextBoxToolbarProcessSteps struct {
	Control                   any
	ControlText               func(property string) (legacy.Text, error)
	ItemText                  func(item any, property string) (legacy.Text, error)
	SetItemText               func(item any, property string, value legacy.Text) error
	StringReplace             func(value, old, replacement legacy.Text) (legacy.Text, error)
	StringToLower             func(legacy.Text) (legacy.Text, error)
	LoadInternedLiteral       func(legacy.Text) (*LinkDesktopFreeTextBoxInternedString, error)
	StringIsInterned          func(legacy.Text) (*LinkDesktopFreeTextBoxInternedString, error)
	Page                      func() (any, error)
	GetPostBackEventReference func(page, control any, argument legacy.Text) (legacy.Text, error)
	// This is the three-string overload with default RegexOptions, not the
	// PostProcessor's RegexOptions.IgnoreCase overload.
	RegexReplace  func(input, pattern, replacement legacy.Text) (legacy.Text, error)
	DropdownCount func(*LinkDesktopFreeTextBoxToolbarDropdownItems) (int32, error)
	// Array getters are deliberately fresh; ArrayLength/Element own original
	// CLR null/bounds failures. A nil array is not an empty Go slice.
	Array           func(property string) (any, error)
	ArrayLength     func(any) (int32, error)
	StringElement   func(array any, index int32) (legacy.Text, error)
	ColorElement    func(array any, index int32) (LinkDesktopFreeTextBoxToolbarColor, error)
	ColorToHtml     func(LinkDesktopFreeTextBoxToolbarColor) (legacy.Text, error)
	NewListItem     func(name, value legacy.Text, color LinkDesktopFreeTextBoxToolbarColor) (any, error)
	AddDropdownItem func(*LinkDesktopFreeTextBoxToolbarDropdownItems, any) error
	NewException    func(message legacy.Text) error
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) controlText(property string) (legacy.Text, error) {
	if p.ControlText == nil {
		return nil, linkDesktopFreeTextBoxPending("toolbar processing get_" + property)
	}
	return p.ControlText(property)
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) itemText(item any, property string) (legacy.Text, error) {
	if p.ItemText != nil {
		return p.ItemText(item, property)
	}
	base, err := linkDesktopFreeTextBoxProcessBaseItem(item)
	if err != nil {
		return nil, err
	}
	switch property {
	case "Function":
		return cloneLinkDesktopAddUserSaveText(base.Function), nil
	case "ScriptBlock":
		return cloneLinkDesktopAddUserSaveText(base.ScriptBlock), nil
	case "Name":
		return cloneLinkDesktopAddUserSaveText(base.Name), nil
	default:
		return nil, linkDesktopFreeTextBoxPending("ToolbarItem.get_" + property)
	}
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) setItemText(item any, property string, value legacy.Text) error {
	if p.SetItemText != nil {
		return p.SetItemText(item, property, value)
	}
	base, err := linkDesktopFreeTextBoxProcessBaseItem(item)
	if err != nil {
		return err
	}
	switch property {
	case "Function":
		base.Function = cloneLinkDesktopAddUserSaveText(value)
	case "ScriptBlock":
		base.ScriptBlock = cloneLinkDesktopAddUserSaveText(value)
	case "Title":
		base.Title = cloneLinkDesktopAddUserSaveText(value)
	default:
		return linkDesktopFreeTextBoxPending("ToolbarItem.set_" + property)
	}
	return nil
}

func linkDesktopFreeTextBoxProcessBaseItem(item any) (*LinkDesktopFreeTextBoxToolbarItem, error) {
	switch value := item.(type) {
	case *LinkDesktopFreeTextBoxToolbarButton:
		if value != nil {
			return &value.LinkDesktopFreeTextBoxToolbarItem, nil
		}
	case *LinkDesktopFreeTextBoxToolbarDropdown:
		if value != nil {
			return &value.LinkDesktopFreeTextBoxToolbarItem, nil
		}
	}
	return nil, linkDesktopAddUserSaveNull("ToolbarItem accessor")
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) replace(value legacy.Text, old string, replacement legacy.Text) (legacy.Text, error) {
	if p.StringReplace == nil {
		return nil, linkDesktopFreeTextBoxPending("toolbar processing String.Replace")
	}
	return p.StringReplace(value, legacy.TextFromString(old), replacement)
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) literal(value string) (*LinkDesktopFreeTextBoxInternedString, error) {
	if p.LoadInternedLiteral == nil {
		return nil, linkDesktopFreeTextBoxPending("toolbar processing CLR ldstr intern pool")
	}
	result, err := p.LoadInternedLiteral(legacy.TextFromString(value))
	if err == nil && result == nil {
		return nil, linkDesktopFreeTextBoxPending("CLR ldstr adapter returned null")
	}
	return result, err
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) internedName(item any) (*LinkDesktopFreeTextBoxInternedString, error) {
	name, err := p.itemText(item, "Name")
	if err != nil {
		return nil, err
	}
	if p.StringToLower == nil {
		return nil, linkDesktopFreeTextBoxPending("toolbar processing String.ToLower")
	}
	name, err = p.StringToLower(name)
	if err != nil || name == nil {
		return nil, err
	}
	if p.StringIsInterned == nil {
		return nil, linkDesktopFreeTextBoxPending("toolbar processing String.IsInterned")
	}
	return p.StringIsInterned(name)
}

// Original RVA35412. Each completed setter remains visible on later failure.
// Even a button with no POSTBACK match obtains the Page reference and runs Regex.
func ProcessLinkDesktopFreeTextBoxToolbarButton(p LinkDesktopFreeTextBoxToolbarProcessSteps, button *LinkDesktopFreeTextBoxToolbarButton) error {
	for _, property := range []string{"Function", "ScriptBlock"} {
		value, err := p.itemText(button, property)
		if err != nil {
			return err
		}
		id, err := p.controlText("ID")
		if err != nil {
			return err
		}
		value, err = p.replace(value, "CLIENTID", id)
		if err != nil {
			return err
		}
		if err := p.setItemText(button, property, value); err != nil {
			return err
		}
	}
	script, err := p.itemText(button, "ScriptBlock")
	if err != nil {
		return err
	}
	if p.Page == nil {
		return linkDesktopFreeTextBoxPending("ProcessToolbarButton Page")
	}
	page, err := p.Page()
	if err != nil {
		return err
	}
	if p.GetPostBackEventReference == nil {
		return linkDesktopFreeTextBoxPending("Page.GetPostBackEventReference")
	}
	replacement, err := p.GetPostBackEventReference(page, p.Control, legacy.TextFromString("${command}"))
	if err != nil {
		return err
	}
	if p.RegexReplace == nil {
		return linkDesktopFreeTextBoxPending("ProcessToolbarButton Regex.Replace")
	}
	script, err = p.RegexReplace(script, legacy.TextFromString("<POSTBACK>(?<command>[^<]+)</POSTBACK>"), replacement)
	if err != nil {
		return err
	}
	if err := p.setItemText(button, "ScriptBlock", script); err != nil {
		return err
	}
	gallery, err := p.literal("insertimagefromgallery")
	if err != nil {
		return err
	}
	name, err := p.internedName(button)
	if err != nil || name != gallery {
		return err
	}
	script, err = p.itemText(button, "ScriptBlock")
	if err != nil {
		return err
	}
	path, err := p.controlText("ImageGalleryPath")
	if err != nil {
		return err
	}
	script, err = p.replace(script, "IMAGEGALLERYPATH", path)
	if err != nil {
		return err
	}
	return p.setItemText(button, "ScriptBlock", script)
}

type linkDesktopFreeTextBoxProcessMenu struct {
	name, title, names, values  string
	colored, symbols, checkFore bool
	mismatch                    string
}

var linkDesktopFreeTextBoxProcessMenus = [...]linkDesktopFreeTextBoxProcessMenu{
	{name: "fontfacesmenu", title: "FontFacesMenuTitle", names: "FontFacesMenuList", values: "FontFacesMenuList"},
	{name: "fontsizesmenu", title: "FontSizesMenuTitle", names: "FontSizesMenuList", values: "FontSizesMenuList"},
	{name: "fontforecolorsmenu", title: "FontForeColorsMenuTitle", names: "FontForeColorsMenuNames", values: "FontForeColorsMenuList", colored: true, checkFore: true, mismatch: "\u5c5e\u6027 FontForeColorsMenuNames \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u548c\u5c5e\u6027 FontForeColorsMenuList \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u4e0d\u4e00\u81f4\u3002"},
	{name: "fontbackcolorsmenu", title: "FontBackColorsMenuTitle", names: "FontBackColorsMenuNames", values: "FontBackColorsMenuList", colored: true, checkFore: true, mismatch: "\u5c5e\u6027 FontBackColorsMenuNames \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u548c\u5c5e\u6027 FontBackColorsMenuList \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u4e0d\u4e00\u81f4\u3002"},
	{name: "stylemenu", title: "StyleMenuTitle", names: "StyleMenuNames", values: "StyleMenuList"},
	{name: "inserthtmlmenu", title: "InsertHtmlMenuTitle", names: "InsertHtmlMenuNames", values: "InsertHtmlMenuList"},
	{name: "symbolsmenu", title: "SymbolsMenuTitle", names: "SymbolsMenuList", values: "SymbolsMenuList", symbols: true},
	{name: "paragraphmenu", title: "ParagraphMenuTitle", names: "ParagraphMenuNames", values: "ParagraphMenuList", checkFore: true, mismatch: "\u5c5e\u6027 ParagraphNames \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u548c\u5c5e\u6027 ParagraphMenuList \u4e2d\u7684\u9879\u76ee\u6570\u76ee\u4e0d\u4e00\u81f4\u3002"},
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) array(property string) (any, error) {
	if p.Array == nil {
		return nil, linkDesktopFreeTextBoxPending("toolbar processing get_" + property)
	}
	return p.Array(property)
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) arrayLength(property string) (int32, error) {
	array, err := p.array(property)
	if err != nil {
		return 0, err
	}
	if p.ArrayLength == nil {
		return 0, linkDesktopFreeTextBoxPending("toolbar processing CLR ldlen")
	}
	return p.ArrayLength(array)
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) stringElement(property string, index int32) (legacy.Text, error) {
	array, err := p.array(property)
	if err != nil {
		return nil, err
	}
	if p.StringElement == nil {
		return nil, linkDesktopFreeTextBoxPending("toolbar processing CLR ldelem.ref")
	}
	return p.StringElement(array, index)
}

func (p LinkDesktopFreeTextBoxToolbarProcessSteps) colorElement(property string, index int32) (LinkDesktopFreeTextBoxToolbarColor, error) {
	array, err := p.array(property)
	if err != nil {
		return LinkDesktopFreeTextBoxToolbarColor{}, err
	}
	if p.ColorElement == nil {
		return LinkDesktopFreeTextBoxToolbarColor{}, linkDesktopFreeTextBoxPending("toolbar processing CLR Color array element")
	}
	return p.ColorElement(array, index)
}

// Original RVA35588. Preserve the erroneous ForeColors checks in BackColors and
// Paragraph, and do not validate the Style/InsertHtml name arrays in advance.
func ProcessLinkDesktopFreeTextBoxToolbarDropdown(p LinkDesktopFreeTextBoxToolbarProcessSteps, dropdown *LinkDesktopFreeTextBoxToolbarDropdown) error {
	if dropdown == nil {
		return linkDesktopAddUserSaveNull("ToolbarDropDownList.Items")
	}
	items := dropdown.Items
	var count int32
	var err error
	if p.DropdownCount != nil {
		count, err = p.DropdownCount(items)
	} else if items == nil {
		err = linkDesktopAddUserSaveNull("ToolbarDropDownListItems.get_Count")
	} else {
		count = int32(len(items.Values))
	}
	if err != nil || count != 0 {
		return err
	}
	// The original ldstr sequence seeds every switch literal before get_Name.
	var literals [len(linkDesktopFreeTextBoxProcessMenus)]*LinkDesktopFreeTextBoxInternedString
	for index, menu := range linkDesktopFreeTextBoxProcessMenus {
		literals[index], err = p.literal(menu.name)
		if err != nil {
			return err
		}
	}
	name, err := p.internedName(dropdown)
	if err != nil || name == nil {
		return err
	}
	selected := -1
	for index, literal := range literals {
		if name == literal {
			selected = index
			break
		}
	}
	if selected < 0 {
		return nil
	}
	menu := linkDesktopFreeTextBoxProcessMenus[selected]
	if menu.checkFore {
		names, err := p.arrayLength("FontForeColorsMenuNames")
		if err != nil {
			return err
		}
		values, err := p.arrayLength("FontForeColorsMenuList")
		if err != nil {
			return err
		}
		if names != values {
			if p.NewException == nil {
				return linkDesktopFreeTextBoxPending("ProcessToolbarDropDownList new System.Exception")
			}
			failure := p.NewException(legacy.TextFromString(menu.mismatch))
			if failure == nil {
				return linkDesktopFreeTextBoxPending("menu mismatch exception adapter returned nil")
			}
			return failure
		}
	}
	title, err := p.controlText(menu.title)
	if err != nil {
		return err
	}
	if err := p.setItemText(dropdown, "Title", title); err != nil {
		return err
	}
	condition := menu.values
	if menu.colored {
		condition = menu.names
	}
	for index := int32(0); ; index++ {
		length, err := p.arrayLength(condition)
		if err != nil {
			return err
		}
		if index >= length {
			return nil
		}
		// Field receiver precedes all array getters, ctor, and Add.
		items := dropdown.Items
		display, err := p.stringElement(menu.names, index)
		if err != nil {
			return err
		}
		var value legacy.Text
		var color LinkDesktopFreeTextBoxToolbarColor
		if menu.colored {
			first, err := p.colorElement(menu.values, index)
			if err != nil {
				return err
			}
			if p.ColorToHtml == nil {
				return linkDesktopFreeTextBoxPending("FreeTextBox.ColorToHtml")
			}
			value, err = p.ColorToHtml(first)
			if err != nil {
				return err
			}
			color, err = p.colorElement(menu.values, index)
			if err != nil {
				return err
			}
		} else {
			value, err = p.stringElement(menu.values, index)
			if err != nil {
				return err
			}
			if menu.symbols {
				value, err = p.replace(value, "&", legacy.TextFromString("&amp;"))
				if err != nil {
					return err
				}
			}
		}
		var item any
		if p.NewListItem != nil {
			item, err = p.NewListItem(display, value, color)
		} else {
			item = NewLinkDesktopFreeTextBoxToolbarListItem(display, value, color)
		}
		if err != nil {
			return err
		}
		if p.AddDropdownItem != nil {
			err = p.AddDropdownItem(items, item)
		} else if items == nil {
			err = linkDesktopAddUserSaveNull("ToolbarDropDownListItems.Add")
		} else {
			items.Values = append(items.Values, item)
		}
		if err != nil {
			return err
		}
	}
}

type LinkDesktopFreeTextBoxToolbarProcessTraversal struct {
	Toolbars        func() (any, error)
	ToolbarCount    func(any) (int32, error)
	ToolbarAt       func(list any, index int32) (any, error)
	Items           func(toolbar any) (any, error)
	ItemCount       func(any) (int32, error)
	ItemAt          func(items any, index int32) (any, error)
	GetType         func(item any) (string, error)
	ProcessDropdown func(item any) error
	// The original button dispatch is callvirt; this callback owns overrides.
	ProcessButton func(item any) error
}

func (p LinkDesktopFreeTextBoxToolbarProcessTraversal) itemsAt(index int32) (any, error) {
	if p.Toolbars == nil {
		return nil, linkDesktopFreeTextBoxPending("SetUpToolbarItems Toolbars field")
	}
	list, err := p.Toolbars()
	if err != nil {
		return nil, err
	}
	if p.ToolbarAt == nil {
		return nil, linkDesktopFreeTextBoxPending("ToolbarList.get_Item")
	}
	toolbar, err := p.ToolbarAt(list, index)
	if err != nil {
		return nil, err
	}
	if p.Items == nil {
		return nil, linkDesktopFreeTextBoxPending("SetUpToolbarItems Items field")
	}
	return p.Items(toolbar)
}

// Original RVA35252: every loop condition and body rereads live fields/counts.
// Exact Dropdown comes before Button; other objects perform GetType twice.
func SetUpLinkDesktopFreeTextBoxToolbarItems(p LinkDesktopFreeTextBoxToolbarProcessTraversal) error {
	for toolbarIndex := int32(0); ; toolbarIndex++ {
		if p.Toolbars == nil {
			return linkDesktopFreeTextBoxPending("SetUpToolbarItems Toolbars field")
		}
		list, err := p.Toolbars()
		if err != nil {
			return err
		}
		if p.ToolbarCount == nil {
			return linkDesktopFreeTextBoxPending("ToolbarList.get_Count")
		}
		count, err := p.ToolbarCount(list)
		if err != nil {
			return err
		}
		if toolbarIndex >= count {
			return nil
		}
		for itemIndex := int32(0); ; itemIndex++ {
			items, err := p.itemsAt(toolbarIndex)
			if err != nil {
				return err
			}
			if p.ItemCount == nil {
				return linkDesktopFreeTextBoxPending("ToolbarItemsList.get_Count")
			}
			count, err := p.ItemCount(items)
			if err != nil {
				return err
			}
			if itemIndex >= count {
				break
			}
			items, err = p.itemsAt(toolbarIndex)
			if err != nil {
				return err
			}
			if p.ItemAt == nil {
				return linkDesktopFreeTextBoxPending("ToolbarItemsList.get_Item")
			}
			item, err := p.ItemAt(items, itemIndex)
			if err != nil {
				return err
			}
			if p.GetType == nil {
				return linkDesktopFreeTextBoxPending("SetUpToolbarItems Object.GetType")
			}
			kind, err := p.GetType(item)
			if err != nil {
				return err
			}
			if kind == "FreeTextBoxControls.ToolbarDropDownList" {
				if p.ProcessDropdown == nil {
					return linkDesktopFreeTextBoxPending("ProcessToolbarDropDownList nonvirtual call")
				}
				err = p.ProcessDropdown(item)
			} else {
				kind, err = p.GetType(item)
				if err != nil {
					return err
				}
				if kind == "FreeTextBoxControls.ToolbarButton" {
					if p.ProcessButton == nil {
						return linkDesktopFreeTextBoxPending("ProcessToolbarButton virtual call")
					}
					err = p.ProcessButton(item)
				}
			}
			if err != nil {
				return err
			}
		}
	}
}
