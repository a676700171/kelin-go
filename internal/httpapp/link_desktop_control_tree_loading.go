package httpapp

import (
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type linkDesktopControlRuntimeType struct{ Name legacy.Text }

type linkDesktopControlTreeOwner struct {
	Nodes         map[*linkDesktopControlTree]*linkDesktopControlTreeLoading
	TypeModes     map[*linkDesktopControlRuntimeType]bool
	ModeAttribute func(*linkDesktopControlRuntimeType) (bool, error)
	OrdinalCase   func(legacy.Text, legacy.Text) (bool, error)
}

type linkDesktopDelayedStateKey struct {
	String bool
	Index  int32
	Text   string
}

type linkDesktopDelayedControlState struct {
	Items map[linkDesktopDelayedStateKey]any
}

func linkDesktopDelayedKey(value any) (linkDesktopDelayedStateKey, error) {
	switch value := value.(type) {
	case int32:
		return linkDesktopDelayedStateKey{Index: value}, nil
	case legacy.Text:
		if value != nil {
			return linkDesktopDelayedStateKey{String: true, Text: linkDesktopStateTextKey(value)}, nil
		}
	case nil:
	default:
		return linkDesktopDelayedStateKey{}, linkDesktopStateObjectPending("ControlsViewState key outside Int32/String")
	}
	return linkDesktopDelayedStateKey{}, linkDesktopStateFailure("ArgumentNullException", "Hashtable key")
}

func (d *linkDesktopDelayedControlState) get(key any) (any, error) {
	if d == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ControlsViewState.get_Item")
	}
	k, err := linkDesktopDelayedKey(key)
	if err != nil {
		return nil, err
	}
	return d.Items[k], nil
}

func (d *linkDesktopDelayedControlState) remove(key any) error {
	if d == nil {
		return linkDesktopStateFailure("NullReferenceException", "ControlsViewState.Remove")
	}
	k, err := linkDesktopDelayedKey(key)
	if err == nil {
		delete(d.Items, k)
	}
	return err
}

// Every load binding addresses the SAME tree node/collection/base StateBag as
// recursive save. The owner registry never substitutes wire nodes for controls.
type linkDesktopControlTreeLoading struct {
	Owner                 *linkDesktopControlTreeOwner
	Node                  *linkDesktopControlTree
	RawID                 legacy.Text
	Parent                *linkDesktopControlTreeLoading
	Naming                *linkDesktopControlTreeLoading
	Occasional            bool
	NamedID               int32
	Named                 *linkDesktopStateBag
	Delayed               *linkDesktopDelayedControlState
	Page                  func() (any, error)
	IsPostBack            func(any) (bool, error)
	LoadSelf              func(any) error
	LoadAdapter           func(any) error
	GetType               func() (*linkDesktopControlRuntimeType, error)
	GetParent             func() (*linkDesktopControlTreeLoading, error)
	GetControls           func() (*linkDesktopControlTreeCollection, error)
	ResolveAdapter        func() error
	CreateChildren        func() error
	AdapterCreateChildren func() error
	LegacyRendering       func() (bool, error)
}

// Initial raw ID is for a fresh compiled control, not a replacement for set_ID
// on a live control with naming/UniqueID caches.
func (o *linkDesktopControlTreeOwner) bind(node *linkDesktopControlTree, id legacy.Text) (*linkDesktopControlTreeLoading, error) {
	if o == nil || node == nil || node.Control == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control tree binding")
	}
	if o.Nodes == nil {
		o.Nodes = make(map[*linkDesktopControlTree]*linkDesktopControlTreeLoading)
	}
	if _, exists := o.Nodes[node]; exists {
		return nil, linkDesktopStateObjectPending("Control already has a load owner")
	}
	b := &linkDesktopControlTreeLoading{Owner: o, Node: node, RawID: slices.Clone(id), Occasional: node.Children != nil}
	if id != nil {
		node.Control.Flags |= 1
	}
	o.Nodes[node] = b
	if node.HasControls == nil {
		node.HasControls = b.actualHasControls
	}
	if node.ID == nil {
		node.ID = b.id
	}
	if node.EnsureID == nil {
		node.EnsureID = b.ensureID
	}
	if node.LoadByID == nil {
		node.LoadByID = b.modeByID
	}
	return b, nil
}

func (o *linkDesktopControlTreeOwner) binding(node *linkDesktopControlTree) (*linkDesktopControlTreeLoading, error) {
	if node == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "child Control")
	}
	if o == nil || o.Nodes[node] == nil {
		return nil, linkDesktopStateObjectPending("child Control has no same-owner load binding")
	}
	return o.Nodes[node], nil
}

