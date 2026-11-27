package auth

import "kelin-go/internal/legacy"

// Context is the owning base Style runtime, not an opaque restored state node.
// Base Style initialization/state/tracking remain explicit runtime dependencies.
type LinkDesktopFreeTextBoxDerivedStyle struct {
	Kind    string
	Context any
}

type LinkDesktopFreeTextBoxStyleOwner struct {
	Scrollbar, Button *LinkDesktopFreeTextBoxDerivedStyle
}

type LinkDesktopFreeTextBoxButtonStyleImages struct {
	BorderColorLight, BorderColorDark         LinkDesktopFreeTextBoxToolbarColor
	OverBackgroundImage                       legacy.Text
	OverBorderColorLight, OverBorderColorDark LinkDesktopFreeTextBoxToolbarColor
	DownBackgroundImage                       legacy.Text
	DownBorderColorLight, DownBorderColorDark LinkDesktopFreeTextBoxToolbarColor
}

type LinkDesktopFreeTextBoxStylesSteps struct {
	Configuration LinkDesktopFreeTextBoxConfigurationSteps
	NewBaseStyle  func(kind string) (context any, err error)
	// Original nonvirtual call to base Style.get_ViewState.
	StyleViewState      func(*LinkDesktopFreeTextBoxDerivedStyle) (any, error)
	SetBaseBorderColor  func(*LinkDesktopFreeTextBoxDerivedStyle, LinkDesktopFreeTextBoxToolbarColor) error
	IsTrackingViewState func() (bool, error)
	TrackViewState      func(*LinkDesktopFreeTextBoxDerivedStyle) error
	// Overrides are instrumentation/runtime adapters for the same original
	// nonvirtual methods/constructors, not new business customization hooks.
	ButtonPath           func() (legacy.Text, error)
	SetButtonPath        func() error
	NewScrollbarStyle    func([8]LinkDesktopFreeTextBoxToolbarColor) (*LinkDesktopFreeTextBoxDerivedStyle, error)
	NewButtonStyleImages func(LinkDesktopFreeTextBoxButtonStyleImages) (*LinkDesktopFreeTextBoxDerivedStyle, error)
}

func (p LinkDesktopFreeTextBoxStylesSteps) state(style *LinkDesktopFreeTextBoxDerivedStyle) (any, error) {
	if style == nil {
		return nil, linkDesktopAddUserSaveNull("Style.get_ViewState")
	}
	if p.StyleViewState == nil {
		return nil, linkDesktopFreeTextBoxPending("Style.get_ViewState runtime")
	}
	return p.StyleViewState(style)
}

func NewLinkDesktopFreeTextBoxDerivedStyle(p LinkDesktopFreeTextBoxStylesSteps, kind string) (*LinkDesktopFreeTextBoxDerivedStyle, error) {
	if _, known := linkDesktopFreeTextBoxStyleProperties[kind]; !known {
		return nil, linkDesktopFreeTextBoxPending("unmapped derived Style constructor: " + kind)
	}
	if p.NewBaseStyle == nil {
		return nil, linkDesktopFreeTextBoxPending("System.Web.UI.WebControls.Style..ctor")
	}
	context, err := p.NewBaseStyle(kind)
	if err != nil {
		return nil, err
	}
	if context == nil {
		return nil, linkDesktopFreeTextBoxPending("base Style constructor adapter returned no owner")
	}
	return &LinkDesktopFreeTextBoxDerivedStyle{Kind: kind, Context: context}, nil
}

