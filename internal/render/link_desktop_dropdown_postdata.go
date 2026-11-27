package render

import "kelin-go/internal/legacy"

type LinkDesktopDropDownPostDataSteps struct {
	Control                  any
	GetValues                func(collection any, key legacy.Text) (any, error)
	EnsureDataBound          func(control any) error
	StringArrayItem          func(array any, index int32) (legacy.Text, error)
	ValidateEvent            func(control any, key, value legacy.Text) error
	Items                    func(control any) (any, error)
	FindByValueInternal      func(items any, value legacy.Text, includeDisabled bool) (int32, error)
	SelectedIndex            func(control any) (int32, error)
	SetPostDataSelection     func(control any, index int32) error
	Count                    func(items any) (int32, error)
	ClearSelection           func(control any) error
	Item                     func(items any, index int32) (any, error)
	SetItemSelected          func(item any, selected bool) error
	AutoPostBack             func(control any) (bool, error)
	Page                     func(control any) (any, error)
	IsEventControlRegistered func(page any) (bool, error)
	SetAutoPostBackControl   func(page, control any) error
	CausesValidation         func(control any) (bool, error)
	ValidationGroup          func(control any) (legacy.Text, error)
	ValidatePage             func(page any, group legacy.Text) error
	EventArgsEmpty           func() (any, error)
	OnSelectedIndexChanged   func(control, args any) error
	OnTextChanged            func(control, args any) error
	Events                   func(control any) (any, error)
	EventSelectedIndex       func() (any, error)
	EventText                func() (any, error)
	EventItem                func(events, key any) (any, error)
	CastEventHandler         func(value any) (any, error)
	InvokeEventHandler       func(handler, sender, args any) error
}

func linkDesktopDropDownPostDataPending(stage string) error {
	return linkDesktopStandardControlPending("DropDownList postdata " + stage)
}

func (p LinkDesktopDropDownPostDataSteps) items() (any, error) {
	if p.Items == nil {
		return nil, linkDesktopDropDownPostDataPending("virtual ListControl.get_Items")
	}
	return p.Items(p.Control)
}

func (p LinkDesktopDropDownPostDataSteps) firstValue(values any) (legacy.Text, error) {
	if p.StringArrayItem == nil {
		return nil, linkDesktopDropDownPostDataPending("ldelem.ref String[0]")
	}
	return p.StringArrayItem(values, 0)
}

// Original RVA1154064/63: GetValues BEFORE EnsureDataBound, even for null values.
// The two array[0] accesses are distinct and the second follows virtual Items.
func LoadLinkDesktopDropDownPostData(p LinkDesktopDropDownPostDataSteps, key legacy.Text, collection any) (bool, error) {
	if p.GetValues == nil {
		return false, linkDesktopDropDownPostDataPending("NameValueCollection.GetValues")
	}
	values, err := p.GetValues(collection, key)
	if err != nil {
		return false, err
	}
	if p.EnsureDataBound == nil {
		return false, linkDesktopDropDownPostDataPending("virtual BaseDataBoundControl.EnsureDataBound")
	}
	if err := p.EnsureDataBound(p.Control); err != nil {
		return false, err
	}
	if values == nil {
		return false, nil
	}
	value, err := p.firstValue(values)
	if err != nil {
		return false, err
	}
	if p.ValidateEvent == nil {
		return false, linkDesktopDropDownPostDataPending("Control.ValidateEvent(string,string)")
	}
	if err := p.ValidateEvent(p.Control, key, value); err != nil {
		return false, err
	}
	items, err := p.items()
	if err != nil {
		return false, err
	}
	value, err = p.firstValue(values)
	if err != nil {
		return false, err
	}
	if p.FindByValueInternal == nil {
		return false, linkDesktopDropDownPostDataPending("nonvirtual ListItemCollection.FindByValueInternal")
	}
	// The finder remains an exact runtime provider; do not invent its EH loop.
	index, err := p.FindByValueInternal(items, value, false)
	if err != nil {
		return false, err
	}
	if p.SelectedIndex == nil {
		return false, linkDesktopDropDownPostDataPending("virtual ListControl.get_SelectedIndex")
	}
	previous, err := p.SelectedIndex(p.Control)
	if err != nil {
		return false, err
	}
	if previous == index {
		return false, nil
	}
	if p.SetPostDataSelection == nil {
		return false, linkDesktopDropDownPostDataPending("nonvirtual ListControl.SetPostDataSelection")
	}
	if err := p.SetPostDataSelection(p.Control, index); err != nil {
		return false, err
	}
	return true, nil
}