func linkDesktopControlCollectionCount(c *linkDesktopControlTreeCollection) (int32, error) {
	if c == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "ControlCollection.Count")
	}
	if c.Count != nil {
		return c.Count()
	}
	if int64(len(c.Items)) > 1<<31-1 {
		return 0, linkDesktopStateObjectPending("ControlCollection Int32 count")
	}
	return int32(len(c.Items)), nil
}

func (b *linkDesktopControlTreeLoading) actualHasControls() (bool, error) {
	if b.Node.Children == nil {
		return false, nil
	}
	count, err := linkDesktopControlCollectionCount(b.Node.Children)
	return count > 0, err
}

func (b *linkDesktopControlTreeLoading) controls() (*linkDesktopControlTreeCollection, error) {
	if b.GetControls != nil {
		return b.GetControls()
	}
	if b.Node.Children == nil {
		b.Occasional = true
		b.Node.Children = &linkDesktopControlTreeCollection{}
	}
	return b.Node.Children, nil
}

func (b *linkDesktopControlTreeLoading) modeByID() (bool, error) {
	if b.GetType == nil {
		return false, linkDesktopStateObjectPending("ViewStateModeByIdAttribute type/attribute owner")
	}
	typeID, err := b.GetType()
	if err != nil {
		return false, err
	}
	if typeID == nil {
		return false, linkDesktopStateFailure("ArgumentNullException", "ViewStateModeByIdAttribute type key")
	}
	if value, exists := b.Owner.TypeModes[typeID]; exists {
		return value, nil
	}
	if b.Owner.ModeAttribute == nil {
		return false, linkDesktopStateObjectPending("ViewStateModeByIdAttribute attribute lookup")
	}
	value, err := b.Owner.ModeAttribute(typeID)
	if err != nil {
		return false, err
	}
	if b.Owner.TypeModes == nil {
		b.Owner.TypeModes = make(map[*linkDesktopControlRuntimeType]bool)
	}
	b.Owner.TypeModes[typeID] = value
	return value, nil
}

func (b *linkDesktopControlTreeLoading) id() (legacy.Text, error) {
	if b.Node.Control.Flags&(1|2048) == 0 {
		return nil, nil
	}
	return slices.Clone(b.RawID), nil
}

func (b *linkDesktopControlTreeLoading) ensureID() error {
	if b.Naming == nil {
		return nil
	}
	if b.RawID == nil {
		if err := b.generateID(); err != nil {
			return err
		}
	}
	b.Node.Control.Flags |= 2048
	return nil
}

func (b *linkDesktopControlTreeLoading) generateID() error {
	b.Node.Control.Flags |= 2097152
	if b.Naming == nil {
		return linkDesktopStateFailure("NullReferenceException", "naming Control.EnsureOccasionalFields")
	}
	b.Naming.Occasional = true
	id := b.Naming.NamedID
	b.Naming.NamedID++
	if b.LegacyRendering == nil {
		return linkDesktopStateObjectPending("Control.EnableLegacyRendering")
	}
	old, err := b.LegacyRendering()
	if err != nil {
		return err
	}
	number := strconv.FormatInt(int64(id), 10)
	if old {
		b.RawID = legacy.TextFromString("_ctl" + number)
	} else {
		if id < 0 {
			return linkDesktopStateFailure("IndexOutOfRangeException", "Control.automaticIDs")
		}
		if id < 10 {
			number = "0" + number
		}
		b.RawID = legacy.TextFromString("ctl" + number)
	}
	b.Naming.Named = nil
	return nil
}

func (b *linkDesktopControlTreeLoading) parent() (*linkDesktopControlTreeLoading, error) {
	if b.GetParent != nil {
		return b.GetParent()
	}
	return b.Parent, nil
}

func (b *linkDesktopControlTreeLoading) namingContainer() (*linkDesktopControlTreeLoading, error) {
	if b == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control.NamingContainer")
	}
	if b.Naming != nil {
		return b.Naming, nil
	}
	parent, err := b.parent()
	if err != nil || parent == nil {
		return nil, err
	}
	parent, err = b.parent()
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "parent Control.flags")
	}
	naming := parent.Node.Control.Flags&128 != 0
	parent, err = b.parent()
	if err != nil {
		return nil, err
	}
	if !naming {
		parent, err = parent.namingContainer()
		if err != nil {
			return nil, err
		}
	}
	b.Naming = parent
	return parent, nil
}

