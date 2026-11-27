package httpapp

import "kelin-go/internal/legacy"

// Virtual calls and the actual Empty static are not zero-argument lifecycle
// hooks. All collection receivers come from the same shared Control fields.
type linkDesktopAddUserSharedLoadSteps struct {
	EventArgsEmpty         func() (any, error)
	OnLoadVirtual          func(*linkDesktopControlRuntime, any) error
	AdapterOnLoadVirtual   func(*linkDesktopControlTreeAdapter, any) error
	SetCollectionReadOnly  func(*linkDesktopControlCollectionState, legacy.Text) (legacy.Text, error)
	CollectionCountVirtual func(*linkDesktopControlCollectionState) (int32, error)
	CollectionItemVirtual  func(*linkDesktopControlCollectionState, int32) (*linkDesktopControlRuntime, error)
	ChildLoadVirtual       func(*linkDesktopControlRuntime) error
}

func (h *linkDesktopAddUserSharedFieldHost) loadOccasional(r *linkDesktopControlRuntime) (*linkDesktopAddUserOccasionalFields, error) {
	f, err := h.control(r)
	if err != nil {
		return nil, err
	}
	return f.Occasional, nil
}

func (h *linkDesktopAddUserSharedFieldHost) loadCollection(r *linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
	f, err := h.loadOccasional(r)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "LoadRecursive OccasionalFields.Controls ldfld")
	}
	return f.Controls, nil
}

func linkDesktopAddUserSharedLoadReadOnly(c *linkDesktopControlCollectionState, value legacy.Text, s linkDesktopAddUserSharedLoadSteps) (legacy.Text, error) {
	if c == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "LoadRecursive SetCollectionReadOnly callvirt")
	}
	if s.SetCollectionReadOnly == nil {
		return nil, linkDesktopStateObjectPending("actual LoadRecursive SetCollectionReadOnly virtual slot")
	}
	return s.SetCollectionReadOnly(c, value)
}

// Control.LoadRecursive06002EB5: Count is captured, Item/restore receivers
// are current, and late failures retain earlier state/event/read-only effects.
func (h *linkDesktopAddUserSharedFieldHost) loadRecursive(r *linkDesktopControlRuntime, s linkDesktopAddUserSharedLoadSteps) error {
	if _, err := h.control(r); err != nil {
		return err
	}
	if r.Life.Loading.Node.Control.State < 5 {
		adapter := r.Life.Loading.Node.Adapter
		var selected *linkDesktopControlTreeAdapter
		if adapter != nil {
			selected = r.Life.Loading.Node.Adapter
		}
		if s.EventArgsEmpty == nil {
			return linkDesktopStateObjectPending("actual EventArgs.Empty static at LoadRecursive")
		}
		args, err := s.EventArgsEmpty()
		if err != nil {
			return err
		}
		if adapter != nil {
			if selected == nil {
				return linkDesktopStateFailure("NullReferenceException", "LoadRecursive adapter OnLoad callvirt")
			}
			if s.AdapterOnLoadVirtual == nil {
				return linkDesktopStateObjectPending("actual ControlAdapter.OnLoad06002EFF virtual slot")
			}
			if err := s.AdapterOnLoadVirtual(selected, args); err != nil {
				return err
			}
		} else {
			if s.OnLoadVirtual == nil {
				return linkDesktopStateObjectPending("actual Control.OnLoad06002EB4 virtual slot")
			}
			if err := s.OnLoadVirtual(r, args); err != nil {
				return err
			}
		}
	}
	f, err := h.loadOccasional(r)
	if err != nil {
		return err
	}
	if f != nil {
		c, err := h.loadCollection(r)
		if err != nil {
			return err
		}
		if c != nil {
			c, err = h.loadCollection(r)
			if err != nil {
				return err
			}
			oldReadOnly, err := linkDesktopAddUserSharedLoadReadOnly(c, legacy.TextFromString("Parent_collections_readonly"), s)
			if err != nil {
				return err
			}
			c, err = h.loadCollection(r)
			if err != nil {
				return err
			}
			if c == nil {
				return linkDesktopStateFailure("NullReferenceException", "LoadRecursive Count callvirt")
			}
			if s.CollectionCountVirtual == nil {
				return linkDesktopStateObjectPending("actual ControlCollection.Count06002F2A virtual slot")
			}
			count, err := s.CollectionCountVirtual(c)
			if err != nil {
				return err
			}
			for i := int32(0); i < count; i++ {
				c, err := h.loadCollection(r)
				if err != nil {
					return err
				}
				if c == nil {
					return linkDesktopStateFailure("NullReferenceException", "LoadRecursive Item callvirt")
				}
				if s.CollectionItemVirtual == nil {
					return linkDesktopStateObjectPending("actual ControlCollection.Item06002F33 virtual slot")
				}
				child, err := s.CollectionItemVirtual(c, i)
				if err != nil {
					return err
				}
				if child == nil {
					return linkDesktopStateFailure("NullReferenceException", "child LoadRecursive callvirt")
				}
				if s.ChildLoadVirtual == nil {
					return linkDesktopStateObjectPending("actual child LoadRecursive06002EB5 callvirt binding")
				}
				if err := s.ChildLoadVirtual(child); err != nil {
					return err
				}
			}
			c, err = h.loadCollection(r)
			if err != nil {
				return err
			}
			if _, err := linkDesktopAddUserSharedLoadReadOnly(c, oldReadOnly, s); err != nil {
				return err
			}
		}
	}
	if r.Life.Loading.Node.Control.State < 5 {
		r.Life.Loading.Node.Control.State = 5
	}
	return nil
}
