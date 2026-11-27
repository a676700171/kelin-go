package httpapp

import (
	"reflect"
	"slices"

	"kelin-go/internal/legacy"
)

type linkDesktopControlStateKeyEnumerator struct {
	MoveNext func() (bool, error)
	Current  func() (any, error)
	Dispose  func() error
}

type linkDesktopControlStateListKeys struct {
	List    *linkDesktopPageObjectSet
	Version int32
	Start   bool
	Current *linkDesktopPageSetNode
}

func newLinkDesktopControlStateListKeys(list *linkDesktopPageObjectSet) *linkDesktopControlStateKeyEnumerator {
	// HybridDictionary.Keys ensures List BEFORE the enumerator captures version.
	list.ListAllocated = true
	e := &linkDesktopControlStateListKeys{List: list, Version: list.Version, Start: true}
	return &linkDesktopControlStateKeyEnumerator{MoveNext: e.moveNext, Current: e.current}
}

func (e *linkDesktopControlStateListKeys) moveNext() (bool, error) {
	if e.Version != e.List.Version {
		return false, linkDesktopStateFailure("InvalidOperationException", "ListDictionary enumerator version")
	}
	if e.Start {
		e.Current = e.List.Head
		e.Start = false
	} else {
		if e.Current == nil {
			return false, linkDesktopStateFailure("NullReferenceException", "DictionaryNode.next")
		}
		e.Current = e.Current.Next
	}
	return e.Current != nil, nil
}

func (e *linkDesktopControlStateListKeys) current() (any, error) {
	if e.Current == nil {
		return nil, linkDesktopStateFailure("InvalidOperationException", "ListDictionary enumerator current")
	}
	return e.Current.Key, nil
}

type linkDesktopControlStateClearDictionary struct {
	List   *linkDesktopPageObjectSet
	Values map[*linkDesktopPageSetNode]any
}

func newLinkDesktopControlStateClearDictionary(equals func(any, any) (bool, error)) *linkDesktopControlStateClearDictionary {
	return &linkDesktopControlStateClearDictionary{List: &linkDesktopPageObjectSet{Allocated: true, Equals: equals}, Values: make(map[*linkDesktopPageSetNode]any)}
}

func (d *linkDesktopControlStateClearDictionary) get(key any) (any, error) {
	if linkDesktopControlStateNull(key) {
		return nil, linkDesktopStateFailure("ArgumentNullException", "HybridDictionary key")
	}
	for node := d.List.Head; node != nil; node = node.Next {
		equal, err := d.List.equal(node.Key, key)
		if err != nil {
			return nil, err
		}
		if equal {
			return d.Values[node], nil
		}
	}
	return nil, nil
}

func (d *linkDesktopControlStateClearDictionary) add(key, value any) error {
	list := d.List
	if list.ListAllocated && list.Count >= 8 {
		return linkDesktopStateObjectPending("clear-child HybridDictionary.Add Hashtable cutover")
	}
	list.ListAllocated = true
	if linkDesktopControlStateNull(key) {
		return linkDesktopStateFailure("ArgumentNullException", "ListDictionary key")
	}
	list.Version++
	var previous *linkDesktopPageSetNode
	for node := list.Head; node != nil; node = node.Next {
		equal, err := list.equal(node.Key, key)
		if err != nil {
			return err
		}
		if equal {
			return linkDesktopStateFailure("ArgumentException", "ListDictionary duplicate key")
		}
		previous = node
	}
	node := &linkDesktopPageSetNode{Key: key}
	if previous == nil {
		list.Head = node
	} else {
		previous.Next = node
	}
	d.Values[node] = value
	list.Count++
	return nil
}

type linkDesktopControlStateLoadOwner struct {
	Services *linkDesktopPageServicesOwner
	Pages    map[*linkDesktopPageServices]*linkDesktopControlStateLoadPage
	Controls map[*linkDesktopPageServiceControl]*linkDesktopControlStateLoad
}

type linkDesktopControlStateLoad struct {
	Owner        *linkDesktopControlStateLoadOwner
	Control      *linkDesktopPageServiceControl
	BaseControl  bool
	BaseAdapters map[*linkDesktopControlTreeAdapter]bool
	LoadSelf     func(any) error
	LoadAdapter  func(*linkDesktopControlTreeAdapter, any) error
}

