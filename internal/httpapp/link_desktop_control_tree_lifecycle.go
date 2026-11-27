package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

// Scheduling uses the existing load/save controls. CLR virtual getters and
// derived events remain explicit providers, never invented page defaults.
type linkDesktopControlLifecycleOwner struct {
	TreeOwner *linkDesktopControlTreeOwner
	Nodes     map[*linkDesktopControlTreeLoading]*linkDesktopControlLifecycle
	ReadOnly  map[*linkDesktopControlTreeCollection]legacy.Text
}

type linkDesktopControlRequiredState struct{ Required bool }

type linkDesktopControlLifecycle struct {
	Owner                *linkDesktopControlLifecycleOwner
	Loading              *linkDesktopControlTreeLoading
	PageField            any
	GetPage              func() (any, error)
	OwnerControl         func() (any, error)
	RemoveFromParent     func(*linkDesktopControlTreeLoading) error
	ClearUniqueID        func() error
	RareFields           func() (*linkDesktopControlRequiredState, error)
	RegisterControlState func(any, *linkDesktopControlLifecycle) error
	DesignMode           func() (bool, error)
	ContainsTheme        func(any) (bool, error)
	EnableTheming        func() (bool, error)
	ApplySkin            func(any) error
	OnInit               func() error
	AdapterOnInit        func() error
	Track                func() error
	OnLoad               func() error
	AdapterOnLoad        func() error
	PreRender            func() error
}

func (o *linkDesktopControlLifecycleOwner) bind(b *linkDesktopControlTreeLoading) (*linkDesktopControlLifecycle, error) {
	if o == nil || b == nil || b.Node == nil || b.Node.Control == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control lifecycle binding")
	}
	if o.TreeOwner != b.Owner {
		return nil, linkDesktopStateObjectPending("lifecycle/load/save owners differ")
	}
	if o.Nodes == nil {
		o.Nodes = make(map[*linkDesktopControlTreeLoading]*linkDesktopControlLifecycle)
	}
	if o.Nodes[b] != nil {
		return nil, linkDesktopStateObjectPending("Control already has a lifecycle owner")
	}
	l := &linkDesktopControlLifecycle{Owner: o, Loading: b, GetPage: b.Page}
	o.Nodes[b] = l
	b.Page = l.page
	return l, nil
}

func (l *linkDesktopControlLifecycle) page() (any, error) {
	if l.GetPage == nil {
		return nil, linkDesktopStateObjectPending("Control.get_Page runtime owner")
	}
	return l.GetPage()
}

func (o *linkDesktopControlLifecycleOwner) child(node *linkDesktopControlTree) (*linkDesktopControlLifecycle, error) {
	b, err := o.TreeOwner.binding(node)
	if err != nil {
		return nil, err
	}
	if o.Nodes[b] == nil {
		return nil, linkDesktopStateObjectPending("child Control has no same lifecycle owner")
	}
	return o.Nodes[b], nil
}

func (o *linkDesktopControlLifecycleOwner) setReadOnly(c *linkDesktopControlTreeCollection, message legacy.Text) (legacy.Text, error) {
	if c == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ControlCollection.SetCollectionReadOnly")
	}
	if o.ReadOnly == nil {
		o.ReadOnly = make(map[*linkDesktopControlTreeCollection]legacy.Text)
	}
	previous := slices.Clone(o.ReadOnly[c])
	o.ReadOnly[c] = slices.Clone(message)
	return previous, nil
}

func (l *linkDesktopControlLifecycle) updateNaming(naming *linkDesktopControlTreeLoading) error {
	b := l.Loading
	if b.Naming != nil && b.Naming != naming {
		if l.ClearUniqueID == nil {
			return linkDesktopStateObjectPending("Control.ClearCachedUniqueIDRecursive")
		}
		if err := l.ClearUniqueID(); err != nil {
			return err
		}
	}
	b.Naming = naming
	return nil
}

func linkDesktopControlLifecycleCall(call func() error, operation string) error {
	if call == nil {
		return linkDesktopStateObjectPending(operation)
	}
	return call()
}

func (l *linkDesktopControlLifecycle) applyInitTheme() error {
	page, err := l.page()
	if err != nil || page == nil {
		return err
	}
	if l.DesignMode == nil {
		return linkDesktopStateObjectPending("Control.DesignMode")
	}
	design, err := l.DesignMode()
	if err != nil || design {
		return err
	}
	page, err = l.page()
	if err != nil {
		return err
	}
	if page == nil {
		return linkDesktopStateFailure("NullReferenceException", "Page.ContainsTheme")
	}
	if l.ContainsTheme == nil {
		return linkDesktopStateObjectPending("Page.ContainsTheme")
	}
	theme, err := l.ContainsTheme(page)
	if err != nil || !theme {
		return err
	}
	if l.EnableTheming == nil {
		return linkDesktopStateObjectPending("Control.EnableTheming")
	}
	enabled, err := l.EnableTheming()
	if err != nil || !enabled {
		return err
	}
	page, err = l.page()
	if err != nil {
		return err
	}
	if l.ApplySkin == nil {
		return linkDesktopStateObjectPending("Control.ApplySkin")
	}
	return l.ApplySkin(page)
}

