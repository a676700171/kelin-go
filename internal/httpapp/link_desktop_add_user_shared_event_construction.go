package httpapp

// Select this constructor route instead of bindLinkDesktopOrderedStandardStyle.
// It uses the SAME standard typed bindings, never copies their legacy maps, and
// registers canonical fields before the first base constructor can use Events.
func bindLinkDesktopAddUserSharedEventConstruction(h *linkDesktopAddUserSharedEventDispatchHost, other func(*linkDesktopAddUserOrderedObject) error) error {
	if h == nil || h.Fields == nil || h.Fields.Provider == nil || h.Style == nil || h.Style.Page == nil || h.Style.Page.Owner == nil {
		return linkDesktopStateObjectPending("shared event fresh constructor/Style host")
	}
	p, style := h.Fields.Provider, h.Style
	if p.Owner != style.Page.Owner.Runtime || style.PageRuntime == nil || style.PageRuntime.Owner != p.Owner || p.Steps.ObjectConstructor == nil || p.Steps.InstallCompleted != nil || style.Steps.RequireOriginalConstructor != nil || len(style.Web) != 0 || style.TextBoxes == nil || style.Buttons == nil || style.Dropdowns == nil || style.TextBoxes.Dispatch != style.Page.Owner || style.Buttons.Dispatch != style.Page.Owner || style.Dropdowns.Dispatch != style.Page.Owner {
		return linkDesktopStateObjectPending("shared event unclaimed same-owner constructor slots")
	}
	// The Page constructor must have registered its own fields before Load
	// subscription. Prepare must not manufacture them after that subscription.
	if _, err := h.Fields.control(style.PageRuntime); err != nil {
		return err
	}
	baseConstructor := p.Steps.ObjectConstructor
	p.Steps.ObjectConstructor = func(object *linkDesktopAddUserOrderedObject) error {
		if object == nil || p.Objects[object.Runtime] != object {
			return linkDesktopStateObjectPending("shared event actual allocated constructor receiver")
		}
		if h.Fields.Controls[object.Runtime] == nil {
			if err := h.Fields.bindControl(object.Runtime); err != nil {
				return err
			}
		} else if _, err := h.Fields.control(object.Runtime); err != nil {
			return err
		}
		return baseConstructor(object)
	}
	style.Steps.RequireOriginalConstructor = p.requireOriginalConstructor
	p.Steps.InstallCompleted = func(object *linkDesktopAddUserOrderedObject) error {
		if object == nil || p.Objects[object.Runtime] != object || !object.ConstructorDone || object.AdapterInstalled {
			return linkDesktopStateObjectPending("shared event completed constructor adapter receiver")
		}
		value := linkDesktopAddUserOrderedConstructed{Class: object.Kind.class(), Runtime: object.Runtime}
		switch object.Kind {
		case linkDesktopAddUserOrderedTextBox:
			b, err := style.TextBoxes.bindTextBox(object.Runtime)
			if err != nil {
				return err
			}
			return h.installTextBoxWithStyle(value, b, object.Web)
		case linkDesktopAddUserOrderedButton:
			b, err := style.Buttons.bindButton(object.Runtime)
			if err != nil {
				return err
			}
			if err := style.installButton(value, b, object.Web); err != nil {
				return err
			}
			return h.installButton(value, b, object.Web)
		case linkDesktopAddUserOrderedDropdown:
			b, err := style.Dropdowns.bindOrderedDropDownList(object)
			if err != nil {
				return err
			}
			if err := style.installDropDownList(value, b, object.Web); err != nil {
				return err
			}
			return h.installDropDownList(value, b, object.Web)
		default:
			if other == nil {
				return linkDesktopStateObjectPending("shared event actual non-Web constructor adapter " + object.Kind.class())
			}
			return other(object)
		}
	}
	return nil
}