type linkDesktopControlStateLoadPage struct {
	Owner           *linkDesktopControlStateLoadOwner
	Page            *linkDesktopPageServices
	ClearChildren   *linkDesktopControlStateClearDictionary
	ClearKeys       func() (*linkDesktopControlStateKeyEnumerator, error)
	DictionaryKeys  func(*linkDesktopStateDictionary) (*linkDesktopControlStateKeyEnumerator, error)
	DictionaryCount func(*linkDesktopStateDictionary) (int32, error)
	DictionarySet   func(*linkDesktopStateDictionary, legacy.Text, any) error
	FindControl     func(legacy.Text) (*linkDesktopControlRuntime, error)
}

func newLinkDesktopControlStateLoadOwner(services *linkDesktopPageServicesOwner) (*linkDesktopControlStateLoadOwner, error) {
	if services == nil {
		return nil, linkDesktopStateObjectPending("ControlState Page services owner missing")
	}
	return &linkDesktopControlStateLoadOwner{Services: services, Pages: make(map[*linkDesktopPageServices]*linkDesktopControlStateLoadPage), Controls: make(map[*linkDesktopPageServiceControl]*linkDesktopControlStateLoad)}, nil
}

func (o *linkDesktopControlStateLoadOwner) bind(c *linkDesktopPageServiceControl, baseControl bool) (*linkDesktopControlStateLoad, error) {
	if c == nil || c.Owner != o.Services || o.Controls[c] != nil {
		return nil, linkDesktopStateObjectPending("ControlState control owner mismatch/duplicate")
	}
	l := &linkDesktopControlStateLoad{Owner: o, Control: c, BaseControl: baseControl, BaseAdapters: make(map[*linkDesktopControlTreeAdapter]bool)}
	o.Controls[c] = l
	if c.LoadControlState == nil {
		c.LoadControlState = l.load
	}
	return l, nil
}

func (o *linkDesktopControlStateLoadOwner) bindPage(p *linkDesktopPageServices) (*linkDesktopControlStateLoadPage, error) {
	if p == nil || p.Control.Owner != o.Services || o.Pages[p] != nil {
		return nil, linkDesktopStateObjectPending("ControlState Page owner mismatch/duplicate")
	}
	l := &linkDesktopControlStateLoadPage{Owner: o, Page: p}
	o.Pages[p] = l
	return l, nil
}

func linkDesktopControlStateNull(value any) bool {
	if value == nil {
		return true
	}
	// Nil pointers/slices are CLR-null references; nonnil empty Text is "".
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface:
		return v.IsNil()
	}
	return false
}

func linkDesktopControlIsDescendentOf(control, ancestor *linkDesktopControlRuntime) (bool, error) {
	if control == nil {
		return false, linkDesktopStateFailure("NullReferenceException", "Control.IsDescendentOf receiver")
	}
	var target *linkDesktopControlTreeLoading
	if ancestor != nil {
		target = ancestor.Life.Loading
	}
	current := control.Life.Loading
	for {
		if current == target {
			return true, nil
		}
		if current == nil {
			return false, linkDesktopStateFailure("NullReferenceException", "Control.get_Parent receiver")
		}
		parent, err := current.parent()
		if err != nil || parent == nil {
			return false, err
		}
		current, err = current.parent()
		if err != nil {
			return false, err
		}
	}
}

func linkDesktopControlStateMove(e *linkDesktopControlStateKeyEnumerator) (bool, error) {
	if e == nil {
		return false, linkDesktopStateFailure("NullReferenceException", "IEnumerator.MoveNext")
	}
	if e.MoveNext == nil {
		return false, linkDesktopStateObjectPending("IEnumerator.MoveNext")
	}
	return e.MoveNext()
}

func linkDesktopControlStateCurrent(e *linkDesktopControlStateKeyEnumerator) (any, error) {
	if e.Current == nil {
		return nil, linkDesktopStateObjectPending("IEnumerator.Current")
	}
	return e.Current()
}

