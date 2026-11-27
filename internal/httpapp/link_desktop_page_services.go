package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

type linkDesktopPageSetNode struct {
	Key  any
	Next *linkDesktopPageSetNode
}

// ObjectSet owns a lazy HybridDictionary. Its list path stores null values;
// unlike StateBag, null never removes a key. Hashtable cutover stays explicit.
type linkDesktopPageObjectSet struct {
	Allocated     bool
	ListAllocated bool
	Head          *linkDesktopPageSetNode
	Count         int32
	Version       int32
	Equals        func(any, any) (bool, error)
}

func linkDesktopPageSetNull(key any) bool {
	switch key := key.(type) {
	case nil:
		return true
	case legacy.Text:
		return key == nil
	case *linkDesktopControlRuntime:
		return key == nil
	}
	return false
}

func (s *linkDesktopPageObjectSet) equal(a, b any) (bool, error) {
	if s.Equals != nil {
		return s.Equals(a, b)
	}
	if text, ok := a.(legacy.Text); ok {
		other, ok := b.(legacy.Text)
		return ok && slices.Equal(text, other), nil
	}
	return false, linkDesktopStateObjectPending("ObjectSet key Object.Equals")
}

func (s *linkDesktopPageObjectSet) contains(key any) (bool, error) {
	if !s.Allocated {
		return false, nil
	}
	if linkDesktopPageSetNull(key) {
		return false, linkDesktopStateFailure("ArgumentNullException", "HybridDictionary key")
	}
	for node := s.Head; node != nil; node = node.Next {
		equal, err := s.equal(node.Key, key)
		if err != nil || equal {
			return equal, err
		}
	}
	return false, nil
}

func (s *linkDesktopPageObjectSet) add(key any) error {
	s.Allocated = true
	if s.ListAllocated && s.Count >= 8 {
		return linkDesktopStateObjectPending("ObjectSet HybridDictionary.set_Item Hashtable cutover")
	}
	s.ListAllocated = true
	if linkDesktopPageSetNull(key) {
		return linkDesktopStateFailure("ArgumentNullException", "ListDictionary key")
	}
	s.Version++
	var previous *linkDesktopPageSetNode
	for node := s.Head; node != nil; node = node.Next {
		equal, err := s.equal(node.Key, key)
		if err != nil || equal {
			return err
		}
		previous = node
	}
	node := &linkDesktopPageSetNode{Key: key}
	if previous == nil {
		s.Head = node
	} else {
		previous.Next = node
	}
	s.Count++
	return nil
}

func (s *linkDesktopPageObjectSet) remove(key any) error {
	if !s.Allocated {
		return nil
	}
	if linkDesktopPageSetNull(key) {
		return linkDesktopStateFailure("ArgumentNullException", "HybridDictionary key")
	}
	if !s.ListAllocated {
		return nil
	}
	s.Version++
	var previous *linkDesktopPageSetNode
	for node := s.Head; node != nil; node = node.Next {
		equal, err := s.equal(node.Key, key)
		if err != nil {
			return err
		}
		if equal {
			if node == s.Head {
				s.Head = node.Next
			} else {
				previous.Next = node.Next
			}
			s.Count--
			return nil
		}
		previous = node
	}
	return nil
}

type linkDesktopPageServiceAdapter struct{ IdSeparator func() (uint16, error) }

type linkDesktopPageServicesOwner struct {
	Runtime       *linkDesktopControlRuntimeOwner
	Unload        *linkDesktopControlUnloadOwner
	Pages         map[*linkDesktopControlTreeLoading]*linkDesktopPageServices
	Controls      map[*linkDesktopControlRuntime]*linkDesktopPageServiceControl
	ControlEquals func(any, any) (bool, error)
}

type linkDesktopPageServiceControl struct {
	Owner            *linkDesktopPageServicesOwner
	Runtime          *linkDesktopControlRuntime
	Context          func() (any, error)
	Configuration    func(any) (int32, error)
	ResolveAdapter   func() (*linkDesktopControlTreeAdapter, error)
	LoadControlState func(any) error
}

