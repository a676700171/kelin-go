package render

import "kelin-go/internal/legacy"

// Explicit original getter selection for nonvirtual Method/DefaultButton/Action.
// Name keeps a resolved virtual slot (or the previous Name provider), otherwise
// the original Name body calls virtual UniqueID. Unknown properties stay host.
func LinkDesktopHtmlFormReadonlyTextReader(template LinkDesktopHtmlFormActionSteps, name func(any) (legacy.Text, error), fallback func(any, string) (legacy.Text, error)) func(any, string) (legacy.Text, error) {
	return func(control any, property string) (legacy.Text, error) {
		steps := template
		steps.Host.Control = control
		switch property {
		case "Name":
			if name != nil {
				return name(control)
			}
			if fallback != nil {
				return fallback(control, property)
			}
			return GetLinkDesktopHtmlFormName(steps)
		case "Method":
			return GetLinkDesktopHtmlFormMethod(steps)
		case "DefaultButton":
			return GetLinkDesktopHtmlFormDefaultButton(steps)
		case "Action":
			return GetLinkDesktopHtmlFormActionProperty(steps)
		default:
			if fallback == nil {
				return nil, linkDesktopHtmlFormActionPending("unresolved property " + property)
			}
			return fallback(control, property)
		}
	}
}

func LinkDesktopHtmlFormActionAttributeReader(template LinkDesktopHtmlFormActionSteps) func(any) (legacy.Text, error) {
	return func(control any) (legacy.Text, error) {
		steps := template
		steps.Host.Control = control
		return GetLinkDesktopHtmlFormActionAttribute(steps)
	}
}

// Use this when selecting the original readonly getters. Shared attribute and
// string providers fill only absent action dependencies; explicit ones remain.
// The actual render Host, not a stale action template Host, supplies all owners.
func LinkDesktopHtmlFormReadonlyRenderSteps(p LinkDesktopHtmlFormAttributesSteps, action LinkDesktopHtmlFormActionSteps, name func(any) (legacy.Text, error)) LinkDesktopHtmlFormAttributesSteps {
	action.Host = p.Host
	if action.AttributeItem == nil {
		action.AttributeItem = p.AttributeItem
	}
	if action.StringIsNullOrEmpty == nil {
		action.StringIsNullOrEmpty = p.StringIsNullOrEmpty
	}
	p.Text = LinkDesktopHtmlFormReadonlyTextReader(action, name, p.Text)
	if p.GetActionAttribute == nil {
		p.GetActionAttribute = LinkDesktopHtmlFormActionAttributeReader(action)
	}
	return p
}

// Configure fresh Host/getter bindings per render before selecting the existing
// Form base pipeline. Writer output, virtual render slots and Page state remain
// supplied by the caller; no pending writer/field/path dependency is replaced.
func LinkDesktopHtmlFormReadonlyBaseRenderer(template LinkDesktopHtmlHeadFormRenderSteps, attributes LinkDesktopHtmlFormAttributesSteps, action LinkDesktopHtmlFormActionSteps, name func(any) (legacy.Text, error)) func(any, any) error {
	return func(control, writer any) error {
		steps := template
		steps.Control, steps.Writer = control, writer
		attrs := attributes
		attrs.Host = steps
		attrs = LinkDesktopHtmlFormReadonlyRenderSteps(attrs, action, name)
		return RenderLinkDesktopHtmlForm(LinkDesktopHtmlFormBaseRenderSteps(steps, attrs))
	}
}
