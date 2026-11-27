package auth

import (
	"slices"

	"kelin-go/internal/legacy"
)

// Type names retain CLR box/unbox identity, including distinct enum types.
// This is a typed argument/result model, not serialized Page ViewState.
type LinkDesktopFreeTextBoxConfigurationValue struct {
	Type    string
	Text    legacy.Text
	Boolean bool
	Int32   int32
	Unit    LinkDesktopFreeTextBoxToolbarUnit
	Color   LinkDesktopFreeTextBoxToolbarColor
}

type LinkDesktopFreeTextBoxConfigurationSteps struct {
	ViewState     func() (any, error)
	StateItem     func(bag any, key legacy.Text) (any, error)
	StateSet      func(bag any, key legacy.Text, value any) error
	CastString    func(value any) (legacy.Text, error)
	Unbox         func(value any, typeName string) (any, error)
	ReadUnboxed   func(address any, opcode, typeName string) (LinkDesktopFreeTextBoxConfigurationValue, error)
	Box           func(LinkDesktopFreeTextBoxConfigurationValue) (any, error)
	NewUnit       func(legacy.Text) (LinkDesktopFreeTextBoxToolbarUnit, error)
	ColorFromHtml func(legacy.Text) (LinkDesktopFreeTextBoxToolbarColor, error)
	EmptyColor    func() (LinkDesktopFreeTextBoxToolbarColor, error)
	StringEqual   func(left, right legacy.Text) (bool, error)
	StringLength  func(legacy.Text) (int32, error)
	SubstringFrom func(value legacy.Text, start int32) (legacy.Text, error)
	Substring     func(value legacy.Text, start, length int32) (legacy.Text, error)
	StringReplace func(value, old, replacement legacy.Text) (legacy.Text, error)
	StringConcat  func(left, right legacy.Text) (legacy.Text, error)
}

type linkDesktopFreeTextBoxConfigurationSpec struct {
	typeName, defaultKind, literal, loadOpcode, setterKey string
	number                                                int32
}

func (p LinkDesktopFreeTextBoxConfigurationSteps) viewState() (any, error) {
	if p.ViewState == nil {
		return nil, linkDesktopFreeTextBoxPending("configuration Control.get_ViewState")
	}
	return p.ViewState()
}

func (p LinkDesktopFreeTextBoxConfigurationSteps) stateSet(bag any, property string, value any) error {
	if p.StateSet == nil {
		return linkDesktopFreeTextBoxPending("configuration StateBag.set_Item")
	}
	return p.StateSet(bag, legacy.TextFromString(property), value)
}

// Each getter observes StateBag afresh, defaults only on CLR null, and does not
// write its default back. Wrong boxes require unbox failure, not Convert.ToX.
func ReadLinkDesktopFreeTextBoxConfiguration(p LinkDesktopFreeTextBoxConfigurationSteps, property string) (LinkDesktopFreeTextBoxConfigurationValue, error) {
	spec, known := linkDesktopFreeTextBoxConfigurationSpecs[property]
	if !known {
		return LinkDesktopFreeTextBoxConfigurationValue{}, linkDesktopFreeTextBoxPending("unmapped FreeTextBox configuration getter: " + property)
	}
	result := LinkDesktopFreeTextBoxConfigurationValue{Type: spec.typeName}
	bag, err := p.viewState()
	if err != nil {
		return result, err
	}
	if p.StateItem == nil {
		return result, linkDesktopFreeTextBoxPending("configuration StateBag.get_Item")
	}
	stored, err := p.StateItem(bag, legacy.TextFromString(property))
	if err != nil {
		return result, err
	}
	if stored != nil {
		if spec.typeName == "System.String" {
			if p.CastString == nil {
				return result, linkDesktopFreeTextBoxPending("configuration castclass System.String")
			}
			result.Text, err = p.CastString(stored)
			return result, err
		}
		if p.Unbox == nil {
			return result, linkDesktopFreeTextBoxPending("configuration unbox " + spec.typeName)
		}
		address, err := p.Unbox(stored, spec.typeName)
		if err != nil {
			return result, err
		}
		if p.ReadUnboxed == nil {
			return result, linkDesktopFreeTextBoxPending("configuration " + spec.loadOpcode + " " + spec.typeName)
		}
		result, err = p.ReadUnboxed(address, spec.loadOpcode, spec.typeName)
		result.Type = spec.typeName
		return result, err
	}
	switch spec.defaultKind {
	case "text":
		result.Text = legacy.TextFromString(spec.literal)
	case "bool":
		result.Boolean = spec.number != 0
	case "int":
		result.Int32 = spec.number
	case "unit":
		if p.NewUnit == nil {
			return result, linkDesktopFreeTextBoxPending("configuration Unit..ctor")
		}
		result.Unit, err = p.NewUnit(legacy.TextFromString(spec.literal))
	case "html-color":
		if p.ColorFromHtml == nil {
			return result, linkDesktopFreeTextBoxPending("configuration ColorTranslator.FromHtml")
		}
		result.Color, err = p.ColorFromHtml(legacy.TextFromString(spec.literal))
	case "empty-color":
		if p.EmptyColor == nil {
			return result, linkDesktopFreeTextBoxPending("configuration Color.Empty")
		}
		result.Color, err = p.EmptyColor()
	default:
		return result, linkDesktopFreeTextBoxPending("unmapped FreeTextBox default")
	}
	return result, err
}