type linkDesktopPageServices struct {
	Control               *linkDesktopPageServiceControl
	DesignChecked         bool
	Design                bool
	HaveIdSeparator       bool
	IdSeparator           uint16
	XhtmlChecked          bool
	XhtmlMode             int32
	Registered            *linkDesktopPageObjectSet
	LoadedIds             *linkDesktopPageObjectSet
	PageAdapter           func() (*linkDesktopPageServiceAdapter, error)
	PersisterControlState func() (any, error)
	DictionaryItem        func(any, legacy.Text) (any, error)
}

func newLinkDesktopPageServicesOwner(runtime *linkDesktopControlRuntimeOwner, unload *linkDesktopControlUnloadOwner) (*linkDesktopPageServicesOwner, error) {
	if runtime == nil || unload == nil || unload.Runtime != runtime {
		return nil, linkDesktopStateObjectPending("Page services/runtime/unload owner mismatch")
	}
	o := &linkDesktopPageServicesOwner{Runtime: runtime, Unload: unload, Pages: make(map[*linkDesktopControlTreeLoading]*linkDesktopPageServices), Controls: make(map[*linkDesktopControlRuntime]*linkDesktopPageServiceControl)}
	if runtime.PageDesignMode == nil {
		runtime.PageDesignMode = func(value any) (bool, error) {
			page, err := o.page(value)
			if err != nil {
				return false, err
			}
			return page.designMode()
		}
	}
	if runtime.PageSeparator == nil {
		runtime.PageSeparator = func(value any) (uint16, error) {
			page, err := o.page(value)
			if err != nil {
				return 0, err
			}
			return page.separator()
		}
	}
	if unload.Requires == nil {
		unload.Requires = func(value any, control *linkDesktopControlRuntime) (bool, error) {
			page, err := o.page(value)
			if err != nil {
				return false, err
			}
			return page.requires(control)
		}
	}
	if unload.Unregister == nil {
		unload.Unregister = func(value any, control *linkDesktopControlRuntime) error {
			page, err := o.page(value)
			if err != nil {
				return err
			}
			return page.unregister(control)
		}
	}
	return o, nil
}

func (o *linkDesktopPageServicesOwner) page(value any) (*linkDesktopPageServices, error) {
	b, ok := value.(*linkDesktopControlTreeLoading)
	if !ok || b == nil || o.Pages[b] == nil {
		return nil, linkDesktopStateObjectPending("Page has no same-owner services")
	}
	return o.Pages[b], nil
}

func (o *linkDesktopPageServicesOwner) bind(r *linkDesktopControlRuntime, isPage bool) (*linkDesktopPageServiceControl, error) {
	if r == nil || r.Owner != o.Runtime || o.Controls[r] != nil {
		return nil, linkDesktopStateObjectPending("Page service Control binding mismatch/duplicate")
	}
	if isPage && r.Life.PageField != nil && r.Life.PageField != r.Life.Loading {
		return nil, linkDesktopStateObjectPending("Page already belongs to another Page field")
	}
	c := &linkDesktopPageServiceControl{Owner: o, Runtime: r}
	o.Controls[r] = c
	if isPage {
		o.Pages[r.Life.Loading] = &linkDesktopPageServices{Control: c}
		r.Life.PageField = r.Life.Loading
	}
	if r.Life.Loading.LegacyRendering == nil {
		r.Life.Loading.LegacyRendering = c.legacyRendering
	}
	if r.SeparatorGetter == nil {
		r.SeparatorGetter = c.separator
	}
	if r.Life.RegisterControlState == nil {
		r.Life.RegisterControlState = func(value any, child *linkDesktopControlLifecycle) error {
			page, err := o.page(value)
			if err != nil {
				return err
			}
			runtime, err := o.Runtime.binding(child.Loading)
			if err != nil {
				return err
			}
			return page.register(runtime)
		}
	}
	return c, nil
}

