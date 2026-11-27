package httpapp

import "kelin-go/internal/legacy"

type linkDesktopControlUnloadOwner struct {
	Runtime    *linkDesktopControlRuntimeOwner
	Nodes      map[*linkDesktopControlTreeLoading]*linkDesktopControlUnload
	Requires   func(any, *linkDesktopControlRuntime) (bool, error)
	Unregister func(any, *linkDesktopControlRuntime) error
}

type linkDesktopControlUnload struct {
	Owner           *linkDesktopControlUnloadOwner
	Runtime         *linkDesktopControlRuntime
	OnUnload        func() error
	AdapterOnUnload func() error
	Dispose         func() error
	Reloadable      func() (bool, error)
}

func (o *linkDesktopControlUnloadOwner) bind(r *linkDesktopControlRuntime) (*linkDesktopControlUnload, error) {
	if o == nil || r == nil || r.Owner != o.Runtime {
		return nil, linkDesktopStateObjectPending("Control unload/runtime owner mismatch")
	}
	if o.Nodes == nil {
		o.Nodes = make(map[*linkDesktopControlTreeLoading]*linkDesktopControlUnload)
	}
	if o.Nodes[r.Life.Loading] != nil {
		return nil, linkDesktopStateObjectPending("Control already has an unload owner")
	}
	u := &linkDesktopControlUnload{Owner: o, Runtime: r}
	o.Nodes[r.Life.Loading] = u
	if r.Unload == nil {
		r.Unload = u.unload
	}
	return u, nil
}

func (r *linkDesktopControlRuntime) ensureRareFields() *linkDesktopControlRuntimeRare {
	r.Life.Loading.Occasional = true
	if r.Rare == nil {
		r.Rare = &linkDesktopControlRuntimeRare{}
	}
	return r.Rare
}

func (u *linkDesktopControlUnload) unload(dispose bool) error {
	r, b := u.Runtime, u.Runtime.Life.Loading
	page, err := r.Life.page()
	if err != nil {
		return err
	}
	if page != nil {
		if u.Owner.Requires == nil {
			return linkDesktopStateObjectPending("Page.RequiresControlState")
		}
		requires, err := u.Owner.Requires(page, r)
		if err != nil {
			return err
		}
		if requires {
			if u.Owner.Unregister == nil {
				return linkDesktopStateObjectPending("Page.UnregisterRequiresControlState")
			}
			if err := u.Owner.Unregister(page, r); err != nil {
				return err
			}
			r.ensureRareFields().Required.Required = true
		}
	}
	if b.Node.Control.Flags&2097152 != 0 {
		b.RawID = nil
		b.Node.Control.Flags &^= 2097152
	}
	if b.Occasional && b.Node.Children != nil {
		previous, err := r.Owner.Lifecycle.setReadOnly(b.Node.Children, legacy.TextFromString("Parent_collections_readonly"))
		if err != nil {
			return err
		}
		count, err := linkDesktopControlCollectionCount(b.Node.Children)
		if err != nil {
			return err
		}
		for i := int32(0); i < count; i++ {
			node, err := b.Node.Children.at(i)
			if err != nil {
				return err
			}
			child, err := r.Owner.child(node)
			if err != nil {
				return err
			}
			if child.Unload == nil {
				return linkDesktopStateObjectPending("child Control.UnloadRecursive")
			}
			if err := child.Unload(dispose); err != nil {
				return err
			}
		}
		if _, err := r.Owner.Lifecycle.setReadOnly(b.Node.Children, previous); err != nil {
			return err
		}
	}
	call, operation := u.OnUnload, "Control.OnUnload"
	if b.Node.Adapter != nil {
		call, operation = u.AdapterOnUnload, "ControlAdapter.OnUnload"
	}
	if err := linkDesktopControlLifecycleCall(call, operation); err != nil {
		return err
	}
	if dispose {
		if err := linkDesktopControlLifecycleCall(u.Dispose, "Control.Dispose"); err != nil {
			return err
		}
	}
	if u.Reloadable == nil {
		return linkDesktopStateObjectPending("Control.IsReloadable runtime type")
	}
	reloadable, err := u.Reloadable()
	if err != nil {
		return err
	}
	if !reloadable {
		b.Node.Control.State = 0
	}
	return nil
}