func (p LinkDesktopFreeTextBoxStylesSteps) setField(style *LinkDesktopFreeTextBoxDerivedStyle, key string, value LinkDesktopFreeTextBoxConfigurationValue) error {
	bag, err := p.state(style)
	if err != nil {
		return err
	}
	if value.Type == "System.String" {
		var stored any
		if value.Text != nil {
			stored = cloneLinkDesktopAddUserSaveText(value.Text)
		}
		return p.Configuration.stateSet(bag, key, stored)
	}
	if p.Configuration.Box == nil {
		return linkDesktopFreeTextBoxPending("derived Style box System.Drawing.Color")
	}
	value.Type = "System.Drawing.Color"
	boxed, err := p.Configuration.Box(value)
	if err != nil {
		return err
	}
	if boxed == nil {
		return linkDesktopFreeTextBoxPending("derived Style box adapter returned null")
	}
	return p.Configuration.stateSet(bag, key, boxed)
}

func NewLinkDesktopFreeTextBoxScrollbarStyle(p LinkDesktopFreeTextBoxStylesSteps, colors [8]LinkDesktopFreeTextBoxToolbarColor) (*LinkDesktopFreeTextBoxDerivedStyle, error) {
	style, err := NewLinkDesktopFreeTextBoxDerivedStyle(p, "ScrollbarStyle")
	if err != nil {
		return nil, err
	}
	for index, key := range linkDesktopFreeTextBoxScrollbarConstructorKeys {
		if err := p.setField(style, key, LinkDesktopFreeTextBoxConfigurationValue{Color: colors[index]}); err != nil {
			return nil, err
		}
	}
	return style, nil
}

func NewLinkDesktopFreeTextBoxButtonStyleColors(p LinkDesktopFreeTextBoxStylesSteps, colors [8]LinkDesktopFreeTextBoxToolbarColor) (*LinkDesktopFreeTextBoxDerivedStyle, error) {
	style, err := NewLinkDesktopFreeTextBoxDerivedStyle(p, "ToolbarButtonStyle")
	if err != nil {
		return nil, err
	}
	for index, key := range linkDesktopFreeTextBoxButtonColorConstructorKeys {
		if err := p.setField(style, key, LinkDesktopFreeTextBoxConfigurationValue{Color: colors[index]}); err != nil {
			return nil, err
		}
	}
	return style, nil
}

func NewLinkDesktopFreeTextBoxButtonStyleImages(p LinkDesktopFreeTextBoxStylesSteps, args LinkDesktopFreeTextBoxButtonStyleImages) (*LinkDesktopFreeTextBoxDerivedStyle, error) {
	style, err := NewLinkDesktopFreeTextBoxDerivedStyle(p, "ToolbarButtonStyle")
	if err != nil {
		return nil, err
	}
	values := [8]LinkDesktopFreeTextBoxConfigurationValue{
		{Color: args.BorderColorLight}, {Color: args.BorderColorDark},
		{Type: "System.String", Text: args.OverBackgroundImage},
		{Color: args.OverBorderColorLight}, {Color: args.OverBorderColorDark},
		{Type: "System.String", Text: args.DownBackgroundImage},
		{Color: args.DownBorderColorLight}, {Color: args.DownBorderColorDark},
	}
	for index, key := range linkDesktopFreeTextBoxButtonImageConstructorKeys {
		if err := p.setField(style, key, values[index]); err != nil {
			return nil, err
		}
	}
	return style, nil
}

