package render

import (
	"fmt"

	"kelin-go/internal/legacy"
)

type LinkDesktopFreeTextBoxScriptSteps struct {
	ControlType       func() (any, error)
	AssemblyOfType    func(any) (any, error)
	AssemblyFullName  func(any) (legacy.Text, error)
	Page              func() (any, error)
	TextProperty      func(name string) (legacy.Text, error)
	BoolProperty      func(name string) (bool, error)
	IntProperty       func(name string) (int32, error)
	SetStartMode      func(int32) error
	StringIndexOf     func(value, search legacy.Text) (int32, error)
	StringIndexOfFrom func(value, search legacy.Text, start int32) (int32, error)
	StringLastIndexOf func(value, search legacy.Text) (int32, error)
	StringLength      func(legacy.Text) (int32, error)
	StringSubstring   func(value legacy.Text, start, length int32) (legacy.Text, error)
	StringToLower     func(legacy.Text) (legacy.Text, error)
	BooleanToString   func(bool) (legacy.Text, error)
	IsRegistered      func(page any, key legacy.Text) (bool, error)
	RegisterBlock     func(page any, key, script legacy.Text) error
	RegisterOnSubmit  func(page any, key, statement legacy.Text) error
	// Resource helpers keep the original concrete control type and culture. The
	// basic branch constructs ResourceManager/GetResourceSet(true,true) BEFORE
	// reading Page; MSHTML resources read Page before invoking their helper.
	GetResourceString                            func(key legacy.Text) (legacy.Text, error)
	BasicResourceString                          func() (legacy.Text, error)
	BreakModeScript, OnPasteScript, EditorStyles func() (legacy.Text, error)
	// Every condition and fetch walks the live full objects again, as in IL.
	Toolbars          func() (any, error)
	ToolbarCount      func(any) (int32, error)
	ToolbarAt         func(any, int32) (any, error)
	ToolbarItemsField func(any) (any, error)
	ItemCount         func(any) (int32, error)
	ItemAt            func(any, int32) (any, error)
	ExactItemType     func(any) (string, error)
	CastItem          func(any, string) (any, error)
	ItemTextProperty  func(any, string) (legacy.Text, error)
	// TextProperty("...Html") must freshly read the original color/style object
	// and call ColorTranslator.ToHtml, not reuse the preceding Color.Empty check.
	ColorIsEmpty func(name string) (bool, error)
}

type linkDesktopFreeTextBoxScriptPart struct {
	literal, field, item, cached, boolean, trueCached   string
	optionalColor, emptyLiteral, prefix, suffix, choice string
	lower                                               bool
}

func linkDesktopFreeTextBoxScriptPending(stage string) error {
	return fmt.Errorf("%w: FreeTextBox script %s", ErrLinkDesktopAddUserRenderPending, stage)
}

func linkDesktopFreeTextBoxScriptText(p LinkDesktopFreeTextBoxScriptSteps, name string) (legacy.Text, error) {
	if p.TextProperty == nil {
		return nil, linkDesktopFreeTextBoxScriptPending(name)
	}
	value, err := p.TextProperty(name)
	if value == nil {
		return nil, err
	}
	return append(legacy.Text{}, value...), err
}

func linkDesktopFreeTextBoxScriptBool(p LinkDesktopFreeTextBoxScriptSteps, name string) (bool, error) {
	if p.BoolProperty == nil {
		return false, linkDesktopFreeTextBoxScriptPending(name)
	}
	return p.BoolProperty(name)
}

func linkDesktopFreeTextBoxScriptInt(p LinkDesktopFreeTextBoxScriptSteps, name string) (int32, error) {
	if p.IntProperty == nil {
		return 0, linkDesktopFreeTextBoxScriptPending(name)
	}
	return p.IntProperty(name)
}

