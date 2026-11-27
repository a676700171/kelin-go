package render

import "kelin-go/internal/legacy"

type LinkDesktopButtonPostBackSteps struct {
	Control             any
	UniqueID            func(control any) (legacy.Text, error)
	ValidateEvent       func(control any, uniqueID, argument legacy.Text) error
	CausesValidation    func(control any) (bool, error)
	Page                func(control any) (any, error)
	ValidationGroup     func(control any) (legacy.Text, error)
	ValidatePage        func(page any, group legacy.Text) error
	EventArgsEmpty      func() (any, error)
	OnClick             func(control, eventArgs any) error
	CommandName         func(control any) (legacy.Text, error)
	CommandArgument     func(control any) (legacy.Text, error)
	NewCommandEventArgs func(name, argument legacy.Text) (any, error)
	OnCommand           func(control, commandEventArgs any) error
	Events              func(control any) (any, error)
	EventClick          func() (any, error)
	EventCommand        func() (any, error)
	EventItem           func(eventList, eventKey any) (any, error)
	CastClickHandler    func(value any) (any, error)
	CastCommandHandler  func(value any) (any, error)
	InvokeClick         func(handler, sender, eventArgs any) error
	InvokeCommand       func(handler, sender, commandEventArgs any) error
	RaiseBubbleEvent    func(control, source, eventArgs any) error
}

type LinkDesktopButtonCommandPropertySteps struct {
	Control    any
	ViewState  func(control any) (any, error)
	StateItem  func(state any, key legacy.Text) (any, error)
	CastString func(value any) (legacy.Text, error)
}

func linkDesktopButtonPostBackPending(stage string) error {
	return linkDesktopStandardControlPending("Button postback " + stage)
}

// Final getters RVA1024528/33 and RVA1024592/33. Cast precedes the null default;
// the ViewState reference and value are read anew for each property invocation.
func ReadLinkDesktopButtonCommandProperty(p LinkDesktopButtonCommandPropertySteps, property string) (legacy.Text, error) {
	if property != "CommandName" && property != "CommandArgument" {
		return nil, linkDesktopButtonPostBackPending("unobserved command property " + property)
	}
	if p.ViewState == nil {
		return nil, linkDesktopButtonPostBackPending("virtual Control.get_ViewState")
	}
	state, err := p.ViewState(p.Control)
	if err != nil {
		return nil, err
	}
	if p.StateItem == nil {
		return nil, linkDesktopButtonPostBackPending("StateBag.get_Item")
	}
	value, err := p.StateItem(state, legacy.TextFromString(property))
	if err != nil {
		return nil, err
	}
	if p.CastString == nil {
		return nil, linkDesktopButtonPostBackPending("castclass String")
	}
	text, err := p.CastString(value)
	if err != nil {
		return nil, err
	}
	if text == nil {
		return legacy.Text{}, nil
	}
	return text, nil
}

// Original RVA1025788/73 bytes: event validation, optional Page validation,
// Click, then freshly read sealed command properties, construct args, Command.
func RaiseLinkDesktopButtonPostBackEvent(p LinkDesktopButtonPostBackSteps, argument legacy.Text) error {
	if p.UniqueID == nil {
		return linkDesktopButtonPostBackPending("virtual Control.get_UniqueID")
	}
	id, err := p.UniqueID(p.Control)
	if err != nil {
		return err
	}
	if p.ValidateEvent == nil {
		return linkDesktopButtonPostBackPending("Control.ValidateEvent(string,string)")
	}
	if err := p.ValidateEvent(p.Control, id, argument); err != nil {
		return err
	}
	if p.CausesValidation == nil {
		return linkDesktopButtonPostBackPending("virtual Button.get_CausesValidation")
	}
	causes, err := p.CausesValidation(p.Control)
	if err != nil {
		return err
	}
	if causes {
		if p.Page == nil {
			return linkDesktopButtonPostBackPending("virtual Control.get_Page")
		}
		page, err := p.Page(p.Control)
		if err != nil {
			return err
		}
		if p.ValidationGroup == nil {
			return linkDesktopButtonPostBackPending("virtual Button.get_ValidationGroup")
		}
		group, err := p.ValidationGroup(p.Control)
		if err != nil {
			return err
		}
		if p.ValidatePage == nil {
			return linkDesktopButtonPostBackPending("virtual Page.Validate(string)")
		}
		if err := p.ValidatePage(page, group); err != nil {
			return err
		}
	}
	if p.EventArgsEmpty == nil {
		return linkDesktopButtonPostBackPending("EventArgs.Empty")
	}
	args, err := p.EventArgsEmpty()
	if err != nil {
		return err
	}
	if p.OnClick == nil {
		return linkDesktopButtonPostBackPending("virtual Button.OnClick")
	}
	if err := p.OnClick(p.Control, args); err != nil {
		return err
	}
	if p.CommandName == nil {
		return linkDesktopButtonPostBackPending("nonvirtual final Button.get_CommandName")
	}
	name, err := p.CommandName(p.Control)
	if err != nil {
		return err
	}
	if p.CommandArgument == nil {
		return linkDesktopButtonPostBackPending("nonvirtual final Button.get_CommandArgument")
	}
	commandArgument, err := p.CommandArgument(p.Control)
	if err != nil {
		return err
	}
	if p.NewCommandEventArgs == nil {
		return linkDesktopButtonPostBackPending("new CommandEventArgs(string,Object)")
	}
	// The second original getter returns String; the runtime constructor retains
	// that string reference as Object, including null from an explicit host.
	commandArgs, err := p.NewCommandEventArgs(name, commandArgument)
	if err != nil {
		return err
	}
	if p.OnCommand == nil {
		return linkDesktopButtonPostBackPending("virtual Button.OnCommand")
	}
	return p.OnCommand(p.Control, commandArgs)
}

