package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

// These are the complete toolbar object fields, not Page/FTB ViewState bytes.
// Keep one layouts owner per application; each ToolbarItems getter creates a
// fresh item and dropdown Items list. SetupToolbars still runs after generation.
type LinkDesktopFreeTextBoxToolbarUnit struct {
	Type  int32
	Value float64
}

type LinkDesktopFreeTextBoxToolbarColor struct {
	Value             int64
	State, KnownColor int16
	Name              legacy.Text
}

type LinkDesktopFreeTextBoxToolbarItem struct {
	Title, Name, Function, CommandIdentifier, ScriptBlock, ScriptBlockBasic legacy.Text
	Visible                                                                 bool
	Width, Height                                                           LinkDesktopFreeTextBoxToolbarUnit
}

type LinkDesktopFreeTextBoxToolbarButton struct {
	LinkDesktopFreeTextBoxToolbarItem
	Href, Target    legacy.Text
	TitleVisible    bool
	ButtonTitleMode int32
}

type LinkDesktopFreeTextBoxToolbarDropdown struct {
	LinkDesktopFreeTextBoxToolbarItem
	Items *LinkDesktopFreeTextBoxToolbarDropdownItems
}

type LinkDesktopFreeTextBoxToolbarSeparator struct {
	LinkDesktopFreeTextBoxToolbarItem
}

type LinkDesktopFreeTextBoxToolbarListItem struct {
	Name, Value legacy.Text
	BackColor   LinkDesktopFreeTextBoxToolbarColor
}

type LinkDesktopFreeTextBoxToolbarDropdownItems struct{ Values []any }
type LinkDesktopFreeTextBoxToolbarItems struct{ Values []any }
type LinkDesktopFreeTextBoxToolbarList struct {
	Values []*LinkDesktopFreeTextBoxToolbar
}

type LinkDesktopFreeTextBoxToolbar struct {
	Name              legacy.Text
	Moveable, Visible bool
	Items             *LinkDesktopFreeTextBoxToolbarItems
}

type LinkDesktopFreeTextBoxToolbarLayouts struct{ Default, Alternate, EnableAll, Minimal legacy.Text }

type linkDesktopFreeTextBoxToolbarItemTemplate struct {
	kind, title, name, function, command, script string
	titleMode                                    int32
}

func newLinkDesktopFreeTextBoxToolbarBaseItem() LinkDesktopFreeTextBoxToolbarItem {
	return LinkDesktopFreeTextBoxToolbarItem{
		Title: legacy.Text{}, Name: legacy.Text{}, Function: legacy.Text{}, CommandIdentifier: legacy.Text{},
		ScriptBlock: legacy.Text{}, ScriptBlockBasic: legacy.Text{}, Visible: true,
		Width: LinkDesktopFreeTextBoxToolbarUnit{Type: 1, Value: 21}, Height: LinkDesktopFreeTextBoxToolbarUnit{Type: 1, Value: 20},
	}
}

func NewLinkDesktopFreeTextBoxToolbar(name legacy.Text) *LinkDesktopFreeTextBoxToolbar {
	return &LinkDesktopFreeTextBoxToolbar{Name: cloneLinkDesktopAddUserSaveText(name), Visible: true, Items: &LinkDesktopFreeTextBoxToolbarItems{Values: []any{}}}
}

func NewLinkDesktopFreeTextBoxToolbarListItem(name, value legacy.Text, color LinkDesktopFreeTextBoxToolbarColor) *LinkDesktopFreeTextBoxToolbarListItem {
	color.Name = cloneLinkDesktopAddUserSaveText(color.Name)
	return &LinkDesktopFreeTextBoxToolbarListItem{Name: cloneLinkDesktopAddUserSaveText(name), Value: cloneLinkDesktopAddUserSaveText(value), BackColor: color}
}

// The canonical name identifies the original ToolbarItems.get_* member. Unknown
// layout tokens are handled by ToolbarItemFromString below, not this constructor.
func NewLinkDesktopFreeTextBoxToolbarItem(canonical string) (any, bool) {
	if canonical == "Separator" {
		return &LinkDesktopFreeTextBoxToolbarSeparator{newLinkDesktopFreeTextBoxToolbarBaseItem()}, true
	}
	template, exists := linkDesktopFreeTextBoxToolbarItemTemplates[canonical]
	if !exists {
		return nil, false
	}
	base := newLinkDesktopFreeTextBoxToolbarBaseItem()
	base.Title, base.Name, base.Function = legacy.TextFromString(template.title), legacy.TextFromString(template.name), legacy.TextFromString(template.function)
	base.CommandIdentifier, base.ScriptBlock = legacy.TextFromString(template.command), legacy.TextFromString(template.script)
	if template.kind == "button" {
		return &LinkDesktopFreeTextBoxToolbarButton{LinkDesktopFreeTextBoxToolbarItem: base, Href: legacy.Text{}, Target: legacy.Text{}, ButtonTitleMode: template.titleMode}, true
	}
	return &LinkDesktopFreeTextBoxToolbarDropdown{LinkDesktopFreeTextBoxToolbarItem: base, Items: &LinkDesktopFreeTextBoxToolbarDropdownItems{Values: []any{}}}, true
}

