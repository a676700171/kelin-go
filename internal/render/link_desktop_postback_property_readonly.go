package render

import "kelin-go/internal/legacy"

// BaseType selects an original getter body, not the runtime control's type.
// All eight getters are virtual; actual dispatch must explicitly select slots.
type LinkDesktopPostBackPropertyReadonlySteps struct {
	Control      any
	BaseType     string
	ViewState    func(control any) (any, error)
	StateItem    func(state any, key legacy.Text) (any, error)
	UnboxBoolean func(value any) (bool, error)
	CastString   func(value any) (legacy.Text, error)
}

type LinkDesktopPostBackPropertySlots struct {
	AutoPostBack     func(control any) (bool, error)
	CausesValidation func(control any) (bool, error)
	ValidationGroup  func(control any) (legacy.Text, error)
}

func linkDesktopPostBackPropertyPending(stage string) error {
	return linkDesktopStandardControlPending("postback property " + stage)
}

func (p LinkDesktopPostBackPropertyReadonlySteps) item(property string) (any, error) {
	if p.ViewState == nil {
		return nil, linkDesktopPostBackPropertyPending("virtual Control.get_ViewState")
	}
	state, err := p.ViewState(p.Control)
	if err != nil {
		return nil, err
	}
	if p.StateItem == nil {
		return nil, linkDesktopPostBackPropertyPending("StateBag.get_Item")
	}
	return p.StateItem(state, legacy.TextFromString(property))
}

// The five Boolean bodies differ only in key and Button's null default=true.
// A nonnull value always unboxes, including boxed false and invalid types.
func ReadLinkDesktopPostBackPropertyBoolean(p LinkDesktopPostBackPropertyReadonlySteps, property string) (bool, error) {
	defaultValue := false
	switch property {
	case "AutoPostBack":
		if p.BaseType != "ListControl" && p.BaseType != "TextBox" {
			return false, linkDesktopPostBackPropertyPending("unobserved " + p.BaseType + "." + property)
		}
	case "CausesValidation":
		switch p.BaseType {
		case "Button":
			defaultValue = true
		case "ListControl", "TextBox":
		default:
			return false, linkDesktopPostBackPropertyPending("unobserved " + p.BaseType + "." + property)
		}
	default:
		return false, linkDesktopPostBackPropertyPending("unobserved Boolean " + property)
	}
	value, err := p.item(property)
	if err != nil {
		return false, err
	}
	if value == nil {
		return defaultValue, nil
	}
	if p.UnboxBoolean == nil {
		return false, linkDesktopPostBackPropertyPending("unbox.any System.Boolean")
	}
	result, err := p.UnboxBoolean(value)
	if err != nil {
		return false, err
	}
	return result, nil
}

// Each String body casts BEFORE testing null. Empty is only a null default;
// wrong objects fail their cast and UTF16 content is not normalized or cached.
func ReadLinkDesktopPostBackValidationGroup(p LinkDesktopPostBackPropertyReadonlySteps) (legacy.Text, error) {
	if p.BaseType != "Button" && p.BaseType != "TextBox" && p.BaseType != "ListControl" {
		return nil, linkDesktopPostBackPropertyPending("unobserved " + p.BaseType + ".ValidationGroup")
	}
	value, err := p.item("ValidationGroup")
	if err != nil {
		return nil, err
	}
	if p.CastString == nil {
		return nil, linkDesktopPostBackPropertyPending("castclass System.String")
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

// Explicit original-body selection, not an automatic fallback for descendants.
// Button has no observed AutoPostBack getter and receives no invented slot.
func LinkDesktopPostBackPropertyBaseSlots(p LinkDesktopPostBackPropertyReadonlySteps) LinkDesktopPostBackPropertySlots {
	if p.BaseType != "Button" && p.BaseType != "TextBox" && p.BaseType != "ListControl" {
		return LinkDesktopPostBackPropertySlots{}
	}
	boolean := func(control any, property string) (bool, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopPostBackPropertyBoolean(steps, property)
	}
	slots := LinkDesktopPostBackPropertySlots{
		CausesValidation: func(control any) (bool, error) { return boolean(control, "CausesValidation") },
		ValidationGroup: func(control any) (legacy.Text, error) {
			steps := p
			steps.Control = control
			return ReadLinkDesktopPostBackValidationGroup(steps)
		},
	}
	if p.BaseType != "Button" {
		slots.AutoPostBack = func(control any) (bool, error) { return boolean(control, "AutoPostBack") }
	}
	return slots
}

func LinkDesktopPostBackPropertyBooleanReader(slots LinkDesktopPostBackPropertySlots, fallback func(any, string) (bool, error)) func(any, string) (bool, error) {
	return func(control any, property string) (bool, error) {
		switch property {
		case "AutoPostBack":
			if slots.AutoPostBack != nil {
				return slots.AutoPostBack(control)
			}
		case "CausesValidation":
			if slots.CausesValidation != nil {
				return slots.CausesValidation(control)
			}
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return false, linkDesktopPostBackPropertyPending("unresolved virtual get_" + property)
	}
}

func LinkDesktopPostBackPropertyTextReader(slots LinkDesktopPostBackPropertySlots, fallback func(any, string) (legacy.Text, error)) func(any, string) (legacy.Text, error) {
	return func(control any, property string) (legacy.Text, error) {
		if property == "ValidationGroup" && slots.ValidationGroup != nil {
			return slots.ValidationGroup(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return nil, linkDesktopPostBackPropertyPending("unresolved virtual get_" + property)
	}
}

// Bind resolved slots only. An absent slot retains the prior aggregate provider;
// these adapters do not themselves infer a base class or allocate state/options.
func LinkDesktopListPostBackPropertySteps(p LinkDesktopStandardListRenderSteps, slots LinkDesktopPostBackPropertySlots) LinkDesktopStandardListRenderSteps {
	p.Boolean = LinkDesktopPostBackPropertyBooleanReader(slots, p.Boolean)
	p.Text = LinkDesktopPostBackPropertyTextReader(slots, p.Text)
	return p
}

func LinkDesktopButtonPostBackPropertySteps(p LinkDesktopStandardButtonRenderSteps, slots LinkDesktopPostBackPropertySlots) LinkDesktopStandardButtonRenderSteps {
	p.Boolean = LinkDesktopPostBackPropertyBooleanReader(slots, p.Boolean)
	p.Text = LinkDesktopPostBackPropertyTextReader(slots, p.Text)
	return p
}

func LinkDesktopTextBoxPostBackPropertySteps(p LinkDesktopStandardTextBoxRenderSteps, slots LinkDesktopPostBackPropertySlots) LinkDesktopStandardTextBoxRenderSteps {
	p.Boolean = LinkDesktopPostBackPropertyBooleanReader(slots, p.Boolean)
	p.Text = LinkDesktopPostBackPropertyTextReader(slots, p.Text)
	return p
}
