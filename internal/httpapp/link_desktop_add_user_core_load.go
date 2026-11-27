package httpapp

// Native statics/type/Invoke and concrete virtual dispatch stay explicit. The
// Control body only needs canonical fields, not a manufactured Style/Page host.
type linkDesktopAddUserCoreLoadSteps struct {
	EventLoad          func() (any, error)
	EventItem          func(table, key any) (any, error)
	IsEventHandler     func(any) (any, error)
	InvokeEventHandler func(delegate any, sender *linkDesktopControlRuntime, args any) error
	AdapterControl     func(*linkDesktopControlTreeAdapter) (*linkDesktopControlRuntime, error)
	OnLoadVirtual      func(*linkDesktopControlRuntime, any) error
}

type linkDesktopAddUserCoreLoadHost struct {
	Fields *linkDesktopAddUserSharedFieldHost
	Steps  linkDesktopAddUserCoreLoadSteps
}

func newLinkDesktopAddUserCoreLoadHost(fields *linkDesktopAddUserSharedFieldHost, steps linkDesktopAddUserCoreLoadSteps) (*linkDesktopAddUserCoreLoadHost, error) {
	if fields == nil || fields.Provider == nil || fields.Provider.Owner == nil || fields.Controls == nil {
		return nil, linkDesktopStateObjectPending("core Load same canonical field owner")
	}
	return &linkDesktopAddUserCoreLoadHost{Fields: fields, Steps: steps}, nil
}

func (h *linkDesktopAddUserCoreLoadHost) fields() (*linkDesktopAddUserSharedFieldHost, error) {
	if h == nil || h.Fields == nil || h.Fields.Provider == nil {
		return nil, linkDesktopStateObjectPending("core Load live canonical field host")
	}
	return h.Fields, nil
}

func (h *linkDesktopAddUserCoreLoadHost) eventLoad() (any, error) {
	if h.Steps.EventLoad == nil {
		return nil, linkDesktopStateObjectPending("actual Control.EventLoad0400219B static identity")
	}
	return h.Steps.EventLoad()
}

// Accessors06002E90/06002E91 retain get_Events' table across the static read.
// No delegate/null-key type gate or remove-before-add belongs to these bodies.
func (h *linkDesktopAddUserCoreLoadHost) loadAccessor(r *linkDesktopControlRuntime, handler any, remove bool) error {
	f, err := h.fields()
	if err != nil {
		return err
	}
	tableValue, err := f.events(r)
	if err != nil {
		return err
	}
	key, err := h.eventLoad()
	if err != nil {
		return err
	}
	table, err := linkDesktopEventHandlerListReceiver(tableValue)
	if err != nil {
		return err
	}
	if remove {
		return table.removeHandler(key, handler)
	}
	return table.addHandler(key, handler)
}

func (h *linkDesktopAddUserCoreLoadHost) addLoad(r *linkDesktopControlRuntime, handler any) error {
	return h.loadAccessor(r, handler, false)
}

func (h *linkDesktopAddUserCoreLoadHost) removeLoad(r *linkDesktopControlRuntime, handler any) error {
	return h.loadAccessor(r, handler, true)
}

// OnLoad06002EB4 never calls get_Events. Capture the existing table BEFORE the
// static provider, and the isinst result BEFORE Invoke; do not reread either.
func (h *linkDesktopAddUserCoreLoadHost) onLoad(r *linkDesktopControlRuntime, args any) error {
	f, err := h.fields()
	if err != nil {
		return err
	}
	has, err := f.hasEvents(r)
	if err != nil || !has {
		return err
	}
	control, err := f.control(r)
	if err != nil {
		return err
	}
	if control.Occasional == nil {
		return linkDesktopStateFailure("NullReferenceException", "OnLoad OccasionalFields.Events ldfld")
	}
	table := control.Occasional.Events
	key, err := h.eventLoad()
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(table) {
		return linkDesktopStateFailure("NullReferenceException", "OnLoad EventHandlerList.get_Item callvirt")
	}
	if h.Steps.EventItem == nil {
		return linkDesktopStateObjectPending("actual core Load EventHandlerList.get_Item provider")
	}
	handler, err := h.Steps.EventItem(table, key)
	if err != nil {
		return err
	}
	if h.Steps.IsEventHandler == nil {
		return linkDesktopStateObjectPending("actual core Load isinst EventHandler provider")
	}
	handler, err = h.Steps.IsEventHandler(handler)
	if err != nil || linkDesktopControlStateNull(handler) {
		return err
	}
	if h.Steps.InvokeEventHandler == nil {
		return linkDesktopStateObjectPending("actual core Load EventHandler.Invoke provider")
	}
	return h.Steps.InvokeEventHandler(handler, r, args)
}

// Adapter06002EFF calls its getter, then the returned Control's ACTUAL virtual
// OnLoad. In particular a FreeTextBox override must not be forced through base.
func (h *linkDesktopAddUserCoreLoadHost) adapterOnLoad(adapter *linkDesktopControlTreeAdapter, args any) error {
	if h == nil {
		return linkDesktopStateObjectPending("core Load adapter execution host")
	}
	if adapter == nil {
		return linkDesktopStateFailure("NullReferenceException", "ControlAdapter.get_Control receiver")
	}
	if h.Steps.AdapterControl == nil {
		return linkDesktopStateObjectPending("actual ControlAdapter.get_Control06002EFA provider")
	}
	r, err := h.Steps.AdapterControl(adapter)
	if err != nil {
		return err
	}
	if r == nil {
		return linkDesktopStateFailure("NullReferenceException", "ControlAdapter Control.OnLoad callvirt")
	}
	if h.Steps.OnLoadVirtual == nil {
		return linkDesktopStateObjectPending("actual concrete Control.OnLoad virtual provider")
	}
	return h.Steps.OnLoadVirtual(r, args)
}

// Early field-only binding is usable before SubscribeLoad. It claims no Style
// or generated child subscriptions and never projects the old owner.Events map.
func bindLinkDesktopAddUserCoreLoadEventTable(h *linkDesktopAddUserCoreLoadHost, steps linkDesktopEventHandlerListSteps) error {
	f, err := h.fields()
	if err != nil {
		return err
	}
	if f.Controls == nil || f.Steps.NewEvents != nil || h.Steps.EventItem != nil {
		return linkDesktopStateObjectPending("fresh core Load linked table slots")
	}
	for _, control := range f.Controls {
		if control == nil || (control.Occasional != nil && !linkDesktopControlStateNull(control.Occasional.Events)) {
			return linkDesktopStateObjectPending("core Load table binding before existing Events")
		}
	}
	if steps.ReferenceEqual == nil {
		steps.ReferenceEqual = linkDesktopInputEventKeyReferenceEqual
	}
	f.Steps.NewEvents = func() (any, error) { return newLinkDesktopEventHandlerList(steps), nil }
	h.Steps.EventItem = linkDesktopEventHandlerListItem
	return nil
}