func linkDesktopFreeTextBoxScriptProgram(p LinkDesktopFreeTextBoxScriptSteps, parts []linkDesktopFreeTextBoxScriptPart, item any, cache map[string]legacy.Text) (legacy.Text, error) {
	out := legacy.Text{}
	for _, part := range parts {
		var value legacy.Text
		var err error
		switch {
		case part.field != "":
			value, err = linkDesktopFreeTextBoxScriptText(p, part.field)
		case part.item != "":
			if p.ItemTextProperty == nil {
				return nil, linkDesktopFreeTextBoxScriptPending("ToolbarItem." + part.item)
			}
			value, err = p.ItemTextProperty(item, part.item)
		case part.cached != "":
			var exists bool
			value, exists = cache[part.cached]
			if !exists {
				return nil, linkDesktopFreeTextBoxScriptPending("cached " + part.cached)
			}
		case part.boolean != "":
			flag, e := linkDesktopFreeTextBoxScriptBool(p, part.boolean)
			if e != nil {
				return nil, e
			}
			if part.trueCached != "" {
				if flag {
					var exists bool
					value, exists = cache[part.trueCached]
					if !exists {
						return nil, linkDesktopFreeTextBoxScriptPending("cached " + part.trueCached)
					}
				}
			} else {
				if p.BooleanToString == nil {
					return nil, linkDesktopFreeTextBoxScriptPending("Boolean.ToString")
				}
				value, err = p.BooleanToString(flag)
				if err == nil {
					if p.StringToLower == nil {
						return nil, linkDesktopFreeTextBoxScriptPending("String.ToLower")
					}
					value, err = p.StringToLower(value)
				}
			}
		case part.optionalColor != "":
			if p.ColorIsEmpty == nil {
				return nil, linkDesktopFreeTextBoxScriptPending(part.optionalColor + " != Color.Empty")
			}
			empty, e := p.ColorIsEmpty(part.optionalColor)
			if e != nil {
				return nil, e
			}
			if empty {
				value = legacy.TextFromString(part.emptyLiteral)
			} else {
				color, e := linkDesktopFreeTextBoxScriptText(p, part.optionalColor+"Html")
				if e != nil {
					return nil, e
				}
				value = append(legacy.TextFromString(part.prefix), color...)
				value = append(value, legacy.TextFromString(part.suffix)...)
			}
		case part.choice == "ToolbarBackground":
			image, e := linkDesktopFreeTextBoxScriptBool(p, "ToolbarBackGroundImage")
			if e != nil {
				return nil, e
			}
			if image {
				path, e := linkDesktopFreeTextBoxScriptText(p, "ButtonPath")
				if e != nil {
					return nil, e
				}
				ext, e := linkDesktopFreeTextBoxScriptText(p, "ButtonFileExtention")
				if e != nil {
					return nil, e
				}
				value = append(legacy.TextFromString("background-image: url("), path...)
				value = append(value, legacy.TextFromString("toolbar.background.")...)
				value = append(value, ext...)
				value = append(value, legacy.TextFromString(");")...)
			} else {
				color, e := linkDesktopFreeTextBoxScriptText(p, "ToolbarBackColorHtml")
				if e != nil {
					return nil, e
				}
				value = append(legacy.TextFromString("background-color: "), color...)
				value = append(value, legacy.TextFromString(";")...)
			}
		default:
			value = legacy.TextFromString(part.literal)
		}
		if err != nil {
			return nil, err
		}
		if part.lower {
			if p.StringToLower == nil {
				return nil, linkDesktopFreeTextBoxScriptPending("String.ToLower")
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

// Original RegisterClientScript RVA30448. Registry keys, fresh Page/ID reads,
// global skin image sharing, and the original two ButtonPath reads are retained.
func RegisterLinkDesktopFreeTextBoxClientScript(p LinkDesktopFreeTextBoxScriptSteps) error {
	page := func() (any, error) {
		if p.Page == nil {
			return nil, linkDesktopFreeTextBoxScriptPending("Control.Page")
		}
		return p.Page()
	}
	registered := func(receiver any, key legacy.Text) (bool, error) {
		if p.IsRegistered == nil {
			return false, linkDesktopFreeTextBoxScriptPending("Page.IsClientScriptBlockRegistered")
		}
		return p.IsRegistered(receiver, key)
	}
	register := func(receiver any, key, script legacy.Text) error {
		if p.RegisterBlock == nil {
			return linkDesktopFreeTextBoxScriptPending("Page.RegisterClientScriptBlock")
		}
		return p.RegisterBlock(receiver, key, script)
	}
	get := func(name string) (legacy.Text, error) { return linkDesktopFreeTextBoxScriptText(p, name) }
	if p.ControlType == nil {
		return linkDesktopFreeTextBoxScriptPending("Control.GetType")
	}
	typeValue, err := p.ControlType()
	if err != nil {
		return err
	}
	if p.AssemblyOfType == nil {
		return linkDesktopFreeTextBoxScriptPending("Assembly.GetAssembly")
	}
	assembly, err := p.AssemblyOfType(typeValue)
	if err != nil {
		return err
	}
	if p.AssemblyFullName == nil {
		return linkDesktopFreeTextBoxScriptPending("Assembly.FullName")
	}
	fullName, err := p.AssemblyFullName(assembly)
	if err != nil {
		return err
	}
	if p.StringIndexOf == nil {
		return linkDesktopFreeTextBoxScriptPending("String.IndexOf")
	}
	start, err := p.StringIndexOf(fullName, legacy.TextFromString("Version="))
	if err != nil {
		return err
	}
	start += 8
	if p.StringIndexOfFrom == nil {
		return linkDesktopFreeTextBoxScriptPending("String.IndexOf(startIndex)")
	}
	end, err := p.StringIndexOfFrom(fullName, legacy.TextFromString(","), start)
	if err != nil {
		return err
	}
	if p.StringSubstring == nil {
		return linkDesktopFreeTextBoxScriptPending("String.Substring")
	}
	version, err := p.StringSubstring(fullName, start, end-start)
	if err != nil {
		return err
	}
	info := LinkDesktopFreeTextBoxInfoScriptBlock(version)
	receiver, err := page()
	if err != nil {
		return err
	}
	id, err := get("ID")
	if err != nil {
		return err
	}
	if err := register(receiver, append(id, legacy.TextFromString("_Info")...), info); err != nil {
		return err
	}
	mshtml, err := linkDesktopFreeTextBoxScriptBool(p, "IsMshtmlEditorCapable")
	if err != nil {
		return err
	}
	if !mshtml {
		basic, err := linkDesktopFreeTextBoxScriptBool(p, "IsBasicEditorCapable")
		if err != nil || !basic {
			return err
		}
		mode, err := linkDesktopFreeTextBoxScriptInt(p, "DownlevelMode")
		if err != nil || mode != 0 {
			return err
		}
		if p.SetStartMode == nil {
			return linkDesktopFreeTextBoxScriptPending("set_StartMode")
		}
		if err := p.SetStartMode(0); err != nil {
			return err
		}
		receiver, err := page()
		if err != nil {
			return err
		}
		key := legacy.TextFromString("FreeTextBoxBasicEditorBase")
		exists, err := registered(receiver, key)
		if err != nil || exists {
			return err
		}
		if p.BasicResourceString == nil {
			return linkDesktopFreeTextBoxScriptPending("basic ResourceManager / GetResourceSet(true,true) / GetString")
		}
		resource, err := p.BasicResourceString()
		if err != nil {
			return err
		}
		receiver, err = page()
		if err != nil {
			return err
		}
		return register(receiver, legacy.TextFromString("FreeTextBoxBasicEditorBase"), resource)
	}
	for _, name := range []string{"FreeTextBoxMshtmlBaseScript", "FreeTextBoxMshtmlStyles"} {
		receiver, err := page()
		if err != nil {
			return err
		}
		exists, err := registered(receiver, legacy.TextFromString(name))
		if err != nil {
			return err
		}
		if !exists {
			receiver, err = page()
			if err != nil {
				return err
			}
			if p.GetResourceString == nil {
				return linkDesktopFreeTextBoxScriptPending("GetResourceStringFromResourceManager")
			}
			resource, err := p.GetResourceString(legacy.TextFromString(name))
			if err != nil {
				return err
			}
			if err := register(receiver, legacy.TextFromString(name), resource); err != nil {
				return err
			}
		}
	}
	controlBlock := func(suffix string, callback func() (legacy.Text, error)) error {
		receiver, err := page()
		if err != nil {
			return err
		}
		id, err := get("ID")
		if err != nil {
			return err
		}
		key := append(id, legacy.TextFromString(suffix)...)
		script, err := callback()
		if err != nil {
			return err
		}
		return register(receiver, key, script)
	}
	breakScript := p.BreakModeScript
	if breakScript == nil {
		breakScript = func() (legacy.Text, error) { return RenderLinkDesktopFreeTextBoxBreakModeScript(p) }
	}
	if err := controlBlock("_BreakMode", breakScript); err != nil {
		return err
	}
	pasteScript := p.OnPasteScript
	if pasteScript == nil {
		pasteScript = func() (legacy.Text, error) { return RenderLinkDesktopFreeTextBoxOnPasteScript(p) }
	}
	if err := controlBlock("_OnPaste", pasteScript); err != nil {
		return err
	}
	buttonType, err := linkDesktopFreeTextBoxScriptInt(p, "ButtonType")
	if err != nil {
		return err
	}
	if buttonType != 1 {
		styles := p.EditorStyles
		if styles == nil {
			styles = func() (legacy.Text, error) { return RenderLinkDesktopFreeTextBoxEditorStyles(p) }
		}
		if err := controlBlock("EditorStyles", styles); err != nil {
			return err
		}
	}
	path, err := get("ButtonPath")
	if err != nil {
		return err
	}
	lengthPath, err := get("ButtonPath")
	if err != nil {
		return err
	}
	if p.StringLength == nil {
		return linkDesktopFreeTextBoxScriptPending("String.Length")
	}
	length, err := p.StringLength(lengthPath)
	if err != nil {
		return err
	}
	trimmed, err := p.StringSubstring(path, 0, length-1)
	if err != nil {
		return err
	}
	if p.StringLastIndexOf == nil {
		return linkDesktopFreeTextBoxScriptPending("String.LastIndexOf")
	}
	last, err := p.StringLastIndexOf(trimmed, legacy.TextFromString("/"))
	if err != nil {
		return err
	}
	length, err = p.StringLength(trimmed)
	if err != nil {
		return err
	}
	lastAgain, err := p.StringLastIndexOf(trimmed, legacy.TextFromString("/"))
	if err != nil {
		return err
	}
	skin, err := p.StringSubstring(trimmed, last+1, length-lastAgain-1)
	if err != nil {
		return err
	}
	cache := map[string]legacy.Text{"skin": skin}
	images := append(legacy.TextFromString("img_"), skin...)
	images = append(images, legacy.TextFromString("_ButtonOverImage = new Image();\n")...)
	appendProgram := func(parts []linkDesktopFreeTextBoxScriptPart, item any) error {
		value, err := linkDesktopFreeTextBoxScriptProgram(p, parts, item, cache)
		if err == nil {
			images = append(images, value...)
		}
		return err
	}
	if err := appendProgram(linkDesktopFreeTextBoxImagesOverSource, nil); err != nil {
		return err
	}
	images = append(images, legacy.TextFromString("img_")...)
	images = append(images, skin...)
	images = append(images, legacy.TextFromString("_ButtonDownImage = new Image();\n")...)
	if err := appendProgram(linkDesktopFreeTextBoxImagesDownSource, nil); err != nil {
		return err
	}
	toolbarItems := func(index int32) (any, error) {
		if p.Toolbars == nil {
			return nil, linkDesktopFreeTextBoxScriptPending("Toolbars field")
		}
		list, err := p.Toolbars()
		if err != nil {
			return nil, err
		}
		if p.ToolbarAt == nil {
			return nil, linkDesktopFreeTextBoxScriptPending("ToolbarList.Item")
		}
		toolbar, err := p.ToolbarAt(list, index)
		if err != nil {
			return nil, err
		}
		if p.ToolbarItemsField == nil {
			return nil, linkDesktopFreeTextBoxScriptPending("Toolbar.Items field")
		}
		return p.ToolbarItemsField(toolbar)
	}
	itemText := func(item any, name string) (legacy.Text, error) {
		if p.ItemTextProperty == nil {
			return nil, linkDesktopFreeTextBoxScriptPending("ToolbarItem." + name)
		}
		return p.ItemTextProperty(item, name)
	}
	itemFunction := func(item any) error {
		receiver, err := page()
		if err != nil {
			return err
		}
		function, err := itemText(item, "Function")
		if err != nil {
			return err
		}
		exists, err := registered(receiver, function)
		if err != nil || exists {
			return err
		}
		receiver, err = page()
		if err != nil {
			return err
		}
		function, err = itemText(item, "Function")
		if err != nil {
			return err
		}
		script, err := itemText(item, "ScriptBlock")
		if err != nil {
			return err
		}
		return register(receiver, function, script)
	}
	for toolbarIndex := int32(0); ; toolbarIndex++ {
		if p.Toolbars == nil {
			return linkDesktopFreeTextBoxScriptPending("Toolbars field")
		}
		list, err := p.Toolbars()
		if err != nil {
			return err
		}
		if p.ToolbarCount == nil {
			return linkDesktopFreeTextBoxScriptPending("ToolbarList.Count")
		}
		count, err := p.ToolbarCount(list)
		if err != nil {
			return err
		}
		if toolbarIndex >= count {
			break
		}
		for itemIndex := int32(0); ; itemIndex++ {
			items, err := toolbarItems(toolbarIndex)
			if err != nil {
				return err
			}
			if p.ItemCount == nil {
				return linkDesktopFreeTextBoxScriptPending("ToolbarItemsList.Count")
			}
			count, err := p.ItemCount(items)
			if err != nil {
				return err
			}
			if itemIndex >= count {
				break
			}
			items, err = toolbarItems(toolbarIndex)
			if err != nil {
				return err
			}
			if p.ItemAt == nil {
				return linkDesktopFreeTextBoxScriptPending("ToolbarItemsList.Item")
			}
			item, err := p.ItemAt(items, itemIndex)
			if err != nil {
				return err
			}
			if p.ExactItemType == nil {
				return linkDesktopFreeTextBoxScriptPending("item.GetType")
			}
			kind, err := p.ExactItemType(item)
			if err != nil {
				return err
			}
			if kind == "FreeTextBoxControls.ToolbarButton" {
				if p.CastItem == nil {
					return linkDesktopFreeTextBoxScriptPending("castclass ToolbarButton")
				}
				item, err = p.CastItem(item, kind)
				if err != nil {
					return err
				}
				if err := itemFunction(item); err != nil {
					return err
				}
				if err := appendProgram(linkDesktopFreeTextBoxItemImageNew, item); err != nil {
					return err
				}
				if err := appendProgram(linkDesktopFreeTextBoxItemImageSource, item); err != nil {
					return err
				}
				over, err := linkDesktopFreeTextBoxScriptBool(p, "ButtonOverImage")
				if err != nil {
					return err
				}
				if over {
					if err := appendProgram(linkDesktopFreeTextBoxItemOverImageNew, item); err != nil {
						return err
					}
					if err := appendProgram(linkDesktopFreeTextBoxItemOverImageSource, item); err != nil {
						return err
					}
				}
			} else {
				kind, err = p.ExactItemType(item)
				if err != nil {
					return err
				}
				if kind == "FreeTextBoxControls.ToolbarDropDownList" {
					if p.CastItem == nil {
						return linkDesktopFreeTextBoxScriptPending("castclass ToolbarDropDownList")
					}
					item, err = p.CastItem(item, kind)
					if err != nil {
						return err
					}
					if err := itemFunction(item); err != nil {
						return err
					}
				}
			}
		}
	}
	imagesBlock := append(legacy.TextFromString("<script language=\"JavaScript\">\r\n"), images...)
	imagesBlock = append(imagesBlock, legacy.TextFromString("\r\n</script>")...)
	receiver, err = page()
	if err != nil {
		return err
	}
	key := append(append(legacy.Text{}, skin...), legacy.TextFromString("_images")...)
	exists, err := registered(receiver, key)
	if err != nil {
		return err
	}
	if !exists {
		receiver, err = page()
		if err != nil {
			return err
		}
		key = append(append(legacy.Text{}, skin...), legacy.TextFromString("_images")...)
		if err := register(receiver, key, imagesBlock); err != nil {
			return err
		}
	}
	receiver, err = page()
	if err != nil {
		return err
	}
	id, err = get("ID")
	if err != nil {
		return err
	}
	key = append(id, legacy.TextFromString("_OnSubmit")...)
	statement, err := linkDesktopFreeTextBoxScriptProgram(p, linkDesktopFreeTextBoxOnSubmitBody, nil, nil)
	if err != nil {
		return err
	}
	if p.RegisterOnSubmit == nil {
		return linkDesktopFreeTextBoxScriptPending("Page.RegisterOnSubmitStatement")
	}
	return p.RegisterOnSubmit(receiver, key, statement)
}

func RenderLinkDesktopFreeTextBoxBreakModeScript(p LinkDesktopFreeTextBoxScriptSteps) (legacy.Text, error) {
	// The curly-quote snippet is constructed before the BreakMode switch, even
	// for an unknown enum or EnableCurlyQuotes=false. Its ID is cached once.
	curly, err := linkDesktopFreeTextBoxScriptProgram(p, linkDesktopFreeTextBoxCurlyScript, nil, nil)
	if err != nil {
		return nil, err
	}
	mode, err := linkDesktopFreeTextBoxScriptInt(p, "BreakMode")
	if err != nil {
		return nil, err
	}
	var parts []linkDesktopFreeTextBoxScriptPart
	if mode == 0 {
		parts = linkDesktopFreeTextBoxLineBreakScript
	} else if mode == 1 {
		parts = linkDesktopFreeTextBoxParagraphBreakScript
	} else {
		return legacy.Text{}, nil
	}
	return linkDesktopFreeTextBoxScriptProgram(p, parts, nil, map[string]legacy.Text{"curly": curly})
}

func RenderLinkDesktopFreeTextBoxOnPasteScript(p LinkDesktopFreeTextBoxScriptSteps) (legacy.Text, error) {
	mode, err := linkDesktopFreeTextBoxScriptInt(p, "PasteMode")
	if err != nil {
		return nil, err
	}
	if mode == 0 {
		return linkDesktopFreeTextBoxScriptProgram(p, linkDesktopFreeTextBoxPasteDefaultScript, nil, nil)
	}
	if mode == 1 {
		return linkDesktopFreeTextBoxScriptProgram(p, linkDesktopFreeTextBoxPasteTextOnlyScript, nil, nil)
	}
	if mode == 2 {
		return linkDesktopFreeTextBoxScriptProgram(p, linkDesktopFreeTextBoxPasteDisabledScript, nil, nil)
	}
	return linkDesktopFreeTextBoxScriptProgram(p, linkDesktopFreeTextBoxPasteUnknownScript, nil, nil)
}

func RenderLinkDesktopFreeTextBoxEditorStyles(p LinkDesktopFreeTextBoxScriptSteps) (legacy.Text, error) {
	out, err := linkDesktopFreeTextBoxScriptProgram(p, linkDesktopFreeTextBoxEditorStylesProgram, nil, nil)
	if err != nil {
		return nil, err
	}
	mode, err := linkDesktopFreeTextBoxScriptInt(p, "ScrollbarMode")
	if err != nil {
		return nil, err
	}
	if mode == 1 {
		value, err := linkDesktopFreeTextBoxScriptProgram(p, linkDesktopFreeTextBoxEditorStylesScrollbar, nil, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, value...)
	}
	return append(out, legacy.TextFromString("\r\n}\r\n</style>\r\n")...), nil
}

// Original RegisterClientScript IL 414..498.
var linkDesktopFreeTextBoxImagesOverSource = []linkDesktopFreeTextBoxScriptPart{
	{literal: "img_"},
	{cached: "skin"},
	{literal: "_ButtonOverImage.src = \""},
	{field: "ButtonPath"},
	{literal: "toolbarbutton.over."},
	{field: "ButtonFileExtention"},
	{literal: "\";\n"},
}

// Original RegisterClientScript IL 524..608.
var linkDesktopFreeTextBoxImagesDownSource = []linkDesktopFreeTextBoxScriptPart{
	{literal: "img_"},
	{cached: "skin"},
	{literal: "_ButtonDownImage.src = \""},
	{field: "ButtonPath"},
	{literal: "toolbarbutton.down."},
	{field: "ButtonFileExtention"},
	{literal: "\";\n"},
}

// Original RegisterClientScript IL 734..798.
var linkDesktopFreeTextBoxItemImageNew = []linkDesktopFreeTextBoxScriptPart{
	{literal: "img_"},
	{cached: "skin"},
	{literal: "_"},
	{item: "Name"},
	{literal: " = new Image();\n"},
}

// Original RegisterClientScript IL 803..926.
var linkDesktopFreeTextBoxItemImageSource = []linkDesktopFreeTextBoxScriptPart{
	{literal: "img_"},
	{cached: "skin"},
	{literal: "_"},
	{item: "Name"},
	{literal: ".src = \""},
	{field: "ButtonPath"},
	{item: "Name", lower: true},
	{literal: "."},
	{field: "ButtonFileExtention"},
	{literal: "\";\n"},
}

// Original RegisterClientScript IL 944..1008.
var linkDesktopFreeTextBoxItemOverImageNew = []linkDesktopFreeTextBoxScriptPart{
	{literal: "img_"},
	{cached: "skin"},
	{literal: "_"},
	{item: "Name"},
	{literal: "_over = new Image();\n"},
}

// Original RegisterClientScript IL 1013..1136.
var linkDesktopFreeTextBoxItemOverImageSource = []linkDesktopFreeTextBoxScriptPart{
	{literal: "img_"},
	{cached: "skin"},
	{literal: "_"},
	{item: "Name"},
	{literal: "_over.src = \""},
	{field: "ButtonPath"},
	{item: "Name", lower: true},
	{literal: ".over."},
	{field: "ButtonFileExtention"},
	{literal: "\";"},
}

// Original RegisterClientScript IL 1369..1445.
var linkDesktopFreeTextBoxOnSubmitBody = []linkDesktopFreeTextBoxScriptPart{
	{literal: "FTB_CopyHtmlToHidden("},
	{field: "ID"},
	{literal: "_editor,document.getElementById('"},
	{field: "ID"},
	{literal: "'),"},
	{field: "ID"},
	{literal: "_HtmlMode);"},
}

// Original BreakModeScript IL 54..424.
var linkDesktopFreeTextBoxLineBreakScript = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n<script language=\"javascript\">\r\nfunction FTB_"},
	{field: "ID"},
	{literal: "_onKeyDown_LineBreak() {\r\n\teditor = "},
	{field: "ID"},
	{literal: "_editor;\r\n\tvar _TAB = 9;\r\n\tvar _ENTER = 13;\r\n\tvar _QUOTE = 222;\r\n\tvar _OPENCURLY = '&#8220;';\r\n\tvar _CLOSECURLY = '&#8221;';\r\n\r\n\tif (editor.event.keyCode == _TAB && editor.event.ctrlKey) {\r\n\t\t//HtmlMode to DesignMode (Ctrl+TAB)\r\n\t\tif ("},
	{field: "ID"},
	{literal: "_HtmlMode && editor.event.keyCode == _TAB && editor.event.ctrlKey) {\r\n\t\t\tFTB_SetActiveTab(document.getElementById('"},
	{field: "ID"},
	{literal: "_DesignModeTab'));\r\n\t\t\t"},
	{field: "ID"},
	{literal: "_ChangeMode(editor,document.getElementById('"},
	{field: "ID"},
	{literal: "_TempFrame'),'"},
	{field: "ID"},
	{literal: "_Toolbar',false,"},
	{boolean: "AutoHideToolbar"},
	{literal: ");\r\n\t\t}\r\n\t\t//DesignMode to HtmlMode (Ctrl+TAB)\r\n\t\tif (!"},
	{field: "ID"},
	{literal: "_HtmlMode && editor.event.keyCode == _TAB && editor.event.ctrlKey) {\r\n\t\t\tFTB_SetActiveTab(document.getElementById('"},
	{field: "ID"},
	{literal: "_HtmlModeTab'));\r\n\t\t\t"},
	{field: "ID"},
	{literal: "_ChangeMode(editor,document.getElementById('"},
	{field: "ID"},
	{literal: "_TempFrame'),'"},
	{field: "ID"},
	{literal: "_Toolbar',true,"},
	{boolean: "AutoHideToolbar"},
	{literal: ");\r\n\t\t}\r\n\t\t"},
	{field: "ID"},
	{literal: "_HtmlMode = !"},
	{field: "ID"},
	{literal: "_HtmlMode;\r\n\t}"},
	{boolean: "EnableCurlyQuotes", trueCached: "curly"},
	{literal: "\r\n\t// Ensure TAB key doesn't cause editor to loose focus\r\n\tif (editor.event.keyCode == _TAB) {\r\n\t\teditor.event.cancelBubble = true;\r\n\t\teditor.event.returnValue = false;\r\n\t}\r\n\tif (editor.event.keyCode == _ENTER) {\r\n\t\tvar sel = editor.document.selection;\r\n\t\tif (sel.type == 'Control') {\r\n\t\t\treturn;\r\n\t\t}\r\n\t\tvar r = sel.createRange();\r\n\t\tif ((!FTB_CheckTag(r.parentElement(),'LI'))&&(!FTB_CheckTag(r.parentElement(),'H'))) {\r\n\t\t\tr.pasteHTML('<br>');\r\n\t\t\teditor.event.cancelBubble = true; \r\n\t\t\teditor.event.returnValue = false; \r\n\t\t\tr.select();\r\n\t\t\tr.collapse(false);\r\n\t\t\treturn false;\r\n\t\t}\r\n\t} \r\n}  \r\n</script>"},
}

// Original BreakModeScript IL 435..843.
var linkDesktopFreeTextBoxParagraphBreakScript = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n<script language=\"JavaScript\">\r\nfunction FTB_"},
	{field: "ID"},
	{literal: "_onKeyDown_ParagraphBreak() {\r\n\teditor = "},
	{field: "ID"},
	{literal: "_editor;\r\n\tvar _TAB = 9;\r\n\tvar _ENTER = 13;\r\n\tvar _QUOTE = 222;\r\n\tvar _OPENCURLY = '&#8220;';\r\n\tvar _CLOSECURLY = '&#8221;';\r\n\t\r\n\tif (editor.event.keyCode == _TAB && editor.event.ctrlKey) {\r\n\t\t//HtmlMode to DesignMode (Ctrl+TAB)\r\n\t\tif ("},
	{field: "ID"},
	{literal: "_HtmlMode && editor.event.keyCode == _TAB && editor.event.ctrlKey) {\r\n\t\t\tFTB_SetActiveTab(document.getElementById('"},
	{field: "ID"},
	{literal: "_DesignModeTab'));\r\n\t\t\t"},
	{field: "ID"},
	{literal: "_ChangeMode(editor,document.getElementById('"},
	{field: "ID"},
	{literal: "_TempFrame'),'"},
	{field: "ID"},
	{literal: "_Toolbar',false,"},
	{boolean: "AutoHideToolbar"},
	{literal: ");\r\n\t\t}\r\n\t\t//DesignMode to HtmlMode (Ctrl+TAB)\r\n\t\tif (!"},
	{field: "ID"},
	{literal: "_HtmlMode && editor.event.keyCode == _TAB && editor.event.ctrlKey) {\r\n\t\t\tFTB_SetActiveTab(document.getElementById('"},
	{field: "ID"},
	{literal: "_HtmlModeTab'));\r\n\t\t\t"},
	{field: "ID"},
	{literal: "_ChangeMode(editor,document.getElementById('"},
	{field: "ID"},
	{literal: "_TempFrame'),'"},
	{field: "ID"},
	{literal: "_Toolbar',true,"},
	{boolean: "AutoHideToolbar"},
	{literal: ");\r\n\t\t}\r\n\t\t"},
	{field: "ID"},
	{literal: "_HtmlMode = !"},
	{field: "ID"},
	{literal: "_HtmlMode;\r\n\t}"},
	{boolean: "EnableCurlyQuotes", trueCached: "curly"},
	{literal: "\r\n\r\n\tif (editor.event.keyCode == _TAB) {\r\n\t\teditor.event.cancelBubble = true;\r\n\t\teditor.event.returnValue = false;\r\n\t}\r\n\t\r\n\t//check for Ctrl pressed.  Ctrl+Tab == switch modes.  Ctrl+Enter = <br>\r\n\tif (("},
	{field: "ID"},
	{literal: "_HtmlMode && editor.event.keyCode == _ENTER) || (!"},
	{field: "ID"},
	{literal: "_HtmlMode && editor.event.ctrlKey && editor.event.keyCode == _ENTER)) {\r\n\t\tvar sel = editor.document.selection;\r\n\t\tif (sel.type == 'Control') {\r\n\t\t\treturn;\r\n\t\t}\r\n\t\tvar r = sel.createRange();\r\n\t\tif ((!FTB_CheckTag(r.parentElement(),'LI'))&&(!FTB_CheckTag(r.parentElement(),'H'))) {\r\n\t\t\tr.pasteHTML('<br>');\r\n\t\t\teditor.event.cancelBubble = true; \r\n\t\t\teditor.event.returnValue = false; \r\n\t\t\tr.select();\r\n\t\t\tr.collapse(false);\r\n\t\t\treturn false;\r\n\t\t}\r\n\t}\r\n}\r\n</script>"},
}

