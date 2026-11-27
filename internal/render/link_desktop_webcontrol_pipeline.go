package render

import "kelin-go/internal/legacy"

// Fill only missing virtual slots with the already ported base bodies. Each
// callback uses its actual arguments, not the template's Control/Writer fields.
func LinkDesktopWebControlBaseRenderSteps(p LinkDesktopWebControlRenderSteps) LinkDesktopWebControlRenderSteps {
	if p.TagKey == nil {
		p.TagKey = func(control any) (int32, error) {
			steps := p
			steps.Control = control
			return GetLinkDesktopWebControlTagKey(steps)
		}
	}
	if p.TagName == nil {
		p.TagName = func(control any) (legacy.Text, error) {
			steps := p
			steps.Control = control
			return GetLinkDesktopWebControlTagName(steps)
		}
	}
	if p.AddAttributesToRender == nil {
		p.AddAttributesToRender = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return AddLinkDesktopWebControlAttributes(steps)
		}
	}
	if p.RenderBeginTag == nil {
		p.RenderBeginTag = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopWebControlBeginTag(steps)
		}
	}
	if p.RenderContents == nil {
		p.RenderContents = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopWebControlContents(steps)
		}
	}
	if p.RenderEndTag == nil {
		p.RenderEndTag = func(control, writer any) error {
			steps := p
			steps.Control, steps.Writer = control, writer
			return RenderLinkDesktopWebControlEndTag(steps)
		}
	}
	return p
}

// This is WebControl.Render, not RenderControl: no extra visibility, Page,
// adapter or lifecycle gate is inserted. The runtime still owns that dispatch.
func LinkDesktopWebControlBaseRenderer(template LinkDesktopWebControlRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		steps := template
		steps.Control, steps.Writer = control, writer
		return RenderLinkDesktopWebControl(LinkDesktopWebControlBaseRenderSteps(steps))
	}
}

// Bridge the two-argument Style overload with the actual resolver/control. Do
// not use the one-argument wrapper, which would dispatch with owner=null.
func LinkDesktopWebControlStyleRendererSteps(p LinkDesktopWebControlRenderSteps, template LinkDesktopStyleRenderSteps) LinkDesktopWebControlRenderSteps {
	if p.StyleAddAttributesToRender == nil {
		p.StyleAddAttributesToRender = func(style, writer, control any) error {
			if style == nil {
				return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			if template.AddAttributesToRender != nil {
				return template.AddAttributesToRender(style, writer, control)
			}
			steps := template
			steps.Style, steps.Writer, steps.Resolver = style, writer, control
			return AddLinkDesktopStyleAttributesForOwner(steps)
		}
	}
	return p
}
