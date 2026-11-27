package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

type linkDesktopControlRuntimeSite struct {
	DesignMode func() (bool, error)
}

type linkDesktopControlRuntimeRare struct {
	Required     linkDesktopControlRequiredState
	OwnerControl *linkDesktopControlTreeLoading
	Site         *linkDesktopControlRuntimeSite
}

type linkDesktopControlRuntimeOwner struct {
	Lifecycle       *linkDesktopControlLifecycleOwner
	Nodes           map[*linkDesktopControlTreeLoading]*linkDesktopControlRuntime
	PageDesignMode  func(any) (bool, error)
	PageSeparator   func(any) (uint16, error)
	ConfigSeparator func() (uint16, error)
}

// These fields belong to the SAME Control as lifecycle/load/save. Virtual
// overrides and Page/config services are explicit, not compatibility defaults.
type linkDesktopControlRuntime struct {
	Owner                   *linkDesktopControlRuntimeOwner
	Life                    *linkDesktopControlLifecycle
	Rare                    *linkDesktopControlRuntimeRare
	CachedUniqueID          legacy.Text
	UniqueIDPrefix          legacy.Text
	TemplateControl         any
	TemplateSourceDirectory any
	IsTemplateControl       bool
	UniqueIDGetter          func() (legacy.Text, error)
	PrefixGetter            func() (legacy.Text, error)
	SeparatorGetter         func() (uint16, error)
	SiteGetter              func() (*linkDesktopControlRuntimeSite, error)
	VisibleGetter           func() (bool, error)
	EnsureChildren          func() error
	OnPreRender             func() error
	AdapterOnPreRender      func() error
	Unload                  func(bool) error
}

func (o *linkDesktopControlRuntimeOwner) bind(l *linkDesktopControlLifecycle) (*linkDesktopControlRuntime, error) {
	if o == nil || l == nil || l.Loading == nil || l.Owner != o.Lifecycle {
		return nil, linkDesktopStateObjectPending("Control runtime/lifecycle owner mismatch")
	}
	if o.Nodes == nil {
		o.Nodes = make(map[*linkDesktopControlTreeLoading]*linkDesktopControlRuntime)
	}
	if o.Nodes[l.Loading] != nil {
		return nil, linkDesktopStateObjectPending("Control already has a runtime owner")
	}
	r := &linkDesktopControlRuntime{Owner: o, Life: l}
	o.Nodes[l.Loading] = r
	if l.GetPage == nil {
		l.GetPage = r.page
	}
	if l.OwnerControl == nil {
		l.OwnerControl = func() (any, error) {
			control := r.ownerControl()
			if control == nil {
				return nil, nil
			}
			return control, nil
		}
	}
	if l.RareFields == nil {
		l.RareFields = func() (*linkDesktopControlRequiredState, error) {
			rare := r.rareFields()
			if rare == nil {
				return nil, nil
			}
			return &rare.Required, nil
		}
	}
	if l.DesignMode == nil {
		l.DesignMode = r.designMode
	}
	if l.ClearUniqueID == nil {
		l.ClearUniqueID = r.clearUniqueIDs
	}
	if l.PreRender == nil {
		l.PreRender = r.preRender
	}
	return r, nil
}

func (o *linkDesktopControlRuntimeOwner) binding(b *linkDesktopControlTreeLoading) (*linkDesktopControlRuntime, error) {
	if b == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control runtime receiver")
	}
	if o == nil || o.Nodes[b] == nil {
		return nil, linkDesktopStateObjectPending("Control has no same runtime owner")
	}
	return o.Nodes[b], nil
}

func (o *linkDesktopControlRuntimeOwner) child(node *linkDesktopControlTree) (*linkDesktopControlRuntime, error) {
	b, err := o.Lifecycle.TreeOwner.binding(node)
	if err != nil {
		return nil, err
	}
	return o.binding(b)
}

func (r *linkDesktopControlRuntime) page() (any, error) {
	if r.Life.PageField != nil {
		return r.Life.PageField, nil
	}
	b := r.Life.Loading
	parent, err := b.parent()
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return r.Life.PageField, nil
	}
	parent, err = b.parent()
	if err != nil {
		return nil, err
	}
	p, err := r.Owner.binding(parent)
	if err != nil {
		return nil, err
	}
	page, err := p.Life.page()
	if err != nil {
		return nil, err
	}
	r.Life.PageField = page
	return r.Life.PageField, nil
}

func (r *linkDesktopControlRuntime) rareFields() *linkDesktopControlRuntimeRare {
	if !r.Life.Loading.Occasional {
		return nil
	}
	return r.Rare
}

func (r *linkDesktopControlRuntime) ownerControl() *linkDesktopControlTreeLoading {
	if r.rareFields() == nil {
		return nil
	}
	return r.rareFields().OwnerControl
}

