package render

type LinkDesktopWebControlEnabledReadonlySteps struct {
	Control     any
	ControlFlag func(control any, mask int32) (bool, error)
	Parent      func(control any) (any, error)
}

// IsEnabled is nonvirtual and has no override slot. These two properties do.
type LinkDesktopWebControlEnabledSlots struct {
	Enabled                 func(control any) (bool, error)
	RequiresLegacyRendering func(control any) (bool, error)
}

func linkDesktopWebControlEnabledPending(stage string) error {
	return linkDesktopWebControlPending("enabled readonly " + stage)
}

func (p LinkDesktopWebControlEnabledReadonlySteps) disabled(control any) (bool, error) {
	if p.ControlFlag == nil {
		return false, linkDesktopWebControlEnabledPending("Control.flags.get_Item(524288)")
	}
	return p.ControlFlag(control, 524288)
}

// Original RVA994788/20 bytes: invert the owner's raw Control.flags bit.
func ReadLinkDesktopWebControlEnabled(p LinkDesktopWebControlEnabledReadonlySteps) (bool, error) {
	disabled, err := p.disabled(p.Control)
	if err != nil {
		return false, err
	}
	return !disabled, nil
}

// Original RVA995068/36 bytes reads the inherited Control.flags field on ALL
// ancestors. It never casts to WebControl or calls virtual get_Enabled.
func ReadLinkDesktopWebControlIsEnabled(p LinkDesktopWebControlEnabledReadonlySteps) (bool, error) {
	control := p.Control
	for control != nil {
		disabled, err := p.disabled(control)
		if err != nil {
			return false, err
		}
		if disabled {
			return false, nil
		}
		if p.Parent == nil {
			return false, linkDesktopWebControlEnabledPending("virtual Control.get_Parent")
		}
		control, err = p.Parent(control)
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

func ReadLinkDesktopWebControlRequiresLegacyRendering() bool { return false }

// Explicitly select the two original virtual bodies after slot resolution.
// This does not automatically assign base bodies to unknown subclasses.
func LinkDesktopWebControlEnabledBaseSlots(p LinkDesktopWebControlEnabledReadonlySteps) LinkDesktopWebControlEnabledSlots {
	return LinkDesktopWebControlEnabledSlots{
		Enabled: func(control any) (bool, error) {
			steps := p
			steps.Control = control
			return ReadLinkDesktopWebControlEnabled(steps)
		},
		RequiresLegacyRendering: func(any) (bool, error) {
			return ReadLinkDesktopWebControlRequiresLegacyRendering(), nil
		},
	}
}

func LinkDesktopWebControlEnabledBooleanReader(raw LinkDesktopWebControlEnabledReadonlySteps, slots LinkDesktopWebControlEnabledSlots, fallback func(any, string) (bool, error)) func(any, string) (bool, error) {
	return func(control any, property string) (bool, error) {
		var read func(any) (bool, error)
		switch property {
		case "Enabled":
			read = slots.Enabled
		case "RequiresLegacyRendering":
			read = slots.RequiresLegacyRendering
		case "IsEnabled":
			// The original renderer uses call, not virtual dispatch, for this getter.
			steps := raw
			steps.Control = control
			return ReadLinkDesktopWebControlIsEnabled(steps)
		}
		if read != nil {
			return read(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return false, linkDesktopWebControlEnabledPending("unresolved virtual get_" + property)
	}
}

func LinkDesktopWebControlEnabledRenderSteps(p LinkDesktopWebControlRenderSteps, raw LinkDesktopWebControlEnabledReadonlySteps, slots LinkDesktopWebControlEnabledSlots) LinkDesktopWebControlRenderSteps {
	p.Boolean = LinkDesktopWebControlEnabledBooleanReader(raw, slots, p.Boolean)
	return p
}

func LinkDesktopTextBoxEnabledRenderSteps(p LinkDesktopStandardTextBoxRenderSteps, raw LinkDesktopWebControlEnabledReadonlySteps, slots LinkDesktopWebControlEnabledSlots) LinkDesktopStandardTextBoxRenderSteps {
	p.Boolean = LinkDesktopWebControlEnabledBooleanReader(raw, slots, p.Boolean)
	return p
}

func LinkDesktopButtonEnabledRenderSteps(p LinkDesktopStandardButtonRenderSteps, raw LinkDesktopWebControlEnabledReadonlySteps, slots LinkDesktopWebControlEnabledSlots) LinkDesktopStandardButtonRenderSteps {
	p.Boolean = LinkDesktopWebControlEnabledBooleanReader(raw, slots, p.Boolean)
	return p
}

func LinkDesktopListEnabledRenderSteps(p LinkDesktopStandardListRenderSteps, raw LinkDesktopWebControlEnabledReadonlySteps, slots LinkDesktopWebControlEnabledSlots) LinkDesktopStandardListRenderSteps {
	p.Boolean = LinkDesktopWebControlEnabledBooleanReader(raw, slots, p.Boolean)
	return p
}
