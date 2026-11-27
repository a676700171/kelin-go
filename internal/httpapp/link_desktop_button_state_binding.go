package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// These singleton keys correspond to Button.EventClick/EventCommand, not
// property names. Both are distinct objects in the original static constructor.
var linkDesktopButtonClickKey = &linkDesktopInputEventKey{marker: 2}
var linkDesktopButtonCommandKey = &linkDesktopInputEventKey{marker: 3}
var linkDesktopButtonEventSupportType = &linkDesktopEventSupportType{
	GetCustomAttributes: func(bool) ([]any, error) {
		return []any{&linkDesktopEventSupportAttribute{}}, nil
	},
}

type linkDesktopButtonCommandArgs struct {
	Name     legacy.Text
	Argument any
}

func newLinkDesktopButtonCommandArgs(name legacy.Text, argument any) *linkDesktopButtonCommandArgs {
	return &linkDesktopButtonCommandArgs{Name: name, Argument: argument}
}

type linkDesktopButtonCommandHandler func(sender *linkDesktopControlRuntime, args *linkDesktopButtonCommandArgs) error
type linkDesktopButtonEventList struct {
	Handlers map[*linkDesktopInputEventKey]any
}

type linkDesktopControlBubbleOwner struct {
	Runtime *linkDesktopControlRuntimeOwner
	Slots   map[*linkDesktopControlRuntime]func(source, args any) (bool, error)
}

func newLinkDesktopControlBubbleOwner(runtime *linkDesktopControlRuntimeOwner) (*linkDesktopControlBubbleOwner, error) {
	if runtime == nil || runtime.Nodes == nil {
		return nil, linkDesktopStateObjectPending("bubble actual Control runtime owner")
	}
	return &linkDesktopControlBubbleOwner{Runtime: runtime, Slots: make(map[*linkDesktopControlRuntime]func(any, any) (bool, error))}, nil
}

func (o *linkDesktopControlBubbleOwner) bind(control *linkDesktopControlRuntime, slot func(any, any) (bool, error)) error {
	if o == nil || o.Runtime == nil || o.Slots == nil || control == nil || control.Owner != o.Runtime || control.Life == nil || control.Life.Loading == nil || o.Runtime.Nodes[control.Life.Loading] != control || slot == nil || o.Slots[control] != nil {
		return linkDesktopStateObjectPending("Control.OnBubbleEvent original type/owner/virtual slot")
	}
	o.Slots[control] = slot
	return nil
}

// Select only the observed Control base body. Unresolved derived types must
// provide their real virtual slot rather than silently inheriting this return.
func (o *linkDesktopControlBubbleOwner) bindBase(control *linkDesktopControlRuntime) error {
	return o.bind(control, func(any, any) (bool, error) { return false, nil })
}

func (o *linkDesktopControlBubbleOwner) raise(control *linkDesktopControlRuntime, source, args any) error {
	if control == nil || control.Life == nil || control.Life.Loading == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control.RaiseBubbleEvent receiver")
	}
	if o == nil || o.Runtime == nil || o.Slots == nil || control.Owner != o.Runtime || o.Runtime.Nodes[control.Life.Loading] != control {
		return linkDesktopStateObjectPending("bubble same actual Control owner")
	}
	parent, err := control.Life.Loading.parent()
	for err == nil && parent != nil {
		current, failure := o.Runtime.binding(parent)
		if failure != nil {
			return failure
		}
		slot := o.Slots[current]
		if slot == nil {
			return linkDesktopStateObjectPending("parent actual Control.OnBubbleEvent virtual slot")
		}
		handled, failure := slot(source, args)
		if failure != nil || handled {
			return failure
		}
		// The next Parent is read after OnBubbleEvent; tree mutations are live.
		parent, err = current.Life.Loading.parent()
	}
	return err
}

type linkDesktopButtonStateOwner struct {
	Dispatch     *linkDesktopPageDispatchOwner
	Validators   *linkDesktopPageValidatorOwner
	Bubble       *linkDesktopControlBubbleOwner
	SupportCache *linkDesktopEventSupportCache
	Controls     map[*linkDesktopControlRuntime]*linkDesktopButtonStateBinding
	Events       map[*linkDesktopControlRuntime]*linkDesktopButtonEventList
}

type linkDesktopButtonStateBinding struct {
	Owner       *linkDesktopButtonStateOwner
	Runtime     *linkDesktopControlRuntime
	RuntimeType func() (*linkDesktopEventSupportType, error)
	Raise       func(legacy.Text) error
	Click       func(any) error
	Command     func(*linkDesktopButtonCommandArgs) error
}