func (r *linkDesktopControlRuntime) siteValue() (*linkDesktopControlRuntimeSite, error) {
	if r.SiteGetter != nil {
		return r.SiteGetter()
	}
	return r.site()
}

func (r *linkDesktopControlRuntime) site() (*linkDesktopControlRuntimeSite, error) {
	if r.ownerControl() != nil {
		owner, err := r.Owner.binding(r.ownerControl())
		if err != nil {
			return nil, err
		}
		return owner.siteValue()
	}
	if r.rareFields() == nil {
		return nil, nil
	}
	return r.rareFields().Site, nil
}

func (r *linkDesktopControlRuntime) designMode() (bool, error) {
	c := r.Life.Loading.Node.Control
	if c.Flags&131072 != 0 {
		return c.Flags&65536 != 0, nil
	}
	page, err := r.Life.page()
	if err != nil {
		return false, err
	}
	set := func(value bool) {
		if value {
			c.Flags |= 65536
		} else {
			c.Flags &^= 65536
		}
	}
	if page != nil {
		if r.Owner.PageDesignMode == nil {
			return false, linkDesktopStateObjectPending("Page.GetDesignModeInternal")
		}
		value, err := r.Owner.PageDesignMode(page)
		if err != nil {
			return false, err
		}
		set(value)
	} else {
		site, err := r.site()
		if err != nil {
			return false, err
		}
		if site != nil {
			site, err = r.site()
			if err != nil {
				return false, err
			}
			if site == nil {
				return false, linkDesktopStateFailure("NullReferenceException", "ISite.DesignMode")
			}
			if site.DesignMode == nil {
				return false, linkDesktopStateObjectPending("ISite.DesignMode")
			}
			value, err := site.DesignMode()
			if err != nil {
				return false, err
			}
			set(value)
		} else {
			parent, err := r.Life.Loading.parent()
			if err != nil {
				return false, err
			}
			if parent != nil {
				parent, err = r.Life.Loading.parent()
				if err != nil {
					return false, err
				}
				p, err := r.Owner.binding(parent)
				if err != nil {
					return false, err
				}
				value, err := p.designMode()
				if err != nil {
					return false, err
				}
				// Native parent-false/no-parent paths do not clear an old bit.
				if value {
					c.Flags |= 65536
				}
			}
		}
	}
	c.Flags |= 131072
	return c.Flags&65536 != 0, nil
}

func (r *linkDesktopControlRuntime) clearUniqueIDs() error {
	r.CachedUniqueID = nil
	b := r.Life.Loading
	if !b.Occasional {
		return nil
	}
	r.UniqueIDPrefix = nil
	if b.Node.Children == nil {
		return nil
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
		if err := child.clearUniqueIDs(); err != nil {
			return err
		}
	}
	return nil
}

func (r *linkDesktopControlRuntime) setID(id legacy.Text) error {
	if id != nil && len(id) == 0 {
		id = nil
	}
	b := r.Life.Loading
	old := b.RawID
	b.RawID = slices.Clone(id)
	if err := r.clearUniqueIDs(); err != nil {
		return err
	}
	b.Node.Control.Flags |= 1
	b.Node.Control.Flags &^= 2097152
	if b.Naming != nil && old != nil && b.Naming.Occasional {
		b.Naming.Named = nil
	}
	return nil
}

func (r *linkDesktopControlRuntime) uniqueIDValue() (legacy.Text, error) {
	if r.UniqueIDGetter != nil {
		return r.UniqueIDGetter()
	}
	return r.uniqueID()
}

func (r *linkDesktopControlRuntime) uniqueID() (legacy.Text, error) {
	if r.CachedUniqueID != nil {
		return slices.Clone(r.CachedUniqueID), nil
	}
	b := r.Life.Loading
	naming, err := b.namingContainer()
	if err != nil {
		return nil, err
	}
	if naming == nil {
		return slices.Clone(b.RawID), nil
	}
	if b.RawID == nil {
		if err := b.generateID(); err != nil {
			return nil, err
		}
	}
	page, err := r.Life.page()
	if err != nil {
		return nil, err
	}
	if page == naming {
		r.CachedUniqueID = slices.Clone(b.RawID)
	} else {
		n, err := r.Owner.binding(naming)
		if err != nil {
			return nil, err
		}
		prefix, err := n.prefixValue()
		if err != nil {
			return nil, err
		}
		if prefix == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "String.Length UniqueID prefix")
		}
		if len(prefix) == 0 {
			return slices.Clone(b.RawID), nil
		}
		r.CachedUniqueID = append(slices.Clone(prefix), b.RawID...)
	}
	return slices.Clone(r.CachedUniqueID), nil
}

func (r *linkDesktopControlRuntime) prefixValue() (legacy.Text, error) {
	if r.PrefixGetter != nil {
		return r.PrefixGetter()
	}
	return r.uniquePrefix()
}