func ReadLinkDesktopFreeTextBoxDerivedStyle(p LinkDesktopFreeTextBoxStylesSteps, style *LinkDesktopFreeTextBoxDerivedStyle, property string) (LinkDesktopFreeTextBoxConfigurationValue, error) {
	if style == nil {
		return LinkDesktopFreeTextBoxConfigurationValue{}, linkDesktopAddUserSaveNull("derived Style getter")
	}
	typeName, known := linkDesktopFreeTextBoxStyleProperties[style.Kind][property]
	if !known {
		return LinkDesktopFreeTextBoxConfigurationValue{}, linkDesktopFreeTextBoxPending("unmapped derived Style getter: " + style.Kind + "." + property)
	}
	result := LinkDesktopFreeTextBoxConfigurationValue{Type: typeName}
	bag, err := p.state(style)
	if err != nil {
		return result, err
	}
	if p.Configuration.StateItem == nil {
		return result, linkDesktopFreeTextBoxPending("derived Style StateBag.get_Item")
	}
	stored, err := p.Configuration.StateItem(bag, legacy.TextFromString(property))
	if err != nil {
		return result, err
	}
	if stored == nil {
		if typeName == "System.String" {
			result.Text = legacy.Text{}
			return result, nil
		}
		if p.Configuration.EmptyColor == nil {
			return result, linkDesktopFreeTextBoxPending("derived Style Color.Empty")
		}
		result.Color, err = p.Configuration.EmptyColor()
		return result, err
	}
	if typeName == "System.String" {
		if p.Configuration.CastString == nil {
			return result, linkDesktopFreeTextBoxPending("derived Style castclass System.String")
		}
		result.Text, err = p.Configuration.CastString(stored)
		return result, err
	}
	if p.Configuration.Unbox == nil {
		return result, linkDesktopFreeTextBoxPending("derived Style unbox System.Drawing.Color")
	}
	address, err := p.Configuration.Unbox(stored, typeName)
	if err != nil {
		return result, err
	}
	if p.Configuration.ReadUnboxed == nil {
		return result, linkDesktopFreeTextBoxPending("derived Style ldobj System.Drawing.Color")
	}
	result, err = p.Configuration.ReadUnboxed(address, "ldobj", typeName)
	result.Type = typeName
	return result, err
}

func SetLinkDesktopFreeTextBoxDerivedStyle(p LinkDesktopFreeTextBoxStylesSteps, style *LinkDesktopFreeTextBoxDerivedStyle, property string, value LinkDesktopFreeTextBoxConfigurationValue) error {
	if style == nil {
		return linkDesktopAddUserSaveNull("derived Style setter")
	}
	typeName, known := linkDesktopFreeTextBoxStyleProperties[style.Kind][property]
	if !known {
		return linkDesktopFreeTextBoxPending("unmapped derived Style setter: " + style.Kind + "." + property)
	}
	value.Type = typeName
	if style.Kind == "ToolbarButtonStyle" && property == "BorderColor" {
		// Original RVA13932 calls base Style.set_BorderColor first, then
		// independently boxes/writes light and dark using fresh StateBag reads.
		if p.SetBaseBorderColor == nil {
			return linkDesktopFreeTextBoxPending("base Style.set_BorderColor")
		}
		if err := p.SetBaseBorderColor(style, value.Color); err != nil {
			return err
		}
		for _, key := range []string{"BorderColorLight", "BorderColorDark"} {
			if err := p.setField(style, key, value); err != nil {
				return err
			}
		}
		return nil
	}
	return p.setField(style, property, value)
}

func (p LinkDesktopFreeTextBoxStylesSteps) colorFromHtml(value string) (LinkDesktopFreeTextBoxToolbarColor, error) {
	if p.Configuration.ColorFromHtml == nil {
		return LinkDesktopFreeTextBoxToolbarColor{}, linkDesktopFreeTextBoxPending("cached Style ColorTranslator.FromHtml")
	}
	return p.Configuration.ColorFromHtml(legacy.TextFromString(value))
}

func (p LinkDesktopFreeTextBoxStylesSteps) emptyColor() (LinkDesktopFreeTextBoxToolbarColor, error) {
	if p.Configuration.EmptyColor == nil {
		return LinkDesktopFreeTextBoxToolbarColor{}, linkDesktopFreeTextBoxPending("cached Style Color.Empty")
	}
	return p.Configuration.EmptyColor()
}

func (p LinkDesktopFreeTextBoxStylesSteps) buttonPath() (legacy.Text, error) {
	if p.ButtonPath != nil {
		return p.ButtonPath()
	}
	value, err := ReadLinkDesktopFreeTextBoxConfiguration(p.Configuration, "ButtonPath")
	return value.Text, err
}

