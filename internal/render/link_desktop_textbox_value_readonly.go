package render

import "kelin-go/internal/legacy"

// Raw adapters retain the actual virtual ViewState and distinct CLR unboxes.
// These five getters have no setter-range validation or StateBag mutation.
type LinkDesktopTextBoxValueReadonlySteps struct {
	Control               any
	ViewState             func(control any) (any, error)
	StateItem             func(state any, key legacy.Text) (any, error)
	UnboxInt32            func(value any) (int32, error)
	UnboxAutoCompleteType func(value any) (int32, error)
	UnboxBoolean          func(value any) (bool, error)
}

type LinkDesktopTextBoxValueSlots struct {
	Columns, Rows, MaxLength, AutoCompleteType func(control any) (int32, error)
	Wrap                                       func(control any) (bool, error)
}

func linkDesktopTextBoxValuePending(stage string) error {
	return linkDesktopStandardControlPending("TextBox value " + stage)
}

func (p LinkDesktopTextBoxValueReadonlySteps) item(property string) (any, error) {
	if p.ViewState == nil {
		return nil, linkDesktopTextBoxValuePending("virtual Control.get_ViewState")
	}
	state, err := p.ViewState(p.Control)
	if err != nil {
		return nil, err
	}
	if p.StateItem == nil {
		return nil, linkDesktopTextBoxValuePending("StateBag.get_Item")
	}
	return p.StateItem(state, legacy.TextFromString(property))
}

func ReadLinkDesktopTextBoxValueInt32(p LinkDesktopTextBoxValueReadonlySteps, property string) (int32, error) {
	var unbox func(any) (int32, error)
	stage := "unbox.any System.Int32"
	switch property {
	case "Columns", "Rows", "MaxLength":
		unbox = p.UnboxInt32
	case "AutoCompleteType":
		unbox = p.UnboxAutoCompleteType
		stage = "unbox.any System.Web.UI.WebControls.AutoCompleteType"
	default:
		return 0, linkDesktopTextBoxValuePending("unobserved get_" + property)
	}
	value, err := p.item(property)
	if err != nil {
		return 0, err
	}
	if value == nil {
		return 0, nil
	}
	if unbox == nil {
		return 0, linkDesktopTextBoxValuePending(stage)
	}
	result, err := unbox(value)
	if err != nil {
		return 0, err
	}
	return result, nil
}

func ReadLinkDesktopTextBoxWrap(p LinkDesktopTextBoxValueReadonlySteps) (bool, error) {
	value, err := p.item("Wrap")
	if err != nil {
		return false, err
	}
	if value == nil {
		return true, nil
	}
	if p.UnboxBoolean == nil {
		return false, linkDesktopTextBoxValuePending("unbox.any System.Boolean")
	}
	result, err := p.UnboxBoolean(value)
	if err != nil {
		return false, err
	}
	return result, nil
}

// Explicitly select original bodies after actual virtual-slot resolution.
func LinkDesktopTextBoxValueBaseSlots(p LinkDesktopTextBoxValueReadonlySteps) LinkDesktopTextBoxValueSlots {
	read := func(control any, property string) (int32, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopTextBoxValueInt32(steps, property)
	}
	return LinkDesktopTextBoxValueSlots{
		Columns:          func(control any) (int32, error) { return read(control, "Columns") },
		Rows:             func(control any) (int32, error) { return read(control, "Rows") },
		MaxLength:        func(control any) (int32, error) { return read(control, "MaxLength") },
		AutoCompleteType: func(control any) (int32, error) { return read(control, "AutoCompleteType") },
		Wrap: func(control any) (bool, error) {
			steps := p
			steps.Control = control
			return ReadLinkDesktopTextBoxWrap(steps)
		},
	}
}

func LinkDesktopTextBoxValueInt32Reader(slots LinkDesktopTextBoxValueSlots, fallback func(any, string) (int32, error)) func(any, string) (int32, error) {
	return func(control any, property string) (int32, error) {
		var read func(any) (int32, error)
		switch property {
		case "Columns":
			read = slots.Columns
		case "Rows":
			read = slots.Rows
		case "MaxLength":
			read = slots.MaxLength
		case "AutoCompleteType":
			read = slots.AutoCompleteType
		}
		if read != nil {
			return read(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return 0, linkDesktopTextBoxValuePending("unresolved virtual get_" + property)
	}
}

func LinkDesktopTextBoxValueBooleanReader(slots LinkDesktopTextBoxValueSlots, fallback func(any, string) (bool, error)) func(any, string) (bool, error) {
	return func(control any, property string) (bool, error) {
		if property == "Wrap" && slots.Wrap != nil {
			return slots.Wrap(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return false, linkDesktopTextBoxValuePending("unresolved virtual get_" + property)
	}
}

func LinkDesktopTextBoxValueRenderSteps(p LinkDesktopStandardTextBoxRenderSteps, slots LinkDesktopTextBoxValueSlots) LinkDesktopStandardTextBoxRenderSteps {
	p.Int32 = LinkDesktopTextBoxValueInt32Reader(slots, p.Int32)
	p.Boolean = LinkDesktopTextBoxValueBooleanReader(slots, p.Boolean)
	return p
}