func (l *linkDesktopControlLifecycle) initRecursive(naming *linkDesktopControlTreeLoading) error {
	if l == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control.InitRecursive")
	}
	b := l.Loading
	if err := linkDesktopControlLifecycleCall(b.ResolveAdapter, "Control.ResolveAdapter"); err != nil {
		return err
	}
	if b.Occasional && b.Node.Children != nil {
		if b.Node.Control.Flags&128 != 0 {
			naming = b
		}
		previous, err := l.Owner.setReadOnly(b.Node.Children, legacy.TextFromString("Parent_collections_readonly"))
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
			child, err := l.Owner.child(node)
			if err != nil {
				return err
			}
			if err := child.updateNaming(naming); err != nil {
				return err
			}
			if child.Loading.RawID == nil && naming != nil && child.Loading.Node.Control.Flags&64 == 0 {
				if err := child.Loading.generateID(); err != nil {
					return err
				}
			}
			page, err := l.page()
			if err != nil {
				return err
			}
			child.PageField = page
			if err := child.initRecursive(naming); err != nil {
				return err
			}
		}
		// Native has no finally here: failed children leave the collection locked.
		if _, err := l.Owner.setReadOnly(b.Node.Children, previous); err != nil {
			return err
		}
	}
	if b.Node.Control.State < 3 {
		b.Node.Control.State = 2
		if err := l.applyInitTheme(); err != nil {
			return err
		}
		call, operation := l.OnInit, "Control.OnInit"
		if b.Node.Adapter != nil {
			call, operation = l.AdapterOnInit, "ControlAdapter.OnInit"
		}
		if err := linkDesktopControlLifecycleCall(call, operation); err != nil {
			return err
		}
		b.Node.Control.State = 3
	}
	return linkDesktopControlLifecycleCall(l.Track, "Control.TrackViewState")
}

func (l *linkDesktopControlLifecycle) loadRecursive() error {
	if l == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control.LoadRecursive")
	}
	b := l.Loading
	if b.Node.Control.State < 5 {
		call, operation := l.OnLoad, "Control.OnLoad"
		if b.Node.Adapter != nil {
			call, operation = l.AdapterOnLoad, "ControlAdapter.OnLoad"
		}
		if err := linkDesktopControlLifecycleCall(call, operation); err != nil {
			return err
		}
	}
	if b.Occasional && b.Node.Children != nil {
		previous, err := l.Owner.setReadOnly(b.Node.Children, legacy.TextFromString("Parent_collections_readonly"))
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
			child, err := l.Owner.child(node)
			if err != nil {
				return err
			}
			if err := child.loadRecursive(); err != nil {
				return err
			}
		}
		if _, err := l.Owner.setReadOnly(b.Node.Children, previous); err != nil {
			return err
		}
	}
	if b.Node.Control.State < 5 {
		b.Node.Control.State = 5
	}
	return nil
}

// Called after ControlCollection has inserted the child and committed size and
// version. Neither that mutation nor earlier lifecycle effects are rolled back.
func (l *linkDesktopControlLifecycle) addedControl(child *linkDesktopControlLifecycle, index int32) error {
	if l == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control.AddedControl")
	}
	if child == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control.get_OwnerControl")
	}
	if child.OwnerControl == nil {
		return linkDesktopStateObjectPending("Control.get_OwnerControl")
	}
	owner, err := child.OwnerControl()
	if err != nil {
		return err
	}
	if owner != nil {
		return linkDesktopStateFailure("InvalidOperationException", "Substitution_NotAllowed")
	}
	b, cb := l.Loading, child.Loading
	if cb.Parent != nil {
		if child.RemoveFromParent == nil {
			return linkDesktopStateObjectPending("old parent.Controls.Remove")
		}
		if err := child.RemoveFromParent(cb.Parent); err != nil {
			return err
		}
	}
	cb.Parent = b
	page, err := l.page()
	if err != nil {
		return err
	}
	child.PageField = page
	cb.Node.Control.Flags &^= 131072
	naming := b.Naming
	if b.Node.Control.Flags&128 != 0 {
		naming = b
	}
	if naming != nil {
		if err := child.updateNaming(naming); err != nil {
			return err
		}
		if cb.RawID == nil && cb.Node.Control.Flags&64 == 0 {
			if err := cb.generateID(); err != nil {
				return err
			}
		} else if cb.RawID != nil || cb.Occasional && cb.Node.Children != nil {
			if naming.Occasional {
				naming.Named = nil
			}
		}
	}
	if b.Node.Control.State < 2 {
		return nil
	}
	if err := child.initRecursive(naming); err != nil {
		return err
	}
	if cb.Node.Control.State >= 3 {
		if child.RareFields == nil {
			return linkDesktopStateObjectPending("Control.RareFields")
		}
		rare, err := child.RareFields()
		if err != nil {
			return err
		}
		if rare != nil {
			rare, err = child.RareFields()
			if err != nil {
				return err
			}
			if rare == nil {
				return linkDesktopStateFailure("NullReferenceException", "ControlRareFields.RequiredControlState")
			}
			if rare.Required {
				page, err := l.page()
				if err != nil {
					return err
				}
				if page == nil {
					return linkDesktopStateFailure("NullReferenceException", "Page.RegisterRequiresControlState")
				}
				if l.RegisterControlState == nil {
					return linkDesktopStateObjectPending("Page.RegisterRequiresControlState")
				}
				if err := l.RegisterControlState(page, child); err != nil {
					return err
				}
			}
		}
	}
	if b.Node.Control.State < 4 {
		return nil
	}
	if err := b.loadAddedChildViewState(cb, index); err != nil {
		return err
	}
	if b.Node.Control.State >= 5 {
		if err := child.loadRecursive(); err != nil {
			return err
		}
		if b.Node.Control.State >= 6 {
			return linkDesktopControlLifecycleCall(child.PreRender, "Control.PreRenderRecursiveInternal")
		}
	}
	return nil
}
