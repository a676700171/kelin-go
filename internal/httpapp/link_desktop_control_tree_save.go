package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

type linkDesktopControlTreeAdapter struct {
	Save func() (any, error)
}

type linkDesktopControlTreeCollection struct {
	Items []*linkDesktopControlTree
	Count func() (int32, error)
	Item  func(int32) (*linkDesktopControlTree, error)
}

func (c *linkDesktopControlTreeCollection) at(index int32) (*linkDesktopControlTree, error) {
	if c == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ControlCollection.get_Item")
	}
	if c.Item != nil {
		return c.Item(index)
	}
	if index < 0 || int64(index) >= int64(len(c.Items)) {
		return nil, linkDesktopStateFailure("ArgumentOutOfRangeException", "ControlCollection.get_Item")
	}
	return c.Items[index], nil
}

// The collection and StateBag are owned objects, not prebuilt wire children.
// Hooks describe CLR virtual methods and unresolved type/identity primitives;
// missing identity/type hooks remain pending rather than inventing control IDs.
type linkDesktopControlTree struct {
	Control      *linkDesktopControlState
	Adapter      *linkDesktopControlTreeAdapter
	Children     *linkDesktopControlTreeCollection
	SaveSelf     func() (any, error)
	SaveOverride func() (any, error)
	HasControls  func() (bool, error)
	LoadByID     func() (bool, error)
	EnsureID     func() error
	ID           func() (legacy.Text, error)
}

func (n *linkDesktopControlTree) saveViewStateRecursive() (any, error) {
	if n == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control.SaveViewStateRecursive")
	}
	if n.SaveOverride != nil {
		return n.SaveOverride()
	}
	if n.Control == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control.flags")
	}
	if n.Control.Flags&4 != 0 {
		return nil, nil
	}
	var adapterState any
	if n.Adapter != nil {
		if n.Adapter.Save == nil {
			return nil, linkDesktopStateObjectPending("ControlAdapter.SaveAdapterViewState")
		}
		var err error
		adapterState, err = n.Adapter.Save()
		if err != nil {
			return nil, err
		}
	}
	selfSave := n.SaveSelf
	if selfSave == nil {
		selfSave = n.Control.save
	}
	selfState, err := selfSave()
	if err != nil {
		return nil, err
	}
	hasChildren := n.Children != nil && len(n.Children.Items) != 0
	if n.HasControls == nil && n.Children != nil && n.Children.Count != nil {
		return nil, linkDesktopStateObjectPending("Control.HasControls for custom ControlCollection")
	}
	if n.HasControls != nil {
		hasChildren, err = n.HasControls()
		if err != nil {
			return nil, err
		}
	}
	var childState *linkDesktopStateList
	if hasChildren {
		children := n.Children
		if children == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "ControlCollection.Count")
		}
		// Native captures one collection and Count, but retrieves each item live.
		count := int32(len(children.Items))
		if children.Count != nil {
			count, err = children.Count()
			if err != nil {
				return nil, err
			}
		} else if int64(len(children.Items)) > 1<<31-1 {
			return nil, linkDesktopStateObjectPending("ControlCollection Int32 count")
		}
		if n.LoadByID == nil {
			return nil, linkDesktopStateObjectPending("Control.LoadViewStateByID type cache")
		}
		byID, err := n.LoadByID()
		if err != nil {
			return nil, err
		}
		for index := int32(0); index < count; index++ {
			child, err := children.at(index)
			if err != nil {
				return nil, err
			}
			saved, err := child.saveViewStateRecursive()
			if err != nil {
				return nil, err
			}
			if saved == nil {
				continue
			}
			if childState == nil {
				childState = &linkDesktopStateList{}
			}
			var key any = index
			if byID {
				if child.EnsureID == nil {
					return nil, linkDesktopStateObjectPending("Control.EnsureID naming-container identity")
				}
				if err := child.EnsureID(); err != nil {
					return nil, err
				}
				if child.ID == nil {
					return nil, linkDesktopStateObjectPending("Control.get_ID")
				}
				id, err := child.ID()
				if err != nil {
					return nil, err
				}
				key = nil
				if id != nil {
					key = slices.Clone(id)
				}
			}
			childState.Items = append(childState.Items, key, saved)
		}
	}
	var children any
	if childState != nil {
		children = childState
	}
	// Re-read the adapter field AFTER child callbacks; do not snapshot presence.
	if n.Adapter != nil {
		if selfState == nil && adapterState == nil && children == nil {
			return nil, nil
		}
		return &linkDesktopStateTriplet{First: selfState, Second: adapterState, Third: children}, nil
	}
	if selfState == nil && children == nil {
		return nil, nil
	}
	return &linkDesktopStatePair{First: selfState, Second: children}, nil
}
