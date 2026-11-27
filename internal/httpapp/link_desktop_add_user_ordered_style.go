package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/render"
)

// Install each original-type adapter inside its actual constructor
// provider, after constructor defaults and typed binding but before returning to
// the ordered builder. Registration is detached-safe: it does not call get_Page,
// allocate Style/StateBag, assign ID/Width, attach children, or invoke lifecycle.
// The builder retains new -> inherited field -> skin -> ID -> properties/Width
// -> remove/add Click -> original parent Add. No old all-five factory is called.
// Constructors, skins, Unit(Double,UnitType), delegates and parser accessors are
// not implemented here. In particular, an empty Web binding is NOT ctor proof.
type linkDesktopAddUserOrderedStyleSteps struct {
	// Verify the completed original constructor provider and its SAME Web object.
	// This must not apply defaults late, infer type from ID, or accept a fixture.
	// A missing provider remains pending rather than assuming zero-valued defaults.
	RequireOriginalConstructor func(linkDesktopAddUserOrderedConstructed, *linkDesktopWebControlStateBinding) error
}

type linkDesktopAddUserOrderedStyleHost struct {
	Page        *linkDesktopPageDispatch
	PageRuntime *linkDesktopControlRuntime
	TextBoxes   *linkDesktopTextBoxStateOwner
	Buttons     *linkDesktopButtonStateOwner
	Dropdowns   *linkDesktopDropDownStateOwner
	Steps       linkDesktopAddUserOrderedStyleSteps
	Web         map[*linkDesktopControlRuntime]*linkDesktopWebControlStateBinding
	Types       map[*linkDesktopControlRuntime]*linkDesktopPageConcreteType
	Text        map[*linkDesktopControlRuntime]*linkDesktopTextBoxStateBinding
	Button      map[*linkDesktopControlRuntime]*linkDesktopButtonStateBinding
	Dropdown    map[*linkDesktopControlRuntime]*linkDesktopDropDownStateBinding
	// Reuse only the existing TextBox SaveViewState method/predicate providers.
	// This receiver gets its genuine Bridge only after the original tree Add.
	SaveReceiver *linkDesktopAddUserStyleTreeHost
}

func newLinkDesktopAddUserOrderedStyleHost(page *linkDesktopPageDispatch, text *linkDesktopTextBoxStateOwner, buttons *linkDesktopButtonStateOwner, dropdowns *linkDesktopDropDownStateOwner, steps linkDesktopAddUserOrderedStyleSteps) (*linkDesktopAddUserOrderedStyleHost, error) {
	if page == nil || page.Owner == nil || page.Owner.Runtime == nil || page.Event == nil || page.Owner.Pages[page.Event] != page || page.Event.Persister == nil || page.Event.Persister.ControlState == nil || page.Event.Persister.ControlState.Page == nil || page.Event.Persister.ControlState.Page.Control == nil {
		return nil, linkDesktopStateObjectPending("ordered Style actual Page dispatch/service owners")
	}
	if text == nil || text.Dispatch != page.Owner || buttons == nil || buttons.Dispatch != page.Owner || dropdowns == nil || dropdowns.Dispatch != page.Owner {
		return nil, linkDesktopStateObjectPending("ordered Style same typed owners")
	}
	pageRuntime := page.Event.Persister.ControlState.Page.Control.Runtime
	if pageRuntime == nil || pageRuntime.Owner != page.Owner.Runtime || pageRuntime.Life == nil || pageRuntime.Life.Loading == nil || pageRuntime.Life.Loading.Node == nil || pageRuntime.Life.Loading.Node.Control == nil || page.Owner.Runtime.Nodes[pageRuntime.Life.Loading] != pageRuntime {
		return nil, linkDesktopStateObjectPending("ordered Style original constructed Page runtime")
	}
	h := &linkDesktopAddUserOrderedStyleHost{
		Page: page, PageRuntime: pageRuntime, TextBoxes: text, Buttons: buttons,
		Dropdowns: dropdowns, Steps: steps,
		Web:      make(map[*linkDesktopControlRuntime]*linkDesktopWebControlStateBinding),
		Types:    make(map[*linkDesktopControlRuntime]*linkDesktopPageConcreteType),
		Text:     make(map[*linkDesktopControlRuntime]*linkDesktopTextBoxStateBinding),
		Button:   make(map[*linkDesktopControlRuntime]*linkDesktopButtonStateBinding),
		Dropdown: make(map[*linkDesktopControlRuntime]*linkDesktopDropDownStateBinding),
	}
	h.SaveReceiver = &linkDesktopAddUserStyleTreeHost{Web: h.Web, Types: h.Types}
	return h, nil
}