func newLinkDesktopButtonStateOwner(dispatch *linkDesktopPageDispatchOwner, validators *linkDesktopPageValidatorOwner, bubble *linkDesktopControlBubbleOwner) (*linkDesktopButtonStateOwner, error) {
	if dispatch == nil || dispatch.Runtime == nil || dispatch.Controls == nil || validators == nil || validators.Dispatch != dispatch || validators.Pages == nil || bubble == nil || bubble.Runtime != dispatch.Runtime || bubble.Slots == nil {
		return nil, linkDesktopStateObjectPending("Button actual dispatch/validator/bubble owners")
	}
	return &linkDesktopButtonStateOwner{
		Dispatch: dispatch, Validators: validators, Bubble: bubble, SupportCache: linkDesktopApplicationEventSupportCache,
		Controls: make(map[*linkDesktopControlRuntime]*linkDesktopButtonStateBinding), Events: make(map[*linkDesktopControlRuntime]*linkDesktopButtonEventList),
	}, nil
}

func (o *linkDesktopButtonStateOwner) control(value any) (*linkDesktopButtonStateBinding, error) {
	runtime, ok := value.(*linkDesktopControlRuntime)
	if !ok || runtime == nil || o == nil || o.Dispatch == nil || runtime.Owner != o.Dispatch.Runtime || o.Controls[runtime] == nil {
		return nil, linkDesktopStateObjectPending("Button same actual Control binding")
	}
	return o.Controls[runtime], nil
}

func (o *linkDesktopButtonStateOwner) eventList(control *linkDesktopControlRuntime) *linkDesktopButtonEventList {
	control.Life.Loading.Occasional = true
	if control.Rare == nil {
		control.Rare = &linkDesktopControlRuntimeRare{}
	}
	if o.Events[control] == nil {
		o.Events[control] = &linkDesktopButtonEventList{Handlers: make(map[*linkDesktopInputEventKey]any)}
	}
	return o.Events[control]
}

func (o *linkDesktopButtonStateOwner) viewState(control any) (any, error) {
	binding, err := o.control(control)
	if err != nil {
		return nil, err
	}
	return binding.Runtime.Life.Loading.Node.Control.viewState()
}

func (b *linkDesktopButtonStateBinding) properties() render.LinkDesktopPostBackPropertyReadonlySteps {
	return render.LinkDesktopPostBackPropertyReadonlySteps{
		Control: b.Runtime, BaseType: "Button", ViewState: b.Owner.viewState,
		StateItem: linkDesktopInputStateItem, CastString: linkDesktopInputStateString, UnboxBoolean: linkDesktopInputStateBoolean,
	}
}

func (b *linkDesktopButtonStateBinding) commandProperty(name string) (legacy.Text, error) {
	return render.ReadLinkDesktopButtonCommandProperty(render.LinkDesktopButtonCommandPropertySteps{
		Control: b.Runtime, ViewState: b.Owner.viewState, StateItem: linkDesktopInputStateItem, CastString: linkDesktopInputStateString,
	}, name)
}

func (b *linkDesktopButtonStateBinding) onClick(args any) error {
	if b.Click != nil {
		return b.Click(args)
	}
	value := b.Owner.eventList(b.Runtime).Handlers[linkDesktopButtonClickKey]
	if linkDesktopControlStateNull(value) {
		return nil
	}
	handlers, ok := value.([]linkDesktopInputEventHandler)
	if !ok {
		return linkDesktopStateFailure("InvalidCastException", "Button.EventClick castclass EventHandler")
	}
	for _, handler := range slices.Clone(handlers) {
		if handler == nil {
			return linkDesktopStateObjectPending("Button actual nonnull multicast Click entry")
		}
		if err := handler(b.Runtime, args); err != nil {
			return err
		}
	}
	return nil
}

func (b *linkDesktopButtonStateBinding) onCommand(args *linkDesktopButtonCommandArgs) error {
	if b.Command != nil {
		return b.Command(args)
	}
	value := b.Owner.eventList(b.Runtime).Handlers[linkDesktopButtonCommandKey]
	if !linkDesktopControlStateNull(value) {
		handlers, ok := value.([]linkDesktopButtonCommandHandler)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "Button.EventCommand castclass CommandEventHandler")
		}
		for _, handler := range slices.Clone(handlers) {
			if handler == nil {
				return linkDesktopStateObjectPending("Button actual nonnull multicast Command entry")
			}
			if err := handler(b.Runtime, args); err != nil {
				return err
			}
		}
	}
	return b.Owner.Bubble.raise(b.Runtime, b.Runtime, args)
}