func (p LinkDesktopButtonPostBackSteps) eventHandler(command bool) (any, error) {
	if p.Events == nil {
		return nil, linkDesktopButtonPostBackPending("nonvirtual Control.get_Events")
	}
	list, err := p.Events(p.Control)
	if err != nil {
		return nil, err
	}
	keyReader, cast := p.EventClick, p.CastClickHandler
	stage := "EventClick/EventHandler"
	if command {
		keyReader, cast = p.EventCommand, p.CastCommandHandler
		stage = "EventCommand/CommandEventHandler"
	}
	if keyReader == nil {
		return nil, linkDesktopButtonPostBackPending("static " + stage)
	}
	key, err := keyReader()
	if err != nil {
		return nil, err
	}
	if p.EventItem == nil {
		return nil, linkDesktopButtonPostBackPending("EventHandlerList.get_Item")
	}
	value, err := p.EventItem(list, key)
	if err != nil {
		return nil, err
	}
	if cast == nil {
		return nil, linkDesktopButtonPostBackPending("castclass " + stage)
	}
	return cast(value)
}

// Original RVA1025560/34 bytes. Null is tested only after castclass; the lookup
// uses the actual private static EventClick key, not a property-name string.
func OnLinkDesktopButtonClick(p LinkDesktopButtonPostBackSteps, args any) error {
	handler, err := p.eventHandler(false)
	if err != nil || handler == nil {
		return err
	}
	if p.InvokeClick == nil {
		return linkDesktopButtonPostBackPending("EventHandler.Invoke")
	}
	return p.InvokeClick(handler, p.Control, args)
}

// Original RVA1025608/42 bytes always bubbles after successful local handling,
// including a null delegate. A throwing local delegate prevents bubbling.
func OnLinkDesktopButtonCommand(p LinkDesktopButtonPostBackSteps, args any) error {
	handler, err := p.eventHandler(true)
	if err != nil {
		return err
	}
	if handler != nil {
		if p.InvokeCommand == nil {
			return linkDesktopButtonPostBackPending("CommandEventHandler.Invoke")
		}
		if err := p.InvokeCommand(handler, p.Control, args); err != nil {
			return err
		}
	}
	if p.RaiseBubbleEvent == nil {
		return linkDesktopButtonPostBackPending("nonvirtual Control.RaiseBubbleEvent")
	}
	return p.RaiseBubbleEvent(p.Control, p.Control, args)
}

func LinkDesktopButtonPostBackBaseHandler(p LinkDesktopButtonPostBackSteps) func(any, legacy.Text) error {
	return func(control any, argument legacy.Text) error {
		steps := p
		steps.Control = control
		return RaiseLinkDesktopButtonPostBackEvent(steps, argument)
	}
}

func LinkDesktopButtonPostBackBaseClickReader(p LinkDesktopButtonPostBackSteps) func(any, any) error {
	return func(control, args any) error {
		steps := p
		steps.Control = control
		return OnLinkDesktopButtonClick(steps, args)
	}
}

func LinkDesktopButtonPostBackBaseCommandReader(p LinkDesktopButtonPostBackSteps) func(any, any) error {
	return func(control, args any) error {
		steps := p
		steps.Control = control
		return OnLinkDesktopButtonCommand(steps, args)
	}
}

// Original final interface wrapper RVA1025779/8 bytes dispatches exactly once
// to the already resolved protected virtual handler, with the original argument.
func RaiseLinkDesktopButtonPostBackEventInterface(resolved func(any, legacy.Text) error, control any, argument legacy.Text) error {
	if resolved == nil {
		return linkDesktopButtonPostBackPending("unresolved virtual RaisePostBackEvent")
	}
	return resolved(control, argument)
}

// Explicit providers for the two final command getters are not virtual slots.
func LinkDesktopButtonCommandPropertyBindings(p LinkDesktopButtonPostBackSteps, raw LinkDesktopButtonCommandPropertySteps) LinkDesktopButtonPostBackSteps {
	if p.CommandName == nil {
		p.CommandName = func(control any) (legacy.Text, error) {
			steps := raw
			steps.Control = control
			return ReadLinkDesktopButtonCommandProperty(steps, "CommandName")
		}
	}
	if p.CommandArgument == nil {
		p.CommandArgument = func(control any) (legacy.Text, error) {
			steps := raw
			steps.Control = control
			return ReadLinkDesktopButtonCommandProperty(steps, "CommandArgument")
		}
	}
	return p
}

func LinkDesktopButtonPostBackRenderBindings(p LinkDesktopButtonPostBackSteps, h LinkDesktopStandardButtonRenderSteps) LinkDesktopButtonPostBackSteps {
	if p.UniqueID == nil {
		p.UniqueID = h.UniqueID
	}
	if p.Page == nil {
		p.Page = h.Page
	}
	if p.CausesValidation == nil && h.Boolean != nil {
		p.CausesValidation = func(control any) (bool, error) { return h.Boolean(control, "CausesValidation") }
	}
	if p.ValidationGroup == nil && h.Text != nil {
		p.ValidationGroup = func(control any) (legacy.Text, error) { return h.Text(control, "ValidationGroup") }
	}
	return p
}