type LinkDesktopFreeTextBoxToolbarGeneratorSteps struct {
	StringReplace func(value, old, replacement legacy.Text) (legacy.Text, error)
	StringToLower func(legacy.Text) (legacy.Text, error)
	StringSplit   func(legacy.Text, []uint16) ([]legacy.Text, error)
	Int32ToString func(int32) (legacy.Text, error)
	NewList       func() (*LinkDesktopFreeTextBoxToolbarList, error)
	NewToolbar    func(legacy.Text) (*LinkDesktopFreeTextBoxToolbar, error)
	NewItem       func(canonical string) (any, error)
	AddItem       func(*LinkDesktopFreeTextBoxToolbarItems, any) error
	AddToolbar    func(*LinkDesktopFreeTextBoxToolbarList, *LinkDesktopFreeTextBoxToolbar) error
	// Only original CLR exceptions enter the original catch. Adapter/configuration
	// failures remain errors. ToString/new Exception failures occur outside its try.
	ExceptionToString func(error) (description legacy.Text, caught bool, failure error)
	NewException      func(message legacy.Text) error
}

func LinkDesktopFreeTextBoxToolbarItemFromString(p LinkDesktopFreeTextBoxToolbarGeneratorSteps, token legacy.Text) (any, error) {
	if p.StringToLower == nil {
		return nil, linkDesktopFreeTextBoxPending("ToolbarItemFromString String.ToLower")
	}
	normalized, err := p.StringToLower(token)
	if err != nil {
		return nil, err
	}
	canonical := "Separator"
	// Native Hashtable keys are ordinal UTF16. No trimming, alias repair, or
	// removal of unknown/empty tokens is performed.
	for key, name := range linkDesktopFreeTextBoxToolbarTokenNames {
		if slices.Equal(normalized, legacy.TextFromString(key)) {
			canonical = name
			break
		}
	}
	if p.NewItem != nil {
		return p.NewItem(canonical)
	}
	item, exists := NewLinkDesktopFreeTextBoxToolbarItem(canonical)
	if !exists {
		return nil, linkDesktopFreeTextBoxPending("ToolbarItems." + canonical)
	}
	return item, nil
}