func (p LinkDesktopDropDownPostDataSteps) count() (int32, error) {
	items, err := p.items()
	if err != nil {
		return 0, err
	}
	if p.Count == nil {
		return 0, linkDesktopDropDownPostDataPending("final ListItemCollection.get_Count")
	}
	return p.Count(items)
}

// Reconstructed from SAVED raw56 at RVA1022544 plus body0 token headers, not
// a replay of the failed two-method reader. ClearSelection is virtual.
func SetLinkDesktopListPostDataSelection(p LinkDesktopDropDownPostDataSteps, index int32) error {
	count, err := p.count()
	if err != nil {
		return err
	}
	if count == 0 {
		return nil
	}
	count, err = p.count()
	if err != nil {
		return err
	}
	if index >= count {
		return nil
	}
	if p.ClearSelection == nil {
		return linkDesktopDropDownPostDataPending("virtual ListControl.ClearSelection")
	}
	if err := p.ClearSelection(p.Control); err != nil {
		return err
	}
	if index < 0 {
		return nil
	}
	items, err := p.items()
	if err != nil {
		return err
	}
	if p.Item == nil {
		return linkDesktopDropDownPostDataPending("ListItemCollection.get_Item")
	}
	item, err := p.Item(items, index)
	if err != nil {
		return err
	}
	if p.SetItemSelected == nil {
		return linkDesktopDropDownPostDataPending("nonvirtual ListItem.set_Selected")
	}
	return p.SetItemSelected(item, true)
}

func (p LinkDesktopDropDownPostDataSteps) page() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopDropDownPostDataPending("virtual Control.get_Page")
	}
	return p.Page(p.Control)
}

// Original DropDownList RVA1154148/70, not a ListControl changed-event body.
// Up to three fresh Page reads; assignment survives later validation errors.
func RaiseLinkDesktopDropDownPostDataChangedEvent(p LinkDesktopDropDownPostDataSteps) error {
	if p.AutoPostBack == nil {
		return linkDesktopDropDownPostDataPending("virtual ListControl.get_AutoPostBack")
	}
	auto, err := p.AutoPostBack(p.Control)
	if err != nil {
		return err
	}
	if auto {
		page, err := p.page()
		if err != nil {
			return err
		}
		if p.IsEventControlRegistered == nil {
			return linkDesktopDropDownPostDataPending("Page.get_IsPostBackEventControlRegistered")
		}
		registered, err := p.IsEventControlRegistered(page)
		if err != nil {
			return err
		}
		if !registered {
			page, err = p.page()
			if err != nil {
				return err
			}
			if p.SetAutoPostBackControl == nil {
				return linkDesktopDropDownPostDataPending("Page.set_AutoPostBackControl")
			}
			if err := p.SetAutoPostBackControl(page, p.Control); err != nil {
				return err
			}
			if p.CausesValidation == nil {
				return linkDesktopDropDownPostDataPending("virtual ListControl.get_CausesValidation")
			}
			causes, err := p.CausesValidation(p.Control)
			if err != nil {
				return err
			}
			if causes {
				page, err = p.page()
				if err != nil {
					return err
				}
				if p.ValidationGroup == nil {
					return linkDesktopDropDownPostDataPending("virtual ListControl.get_ValidationGroup")
				}
				group, err := p.ValidationGroup(p.Control)
				if err != nil {
					return err
				}
				if p.ValidatePage == nil {
					return linkDesktopDropDownPostDataPending("virtual Page.Validate(string)")
				}
				if err := p.ValidatePage(page, group); err != nil {
					return err
				}
			}
		}
	}
	if p.EventArgsEmpty == nil {
		return linkDesktopDropDownPostDataPending("EventArgs.Empty")
	}
	args, err := p.EventArgsEmpty()
	if err != nil {
		return err
	}
	if p.OnSelectedIndexChanged == nil {
		return linkDesktopDropDownPostDataPending("virtual ListControl.OnSelectedIndexChanged")
	}
	return p.OnSelectedIndexChanged(p.Control, args)
}

func (p LinkDesktopDropDownPostDataSteps) handler(text bool) (any, error) {
	if p.Events == nil {
		return nil, linkDesktopDropDownPostDataPending("nonvirtual Control.get_Events")
	}
	events, err := p.Events(p.Control)
	if err != nil {
		return nil, err
	}
	keyReader := p.EventSelectedIndex
	if text {
		keyReader = p.EventText
	}
	if keyReader == nil {
		return nil, linkDesktopDropDownPostDataPending("private static ListControl event key")
	}
	key, err := keyReader()
	if err != nil {
		return nil, err
	}
	if p.EventItem == nil {
		return nil, linkDesktopDropDownPostDataPending("EventHandlerList.get_Item")
	}
	value, err := p.EventItem(events, key)
	if err != nil {
		return nil, err
	}
	if p.CastEventHandler == nil {
		return nil, linkDesktopDropDownPostDataPending("castclass EventHandler")
	}
	return p.CastEventHandler(value)
}

