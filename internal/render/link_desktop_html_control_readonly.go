package render

import "kelin-go/internal/legacy"

// Raw fields and virtual ViewState are read from the actual Control owner.
// AttributeCollection construction/state tracking remain runtime adapters.
type LinkDesktopHtmlControlReadonlySteps struct {
	Control                any
	TagNameField           func(control any) (legacy.Text, error)
	AttributesField        func(control any) (any, error)
	ViewState              func(control any) (any, error)
	NewAttributeCollection func(bag any) (any, error)
	StoreAttributes        func(control, attributes any) error
	CssStyle               func(attributes any) (any, error)
}

func linkDesktopHtmlControlReadonlyPending(stage string) error {
	return linkDesktopStandardControlPending("HtmlControl readonly " + stage)
}
func (p LinkDesktopHtmlControlReadonlySteps) attributes() (any, error) {
	if p.AttributesField == nil {
		return nil, linkDesktopHtmlControlReadonlyPending("ldfld _attributes")
	}
	return p.AttributesField(p.Control)
}

// get_TagName RVA903355/7 bytes returns the raw field, including null/empty.
func ReadLinkDesktopHtmlControlTagName(p LinkDesktopHtmlControlReadonlySteps) (legacy.Text, error) {
	if p.TagNameField == nil {
		return nil, linkDesktopHtmlControlReadonlyPending("ldfld _tagName")
	}
	return p.TagNameField(p.Control)
}

// get_Attributes RVA903309/32 bytes uses virtual ViewState, NOT a new StateBag.
// There is no TrackViewState call. Both branches return a fresh field read.
func ReadLinkDesktopHtmlControlAttributes(p LinkDesktopHtmlControlReadonlySteps) (any, error) {
	attributes, err := p.attributes()
	if err != nil {
		return nil, err
	}
	if attributes == nil {
		if p.ViewState == nil {
			return nil, linkDesktopHtmlControlReadonlyPending("virtual Control.get_ViewState")
		}
		bag, err := p.ViewState(p.Control)
		if err != nil {
			return nil, err
		}
		if p.NewAttributeCollection == nil {
			return nil, linkDesktopHtmlControlReadonlyPending("new AttributeCollection(StateBag)")
		}
		attributes, err = p.NewAttributeCollection(bag)
		if err != nil {
			return nil, err
		}
		if p.StoreAttributes == nil {
			return nil, linkDesktopHtmlControlReadonlyPending("stfld _attributes")
		}
		if err := p.StoreAttributes(p.Control, attributes); err != nil {
			return nil, err
		}
	}
	return p.attributes()
}

// get_Style RVA903342/12 bytes first evaluates nonvirtual get_Attributes, then
// invokes get_CssStyle on that returned collection (including a null return).
func ReadLinkDesktopHtmlControlStyle(p LinkDesktopHtmlControlReadonlySteps) (any, error) {
	attributes, err := ReadLinkDesktopHtmlControlAttributes(p)
	if err != nil {
		return nil, err
	}
	if p.CssStyle == nil {
		return nil, linkDesktopHtmlControlReadonlyPending("AttributeCollection.get_CssStyle")
	}
	return p.CssStyle(attributes)
}

func LinkDesktopHtmlControlAttributesReader(p LinkDesktopHtmlControlReadonlySteps) func(any) (any, error) {
	return func(control any) (any, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopHtmlControlAttributes(steps)
	}
}
func LinkDesktopHtmlControlTagNameReader(p LinkDesktopHtmlControlReadonlySteps) func(any) (legacy.Text, error) {
	return func(control any) (legacy.Text, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopHtmlControlTagName(steps)
	}
}
func LinkDesktopHtmlControlStyleReader(p LinkDesktopHtmlControlReadonlySteps) func(any) (any, error) {
	return func(control any) (any, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopHtmlControlStyle(steps)
	}
}

// Bind only the base HtmlControl getters. Derived virtual TagName overrides
// must be installed by the host after this binding. Nested Form steps use Host.
func LinkDesktopHtmlControlHeadFormRenderSteps(p LinkDesktopHtmlHeadFormRenderSteps, h LinkDesktopHtmlControlReadonlySteps) LinkDesktopHtmlHeadFormRenderSteps {
	p.TagName = LinkDesktopHtmlControlTagNameReader(h)
	p.Attributes = LinkDesktopHtmlControlAttributesReader(h)
	return p
}

// Bind the existing CssStyle getter to the live collection; no copied bag or
// parallel style state is created here.
func LinkDesktopHtmlControlAttributeCollectionSteps(p LinkDesktopHtmlControlReadonlySteps, h LinkDesktopAttributeCollectionReadonlySteps) LinkDesktopHtmlControlReadonlySteps {
	p.CssStyle = func(attributes any) (any, error) {
		steps := h
		steps.Collection = attributes
		return ReadLinkDesktopAttributeCollectionCssStyle(steps)
	}
	return p
}
