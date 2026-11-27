package render

import "kelin-go/internal/legacy"

type LinkDesktopInputPropertyReadonlySteps struct {
	Control      any
	BaseType     string // Original body selector, not inferred runtime type.
	ViewState    func(control any) (any, error)
	StateItem    func(state any, key legacy.Text) (any, error)
	UnboxBoolean func(value any) (bool, error)
	CastString   func(value any) (legacy.Text, error)
}

type LinkDesktopInputPropertySlots struct {
	Text              func(control any) (legacy.Text, error) // TextBox only; Button.Text is final.
	OnClientClick     func(control any) (legacy.Text, error)
	PostBackUrl       func(control any) (legacy.Text, error)
	UseSubmitBehavior func(control any) (bool, error)
	ReadOnly          func(control any) (bool, error)
}

func linkDesktopInputPropertyPending(stage string) error {
	return linkDesktopStandardControlPending("input property " + stage)
}

func (p LinkDesktopInputPropertyReadonlySteps) item(property string) (any, error) {
	if p.ViewState == nil {
		return nil, linkDesktopInputPropertyPending("virtual Control.get_ViewState")
	}
	state, err := p.ViewState(p.Control)
	if err != nil {
		return nil, err
	}
	if p.StateItem == nil {
		return nil, linkDesktopInputPropertyPending("StateBag.get_Item")
	}
	return p.StateItem(state, legacy.TextFromString(property))
}

func ReadLinkDesktopInputPropertyText(p LinkDesktopInputPropertyReadonlySteps, property string) (legacy.Text, error) {
	supported := p.BaseType == "Button" && (property == "Text" || property == "OnClientClick" || property == "PostBackUrl") || p.BaseType == "TextBox" && property == "Text"
	if !supported {
		return nil, linkDesktopInputPropertyPending("unobserved " + p.BaseType + "." + property)
	}
	value, err := p.item(property)
	if err != nil {
		return nil, err
	}
	if p.CastString == nil {
		return nil, linkDesktopInputPropertyPending("castclass System.String")
	}
	text, err := p.CastString(value)
	if err != nil {
		return nil, err
	}
	if text == nil {
		return legacy.Text{}, nil
	}
	return text, nil
}

func ReadLinkDesktopInputPropertyBoolean(p LinkDesktopInputPropertyReadonlySteps, property string) (bool, error) {
	defaultValue := p.BaseType == "Button" && property == "UseSubmitBehavior"
	if !defaultValue && !(p.BaseType == "TextBox" && property == "ReadOnly") {
		return false, linkDesktopInputPropertyPending("unobserved " + p.BaseType + "." + property)
	}
	value, err := p.item(property)
	if err != nil {
		return false, err
	}
	if value == nil {
		return defaultValue, nil
	}
	if p.UnboxBoolean == nil {
		return false, linkDesktopInputPropertyPending("unbox.any System.Boolean")
	}
	result, err := p.UnboxBoolean(value)
	if err != nil {
		return false, err
	}
	return result, nil
}

// Select these non-final base slots explicitly after actual method resolution.
// No Button.Text slot is exposed: its original getter is final virtual.
func LinkDesktopInputPropertyBaseSlots(p LinkDesktopInputPropertyReadonlySteps) LinkDesktopInputPropertySlots {
	text := func(control any, property string) (legacy.Text, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopInputPropertyText(steps, property)
	}
	boolean := func(control any, property string) (bool, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopInputPropertyBoolean(steps, property)
	}
	switch p.BaseType {
	case "Button":
		return LinkDesktopInputPropertySlots{
			OnClientClick:     func(control any) (legacy.Text, error) { return text(control, "OnClientClick") },
			PostBackUrl:       func(control any) (legacy.Text, error) { return text(control, "PostBackUrl") },
			UseSubmitBehavior: func(control any) (bool, error) { return boolean(control, "UseSubmitBehavior") },
		}
	case "TextBox":
		return LinkDesktopInputPropertySlots{
			Text:     func(control any) (legacy.Text, error) { return text(control, "Text") },
			ReadOnly: func(control any) (bool, error) { return boolean(control, "ReadOnly") },
		}
	default:
		return LinkDesktopInputPropertySlots{}
	}
}

func LinkDesktopInputPropertyBooleanReader(slots LinkDesktopInputPropertySlots, fallback func(any, string) (bool, error)) func(any, string) (bool, error) {
	return func(control any, property string) (bool, error) {
		if property == "UseSubmitBehavior" && slots.UseSubmitBehavior != nil {
			return slots.UseSubmitBehavior(control)
		}
		if property == "ReadOnly" && slots.ReadOnly != nil {
			return slots.ReadOnly(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return false, linkDesktopInputPropertyPending("unresolved virtual get_" + property)
	}
}

func LinkDesktopInputPropertyTextReader(slots LinkDesktopInputPropertySlots, fallback func(any, string) (legacy.Text, error)) func(any, string) (legacy.Text, error) {
	return func(control any, property string) (legacy.Text, error) {
		var read func(any) (legacy.Text, error)
		switch property {
		case "Text":
			read = slots.Text
		case "OnClientClick":
			read = slots.OnClientClick
		case "PostBackUrl":
			read = slots.PostBackUrl
		}
		if read != nil {
			return read(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return nil, linkDesktopInputPropertyPending("unresolved virtual get_" + property)
	}
}

// Button.get_Text is final virtual, unlike TextBox.get_Text. Its call site
// cannot select a subclass's hiding property or an invented override.
func LinkDesktopButtonInputPropertySteps(p LinkDesktopStandardButtonRenderSteps, body LinkDesktopInputPropertyReadonlySteps, slots LinkDesktopInputPropertySlots) LinkDesktopStandardButtonRenderSteps {
	body.BaseType = "Button"
	otherText := LinkDesktopInputPropertyTextReader(slots, p.Text)
	p.Text = func(control any, property string) (legacy.Text, error) {
		if property == "Text" {
			steps := body
			steps.Control = control
			return ReadLinkDesktopInputPropertyText(steps, "Text")
		}
		return otherText(control, property)
	}
	p.Boolean = LinkDesktopInputPropertyBooleanReader(slots, p.Boolean)
	return p
}

func LinkDesktopTextBoxInputPropertySteps(p LinkDesktopStandardTextBoxRenderSteps, slots LinkDesktopInputPropertySlots) LinkDesktopStandardTextBoxRenderSteps {
	p.Text = LinkDesktopInputPropertyTextReader(slots, p.Text)
	p.Boolean = LinkDesktopInputPropertyBooleanReader(slots, p.Boolean)
	return p
}