func (p LinkDesktopFreeTextBoxStylesSteps) setButtonPath() error {
	if p.SetButtonPath != nil {
		return p.SetButtonPath()
	}
	return SetLinkDesktopFreeTextBoxButtonPath(LinkDesktopFreeTextBoxToolbarSetupSteps{
		ToolbarType: func() (int32, error) {
			value, err := ReadLinkDesktopFreeTextBoxConfiguration(p.Configuration, "ToolbarType")
			return value.Int32, err
		},
		SetButtonPath: func(value legacy.Text) error {
			return SetLinkDesktopFreeTextBoxConfiguration(p.Configuration, "ButtonPath", LinkDesktopFreeTextBoxConfigurationValue{Text: value})
		},
	})
}

func (p LinkDesktopFreeTextBoxStylesSteps) concat(left legacy.Text, suffix string) (legacy.Text, error) {
	right := legacy.TextFromString(suffix)
	if p.Configuration.StringConcat != nil {
		return p.Configuration.StringConcat(left, right)
	}
	return append(append(legacy.Text{}, left...), right...), nil
}

func ReadLinkDesktopFreeTextBoxScrollbarStyle(p LinkDesktopFreeTextBoxStylesSteps, owner *LinkDesktopFreeTextBoxStyleOwner) (*LinkDesktopFreeTextBoxDerivedStyle, error) {
	if owner == nil {
		return nil, linkDesktopAddUserSaveNull("FreeTextBox.scrollbarStyle field")
	}
	if owner.Scrollbar == nil {
		var colors [8]LinkDesktopFreeTextBoxToolbarColor
		for index, literal := range linkDesktopFreeTextBoxScrollbarDefaultColors {
			value, err := p.colorFromHtml(literal)
			if err != nil {
				return nil, err
			}
			colors[index] = value
		}
		var style *LinkDesktopFreeTextBoxDerivedStyle
		var err error
		if p.NewScrollbarStyle != nil {
			style, err = p.NewScrollbarStyle(colors)
		} else {
			style, err = NewLinkDesktopFreeTextBoxScrollbarStyle(p, colors)
		}
		if err != nil {
			return nil, err
		}
		if style == nil {
			return nil, linkDesktopFreeTextBoxPending("ScrollbarStyle newobj adapter returned null")
		}
		owner.Scrollbar = style
		if p.IsTrackingViewState == nil {
			return nil, linkDesktopFreeTextBoxPending("Control.get_IsTrackingViewState")
		}
		tracking, err := p.IsTrackingViewState()
		if err != nil {
			return nil, err
		}
		if tracking {
			if p.TrackViewState == nil {
				return nil, linkDesktopFreeTextBoxPending("IStateManager.TrackViewState")
			}
			if err := p.TrackViewState(owner.Scrollbar); err != nil {
				return nil, err
			}
		}
	}
	return owner.Scrollbar, nil
}

