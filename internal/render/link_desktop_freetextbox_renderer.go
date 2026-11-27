package render

import (
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

type LinkDesktopFreeTextBoxBasicSteps struct {
	// Text is the processed original get_Text; FormClientID performs its original
	// parent walk. BackColorHtml performs ColorTranslator.ToHtml on BackColor.
	TextProperty   func(name string) (legacy.Text, error)
	SetButtonPath  func(legacy.Text) error
	StartMode      func() (int32, error)
	UnitProperty   func(name string) (LinkDesktopFreeTextBoxUnit, error)
	UnitToString   func(LinkDesktopFreeTextBoxUnit) (legacy.Text, error)
	DoubleToString func(float64) (legacy.Text, error)
}

type linkDesktopFreeTextBoxRenderPart struct {
	literal, field, unit string
	formatUnit           bool
	subtract             float64
}

func RenderLinkDesktopFreeTextBoxBasic(p LinkDesktopFreeTextBoxBasicSteps) (legacy.Text, error) {
	pending := func(stage string) error {
		return fmt.Errorf("%w: FreeTextBox basic %s", ErrLinkDesktopAddUserRenderPending, stage)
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
	path, err := get("ButtonPath")
	if err != nil {
		return nil, err
	}
	if path != nil && slices.Equal(path, legacy.Text{}) {
		if p.SetButtonPath == nil {
			return nil, pending("set_ButtonPath")
		}
		if err := p.SetButtonPath(legacy.TextFromString("/images/ftb/officeXP/")); err != nil {
			return nil, err
		}
	}
	out := legacy.Text{}
	write := func(program []linkDesktopFreeTextBoxRenderPart) error {
		for _, part := range program {
			var value legacy.Text
			var err error
			switch {
			case part.field != "":
				value, err = get(part.field)
			case part.unit != "":
				if p.UnitProperty == nil {
					return pending(part.unit)
				}
				unit, e := p.UnitProperty(part.unit)
				if e != nil {
					return e
				}
				if part.formatUnit {
					if p.UnitToString == nil {
						return pending("Unit.ToString")
					}
					value, err = p.UnitToString(unit)
				} else {
					if p.DoubleToString == nil {
						return pending("Double.ToString")
					}
					value, err = p.DoubleToString(unit.Value - part.subtract)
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
	if err := write(linkDesktopFreeTextBoxBasicHeader); err != nil {
		return nil, err
	}
	if p.StartMode == nil {
		return nil, pending("StartMode")
	}
	mode, err := p.StartMode()
	if err != nil {
		return nil, err
	}
	if mode == 1 {
		err = write(linkDesktopFreeTextBoxBasicDesign)
	} else {
		err = write(linkDesktopFreeTextBoxBasicHTML)
	}
	if err != nil {
		return nil, err
	}
	if err := write(linkDesktopFreeTextBoxBasicTextarea); err != nil {
		return nil, err
	}
	mode, err = p.StartMode()
	if err != nil {
		return nil, err
	}
	out = append(out, legacy.TextFromString("\t\r\n")...)
	id, err := get("ID")
	if err != nil {
		return nil, err
	}
	out = append(out, id...)
	if mode == 1 {
		out = append(out, legacy.TextFromString("_HtmlMode = false;")...)
	} else {
		out = append(out, legacy.TextFromString("_HtmlMode = true;")...)
	}
	if err := write(linkDesktopFreeTextBoxBasicFooter); err != nil {
		return nil, err
	}
	return out, nil
}

type LinkDesktopFreeTextBoxBasicScriptSteps struct {
	IsBasicEditorCapable func() (bool, error)
	DownlevelMode        func() (int32, error)
	SetStartMode         func(int32) error
	IsRegistered         func(legacy.Text) (bool, error)
	GetResourceString    func(legacy.Text) (legacy.Text, error)
	RegisterBlock        func(key, script legacy.Text) error
}

// Executes only the original non-MSHTML RegisterClientScript suffix. The caller
// must first register the original per-control Info block and resolve MSHTML.
// StartMode=HTML (0) is assigned even if the shared basic block is registered.
func RegisterLinkDesktopFreeTextBoxBasicClientScript(p LinkDesktopFreeTextBoxBasicScriptSteps) error {
	pending := func(stage string) error {
		return fmt.Errorf("%w: FreeTextBox basic script %s", ErrLinkDesktopAddUserRenderPending, stage)
	}
	if p.IsBasicEditorCapable == nil {
		return pending("IsBasicEditorCapable")
	}
	capable, err := p.IsBasicEditorCapable()
	if err != nil || !capable {
		return err
	}
	if p.DownlevelMode == nil {
		return pending("DownlevelMode")
	}
	mode, err := p.DownlevelMode()
	if err != nil || mode != 0 {
		return err
	}
	if p.SetStartMode == nil {
		return pending("set_StartMode")
	}
	if err := p.SetStartMode(0); err != nil {
		return err
	}
	key := legacy.TextFromString("FreeTextBoxBasicEditorBase")
	if p.IsRegistered == nil {
		return pending("Page.IsClientScriptBlockRegistered")
	}
	registered, err := p.IsRegistered(key)
	if err != nil || registered {
		return err
	}
	var script legacy.Text
	if p.GetResourceString != nil {
		script, err = p.GetResourceString(append(legacy.Text{}, key...))
		if err != nil {
			return err
		}
	} else {
		script = legacy.TextFromString(linkDesktopFreeTextBoxBasicEditorBase)
	}
	if p.RegisterBlock == nil {
		return pending("Page.RegisterClientScriptBlock")
	}
	return p.RegisterBlock(key, script)
}

// The captured assembly has no satellite folders in the deployed legacy bin.
// These are the exact neutral strings, not reconstructed or rewritten scripts.
func LinkDesktopFreeTextBoxNeutralResource(key string) (legacy.Text, bool) {
	var value string
	switch key {
	case "FreeTextBoxMshtmlBaseScript":
		value = linkDesktopFreeTextBoxMshtmlBaseScript
	case "FreeTextBoxMshtmlStyles":
		value = linkDesktopFreeTextBoxMshtmlStyles
	case "FreeTextBoxBasicEditorBase":
		value = linkDesktopFreeTextBoxBasicEditorBase
	default:
		return nil, false
	}
	return legacy.TextFromString(value), true
}

func LinkDesktopFreeTextBoxInfoScriptBlock(version legacy.Text) legacy.Text {
	out := legacy.TextFromString("\r\n<!--\r\n ********************************************\r\n * FreeTextBox ")
	out = append(out, version...)
	return append(out, legacy.TextFromString("\r\n * by John Dyer\r\n * http://www.revjon.com/ftb/\r\n * \u7ffb\u8bd1\uff1a\u7834\u5b9d<developer@example.invalid>\r\n ********************************************\r\n-->")...)
}

// Original neutral resource FreeTextBoxMshtmlStyles; UTF-16 length 206.
const linkDesktopFreeTextBoxMshtmlStyles = "<style>\t\r\ndiv.FTB_StatusBar {\r\n\ttext-align: left;\r\n\tpadding:1px;\r\n\twidth:100px; \r\n\theight: 100%;\r\n\tborder:1 solid #808080;\r\n\tfont: 8pt MS Sans Serif;\r\n}\r\nselect.FTB_Select {\r\n\tfont: 10pt Arial;\r\n}\r\n</style>"

// Original neutral resource FreeTextBoxMshtmlBaseScript; UTF-16 length 5231.
const linkDesktopFreeTextBoxMshtmlBaseScript = "<script language=\"JavaScript\">\r\n// *******************************************\r\n// Universal Editor Functions\r\n// *******************************************\r\nfunction FTB_CopyHtmlToHidden(editor,hiddenHtml,htmlmode) {\r\n\tif (htmlmode) {\r\n\t\thiddenHtml.value = editor.document.body.innerText;  \r\n\t} else {\r\n\t\thiddenHtml.value = editor.document.body.innerHTML;  \r\n\t}\r\n\tif (hiddenHtml.value == '<P>&nbsp;</P>') {\r\n\t\thiddenHtml.value = '';\r\n\t}\r\n}\r\nfunction FTB_Format(editor,htmlmode,format) {\r\n\tif (htmlmode) return; \r\n\teditor.focus();\r\n\teditor.document.execCommand(format,'',null);\r\n}\t\r\nfunction FTB_CheckTag(item,tagName) {\r\n\tif (item.tagName.search(tagName)!=-1) {\r\n\t\treturn item;\r\n\t}\r\n\tif (item.tagName=='BODY') {\r\n\t\treturn false;\r\n\t}\r\n\titem=item.parentElement;\r\n\treturn FTB_CheckTag(item,tagName);\r\n}\r\nfunction FTB_CharBefore(sel) {\r\n\tif (sel.move('character',-1) == -1) {\r\n\t\tsel.expand('character');\r\n\t\treturn sel.text;\r\n\t} else {\r\n\t\treturn 'start';\r\n\t}\r\n}\r\nfunction FTB_CharAfter(sel) {\r\n\tvar sel2 = sel;\r\n\tif (sel.expand('character')) {\r\n\t\tsel2.move('character',1);\r\n\t\tsel2.expand('character');\r\n\t\treturn sel2.text;\r\n\t} else {\r\n\t\treturn 'end';\r\n\t}\r\n}\r\nfunction FTB_CharBefore(r) {\r\n\tif (r.move('character',-1) == -1) {\r\n\t\tr.expand('character');\r\n\t\treturn r.text;\r\n\t} else {\r\n\t\treturn 'start';\r\n\t}\r\n}\r\nfunction FTB_CharAfter(r) {\r\n\tvar r2 = r;\r\n\tif (r.expand('character')) {\r\n\t\tr2.move('character',1);\r\n\t\tr2.expand('character');\r\n\t\treturn r2.text;\r\n\t} else {\r\n\t\treturn 'end';\r\n\t}\r\n}\r\nfunction FTB_GetRangeReference(editor) {\r\n\teditor.focus();\r\n\tvar objReference = null;\r\n\tvar RangeType = editor.document.selection.type;\r\n\tvar selectedRange = editor.document.selection.createRange();\r\n\r\n\tswitch(RangeType) {\r\n\t\tcase 'Control' :\r\n\t\t\tif (selectedRange.length > 0 )  {\r\n\t\t\t\tobjReference = selectedRange.item(0);\r\n\t\t\t}\r\n\t\t\tbreak;\r\n\r\n\t\tcase 'None' :\r\n\t\t\tobjReference = selectedRange.parentElement();\r\n\t\t\tbreak;\r\n\r\n\t\tcase 'Text' :\r\n\t\t\tobjReference = selectedRange.parentElement();\r\n\t\t\tbreak;\r\n\t}\r\n\treturn objReference\r\n}\r\n// ********************************************\r\n// Style Functions\r\n// ********************************************\r\nfunction FTB_SetButtonStyle(buttonTD,style,checkstyle) {\r\n\tif (buttonTD == null) return;\r\n\tif (buttonTD.className != checkstyle)\r\n\t\tbuttonTD.className = style;\r\n}\r\nfunction FTB_GetClassSubName(className) {\r\n\tunderscore = className.indexOf(\"_\");\r\n\tif (underscore < 0) return className;\r\n\treturn className.substring(underscore+1);\r\n}\r\nfunction FTB_ButtonOver(theTD,editorname,imageOver,imageDown) {\r\n\tFTB_SetButtonStyle(theTD,editorname+'_ButtonOver',null);\r\n\tif (eval(editorname+'_OverImage').src != '') theTD.background=eval(editorname+'_OverImage').src;\r\n\t\r\n\tif(theTD.children.length && theTD.children[0].tagName == \"IMG\" && imageOver){\r\n\t\toldSrc = theTD.children[0].src;\r\n\t\tif (oldSrc.indexOf('.over.') == -1) {\r\n\t\t\ttheTD.children[0].src=oldSrc.substring(0, oldSrc.length-4) + \".over.gif\";\r\n\t\t}\r\n\t}\r\n}\r\nfunction FTB_ButtonOut(theTD,editorname,imageOver,imageDown) {\r\n\tFTB_SetButtonStyle(theTD,editorname+'_ButtonNormal',null);\r\n\tdocument.body.style.cursor = 'default';\r\n\ttheTD.background='';\r\n\tif(theTD.children.length && theTD.children[0].tagName == \"IMG\"){\r\n\t\toldSrc = theTD.children[0].src;\r\n\t\tif (oldSrc.indexOf('.over.') > 0) {\r\n\t\t\ttheTD.children[0].src=oldSrc.substring(0, oldSrc.length-9) + \".gif\";\r\n\t\t}\r\n\t\tif (oldSrc.indexOf('.down.') > 0) {\r\n\t\t\ttheTD.children[0].src=oldSrc.substring(0, oldSrc.length-9) + \".gif\";\r\n\t\t}\r\n\t}\r\n}\r\nfunction FTB_ButtonDown(theTD,editorname,imageOver,imageDown) {\r\n\tdocument.body.style.cursor = 'default';\r\n\tFTB_SetButtonStyle(theTD,editorname+'_ButtonDown',null);\r\n\tif (eval(editorname+'_DownImage').src != '') theTD.background=eval(editorname+'_DownImage').src;\r\n\tif(theTD.children.length && theTD.children[0].tagName == \"IMG\" && imageDown == 1){\r\n\t\toldSrc = theTD.children[0].src;\r\n\t\tif (oldSrc.indexOf('.over.') > 0) {\r\n\t\t\ttheTD.children[0].src=oldSrc.substring(0, oldSrc.length-9) + \".down.gif\";\r\n\t\t}\r\n\t}\r\n}\r\nfunction FTB_ButtonUp(theTD,editorname,imageOver,imageDown) {\r\n\tdocument.body.style.cursor = 'auto';\r\n\tFTB_SetButtonStyle(theTD,editorname+'_ButtonOver',null);\r\n\tif (eval(editorname+'_OverImage').src != '') theTD.background=eval(editorname+'_OverImage').src;\r\n\tif(theTD.children.length && theTD.children[0].tagName == \"IMG\" && imageOver == 1){\r\n\t\toldSrc = theTD.children[0].src;\r\n\t\tif (oldSrc.indexOf('.over.') == -1) {\r\n\t\t\ttheTD.children[0].src=oldSrc.substring(0, oldSrc.length-4) + \".over.gif\";\r\n\t\t}\r\n\t}\r\n}\r\nfunction FTB_SetActiveTab(theTD,editorname) {\r\n\tparentTR = theTD.parentElement;\r\n\tselectedTab = 1;\r\n\ttotalButtons = parentTR.cells.length-1;\r\n\tfor (var i=1;i< totalButtons;i++) {\r\n\t\tparentTR.cells[i].className = editorname + \"_TabOffRight\";\r\n\t\tif (theTD == parentTR.cells[i]) { selectedTab = i; }\r\n\r\n\t}\r\n\r\n\tif (selectedTab==1) {\r\n\t\tparentTR.cells[0].className = editorname + \"_StartTabOn\";\r\n\t} else {\r\n\t\tparentTR.cells[0].className = editorname + \"_StartTabOff\";\r\n\t\tparentTR.cells[selectedTab-1].className = editorname + \"_TabOffLeft\";\r\n\t}\r\n\r\n\ttheTD.className = editorname + \"_TabOn\";\r\n}\r\nfunction FTB_TabOver() {\r\n\tdocument.body.style.cursor='default';\r\n}\r\nfunction FTB_TabOut() {\r\n\tdocument.body.style.cursor='auto';\r\n}\r\n</script>"

// Original neutral resource FreeTextBoxBasicEditorBase; UTF-16 length 931.
const linkDesktopFreeTextBoxBasicEditorBase = "<script language=\"JavaScript\">\r\nfunction FTB_CopyHtmlToDesign(designname, htmlname, textarea, htmlmode) {\r\n\tdesigndiv = document.getElementById(designname);\r\n\thtmlname = document.getElementById(htmlname);\r\n\t//textarea = document.getElementById(textareaname);\r\n\t\r\n\tdesigndiv.innerHTML = textarea.value;\t\r\n}\r\n\r\nfunction FTB_ChangeMode(designname, htmlname, textarea, htmlmode) {\r\n\tdesigndiv = document.getElementById(designname);\r\n\thtmldiv = document.getElementById(htmlname);\r\n\t//textarea = document.getElementById(textareaname);\r\n\r\n\tif (htmlmode) {\r\n\t\tdesigndiv.innerHTML = textarea.value;\r\n\t\tFTB_ShowHide(designname,htmlname);\r\n\t} else {\r\n\t\ttextarea.value = designdiv.innerHTML;\r\n\t\tFTB_ShowHide(htmlname,designname);\r\n\t}\r\n}\r\nfunction FTB_ShowHide(showdiv,hidediv) {\r\n\tshow = document.getElementById(showdiv);\r\n\thide = document.getElementById(hidediv);\r\n\r\n\tshow.style.display = 'block';\r\n\thide.style.display = 'none';\r\n}\r\n</script>"

// Original WriteBasicEditor RVA36824, IL 35..134.
var linkDesktopFreeTextBoxBasicHeader = []linkDesktopFreeTextBoxRenderPart{
	{literal: "<TABLE STYLE=\"background-color:"},
	{field: "BackColorHtml"},
	{literal: ";width:"},
	{unit: "Width", formatUnit: true},
	{literal: ";height:"},
	{unit: "Height", formatUnit: true},
	{literal: ";\" BORDER=0 cellpadding=2 cellspacing=0><TR><TD valign=top height=\"100%\">\r\n<table border=0 cellpadding=1 cellspacing=0 bgcolor=\"#808080\"><tr><td valign=top>\r\n<table border=0 cellpadding=0 cellspacing=0 bgcolor=\"#ffffff\"><tr><td valign=top>\r\n"},
}

// Original WriteBasicEditor RVA36824, IL 147..385.
var linkDesktopFreeTextBoxBasicDesign = []linkDesktopFreeTextBoxRenderPart{
	{literal: "\r\n<div id=\"FTB_"},
	{field: "ID"},
	{literal: "_DesignModeDiv\" style=\"display:block;width:"},
	{unit: "Width", subtract: 6},
	{literal: ";height:"},
	{unit: "Height", subtract: 16},
	{literal: ";background-color:#ffffff;padding:2px;\"></div>\r\n<div id=\"FTB_"},
	{field: "ID"},
	{literal: "_HtmlModeDiv\" style=\"display:none;width:"},
	{unit: "Width", subtract: 6},
	{literal: ";height:"},
	{unit: "Height", subtract: 16},
	{literal: ";background-color:#ffffff;padding:2px;\">"},
}

// Original WriteBasicEditor RVA36824, IL 391..629.
var linkDesktopFreeTextBoxBasicHTML = []linkDesktopFreeTextBoxRenderPart{
	{literal: "\r\n<div id=\"FTB_"},
	{field: "ID"},
	{literal: "_DesignModeDiv\" style=\"display:none;width:"},
	{unit: "Width", subtract: 6},
	{literal: ";height:"},
	{unit: "Height", subtract: 16},
	{literal: ";background-color:#ffffff;padding:2px;\"></div>\r\n<div id=\"FTB_"},
	{field: "ID"},
	{literal: "_HtmlModeDiv\" style=\"display:block;width:"},
	{unit: "Width", subtract: 6},
	{literal: ";height:"},
	{unit: "Height", subtract: 16},
	{literal: ";background-color:#ffffff;padding:2px;\">"},
}

// Original WriteBasicEditor RVA36824, IL 630..797.
var linkDesktopFreeTextBoxBasicTextarea = []linkDesktopFreeTextBoxRenderPart{
	{literal: "\r\n\t<textarea id=\""},
	{field: "ID"},
	{literal: "\" name=\""},
	{field: "ID"},
	{literal: "\" style=\"width:"},
	{unit: "Width", subtract: 6},
	{literal: ";height:"},
	{unit: "Height", subtract: 16},
	{literal: ";border:0;\">"},
	{field: "Text"},
	{literal: "</textarea>\r\n</div>\r\n</td></tr></table>\r\n</td></tr></table>\r\n</td></tr>\r\n<script language=\"JavaScript\">"},
}

// Original WriteBasicEditor RVA36824, IL 868..1322.
var linkDesktopFreeTextBoxBasicFooter = []linkDesktopFreeTextBoxRenderPart{
	{literal: "\r\nFTB_CopyHtmlToDesign('FTB_"},
	{field: "ID"},
	{literal: "_DesignModeDiv','FTB_"},
	{field: "ID"},
	{literal: "_HtmlModeDiv',document."},
	{field: "FormClientID"},
	{literal: "."},
	{field: "ID"},
	{literal: ","},
	{field: "ID"},
	{literal: "_HtmlMode);\r\n</script>\r\n<tr><td height=20>\r\n<table cellpadding=1 cellspacing=0 border=0><tr>\r\n<td nowrap=\"true\"><span style=\"font-size: 10pt;font-family: MS Sans Serif;\">\r\n\t<a href=\"javascript:if ("},
	{field: "ID"},
	{literal: "_HtmlMode) {FTB_ChangeMode('FTB_"},
	{field: "ID"},
	{literal: "_DesignModeDiv','FTB_"},
	{field: "ID"},
	{literal: "_HtmlModeDiv',document."},
	{field: "FormClientID"},
	{literal: "."},
	{field: "ID"},
	{literal: ","},
	{field: "ID"},
	{literal: "_HtmlMode);"},
	{field: "ID"},
	{literal: "_HtmlMode=false;} this.blur();\" style=\"text-decoration: none; color: #000000;\">\r\n\t\t<img src=\""},
	{field: "ButtonPath"},
	{literal: "mode.design."},
	{field: "ButtonFileExtention"},
	{literal: "\" width=21 height=20 align=absmiddle border=0>\r\n\t\t\u8bbe\u8ba1\r\n\t</A>\r\n</span>\r\n</td>\r\n<td nowrap=\"true\"><span style=\"font-size: 10pt;font-family: MS Sans Serif;\">\r\n\t<a href=\"javascript:if (!"},
	{field: "ID"},
	{literal: "_HtmlMode) {FTB_ChangeMode('FTB_"},
	{field: "ID"},
	{literal: "_DesignModeDiv','FTB_"},
	{field: "ID"},
	{literal: "_HtmlModeDiv',document."},
	{field: "FormClientID"},
	{literal: "."},
	{field: "ID"},
	{literal: ","},
	{field: "ID"},
	{literal: "_HtmlMode);"},
	{field: "ID"},
	{literal: "_HtmlMode=true;} this.blur();\" style=\"text-decoration: none; color: #000000;\">\r\n\t\t<img src=\""},
	{field: "ButtonPath"},
	{literal: "mode.html."},
	{field: "ButtonFileExtention"},
	{literal: "\" width=21 height=20 align=absmiddle border=0>\r\n\t\tHTML\r\n\t</A>\r\n</td></tr>\r\n</table>\r\n</td></tr></table>\r\n"},
}