func (h *linkDesktopAddUserOrderedStyleHost) registered(control *linkDesktopControlRuntime) error {
	if h == nil || h.Page == nil || h.Page.Owner == nil || h.Page.Owner.Runtime == nil || control == nil || control.Owner != h.Page.Owner.Runtime || control.Life == nil || control.Life.Loading == nil || control.Life.Loading.Node == nil || control.Life.Loading.Node.Control == nil || control.Owner.Nodes[control.Life.Loading] != control || h.Page.Owner.Controls[control] == nil {
		return linkDesktopStateObjectPending("ordered Style registered original control")
	}
	if control.Life.Owner != control.Owner.Lifecycle || control.Life.Owner == nil || control.Life.Owner.Nodes[control.Life.Loading] != control.Life || control.Life.Loading.Owner != control.Life.Owner.TreeOwner || control.Life.Loading.Owner == nil || control.Life.Loading.Owner.Nodes[control.Life.Loading.Node] != control.Life.Loading {
		return linkDesktopStateObjectPending("ordered Style same lifecycle/tree registries")
	}
	return nil
}

func (h *linkDesktopAddUserOrderedStyleHost) preflight(value linkDesktopAddUserOrderedConstructed, class string, web *linkDesktopWebControlStateBinding) error {
	if value.Class != class || web == nil || web.Runtime != value.Runtime {
		return linkDesktopStateObjectPending("ordered Style original constructor/Web type " + class)
	}
	if err := h.registered(value.Runtime); err != nil {
		return err
	}
	r := value.Runtime
	if r == h.PageRuntime || r.Life.Loading.Parent != nil || !linkDesktopControlStateNull(r.Life.PageField) || r.Life.Loading.RawID != nil {
		return linkDesktopStateObjectPending("ordered Style registration must precede skin/ID/original Add")
	}
	if h.SaveReceiver.Bridge != nil || h.Web[r] != nil || h.Types[r] != nil || r.Life.Track != nil || r.Life.Loading.LoadSelf != nil || r.Life.Loading.Node.SaveSelf != nil {
		return linkDesktopStateObjectPending("ordered Style duplicate or occupied lifecycle slots")
	}
	if web.ControlStyleCreatedSlot != nil || web.ControlStyleSlot != nil || web.StyleLoadSlot != nil || web.StyleSaveSlot != nil || web.StyleTrackSlot != nil || !linkDesktopControlStateNull(web.ControlStyle) {
		return linkDesktopStateObjectPending("ordered Style original slots already owned")
	}
	if h.Steps.RequireOriginalConstructor == nil {
		return linkDesktopStateObjectPending(class + ".ctor defaults and same Web provider")
	}
	return h.Steps.RequireOriginalConstructor(value, web)
}

// b is the actual bindTextBox result, not an adapter reconstructed after Add.
func (h *linkDesktopAddUserOrderedStyleHost) installTextBox(value linkDesktopAddUserOrderedConstructed, b *linkDesktopTextBoxStateBinding, web *linkDesktopWebControlStateBinding) error {
	if h == nil || b == nil || b.Owner != h.TextBoxes || b.Runtime != value.Runtime || h.TextBoxes.Controls[b.Runtime] != b {
		return linkDesktopStateObjectPending("ordered Style exact original TextBox binding")
	}
	if err := h.preflight(value, "System.Web.UI.WebControls.TextBox", web); err != nil {
		return err
	}
	if err := bindLinkDesktopWebControlStyleHost(web); err != nil {
		return err
	}
	r := b.Runtime
	h.Web[r], h.Types[r], h.Text[r] = web, linkDesktopPageTextBoxType, b
	r.Life.Track = web.track
	r.Life.Loading.LoadSelf = web.load
	r.Life.Loading.Node.SaveSelf = func() (any, error) { return h.saveTextBox(r) }
	return nil
}