func (b *linkDesktopControlTreeLoading) ensureChildren() error {
	if b.Node.Control.Flags&(8|256) != 0 {
		return nil
	}
	b.Node.Control.Flags |= 256
	defer func() { b.Node.Control.Flags &^= 256 }()
	if b.ResolveAdapter == nil {
		return linkDesktopStateObjectPending("Control.ResolveAdapter for child creation")
	}
	if err := b.ResolveAdapter(); err != nil {
		return err
	}
	create := b.CreateChildren
	if b.Node.Adapter != nil {
		create = b.AdapterCreateChildren
	}
	if create == nil {
		return linkDesktopStateObjectPending("Control/adapter CreateChildControls")
	}
	if err := create(); err != nil {
		return err
	}
	b.Node.Control.Flags |= 8
	return nil
}

func (b *linkDesktopControlTreeLoading) fillNames(owner *linkDesktopControlTreeLoading, c *linkDesktopControlTreeCollection) error {
	count, err := linkDesktopControlCollectionCount(c)
	if err != nil {
		return err
	}
	for i := int32(0); i < count; i++ {
		node, err := c.at(i)
		if err != nil {
			return err
		}
		child, err := b.Owner.binding(node)
		if err != nil {
			return err
		}
		if child.RawID != nil {
			owner.Occasional = true
			index, err := owner.Named.find(child.RawID)
			if err != nil {
				return err
			}
			if index >= 0 {
				return &linkDesktopPageFrameworkFailure{Type: "System.Web.HttpException", Operation: "Duplicate_id_used: FindControl"}
			}
			owner.Named.Entries = append(owner.Named.Entries, linkDesktopStateBagEntry{Key: slices.Clone(child.RawID), Item: &linkDesktopStateItem{Value: child}})
		}
		has, err := node.HasControls()
		if err != nil {
			return err
		}
		if has && node.Control.Flags&128 == 0 {
			children, err := child.controls()
			if err != nil {
				return err
			}
			if err := b.fillNames(owner, children); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *linkDesktopControlTreeLoading) findControl(id legacy.Text, offset int32) (*linkDesktopControlTreeLoading, error) {
	if b == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control.FindControl")
	}
	if err := b.ensureChildren(); err != nil {
		return nil, err
	}
	if b.Node.Control.Flags&128 == 0 {
		naming, err := b.namingContainer()
		if err != nil || naming == nil {
			return nil, err
		}
		return naming.findControl(id, offset)
	}
	has, err := b.Node.HasControls()
	if err != nil {
		return nil, err
	}
	if has && b.Named == nil {
		if !b.Occasional {
			return nil, linkDesktopStateFailure("NullReferenceException", "Control.OccasionalFields")
		}
		b.Named = &linkDesktopStateBag{IgnoreCase: true, OrdinalIgnoreCase: b.Owner.OrdinalCase}
		if err := b.fillNames(b, b.Node.Children); err != nil {
			return nil, err
		}
	}
	if !b.Occasional || b.Named == nil {
		return nil, nil
	}
	if id == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "String.IndexOfAny")
	}
	if offset < 0 || int64(offset) > int64(len(id)) {
		return nil, linkDesktopStateFailure("ArgumentOutOfRangeException", "String.IndexOfAny startIndex")
	}
	end := int32(len(id))
	for i := offset; int64(i) < int64(len(id)); i++ {
		if id[i] == '$' || id[i] == ':' {
			end = i
			break
		}
	}
	index, err := b.Named.find(id[offset:end])
	if err != nil || index < 0 {
		return nil, err
	}
	child, ok := b.Named.Entries[index].Item.Value.(*linkDesktopControlTreeLoading)
	if !ok || child == nil {
		return nil, nil
	}
	if int64(end) == int64(len(id)) {
		return child, nil
	}
	return child.findControl(id, end+1)
}

func linkDesktopControlStateListAt(list *linkDesktopStateList, index int) (any, error) {
	if list == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ArrayList.get_Item")
	}
	if index < 0 || index >= len(list.Items) {
		return nil, linkDesktopStateFailure("ArgumentOutOfRangeException", "ArrayList.get_Item")
	}
	return list.Items[index], nil
}

func (b *linkDesktopControlTreeLoading) delay(key, value any) error {
	b.Occasional = true
	if b.Delayed == nil {
		b.Delayed = &linkDesktopDelayedControlState{Items: make(map[linkDesktopDelayedStateKey]any)}
	}
	k, err := linkDesktopDelayedKey(key)
	if err != nil {
		return err
	}
	b.Delayed.Items[k] = value
	return nil
}