func OnLinkDesktopListSelectedIndexChanged(p LinkDesktopDropDownPostDataSteps, args any) error {
	handler, err := p.handler(false)
	if err != nil {
		return err
	}
	if handler != nil {
		if p.InvokeEventHandler == nil {
			return linkDesktopDropDownPostDataPending("EventHandler.Invoke")
		}
		if err := p.InvokeEventHandler(handler, p.Control, args); err != nil {
			return err
		}
	}
	if p.OnTextChanged == nil {
		return linkDesktopDropDownPostDataPending("virtual ListControl.OnTextChanged")
	}
	return p.OnTextChanged(p.Control, args)
}

func OnLinkDesktopListTextChanged(p LinkDesktopDropDownPostDataSteps, args any) error {
	handler, err := p.handler(true)
	if err != nil || handler == nil {
		return err
	}
	if p.InvokeEventHandler == nil {
		return linkDesktopDropDownPostDataPending("EventHandler.Invoke")
	}
	return p.InvokeEventHandler(handler, p.Control, args)
}

func LinkDesktopDropDownPostDataBaseLoadReader(p LinkDesktopDropDownPostDataSteps) func(any, legacy.Text, any) (bool, error) {
	return func(control any, key legacy.Text, collection any) (bool, error) {
		steps := p
		steps.Control = control
		return LoadLinkDesktopDropDownPostData(steps, key, collection)
	}
}

func LinkDesktopDropDownPostDataBaseChangedReader(p LinkDesktopDropDownPostDataSteps) func(any) error {
	return func(control any) error {
		steps := p
		steps.Control = control
		return RaiseLinkDesktopDropDownPostDataChangedEvent(steps)
	}
}

func LinkDesktopListSelectedIndexBaseEventReader(p LinkDesktopDropDownPostDataSteps) func(any, any) error {
	return func(control, args any) error {
		steps := p
		steps.Control = control
		return OnLinkDesktopListSelectedIndexChanged(steps, args)
	}
}

func LinkDesktopListTextBaseEventReader(p LinkDesktopDropDownPostDataSteps) func(any, any) error {
	return func(control, args any) error {
		steps := p
		steps.Control = control
		return OnLinkDesktopListTextChanged(steps, args)
	}
}

func LoadLinkDesktopDropDownPostDataInterface(resolved func(any, legacy.Text, any) (bool, error), control any, key legacy.Text, collection any) (bool, error) {
	if resolved == nil {
		return false, linkDesktopDropDownPostDataPending("unresolved virtual DropDownList.LoadPostData")
	}
	return resolved(control, key, collection)
}

func RaiseLinkDesktopDropDownPostDataChangedEventInterface(resolved func(any) error, control any) error {
	if resolved == nil {
		return linkDesktopDropDownPostDataPending("unresolved virtual DropDownList.RaisePostDataChangedEvent")
	}
	return resolved(control)
}

func LinkDesktopDropDownPostDataSelectionBinding(p LinkDesktopDropDownPostDataSteps) LinkDesktopDropDownPostDataSteps {
	if p.SetPostDataSelection == nil {
		p.SetPostDataSelection = func(control any, index int32) error {
			steps := p
			steps.Control = control
			return SetLinkDesktopListPostDataSelection(steps, index)
		}
	}
	return p
}

func LinkDesktopDropDownPostDataRenderBindings(p LinkDesktopDropDownPostDataSteps, h LinkDesktopStandardListRenderSteps) LinkDesktopDropDownPostDataSteps {
	if p.Items == nil {
		p.Items = h.Items
	}
	if p.Count == nil {
		p.Count = h.Count
	}
	if p.Item == nil {
		p.Item = h.Item
	}
	if p.Page == nil {
		p.Page = h.Page
	}
	if p.AutoPostBack == nil && h.Boolean != nil {
		p.AutoPostBack = func(control any) (bool, error) { return h.Boolean(control, "AutoPostBack") }
	}
	if p.CausesValidation == nil && h.Boolean != nil {
		p.CausesValidation = func(control any) (bool, error) { return h.Boolean(control, "CausesValidation") }
	}
	if p.ValidationGroup == nil && h.Text != nil {
		p.ValidationGroup = func(control any) (legacy.Text, error) { return h.Text(control, "ValidationGroup") }
	}
	return p
}