func (b *linkDesktopButtonStateBinding) postBackSteps() render.LinkDesktopButtonPostBackSteps {
	o := b.Owner
	return render.LinkDesktopButtonPostBackSteps{
		Control: b.Runtime,
		UniqueID: func(value any) (legacy.Text, error) {
			binding, err := o.control(value)
			if err != nil {
				return nil, err
			}
			return binding.Runtime.uniqueIDValue()
		},
		ValidateEvent: func(value any, id, argument legacy.Text) error {
			binding, err := o.control(value)
			if err != nil {
				return err
			}
			return linkDesktopControlValidateInputEvent(o.Dispatch, binding.Runtime, o.SupportCache, binding.RuntimeType, id, argument)
		},
		CausesValidation: func(value any) (bool, error) {
			binding, err := o.control(value)
			if err != nil {
				return false, err
			}
			return render.ReadLinkDesktopPostBackPropertyBoolean(binding.properties(), "CausesValidation")
		},
		Page: func(value any) (any, error) {
			binding, err := o.control(value)
			if err != nil {
				return nil, err
			}
			return binding.Runtime.Life.page()
		},
		ValidationGroup: func(value any) (legacy.Text, error) {
			binding, err := o.control(value)
			if err != nil {
				return nil, err
			}
			return render.ReadLinkDesktopPostBackValidationGroup(binding.properties())
		},
		ValidatePage: func(value any, group legacy.Text) error {
			page, err := linkDesktopInputDispatchPage(o.Dispatch, value)
			if err != nil {
				return err
			}
			state := o.Validators.Pages[page]
			if state == nil {
				return linkDesktopStateObjectPending("Button validator Page not registered in same owner")
			}
			return state.validateGroup(group)
		},
		EventArgsEmpty: func() (any, error) { return linkDesktopInputEventArgsEmpty, nil },
		OnClick: func(value, args any) error {
			binding, err := o.control(value)
			if err != nil {
				return err
			}
			return binding.onClick(args)
		},
		CommandName: func(value any) (legacy.Text, error) {
			binding, err := o.control(value)
			if err != nil {
				return nil, err
			}
			return binding.commandProperty("CommandName")
		},
		CommandArgument: func(value any) (legacy.Text, error) {
			binding, err := o.control(value)
			if err != nil {
				return nil, err
			}
			return binding.commandProperty("CommandArgument")
		},
		NewCommandEventArgs: func(name, argument legacy.Text) (any, error) {
			return newLinkDesktopButtonCommandArgs(name, argument), nil
		},
		OnCommand: func(value, args any) error {
			binding, err := o.control(value)
			if err != nil {
				return err
			}
			command, ok := args.(*linkDesktopButtonCommandArgs)
			if !ok {
				return linkDesktopStateObjectPending("Button actual CommandEventArgs constructor binding")
			}
			return binding.onCommand(command)
		},
	}
}

// Base Button implements only IPostBackEventHandler, not IPostBackDataHandler.
// Page.processPostData therefore registers this same actual event handler.
func (o *linkDesktopButtonStateOwner) bindButton(control *linkDesktopControlRuntime) (*linkDesktopButtonStateBinding, error) {
	if o == nil || o.Dispatch == nil || o.Dispatch.Runtime == nil || o.Validators == nil || o.Validators.Dispatch != o.Dispatch || o.Validators.Pages == nil || o.Bubble == nil || o.Bubble.Runtime != o.Dispatch.Runtime || o.Bubble.Slots == nil || o.Controls == nil || o.Events == nil || control == nil || control.Owner != o.Dispatch.Runtime || control.Life == nil || control.Life.Loading == nil || o.Dispatch.Runtime.Nodes[control.Life.Loading] != control || control.Life.Loading.Node == nil || control.Life.Loading.Node.Control == nil || o.Controls[control] != nil || o.Dispatch.Controls[control] != nil {
		return nil, linkDesktopStateObjectPending("Button original type/same Control/interface binding")
	}
	binding := &linkDesktopButtonStateBinding{Owner: o, Runtime: control, RuntimeType: func() (*linkDesktopEventSupportType, error) { return linkDesktopButtonEventSupportType, nil }}
	o.Controls[control] = binding
	if err := o.Dispatch.bindControl(control, &linkDesktopDispatchHandlers{Event: &linkDesktopDispatchEventHandler{
		Raise: func(argument legacy.Text) error {
			return render.RaiseLinkDesktopButtonPostBackEventInterface(func(value any, argument legacy.Text) error {
				actual, err := o.control(value)
				if err != nil {
					return err
				}
				if actual.Raise != nil {
					return actual.Raise(argument)
				}
				return render.RaiseLinkDesktopButtonPostBackEvent(actual.postBackSteps(), argument)
			}, control, argument)
		},
	}}); err != nil {
		delete(o.Controls, control)
		return nil, err
	}
	return binding, nil
}
