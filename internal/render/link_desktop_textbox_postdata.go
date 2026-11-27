package render

import "kelin-go/internal/legacy"

type LinkDesktopTextBoxPostDataSteps struct {
	Control                  any
	ValidateEvent            func(control any, postDataKey legacy.Text) error
	Text                     func(control any) (legacy.Text, error)
	CollectionItem           func(collection any, key legacy.Text) (legacy.Text, error)
	ReadOnly                 func(control any) (bool, error)
	StringEquals             func(receiver, other legacy.Text, comparison int32) (bool, error)
	SetText                  func(control any, value legacy.Text) error
	AutoPostBack             func(control any) (bool, error)
	Page                     func(control any) (any, error)
	IsEventControlRegistered func(page any) (bool, error)
	SetAutoPostBackControl   func(page, control any) error
	CausesValidation         func(control any) (bool, error)
	ValidationGroup          func(control any) (legacy.Text, error)
	ValidatePage             func(page any, group legacy.Text) error
	EventArgsEmpty           func() (any, error)
	OnTextChanged            func(control, eventArgs any) error
}

// The final explicit interface methods dispatch to these protected virtual slots.
type LinkDesktopTextBoxPostDataSlots struct {
	LoadPostData              func(control any, key legacy.Text, collection any) (bool, error)
	RaisePostDataChangedEvent func(control any) error
}

func linkDesktopTextBoxPostDataPending(stage string) error {
	return linkDesktopStandardControlPending("TextBox postdata " + stage)
}

// Original RVA1315368/51 bytes validates even a ReadOnly control and reads both
// strings before ReadOnly. Equals is an instance call with StringComparison=4.
func LoadLinkDesktopTextBoxPostData(p LinkDesktopTextBoxPostDataSteps, key legacy.Text, collection any) (bool, error) {
	if p.ValidateEvent == nil {
		return false, linkDesktopTextBoxPostDataPending("Control.ValidateEvent(string)")
	}
	if err := p.ValidateEvent(p.Control, key); err != nil {
		return false, err
	}
	if p.Text == nil {
		return false, linkDesktopTextBoxPostDataPending("virtual TextBox.get_Text")
	}
	previous, err := p.Text(p.Control)
	if err != nil {
		return false, err
	}
	if p.CollectionItem == nil {
		return false, linkDesktopTextBoxPostDataPending("NameValueCollection.get_Item")
	}
	posted, err := p.CollectionItem(collection, key)
	if err != nil {
		return false, err
	}
	if p.ReadOnly == nil {
		return false, linkDesktopTextBoxPostDataPending("virtual TextBox.get_ReadOnly")
	}
	readOnly, err := p.ReadOnly(p.Control)
	if err != nil {
		return false, err
	}
	if readOnly {
		return false, nil
	}
	if p.StringEquals == nil {
		return false, linkDesktopTextBoxPostDataPending("instance String.Equals(string,Ordinal)")
	}
	equal, err := p.StringEquals(previous, posted, 4)
	if err != nil {
		return false, err
	}
	if equal {
		return false, nil
	}
	if p.SetText == nil {
		return false, linkDesktopTextBoxPostDataPending("virtual TextBox.set_Text")
	}
	if err := p.SetText(p.Control, posted); err != nil {
		return false, err
	}
	return true, nil
}

func (p LinkDesktopTextBoxPostDataSteps) page() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopTextBoxPostDataPending("virtual Control.get_Page")
	}
	return p.Page(p.Control)
}