func (p *linkDesktopPageServices) designMode() (bool, error) {
	if !p.DesignChecked {
		site, err := p.Control.Runtime.site()
		if err != nil {
			return false, err
		}
		value := false
		if site != nil {
			site, err = p.Control.Runtime.site()
			if err != nil {
				return false, err
			}
			if site == nil {
				return false, linkDesktopStateFailure("NullReferenceException", "Page ISite.DesignMode")
			}
			if site.DesignMode == nil {
				return false, linkDesktopStateObjectPending("Page ISite.DesignMode")
			}
			value, err = site.DesignMode()
			if err != nil {
				return false, err
			}
		}
		p.Design = value
		p.DesignChecked = true
	}
	return p.Design, nil
}

func (c *linkDesktopPageServiceControl) configurationMode() (int32, error) {
	if c.Context == nil || c.Configuration == nil {
		return 0, linkDesktopStateObjectPending("Control.Context/RuntimeConfig.XhtmlConformance.Mode")
	}
	context, err := c.Context()
	if err != nil {
		return 0, err
	}
	return c.Configuration(context)
}

func (p *linkDesktopPageServices) xhtmlMode() (int32, error) {
	if !p.XhtmlChecked {
		design, err := p.Control.Runtime.designMode()
		if err != nil {
			return 0, err
		}
		value := int32(0)
		if !design {
			value, err = p.Control.configurationMode()
			if err != nil {
				return 0, err
			}
		}
		p.XhtmlMode = value
		p.XhtmlChecked = true
	}
	return p.XhtmlMode, nil
}

func (c *linkDesktopPageServiceControl) legacyRendering() (bool, error) {
	r := c.Runtime
	value, err := r.Life.page()
	if err != nil {
		return false, err
	}
	if value != nil {
		page, err := c.Owner.page(value)
		if err != nil {
			return false, err
		}
		mode, err := page.xhtmlMode()
		return mode == 1, err
	}
	design, err := r.designMode()
	if err != nil {
		return false, err
	}
	if design {
		return false, nil
	}
	adapter, err := c.adapter()
	if err != nil {
		return false, err
	}
	if adapter != nil {
		return false, nil
	}
	mode, err := c.configurationMode()
	return mode == 1, err
}

func (c *linkDesktopPageServiceControl) adapter() (*linkDesktopControlTreeAdapter, error) {
	node := c.Runtime.Life.Loading.Node
	if node.Control.Flags&32768 == 0 {
		if c.ResolveAdapter == nil {
			return nil, linkDesktopStateObjectPending("Control.ResolveAdapter virtual return")
		}
		adapter, err := c.ResolveAdapter()
		if err != nil {
			return nil, err
		}
		node.Adapter = adapter
		node.Control.Flags |= 32768
	}
	return node.Adapter, nil
}

func (c *linkDesktopPageServiceControl) separator() (uint16, error) {
	value, err := c.Runtime.Life.page()
	if err != nil {
		return 0, err
	}
	if value == nil {
		old, err := c.legacyRendering()
		if err != nil {
			return 0, err
		}
		if old {
			return ':', nil
		}
		return '$', nil
	}
	value, err = c.Runtime.Life.page()
	if err != nil {
		return 0, err
	}
	if value == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "Page.IdSeparator")
	}
	page, err := c.Owner.page(value)
	if err != nil {
		return 0, err
	}
	return page.separator()
}