func (b *linkDesktopControlTreeLoading) loadChildrenByIndex(list *linkDesktopStateList) error {
	controls, err := b.controls()
	if err != nil {
		return err
	}
	count, err := linkDesktopControlCollectionCount(controls)
	if err != nil {
		return err
	}
	if list == nil {
		return linkDesktopStateFailure("NullReferenceException", "ArrayList.Count")
	}
	length := len(list.Items)
	for i := 0; i < length; i += 2 {
		key, err := linkDesktopControlStateListAt(list, i)
		if err != nil {
			return err
		}
		if key == nil {
			return linkDesktopStateFailure("NullReferenceException", "child index unbox Int32")
		}
		index, ok := key.(int32)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "child index unbox Int32")
		}
		value, err := linkDesktopControlStateListAt(list, i+1)
		if err != nil {
			return err
		}
		if index < count {
			node, err := controls.at(index)
			if err != nil {
				return err
			}
			child, err := b.Owner.binding(node)
			if err != nil {
				return err
			}
			if err := child.loadRecursive(value); err != nil {
				return err
			}
		} else if err := b.delay(index, value); err != nil {
			return err
		}
	}
	return nil
}

func (b *linkDesktopControlTreeLoading) loadChildrenByID(list *linkDesktopStateList) error {
	if list == nil {
		return linkDesktopStateFailure("NullReferenceException", "ArrayList.Count")
	}
	length := len(list.Items)
	for i := 0; i < length; i += 2 {
		key, err := linkDesktopControlStateListAt(list, i)
		if err != nil {
			return err
		}
		var id legacy.Text
		if key != nil {
			var ok bool
			id, ok = key.(legacy.Text)
			if !ok {
				return linkDesktopStateFailure("InvalidCastException", "child ID cast String")
			}
		}
		value, err := linkDesktopControlStateListAt(list, i+1)
		if err != nil {
			return err
		}
		child, err := b.findControl(id, 0)
		if err != nil {
			return err
		}
		if child != nil {
			if err := child.loadRecursive(value); err != nil {
				return err
			}
		} else if err := b.delay(id, value); err != nil {
			return err
		}
	}
	return nil
}

func (b *linkDesktopControlTreeLoading) loadRecursive(saved any) error {
	if b == nil || b.Node == nil || b.Node.Control == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control.LoadViewStateRecursive")
	}
	return b.Node.Control.loadRecursive(saved, linkDesktopControlRecursiveLoad{
		Page: b.Page, IsPostBack: b.IsPostBack, Load: b.LoadSelf, LoadByID: b.Node.LoadByID,
		AdapterLoad: func(state any) error {
			if b.Node.Adapter == nil {
				return nil
			}
			if b.LoadAdapter == nil {
				return linkDesktopStateObjectPending("ControlAdapter.LoadAdapterViewState")
			}
			return b.LoadAdapter(state)
		}, LoadChildrenByID: b.loadChildrenByID, LoadChildrenByIndex: b.loadChildrenByIndex,
	})
}

// This is the ViewState phase INSIDE AddedControl, after original parent,
// naming, InitRecursive and required-ControlState registration. It is not a
// replacement for the full AddedControl/Load/PreRender lifecycle.
func (b *linkDesktopControlTreeLoading) loadAddedChildViewState(child *linkDesktopControlTreeLoading, index int32) error {
	if b.Node.Control.State < 4 {
		return nil
	}
	var state any
	if b.Occasional && b.Delayed != nil {
		var err error
		state, err = b.Delayed.get(index)
		if err != nil {
			return err
		}
		byID, err := b.Node.LoadByID()
		if err != nil {
			return err
		}
		var key any = index
		if byID {
			if err := child.Node.EnsureID(); err != nil {
				return err
			}
			id, err := child.Node.ID()
			if err != nil {
				return err
			}
			key = id
		}
		state, err = b.Delayed.get(key)
		if err != nil {
			return err
		}
		if byID {
			id, err := child.Node.ID()
			if err != nil {
				return err
			}
			key = id
		}
		if err := b.Delayed.remove(key); err != nil {
			return err
		}
	}
	return child.loadRecursive(state)
}

func (b *linkDesktopControlTreeLoading) hasChildViewState() bool {
	return b.Occasional && b.Delayed != nil && len(b.Delayed.Items) > 0
}

func (b *linkDesktopControlTreeLoading) clearChildViewState() { b.Delayed = nil }
