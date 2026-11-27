package httpapp

import "kelin-go/internal/auth"

// A mapped CLR Object[] allocation needs a reference identity even at length
// zero: a Go zero-length slice alone cannot establish ReferenceEquals.
type linkDesktopAddUserToolbarObjectArray struct {
	Values []any
	marker byte
}

type linkDesktopAddUserToolbarArrayConstructorFields struct {
	Object *linkDesktopListArrayObject
	Items  *linkDesktopAddUserToolbarObjectArray
}

type linkDesktopAddUserToolbarListConstructorFields struct {
	Object          *auth.LinkDesktopFreeTextBoxToolbarList
	ItemArray       *linkDesktopListArrayObject
	Index           int32
	ConstructorDone bool
}

type linkDesktopAddUserToolbarIdentitySteps struct {
	// This provider owns the original ArrayList type-initializer/static field
	// boundary. There is no local newarr/default singleton fallback. Nil means
	// the actual static Object[] reference is null, not an empty array.
	ReadEmptyArray func() (*linkDesktopAddUserToolbarObjectArray, error)
}

// Constructor-only binding. Values on the auth wrapper are deliberately never
// initialized or used as a second itemArray. Later ToolbarList Add/getters and
// enumeration must address ItemArray/Index using their own saved bodies.
type linkDesktopAddUserToolbarIdentityHost struct {
	Provider *linkDesktopAddUserOrderedProvider
	Steps    linkDesktopAddUserToolbarIdentitySteps
	Lists    map[*auth.LinkDesktopFreeTextBoxToolbarList]*linkDesktopAddUserToolbarListConstructorFields
	Arrays   map[*linkDesktopListArrayObject]*linkDesktopAddUserToolbarArrayConstructorFields
}

func newLinkDesktopAddUserToolbarIdentityHost(p *linkDesktopAddUserOrderedProvider, steps linkDesktopAddUserToolbarIdentitySteps) (*linkDesktopAddUserToolbarIdentityHost, error) {
	if p == nil || p.Owner == nil || p.Steps.NewToolbarList != nil {
		return nil, linkDesktopStateObjectPending("actual ToolbarList constructor slot owner")
	}
	h := &linkDesktopAddUserToolbarIdentityHost{
		Provider: p,
		Steps:    steps,
		Lists:    make(map[*auth.LinkDesktopFreeTextBoxToolbarList]*linkDesktopAddUserToolbarListConstructorFields),
		Arrays:   make(map[*linkDesktopListArrayObject]*linkDesktopAddUserToolbarArrayConstructorFields),
	}
	p.Steps.NewToolbarList = h.newToolbarList
	return h, nil
}

// mscorlib 06001634: Object.ctor(ret), ldsfld emptyArray, stfld _items.
// Size/version remain allocation zeros; the ldsfld is NOT moved before ctor.
func (h *linkDesktopAddUserToolbarIdentityHost) newArrayList() (*linkDesktopListArrayObject, error) {
	object := &linkDesktopListArrayObject{}
	fields := &linkDesktopAddUserToolbarArrayConstructorFields{Object: object}
	h.Arrays[object] = fields
	// The separately saved System.Object.ctor 06000001 is ret only.
	if h.Steps.ReadEmptyArray == nil {
		return nil, linkDesktopStateObjectPending("original ArrayList.emptyArray static initializer/reference")
	}
	items, err := h.Steps.ReadEmptyArray()
	if err != nil {
		return nil, err
	}
	if items != nil && items.Values == nil {
		// Mapping contract, not an extra native constructor guard: nil slice
		// cannot represent a nonnull Object[] to the existing ldlen adapter.
		return nil, linkDesktopStateObjectPending("nonnull original Object[] backing representation")
	}
	fields.Items = items
	if items != nil {
		object.Buffer = items.Values
	} else {
		object.Buffer = nil
	}
	return object, nil
}

// FTB ToolbarList 0600001D: new ArrayList, itemArray store, index=-1, then
// Object.ctor(ret). The failed newobj must not commit either following field.
func (h *linkDesktopAddUserToolbarIdentityHost) newToolbarList() (*auth.LinkDesktopFreeTextBoxToolbarList, error) {
	if h == nil || h.Provider == nil || h.Provider.Owner == nil {
		return nil, linkDesktopStateObjectPending("same-owner ToolbarList constructor host")
	}
	object := &auth.LinkDesktopFreeTextBoxToolbarList{}
	fields := &linkDesktopAddUserToolbarListConstructorFields{Object: object}
	h.Lists[object] = fields
	array, err := h.newArrayList()
	if err != nil {
		return nil, err
	}
	fields.ItemArray = array
	fields.Index = -1
	// The separately saved System.Object.ctor 06000001 is ret only.
	fields.ConstructorDone = true
	return object, nil
}

func (h *linkDesktopAddUserToolbarIdentityHost) listFields(object *auth.LinkDesktopFreeTextBoxToolbarList) (*linkDesktopAddUserToolbarListConstructorFields, error) {
	if object == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ToolbarList receiver")
	}
	if h == nil {
		return nil, linkDesktopStateObjectPending("actual ToolbarList field registry")
	}
	fields := h.Lists[object]
	if fields == nil || fields.Object != object || !fields.ConstructorDone {
		return nil, linkDesktopStateObjectPending("same constructed ToolbarList itemArray/index receiver")
	}
	return fields, nil
}

// These are constructor field references, not a live ArrayList mutation bridge.
// An integration must route subsequent _items replacement through this same
// reference before using identity-sensitive ArrayList/ToolbarList operations.
func (h *linkDesktopAddUserToolbarIdentityHost) arrayConstructorFields(object *linkDesktopListArrayObject) (*linkDesktopAddUserToolbarArrayConstructorFields, error) {
	if object == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ArrayList receiver")
	}
	if h == nil || h.Arrays[object] == nil || h.Arrays[object].Object != object {
		return nil, linkDesktopStateObjectPending("same constructed ArrayList _items reference")
	}
	return h.Arrays[object], nil
}