// The selected setter's formal CLR type controls boxing. No enum/range/URL
// validation is introduced. Strings bypass boxing and CLR null stays null.
func SetLinkDesktopFreeTextBoxConfiguration(p LinkDesktopFreeTextBoxConfigurationSteps, property string, value LinkDesktopFreeTextBoxConfigurationValue) error {
	spec, known := linkDesktopFreeTextBoxConfigurationSpecs[property]
	if !known {
		return linkDesktopFreeTextBoxPending("unmapped FreeTextBox configuration setter: " + property)
	}
	var err error
	if property == "HelperFilesPath" {
		value.Text, err = p.helperFilesPath(value.Text)
	} else if property == "ImageGalleryPath" {
		value.Text, err = p.imageGalleryPath(value.Text)
	}
	if err != nil {
		return err
	}
	// Original simple setter reads the receiver before box, even when the
	// StateBag receiver is null and the later set_Item call will fail.
	bag, err := p.viewState()
	if err != nil {
		return err
	}
	if spec.typeName == "System.String" {
		var stored any
		if value.Text != nil {
			stored = cloneLinkDesktopAddUserSaveText(value.Text)
		}
		return p.stateSet(bag, spec.setterKey, stored)
	}
	if p.Box == nil {
		return linkDesktopFreeTextBoxPending("configuration box " + spec.typeName)
	}
	value.Type = spec.typeName
	boxed, err := p.Box(value)
	if err != nil {
		return err
	}
	if boxed == nil {
		return linkDesktopFreeTextBoxPending("configuration box adapter returned null")
	}
	return p.stateSet(bag, spec.setterKey, boxed)
}

// The thirteen array setters pass the reference directly; no clone, length
// validation, or default substitution is performed at this stage.
func SetLinkDesktopFreeTextBoxMenuArray(p LinkDesktopFreeTextBoxConfigurationSteps, property string, value any) error {
	if _, known := linkDesktopFreeTextBoxMenuDefaults[property]; !known {
		return linkDesktopFreeTextBoxPending("unmapped FreeTextBox menu array setter: " + property)
	}
	bag, err := p.viewState()
	if err != nil {
		return err
	}
	return p.stateSet(bag, property, value)
}

func (p LinkDesktopFreeTextBoxConfigurationSteps) equal(left, right legacy.Text) (bool, error) {
	if p.StringEqual != nil {
		return p.StringEqual(left, right)
	}
	// CLR string operators distinguish null from an empty string.
	return (left == nil) == (right == nil) && slices.Equal(left, right), nil
}

func (p LinkDesktopFreeTextBoxConfigurationSteps) length(value legacy.Text) (int32, error) {
	if p.StringLength == nil {
		return 0, linkDesktopFreeTextBoxPending("configuration String.get_Length")
	}
	return p.StringLength(value)
}

