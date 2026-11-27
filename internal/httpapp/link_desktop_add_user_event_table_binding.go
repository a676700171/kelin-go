package httpapp

// These objects are the actual static-key identities used by the typed Control
// adapters. Unmodeled boxed/string/value keys require their own reference binding.
func linkDesktopInputEventKeyReferenceEqual(left, right any) (bool, error) {
	ln, rn := linkDesktopControlStateNull(left), linkDesktopControlStateNull(right)
	if ln || rn {
		return ln && rn, nil
	}
	l, lok := left.(*linkDesktopInputEventKey)
	r, rok := right.(*linkDesktopInputEventKey)
	if !lok || !rok {
		return false, linkDesktopStateObjectPending("actual event key object reference identity")
	}
	return l == r, nil
}

// Install before core Page Load subscription and before any get_Events call.
// This supplies the captured parameterless ctor and actual linked-table Item;
// delegate operations remain explicit providers, never old-map projections.
func bindLinkDesktopAddUserEventTable(h *linkDesktopAddUserSharedEventDispatchHost, steps linkDesktopEventHandlerListSteps) error {
	if h == nil || h.Fields == nil || h.Fields.Provider == nil || h.Fields.Controls == nil || h.Steps.EventItem != nil || h.Fields.Steps.NewEvents != nil {
		return linkDesktopStateObjectPending("fresh canonical EventHandlerList bindings")
	}
	for _, control := range h.Fields.Controls {
		if control == nil || (control.Occasional != nil && !linkDesktopControlStateNull(control.Occasional.Events)) {
			return linkDesktopStateObjectPending("EventHandlerList binding must precede existing events")
		}
	}
	if steps.ReferenceEqual == nil {
		steps.ReferenceEqual = linkDesktopInputEventKeyReferenceEqual
	}
	h.Fields.Steps.NewEvents = func() (any, error) { return newLinkDesktopEventHandlerList(steps), nil }
	h.Steps.EventItem = linkDesktopEventHandlerListItem
	return nil
}

// Button accessors 06003B83/06003B84 both get Events, read EventClick and then
// call the corresponding EventHandlerList method. The generated builder still
// owns fresh delegate construction and remove-before-add, before parent Add.
func bindLinkDesktopAddUserEventTableSubscriptions(c *linkDesktopAddUserOrderedConstruction, h *linkDesktopAddUserSharedEventDispatchHost) error {
	if c == nil || h == nil || h.Style == nil || h.Style.Buttons == nil || h.Style.Web == nil || h.Fields == nil || h.Fields.Provider == nil || c.Page != h.Style.PageRuntime || c.Page == nil || c.Page.Owner != h.Fields.Provider.Owner || c.KnownDelegates == nil || c.Steps.AddClick != nil || c.Steps.RemoveClick != nil {
		return linkDesktopStateObjectPending("fresh same-Page generated event subscription slots")
	}
	accessor := func(control *linkDesktopControlRuntime, d *linkDesktopAddUserOrderedDelegate, remove bool) error {
		if d == nil || !c.KnownDelegates[d] || d.Class != "System.EventHandler" || d.Target != c.Page || linkDesktopControlStateNull(d.Value) {
			return linkDesktopStateObjectPending("actual generated EventHandler target/value provider")
		}
		b := h.Style.Buttons.Controls[control]
		value := linkDesktopAddUserOrderedConstructed{Class: linkDesktopAddUserOrderedButton.class(), Runtime: control}
		if err := h.requireButton(value, b, h.Style.Web[control]); err != nil {
			return err
		}
		valueTable, err := h.Fields.events(control)
		if err != nil {
			return err
		}
		table, err := linkDesktopEventHandlerListReceiver(valueTable)
		if err != nil {
			return err
		}
		if remove {
			return table.removeHandler(linkDesktopButtonClickKey, d.Value)
		}
		return table.addHandler(linkDesktopButtonClickKey, d.Value)
	}
	c.Steps.RemoveClick = func(control *linkDesktopControlRuntime, d *linkDesktopAddUserOrderedDelegate) error {
		return accessor(control, d, true)
	}
	c.Steps.AddClick = func(control *linkDesktopControlRuntime, d *linkDesktopAddUserOrderedDelegate) error {
		return accessor(control, d, false)
	}
	return nil
}
