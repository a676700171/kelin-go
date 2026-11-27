package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type linkDesktopInputEventKey struct{ marker byte }
type linkDesktopInputEventHandler func(sender *linkDesktopControlRuntime, args any) error
type linkDesktopInputEventList struct {
	Handlers map[*linkDesktopInputEventKey][]linkDesktopInputEventHandler
}

var linkDesktopTextChangedEventKey = &linkDesktopInputEventKey{marker: 1}
var linkDesktopInputEventArgsEmpty = &struct{ marker byte }{}

type linkDesktopTextBoxStateOwner struct {
	Dispatch     *linkDesktopPageDispatchOwner
	SupportCache *linkDesktopEventSupportCache
	Controls     map[*linkDesktopControlRuntime]*linkDesktopTextBoxStateBinding
	Events       map[*linkDesktopControlRuntime]*linkDesktopInputEventList
	ValidatePage func(*linkDesktopPageDispatch, legacy.Text) error
}

type linkDesktopTextBoxStateBinding struct {
	Owner       *linkDesktopTextBoxStateOwner
	Runtime     *linkDesktopControlRuntime
	RuntimeType func() (*linkDesktopEventSupportType, error)
	Slots       render.LinkDesktopTextBoxPostDataSlots
	TextChanged func(args any) error
}

func newLinkDesktopTextBoxStateOwner(dispatch *linkDesktopPageDispatchOwner) (*linkDesktopTextBoxStateOwner, error) {
	if dispatch == nil || dispatch.Runtime == nil || dispatch.Controls == nil {
		return nil, linkDesktopStateObjectPending("TextBox actual dispatch owner")
	}
	return &linkDesktopTextBoxStateOwner{
		Dispatch: dispatch, SupportCache: linkDesktopApplicationEventSupportCache,
		Controls: make(map[*linkDesktopControlRuntime]*linkDesktopTextBoxStateBinding),
		Events:   make(map[*linkDesktopControlRuntime]*linkDesktopInputEventList),
	}, nil
}

func (o *linkDesktopTextBoxStateOwner) control(value any) (*linkDesktopTextBoxStateBinding, error) {
	r, ok := value.(*linkDesktopControlRuntime)
	if !ok || r == nil || o == nil || o.Dispatch == nil || r.Owner != o.Dispatch.Runtime || o.Controls[r] == nil {
		return nil, linkDesktopStateObjectPending("TextBox same actual Control binding")
	}
	return o.Controls[r], nil
}

func (o *linkDesktopTextBoxStateOwner) viewState(control any) (any, error) {
	binding, err := o.control(control)
	if err != nil {
		return nil, err
	}
	return binding.Runtime.Life.Loading.Node.Control.viewState()
}

func linkDesktopInputStateItem(value any, key legacy.Text) (any, error) {
	bag, ok := value.(*linkDesktopStateBag)
	if !ok {
		return nil, linkDesktopStateObjectPending("input actual StateBag receiver")
	}
	return bag.get(key)
}

func linkDesktopInputStateString(value any) (legacy.Text, error) {
	if value == nil {
		return nil, nil
	}
	text, ok := value.(legacy.Text)
	if !ok {
		return nil, linkDesktopStateFailure("InvalidCastException", "input castclass String")
	}
	return slices.Clone(text), nil
}

func linkDesktopInputStateBoolean(value any) (bool, error) {
	flag, ok := value.(bool)
	if !ok {
		return false, linkDesktopStateFailure("InvalidCastException", "input unbox Boolean")
	}
	return flag, nil
}

func (b *linkDesktopTextBoxStateBinding) inputProperties() render.LinkDesktopInputPropertyReadonlySteps {
	return render.LinkDesktopInputPropertyReadonlySteps{
		Control: b.Runtime, BaseType: "TextBox", ViewState: b.Owner.viewState,
		StateItem: linkDesktopInputStateItem, CastString: linkDesktopInputStateString, UnboxBoolean: linkDesktopInputStateBoolean,
	}
}