func LinkDesktopFreeTextBoxToolbarsFromString(p LinkDesktopFreeTextBoxToolbarGeneratorSteps, layout legacy.Text) (*LinkDesktopFreeTextBoxToolbarList, error) {
	// Original RVA14956: list construction is before the catch's try_offset=6.
	var list *LinkDesktopFreeTextBoxToolbarList
	if p.NewList != nil {
		var err error
		list, err = p.NewList()
		if err != nil {
			return nil, err
		}
	} else {
		list = &LinkDesktopFreeTextBoxToolbarList{Values: []*LinkDesktopFreeTextBoxToolbar{}}
	}
	parse := func() error {
		if p.StringReplace == nil {
			return linkDesktopFreeTextBoxPending("ToolbarsFromString String.Replace")
		}
		var err error
		for _, pair := range [][2]string{{" ", ""}, {";", ",;,"}, {",,", ","}} {
			layout, err = p.StringReplace(layout, legacy.TextFromString(pair[0]), legacy.TextFromString(pair[1]))
			if err != nil {
				return err
			}
		}
		if p.StringToLower == nil {
			return linkDesktopFreeTextBoxPending("ToolbarsFromString String.ToLower")
		}
		layout, err = p.StringToLower(layout)
		if err != nil {
			return err
		}
		if p.StringSplit == nil {
			return linkDesktopFreeTextBoxPending("ToolbarsFromString String.Split")
		}
		groups, err := p.StringSplit(layout, []uint16{'|'})
		if err != nil {
			return err
		}
		for index, group := range groups {
			if p.Int32ToString == nil {
				return linkDesktopFreeTextBoxPending("ToolbarsFromString Int32.ToString")
			}
			number, err := p.Int32ToString(int32(index))
			if err != nil {
				return err
			}
			name := append(legacy.TextFromString("Toolbar"), number...)
			var toolbar *LinkDesktopFreeTextBoxToolbar
			if p.NewToolbar != nil {
				toolbar, err = p.NewToolbar(name)
				if err != nil {
					return err
				}
			} else {
				toolbar = NewLinkDesktopFreeTextBoxToolbar(name)
			}
			tokens, err := p.StringSplit(group, []uint16{','})
			if err != nil {
				return err
			}
			for _, token := range tokens {
				// The original receiver (toolbar.Items field) is read before the
				// item factory runs; preserve it even if that factory mutates Items.
				if toolbar == nil {
					return linkDesktopAddUserSaveNull("Toolbar.Items")
				}
				items := toolbar.Items
				item, err := LinkDesktopFreeTextBoxToolbarItemFromString(p, token)
				if err != nil {
					return err
				}
				if p.AddItem != nil {
					err = p.AddItem(items, item)
				} else if items == nil {
					err = linkDesktopAddUserSaveNull("ToolbarItemsList.Add")
				} else {
					items.Values = append(items.Values, item)
				}
				if err != nil {
					return err
				}
			}
			if p.AddToolbar != nil {
				err = p.AddToolbar(list, toolbar)
			} else if list == nil {
				err = linkDesktopAddUserSaveNull("ToolbarList.Add")
			} else {
				list.Values = append(list.Values, toolbar)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	err := parse()
	if err == nil {
		return list, nil
	}
	if errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		return nil, err
	}
	if p.ExceptionToString == nil {
		return nil, linkDesktopFreeTextBoxPending("ToolbarsFromString original catch Exception.ToString")
	}
	description, caught, failure := p.ExceptionToString(err)
	if failure != nil {
		return nil, failure
	}
	if !caught {
		return nil, err
	}
	message := append(legacy.TextFromString("Invalid ToolbarLayout -> "), description...)
	if p.NewException == nil {
		return nil, linkDesktopFreeTextBoxPending("ToolbarsFromString new System.Exception")
	}
	wrapped := p.NewException(message)
	if wrapped == nil {
		return nil, linkDesktopFreeTextBoxPending("ToolbarsFromString exception adapter returned nil")
	}
	return nil, wrapped
}

type LinkDesktopFreeTextBoxToolbarSetupSteps struct {
	Toolbars       func() (*LinkDesktopFreeTextBoxToolbarList, error)
	Count          func(*LinkDesktopFreeTextBoxToolbarList) (int32, error)
	ToolbarLayout  func() (legacy.Text, error)
	AutoConfigure  func() (int32, error)
	DefaultLayouts func() (*LinkDesktopFreeTextBoxToolbarLayouts, error)
	Generate       func(legacy.Text) (*LinkDesktopFreeTextBoxToolbarList, error)
	SetToolbars    func(*LinkDesktopFreeTextBoxToolbarList) error
	ToolbarType    func() (int32, error)
	SetButtonPath  func(legacy.Text) error
}

func InitializeLinkDesktopFreeTextBoxToolbars(p LinkDesktopFreeTextBoxToolbarSetupSteps) error {
	if p.Toolbars == nil || p.Count == nil {
		return linkDesktopFreeTextBoxPending("InitializeToolbars Toolbars/Count")
	}
	list, err := p.Toolbars()
	if err != nil {
		return err
	}
	count, err := p.Count(list)
	if err != nil || count > 0 {
		return err
	}
	if p.ToolbarLayout == nil {
		return linkDesktopFreeTextBoxPending("InitializeToolbars ToolbarLayout")
	}
	layout, err := p.ToolbarLayout()
	if err != nil {
		return err
	}
	if layout == nil || len(layout) != 0 {
		layout, err = p.ToolbarLayout()
		if err != nil {
			return err
		}
	} else {
		if p.AutoConfigure == nil {
			return linkDesktopFreeTextBoxPending("InitializeToolbars AutoConfigure")
		}
		mode, err := p.AutoConfigure()
		if err != nil {
			return err
		}
		if p.DefaultLayouts == nil {
			return linkDesktopFreeTextBoxPending("ToolbarGenerator static layouts owner")
		}
		defaults, err := p.DefaultLayouts()
		if err != nil {
			return err
		}
		if defaults == nil {
			return linkDesktopFreeTextBoxPending("ToolbarGenerator static layouts owner is nil")
		}
		switch mode {
		case 1:
			layout = defaults.Minimal
		case 2:
			layout = defaults.EnableAll
		case 3:
			layout = defaults.Alternate
		default:
			layout = defaults.Default
		}
	}
	if p.Generate == nil {
		return linkDesktopFreeTextBoxPending("ToolbarGenerator.ToolbarsFromString")
	}
	generated, err := p.Generate(layout)
	if err != nil {
		return err
	}
	if p.SetToolbars == nil {
		return linkDesktopFreeTextBoxPending("InitializeToolbars Toolbars field assignment")
	}
	return p.SetToolbars(generated)
}

func SetLinkDesktopFreeTextBoxButtonPath(p LinkDesktopFreeTextBoxToolbarSetupSteps) error {
	if p.ToolbarType == nil {
		return linkDesktopFreeTextBoxPending("SetButtonPath ToolbarType")
	}
	mode, err := p.ToolbarType()
	if err != nil {
		return err
	}
	path := "/images/ftb/office2003/"
	if mode == 0 {
		path = "/images/ftb/officeXP/"
	} else if mode == 1 {
		path = "/images/ftb/office2000/"
	}
	if p.SetButtonPath == nil {
		return linkDesktopFreeTextBoxPending("set_ButtonPath")
	}
	return p.SetButtonPath(legacy.TextFromString(path))
}

var linkDesktopFreeTextBoxToolbarItemTemplates = map[string]linkDesktopFreeTextBoxToolbarItemTemplate{
	"ieSpellCheck":           {kind: "button", title: "\u62fc\u5199\u68c0\u67e5", name: "SpellCheck", function: "FTB_ieSpellCheck", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_ieSpellCheck(editor,htmlmode) {\r\n    if (htmlmode) return;\r\n\ttry {\r\n\t\tvar tspell = new ActiveXObject('ieSpell.ieSpellExtension');\r\n\t\ttspell.CheckAllLinkedDocuments(window.document);\r\n\t} catch (err){\r\n\t\tif (window.confirm('\u8fdb\u884c\u62fc\u5199\u68c0\u67e5\u9700\u8981\u5b89\u88c5 ieSpell \u63d2\u4ef6\uff0c\u60a8\u8981\u5b89\u88c5\u5417\uff1f')){window.open('http://www.iespell.com/download.php');};\r\n\t};\r\n}\r\n</script>", titleMode: 0},
	"Save":                   {kind: "button", title: "\u4fdd\u5b58", name: "Save", function: "FTB_Save_CLIENTID", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Save_CLIENTID(editor,htmlmode) { \r\n\tFTB_CopyHtmlToHidden(editor,document.getElementById('CLIENTID'),htmlmode);\t\r\n\t<POSTBACK>Save</POSTBACK>\r\n}\r\n</script>", titleMode: 0},
	"Bold":                   {kind: "button", title: "\u7c97\u4f53", name: "bold", function: "FTB_Bold", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Bold(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'bold'); \r\n}\r\n</script>", titleMode: 0},
	"Italic":                 {kind: "button", title: "\u659c\u4f53", name: "italic", function: "FTB_Italic", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Italic(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'italic'); \r\n}\r\n</script>", titleMode: 0},
	"Underline":              {kind: "button", title: "\u4e0b\u5212\u7ebf", name: "underline", function: "FTB_Underline", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Underline(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'underline'); \r\n}\r\n</script>", titleMode: 0},
	"Strikethrough":          {kind: "button", title: "\u5220\u9664\u7ebf", name: "strikethrough", function: "FTB_Strikethrough", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Strikethrough(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'strikethrough'); \r\n}\r\n</script>", titleMode: 0},
	"Superscript":            {kind: "button", title: "\u4e0a\u6807", name: "superscript", function: "FTB_Superscript", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Superscript(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'superscript'); \r\n}\r\n</script>", titleMode: 0},
	"Subscript":              {kind: "button", title: "\u4e0b\u6807", name: "subscript", function: "FTB_Subscript", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Subscript(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'subscript'); \r\n}\r\n</script>", titleMode: 0},
	"RemoveFormat":           {kind: "button", title: "\u5220\u9664\u683c\u5f0f", name: "removeformat", function: "FTB_RemoveFormat", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_RemoveFormat(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'removeFormat'); \r\n}\r\n</script>", titleMode: 0},
	"FontForeColorPicker":    {kind: "button", title: "\u5b57\u4f53\u989c\u8272", name: "fontforecolorpicker", function: "FTB_ForeColorPicker", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_ForeColorPicker(editor,htmlmode) {\r\n\tif (htmlmode) return;\r\n\tscript = FTB_HelperFilesPath + 'ftb.colorpicker.aspx';\r\n\tif (FTB_HelperFilesParameters != '') script += '?' + FTB_HelperFilesParameters\r\n\tcolor = showModalDialog(script,window,'dialogWidth:210px;dialogHeight:170px;status:0;scroll:0;help:0;');\r\n\teditor.document.execCommand('forecolor','',color);\r\n}\r\n</script>", titleMode: 0},
	"FontBackColorPicker":    {kind: "button", title: "\u80cc\u666f\u8272", name: "fontbackcolorpicker", function: "FTB_BackColorPicker", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_BackColorPicker(editor,htmlmode) {\r\n\tif (htmlmode) return;\r\n\tscript = FTB_HelperFilesPath + 'ftb.colorpicker.aspx';\r\n\tif (FTB_HelperFilesParameters != '') script += '?' + FTB_HelperFilesParameters\r\n\tcolor = showModalDialog(script,window,'dialogWidth:210px;dialogHeight:170px;status:0;scroll:0;help:0;');\r\n\teditor.document.execCommand('backcolor','',color);\r\n}\r\n</script>", titleMode: 0},
	"JustifyLeft":            {kind: "button", title: "\u5de6\u5bf9\u9f50", name: "justifyleft", function: "FTB_JustifyLeft", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_JustifyLeft(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'justifyleft'); \r\n}\r\n</script>", titleMode: 0},
	"JustifyRight":           {kind: "button", title: "\u53f3\u5bf9\u9f50", name: "justifyright", function: "FTB_JustifyRight", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_JustifyRight(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'justifyright'); \r\n}\r\n</script>", titleMode: 0},
	"JustifyCenter":          {kind: "button", title: "\u5c45\u4e2d\u5bf9\u9f50", name: "justifycenter", function: "FTB_JustifyCenter", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_JustifyCenter(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'justifycenter'); \r\n}\r\n</script>", titleMode: 0},
	"JustifyFull":            {kind: "button", title: "\u4e24\u7aef\u5bf9\u9f50", name: "justifyfull", function: "FTB_JustifyFull", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_JustifyFull(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'justifyfull'); \r\n}\r\n</script>", titleMode: 0},
	"BulletedList":           {kind: "button", title: "\u9879\u76ee\u7b26\u53f7\u5217\u8868", name: "bullets", function: "FTB_BulletedList", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_BulletedList(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'insertunorderedlist'); \r\n}\r\n</script>", titleMode: 0},
	"NumberedList":           {kind: "button", title: "\u6570\u5b57\u9879\u76ee\u5217\u8868", name: "numberedlist", function: "FTB_NumberedList", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_NumberedList(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'insertorderedlist'); \r\n}\r\n</script>", titleMode: 0},
	"Indent":                 {kind: "button", title: "\u589e\u52a0\u7f29\u8fdb", name: "indent", function: "FTB_Indent", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Indent(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'indent'); \r\n}\r\n</script>", titleMode: 0},
	"Outdent":                {kind: "button", title: "\u51cf\u5c11\u7f29\u8fdb", name: "outdent", function: "FTB_Outdent", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Outdent(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'outdent'); \r\n}\r\n</script>", titleMode: 0},
	"Cut":                    {kind: "button", title: "\u526a\u5207", name: "cut", function: "FTB_Cut", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Cut(editor,htmlmode) {\r\n\teditor.focus();\r\n\teditor.document.execCommand('cut','',null);\r\n}\r\n</script>", titleMode: 0},
	"Copy":                   {kind: "button", title: "\u590d\u5236", name: "copy", function: "FTB_Copy", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Copy(editor,htmlmode) {\r\n\teditor.focus();\r\n\teditor.document.execCommand('copy','',null);\r\n}\r\n</script>", titleMode: 0},
	"Paste":                  {kind: "button", title: "\u7c98\u8d34", name: "paste", function: "FTB_Paste", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Paste(editor,htmlmode) {\r\n\teditor.focus();\r\n\teditor.document.execCommand('paste','',null);\r\n}\r\n</script>", titleMode: 0},
	"Undo":                   {kind: "button", title: "\u64a4\u9500", name: "undo", function: "FTB_Undo", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Undo(editor,htmlmode) {\r\n\teditor.focus();\r\n\teditor.document.execCommand('undo','',null);\r\n}\r\n</script>", titleMode: 0},
	"Redo":                   {kind: "button", title: "\u91cd\u505a", name: "redo", function: "FTB_Redo", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Redo(editor,htmlmode) {\r\n\teditor.focus();\r\n \teditor.document.execCommand('redo','',null);\r\n}\r\n</script>", titleMode: 0},
	"Print":                  {kind: "button", title: "\u6253\u5370", name: "print", function: "FTB_Print", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Print(editor,htmlmode) { \r\n\teditor.document.execCommand('print','',null); \r\n}\r\n</script>", titleMode: 0},
	"ChangeCase":             {kind: "button", title: "\u66f4\u6539\u5927\u5c0f\u5199", name: "changecase", function: "FTB_ChangeCase", command: "", script: "<script language=\"JavaScript\">\r\nvar changetype = 0;\r\nfunction FTB_ChangeCase(editor,htmlmode) {\r\n\tsel = editor.document.selection.createRange();\r\n\ttxt = sel.htmlText;\r\n\r\n\tsplitwords = txt.split(\" \");\r\n\tvar f = '';\r\n\r\n\tfor (var i=0; i<splitwords.length;i++) {\r\n\t\t//alert('changing: ' + splitwords[i]);\r\n\t\tswitch (changetype) {\r\n\t\t\tcase 0:\r\n\t\t\t\tf += splitwords[i].toUpperCase();\r\n\t\t\t\tbreak;\r\n\t\t\tcase 1:\r\n\t\t\t\tf += splitwords[i].toLowerCase();\r\n\t\t\t\tbreak;\r\n\t\t\tcase 2:\r\n\t\t\t\ttot = splitwords[i].length;\r\n\t\t\t\tif (tot > 1) {\r\n\t\t\t\t\t//alert(splitwords[i].substring(1,2).toLowerCase());\r\n\t\t\t\t\tf += splitwords[i].substring(0,1).toUpperCase() + splitwords[i].substring(1,splitwords[i].length).toLowerCase();\r\n\t\t\t\t} else {\r\n\t\t\t\t\tf += splitwords[i].toUpperCase();\r\n\t\t\t\t}\r\n\t\t\t\tbreak;\r\n\t\t}\r\n\t\tif (i <(splitwords.length-1)) f += \" \";\r\n\t}\r\n\tsel.pasteHTML(f);\r\n\tsel = editor.document.selection.createRange();\r\n\tsel.findText(f);\r\n\tsel.select();\r\n\r\n\t//editor.focus();\r\n\r\n\tchangetype++;\r\n\tif (changetype > 2) changetype = 0;\r\n}\r\n\t\t}\r\n</script>", titleMode: 0},
	"Delete":                 {kind: "button", title: "\u6e05\u7a7a", name: "delete", function: "FTB_Delete", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Delete(editor,htmlmode) {\r\n\tif (confirm('\u786e\u5b9e\u8981\u5220\u9664\u7f16\u8f91\u5668\u4e2d\u6240\u6709\u7684\u6587\u5b57\u548c HTML \u4ee3\u7801\u5417\uff1f')) {\t\r\n\t\teditor.document.body.innerHTML = '';\r\n\t\teditor.document.body.innerText = '';\r\n\t}\r\n\teditor.focus();\r\n}\r\n</script>", titleMode: 0},
	"CreateLink":             {kind: "button", title: "\u63d2\u5165\u8d85\u94fe\u63a5", name: "createlink", function: "FTB_CreateLink", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_CreateLink(editor,htmlmode) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n    editor.document.execCommand('createlink','1',null);\r\n}\r\n</script>", titleMode: 0},
	"Unlink":                 {kind: "button", title: "\u53bb\u9664\u8d85\u94fe\u63a5", name: "unlink", function: "FTB_Unlink", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_Unlink(editor,htmlmode) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n    editor.document.execCommand('unlink','1',null);\r\n}\r\n</script>", titleMode: 0},
	"InsertImage":            {kind: "button", title: "\u63d2\u5165\u56fe\u7247", name: "insertimage", function: "FTB_InsertImage", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_InsertImage(editor,htmlmode) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\teditor.document.execCommand('insertimage',1,'');\r\n}\r\n</script>", titleMode: 0},
	"InsertImageFromGallery": {kind: "button", title: "\u63d2\u5165\u56fe\u7247\uff08\u6765\u81ea\u56fe\u7247\u5e93\uff09", name: "insertimagefromgallery", function: "FTB_InsertImageFromGallery_CLIENTID", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_InsertImageFromGallery_CLIENTID(editor,htmlmode) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\r\n\tobj = FTB_GetRangeReference(editor);\r\n\tif (obj.tagName == 'IMG') {\r\n\t\teditor.document.execCommand('insertimage',1,'');\r\n\t\treturn;\r\n\t}\r\n\r\n\tvar folder = 'IMAGEGALLERYPATH';\r\n\tvar galleryscript = FTB_HelperFilesPath + 'ftb.imagegallery.aspx?rif='+folder+'&cif='+folder;\r\n\tif (FTB_HelperFilesParameters != '') galleryscript += '&' + FTB_HelperFilesParameters;\r\n\timgArr = showModalDialog(galleryscript,window,'dialogWidth:560px; dialogHeight:500px;help:0;status:0;resizeable:1;');\r\n\r\n\tif (imgArr != null) {\r\n\t\timagestring = '<IMG SRC=\"' + imgArr['filename'] + '\" HEIGHT=' + imgArr['height'] + ' WIDTH=' + imgArr['width'] + ' BORDER=0>';\r\n\t\tsel = editor.document.selection.createRange();\r\n\t\tsel.pasteHTML(imagestring);\r\n\t} else {\r\n\t\t//alert(\"\u60a8\u6ca1\u6709\u9009\u62e9\u56fe\u7247\u3002\");\r\n\t}\r\n}\r\n</script>", titleMode: 0},
	"InsertRule":             {kind: "button", title: "\u63d2\u5165\u6c34\u5e73\u7ebf", name: "insertrule", function: "FTB_InsertRule", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_InsertRule(editor,htmlmode) { \r\n\tFTB_Format(editor,htmlmode,'inserthorizontalrule'); \r\n}\r\n</script>", titleMode: 0},
	"InsertDate":             {kind: "button", title: "\u63d2\u5165\u65e5\u671f", name: "insertdate", function: "FTB_InsertDate", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_InsertDate(editor,htmlmode) {\r\n\teditor.focus();\r\n\tvar d = new Date();\r\n\tsel = editor.document.selection.createRange();\r\n\tsel.pasteHTML(d.toLocaleDateString());\r\n}\r\n</script>", titleMode: 1},
	"InsertTime":             {kind: "button", title: "\u63d2\u5165\u65f6\u95f4", name: "inserttime", function: "FTB_InsertTime", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_InsertTime(editor,htmlmode) {\r\n\teditor.focus();\r\n\tvar d = new Date();\r\n\tsel = editor.document.selection.createRange();\r\n\tsel.pasteHTML(d.toLocaleTimeString());\r\n}\r\n</script>", titleMode: 1},
	"WordCount":              {kind: "button", title: "\u5b57\u6570\u7edf\u8ba1", name: "wordcount", function: "FTB_WordCount", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_WordCount(editor,htmlmode) {\r\n    if (htmlmode) return;\r\n    var iSumWords = 0;\r\n    var rng = editor.document.body.createTextRange();\r\n    rng.collapse(true);\r\n    while(rng.move(\"word\",1)) {\r\n\t    iSumWords++;\r\n    }\r\n    alert(\"\u5927\u7ea6  \" + iSumWords + \" \u5b57\");\r\n}\r\n</script>", titleMode: 1},
	"WordClean":              {kind: "button", title: "\u6e05\u9664 Word \u683c\u5f0f", name: "wordclean", function: "FTB_WordClean", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_WordClean(editor,htmlmode) {\r\n\teditor.focus();\r\n\t// 0bject based cleaning\r\n\tvar body = editor.document.body;\r\n\tfor (var index = 0; index < body.all.length; index++) {\r\n\t\ttag = body.all[index];\r\n\t\t//if (tag.Attribute[\"className\"].indexOf(\"mso\") > -1)\r\n\t\ttag.removeAttribute(\"className\",\"\",0);\r\n\t\ttag.removeAttribute(\"style\",\"\",0);\r\n\t}\r\n\r\n\t// Regex based cleaning\r\n\tvar html = editor.document.body.innerHTML;\r\n\thtml = html.replace(/<o:p>&nbsp;<\\/o:p>/g, \"\");\r\n\thtml = html.replace(/o:/g, \"\");\r\n\thtml = html.replace(/<st1:.*?>/g, \"\");\r\n\r\n\t// Final clean up of empty tags\r\n\thtml = html.replace(/<font>/g, \"\");\r\n\thtml = html.replace(/<span>/g, \"\");\r\n\t\r\n\teditor.document.body.innerHTML = html;\r\n\r\n}\r\n</script>", titleMode: 0},
	"InsertTable":            {kind: "button", title: "\u63d2\u5165\u8868\u683c", name: "inserttable", function: "FTB_InsertTable", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_InsertTable(editor,htmlmode) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\r\n\tvar tablescript = FTB_HelperFilesPath + 'ftb.inserttable.aspx';\r\n\tif (FTB_HelperFilesParameters != '') tablescript += '?' + FTB_HelperFilesParameters;\r\n\ttableArr = showModalDialog(tablescript,window,'dialogWidth:350px; dialogHeight:210px;help:0;status:0;resizeable:1;');\r\n\r\n\tif (tableArr != null) {\r\n\t\tvar newTable = editor.document.createElement('TABLE');\r\n\t\tfor(y=0; y<tableArr['rows']; y++) {\r\n\t\t\tvar newRow = newTable.insertRow();\r\n\t\t\tfor(x=0; x<tableArr['cols']; x++) {\r\n\t\t\t\tvar newCell = newRow.insertCell();\t\t\t\t\r\n\t\t\t\tif (tableArr['valigncells'] != \"\") {\r\n\t\t\t\t\tnewCell.valign = tableArr['valigncells'];\r\n\t\t\t\t}\r\n\t\t\t\tif (tableArr['haligncells'] != \"\") {\r\n\t\t\t\t\tnewCell.align = tableArr['haligncells'];\r\n\t\t\t\t}\t\t\t\t\r\n\t\t\t\tif (tableArr['percentcols'] == true) {\t\t\t\t\t\r\n\t\t\t\t\tnewCell.width = Math.round((1 / tableArr['cols']) * 100) + \"%\";\r\n\t\t\t\t}\t\t\t\t\t\r\n\t\t\t}\r\n\t\t}\r\n\t\tnewTable.border = tableArr['border'];\r\n\t\tnewTable.cellspacing = tableArr['cellspacing'];\r\n\t\tnewTable.cellpadding = tableArr['cellpadding'];\t\t\r\n\t\tif (tableArr['width'] != \"\") newTable.width = tableArr['width'];\r\n\t\tif (tableArr['height'] != \"\") newTable.height = tableArr['height'];\r\n\r\n\t\tif (editor.document.selection.type=='Control') {\r\n\t\t\tsel.pasteHTML(newTable.outerHTML);\r\n\t\t} else {\r\n\t\t\tsel = editor.document.selection.createRange();\r\n\t\t\tsel.pasteHTML(newTable.outerHTML);\r\n\t\t}\r\n\t} else {\r\n\t\t//alert(\"You did not select an image\");\r\n\t}\r\n}\r\n</script>", titleMode: 0},
	"FontFacesMenu":          {kind: "dropdown", title: "\u5b57\u4f53", name: "FontFacesMenu", function: "FTB_SetFontFace", command: "fontname", script: "<script language=\"JavaScript\">\r\nfunction FTB_SetFontFace(editor,htmlmode,name,value) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\teditor.document.execCommand('fontname','',value);\r\n}\r\n</script>", titleMode: 0},
	"FontSizesMenu":          {kind: "dropdown", title: "\u5b57\u53f7", name: "FontSizesMenu", function: "FTB_SetFontSize", command: "fontsize", script: "<script language=\"JavaScript\">\r\nfunction FTB_SetFontSize(editor,htmlmode,name,value) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\teditor.document.execCommand('fontsize','',value);\r\n}\r\n</script>", titleMode: 0},
	"FontForeColorsMenu":     {kind: "dropdown", title: "\u5b57\u4f53\u989c\u8272", name: "FontForeColorsMenu", function: "FTB_SetFontForeColor", command: "forecolor", script: "<script language=\"JavaScript\">\r\nfunction FTB_SetFontForeColor(editor,htmlmode,name,value) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\teditor.document.execCommand('forecolor','',value);\r\n}\r\n</script>", titleMode: 0},
	"FontBackColorsMenu":     {kind: "dropdown", title: "\u80cc\u666f\u989c\u8272", name: "FontBackColorsMenu", function: "FTB_SetFontBackColor", command: "backcolor", script: "<script language=\"JavaScript\">\r\nfunction FTB_SetFontBackColor(editor,htmlmode,name,value) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\teditor.document.execCommand('backcolor','',value);\r\n}\r\n</script>", titleMode: 0},
	"StyleMenu":              {kind: "dropdown", title: "\u6837\u5f0f", name: "StyleMenu", function: "FTB_SetStyle", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_SetStyle(editor,htmlmode,name,value) {\r\n\tif (htmlmode) return;\r\n\tif (value != '') {\r\n\t\teditor.focus();\r\n\t\teditor.document.execCommand('removeFormat');\r\n\t\teditor.document.execCommand('formatBlock','','Normal');\r\n\t\tsel = editor.document.selection.createRange();\r\n\t\thtml = '<span class=\\'' + value + '\\'>' + sel.htmlText + '</span>';\r\n\t\tsel.pasteHTML(html);\r\n\t}\r\n}\r\n</script>", titleMode: 0},
	"InsertHtmlMenu":         {kind: "dropdown", title: "\u63d2\u5165 HTML", name: "InsertHtmlMenu", function: "FTB_InsertHtml", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_InsertHtml(editor,htmlmode,name,value) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\tsel = editor.document.selection.createRange();\r\n\tsel.pasteHTML(value);\r\n}\r\n</script>", titleMode: 0},
	"SymbolsMenu":            {kind: "dropdown", title: "\u63d2\u5165\u7b26\u53f7", name: "SymbolsMenu", function: "FTB_InsertSymbol", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_InsertSymbol(editor,htmlmode,name,value) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\tsel = editor.document.selection.createRange();\r\n\tsel.pasteHTML(value);\r\n}\r\n</script>", titleMode: 0},
	"ParagraphMenu":          {kind: "dropdown", title: "\u6bb5\u843d\u683c\u5f0f", name: "ParagraphMenu", function: "FTB_SetParagraph", command: "", script: "<script language=\"JavaScript\">\r\nfunction FTB_SetParagraph(editor,htmlmode,name,value) {\r\n\tif (htmlmode) return;\r\n\teditor.focus();\r\n\tif (value == '<body>') {\r\n\t\teditor.document.execCommand('formatBlock','','Normal');\r\n\t\teditor.document.execCommand('removeFormat');\r\n\t\treturn;\r\n\t}\r\n\teditor.document.execCommand('formatBlock','',value);\r\n}\r\n</script>", titleMode: 0},
}

var linkDesktopFreeTextBoxToolbarTokenNames = map[string]string{
	"iespellcheck":           "ieSpellCheck",
	"save":                   "Save",
	"bold":                   "Bold",
	"italic":                 "Italic",
	"underline":              "Underline",
	"strikethrough":          "Strikethrough",
	"superscript":            "Superscript",
	"subscript":              "Subscript",
	"removeformat":           "RemoveFormat",
	"fontforecolorpicker":    "FontForeColorPicker",
	"fontbackcolorpicker":    "FontBackColorPicker",
	"justifyleft":            "JustifyLeft",
	"justifycenter":          "JustifyCenter",
	"justifyright":           "JustifyRight",
	"justifyfull":            "JustifyFull",
	"bulletedlist":           "BulletedList",
	"numberedlist":           "NumberedList",
	"indent":                 "Indent",
	"outdent":                "Outdent",
	"cut":                    "Cut",
	"copy":                   "Copy",
	"paste":                  "Paste",
	"delete":                 "Delete",
	"undo":                   "Undo",
	"redo":                   "Redo",
	"print":                  "Print",
	"changecase":             "ChangeCase",
	"createlink":             "CreateLink",
	"unlink":                 "Unlink",
	"insertimagefromgallery": "InsertImageFromGallery",
	"insertimage":            "InsertImage",
	"insertrule":             "InsertRule",
	"insertdate":             "InsertDate",
	"inserttime":             "InsertTime",
	"wordcount":              "WordCount",
	"fontfacesmenu":          "FontFacesMenu",
	"fontsizesmenu":          "FontSizesMenu",
	"fontforecolorsmenu":     "FontForeColorsMenu",
	"fontbackcolorsmenu":     "FontBackColorsMenu",
	"stylemenu":              "StyleMenu",
	"inserthtmlmenu":         "InsertHtmlMenu",
	"symbolsmenu":            "SymbolsMenu",
	"paragraphmenu":          "ParagraphMenu",
	"inserttable":            "InsertTable",
	"wordclean":              "WordClean",
}

func NewLinkDesktopFreeTextBoxToolbarLayouts() *LinkDesktopFreeTextBoxToolbarLayouts {
	return &LinkDesktopFreeTextBoxToolbarLayouts{
		Default:   legacy.TextFromString("Bold,Italic,Underline,Strikethrough;Superscript,Subscript,RemoveFormat|FontFacesMenu,FontSizesMenu,FontForeColorsMenu|JustifyLeft,JustifyRight,JustifyCenter,JustifyFull;BulletedList,NumberedList,Indent,Outdent;CreateLink,Unlink,InsertImageFromGallery,InsertTable,InsertRule|Cut,Copy,Paste;Undo,Redo,Print,ieSpellCheck"),
		Alternate: legacy.TextFromString("Save,Print,Undo,Redo,WordClean,InsertTable|ParagraphMenu,FontFacesMenu,FontSizesMenu,FontForeColorPicker,FontBackColorPicker,SymbolsMenu|Bold,Italic,Underline,Strikethrough;Superscript,Subscript,RemoveFormat|JustifyLeft,JustifyRight,JustifyCenter,JustifyFull;BulletedList,NumberedList,Indent,Outdent;CreateLink,Unlink,InsertImageFromGallery,InsertRule|Cut,Copy,Paste,ieSpellCheck"),
		EnableAll: legacy.TextFromString("ParagraphMenu,FontFacesMenu,FontSizesMenu|FontForeColorsMenu,FontForeColorPicker,FontBackColorsMenu,FontBackColorPicker|Bold,Italic,Underline,Strikethrough,Superscript,Subscript;InsertImageFromGallery,CreateLink,Unlink,RemoveFormat|JustifyLeft,JustifyRight,JustifyCenter,JustifyFull;BulletedList,NumberedList,Indent,Outdent|Cut,Copy,Paste,Delete;Undo,Redo,Print,Save|StyleMenu,SymbolsMenu,InsertHtmlMenu|InsertRule,InsertDate,InsertTime,WordCount,ieSpellCheck,WordClean,InsertTable"),
		Minimal:   legacy.TextFromString("Bold,Italic,Underline"),
	}
}