func (p *linkDesktopControlStateLoadPage) shouldLoad(control *linkDesktopControlRuntime) (value bool, err error) {
	if p.ClearChildren == nil {
		return true, nil
	}
	var enumerator *linkDesktopControlStateKeyEnumerator
	if p.ClearKeys != nil {
		enumerator, err = p.ClearKeys()
	} else {
		enumerator = newLinkDesktopControlStateListKeys(p.ClearChildren.List)
	}
	if err != nil {
		return false, err
	}
	defer func() {
		if enumerator != nil && enumerator.Dispose != nil {
			if failure := enumerator.Dispose(); failure != nil {
				value, err = false, failure
			}
		}
	}()
	for {
		next, failure := linkDesktopControlStateMove(enumerator)
		if failure != nil || !next {
			return failure == nil, failure
		}
		key, failure := linkDesktopControlStateCurrent(enumerator)
		if failure != nil {
			return false, failure
		}
		var ancestor *linkDesktopControlRuntime
		if !linkDesktopControlStateNull(key) {
			var ok bool
			ancestor, ok = key.(*linkDesktopControlRuntime)
			if !ok {
				return false, linkDesktopStateFailure("InvalidCastException", "clear-child key Control")
			}
		}
		if control == ancestor {
			continue
		}
		descendent, failure := linkDesktopControlIsDescendentOf(control, ancestor)
		if failure != nil || descendent {
			return false, failure
		}
	}
}

func (l *linkDesktopControlStateLoad) load(saved any) error {
	node := l.Control.Runtime.Life.Loading.Node
	if node.Control.Flags&1048576 != 0 {
		return nil
	}
	node.Control.Flags |= 1048576
	if linkDesktopControlStateNull(saved) {
		return nil
	}
	pair, ok := saved.(*linkDesktopStatePair)
	if !ok {
		return linkDesktopStateFailure("InvalidCastException", "ControlState Pair")
	}
	pageValue, err := l.Control.Runtime.Life.page()
	if err != nil {
		return err
	}
	if pageValue != nil {
		page, err := l.Owner.Services.page(pageValue)
		if err != nil {
			return err
		}
		p := l.Owner.Pages[page]
		if p == nil {
			return linkDesktopStateObjectPending("Page.ShouldLoadControlState owner")
		}
		load, err := p.shouldLoad(l.Control.Runtime)
		if err != nil || !load {
			return err
		}
	}
	if !linkDesktopControlStateNull(pair.First) {
		if l.LoadSelf != nil {
			if err := l.LoadSelf(pair.First); err != nil {
				return err
			}
		} else if !l.BaseControl {
			return linkDesktopStateObjectPending("derived Control.LoadControlState")
		}
	}
	if node.Adapter != nil && !linkDesktopControlStateNull(pair.Second) {
		if l.LoadAdapter != nil {
			return l.LoadAdapter(node.Adapter, pair.Second)
		}
		if !l.BaseAdapters[node.Adapter] {
			return linkDesktopStateObjectPending("derived ControlAdapter.LoadAdapterControlState")
		}
	}
	return nil
}

func (l *linkDesktopControlStateLoad) clearChildControlState() error {
	r := l.Control.Runtime
	if r.Life.Loading.Node.Control.State < 3 {
		return nil
	}
	r.Life.Loading.Node.Control.Flags |= 262144
	value, err := r.Life.page()
	if err != nil || value == nil {
		return err
	}
	value, err = r.Life.page()
	if err != nil {
		return err
	}
	if value == nil {
		return linkDesktopStateFailure("NullReferenceException", "Page.RegisterRequiresClearChildControlState")
	}
	page, err := l.Owner.Services.page(value)
	if err != nil {
		return err
	}
	p := l.Owner.Pages[page]
	if p == nil {
		return linkDesktopStateObjectPending("Page.RegisterRequiresClearChildControlState owner")
	}
	return p.registerClear(r)
}

func (l *linkDesktopControlStateLoad) clearChildState() error {
	if err := l.clearChildControlState(); err != nil {
		return err
	}
	b := l.Control.Runtime.Life.Loading
	if b.Occasional {
		b.clearChildViewState()
	}
	return nil
}

