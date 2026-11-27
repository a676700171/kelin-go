package httpapp

import (
	"slices"

	"kelin-go/internal/auth"
)

var linkDesktopControlDataBindingEventKey = &linkDesktopInputEventKey{marker: 6}
var linkDesktopControlDataBoundEventKey = &linkDesktopInputEventKey{marker: 7}

// The dropdown's existing table is the same Control.Events table used by
// SelectedIndexChanged/TextChanged; data events do not get a second table.
type linkDesktopAddUserPageControlHost struct {
	Page     *linkDesktopPageDispatch
	Dropdown *linkDesktopDropDownStateBinding
	Source   *linkDesktopTypeDataSourceOwner
}

func newLinkDesktopAddUserPageControlHost(page *linkDesktopPageDispatch, dropdown *linkDesktopDropDownStateBinding, source *linkDesktopTypeDataSourceOwner) (*linkDesktopAddUserPageControlHost, error) {
	if page == nil || page.Owner == nil || page.Event == nil || page.Owner.Pages[page.Event] != page || dropdown == nil || dropdown.Owner == nil || dropdown.Owner.Dispatch != page.Owner || source == nil {
		return nil, linkDesktopStateObjectPending("addUser same-Page dropdown host")
	}
	if _, err := dropdown.Owner.control(dropdown.Runtime); err != nil {
		return nil, err
	}
	value, err := dropdown.Runtime.Life.page()
	if err != nil {
		return nil, err
	}
	actual, err := linkDesktopInputDispatchPage(page.Owner, value)
	if err != nil {
		return nil, err
	}
	if actual != page || dropdown.Data.TypeSource != nil || dropdown.Data.BaseOnDataBindingSlot != nil || dropdown.Data.OnDataBoundSlot != nil {
		return nil, linkDesktopStateObjectPending("addUser original dropdown/Page slots already owned or mismatched")
	}
	h := &linkDesktopAddUserPageControlHost{Page: page, Dropdown: dropdown, Source: source}
	if err := dropdown.bindOriginalListControlTypeSource(source); err != nil {
		return nil, err
	}
	dropdown.Data.BaseOnDataBindingSlot = h.onDataBinding
	dropdown.Data.OnDataBoundSlot = h.onDataBound
	return h, nil
}

func (h *linkDesktopAddUserPageControlHost) actualDropdown() (*linkDesktopDropDownStateBinding, error) {
	if h == nil || h.Page == nil || h.Page.Owner == nil || h.Dropdown == nil || h.Dropdown.Owner == nil || h.Dropdown.Owner.Dispatch != h.Page.Owner {
		return nil, linkDesktopStateObjectPending("addUser actual dropdown event host")
	}
	b, err := h.Dropdown.Owner.control(h.Dropdown.Runtime)
	if err != nil || b != h.Dropdown {
		if err != nil {
			return nil, err
		}
		return nil, linkDesktopStateObjectPending("addUser original dropdown binding replaced")
	}
	return b, nil
}

func linkDesktopInvokeOptionalDataEvent(value any, sender *linkDesktopControlRuntime, args any) error {
	// Both original bodies use isinst EventHandler, not castclass. A handler of
	// another delegate type is ignored rather than raising InvalidCastException.
	handlers, ok := value.([]linkDesktopInputEventHandler)
	if !ok {
		return nil
	}
	for _, handler := range slices.Clone(handlers) {
		if handler == nil {
			return linkDesktopStateObjectPending("actual nonnull multicast data event entry")
		}
		if err := handler(sender, args); err != nil {
			return err
		}
	}
	return nil
}

func (h *linkDesktopAddUserPageControlHost) onDataBinding(args any) error {
	b, err := h.actualDropdown()
	if err != nil {
		return err
	}
	// HasEvents 06002E5D: no occasional fields or no Events => false.
	// Control.OnDataBinding 06002E98 does not call get_Events or allocate.
	if !b.Runtime.Life.Loading.Occasional || b.Owner.Events[b.Runtime] == nil {
		return nil
	}
	return linkDesktopInvokeOptionalDataEvent(b.Owner.Events[b.Runtime].Handlers[linkDesktopControlDataBindingEventKey], b.Runtime, args)
}

func (h *linkDesktopAddUserPageControlHost) onDataBound(args any) error {
	b, err := h.actualDropdown()
	if err != nil {
		return err
	}
	// BaseDataBoundControl.OnDataBound 06003987 always gets Events, allocating
	// occasional fields/table before reading its key, even with no subscriber.
	events := b.Owner.eventList(b.Runtime)
	return linkDesktopInvokeOptionalDataEvent(events.Handlers[linkDesktopControlDataBoundEventKey], b.Runtime, args)
}

func (h *linkDesktopAddUserPageControlHost) pageControls(p auth.LinkDesktopAddUserPageControls) auth.LinkDesktopAddUserPageControls {
	return h.Dropdown.pageControls(p)
}

func (h *linkDesktopAddUserPageControlHost) bindBusinessButtons(bridge *linkDesktopAddUserControlBridge, save, back *linkDesktopButtonStateBinding, state *auth.LinkDesktopAddUserPageState, steps auth.LinkDesktopAddUserSaveSteps) error {
	if _, err := h.actualDropdown(); err != nil {
		return err
	}
	if bridge == nil || bridge.Page != h.Page || bridge.Dropdowns != h.Dropdown.Owner || bridge.Category != h.Dropdown.Runtime || state == nil || state.BasePageState == nil || save == nil || back == nil || save == back || save.Owner == nil || back.Owner != save.Owner || save.Owner.Dispatch != h.Page.Owner || save.Click != nil || back.Click != nil {
		return linkDesktopStateObjectPending("addUser actual button/bridge/derived Page owners")
	}
	for _, binding := range []*linkDesktopButtonStateBinding{save, back} {
		current, err := binding.Owner.control(binding.Runtime)
		if err != nil {
			return err
		}
		if current != binding {
			return linkDesktopStateObjectPending("addUser original button binding replaced")
		}
		value, err := binding.Runtime.Life.page()
		if err != nil {
			return err
		}
		page, err := linkDesktopInputDispatchPage(h.Page.Owner, value)
		if err != nil {
			return err
		}
		if page != h.Page {
			return linkDesktopStateObjectPending("addUser button belongs to another Page")
		}
		if !linkDesktopControlStateNull(binding.Owner.eventList(binding.Runtime).Handlers[linkDesktopButtonClickKey]) {
			return linkDesktopStateObjectPending("addUser business Click handler already registered")
		}
	}
	steps = bridge.saveSteps(steps)
	save.Owner.eventList(save.Runtime).Handlers[linkDesktopButtonClickKey] = []linkDesktopInputEventHandler{func(_ *linkDesktopControlRuntime, _ any) error {
		return auth.ClickLinkDesktopAddUserSave(&state.LinkDesktopAddUserSaveState, steps)
	}}
	back.Owner.eventList(back.Runtime).Handlers[linkDesktopButtonClickKey] = []linkDesktopInputEventHandler{func(_ *linkDesktopControlRuntime, _ any) error {
		return auth.ClickLinkDesktopAddUserBack(&state.LinkDesktopAddUserSaveState, steps)
	}}
	return nil
}