func (b *linkDesktopTextBoxStateBinding) postBackProperties() render.LinkDesktopPostBackPropertyReadonlySteps {
	return render.LinkDesktopPostBackPropertyReadonlySteps{
		Control: b.Runtime, BaseType: "TextBox", ViewState: b.Owner.viewState,
		StateItem: linkDesktopInputStateItem, CastString: linkDesktopInputStateString, UnboxBoolean: linkDesktopInputStateBoolean,
	}
}

func (b *linkDesktopTextBoxStateBinding) text() (legacy.Text, error) {
	return render.ReadLinkDesktopInputPropertyText(b.inputProperties(), "Text")
}

func (b *linkDesktopTextBoxStateBinding) setText(text legacy.Text) error {
	state, err := b.Owner.viewState(b.Runtime)
	if err != nil {
		return err
	}
	bag := state.(*linkDesktopStateBag)
	var value any
	if text != nil {
		value = slices.Clone(text)
	}
	_, err = bag.add(legacy.TextFromString("Text"), value)
	return err
}

func (o *linkDesktopTextBoxStateOwner) eventList(control *linkDesktopControlRuntime) *linkDesktopInputEventList {
	control.Life.Loading.Occasional = true
	if control.Rare == nil {
		control.Rare = &linkDesktopControlRuntimeRare{}
	}
	if o.Events[control] == nil {
		o.Events[control] = &linkDesktopInputEventList{Handlers: make(map[*linkDesktopInputEventKey][]linkDesktopInputEventHandler)}
	}
	return o.Events[control]
}

func (b *linkDesktopTextBoxStateBinding) onTextChanged(args any) error {
	if b.TextChanged != nil {
		return b.TextChanged(args)
	}
	// The delegate is captured once. Edits made by a handler affect the next
	// raise, not the remaining invocation list of this call.
	handlers := slices.Clone(b.Owner.eventList(b.Runtime).Handlers[linkDesktopTextChangedEventKey])
	for _, handler := range handlers {
		if err := handler(b.Runtime, args); err != nil {
			return err
		}
	}
	return nil
}

