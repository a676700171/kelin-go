package render

import "kelin-go/internal/legacy"

// Page/registration/storage services remain the actual runtime hosts. Base
// OnPreRender, IsEnabled and SaveSelectedIndices calls are nonvirtual bodies.
type LinkDesktopListControlPreRenderSteps struct {
	Control, Event               any
	BaseOnPreRender              func(control, event any) error
	Page                         func(control any) (any, error)
	IsEnabled                    func(control any) (bool, error)
	AutoPostBack                 func(control any) (bool, error)
	CausesValidation             func(control any) (bool, error)
	ValidationGroup              func(control any) (legacy.Text, error)
	GetValidators                func(page any, group legacy.Text) (any, error)
	ValidatorCount               func(validators any) (int32, error)
	RegisterPostBackScript       func(page any) error
	RegisterFocusScript          func(page any) error
	RegisterWebFormsScript       func(page any) error
	SaveSelectedIndicesViewState func(control any) (bool, error)
	RegisterEnabledControl       func(page, control any) error
}

func linkDesktopListControlPreRenderPending(stage string) error {
	return linkDesktopStandardControlPending("ListControl pre-render " + stage)
}

func (p LinkDesktopListControlPreRenderSteps) page() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopListControlPreRenderPending("virtual Control.get_Page")
	}
	return p.Page(p.Control)
}

func (p LinkDesktopListControlPreRenderSteps) register(host func(any) error, stage string) error {
	page, err := p.page()
	if err != nil {
		return err
	}
	if host == nil {
		return linkDesktopListControlPreRenderPending(stage)
	}
	return host(page)
}

// Original ListControl.OnPreRender RVA1021304/118. Every Page occurrence is
// a fresh virtual read; completed registrations survive subsequent failures.
func PreRenderLinkDesktopListControl(p LinkDesktopListControlPreRenderSteps) error {
	if p.BaseOnPreRender == nil {
		return linkDesktopListControlPreRenderPending("nonvirtual BaseDataBoundControl.OnPreRender")
	}
	if err := p.BaseOnPreRender(p.Control, p.Event); err != nil {
		return err
	}
	page, err := p.page()
	if err != nil || page == nil {
		return err
	}
	if p.IsEnabled == nil {
		return linkDesktopListControlPreRenderPending("nonvirtual WebControl.get_IsEnabled")
	}
	enabled, err := p.IsEnabled(p.Control)
	if err != nil || !enabled {
		return err
	}
	if p.AutoPostBack == nil {
		return linkDesktopListControlPreRenderPending("virtual ListControl.get_AutoPostBack")
	}
	auto, err := p.AutoPostBack(p.Control)
	if err != nil {
		return err
	}
	if auto {
		if err := p.register(p.RegisterPostBackScript, "callvirt Page.RegisterPostBackScript"); err != nil {
			return err
		}
		if err := p.register(p.RegisterFocusScript, "callvirt Page.RegisterFocusScript"); err != nil {
			return err
		}
		if p.CausesValidation == nil {
			return linkDesktopListControlPreRenderPending("virtual ListControl.get_CausesValidation")
		}
		causes, err := p.CausesValidation(p.Control)
		if err != nil {
			return err
		}
		if causes {
			page, err := p.page()
			if err != nil {
				return err
			}
			if p.ValidationGroup == nil {
				return linkDesktopListControlPreRenderPending("virtual ListControl.get_ValidationGroup")
			}
			group, err := p.ValidationGroup(p.Control)
			if err != nil {
				return err
			}
			if p.GetValidators == nil {
				return linkDesktopListControlPreRenderPending("callvirt Page.GetValidators(String)")
			}
			validators, err := p.GetValidators(page, group)
			if err != nil {
				return err
			}
			if p.ValidatorCount == nil {
				return linkDesktopListControlPreRenderPending("callvirt ValidatorCollection.get_Count")
			}
			count, err := p.ValidatorCount(validators)
			if err != nil {
				return err
			}
			if count > 0 {
				if err := p.register(p.RegisterWebFormsScript, "callvirt Page.RegisterWebFormsScript"); err != nil {
					return err
				}
			}
		}
	}
	if p.SaveSelectedIndicesViewState == nil {
		return linkDesktopListControlPreRenderPending("nonvirtual ListControl.get_SaveSelectedIndicesViewState")
	}
	save, err := p.SaveSelectedIndicesViewState(p.Control)
	if err != nil || save {
		return err
	}
	page, err = p.page()
	if err != nil {
		return err
	}
	if p.RegisterEnabledControl == nil {
		return linkDesktopListControlPreRenderPending("callvirt Page.RegisterEnabledControl(Control)")
	}
	return p.RegisterEnabledControl(page, p.Control)
}

// Explicitly select the already-supplied original selection-state body. The
// callback forwards the current control argument, not the template's owner.
func LinkDesktopListControlPreRenderStateBindings(p LinkDesktopListControlPreRenderSteps, state LinkDesktopListControlStateSteps) LinkDesktopListControlPreRenderSteps {
	if p.Page == nil {
		p.Page = state.Page
	}
	if p.IsEnabled == nil {
		p.IsEnabled = state.IsEnabled
	}
	if p.AutoPostBack == nil {
		p.AutoPostBack = state.AutoPostBack
	}
	if p.SaveSelectedIndicesViewState == nil {
		p.SaveSelectedIndicesViewState = func(control any) (bool, error) {
			steps := state
			steps.Control = control
			return ReadLinkDesktopListControlSaveSelectedIndices(steps)
		}
	}
	return p
}