func ReadLinkDesktopFreeTextBoxButtonStyle(p LinkDesktopFreeTextBoxStylesSteps, owner *LinkDesktopFreeTextBoxStyleOwner) (*LinkDesktopFreeTextBoxDerivedStyle, error) {
	if owner == nil {
		return nil, linkDesktopAddUserSaveNull("FreeTextBox.buttonStyle field")
	}
	if owner.Button == nil {
		path, err := p.buttonPath()
		if err != nil {
			return nil, err
		}
		empty, err := p.Configuration.equal(path, legacy.Text{})
		if err != nil {
			return nil, err
		}
		if empty {
			if err := p.setButtonPath(); err != nil {
				return nil, err
			}
		}
		var args LinkDesktopFreeTextBoxButtonStyleImages
		args.BorderColorLight, err = p.emptyColor()
		if err != nil {
			return nil, err
		}
		args.BorderColorDark, err = p.emptyColor()
		if err != nil {
			return nil, err
		}
		path, err = p.buttonPath()
		if err != nil {
			return nil, err
		}
		args.OverBackgroundImage, err = p.concat(path, "toolbarbutton.over.gif")
		if err != nil {
			return nil, err
		}
		args.OverBorderColorLight, err = p.colorFromHtml("#000080")
		if err != nil {
			return nil, err
		}
		args.OverBorderColorDark, err = p.colorFromHtml("#000080")
		if err != nil {
			return nil, err
		}
		path, err = p.buttonPath()
		if err != nil {
			return nil, err
		}
		args.DownBackgroundImage, err = p.concat(path, "toolbarbutton.down.gif")
		if err != nil {
			return nil, err
		}
		args.DownBorderColorLight, err = p.colorFromHtml("#000080")
		if err != nil {
			return nil, err
		}
		args.DownBorderColorDark, err = p.colorFromHtml("#000080")
		if err != nil {
			return nil, err
		}
		var style *LinkDesktopFreeTextBoxDerivedStyle
		if p.NewButtonStyleImages != nil {
			style, err = p.NewButtonStyleImages(args)
		} else {
			style, err = NewLinkDesktopFreeTextBoxButtonStyleImages(p, args)
		}
		if err != nil {
			return nil, err
		}
		if style == nil {
			return nil, linkDesktopFreeTextBoxPending("ToolbarButtonStyle newobj adapter returned null")
		}
		owner.Button = style
		if p.IsTrackingViewState == nil {
			return nil, linkDesktopFreeTextBoxPending("Control.get_IsTrackingViewState")
		}
		tracking, err := p.IsTrackingViewState()
		if err != nil {
			return nil, err
		}
		if tracking {
			if p.TrackViewState == nil {
				return nil, linkDesktopFreeTextBoxPending("IStateManager.TrackViewState")
			}
			if err := p.TrackViewState(owner.Button); err != nil {
				return nil, err
			}
		}
	}
	return owner.Button, nil
}

var linkDesktopFreeTextBoxScrollbarConstructorKeys = [8]string{
	"ThreeDLightColor", "ArrowColor", "BaseColor", "DarkShadowColor", "FaceColor", "HighlightColor", "ShadowColor", "TrackColor",
}
var linkDesktopFreeTextBoxButtonColorConstructorKeys = [8]string{
	"BorderColorLight", "BorderColorDark", "OverBackColor", "OverBorderColorLight", "OverBorderColorDark", "DownBackColor", "DownBorderColorLight", "DownBorderColorDark",
}
var linkDesktopFreeTextBoxButtonImageConstructorKeys = [8]string{
	"BorderColorLight", "BorderColorDark", "OverBackgroundImage", "OverBorderColorLight", "OverBorderColorDark", "DownBackgroundImage", "DownBorderColorLight", "DownBorderColorDark",
}
var linkDesktopFreeTextBoxScrollbarDefaultColors = [8]string{
	"#D4D0C8", "#000000", "#D4D0C8", "#D4D0C8", "#D4D0C8", "#808080", "#808080", "#D4D0C8",
}
var linkDesktopFreeTextBoxStyleProperties = map[string]map[string]string{
	"ScrollbarStyle": {
		"ThreeDLightColor": "System.Drawing.Color", "ArrowColor": "System.Drawing.Color", "BaseColor": "System.Drawing.Color", "DarkShadowColor": "System.Drawing.Color",
		"FaceColor": "System.Drawing.Color", "HighlightColor": "System.Drawing.Color", "ShadowColor": "System.Drawing.Color", "TrackColor": "System.Drawing.Color",
	},
	"ToolbarButtonStyle": {
		"BorderColor": "System.Drawing.Color", "BorderColorLight": "System.Drawing.Color", "BorderColorDark": "System.Drawing.Color", "OverBackColor": "System.Drawing.Color",
		"OverBorderColorLight": "System.Drawing.Color", "OverBorderColorDark": "System.Drawing.Color", "OverBackgroundImage": "System.String", "DownBackColor": "System.Drawing.Color",
		"DownBorderColorLight": "System.Drawing.Color", "DownBorderColorDark": "System.Drawing.Color", "DownBackgroundImage": "System.String",
	},
}