func (p LinkDesktopFreeTextBoxConfigurationSteps) substring(value legacy.Text, start, length int32) (legacy.Text, error) {
	if p.Substring == nil {
		return nil, linkDesktopFreeTextBoxPending("configuration String.Substring(start,length)")
	}
	return p.Substring(value, start, length)
}

// Original RVA29696 calls Substring(value.Length), not Length-1. Thus even an
// existing trailing slash receives another slash. Null fails before ViewState.
func (p LinkDesktopFreeTextBoxConfigurationSteps) helperFilesPath(value legacy.Text) (legacy.Text, error) {
	empty, err := p.equal(value, legacy.Text{})
	if err != nil || empty {
		return value, err
	}
	length, err := p.length(value)
	if err != nil {
		return nil, err
	}
	if p.SubstringFrom == nil {
		return nil, linkDesktopFreeTextBoxPending("HelperFilesPath String.Substring(start)")
	}
	end, err := p.SubstringFrom(value, length)
	if err != nil {
		return nil, err
	}
	slash, err := p.equal(end, legacy.TextFromString("/"))
	if err != nil || slash {
		return value, err
	}
	if p.StringConcat != nil {
		return p.StringConcat(value, legacy.TextFromString("/"))
	}
	return append(append(legacy.Text{}, value...), '/'), nil
}

// Original RVA29904 discards Replace's returned value, removes at most one
// leading and one trailing slash, and does not guard empty/one-slash values.
func (p LinkDesktopFreeTextBoxConfigurationSteps) imageGalleryPath(value legacy.Text) (legacy.Text, error) {
	if p.StringReplace == nil {
		return nil, linkDesktopFreeTextBoxPending("ImageGalleryPath String.Replace")
	}
	if _, err := p.StringReplace(value, legacy.TextFromString("\\"), legacy.TextFromString("/")); err != nil {
		return nil, err
	}
	first, err := p.substring(value, 0, 1)
	if err != nil {
		return nil, err
	}
	slash, err := p.equal(first, legacy.TextFromString("/"))
	if err != nil {
		return nil, err
	}
	if slash {
		length, err := p.length(value)
		if err != nil {
			return nil, err
		}
		value, err = p.substring(value, 1, length-1)
		if err != nil {
			return nil, err
		}
	}
	length, err := p.length(value)
	if err != nil {
		return nil, err
	}
	last, err := p.substring(value, length-1, 1)
	if err != nil {
		return nil, err
	}
	slash, err = p.equal(last, legacy.TextFromString("/"))
	if err != nil {
		return nil, err
	}
	if slash {
		length, err := p.length(value)
		if err != nil {
			return nil, err
		}
		value, err = p.substring(value, 0, length-1)
		if err != nil {
			return nil, err
		}
	}
	return value, nil
}