func (p *linkDesktopPageServices) separator() (uint16, error) {
	if !p.HaveIdSeparator {
		var value uint16
		if p.Control.Runtime.Life.Loading.Node.Adapter != nil {
			if p.PageAdapter == nil {
				return 0, linkDesktopStateObjectPending("Page.PageAdapter cast/resolution")
			}
			adapter, err := p.PageAdapter()
			if err != nil {
				return 0, err
			}
			if adapter == nil {
				return 0, linkDesktopStateFailure("NullReferenceException", "PageAdapter.IdSeparator")
			}
			if adapter.IdSeparator == nil {
				return 0, linkDesktopStateObjectPending("PageAdapter.IdSeparator")
			}
			value, err = adapter.IdSeparator()
			if err != nil {
				return 0, err
			}
		} else {
			old, err := p.Control.legacyRendering()
			if err != nil {
				return 0, err
			}
			value = '$'
			if old {
				value = ':'
			}
		}
		p.IdSeparator = value
		p.HaveIdSeparator = true
	}
	return p.IdSeparator, nil
}

func (p *linkDesktopPageServices) requires(control *linkDesktopControlRuntime) (bool, error) {
	if p.Registered == nil {
		return false, nil
	}
	return p.Registered.contains(control)
}

func (p *linkDesktopPageServices) unregister(control *linkDesktopControlRuntime) error {
	if control == nil {
		return linkDesktopStateFailure("ArgumentException", "Page.UnregisterRequiresControlState control null")
	}
	if p.Registered == nil {
		return nil
	}
	return p.Registered.remove(control)
}

func (p *linkDesktopPageServices) loadedIds() *linkDesktopPageObjectSet {
	if p.LoadedIds == nil {
		p.LoadedIds = &linkDesktopPageObjectSet{}
	}
	return p.LoadedIds
}

func (p *linkDesktopPageServices) register(control *linkDesktopControlRuntime) error {
	if control == nil {
		return linkDesktopStateFailure("ArgumentException", "Page.RegisterRequiresControlState control null")
	}
	if control.Life.Loading.Node.Control.State == 6 {
		return linkDesktopStateFailure("InvalidOperationException", "RegisterRequiresControlState too late")
	}
	if p.Registered == nil {
		p.Registered = &linkDesktopPageObjectSet{Equals: p.Control.Owner.ControlEquals}
	}
	contains, err := p.Registered.contains(control)
	if err != nil || contains {
		return err
	}
	if err := p.Registered.add(control); err != nil {
		return err
	}
	if p.PersisterControlState == nil {
		return linkDesktopStateObjectPending("Page.PageStatePersister.ControlState")
	}
	state, err := p.PersisterControlState()
	if err != nil || state == nil {
		return err
	}
	dictionary, ok := state.(*linkDesktopStateDictionary)
	if !ok {
		return linkDesktopStateFailure("InvalidCastException", "PageStatePersister.ControlState IDictionary")
	}
	if dictionary == nil {
		return nil
	}
	unique, err := control.uniqueIDValue()
	if err != nil {
		return err
	}
	contains, err = p.loadedIds().contains(unique)
	if err != nil || contains {
		return err
	}
	item := p.DictionaryItem
	if item == nil {
		item = linkDesktopPageDictionaryItem
	}
	value, err := item(state, unique)
	if err != nil {
		return err
	}
	c := p.Control.Owner.Controls[control]
	if c == nil || c.LoadControlState == nil {
		return linkDesktopStateObjectPending("Control.LoadControlStateInternal same-owner binding")
	}
	if err := c.LoadControlState(value); err != nil {
		return err
	}
	return p.loadedIds().add(unique)
}

func linkDesktopPageDictionaryItem(state any, key legacy.Text) (any, error) {
	if key == nil {
		return nil, linkDesktopStateFailure("ArgumentNullException", "IDictionary key")
	}
	dictionary := state.(*linkDesktopStateDictionary)
	if dictionary == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "IDictionary receiver")
	}
	for _, entry := range dictionary.Entries {
		text, ok := entry.Key.(legacy.Text)
		if !ok {
			return nil, linkDesktopStateObjectPending("ControlState IDictionary non-String key equality")
		}
		if slices.Equal(text, key) {
			return entry.Value, nil
		}
	}
	return nil, nil
}
