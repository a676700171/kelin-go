package auth

import "kelin-go/internal/legacy"

type LinkDesktopFreeTextBoxThemeSteps struct {
	Styles LinkDesktopFreeTextBoxStylesSteps
	// These callbacks model the original repeated call/callvirt boundaries.
	// Defaults use the same control Configuration and per-control StyleOwner.
	ToolbarType func() (int32, error)
	ButtonStyle func() (*LinkDesktopFreeTextBoxDerivedStyle, error)
	SetControl  func(property string, value LinkDesktopFreeTextBoxConfigurationValue) error
	SetStyle    func(style *LinkDesktopFreeTextBoxDerivedStyle, property string, value LinkDesktopFreeTextBoxConfigurationValue) error
}

type linkDesktopFreeTextBoxThemeAssignment struct {
	target, property, kind, literal string
	boolean                         bool
}

// Original RVA28032. Absent ToolbarType state means no theme work, even though
// its getter defaults to enum2. The raw presence gate and later typed getter are
// distinct fresh reads. Default/unknown switch modes still run path setup first.
func SetLinkDesktopFreeTextBoxButtonTheme(p LinkDesktopFreeTextBoxThemeSteps, owner *LinkDesktopFreeTextBoxStyleOwner) error {
	config := p.Styles.Configuration
	bag, err := config.viewState()
	if err != nil {
		return err
	}
	if config.StateItem == nil {
		return linkDesktopFreeTextBoxPending("SetButtonStyle StateBag.get_Item")
	}
	stored, err := config.StateItem(bag, legacy.TextFromString("ToolbarType"))
	if err != nil || stored == nil {
		return err
	}
	path, err := p.Styles.buttonPath()
	if err != nil {
		return err
	}
	empty, err := config.equal(path, legacy.Text{})
	if err != nil {
		return err
	}
	if empty {
		if err := p.Styles.setButtonPath(); err != nil {
			return err
		}
	}
	var mode int32
	if p.ToolbarType != nil {
		mode, err = p.ToolbarType()
	} else {
		value, failure := ReadLinkDesktopFreeTextBoxConfiguration(config, "ToolbarType")
		mode, err = value.Int32, failure
	}
	if err != nil {
		return err
	}
	for _, assignment := range linkDesktopFreeTextBoxThemeAssignments[mode] {
		var style *LinkDesktopFreeTextBoxDerivedStyle
		if assignment.target == "style" {
			if p.ButtonStyle != nil {
				style, err = p.ButtonStyle()
			} else {
				style, err = ReadLinkDesktopFreeTextBoxButtonStyle(p.Styles, owner)
			}
			if err != nil {
				return err
			}
		}
		// Receiver/getter precedes parameter construction; nil receiver is not
		// rejected before color/path conversion or concat has completed.
		value := LinkDesktopFreeTextBoxConfigurationValue{}
		switch assignment.kind {
		case "bool":
			value.Boolean = assignment.boolean
		case "color":
			value.Color, err = p.Styles.colorFromHtml(assignment.literal)
		case "empty":
			value.Color, err = p.Styles.emptyColor()
		case "image":
			var path legacy.Text
			path, err = p.Styles.buttonPath()
			if err == nil {
				value.Text, err = p.Styles.concat(path, assignment.literal)
			}
		default:
			return linkDesktopFreeTextBoxPending("unmapped native theme assignment")
		}
		if err != nil {
			return err
		}
		if assignment.target == "style" {
			if p.SetStyle != nil {
				err = p.SetStyle(style, assignment.property, value)
			} else {
				err = SetLinkDesktopFreeTextBoxDerivedStyle(p.Styles, style, assignment.property, value)
			}
		} else if p.SetControl != nil {
			err = p.SetControl(assignment.property, value)
		} else {
			err = SetLinkDesktopFreeTextBoxConfiguration(config, assignment.property, value)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

var linkDesktopFreeTextBoxThemeAssignments = map[int32][]linkDesktopFreeTextBoxThemeAssignment{
	0: {
		{target: "control", property: "BackColor", kind: "color", literal: "#D4D0C8", boolean: false},
		{target: "control", property: "GutterBackColor", kind: "color", literal: "#BFBCB6", boolean: false},
		{target: "control", property: "ButtonOverStyle", kind: "bool", literal: "", boolean: true},
		{target: "control", property: "ButtonOverImage", kind: "bool", literal: "", boolean: true},
		{target: "control", property: "ButtonDownStyle", kind: "bool", literal: "", boolean: true},
		{target: "control", property: "ButtonDownImage", kind: "bool", literal: "", boolean: false},
		{target: "style", property: "OverBackColor", kind: "color", literal: "#B6BDD2", boolean: false},
		{target: "style", property: "OverBorderColorLight", kind: "color", literal: "#3169C6", boolean: false},
		{target: "style", property: "OverBorderColorDark", kind: "color", literal: "#3169C6", boolean: false},
		{target: "style", property: "DownBackColor", kind: "color", literal: "#8592B5", boolean: false},
		{target: "style", property: "DownBorderColorLight", kind: "color", literal: "#3169C6", boolean: false},
		{target: "style", property: "DownBorderColorDark", kind: "color", literal: "#3169C6", boolean: false},
		{target: "control", property: "ToolbarBackGroundImage", kind: "bool", literal: "", boolean: false},
	},
	1: {
		{target: "control", property: "BackColor", kind: "color", literal: "#D4D0C8", boolean: false},
		{target: "control", property: "GutterBackColor", kind: "color", literal: "#BFBCB6", boolean: false},
		{target: "control", property: "ButtonOverStyle", kind: "bool", literal: "", boolean: true},
		{target: "control", property: "ButtonOverImage", kind: "bool", literal: "", boolean: false},
		{target: "control", property: "ButtonDownStyle", kind: "bool", literal: "", boolean: true},
		{target: "control", property: "ButtonDownImage", kind: "bool", literal: "", boolean: false},
		{target: "style", property: "OverBackColor", kind: "color", literal: "#D4D0C8", boolean: false},
		{target: "style", property: "OverBorderColorLight", kind: "color", literal: "#FFFFFF", boolean: false},
		{target: "style", property: "OverBorderColorDark", kind: "color", literal: "#808080", boolean: false},
		{target: "style", property: "DownBackColor", kind: "color", literal: "#D4D0C8", boolean: false},
		{target: "style", property: "DownBorderColorLight", kind: "color", literal: "#808080", boolean: false},
		{target: "style", property: "DownBorderColorDark", kind: "color", literal: "#FFFFFF", boolean: false},
		{target: "control", property: "ToolbarBackGroundImage", kind: "bool", literal: "", boolean: false},
	},
	2: {
		{target: "control", property: "BackColor", kind: "color", literal: "#9EBEF5", boolean: false},
		{target: "control", property: "GutterBackColor", kind: "color", literal: "#81A9E2", boolean: false},
		{target: "control", property: "ButtonOverStyle", kind: "bool", literal: "", boolean: true},
		{target: "control", property: "ButtonOverImage", kind: "bool", literal: "", boolean: false},
		{target: "control", property: "ButtonDownStyle", kind: "bool", literal: "", boolean: true},
		{target: "control", property: "ButtonDownImage", kind: "bool", literal: "", boolean: false},
		{target: "style", property: "OverBackColor", kind: "empty", literal: "", boolean: false},
		{target: "style", property: "OverBackgroundImage", kind: "image", literal: "toolbarbutton.over.gif", boolean: false},
		{target: "style", property: "OverBorderColorLight", kind: "color", literal: "#000080", boolean: false},
		{target: "style", property: "OverBorderColorDark", kind: "color", literal: "#000080", boolean: false},
		{target: "style", property: "DownBackColor", kind: "empty", literal: "", boolean: false},
		{target: "style", property: "DownBackgroundImage", kind: "image", literal: "toolbarbutton.down.gif", boolean: false},
		{target: "style", property: "DownBorderColorLight", kind: "color", literal: "#000080", boolean: false},
		{target: "style", property: "DownBorderColorDark", kind: "color", literal: "#000080", boolean: false},
		{target: "control", property: "ToolbarBackColor", kind: "empty", literal: "", boolean: false},
		{target: "control", property: "ToolbarBackGroundImage", kind: "bool", literal: "", boolean: true},
	},
}
