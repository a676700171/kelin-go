package httpapp

import (
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Table/delegate operations must be supplied
// from their actual providers; nil operations are pending, not empty/no-op.
// EventItem returns the captured delegate. Invoke must retain that invocation
// list for this call, stop on its first failure, and propagate the same error.
type linkDesktopAddUserSharedEventDispatchSteps struct {
	EventItem                 func(table, key any) (any, error)
	CastEventHandler          func(any) (any, error)
	IsEventHandler            func(any) (any, error)
	InvokeEventHandler        func(delegate any, sender *linkDesktopControlRuntime, args any) error
	CastCommandEventHandler   func(any) (any, error)
	InvokeCommandEventHandler func(delegate any, sender *linkDesktopControlRuntime, args *linkDesktopButtonCommandArgs) error
}

type linkDesktopAddUserSharedEventDispatchHost struct {
	Fields *linkDesktopAddUserSharedFieldHost
	Style  *linkDesktopAddUserOrderedStyleHost
	Steps  linkDesktopAddUserSharedEventDispatchSteps
}

func newLinkDesktopAddUserSharedEventDispatchHost(fields *linkDesktopAddUserSharedFieldHost, style *linkDesktopAddUserOrderedStyleHost, steps linkDesktopAddUserSharedEventDispatchSteps) (*linkDesktopAddUserSharedEventDispatchHost, error) {
	if fields == nil || fields.Provider == nil || style == nil || style.Page == nil || style.Page.Owner == nil || fields.Provider.Owner != style.Page.Owner.Runtime || style.TextBoxes == nil || style.Buttons == nil || style.Dropdowns == nil || style.SaveReceiver == nil {
		return nil, linkDesktopStateObjectPending("shared event same constructor/typed/Style owners")
	}
	if style.TextBoxes.Dispatch != style.Page.Owner || style.Buttons.Dispatch != style.Page.Owner || style.Dropdowns.Dispatch != style.Page.Owner {
		return nil, linkDesktopStateObjectPending("shared event same typed dispatch owner")
	}
	return &linkDesktopAddUserSharedEventDispatchHost{Fields: fields, Style: style, Steps: steps}, nil
}

// This is read-only registration validation: no Ensure, field allocation, Page
// query, legacy Events access, raw-ID inference or late constructor defaults.
func (h *linkDesktopAddUserSharedEventDispatchHost) requireOriginal(value linkDesktopAddUserOrderedConstructed, kind linkDesktopAddUserOrderedObjectKind, web *linkDesktopWebControlStateBinding) error {
	if h == nil || h.Fields == nil || h.Fields.Provider == nil || h.Style == nil || h.Style.Page == nil || h.Style.Page.Owner == nil || h.Style.SaveReceiver == nil || h.Fields.Provider.Owner != h.Style.Page.Owner.Runtime {
		return linkDesktopStateObjectPending("shared event actual same owner")
	}
	if _, err := h.Fields.control(value.Runtime); err != nil {
		return err
	}
	object := h.Fields.Provider.Objects[value.Runtime]
	if object == nil || object.Runtime != value.Runtime || object.Kind != kind || value.Class != kind.class() {
		return linkDesktopStateObjectPending("shared event original constructed kind/registry")
	}
	if err := h.Fields.Provider.requireOriginalConstructor(value, web); err != nil {
		return err
	}
	return h.Style.registered(value.Runtime)
}

func (h *linkDesktopAddUserSharedEventDispatchHost) requireTextBox(value linkDesktopAddUserOrderedConstructed, b *linkDesktopTextBoxStateBinding, web *linkDesktopWebControlStateBinding) error {
	if h == nil || h.Style == nil || h.Style.TextBoxes == nil || b == nil || b.Owner != h.Style.TextBoxes || b.Runtime != value.Runtime || b.Owner.Controls[b.Runtime] != b {
		return linkDesktopStateObjectPending("shared event same TextBox typed binding")
	}
	return h.requireOriginal(value, linkDesktopAddUserOrderedTextBox, web)
}

func (h *linkDesktopAddUserSharedEventDispatchHost) requireButton(value linkDesktopAddUserOrderedConstructed, b *linkDesktopButtonStateBinding, web *linkDesktopWebControlStateBinding) error {
	if h == nil || h.Style == nil || h.Style.Buttons == nil || b == nil || b.Owner != h.Style.Buttons || b.Runtime == nil || b.Runtime != value.Runtime || b.Owner.Controls[b.Runtime] != b || b.Owner.Bubble == nil || b.Owner.Bubble.Runtime != b.Runtime.Owner || b.Owner.Bubble.Slots == nil {
		return linkDesktopStateObjectPending("shared event same Button typed/bubble binding")
	}
	return h.requireOriginal(value, linkDesktopAddUserOrderedButton, web)
}

func (h *linkDesktopAddUserSharedEventDispatchHost) requireDropdown(value linkDesktopAddUserOrderedConstructed, b *linkDesktopDropDownStateBinding, web *linkDesktopWebControlStateBinding) error {
	if h == nil || h.Style == nil || h.Style.Dropdowns == nil || b == nil || b.Owner != h.Style.Dropdowns || b.Runtime != value.Runtime || b.Owner.Controls[b.Runtime] != b || b.Web != web {
		return linkDesktopStateObjectPending("shared event same DropDownList typed/Web binding")
	}
	return h.requireOriginal(value, linkDesktopAddUserOrderedDropdown, web)
}

func (h *linkDesktopAddUserSharedEventDispatchHost) eventItem(table, key any) (any, error) {
	if h.Steps.EventItem == nil {
		return nil, linkDesktopStateObjectPending("actual shared EventHandlerList.get_Item provider")
	}
	return h.Steps.EventItem(table, key)
}

func (h *linkDesktopAddUserSharedEventDispatchHost) invokeEvent(table, key any, sender *linkDesktopControlRuntime, args any, optional bool) error {
	value, err := h.eventItem(table, key)
	if err != nil {
		return err
	}
	if optional {
		if h.Steps.IsEventHandler == nil {
			return linkDesktopStateObjectPending("actual shared isinst EventHandler provider")
		}
		// isinst returns null for another type; castclass must instead fail.
		value, err = h.Steps.IsEventHandler(value)
	} else {
		if h.Steps.CastEventHandler == nil {
			return linkDesktopStateObjectPending("actual shared castclass EventHandler provider")
		}
		value, err = h.Steps.CastEventHandler(value)
	}
	if err != nil || linkDesktopControlStateNull(value) {
		return err
	}
	if h.Steps.InvokeEventHandler == nil {
		return linkDesktopStateObjectPending("actual shared EventHandler.Invoke provider")
	}
	return h.Steps.InvokeEventHandler(value, sender, args)
}

func (h *linkDesktopAddUserSharedEventDispatchHost) raiseEvent(sender *linkDesktopControlRuntime, key any, args any) error {
	table, err := h.Fields.events(sender)
	if err != nil {
		return err
	}
	return h.invokeEvent(table, key, sender, args, false)
}

func (h *linkDesktopAddUserSharedEventDispatchHost) raiseCommand(sender *linkDesktopControlRuntime, args *linkDesktopButtonCommandArgs) error {
	table, err := h.Fields.events(sender)
	if err != nil {
		return err
	}
	value, err := h.eventItem(table, linkDesktopButtonCommandKey)
	if err != nil {
		return err
	}
	if h.Steps.CastCommandEventHandler == nil {
		return linkDesktopStateObjectPending("actual shared castclass CommandEventHandler provider")
	}
	value, err = h.Steps.CastCommandEventHandler(value)
	if err != nil || linkDesktopControlStateNull(value) {
		return err
	}
	if h.Steps.InvokeCommandEventHandler == nil {
		return linkDesktopStateObjectPending("actual shared CommandEventHandler.Invoke provider")
	}
	return h.Steps.InvokeCommandEventHandler(value, sender, args)
}

// Select this NEW constructor-time route instead of Style.installTextBox. It
// installs the same Web tracking/load/base-save flow, with only the predicate's
// Events/EventItem replaced. It never overwrites an already owned SaveSelf slot.
func (h *linkDesktopAddUserSharedEventDispatchHost) installTextBoxWithStyle(value linkDesktopAddUserOrderedConstructed, b *linkDesktopTextBoxStateBinding, web *linkDesktopWebControlStateBinding) error {
	if err := h.requireTextBox(value, b, web); err != nil {
		return err
	}
	if b.TextChanged != nil {
		return linkDesktopStateObjectPending("shared TextBox TextChanged slot already owned")
	}
	if err := h.Style.preflight(value, linkDesktopAddUserOrderedTextBox.class(), web); err != nil {
		return err
	}
	if err := bindLinkDesktopWebControlStyleHost(web); err != nil {
		return err
	}
	r := b.Runtime
	h.Style.Web[r], h.Style.Types[r], h.Style.Text[r] = web, linkDesktopPageTextBoxType, b
	r.Life.Track = web.track
	r.Life.Loading.LoadSelf = web.load
	r.Life.Loading.Node.SaveSelf = func() (any, error) { return h.saveTextBox(r) }
	b.TextChanged = func(args any) error {
		if err := h.requireTextBox(value, b, web); err != nil {
			return err
		}
		return h.raiseEvent(r, linkDesktopTextChangedEventKey, args)
	}
	return nil
}

// The ordinary ordered Style.installButton remains separate. Its lifecycle
// slots are unaffected; both event slots must still be unoccupied here.
func (h *linkDesktopAddUserSharedEventDispatchHost) installButton(value linkDesktopAddUserOrderedConstructed, b *linkDesktopButtonStateBinding, web *linkDesktopWebControlStateBinding) error {
	if err := h.requireButton(value, b, web); err != nil {
		return err
	}
	if b.Click != nil || b.Command != nil {
		return linkDesktopStateObjectPending("shared Button Click/Command slots already owned")
	}
	b.Click = func(args any) error {
		if err := h.requireButton(value, b, web); err != nil {
			return err
		}
		return h.raiseEvent(b.Runtime, linkDesktopButtonClickKey, args)
	}
	b.Command = func(args *linkDesktopButtonCommandArgs) error {
		if err := h.requireButton(value, b, web); err != nil {
			return err
		}
		if err := h.raiseCommand(b.Runtime, args); err != nil {
			return err
		}
		// onCommand returns the installed slot directly. Bubble must run HERE,
		// exactly once, after successful invocation (including a null delegate).
		return b.Owner.Bubble.raise(b.Runtime, b.Runtime, args)
	}
	return nil
}

// Use before the legacy PageControlHost constructor claims the data slots.
// Bind the genuine TypeSource separately at its original attachment point;
// this installer neither queries Page nor creates a replacement data source.
func (h *linkDesktopAddUserSharedEventDispatchHost) installDropDownList(value linkDesktopAddUserOrderedConstructed, b *linkDesktopDropDownStateBinding, web *linkDesktopWebControlStateBinding) error {
	if err := h.requireDropdown(value, b, web); err != nil {
		return err
	}
	if b.SelectedChangedSlot != nil || b.TextChangedSlot != nil || b.Data.BaseOnDataBindingSlot != nil || b.Data.OnDataBoundSlot != nil {
		return linkDesktopStateObjectPending("shared DropDownList event/data slots already owned")
	}
	if h.Style.Dropdown[b.Runtime] != b || b.Runtime.Life.Loading.Node.SaveSelf == nil {
		return linkDesktopStateObjectPending("shared DropDownList original Style/save installation")
	}
	b.Runtime.Life.Loading.Node.SaveSelf = func() (any, error) {
		steps, err := h.dropdownStateSteps(value, b, web)
		if err != nil {
			return nil, err
		}
		return render.SaveLinkDesktopListControlViewState(steps)
	}
	b.SelectedChangedSlot = func(args any) error {
		if err := h.requireDropdown(value, b, web); err != nil {
			return err
		}
		if err := h.raiseEvent(b.Runtime, linkDesktopListSelectedEventKey, args); err != nil {
			return err
		}
		// The installed Selected slot replaces the whole base method, including
		// its final virtual OnTextChanged call. Re-read that slot after dispatch.
		return b.postDataSteps().OnTextChanged(b.Runtime, args)
	}
	b.TextChangedSlot = func(args any) error {
		if err := h.requireDropdown(value, b, web); err != nil {
			return err
		}
		return h.raiseEvent(b.Runtime, linkDesktopListTextEventKey, args)
	}
	b.Data.BaseOnDataBindingSlot = func(args any) error {
		if err := h.requireDropdown(value, b, web); err != nil {
			return err
		}
		has, err := h.Fields.hasEvents(b.Runtime)
		if err != nil || !has {
			return err
		}
		fields, err := h.Fields.control(b.Runtime)
		if err != nil {
			return err
		}
		if fields.Occasional == nil {
			return linkDesktopStateFailure("NullReferenceException", "OnDataBinding OccasionalFields.Events load")
		}
		// Do not call get_Events/Ensure on this original HasEvents branch.
		return h.invokeEvent(fields.Occasional.Events, linkDesktopControlDataBindingEventKey, b.Runtime, args, true)
	}
	b.Data.OnDataBoundSlot = func(args any) error {
		if err := h.requireDropdown(value, b, web); err != nil {
			return err
		}
		// Unlike OnDataBinding, the original OnDataBound always gets Events.
		table, err := h.Fields.events(b.Runtime)
		if err != nil {
			return err
		}
		return h.invokeEvent(table, linkDesktopControlDataBoundEventKey, b.Runtime, args, true)
	}
	return nil
}

func (h *linkDesktopAddUserSharedEventDispatchHost) dropdownStateSteps(value linkDesktopAddUserOrderedConstructed, b *linkDesktopDropDownStateBinding, web *linkDesktopWebControlStateBinding) (render.LinkDesktopListControlStateSteps, error) {
	if err := h.requireDropdown(value, b, web); err != nil {
		return render.LinkDesktopListControlStateSteps{}, err
	}
	steps := b.listControlStateSteps()
	steps.Events = func(value any) (any, error) {
		binding, err := b.Owner.control(value)
		if err != nil {
			return nil, err
		}
		return h.Fields.events(binding.Runtime)
	}
	steps.EventItem = h.eventItem
	// The old builder already captured its event readers in this closure.
	// Rebind the SAME predicate body after substituting canonical readers.
	steps.SaveSelectedIndices = nil
	return render.LinkDesktopListControlSaveIndicesBodyBinding(steps), nil
}

func (h *linkDesktopAddUserSharedEventDispatchHost) saveTextBox(control *linkDesktopControlRuntime) (any, error) {
	if h == nil || h.Style == nil || h.Style.SaveReceiver == nil || h.Style.SaveReceiver.Bridge == nil {
		return nil, linkDesktopStateObjectPending("shared TextBox SaveViewState awaits actual attached Bridge")
	}
	if _, err := h.Style.runtimeType(control); err != nil {
		return nil, err
	}
	b := h.Style.Text[control]
	value := linkDesktopAddUserOrderedConstructed{Class: linkDesktopAddUserOrderedTextBox.class(), Runtime: control}
	if err := h.requireTextBox(value, b, h.Style.Web[control]); err != nil {
		return nil, err
	}
	receiver := h.Style.SaveReceiver
	if _, err := receiver.Bridge.textBox(control); err != nil {
		return nil, err
	}
	// Retain TextMode/IsEnabled/Visible/ReadOnly/concrete-type predicates and
	// their short-circuit order; replace ONLY the two event-table operations.
	predicate := receiver.textBoxSavePredicateSteps(control)
	predicate.Events = func(value any) (any, error) {
		binding, err := receiver.Bridge.TextBoxes.control(value)
		if err != nil {
			return nil, err
		}
		return h.Fields.events(binding.Runtime)
	}
	predicate.EventItem = h.eventItem
	steps := render.LinkDesktopTextBoxViewStateSaveBinding(render.LinkDesktopTextBoxViewStateSteps{
		Control: control, ViewState: receiver.Bridge.TextBoxes.viewState,
		SetItemDirty: func(value any, key legacy.Text, dirty bool) error {
			bag, ok := value.(*linkDesktopStateBag)
			if !ok || bag == nil {
				return linkDesktopStateObjectPending("TextBox same StateBag dirty receiver")
			}
			return bag.setItemDirty(key, dirty)
		},
		BaseSave: func(value any) (any, error) {
			binding, err := receiver.Bridge.TextBoxes.control(value)
			if err != nil {
				return nil, err
			}
			return receiver.Web[binding.Runtime].save()
		},
	}, predicate)
	return render.SaveLinkDesktopTextBoxViewState(steps)
}

// Not replaced here: legacy owner.eventList/add/remove registration (including
// PageControlHost.bindBusinessButtons), other
// Runtime.Rare/Loading.Occasional/Node.Children users, original construction
// delegate remove/add providers, attached TypeSource, Page/FTB/HTTP round trips.
// The builder must register real delegates into Fields.events via the actual
// shared table AddHandler/RemoveHandler providers; old owner maps are not copied
// or aliased into OccasionalFields.Events by this source.