func (r *linkDesktopControlRuntime) uniquePrefix() (legacy.Text, error) {
	r.Life.Loading.Occasional = true
	if r.UniqueIDPrefix != nil {
		return slices.Clone(r.UniqueIDPrefix), nil
	}
	unique, err := r.uniqueIDValue()
	if err != nil {
		return nil, err
	}
	if len(unique) == 0 {
		r.UniqueIDPrefix = legacy.Text{}
	} else {
		separator, err := r.separatorValue()
		if err != nil {
			return nil, err
		}
		r.UniqueIDPrefix = append(slices.Clone(unique), separator)
	}
	return slices.Clone(r.UniqueIDPrefix), nil
}

func (r *linkDesktopControlRuntime) separatorValue() (uint16, error) {
	if r.SeparatorGetter != nil {
		return r.SeparatorGetter()
	}
	page, err := r.Life.page()
	if err != nil {
		return 0, err
	}
	if page == nil {
		if r.Owner.ConfigSeparator == nil {
			return 0, linkDesktopStateObjectPending("Control.IdSeparatorFromConfig")
		}
		return r.Owner.ConfigSeparator()
	}
	page, err = r.Life.page()
	if err != nil {
		return 0, err
	}
	if page == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "Page.IdSeparator")
	}
	if r.Owner.PageSeparator == nil {
		return 0, linkDesktopStateObjectPending("Page.IdSeparator")
	}
	return r.Owner.PageSeparator(page)
}

func (r *linkDesktopControlRuntime) clientID() (legacy.Text, error) {
	if err := r.Life.Loading.ensureID(); err != nil {
		return nil, err
	}
	unique, err := r.uniqueIDValue()
	if err != nil || unique == nil {
		return unique, err
	}
	separator, err := r.separatorValue()
	if err != nil {
		return nil, err
	}
	if !slices.Contains(unique, separator) {
		return unique, nil
	}
	separator, err = r.separatorValue()
	if err != nil {
		return nil, err
	}
	result := slices.Clone(unique)
	for i, unit := range result {
		if unit == separator {
			result[i] = '_'
		}
	}
	return result, nil
}

func (r *linkDesktopControlRuntime) visibleValue() (bool, error) {
	if r.VisibleGetter != nil {
		return r.VisibleGetter()
	}
	return r.visible()
}

func (r *linkDesktopControlRuntime) visible() (bool, error) {
	b := r.Life.Loading
	if b.Node.Control.Flags&16 != 0 {
		return false, nil
	}
	if b.Parent == nil {
		return true, nil
	}
	design, err := r.designMode()
	if err != nil || design {
		return design, err
	}
	parent, err := r.Owner.binding(b.Parent)
	if err != nil {
		return false, err
	}
	return parent.visibleValue()
}

func (r *linkDesktopControlRuntime) preRender() error {
	visible, err := r.visibleValue()
	if err != nil {
		return err
	}
	b := r.Life.Loading
	if !visible {
		b.Node.Control.Flags |= 16
		b.Node.Control.State = 6
		return nil
	}
	b.Node.Control.Flags &^= 16
	ensure := r.EnsureChildren
	if ensure == nil {
		ensure = b.ensureChildren
	}
	if err := ensure(); err != nil {
		return err
	}
	call, operation := r.OnPreRender, "Control.OnPreRender"
	if b.Node.Adapter != nil {
		call, operation = r.AdapterOnPreRender, "ControlAdapter.OnPreRender"
	}
	if err := linkDesktopControlLifecycleCall(call, operation); err != nil {
		return err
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
			if err := child.preRender(); err != nil {
				return err
			}
		}
		if _, err := r.Owner.Lifecycle.setReadOnly(b.Node.Children, previous); err != nil {
			return err
		}
	}
	b.Node.Control.State = 6
	return nil
}

// ControlCollection.RemoveAt commits its own size/version first. This method
// preserves the native RemovedControl phase and does not mutate the collection.
func (r *linkDesktopControlRuntime) removedControl(child *linkDesktopControlRuntime) error {
	if child == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control.OwnerControl")
	}
	if child.ownerControl() != nil {
		return linkDesktopStateFailure("InvalidOperationException", "Substitution_NotAllowed")
	}
	b, cb := r.Life.Loading, child.Life.Loading
	if b.Naming != nil && cb.RawID != nil && b.Naming.Occasional {
		b.Naming.Named = nil
	}
	if child.Unload == nil {
		return linkDesktopStateObjectPending("Control.UnloadRecursive")
	}
	if err := child.Unload(false); err != nil {
		return err
	}
	cb.Parent = nil
	child.Life.PageField = nil
	cb.Naming = nil
	if !child.IsTemplateControl {
		child.TemplateSourceDirectory = nil
	}
	child.TemplateControl = nil
	cb.Node.Control.Flags &^= 2048
	return child.clearUniqueIDs()
}
