package render

import "kelin-go/internal/legacy"

// Actual StateBag/dirty storage and WebControl's full state save are runtime
// providers. This is the selected derived TextBox body, not a new state format.
type LinkDesktopTextBoxViewStateSteps struct {
	Control           any
	SaveTextViewState func(control any) (bool, error)
	ViewState         func(control any) (any, error)
	SetItemDirty      func(state any, key legacy.Text, dirty bool) error
	BaseSave          func(control any) (any, error)
}

func linkDesktopTextBoxViewStatePending(stage string) error {
	return linkDesktopStandardControlPending("TextBox ViewState " + stage)
}

// Original TextBox.SaveViewState RVA1315607/32: predicate FIRST, optional
// virtual ViewState + SetItemDirty("Text",false),then NONVIRTUAL base Save.
func SaveLinkDesktopTextBoxViewState(p LinkDesktopTextBoxViewStateSteps) (any, error) {
	if p.SaveTextViewState == nil {
		return nil, linkDesktopTextBoxViewStatePending("nonvirtual private SaveTextViewState")
	}
	save, err := p.SaveTextViewState(p.Control)
	if err != nil {
		return nil, err
	}
	if !save {
		if p.ViewState == nil {
			return nil, linkDesktopTextBoxViewStatePending("virtual Control.get_ViewState")
		}
		state, err := p.ViewState(p.Control)
		if err != nil {
			return nil, err
		}
		if p.SetItemDirty == nil {
			return nil, linkDesktopTextBoxViewStatePending("callvirt StateBag.SetItemDirty")
		}
		if err := p.SetItemDirty(state, legacy.Text{'T', 'e', 'x', 't'}, false); err != nil {
			return nil, err
		}
	}
	if p.BaseSave == nil {
		return nil, linkDesktopTextBoxViewStatePending("nonvirtual WebControl.SaveViewState")
	}
	return p.BaseSave(p.Control)
}

// Select the already-supplied original private predicate body explicitly.
// Do not freeze the template's owner or replace a supplied exact helper host.
func LinkDesktopTextBoxViewStateSaveBinding(p LinkDesktopTextBoxViewStateSteps, state LinkDesktopTextBoxSaveStateSteps) LinkDesktopTextBoxViewStateSteps {
	if p.SaveTextViewState == nil {
		p.SaveTextViewState = func(control any) (bool, error) {
			steps := state
			steps.Control = control
			return ReadLinkDesktopTextBoxSaveTextViewState(steps)
		}
	}
	return p
}