func (p *linkDesktopControlStateLoadPage) registerClear(control *linkDesktopControlRuntime) (err error) {
	if p.ClearChildren == nil {
		p.ClearChildren = newLinkDesktopControlStateClearDictionary(p.Owner.Services.ControlEquals)
		if err := p.ClearChildren.add(control, true); err != nil {
			return err
		}
	} else {
		value, err := p.ClearChildren.get(control)
		if err != nil {
			return err
		}
		if linkDesktopControlStateNull(value) {
			if err := p.ClearChildren.add(control, true); err != nil {
				return err
			}
		}
	}
	if p.Page.PersisterControlState == nil {
		return linkDesktopStateObjectPending("Page.PageStatePersister.ControlState")
	}
	state, err := p.Page.PersisterControlState()
	if err != nil || linkDesktopControlStateNull(state) {
		return err
	}
	dictionary, ok := state.(*linkDesktopStateDictionary)
	if !ok {
		return linkDesktopStateFailure("InvalidCastException", "clear-child ControlState IDictionary")
	}
	count := int32(len(dictionary.Entries))
	if p.DictionaryCount != nil {
		count, err = p.DictionaryCount(dictionary)
		if err != nil {
			return err
		}
	}
	if count < 0 {
		return linkDesktopStateFailure("ArgumentOutOfRangeException", "List<String> capacity")
	}
	keys := make([]legacy.Text, 0, count)
	var enumerator *linkDesktopControlStateKeyEnumerator
	if p.DictionaryKeys != nil {
		enumerator, err = p.DictionaryKeys(dictionary)
	} else {
		enumerator, err = linkDesktopControlStateDictionaryKeys(dictionary)
	}
	if err != nil {
		return err
	}
	// Finish the original first foreach/finally BEFORE writing any null values.
	if err := func() (err error) {
		defer func() {
			if enumerator != nil && enumerator.Dispose != nil {
				if failure := enumerator.Dispose(); failure != nil {
					err = failure
				}
			}
		}()
		for {
			next, err := linkDesktopControlStateMove(enumerator)
			if err != nil || !next {
				return err
			}
			value, err := linkDesktopControlStateCurrent(enumerator)
			if err != nil {
				return err
			}
			var key legacy.Text
			if !linkDesktopControlStateNull(value) {
				var ok bool
				key, ok = value.(legacy.Text)
				if !ok {
					return linkDesktopStateFailure("InvalidCastException", "IDictionary.Keys String")
				}
			}
			var found *linkDesktopControlRuntime
			if p.FindControl != nil {
				found, err = p.FindControl(key)
			} else {
				var child *linkDesktopControlTreeLoading
				child, err = p.Page.Control.Runtime.Life.Loading.findControl(key, 0)
				if err == nil && child != nil {
					found, err = p.Owner.Services.Runtime.binding(child)
				}
			}
			if err != nil {
				return err
			}
			if found != nil {
				descendent, err := linkDesktopControlIsDescendentOf(found, control)
				if err != nil {
					return err
				}
				if descendent {
					keys = append(keys, key)
				}
			}
		}
	}(); err != nil {
		return err
	}
	setter := p.DictionarySet
	if setter == nil {
		setter = linkDesktopControlStateDictionarySet
	}
	for _, key := range keys {
		if err := setter(dictionary, key, nil); err != nil {
			return err
		}
	}
	return nil
}

func linkDesktopControlStateDictionaryKeys(d *linkDesktopStateDictionary) (*linkDesktopControlStateKeyEnumerator, error) {
	if len(d.Entries) > 1 {
		return nil, linkDesktopStateObjectPending("ControlState multi-entry Hashtable key enumeration")
	}
	index := -1
	return &linkDesktopControlStateKeyEnumerator{MoveNext: func() (bool, error) { index++; return index < len(d.Entries), nil }, Current: func() (any, error) {
		if index < 0 || index >= len(d.Entries) {
			return nil, linkDesktopStateFailure("InvalidOperationException", "IDictionary.Keys current")
		}
		return d.Entries[index].Key, nil
	}}, nil
}

func linkDesktopControlStateDictionarySet(d *linkDesktopStateDictionary, key legacy.Text, value any) error {
	if key == nil {
		return linkDesktopStateFailure("ArgumentNullException", "IDictionary key")
	}
	for i, entry := range d.Entries {
		text, ok := entry.Key.(legacy.Text)
		if !ok {
			return linkDesktopStateObjectPending("ControlState IDictionary key equality")
		}
		if slices.Equal(text, key) {
			d.Entries[i].Value = value
			return nil
		}
	}
	return linkDesktopStateObjectPending("ControlState Hashtable insertion after key enumeration")
}