// Original OnPasteScript IL 66..139.
var linkDesktopFreeTextBoxPasteTextOnlyScript = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n<script language=\"JavaScript\">\r\nfunction FTB_"},
	{field: "ID"},
	{literal: "_onPaste() {\r\n\tvar text = window.clipboardData.getData('Text');\r\n\ttext = text.replace(/<[^>]*>/gi,'');\r\n\t"},
	{field: "ID"},
	{literal: ".focus();\r\n\ts = "},
	{field: "ID"},
	{literal: ".document.selection.createRange();\r\n\ts.pasteHTML(text); \r\n\treturn false;\r\n}\r\n</script>"},
}

// Original OnPasteScript IL 147..220.
var linkDesktopFreeTextBoxPasteDefaultScript = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n<script language=\"JavaScript\">\r\nfunction FTB_"},
	{field: "ID"},
	{literal: "_onPaste() {\r\n\tsetTimeout(FTB_"},
	{field: "ID"},
	{literal: "_Delayed,10)\r\n}\r\nfunction FTB_"},
	{field: "ID"},
	{literal: "_Delayed() {\r\n\teditor = eval(FreeTextBox1_editor);\r\n\tvar html = editor.document.body.innerHTML;\r\n\thtml = html.replace(/<script[^>]*>[\\w|\\t|\\r|\\W]*<\\/script>/gi,'');\r\n\teditor.document.body.innerHTML = html;\r\n}\r\n</script>"},
}