// bindButton itself only validates runtime/dispatch ownership; it does not need
// an attached Page. Click delegate remove/add remains the ordered builder's job.
func (h *linkDesktopAddUserOrderedStyleHost) installButton(value linkDesktopAddUserOrderedConstructed, b *linkDesktopButtonStateBinding, web *linkDesktopWebControlStateBinding) error {
	if h == nil || b == nil || b.Owner != h.Buttons || b.Runtime != value.Runtime || h.Buttons.Controls[b.Runtime] != b {
		return linkDesktopStateObjectPending("ordered Style exact original Button binding")
	}
	if err := h.preflight(value, "System.Web.UI.WebControls.Button", web); err != nil {
		return err
	}
	if err := bindLinkDesktopWebControlStyleHost(web); err != nil {
		return err
	}
	r := b.Runtime
	h.Web[r], h.Types[r], h.Button[r] = web, linkDesktopPageButtonType, b
	r.Life.Track = web.track
	r.Life.Loading.LoadSelf = web.load
	r.Life.Loading.Node.SaveSelf = web.save
	return nil
}

// bindOriginalDropDownList creates b.Web. Its constructor provider must populate
// the real constructor base fields into that SAME object, not replace it with a
// second empty Web binding. No Page-sensitive list-save provider is fabricated.
func (h *linkDesktopAddUserOrderedStyleHost) installDropDownList(value linkDesktopAddUserOrderedConstructed, b *linkDesktopDropDownStateBinding, web *linkDesktopWebControlStateBinding) error {
	if h == nil || b == nil || b.Owner != h.Dropdowns || b.Runtime != value.Runtime || h.Dropdowns.Controls[b.Runtime] != b || b.Web != web {
		return linkDesktopStateObjectPending("ordered Style exact original DropDownList/Web binding")
	}
	if b.StateRuntimeTypeSlot != nil || b.StateFrameworkTypeSlot != nil || b.StateTypeReferenceEqualSlot != nil {
		return linkDesktopStateObjectPending("ordered Style dropdown concrete Type slots already owned")
	}
	if err := h.preflight(value, "System.Web.UI.WebControls.DropDownList", web); err != nil {
		return err
	}
	if err := bindLinkDesktopWebControlStyleHost(web); err != nil {
		return err
	}
	r := b.Runtime
	h.Web[r], h.Types[r], h.Dropdown[r] = web, linkDesktopPageDropDownListType, b
	b.StateRuntimeTypeSlot = func() (any, error) { return h.runtimeType(r) }
	b.StateFrameworkTypeSlot = func(name string) (any, error) {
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
	b.StateTypeReferenceEqualSlot = linkDesktopPageConcreteTypeEqual
	r.Life.Loading.LoadSelf = b.loadListState
	r.Life.Loading.Node.SaveSelf = b.saveListState
	r.Life.Track = func() error { return trackLinkDesktopOriginalListControlState(b) }
	// Leave SaveIndicesClientJavaScriptSlot and other unresolved Page providers
	// unchanged. Neither a false default nor a premature Page lookup is sound.
	return nil
}

func (h *linkDesktopAddUserOrderedStyleHost) runtimeType(control *linkDesktopControlRuntime) (any, error) {
	if err := h.registered(control); err != nil {
		return nil, err
	}
	if h.Web[control] == nil || h.Web[control].Runtime != control || h.Types[control] == nil {
		return nil, linkDesktopStateObjectPending("ordered Style concrete type not installed")
	}
	switch h.Types[control] {
	case linkDesktopPageTextBoxType:
		if h.Text[control] == nil || h.TextBoxes.Controls[control] != h.Text[control] {
			return nil, linkDesktopStateObjectPending("ordered Style TextBox registry changed")
		}
	case linkDesktopPageButtonType:
		if h.Button[control] == nil || h.Buttons.Controls[control] != h.Button[control] {
			return nil, linkDesktopStateObjectPending("ordered Style Button registry changed")
		}
	case linkDesktopPageDropDownListType:
		if h.Dropdown[control] == nil || h.Dropdowns.Controls[control] != h.Dropdown[control] || h.Dropdown[control].Web != h.Web[control] {
			return nil, linkDesktopStateObjectPending("ordered Style DropDownList/Web registry changed")
		}
	default:
		return nil, linkDesktopStateObjectPending("ordered Style unsupported original runtime type")
	}
	return h.Types[control], nil
}

// Wire to ordered ConstructionSteps.SetWidth. NewUnitDouble must run first at
// the original IL point (185/294/70, Pixel); no Int32 constructor substitution.
// This is only a lossless field-view conversion of the ALREADY constructed Unit.
func (h *linkDesktopAddUserOrderedStyleHost) setWidth(control *linkDesktopControlRuntime, unit auth.LinkDesktopFreeTextBoxToolbarUnit) error {
	if _, err := h.runtimeType(control); err != nil {
		return err
	}
	return linkDesktopWebControlStyleHostSetWidth(h.Web[control], render.LinkDesktopStyleUnitValue{
		Type: unit.Type, Value: unit.Value,
	})
}

// Verify real parent/committed-collection edges before consulting get_Page.
// PageField alone is not evidence of original Add. This reads existing tree
// state only; it never assigns PageField/Parent or invokes CreateChildren.
func (h *linkDesktopAddUserOrderedStyleHost) requireAttached(control *linkDesktopControlRuntime) error {
	if err := h.registered(control); err != nil {
		return err
	}
	seen := make(map[*linkDesktopControlTreeLoading]bool)
	for current := control.Life.Loading; current != h.PageRuntime.Life.Loading; current = current.Parent {
		if current == nil || seen[current] || current.Owner != h.PageRuntime.Life.Loading.Owner || current.Owner.Nodes[current.Node] != current || h.Page.Owner.Runtime.Nodes[current] == nil {
			return linkDesktopStateObjectPending("ordered Style original Add path to Page missing")
		}
		seen[current] = true
		parent := current.Parent
		if parent == nil || parent.Owner != current.Owner || parent.Node == nil || parent.Node.Children == nil {
			return linkDesktopStateObjectPending("ordered Style original parent collection missing")
		}
		occurrences := 0
		for _, child := range parent.Node.Children.Items {
			if child == current.Node {
				occurrences++
			}
		}
		if occurrences != 1 {
			return linkDesktopStateObjectPending("ordered Style parent collection lacks unique actual child")
		}
	}
	value, err := control.Life.page()
	if err != nil {
		return err
	}
	page, err := linkDesktopInputDispatchPage(h.Page.Owner, value)
	if err != nil {
		return err
	}
	if page != h.Page {
		return linkDesktopStateObjectPending("ordered Style attached control resolves another Page")
	}
	return nil
}

// Call only AFTER the Form itself was added to the real Page and the genuine
// newLinkDesktopAddUserControlBridge completed. No late style/Width batch runs.
func (h *linkDesktopAddUserOrderedStyleHost) bindAttachedBridge(bridge *linkDesktopAddUserControlBridge, save, back *linkDesktopButtonStateBinding) error {
	if h == nil || bridge == nil || bridge.Page != h.Page || bridge.TextBoxes != h.TextBoxes || bridge.Dropdowns != h.Dropdowns || save == nil || back == nil || save == back || save.Owner != h.Buttons || back.Owner != h.Buttons || h.SaveReceiver.Bridge != nil {
		return linkDesktopStateObjectPending("ordered Style genuine attached Bridge/button owners")
	}
	if bridge.Title == bridge.URL || len(h.Web) != 5 || len(h.Text) != 2 || len(h.Button) != 2 || len(h.Dropdown) != 1 || h.Text[bridge.Title] == nil || h.Text[bridge.URL] == nil || h.Dropdown[bridge.Category] == nil || h.Button[save.Runtime] != save || h.Button[back.Runtime] != back {
		return linkDesktopStateObjectPending("ordered Style exact original five constructed controls")
	}
	for _, control := range []*linkDesktopControlRuntime{bridge.Title, bridge.URL, bridge.Category, save.Runtime, back.Runtime} {
		if _, err := h.runtimeType(control); err != nil {
			return err
		}
		if err := h.requireAttached(control); err != nil {
			return err
		}
	}
	if err := h.requireAttached(bridge.Editor); err != nil {
		return err
	}
	h.SaveReceiver.Bridge = bridge
	h.SaveReceiver.Save, h.SaveReceiver.Back = save, back
	h.SaveReceiver.Dropdown = h.Dropdown[bridge.Category]
	return nil
}

func (h *linkDesktopAddUserOrderedStyleHost) saveTextBox(control *linkDesktopControlRuntime) (any, error) {
	if h == nil || h.SaveReceiver == nil || h.SaveReceiver.Bridge == nil {
		return nil, linkDesktopStateObjectPending("ordered TextBox SaveViewState awaits real attached Bridge")
	}
	if _, err := h.runtimeType(control); err != nil {
		return nil, err
	}
	if h.Text[control] == nil {
		return nil, linkDesktopStateObjectPending("ordered TextBox SaveViewState original receiver")
	}
	return h.SaveReceiver.saveTextBox(control)
}