func (b *linkDesktopTextBoxStateBinding) postDataSteps() render.LinkDesktopTextBoxPostDataSteps {
	o := b.Owner
	return render.LinkDesktopTextBoxPostDataSteps{
		Control: b.Runtime,
		ValidateEvent: func(control any, key legacy.Text) error {
			binding, err := o.control(control)
			if err != nil {
				return err
			}
			return linkDesktopControlValidateInputEvent(o.Dispatch, binding.Runtime, o.SupportCache, binding.RuntimeType, key, legacy.Text{})
		},
		Text: func(control any) (legacy.Text, error) {
			binding, err := o.control(control)
			if err != nil {
				return nil, err
			}
			return binding.text()
		},
		CollectionItem: func(value any, key legacy.Text) (legacy.Text, error) {
			if linkDesktopControlStateNull(value) {
				return nil, linkDesktopStateFailure("NullReferenceException", "NameValueCollection.get_Item")
			}
			collection, ok := value.(*linkDesktopPageValueCollection)
			if !ok || collection.Get == nil {
				return nil, linkDesktopStateObjectPending("TextBox complete postdata collection")
			}
			return collection.Get(key)
		},
		ReadOnly: func(control any) (bool, error) {
			binding, err := o.control(control)
			if err != nil {
				return false, err
			}
			return render.ReadLinkDesktopInputPropertyBoolean(binding.inputProperties(), "ReadOnly")
		},
		StringEquals: func(receiver, other legacy.Text, comparison int32) (bool, error) {
			if receiver == nil {
				return false, linkDesktopStateFailure("NullReferenceException", "String.Equals receiver")
			}
			if comparison != 4 {
				return false, linkDesktopStateObjectPending("TextBox StringComparison other than Ordinal")
			}
			return other != nil && slices.Equal(receiver, other), nil
		},
		SetText: func(control any, value legacy.Text) error {
			binding, err := o.control(control)
			if err != nil {
				return err
			}
			return binding.setText(value)
		},
		AutoPostBack: func(control any) (bool, error) { return o.postBackBoolean(control, "AutoPostBack") },
		Page: func(control any) (any, error) {
			binding, err := o.control(control)
			if err != nil {
				return nil, err
			}
			return binding.Runtime.Life.page()
		},
		IsEventControlRegistered: func(value any) (bool, error) {
			page, err := linkDesktopInputDispatchPage(o.Dispatch, value)
			if err != nil {
				return false, err
			}
			return page.isPostBackEventControlRegistered(), nil
		},
		SetAutoPostBackControl: func(value, control any) error {
			page, err := linkDesktopInputDispatchPage(o.Dispatch, value)
			if err != nil {
				return err
			}
			binding, err := o.control(control)
			if err != nil {
				return err
			}
			page.AutoPostBack = binding.Runtime
			return nil
		},
		CausesValidation: func(control any) (bool, error) { return o.postBackBoolean(control, "CausesValidation") },
		ValidationGroup: func(control any) (legacy.Text, error) {
			binding, err := o.control(control)
			if err != nil {
				return nil, err
			}
			return render.ReadLinkDesktopPostBackValidationGroup(binding.postBackProperties())
		},
		ValidatePage: func(value any, group legacy.Text) error {
			page, err := linkDesktopInputDispatchPage(o.Dispatch, value)
			if err != nil {
				return err
			}
			if o.ValidatePage == nil {
				return linkDesktopStateObjectPending("input Page.Validate(string) validator service")
			}
			return o.ValidatePage(page, group)
		},
		EventArgsEmpty: func() (any, error) { return linkDesktopInputEventArgsEmpty, nil },
		OnTextChanged: func(control, args any) error {
			binding, err := o.control(control)
			if err != nil {
				return err
			}
			return binding.onTextChanged(args)
		},
	}
}

func (o *linkDesktopTextBoxStateOwner) postBackBoolean(control any, property string) (bool, error) {
	binding, err := o.control(control)
	if err != nil {
		return false, err
	}
	return render.ReadLinkDesktopPostBackPropertyBoolean(binding.postBackProperties(), property)
}

// Select exact original TextBox bodies. A derived runtime type must replace
// its type/virtual slots explicitly; it never inherits an invented support flag.
func (o *linkDesktopTextBoxStateOwner) bindTextBox(control *linkDesktopControlRuntime) (*linkDesktopTextBoxStateBinding, error) {
	if o == nil || o.Dispatch == nil || o.Controls == nil || o.Events == nil || control == nil || control.Owner != o.Dispatch.Runtime || control.Life == nil || control.Life.Loading == nil || o.Dispatch.Runtime.Nodes[control.Life.Loading] != control || control.Life.Loading.Node == nil || control.Life.Loading.Node.Control == nil || o.Controls[control] != nil || o.Dispatch.Controls[control] != nil {
		return nil, linkDesktopStateObjectPending("TextBox original type/same Control binding")
	}
	binding := &linkDesktopTextBoxStateBinding{Owner: o, Runtime: control, RuntimeType: func() (*linkDesktopEventSupportType, error) { return linkDesktopTextBoxEventSupportType, nil }}
	o.Controls[control] = binding
	binding.Slots = render.LinkDesktopTextBoxPostDataBaseSlots(binding.postDataSteps())
	if err := o.Dispatch.bindControl(control, &linkDesktopDispatchHandlers{Data: &linkDesktopDispatchDataHandler{
		Load: func(key legacy.Text, collection *linkDesktopPageValueCollection) (bool, error) {
			return render.LoadLinkDesktopTextBoxPostDataInterface(binding.Slots, control, key, collection)
		},
		Changed: func() error {
			return render.RaiseLinkDesktopTextBoxPostDataChangedEventInterface(binding.Slots, control)
		},
	}}); err != nil {
		delete(o.Controls, control)
		return nil, err
	}
	return binding, nil
}