// Original EditorStyles IL 0..1665.
var linkDesktopFreeTextBoxEditorStylesProgram = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n<style>\r\ntd."},
	{field: "ID"},
	{literal: "_StartTabOn {\r\n\tfont: 10pt MS Sans Serif;\r\n\tpadding:1px;\r\n\tborder-left: 1 solid "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n\tborder-right: 1 solid "},
	{field: "GutterBorderColorLightHtml"},
	{literal: ";\r\n\tborder-top: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n\tbackground-color: "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_StartTabOff {\r\n\tfont: 10pt MS Sans Serif;\r\n\tpadding:1px;\r\n\tborder-left: 1 solid "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n\tborder-right: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-top: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n\tbackground-color: "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_TabOn {\r\n\tfont: 8pt MS Sans Serif;\r\n\tpadding:1px;\r\n\tpadding-left:5px;\r\n\tpadding-right:5px;\r\n\tborder-left: 1 solid "},
	{field: "GutterBorderColorLightHtml"},
	{literal: ";\r\n\tborder-right: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-top: 1 solid "},
	{field: "BackColorHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tbackground-color: "},
	{field: "BackColorHtml"},
	{literal: ";\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_TabOffRight {\r\n\tfont: 8pt MS Sans Serif;\r\n\tpadding:1px;\r\n\tpadding-left:5px;\r\n\tpadding-right:5px;\r\n\tborder-left: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-right: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-top: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n\tbackground-color: "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_TabOffLeft {\r\n\tfont: 8pt MS Sans Serif;\r\n\tpadding:1px;\r\n\tpadding-left:5px;\r\n\tpadding-right:5px;\r\n\tborder-left: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-right: 1 solid "},
	{field: "GutterBorderColorLightHtml"},
	{literal: ";\r\n\tborder-top: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "BackColorHtml"},
	{literal: ";\r\n\tbackground-color: "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_EndTab {\r\n\tfont: 10pt MS Sans Serif;\r\n\twidth: 100%;\r\n\tpadding:1px;\r\n\tborder-left: 1 solid "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n\tborder-right: 1 solid "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n\tborder-top: 1 solid "},
	{field: "GutterBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n\tbackground-color: "},
	{field: "GutterBackColorHtml"},
	{literal: ";\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_None {\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_ButtonNormal {\r\n\t"},
	{optionalColor: "ToolbarBackColor", emptyLiteral: "padding: 1px;", prefix: "border: 1 solid ", suffix: ";"},
	{literal: "\r\n\t"},
	{optionalColor: "ToolbarBackColor", prefix: "background-color:  ", suffix: ";"},
	{literal: "\r\n\tfont-family: MS Sans Serif;\r\n\tfont-size: 10pt;\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_ButtonOver {\r\n\tborder-top: 1 solid "},
	{field: "ButtonStyle.OverBorderColorLightHtml"},
	{literal: ";\t\r\n\tborder-left: 1 solid "},
	{field: "ButtonStyle.OverBorderColorLightHtml"},
	{literal: ";\r\n\tborder-right: 1 solid "},
	{field: "ButtonStyle.OverBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "ButtonStyle.OverBorderColorDarkHtml"},
	{literal: ";\r\n\t"},
	{optionalColor: "ButtonStyle.OverBackColor", prefix: "background-color: ", suffix: ";"},
	{literal: "\r\n\tfont-family: MS Sans Serif;\r\n\tfont-size: 10pt;\r\n}\r\ntd."},
	{field: "ID"},
	{literal: "_ButtonDown {\r\n\tborder-top: 1 solid "},
	{field: "ButtonStyle.DownBorderColorLightHtml"},
	{literal: ";\t\r\n\tborder-left: 1 solid "},
	{field: "ButtonStyle.DownBorderColorLightHtml"},
	{literal: ";\r\n\tborder-right: 1 solid "},
	{field: "ButtonStyle.DownBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "ButtonStyle.DownBorderColorDarkHtml"},
	{literal: ";\r\n\t"},
	{optionalColor: "ButtonStyle.DownBackColor", prefix: "background-color: ", suffix: ";"},
	{literal: "\r\n\tfont-family: MS Sans Serif;\r\n\tfont-size: 10pt;\r\n}\r\ndiv."},
	{field: "ID"},
	{literal: "_Toolbar {\r\n\tmargin-bottom: 1px;\r\n\tmargin-right: 2px;\r\n\tfloat: left;\r\n\t"},
	{choice: "ToolbarBackground"},
	{literal: "\r\n}\r\niframe."},
	{field: "ID"},
	{literal: "_iframe {\r\n\twidth:100%;\r\n\theight:100%;\r\n\tborder-right: 1 solid "},
	{field: "EditorBorderColorLightHtml"},
	{literal: ";\r\n\tborder-left: 1 solid "},
	{field: "EditorBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-top: 1 solid "},
	{field: "EditorBorderColorDarkHtml"},
	{literal: ";\r\n\tborder-bottom: 1 solid "},
	{field: "EditorBorderColorLightHtml"},
	{literal: ";\r\n\tframeBorder: 0;\r\n}\r\nbody.FTB {"},
}

// Original EditorStyles IL 1683..1931.
var linkDesktopFreeTextBoxEditorStylesScrollbar = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n\tscrollbar-3dlight-color: "},
	{field: "ScrollbarStyle.ThreeDLightColorHtml"},
	{literal: ";\r\n\tscrollbar-arrow-color: "},
	{field: "ScrollbarStyle.ArrowColorHtml"},
	{literal: ";\r\n\tscrollbar-base-color: "},
	{field: "ScrollbarStyle.BaseColorHtml"},
	{literal: ";\r\n\tscrollbar-darkshadow-color: "},
	{field: "ScrollbarStyle.DarkShadowColorHtml"},
	{literal: ";\r\n\tscrollbar-face-color: #"},
	{field: "ScrollbarStyle.FaceColorHtml"},
	{literal: ";\r\n\tscrollbar-highlight-color: "},
	{field: "ScrollbarStyle.HighlightColorHtml"},
	{literal: ";\r\n\tscrollbar-shadow-color: "},
	{field: "ScrollbarStyle.ShadowColorHtml"},
	{literal: ";\r\n\tscrollbar-track-color: "},
	{field: "ScrollbarStyle.TrackColorHtml"},
	{literal: ";"},
}

var linkDesktopFreeTextBoxCurlyScript = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n\tif (editor.event.keyCode == _QUOTE && editor.event.shiftKey && !"},
	{field: "ID"},
	{literal: "_HtmlMode) {\r\n\t\tvar sel = editor.document.selection;\r\n\t\tif (sel.type == 'Control') return;\r\n\t\tvar r = sel.createRange();\r\n\t\tvar before = FTB_CharBefore(r);\r\n\t\tvar after = FTB_CharAfter(r);\r\n\t\tvar r = sel.createRange();\r\n\r\n\t\tif (before == 'start') {\r\n\t\t\tr.pasteHTML(_OPENCURLY);\r\n\t\t\teditor.event.cancelBubble = true;\r\n\t\t\teditor.event.returnValue = false;\r\n\t\t\treturn false;\r\n\t\t} else if (before != ' ' && after == 'end') {\r\n\t\t\tr.pasteHTML(_CLOSECURLY);\r\n\t\t\teditor.event.cancelBubble = true;\r\n\t\t\teditor.event.returnValue = false;\r\n\t\t\treturn false;\r\n\t\t} else if (before == ' ' && after == 'end') {\r\n\t\t\tr.pasteHTML(_OPENCURLY);\r\n\t\t\teditor.event.cancelBubble = true;\r\n\t\t\teditor.event.returnValue = false;\r\n\t\t\treturn false;\r\n\t\t} else if (before != ' ' && after == ' ') {\r\n\t\t\tr.pasteHTML(_CLOSECURLY);\r\n\t\t\teditor.event.cancelBubble = true;\r\n\t\t\teditor.event.returnValue = false;\r\n\t\t\treturn false;\r\n\t\t} else {\r\n\t\t\tr.pasteHTML(_OPENCURLY);\r\n\t\t\teditor.event.cancelBubble = true;\r\n\t\t\teditor.event.returnValue = false;\r\n\t\t\treturn false;\r\n\t\t}\r\n\t}"},
}

var linkDesktopFreeTextBoxPasteDisabledScript = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n<script language=\"JavaScript\">\r\nfunction FTB_"},
	{field: "ID"},
	{literal: "_onPaste() {\r\n\talert('粘贴功能已被禁用。');\r\n\treturn false;\r\n}\r\n</script>"},
}

var linkDesktopFreeTextBoxPasteUnknownScript = []linkDesktopFreeTextBoxScriptPart{
	{literal: "\r\n<script language=\"JavaScript\">\r\nfunction FTB_"},
	{field: "ID"},
	{literal: "_onPaste() {}\r\n</script>"},
}