var linkDesktopFreeTextBoxConfigurationSpecs = map[string]linkDesktopFreeTextBoxConfigurationSpec{
	"PasteMode":                        {typeName: "FreeTextBoxControls.PasteMode", defaultKind: "int", literal: "", number: 0, loadOpcode: "ldind.i4", setterKey: "PasteMode"},
	"ReadOnly":                         {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 0, loadOpcode: "ldind.i1", setterKey: "ReadOnly"},
	"RemoveServerNameFromUrls":         {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "RemoveServerNameFromUrls"},
	"RemoveScriptNameFromBookmarks":    {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "RemoveScriptNameFromBookmarks"},
	"EnableSsl":                        {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 0, loadOpcode: "ldind.i1", setterKey: "EnableSsl"},
	"ConvertHtmlSymbolsToHtmlCodes":    {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "ConvertHtmlSymbolsToHtmlCodes"},
	"AlertClientToChangesInDesignMode": {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 0, loadOpcode: "ldind.i1", setterKey: "AlertClientToChangesInDesignMode"},
	"EnableCurlyQuotes":                {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "EnableCurlyQuotes"},
	"FontFacesMenuTitle":               {typeName: "System.String", defaultKind: "text", literal: "\u5b57\u4f53", number: 0, loadOpcode: "", setterKey: "FontFacesMenuTitle"},
	"FontSizesMenuTitle":               {typeName: "System.String", defaultKind: "text", literal: "\u5b57\u53f7", number: 0, loadOpcode: "", setterKey: "FontSizesMenuTitle"},
	"FontForeColorsMenuTitle":          {typeName: "System.String", defaultKind: "text", literal: "\u5b57\u4f53\u989c\u8272", number: 0, loadOpcode: "", setterKey: "FontForeColorsMenuTitle"},
	"FontBackColorsMenuTitle":          {typeName: "System.String", defaultKind: "text", literal: "\u80cc\u666f\u8272", number: 0, loadOpcode: "", setterKey: "FontBackColorsMenuTitle"},
	"SymbolsMenuTitle":                 {typeName: "System.String", defaultKind: "text", literal: "\u7b26\u53f7", number: 0, loadOpcode: "", setterKey: "SymbolsMenuTitle"},
	"StyleMenuTitle":                   {typeName: "System.String", defaultKind: "text", literal: "\u6837\u5f0f", number: 0, loadOpcode: "", setterKey: "StyleMenuTitle"},
	"InsertHtmlMenuTitle":              {typeName: "System.String", defaultKind: "text", literal: "\u63d2\u5165 HTML", number: 0, loadOpcode: "", setterKey: "InsertHtmlTitle"},
	"ParagraphMenuTitle":               {typeName: "System.String", defaultKind: "text", literal: "\u6bb5\u843d\u6837\u5f0f", number: 0, loadOpcode: "", setterKey: "ParagraphMenuTitle"},
	"AutoHideToolbar":                  {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "AutoHideToolbar"},
	"AllowHtmlMode":                    {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "AllowHtmlMode"},
	"ShowStatusArea":                   {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 0, loadOpcode: "ldind.i1", setterKey: "ShowStatusArea"},
	"ToolbarBackColor":                 {typeName: "System.Drawing.Color", defaultKind: "empty-color", literal: "", number: 0, loadOpcode: "ldobj", setterKey: "ToolbarBackColor"},
	"ToolbarBackGroundImage":           {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "ToolbarBackGroundImage"},
	"ButtonTitleMode":                  {typeName: "FreeTextBoxControls.ButtonTitleMode", defaultKind: "int", literal: "", number: 0, loadOpcode: "ldind.i4", setterKey: "ButtonTitleMode"},
	"HtmlMode":                         {typeName: "FreeTextBoxControls.HtmlMode", defaultKind: "int", literal: "", number: 0, loadOpcode: "ldind.i4", setterKey: "HtmlMode"},
	"BreakMode":                        {typeName: "FreeTextBoxControls.BreakMode", defaultKind: "int", literal: "", number: 1, loadOpcode: "ldind.i4", setterKey: "BreakMode"},
	"Width":                            {typeName: "System.Web.UI.WebControls.Unit", defaultKind: "unit", literal: "610px", number: 0, loadOpcode: "ldobj", setterKey: "Width"},
	"Height":                           {typeName: "System.Web.UI.WebControls.Unit", defaultKind: "unit", literal: "300px", number: 0, loadOpcode: "ldobj", setterKey: "Height"},
	"BackColor":                        {typeName: "System.Drawing.Color", defaultKind: "html-color", literal: "#9EBEF5", number: 0, loadOpcode: "ldobj", setterKey: "BackColor"},
	"GutterBackColor":                  {typeName: "System.Drawing.Color", defaultKind: "html-color", literal: "#81A9E2", number: 0, loadOpcode: "ldobj", setterKey: "GutterBackColor"},
	"EditorBorderColorLight":           {typeName: "System.Drawing.Color", defaultKind: "html-color", literal: "#808080", number: 0, loadOpcode: "ldobj", setterKey: "EditorBorderColorLight"},
	"EditorBorderColorDark":            {typeName: "System.Drawing.Color", defaultKind: "html-color", literal: "#808080", number: 0, loadOpcode: "ldobj", setterKey: "EditorBorderColorDark"},
	"GutterBorderColorLight":           {typeName: "System.Drawing.Color", defaultKind: "html-color", literal: "#FFFFFF", number: 0, loadOpcode: "ldobj", setterKey: "GutterBorderColorLight"},
	"GutterBorderColorDark":            {typeName: "System.Drawing.Color", defaultKind: "html-color", literal: "#808080", number: 0, loadOpcode: "ldobj", setterKey: "GutterBorderColorDark"},
	"DownlevelMode":                    {typeName: "FreeTextBoxControls.DownlevelMode", defaultKind: "int", literal: "", number: 0, loadOpcode: "ldind.i4", setterKey: "DownlevelMode"},
	"DownlevelMessage":                 {typeName: "System.String", defaultKind: "text", literal: "\u60a8\u7684\u6d4f\u89c8\u5668\u65e0\u6cd5\u663e\u793a\u6b64 DHTML \u7f16\u8f91\u5668\u3002", number: 0, loadOpcode: "", setterKey: "DownlevelMessage"},
	"DownlevelColumns":                 {typeName: "System.Int32", defaultKind: "int", literal: "", number: 0, loadOpcode: "ldind.i4", setterKey: "DownlevelColumns"},
	"DownlevelRows":                    {typeName: "System.Int32", defaultKind: "int", literal: "", number: 0, loadOpcode: "ldind.i4", setterKey: "DownlevelRows"},
	"StartMode":                        {typeName: "FreeTextBoxControls.EditorMode", defaultKind: "int", literal: "", number: 1, loadOpcode: "ldind.i4", setterKey: "StartMode"},
	"DesignModeCss":                    {typeName: "System.String", defaultKind: "text", literal: "", number: 0, loadOpcode: "", setterKey: "DesignModeCss"},
	"HtmlModeCss":                      {typeName: "System.String", defaultKind: "text", literal: "", number: 0, loadOpcode: "", setterKey: "HtmlModeCss"},
	"HtmlModeDefaultsToMonoSpaceFont":  {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "HtmlModeDefaultsToMonoSpaceFont"},
	"AutoConfigure":                    {typeName: "FreeTextBoxControls.AutoConfigure", defaultKind: "int", literal: "", number: 0, loadOpcode: "ldind.i4", setterKey: "AutoConfigure"},
	"ToolbarLayout":                    {typeName: "System.String", defaultKind: "text", literal: "", number: 0, loadOpcode: "", setterKey: "ToolbarLayout"},
	"ScrollbarMode":                    {typeName: "FreeTextBoxControls.ScrollbarMode", defaultKind: "int", literal: "", number: 1, loadOpcode: "ldind.i4", setterKey: "ScrollbarMode"},
	"ToolbarType":                      {typeName: "FreeTextBoxControls.ToolbarType", defaultKind: "int", literal: "", number: 2, loadOpcode: "ldind.i4", setterKey: "ToolbarType"},
	"ButtonType":                       {typeName: "FreeTextBoxControls.ButtonType", defaultKind: "int", literal: "", number: 0, loadOpcode: "ldind.i4", setterKey: "ButtonType"},
	"ButtonOverStyle":                  {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "ButtonOverStyle"},
	"ButtonOverImage":                  {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 0, loadOpcode: "ldind.i1", setterKey: "ButtonOverImage"},
	"ButtonDownStyle":                  {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 1, loadOpcode: "ldind.i1", setterKey: "ButtonDownStyle"},
	"ButtonDownImage":                  {typeName: "System.Boolean", defaultKind: "bool", literal: "", number: 0, loadOpcode: "ldind.i1", setterKey: "ButtonDownImage"},
	"ButtonPath":                       {typeName: "System.String", defaultKind: "text", literal: "", number: 0, loadOpcode: "", setterKey: "ButtonPath"},
	"ButtonFileExtention":              {typeName: "System.String", defaultKind: "text", literal: "gif", number: 0, loadOpcode: "", setterKey: "ButtonFileExtention"},
	"HelperFilesPath":                  {typeName: "System.String", defaultKind: "text", literal: "", number: 0, loadOpcode: "", setterKey: "HelperFilesPath"},
	"HelperFilesParameters":            {typeName: "System.String", defaultKind: "text", literal: "", number: 0, loadOpcode: "", setterKey: "HelperFilesParameters"},
	"ImageGalleryPath":                 {typeName: "System.String", defaultKind: "text", literal: "images", number: 0, loadOpcode: "", setterKey: "ImageGalleryPath"},
}
