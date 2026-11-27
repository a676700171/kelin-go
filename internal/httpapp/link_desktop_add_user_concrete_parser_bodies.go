package httpapp

import "slices"

// These are the captured virtual method bodies, not a fallback selected from
// an ID or rendered tag. Resolver/type evidence must choose them at binding.
// The final IParserAccessor method calls the selected virtual parser exactly
// once. The typed ordered bridge already passes only actual Control objects.
func (h *linkDesktopAddUserConcreteParser) originalControlParsed(parent, child *linkDesktopControlRuntime) error {
	if child == nil {
		return nil
	}
	b, err := h.binding(parent)
	if err != nil {
		return err
	}
	return b.addToCurrentCollection(child)
}

func (h *linkDesktopAddUserConcreteParser) originalHtmlTitleParsed(parent, child *linkDesktopControlRuntime) error {
	if child == nil {
		return h.originalControlParsed(parent, child)
	}
	b, err := h.binding(parent)
	if err != nil {
		return err
	}
	if b.Object == nil || b.Object.Kind != linkDesktopAddUserOrderedHtmlTitle {
		return linkDesktopStateObjectPending("actual HtmlTitle parser receiver")
	}
	if err := h.registered(child); err != nil {
		return err
	}
	object := h.Provider.Objects[child]
	if object == nil || !object.ConstructorDone {
		return linkDesktopStateObjectPending("actual HtmlTitle parsed object type")
	}
	switch object.Kind {
	case linkDesktopAddUserOrderedLiteral:
		// 06003858 invokes LiteralControl.get_Text then writes _text. The saved
		// exact LiteralControl getter is a raw field read. It does NOT attach the
		// literal or allocate a title ControlCollection.
		b.Object.TitleText = slices.Clone(object.LiteralText)
		return nil
	case linkDesktopAddUserOrderedResourceLiteral:
		// isinst accepts this LiteralControl subtype, but its virtual get_Text
		// still needs its own real body. Do not substitute its unused _text.
		return linkDesktopStateObjectPending("ResourceBasedLiteralControl virtual get_Text for HtmlTitle parser")
	default:
		// HtmlTitle calls the Control base parser nonvirtually for other Controls.
		return h.originalControlParsed(parent, child)
	}
}
