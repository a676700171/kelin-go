package render

// Same-owner runtime providers implement the nonvirtual ControlStyleCreated and
// ControlStyle getters. A base property read never creates Style when unset.
type LinkDesktopWebControlStyleReadonlySteps struct {
	Control             any
	ControlStyleCreated func(control any) (bool, error)
	ControlStyle        func(control any) (any, error)
	StyleUnit           func(style any, property string) (any, error)
	StyleBorderStyle    func(style any) (int32, error)
	UnitEmpty           func() (any, error)
}

func linkDesktopWebControlStyleReadonlyPending(stage string) error {
	return linkDesktopStandardControlPending("WebControl style readonly " + stage)
}
func (p LinkDesktopWebControlStyleReadonlySteps) created() (bool, error) {
	if p.ControlStyleCreated == nil {
		return false, linkDesktopWebControlStyleReadonlyPending("nonvirtual get_ControlStyleCreated")
	}
	return p.ControlStyleCreated(p.Control)
}
func (p LinkDesktopWebControlStyleReadonlySteps) style() (any, error) {
	if p.ControlStyle == nil {
		return nil, linkDesktopWebControlStyleReadonlyPending("nonvirtual get_ControlStyle")
	}
	return p.ControlStyle(p.Control)
}

// BorderWidth/Height/Width each have a 26-byte body: created gate, then either
// original Unit.Empty or ControlStyle + callvirt the nonvirtual Style getter.
func ReadLinkDesktopWebControlStyleUnit(p LinkDesktopWebControlStyleReadonlySteps, property string) (any, error) {
	switch property {
	case "BorderWidth", "Height", "Width":
	default:
		return nil, linkDesktopWebControlStyleReadonlyPending("unobserved Unit property " + property)
	}
	created, err := p.created()
	if err != nil {
		return nil, err
	}
	if !created {
		if p.UnitEmpty == nil {
			return nil, linkDesktopWebControlStyleReadonlyPending("ldsfld Unit.Empty")
		}
		return p.UnitEmpty()
	}
	style, err := p.style()
	if err != nil {
		return nil, err
	}
	if p.StyleUnit == nil {
		return nil, linkDesktopWebControlStyleReadonlyPending("callvirt Style.get_" + property)
	}
	return p.StyleUnit(style, property)
}

// BorderStyle RVA994586/22 returns zero for an uncreated Style, without loading
// Unit.Empty, consulting state or calling get_ControlStyle.
func ReadLinkDesktopWebControlBorderStyle(p LinkDesktopWebControlStyleReadonlySteps) (int32, error) {
	created, err := p.created()
	if err != nil || !created {
		return 0, err
	}
	style, err := p.style()
	if err != nil {
		return 0, err
	}
	if p.StyleBorderStyle == nil {
		return 0, linkDesktopWebControlStyleReadonlyPending("callvirt Style.get_BorderStyle")
	}
	return p.StyleBorderStyle(style)
}

// Preserve explicitly supplied owner adapters rather than binding their virtual
// output properties back into this base getter and creating recursion.
func LinkDesktopWebControlStyleReadonlyControlSteps(p LinkDesktopWebControlStyleReadonlySteps, h LinkDesktopWebControlRenderSteps) LinkDesktopWebControlStyleReadonlySteps {
	if p.ControlStyleCreated == nil {
		p.ControlStyleCreated = func(control any) (bool, error) {
			if h.Boolean == nil {
				return false, linkDesktopWebControlStyleReadonlyPending("nonvirtual get_ControlStyleCreated")
			}
			return h.Boolean(control, "ControlStyleCreated")
		}
	}
	if p.ControlStyle == nil {
		p.ControlStyle = h.ControlStyle
	}
	return p
}

// callvirt null checking belongs BEFORE the Style body, not its setBits read.
// CLR null is a nil interface; runtime adapters must not return typed Go nils.
func LinkDesktopWebControlStyleReadonlyStyleSteps(p LinkDesktopWebControlStyleReadonlySteps, h LinkDesktopStyleReadonlySteps) LinkDesktopWebControlStyleReadonlySteps {
	p.StyleUnit = func(style any, property string) (any, error) {
		if style == nil {
			return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		steps := h
		steps.Style = style
		return ReadLinkDesktopStyleUnit(steps, property)
	}
	p.StyleBorderStyle = func(style any) (int32, error) {
		if style == nil {
			return 0, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		steps := h
		steps.Style = style
		return ReadLinkDesktopStyleBorderStyle(steps)
	}
	if p.UnitEmpty == nil {
		p.UnitEmpty = h.UnitEmpty
	}
	return p
}

// An explicit base-property dispatcher. Non-border numeric properties (for
// example TabIndex) retain the caller's original fallback and range semantics.
func LinkDesktopWebControlStyleReadonlyInt32Reader(p LinkDesktopWebControlStyleReadonlySteps, fallback func(any, string) (int32, error)) func(any, string) (int32, error) {
	return func(control any, property string) (int32, error) {
		if property != "BorderStyle" {
			if fallback == nil {
				return 0, linkDesktopWebControlStyleReadonlyPending("unbound Int32 property " + property)
			}
			return fallback(control, property)
		}
		steps := p
		steps.Control = control
		return ReadLinkDesktopWebControlBorderStyle(steps)
	}
}

// Fill only absent virtual property slots. Existing derived providers stay
// intact; callers wanting the base BorderStyle + TabIndex dispatch opt in above.
func LinkDesktopWebControlStyleReadonlyRenderSteps(p LinkDesktopWebControlRenderSteps, h LinkDesktopWebControlStyleReadonlySteps) LinkDesktopWebControlRenderSteps {
	if p.Unit == nil {
		p.Unit = func(control any, property string) (any, error) {
			steps := h
			steps.Control = control
			return ReadLinkDesktopWebControlStyleUnit(steps, property)
		}
	}
	if p.Int32 == nil {
		p.Int32 = LinkDesktopWebControlStyleReadonlyInt32Reader(h, nil)
	}
	return p
}
