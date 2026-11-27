package render

import "kelin-go/internal/legacy"

type LinkDesktopTextBoxModeReadonlySteps struct {
	Control          any
	ViewState        func(control any) (any, error)
	StateItem        func(state any, key legacy.Text) (any, error)
	UnboxTextBoxMode func(value any) (int32, error)
}

func linkDesktopTextBoxModePending(stage string) error {
	return linkDesktopStandardControlPending("TextBox mode " + stage)
}

// RVA1313628/29 IL bytes: the storage key is Mode, not TextMode. A non-null
// value undergoes the distinct TextBoxMode enum unbox without range checks.
func ReadLinkDesktopTextBoxMode(p LinkDesktopTextBoxModeReadonlySteps) (int32, error) {
	if p.ViewState == nil {
		return 0, linkDesktopTextBoxModePending("virtual Control.get_ViewState")
	}
	state, err := p.ViewState(p.Control)
	if err != nil {
		return 0, err
	}
	if p.StateItem == nil {
		return 0, linkDesktopTextBoxModePending("StateBag.get_Item(Mode)")
	}
	value, err := p.StateItem(state, legacy.TextFromString("Mode"))
	if err != nil {
		return 0, err
	}
	if value == nil {
		return 0, nil
	}
	if p.UnboxTextBoxMode == nil {
		return 0, linkDesktopTextBoxModePending("unbox.any System.Web.UI.WebControls.TextBoxMode")
	}
	mode, err := p.UnboxTextBoxMode(value)
	if err != nil {
		return 0, err
	}
	return mode, nil
}

// Select the original getter body explicitly after resolving actual virtual
// slots; this factory does not infer a base implementation for subclasses.
func LinkDesktopTextBoxModeBaseSlot(p LinkDesktopTextBoxModeReadonlySteps) func(any) (int32, error) {
	return func(control any) (int32, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopTextBoxMode(steps)
	}
}

func LinkDesktopTextBoxModeInt32Reader(slot func(any) (int32, error), fallback func(any, string) (int32, error)) func(any, string) (int32, error) {
	return func(control any, property string) (int32, error) {
		if property == "TextMode" && slot != nil {
			return slot(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return 0, linkDesktopTextBoxModePending("unresolved virtual get_" + property)
	}
}

func LinkDesktopTextBoxModeRenderSteps(p LinkDesktopStandardTextBoxRenderSteps, slot func(any) (int32, error)) LinkDesktopStandardTextBoxRenderSteps {
	p.Int32 = LinkDesktopTextBoxModeInt32Reader(slot, p.Int32)
	return p
}
