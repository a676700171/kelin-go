package render

import "kelin-go/internal/legacy"

type LinkDesktopWebControlAttributeReadonlySteps struct {
	Control        any
	WebControlFlag func(control any, mask int32) (bool, error)
	ViewState      func(control any) (any, error)
	StateItem      func(state any, key legacy.Text) (any, error)
	CastString     func(value any) (legacy.Text, error)
	UnboxInt16     func(value any) (int16, error)
}

type LinkDesktopWebControlAttributeSlots struct {
	AccessKey, ToolTip func(control any) (legacy.Text, error)
	TabIndex           func(control any) (int16, error)
}

func linkDesktopWebControlAttributePending(stage string) error {
	return linkDesktopWebControlPending("attribute readonly " + stage)
}

func (p LinkDesktopWebControlAttributeReadonlySteps) flag(mask int32) (bool, error) {
	if p.WebControlFlag == nil {
		return false, linkDesktopWebControlAttributePending("_webControlFlags.get_Item")
	}
	return p.WebControlFlag(p.Control, mask)
}

func (p LinkDesktopWebControlAttributeReadonlySteps) item(property string) (any, error) {
	if p.ViewState == nil {
		return nil, linkDesktopWebControlAttributePending("virtual Control.get_ViewState")
	}
	state, err := p.ViewState(p.Control)
	if err != nil {
		return nil, err
	}
	if p.StateItem == nil {
		return nil, linkDesktopWebControlAttributePending("StateBag.get_Item")
	}
	return p.StateItem(state, legacy.TextFromString(property))
}

// Original 47-byte getters gate the state read by separate flag masks. The
// castclass executes even for null when the flag is set; null becomes Empty.
func ReadLinkDesktopWebControlAttributeText(p LinkDesktopWebControlAttributeReadonlySteps, property string) (legacy.Text, error) {
	var mask int32
	switch property {
	case "AccessKey":
		mask = 4
	case "ToolTip":
		mask = 8
	default:
		return nil, linkDesktopWebControlAttributePending("unobserved get_" + property)
	}
	set, err := p.flag(mask)
	if err != nil {
		return nil, err
	}
	if !set {
		return legacy.Text{}, nil
	}
	value, err := p.item(property)
	if err != nil {
		return nil, err
	}
	if p.CastString == nil {
		return nil, linkDesktopWebControlAttributePending("castclass System.String")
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

// Original RVA995136/44 bytes: flag16, null->zero, exact System.Int16 unbox.
func ReadLinkDesktopWebControlTabIndex(p LinkDesktopWebControlAttributeReadonlySteps) (int16, error) {
	set, err := p.flag(16)
	if err != nil || !set {
		return 0, err
	}
	value, err := p.item("TabIndex")
	if err != nil {
		return 0, err
	}
	if value == nil {
		return 0, nil
	}
	if p.UnboxInt16 == nil {
		return 0, linkDesktopWebControlAttributePending("unbox.any System.Int16")
	}
	index, err := p.UnboxInt16(value)
	if err != nil {
		return 0, err
	}
	return index, nil
}

// Explicit original body selection, not automatic subclass slot resolution.
func LinkDesktopWebControlAttributeBaseSlots(p LinkDesktopWebControlAttributeReadonlySteps) LinkDesktopWebControlAttributeSlots {
	text := func(control any, property string) (legacy.Text, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopWebControlAttributeText(steps, property)
	}
	return LinkDesktopWebControlAttributeSlots{
		AccessKey: func(control any) (legacy.Text, error) { return text(control, "AccessKey") },
		ToolTip:   func(control any) (legacy.Text, error) { return text(control, "ToolTip") },
		TabIndex: func(control any) (int16, error) {
			steps := p
			steps.Control = control
			return ReadLinkDesktopWebControlTabIndex(steps)
		},
	}
}

func LinkDesktopWebControlAttributeTextReader(slots LinkDesktopWebControlAttributeSlots, fallback func(any, string) (legacy.Text, error)) func(any, string) (legacy.Text, error) {
	return func(control any, property string) (legacy.Text, error) {
		var read func(any) (legacy.Text, error)
		switch property {
		case "AccessKey":
			read = slots.AccessKey
		case "ToolTip":
			read = slots.ToolTip
		}
		if read != nil {
			return read(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return nil, linkDesktopWebControlAttributePending("unresolved virtual get_" + property)
	}
}

func LinkDesktopWebControlAttributeInt32Reader(slots LinkDesktopWebControlAttributeSlots, fallback func(any, string) (int32, error)) func(any, string) (int32, error) {
	return func(control any, property string) (int32, error) {
		if property == "TabIndex" && slots.TabIndex != nil {
			index, err := slots.TabIndex(control)
			// The original renderer sign-extends the Int16 return into its Int32 local.
			return int32(index), err
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return 0, linkDesktopWebControlAttributePending("unresolved virtual get_" + property)
	}
}

func LinkDesktopWebControlAttributeRenderSteps(p LinkDesktopWebControlRenderSteps, slots LinkDesktopWebControlAttributeSlots) LinkDesktopWebControlRenderSteps {
	p.Text = LinkDesktopWebControlAttributeTextReader(slots, p.Text)
	p.Int32 = LinkDesktopWebControlAttributeInt32Reader(slots, p.Int32)
	return p
}
