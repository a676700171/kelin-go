package httpapp

import (
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Unlike the old standalone binder, this adapter neither allocates a second
// WebControl nor supplies constructor defaults after construction has finished.
func (o *linkDesktopDropDownStateOwner) bindOrderedDropDownList(object *linkDesktopAddUserOrderedObject) (*linkDesktopDropDownStateBinding, error) {
	if o == nil || o.Dispatch == nil || o.Controls == nil || o.Events == nil || object == nil || !object.ConstructorDone || object.AdapterInstalled || object.Kind != linkDesktopAddUserOrderedDropdown {
		return nil, linkDesktopStateObjectPending("ordered completed original dropdown constructor")
	}
	control := object.Runtime
	if control == nil || control.Owner != o.Dispatch.Runtime || control.Life == nil || control.Life.Loading == nil || o.Dispatch.Runtime.Nodes[control.Life.Loading] != control || control.Life.Loading.Node == nil || control.Life.Loading.Node.Control == nil || object.Web == nil || object.Web.Runtime != control || o.Controls[control] != nil || o.Dispatch.Controls[control] != nil {
		return nil, linkDesktopStateObjectPending("ordered dropdown same constructor/runtime/Web registry")
	}
	b := &linkDesktopDropDownStateBinding{
		Owner: o, Runtime: control, Web: object.Web,
		ItemsField: object.Items, CachedSelectedIndex: object.CachedIndex,
		CachedSelectedValue: object.CachedValue, CachedSelectedIndices: object.CachedIndices,
		StateLoaded: object.StateLoaded,
		RuntimeType: func() (*linkDesktopEventSupportType, error) { return linkDesktopDropDownEventSupportType, nil },
	}
	o.Controls[control] = b
	b.ItemsSlot = b.itemsBase
	b.SelectedIndexSlot = func() (int32, error) { return render.ReadLinkDesktopDropDownListSelectedIndex(b.selectionSteps()) }
	b.SelectedIndexSetSlot = b.setSelectedIndex
	b.ClearSelectionSlot = func() error { return render.ClearLinkDesktopListSelection(b.mutationSteps()) }
	b.StateSelectedIndicesSlot = b.selectedIndicesBase
	b.EnsureDataBoundSlot = b.ensureDataBound
	b.DataBindSlot = b.dataBind
	b.LoadSlot = func(key legacy.Text, collection any) (bool, error) {
		return render.LoadLinkDesktopDropDownPostData(b.postDataSteps(), key, collection)
	}
	b.ChangedSlot = func() error { return render.RaiseLinkDesktopDropDownPostDataChangedEvent(b.postDataSteps()) }
	if err := o.Dispatch.bindControl(control, &linkDesktopDispatchHandlers{Data: &linkDesktopDispatchDataHandler{
		Load: func(key legacy.Text, collection *linkDesktopPageValueCollection) (bool, error) {
			return render.LoadLinkDesktopDropDownPostDataInterface(func(_ any, key legacy.Text, values any) (bool, error) {
				if b.LoadSlot == nil {
					return false, linkDesktopStateObjectPending("actual DropDownList.LoadPostData virtual slot")
				}
				return b.LoadSlot(key, values)
			}, control, key, collection)
		},
		Changed: func() error {
			return render.RaiseLinkDesktopDropDownPostDataChangedEventInterface(func(any) error {
				if b.ChangedSlot == nil {
					return linkDesktopStateObjectPending("actual DropDownList.changed virtual slot")
				}
				return b.ChangedSlot()
			}, control)
		},
	}}); err != nil {
		delete(o.Controls, control)
		return nil, err
	}
	return b, nil
}

// Bind before the first construction call. Non-standard types still need their
// actual parser/HTML/editor adapters; they never inherit standard-control slots.
func bindLinkDesktopOrderedStandardStyle(p *linkDesktopAddUserOrderedProvider, h *linkDesktopAddUserOrderedStyleHost, other func(*linkDesktopAddUserOrderedObject) error) error {
	if p == nil || h == nil || h.Page == nil || h.Page.Owner == nil || h.Page.Owner.Runtime != p.Owner || h.PageRuntime == nil || h.PageRuntime.Owner != p.Owner || h.TextBoxes == nil || h.Buttons == nil || h.Dropdowns == nil || h.TextBoxes.Dispatch != h.Page.Owner || h.Buttons.Dispatch != h.Page.Owner || h.Dropdowns.Dispatch != h.Page.Owner || p.Steps.InstallCompleted != nil || h.Steps.RequireOriginalConstructor != nil || len(h.Web) != 0 {
		return linkDesktopStateObjectPending("ordered constructor/Style fresh same-owner binding")
	}
	h.Steps.RequireOriginalConstructor = p.requireOriginalConstructor
	p.Steps.InstallCompleted = func(object *linkDesktopAddUserOrderedObject) error {
		if object == nil || p.Objects[object.Runtime] != object || !object.ConstructorDone || object.AdapterInstalled {
			return linkDesktopStateObjectPending("ordered completed constructor adapter receiver")
		}
		value := linkDesktopAddUserOrderedConstructed{Class: object.Kind.class(), Runtime: object.Runtime}
		switch object.Kind {
		case linkDesktopAddUserOrderedTextBox:
			b, err := h.TextBoxes.bindTextBox(object.Runtime)
			if err != nil {
				return err
			}
			return h.installTextBox(value, b, object.Web)
		case linkDesktopAddUserOrderedButton:
			b, err := h.Buttons.bindButton(object.Runtime)
			if err != nil {
				return err
			}
			return h.installButton(value, b, object.Web)
		case linkDesktopAddUserOrderedDropdown:
			b, err := h.Dropdowns.bindOrderedDropDownList(object)
			if err != nil {
				return err
			}
			return h.installDropDownList(value, b, object.Web)
		default:
			if other == nil {
				return linkDesktopStateObjectPending("ordered actual non-Web constructor adapter " + object.Kind.class())
			}
			return other(object)
		}
	}
	return nil
}