// Original RVA1315488/70 bytes reads Page up to three times. The AutoPostBack
// field is committed before CausesValidation and Validate, with no rollback.
func RaiseLinkDesktopTextBoxPostDataChangedEvent(p LinkDesktopTextBoxPostDataSteps) error {
	if p.AutoPostBack == nil {
		return linkDesktopTextBoxPostDataPending("virtual TextBox.get_AutoPostBack")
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
			return linkDesktopTextBoxPostDataPending("Page.get_IsPostBackEventControlRegistered")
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
				return linkDesktopTextBoxPostDataPending("Page.set_AutoPostBackControl")
			}
			if err := p.SetAutoPostBackControl(page, p.Control); err != nil {
				return err
			}
			if p.CausesValidation == nil {
				return linkDesktopTextBoxPostDataPending("virtual TextBox.get_CausesValidation")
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
					return linkDesktopTextBoxPostDataPending("virtual TextBox.get_ValidationGroup")
				}
				group, err := p.ValidationGroup(p.Control)
				if err != nil {
					return err
				}
				if p.ValidatePage == nil {
					return linkDesktopTextBoxPostDataPending("virtual Page.Validate(string)")
				}
				if err := p.ValidatePage(page, group); err != nil {
					return err
				}
			}
		}
	}
	if p.EventArgsEmpty == nil {
		return linkDesktopTextBoxPostDataPending("EventArgs.Empty")
	}
	args, err := p.EventArgsEmpty()
	if err != nil {
		return err
	}
	if p.OnTextChanged == nil {
		return linkDesktopTextBoxPostDataPending("virtual TextBox.OnTextChanged")
	}
	return p.OnTextChanged(p.Control, args)
}

func LinkDesktopTextBoxPostDataBaseSlots(p LinkDesktopTextBoxPostDataSteps) LinkDesktopTextBoxPostDataSlots {
	return LinkDesktopTextBoxPostDataSlots{
		LoadPostData: func(control any, key legacy.Text, collection any) (bool, error) {
			steps := p
			steps.Control = control
			return LoadLinkDesktopTextBoxPostData(steps, key, collection)
		},
		RaisePostDataChangedEvent: func(control any) error {
			steps := p
			steps.Control = control
			return RaiseLinkDesktopTextBoxPostDataChangedEvent(steps)
		},
	}
}

func LoadLinkDesktopTextBoxPostDataInterface(slots LinkDesktopTextBoxPostDataSlots, control any, key legacy.Text, collection any) (bool, error) {
	if slots.LoadPostData == nil {
		return false, linkDesktopTextBoxPostDataPending("unresolved virtual LoadPostData")
	}
	return slots.LoadPostData(control, key, collection)
}

func RaiseLinkDesktopTextBoxPostDataChangedEventInterface(slots LinkDesktopTextBoxPostDataSlots, control any) error {
	if slots.RaisePostDataChangedEvent == nil {
		return linkDesktopTextBoxPostDataPending("unresolved virtual RaisePostDataChangedEvent")
	}
	return slots.RaisePostDataChangedEvent(control)
}

// Reuse already resolved virtual renderer readers, not renderer output or a
// snapshot of property values. Mutation and Page event services stay explicit.
func LinkDesktopTextBoxPostDataRenderBindings(p LinkDesktopTextBoxPostDataSteps, h LinkDesktopStandardTextBoxRenderSteps) LinkDesktopTextBoxPostDataSteps {
	if p.Page == nil {
		p.Page = h.Page
	}
	if p.Text == nil && h.Text != nil {
		p.Text = func(control any) (legacy.Text, error) { return h.Text(control, "Text") }
	}
	if p.ValidationGroup == nil && h.Text != nil {
		p.ValidationGroup = func(control any) (legacy.Text, error) { return h.Text(control, "ValidationGroup") }
	}
	if p.ReadOnly == nil && h.Boolean != nil {
		p.ReadOnly = func(control any) (bool, error) { return h.Boolean(control, "ReadOnly") }
	}
	if p.AutoPostBack == nil && h.Boolean != nil {
		p.AutoPostBack = func(control any) (bool, error) { return h.Boolean(control, "AutoPostBack") }
	}
	if p.CausesValidation == nil && h.Boolean != nil {
		p.CausesValidation = func(control any) (bool, error) { return h.Boolean(control, "CausesValidation") }
	}
	return p
}
