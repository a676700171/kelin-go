package render

type LinkDesktopControlLegacyRenderingReadonlySteps struct {
	Control      any
	Page         func(control any) (any, error)
	PageMode     func(page any) (int32, error)
	DesignMode   func(control any) (bool, error)
	Adapter      func(control any) (any, error)
	XhtmlSection func(control any) (any, error)
	SectionMode  func(section any) (int32, error)
}

func linkDesktopControlLegacyRenderingPending(stage string) error {
	return linkDesktopStandardControlPending("Control legacy rendering " + stage)
}

// Saved RVA851132/53-byte body: one virtual Page call, then Page mode OR the
// no-Page design/adapter/config path. Only the enum value Legacy=1 is true.
func ReadLinkDesktopControlLegacyRendering(p LinkDesktopControlLegacyRenderingReadonlySteps) (bool, error) {
	if p.Page == nil {
		return false, linkDesktopControlLegacyRenderingPending("virtual Control.get_Page")
	}
	page, err := p.Page(p.Control)
	if err != nil {
		return false, err
	}
	if page != nil {
		if p.PageMode == nil {
			return false, linkDesktopControlLegacyRenderingPending("Page.get_XhtmlConformanceMode")
		}
		mode, err := p.PageMode(page)
		if err != nil {
			return false, err
		}
		return mode == 1, nil
	}
	if p.DesignMode == nil {
		return false, linkDesktopControlLegacyRenderingPending("nonvirtual Control.get_DesignMode")
	}
	design, err := p.DesignMode(p.Control)
	if err != nil {
		return false, err
	}
	if design {
		return false, nil
	}
	if p.Adapter == nil {
		return false, linkDesktopControlLegacyRenderingPending("nonvirtual Control.get_Adapter")
	}
	adapter, err := p.Adapter(p.Control)
	if err != nil {
		return false, err
	}
	if adapter != nil {
		return false, nil
	}
	if p.XhtmlSection == nil {
		return false, linkDesktopControlLegacyRenderingPending("Control.GetXhtmlConformanceSection")
	}
	section, err := p.XhtmlSection(p.Control)
	if err != nil {
		return false, err
	}
	if p.SectionMode == nil {
		return false, linkDesktopControlLegacyRenderingPending("XhtmlConformanceSection.get_Mode")
	}
	mode, err := p.SectionMode(section)
	if err != nil {
		return false, err
	}
	return mode == 1, nil
}

func LinkDesktopControlLegacyRenderingReader(raw LinkDesktopControlLegacyRenderingReadonlySteps) func(any) (bool, error) {
	return func(control any) (bool, error) {
		steps := raw
		steps.Control = control
		return ReadLinkDesktopControlLegacyRendering(steps)
	}
}

func LinkDesktopControlLegacyRenderingBooleanReader(raw LinkDesktopControlLegacyRenderingReadonlySteps, fallback func(any, string) (bool, error)) func(any, string) (bool, error) {
	read := LinkDesktopControlLegacyRenderingReader(raw)
	return func(control any, property string) (bool, error) {
		if property == "EnableLegacyRendering" {
			return read(control)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return false, linkDesktopControlLegacyRenderingPending("unresolved get_" + property)
	}
}

func LinkDesktopWebControlLegacyRenderingRenderSteps(p LinkDesktopWebControlRenderSteps, raw LinkDesktopControlLegacyRenderingReadonlySteps) LinkDesktopWebControlRenderSteps {
	p.Boolean = LinkDesktopControlLegacyRenderingBooleanReader(raw, p.Boolean)
	return p
}

func LinkDesktopTextBoxLegacyRenderingRenderSteps(p LinkDesktopStandardTextBoxRenderSteps, raw LinkDesktopControlLegacyRenderingReadonlySteps) LinkDesktopStandardTextBoxRenderSteps {
	p.Boolean = LinkDesktopControlLegacyRenderingBooleanReader(raw, p.Boolean)
	return p
}

func LinkDesktopButtonLegacyRenderingRenderSteps(p LinkDesktopStandardButtonRenderSteps, raw LinkDesktopControlLegacyRenderingReadonlySteps) LinkDesktopStandardButtonRenderSteps {
	p.Boolean = LinkDesktopControlLegacyRenderingBooleanReader(raw, p.Boolean)
	return p
}

func LinkDesktopListLegacyRenderingRenderSteps(p LinkDesktopStandardListRenderSteps, raw LinkDesktopControlLegacyRenderingReadonlySteps) LinkDesktopStandardListRenderSteps {
	p.Boolean = LinkDesktopControlLegacyRenderingBooleanReader(raw, p.Boolean)
	return p
}

func LinkDesktopHtmlFormLegacyRenderingRenderSteps(p LinkDesktopHtmlFormAttributesSteps, raw LinkDesktopControlLegacyRenderingReadonlySteps) LinkDesktopHtmlFormAttributesSteps {
	p.EnableLegacyRendering = LinkDesktopControlLegacyRenderingReader(raw)
	return p
}
