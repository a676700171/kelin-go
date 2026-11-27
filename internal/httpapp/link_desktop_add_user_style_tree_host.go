package httpapp

import (
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Explicit original page construction assigns canonical concrete Type objects.
// These are not EventSupportType attribute-cache objects or control-ID strings.
type linkDesktopPageConcreteType struct{ marker uint8 }

var (
	linkDesktopPageTextBoxType      = &linkDesktopPageConcreteType{marker: 1}
	linkDesktopPageButtonType       = &linkDesktopPageConcreteType{marker: 2}
	linkDesktopPageDropDownListType = &linkDesktopPageConcreteType{marker: 3}
	linkDesktopPageListBoxType      = &linkDesktopPageConcreteType{marker: 4}
	linkDesktopPageCheckBoxListType = &linkDesktopPageConcreteType{marker: 5}
	linkDesktopPageRadioButtonType  = &linkDesktopPageConcreteType{marker: 6}
	linkDesktopPageTextBoxModeType  = &linkDesktopStateObjectType{
		Name: "System.Web.UI.WebControls.TextBoxMode", Assembly: linkDesktopStateWebAssembly, Enum: true,
	}
)

type linkDesktopAddUserStyleTreeHost struct {
	Bridge   *linkDesktopAddUserControlBridge
	Save     *linkDesktopButtonStateBinding
	Back     *linkDesktopButtonStateBinding
	Dropdown *linkDesktopDropDownStateBinding
	Web      map[*linkDesktopControlRuntime]*linkDesktopWebControlStateBinding
	Types    map[*linkDesktopControlRuntime]*linkDesktopPageConcreteType
}

func linkDesktopPageConcreteTypeEqual(left, right any) (bool, error) {
	if linkDesktopControlStateNull(left) || linkDesktopControlStateNull(right) {
		return linkDesktopControlStateNull(left) && linkDesktopControlStateNull(right), nil
	}
	l, lok := left.(*linkDesktopPageConcreteType)
	r, rok := right.(*linkDesktopPageConcreteType)
	if !lok || !rok {
		return false, linkDesktopStateObjectPending("canonical concrete Type reference operands")
	}
	return l == r, nil
}

// This factory selects ONLY the original addUser TextBox/Button/DropDownList
// construction proved by the page declarations and their exact typed binders.
// A builder selecting a subclass must not call this original-type factory.
func newLinkDesktopAddUserStyleTreeHost(bridge *linkDesktopAddUserControlBridge, save, back *linkDesktopButtonStateBinding) (*linkDesktopAddUserStyleTreeHost, error) {
	if bridge == nil || bridge.Page == nil || save == nil || back == nil || save == back || save.Owner == nil || save.Owner != back.Owner || save.Owner.Dispatch != bridge.Page.Owner {
		return nil, linkDesktopStateObjectPending("addUser actual style/tree Page and button owners")
	}
	if _, err := bridge.textBox(bridge.Title); err != nil {
		return nil, err
	}
	if _, err := bridge.textBox(bridge.URL); err != nil {
		return nil, err
	}
	dropdown, err := bridge.dropdown(bridge.Category)
	if err != nil {
		return nil, err
	}
	if dropdown.Web == nil || dropdown.Web.Runtime != dropdown.Runtime || dropdown.StateRuntimeTypeSlot != nil || dropdown.StateFrameworkTypeSlot != nil || dropdown.StateTypeReferenceEqualSlot != nil {
		return nil, linkDesktopStateObjectPending("addUser original dropdown Web/type slots already owned or mismatched")
	}
	h := &linkDesktopAddUserStyleTreeHost{
		Bridge: bridge, Save: save, Back: back, Dropdown: dropdown,
		Web:   make(map[*linkDesktopControlRuntime]*linkDesktopWebControlStateBinding),
		Types: make(map[*linkDesktopControlRuntime]*linkDesktopPageConcreteType),
	}
	controls := []*linkDesktopControlRuntime{bridge.Title, bridge.URL, save.Runtime, back.Runtime, dropdown.Runtime}
	for _, control := range controls {
		if err := bridge.registered(control); err != nil {
			return nil, err
		}
		if h.Web[control] != nil || control.Life.Track != nil || control.Life.Loading.LoadSelf != nil || control.Life.Loading.Node.SaveSelf != nil {
			return nil, linkDesktopStateObjectPending("addUser duplicate control or lifecycle/tree slot already owned")
		}
		value, err := control.Life.page()
		if err != nil {
			return nil, err
		}
		page, err := linkDesktopInputDispatchPage(bridge.Page.Owner, value)
		if err != nil {
			return nil, err
		}
		if page != bridge.Page {
			return nil, linkDesktopStateObjectPending("addUser style/tree control belongs to another Page")
		}
		web := &linkDesktopWebControlStateBinding{Runtime: control}
		if control == dropdown.Runtime {
			web = dropdown.Web
		}
		if web.ControlStyleCreatedSlot != nil || web.ControlStyleSlot != nil || web.StyleLoadSlot != nil || web.StyleSaveSlot != nil || web.StyleTrackSlot != nil || !linkDesktopControlStateNull(web.ControlStyle) {
			return nil, linkDesktopStateObjectPending("addUser Style slots already owned")
		}
		h.Web[control] = web
	}
	for _, button := range []*linkDesktopButtonStateBinding{save, back} {
		current, err := button.Owner.control(button.Runtime)
		if err != nil {
			return nil, err
		}
		if current != button {
			return nil, linkDesktopStateObjectPending("addUser original button binding replaced")
		}
	}
	h.Types[bridge.Title], h.Types[bridge.URL] = linkDesktopPageTextBoxType, linkDesktopPageTextBoxType
	h.Types[save.Runtime], h.Types[back.Runtime] = linkDesktopPageButtonType, linkDesktopPageButtonType
	h.Types[dropdown.Runtime] = linkDesktopPageDropDownListType
	for _, control := range controls {
		if err := bindLinkDesktopWebControlStyleHost(h.Web[control]); err != nil {
			return nil, err
		}
	}
	dropdown.StateRuntimeTypeSlot = func() (any, error) { return h.runtimeType(dropdown.Runtime) }
	dropdown.StateFrameworkTypeSlot = func(name string) (any, error) {
		switch name {
		case "DropDownList":
			return linkDesktopPageDropDownListType, nil
		case "ListBox":
			return linkDesktopPageListBoxType, nil
		case "CheckBoxList":
			return linkDesktopPageCheckBoxListType, nil
		case "RadioButtonList":
			return linkDesktopPageRadioButtonType, nil
		default:
			return nil, linkDesktopStateObjectPending("original list predicate framework Type " + name)
		}
	}
	dropdown.StateTypeReferenceEqualSlot = linkDesktopPageConcreteTypeEqual
	for _, control := range []*linkDesktopControlRuntime{bridge.Title, bridge.URL} {
		current := control
		web := h.Web[current]
		current.Life.Track = web.track
		current.Life.Loading.LoadSelf = web.load
		current.Life.Loading.Node.SaveSelf = func() (any, error) { return h.saveTextBox(current) }
	}
	for _, button := range []*linkDesktopButtonStateBinding{save, back} {
		web := h.Web[button.Runtime]
		button.Runtime.Life.Track = web.track
		button.Runtime.Life.Loading.LoadSelf = web.load
		button.Runtime.Life.Loading.Node.SaveSelf = web.save
	}
	dropdown.Runtime.Life.Loading.LoadSelf = dropdown.loadListState
	dropdown.Runtime.Life.Loading.Node.SaveSelf = dropdown.saveListState
	dropdown.Runtime.Life.Track = func() error { return trackLinkDesktopOriginalListControlState(dropdown) }
	// Original Width setters run during construction, before lifecycle tracking.
	for _, declaration := range []struct {
		control *linkDesktopControlRuntime
		pixels  int32
	}{{bridge.Title, 185}, {bridge.URL, 294}, {save.Runtime, 70}} {
		unit, err := linkDesktopStylePixelUnit(declaration.pixels)
		if err != nil {
			return nil, err
		}
		if err := linkDesktopWebControlStyleHostSetWidth(h.Web[declaration.control], unit); err != nil {
			return nil, err
		}
	}
	return h, nil
}

func (h *linkDesktopAddUserStyleTreeHost) runtimeType(control *linkDesktopControlRuntime) (any, error) {
	if h == nil || h.Bridge == nil {
		return nil, linkDesktopStateObjectPending("addUser concrete Type owner")
	}
	if err := h.Bridge.registered(control); err != nil {
		return nil, err
	}
	typ := h.Types[control]
	if typ == nil {
		return nil, linkDesktopStateObjectPending("addUser concrete runtime Type not registered")
	}
	return typ, nil
}

func (h *linkDesktopAddUserStyleTreeHost) textBoxSavePredicateSteps(control *linkDesktopControlRuntime) render.LinkDesktopTextBoxSaveStateSteps {
	return render.LinkDesktopTextBoxSaveStateSteps{
		Control: control,
		TextMode: func(value any) (int32, error) {
			if _, err := h.Bridge.TextBoxes.control(value); err != nil {
				return 0, err
			}
			return render.ReadLinkDesktopTextBoxMode(render.LinkDesktopTextBoxModeReadonlySteps{
				Control: value, ViewState: h.Bridge.TextBoxes.viewState, StateItem: linkDesktopInputStateItem,
				UnboxTextBoxMode: func(value any) (int32, error) {
					if linkDesktopControlStateNull(value) {
						return 0, linkDesktopStateFailure("NullReferenceException", "TextBoxMode unbox")
					}
					box, ok := value.(*linkDesktopStateEnum)
					if !ok || box.Type != linkDesktopPageTextBoxModeType {
						return 0, linkDesktopStateFailure("InvalidCastException", "TextBoxMode unbox")
					}
					return box.Value, nil
				},
			})
		},
		Events: func(value any) (any, error) {
			binding, err := h.Bridge.TextBoxes.control(value)
			if err != nil {
				return nil, err
			}
			return binding.Owner.eventList(binding.Runtime), nil
		},
		EventTextKey: func() (any, error) { return linkDesktopTextChangedEventKey, nil },
		EventItem: func(value, key any) (any, error) {
			list, ok := value.(*linkDesktopInputEventList)
			if !ok || list == nil || key != linkDesktopTextChangedEventKey {
				return nil, linkDesktopStateObjectPending("TextBox same EventHandlerList/key")
			}
			if handlers := list.Handlers[linkDesktopTextChangedEventKey]; len(handlers) != 0 {
				return handlers, nil
			}
			return nil, nil
		},
		IsEnabled: func(value any) (bool, error) {
			binding, err := h.Bridge.TextBoxes.control(value)
			if err != nil {
				return false, err
			}
			return h.Web[binding.Runtime].isEnabled()
		},
		Visible: func(value any) (bool, error) {
			binding, err := h.Bridge.TextBoxes.control(value)
			if err != nil {
				return false, err
			}
			return binding.Runtime.visibleValue()
		},
		ReadOnly: func(value any) (bool, error) {
			binding, err := h.Bridge.TextBoxes.control(value)
			if err != nil {
				return false, err
			}
			return render.ReadLinkDesktopInputPropertyBoolean(binding.inputProperties(), "ReadOnly")
		},
		RuntimeType: func(value any) (any, error) {
			binding, err := h.Bridge.TextBoxes.control(value)
			if err != nil {
				return nil, err
			}
			return h.runtimeType(binding.Runtime)
		},
		TextBoxType:    func() (any, error) { return linkDesktopPageTextBoxType, nil },
		ReferenceEqual: linkDesktopPageConcreteTypeEqual,
	}
}

func (h *linkDesktopAddUserStyleTreeHost) saveTextBox(control *linkDesktopControlRuntime) (any, error) {
	if _, err := h.Bridge.textBox(control); err != nil {
		return nil, err
	}
	steps := render.LinkDesktopTextBoxViewStateSaveBinding(render.LinkDesktopTextBoxViewStateSteps{
		Control: control, ViewState: h.Bridge.TextBoxes.viewState,
		SetItemDirty: func(value any, key legacy.Text, dirty bool) error {
			bag, ok := value.(*linkDesktopStateBag)
			if !ok || bag == nil {
				return linkDesktopStateObjectPending("TextBox same StateBag dirty receiver")
			}
			return bag.setItemDirty(key, dirty)
		},
		BaseSave: func(value any) (any, error) {
			binding, err := h.Bridge.TextBoxes.control(value)
			if err != nil {
				return nil, err
			}
			return h.Web[binding.Runtime].save()
		},
	}, h.textBoxSavePredicateSteps(control))
	return render.SaveLinkDesktopTextBoxViewState(steps)
}
