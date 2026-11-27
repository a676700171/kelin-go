package render

import "kelin-go/internal/legacy"

// Select only missing base virtual slots. Actual Control/Writer arguments are
// copied at each call; the runtime still owns RenderControl and derived dispatch.
func LinkDesktopHtmlControlBaseRenderSteps(p LinkDesktopHtmlHeadFormRenderSteps) LinkDesktopHtmlHeadFormRenderSteps {
	if p.RenderAttributes == nil {
		p.RenderAttributes = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopHtmlControlAttributes(steps)
		}
	}
	if p.RenderBeginTag == nil {
		p.RenderBeginTag = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopHtmlBeginTag(steps)
		}
	}
	return p
}

func LinkDesktopHtmlContainerBaseRenderSteps(p LinkDesktopHtmlHeadFormRenderSteps) LinkDesktopHtmlHeadFormRenderSteps {
	if p.RenderAttributes == nil {
		p.RenderAttributes = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopHtmlContainerAttributes(steps)
		}
	}
	if p.RenderChildren == nil {
		p.RenderChildren = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return steps.baseChildren()
		}
	}
	if p.RenderEndTag == nil {
		p.RenderEndTag = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopHtmlEndTag(steps)
		}
	}
	return LinkDesktopHtmlControlBaseRenderSteps(p)
}

// HtmlHead -> HtmlGenericControl -> HtmlContainerControl. Metadata shows no
// intervening Render/attributes/begin/end override, only Head.RenderChildren.
func LinkDesktopHtmlHeadBaseRenderSteps(p LinkDesktopHtmlHeadFormRenderSteps) LinkDesktopHtmlHeadFormRenderSteps {
	if p.RenderChildren == nil {
		p.RenderChildren = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopHtmlHeadChildren(steps)
		}
	}
	return LinkDesktopHtmlContainerBaseRenderSteps(p)
}

// The form attributes body uses the same fully configured Host, not the
// attributes template's stale owner or a generic container attribute fallback.
func LinkDesktopHtmlFormBaseRenderSteps(p LinkDesktopHtmlHeadFormRenderSteps, attributes LinkDesktopHtmlFormAttributesSteps) LinkDesktopHtmlHeadFormRenderSteps {
	if p.RenderAttributes == nil {
		p.RenderAttributes = func(control, writer any) error {
			steps := attributes
			steps.Host = p
			steps.Host.Control, steps.Host.Writer = control, writer
			return RenderLinkDesktopHtmlFormAttributes(steps)
		}
	}
	if p.RenderChildren == nil {
		p.RenderChildren = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopHtmlFormChildren(steps)
		}
	}
	p = LinkDesktopHtmlContainerBaseRenderSteps(p)
	if p.BaseContainerRender == nil {
		p.BaseContainerRender = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopHtmlContainer(steps)
		}
	}
	return p
}

func LinkDesktopHtmlControlBaseRenderer(template LinkDesktopHtmlHeadFormRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		steps := template
		steps.Control, steps.Writer = control, writer
		return RenderLinkDesktopHtmlControl(LinkDesktopHtmlControlBaseRenderSteps(steps))
	}
}

func LinkDesktopHtmlContainerBaseRenderer(template LinkDesktopHtmlHeadFormRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		steps := template
		steps.Control, steps.Writer = control, writer
		return RenderLinkDesktopHtmlContainer(LinkDesktopHtmlContainerBaseRenderSteps(steps))
	}
}

func LinkDesktopHtmlHeadBaseRenderer(template LinkDesktopHtmlHeadFormRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		steps := template
		steps.Control, steps.Writer = control, writer
		return RenderLinkDesktopHtmlContainer(LinkDesktopHtmlHeadBaseRenderSteps(steps))
	}
}

func LinkDesktopHtmlFormBaseRenderer(template LinkDesktopHtmlHeadFormRenderSteps, attributes LinkDesktopHtmlFormAttributesSteps) func(any, any) error {
	return func(control, writer any) error {
		steps := template
		steps.Control, steps.Writer = control, writer
		return RenderLinkDesktopHtmlForm(LinkDesktopHtmlFormBaseRenderSteps(steps, attributes))
	}
}

// Explicit concrete output binding. Raw begin/end/attributes do not use enum
// queues, while the Head fallback title does use RenderBeginTag/RenderEndTag.
func LinkDesktopHtmlHeadFormHtmlWriterSteps(p LinkDesktopHtmlHeadFormRenderSteps) LinkDesktopHtmlHeadFormRenderSteps {
	output := LinkDesktopHtmlTextWriterStandardOutput()
	content := LinkDesktopHtmlContentHtmlWriterSteps(LinkDesktopHtmlContentRenderSteps{})
	p.WriteBeginTag, p.WriteEndTag = output.WriteBeginTag, output.WriteEndTag
	p.WriteAttribute, p.WriteChar = output.WriteAttribute, output.WriteChar
	p.WriteText, p.BeginEnumTag, p.EndTag = content.WriteText, content.BeginEnumTag, content.EndTag
	p.WriteLineText = func(writer any, value legacy.Text) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.WriteLineText(value)
	}
	p.InnerWriter = func(writer any) (any, error) {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return nil, err
		}
		return w.InnerWriter(), nil
	}
	return p
}

// Leave IsValidFormAttribute and all state/enumerator/action/event providers
// intact: writer type dispatch for that virtual method is still a host boundary.
func LinkDesktopHtmlFormAttributesHtmlWriterSteps(p LinkDesktopHtmlFormAttributesSteps) LinkDesktopHtmlFormAttributesSteps {
	p.Host = LinkDesktopHtmlHeadFormHtmlWriterSteps(p.Host)
	p.WriteEncodedAttribute = LinkDesktopHtmlTextWriterStandardOutput().WriteEncodedAttribute
	return p
}
