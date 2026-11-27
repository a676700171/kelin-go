package httpapp

import (
	"errors"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopPageServicesTestOwner(t *testing.T) *linkDesktopPageServicesOwner {
	t.Helper()
	u := linkDesktopCollectionTestOwner()
	u.Runtime.PageDesignMode, u.Runtime.PageSeparator, u.Runtime.ConfigSeparator = nil, nil, nil
	u.Requires, u.Unregister = nil, nil
	o, err := newLinkDesktopPageServicesOwner(u.Runtime, u)
	if err != nil {
		t.Fatal(err)
	}
	// Declared unoverridden Control equality, not arbitrary derived equality.
	o.ControlEquals = func(a, b any) (bool, error) {
		return a.(*linkDesktopControlRuntime) == b.(*linkDesktopControlRuntime), nil
	}
	return o
}

func linkDesktopPageServicesTestControl(t *testing.T, o *linkDesktopPageServicesOwner, id string, isPage bool) *linkDesktopPageServiceControl {
	t.Helper()
	u := linkDesktopCollectionTestNode(t, o.Unload, id)
	u.Runtime.Life.Loading.LegacyRendering = nil
	c, err := o.bind(u.Runtime, isPage)
	if err != nil {
		t.Fatal(err)
	}
	c.Context = func() (any, error) { return nil, nil }
	c.Configuration = func(any) (int32, error) { return 1, nil }
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) { return nil, nil }
	if isPage {
		o.Pages[c.Runtime.Life.Loading].PersisterControlState = func() (any, error) { return nil, nil }
	}
	return c
}

func linkDesktopPageServicesTestPage(t *testing.T, o *linkDesktopPageServicesOwner) *linkDesktopPageServices {
	t.Helper()
	c := linkDesktopPageServicesTestControl(t, o, "page", true)
	return o.Pages[c.Runtime.Life.Loading]
}

func TestLinkDesktopPageServicesIncrementOwnerBoundaries(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	if _, err := o.bind(p.Control.Runtime, true); err == nil {
		t.Fatal("duplicate service binding")
	}
	if _, err := o.page(&linkDesktopControlTreeLoading{}); err == nil {
		t.Fatal("unowned Page")
	}
	if _, err := newLinkDesktopPageServicesOwner(o.Runtime, &linkDesktopControlUnloadOwner{}); err == nil {
		t.Fatal("mixed unload/runtime")
	}
	other := linkDesktopPageServicesTestOwner(t)
	c := linkDesktopPageServicesTestControl(t, other, "foreign", false)
	if _, err := o.bind(c.Runtime, false); err == nil || o.Controls[c.Runtime] != nil {
		t.Fatal("foreign runtime accepted")
	}
	if p.Control.Runtime.Life.PageField != p.Control.Runtime.Life.Loading {
		t.Fatal("same Page identity was not installed")
	}
}

func TestLinkDesktopPageServicesIncrementSetLazyNull(t *testing.T) {
	s := &linkDesktopPageObjectSet{}
	if has, err := s.contains(nil); err != nil || has || s.Allocated {
		t.Fatal("ObjectSet empty Contains null", err)
	}
	if err := s.remove(nil); err != nil || s.Allocated {
		t.Fatal("ObjectSet empty Remove null", err)
	}
	linkDesktopCollectionTestFailure(t, s.add(nil), "ArgumentNullException")
	if !s.Allocated || !s.ListAllocated || s.Version != 0 || s.Count != 0 {
		t.Fatal("lazy dictionary/list commits before null-key failure")
	}
	_, err := s.contains(nil)
	linkDesktopCollectionTestFailure(t, err, "ArgumentNullException")
}

func TestLinkDesktopPageServicesIncrementSetMutationVersions(t *testing.T) {
	s := &linkDesktopPageObjectSet{}
	key := legacy.TextFromString("x")
	for i := 0; i < 2; i++ {
		if err := s.add(key); err != nil {
			t.Fatal(err)
		}
	}
	if s.Count != 1 || s.Version != 2 || s.Head.Key.(legacy.Text).String() != "x" {
		t.Fatal("set_Item null retains key and increments version on overwrite")
	}
	if err := s.remove(legacy.TextFromString("missing")); err != nil || s.Version != 3 || s.Count != 1 {
		t.Fatal("missing ListDictionary Remove commits version", err)
	}
	if err := s.remove(key); err != nil || s.Version != 4 || s.Count != 0 || s.Head != nil {
		t.Fatal("actual linked-node removal", err)
	}
}

func TestLinkDesktopPageServicesIncrementSetLiveEquality(t *testing.T) {
	s := &linkDesktopPageObjectSet{Allocated: true, ListAllocated: true, Count: 2, Head: &linkDesktopPageSetNode{Key: int32(1), Next: &linkDesktopPageSetNode{Key: int32(2)}}}
	calls := 0
	s.Equals = func(a, b any) (bool, error) {
		calls++
		if calls == 1 {
			s.Head.Next = &linkDesktopPageSetNode{Key: int32(3)}
		}
		return a.(int32) == b.(int32), nil
	}
	if has, err := s.contains(int32(3)); err != nil || !has || calls != 2 {
		t.Fatal("ListDictionary follows fresh Next after virtual Equals", err, calls)
	}
	failure := errors.New("Equals failed")
	s.Equals = func(any, any) (bool, error) { return false, failure }
	if err := s.add(int32(4)); !errors.Is(err, failure) || s.Version != 1 || s.Count != 2 {
		t.Fatal("set version commits before Equals failure", err)
	}
}

func TestLinkDesktopPageServicesIncrementSetCutoverPending(t *testing.T) {
	s := &linkDesktopPageObjectSet{}
	for _, key := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		if err := s.add(legacy.TextFromString(key)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.add(legacy.TextFromString("a")); err == nil || s.Count != 8 || s.Version != 8 {
		t.Fatal("Hybrid set_Item cutover precedes even duplicate lookup")
	}
	unknown := &linkDesktopPageObjectSet{}
	if err := unknown.add(int32(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := unknown.contains(int32(1)); err == nil {
		t.Fatal("unqualified virtual Equals became pointer/value equality")
	}
}

func TestLinkDesktopPageServicesIncrementDesignCache(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	p.Design = true
	if value, err := p.designMode(); err != nil || value || !p.DesignChecked || p.Design {
		t.Fatal("null Site clears Page design and caches", err)
	}
	rare := p.Control.Runtime.ensureRareFields()
	rare.Site = &linkDesktopControlRuntimeSite{DesignMode: func() (bool, error) { t.Fatal("Site after cached Page design"); return true, nil }}
	if value, err := p.Control.Runtime.designMode(); err != nil || value {
		t.Fatal("Control queries the same Page design cache", err)
	}
}

func TestLinkDesktopPageServicesIncrementDesignFreshFailure(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	other := linkDesktopPageServicesTestControl(t, o, "owner", false)
	p.Control.Runtime.ensureRareFields().OwnerControl = other.Runtime.Life.Loading
	calls := 0
	other.Runtime.SiteGetter = func() (*linkDesktopControlRuntimeSite, error) {
		calls++
		if calls == 1 {
			return &linkDesktopControlRuntimeSite{}, nil
		}
		return nil, nil
	}
	p.Design = true
	_, err := p.designMode()
	linkDesktopCollectionTestFailure(t, err, "NullReferenceException")
	if calls != 2 || p.DesignChecked || !p.Design {
		t.Fatal("fresh Site failure must leave Page caches uncommitted")
	}
}

func TestLinkDesktopPageServicesIncrementXhtmlCache(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	context := &struct{}{}
	p.Control.Context = func() (any, error) { return context, nil }
	calls := 0
	p.Control.Configuration = func(value any) (int32, error) {
		calls++
		if value != context {
			t.Fatal("actual context/config selection")
		}
		return 2, nil
	}
	for i := 0; i < 2; i++ {
		if mode, err := p.xhtmlMode(); err != nil || mode != 2 {
			t.Fatal("Page conformance mode/cache", err)
		}
	}
	if calls != 1 || !p.XhtmlChecked {
		t.Fatal("Page config mode not cached")
	}
	q := linkDesktopPageServicesTestPage(t, o)
	q.Control.Runtime.ensureRareFields().Site = &linkDesktopControlRuntimeSite{DesignMode: func() (bool, error) { return true, nil }}
	q.Control.Configuration = func(any) (int32, error) { t.Fatal("configuration in design mode"); return 1, nil }
	if mode, err := q.xhtmlMode(); err != nil || mode != 0 || !q.XhtmlChecked {
		t.Fatal("design mode forces native Auto(0)", err)
	}
}

func TestLinkDesktopPageServicesIncrementXhtmlFailurePartial(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	failure := errors.New("config failed")
	p.XhtmlMode = 7
	p.Control.Configuration = func(any) (int32, error) { return 0, failure }
	if _, err := p.xhtmlMode(); !errors.Is(err, failure) || p.XhtmlChecked || p.XhtmlMode != 7 || !p.DesignChecked || p.Control.Runtime.Life.Loading.Node.Control.Flags&131072 == 0 {
		t.Fatal("config failure preserves prior committed design/cache fields", err)
	}
	p.Control.Configuration = func(any) (int32, error) { return 1, nil }
	if mode, err := p.xhtmlMode(); err != nil || mode != 1 {
		t.Fatal("uncommitted conformance getter may continue", err)
	}
}

func TestLinkDesktopPageServicesIncrementSeparatorConfigCache(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	child := linkDesktopPageServicesTestControl(t, o, "child", false)
	child.Runtime.Life.Loading.Parent = p.Control.Runtime.Life.Loading
	if separator, err := child.Runtime.separatorValue(); err != nil || separator != ':' || !p.HaveIdSeparator || !p.XhtmlChecked {
		t.Fatal("child actual Page/config legacy separator", err)
	}
	p.Control.Configuration = func(any) (int32, error) { t.Fatal("config after cache"); return 0, nil }
	p.Control.Runtime.Life.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
	if separator, err := p.separator(); err != nil || separator != ':' {
		t.Fatal("cached separator ignores later adapter", err)
	}
}

func TestLinkDesktopPageServicesIncrementSeparatorAdapter(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	p.Control.Runtime.Life.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
	p.IdSeparator = '!'
	p.PageAdapter = func() (*linkDesktopPageServiceAdapter, error) { return nil, nil }
	_, err := p.separator()
	linkDesktopCollectionTestFailure(t, err, "NullReferenceException")
	if p.HaveIdSeparator || p.IdSeparator != '!' || p.XhtmlChecked {
		t.Fatal("PageAdapter null must not commit separator/config")
	}
	p.PageAdapter = func() (*linkDesktopPageServiceAdapter, error) {
		p.Control.Runtime.Life.Loading.Node.Adapter = nil
		return &linkDesktopPageServiceAdapter{IdSeparator: func() (uint16, error) { return '*', nil }}, nil
	}
	if value, err := p.separator(); err != nil || value != '*' || !p.HaveIdSeparator {
		t.Fatal("captured adapter branch finishes despite field mutation", err)
	}
}

func TestLinkDesktopPageServicesIncrementDetachedRendering(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	c := linkDesktopPageServicesTestControl(t, o, "design", false)
	c.Runtime.Life.Loading.Node.Control.Flags |= 131072 | 65536
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) { t.Fatal("adapter in design mode"); return nil, nil }
	c.Configuration = func(any) (int32, error) { t.Fatal("config in design mode"); return 1, nil }
	if old, err := c.legacyRendering(); err != nil || old {
		t.Fatal("detached design short circuit", err)
	}
	d := linkDesktopPageServicesTestControl(t, o, "adapted", false)
	d.Runtime.Life.Loading.Node.Control.Flags |= 131072 | 32768
	d.Runtime.Life.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
	d.Configuration = func(any) (int32, error) { t.Fatal("config with adapter"); return 1, nil }
	if old, err := d.legacyRendering(); err != nil || old {
		t.Fatal("detached adapter short circuit", err)
	}
	e := linkDesktopPageServicesTestControl(t, o, "legacy", false)
	if separator, err := e.Runtime.separatorValue(); err != nil || separator != ':' || e.Runtime.Life.Loading.Node.Control.Flags&32768 == 0 {
		t.Fatal("receiver-specific detached config and get_Adapter cache", err)
	}
}

func TestLinkDesktopPageServicesIncrementAdapterResolutionCommit(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	c := linkDesktopPageServicesTestControl(t, o, "x", false)
	failure := errors.New("resolve failed")
	mutated := &linkDesktopControlTreeAdapter{}
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) {
		c.Runtime.Life.Loading.Node.Adapter = mutated
		return nil, failure
	}
	if _, err := c.adapter(); !errors.Is(err, failure) || c.Runtime.Life.Loading.Node.Adapter != mutated || c.Runtime.Life.Loading.Node.Control.Flags&32768 != 0 {
		t.Fatal("ResolveAdapter callback mutation before getter commits", err)
	}
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) { return nil, nil }
	if value, err := c.adapter(); err != nil || value != nil || c.Runtime.Life.Loading.Node.Adapter != nil || c.Runtime.Life.Loading.Node.Control.Flags&32768 == 0 {
		t.Fatal("returned adapter stored before resolved flag", err)
	}
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) { t.Fatal("resolve after getter cache"); return nil, nil }
	if _, err := c.adapter(); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopPageServicesIncrementFreshPageSelection(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	a, b := linkDesktopPageServicesTestPage(t, o), linkDesktopPageServicesTestPage(t, o)
	a.HaveIdSeparator, a.IdSeparator = true, ':'
	b.HaveIdSeparator, b.IdSeparator = true, '$'
	c := linkDesktopPageServicesTestControl(t, o, "x", false)
	calls := 0
	c.Runtime.Life.GetPage = func() (any, error) {
		calls++
		if calls == 1 {
			return a.Control.Runtime.Life.Loading, nil
		}
		return b.Control.Runtime.Life.Loading, nil
	}
	if value, err := c.separator(); err != nil || value != '$' || calls != 2 {
		t.Fatal("Control separator uses fresh second Page getter", err)
	}
}

func TestLinkDesktopPageServicesIncrementRegisterGuards(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	linkDesktopCollectionTestFailure(t, p.register(nil), "ArgumentException")
	linkDesktopCollectionTestFailure(t, p.unregister(nil), "ArgumentException")
	c := linkDesktopPageServicesTestControl(t, o, "late", false)
	c.Runtime.Life.Loading.Node.Control.State = 6
	linkDesktopCollectionTestFailure(t, p.register(c.Runtime), "InvalidOperationException")
	if p.Registered != nil {
		t.Fatal("guard allocated registration set")
	}
	if value, err := p.requires(nil); err != nil || value {
		t.Fatal("null Requires when registry absent", err)
	}
	if err := p.unregister(c.Runtime); err != nil || p.Registered != nil {
		t.Fatal("absent registry unregister", err)
	}
}

func TestLinkDesktopPageServicesIncrementRegisterLoadedOnce(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	c := linkDesktopPageServicesTestControl(t, o, "x", false)
	value := &struct{}{}
	dictionary := &linkDesktopStateDictionary{Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("x"), Value: value}}}
	reads, loads := 0, 0
	p.PersisterControlState = func() (any, error) { reads++; return dictionary, nil }
	c.LoadControlState = func(state any) error {
		loads++
		if state != value {
			t.Fatal("same persister dictionary item")
		}
		return nil
	}
	for i := 0; i < 2; i++ {
		if err := p.register(c.Runtime); err != nil {
			t.Fatal(err)
		}
	}
	if reads != 1 || loads != 1 || p.Registered.Count != 1 || p.LoadedIds.Count != 1 {
		t.Fatal("duplicate register skips persister and load")
	}
	if err := p.unregister(c.Runtime); err != nil {
		t.Fatal(err)
	}
	if err := p.register(c.Runtime); err != nil || reads != 2 || loads != 1 {
		t.Fatal("reregister retains already-loaded unique IDs", err)
	}
}

func TestLinkDesktopPageServicesIncrementRegisterFailureCommit(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	c := linkDesktopPageServicesTestControl(t, o, "x", false)
	p.PersisterControlState = func() (any, error) { return &linkDesktopStateDictionary{}, nil }
	failure := errors.New("LoadControlStateInternal failed")
	loads := 0
	c.LoadControlState = func(any) error { loads++; return failure }
	if err := p.register(c.Runtime); !errors.Is(err, failure) || p.Registered.Count != 1 || p.LoadedIds == nil || p.LoadedIds.Allocated {
		t.Fatal("registration commits before failed load; loaded ID not committed", err)
	}
	if err := p.register(c.Runtime); err != nil || loads != 1 {
		t.Fatal("duplicate register after failure must not silently retry load", err)
	}
}

func TestLinkDesktopPageServicesIncrementRegisterFreshLoadedIds(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	c := linkDesktopPageServicesTestControl(t, o, "x", false)
	p.PersisterControlState = func() (any, error) { return &linkDesktopStateDictionary{}, nil }
	before := p.loadedIds()
	c.LoadControlState = func(state any) error {
		if state != nil {
			t.Fatal("missing dictionary entry should be CLR null")
		}
		p.LoadedIds = &linkDesktopPageObjectSet{}
		return nil
	}
	if err := p.register(c.Runtime); err != nil || p.LoadedIds == before || before.Allocated || p.LoadedIds.Count != 1 {
		t.Fatal("post-load uses fresh loaded-ID getter", err)
	}
}

func TestLinkDesktopPageServicesIncrementNullStateAndKeys(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	c := linkDesktopPageServicesTestControl(t, o, "x", false)
	p.PersisterControlState = func() (any, error) { return (*linkDesktopStateDictionary)(nil), nil }
	c.Runtime.UniqueIDGetter = func() (legacy.Text, error) { t.Fatal("unique ID with null persister control state"); return nil, nil }
	if err := p.register(c.Runtime); err != nil || p.LoadedIds != nil {
		t.Fatal("typed CLR-null IDictionary skips ID/load", err)
	}
	d := linkDesktopPageServicesTestControl(t, o, "null-id", false)
	d.Runtime.UniqueIDGetter = func() (legacy.Text, error) { return nil, nil }
	p.PersisterControlState = func() (any, error) { return &linkDesktopStateDictionary{}, nil }
	linkDesktopCollectionTestFailure(t, p.register(d.Runtime), "ArgumentNullException")
	if p.Registered.Count != 2 || p.LoadedIds == nil || p.LoadedIds.Allocated {
		t.Fatal("null key failure retains registration and lazy loaded-ID set")
	}
	_, err := p.requires(nil)
	linkDesktopCollectionTestFailure(t, err, "ArgumentNullException")
}

func TestLinkDesktopPageServicesIncrementCollectionUnloadReregister(t *testing.T) {
	o := linkDesktopPageServicesTestOwner(t)
	p := linkDesktopPageServicesTestPage(t, o)
	c := linkDesktopPageServicesTestControl(t, o, "child", false)
	p.Control.Runtime.Life.Loading.Node.Control.State = 3
	collection := linkDesktopCollectionTestCollection(t, p.Control.Runtime)
	if err := p.register(c.Runtime); err != nil {
		t.Fatal(err)
	}
	if err := collection.add(c.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	if err := collection.removeAt(0); err != nil {
		t.Fatal(err)
	}
	if has, err := p.requires(c.Runtime); err != nil || has || c.Runtime.Rare == nil || !c.Runtime.Rare.Required.Required || c.Runtime.Life.PageField != nil {
		t.Fatal("real RemovedControl/Unload unregisters same Page registry", err)
	}
	if err := collection.add(c.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	if has, err := p.requires(c.Runtime); err != nil || !has || collection.Size != 1 || collection.Version != 3 || p.Registered.Count != 1 || c.Runtime.Life.PageField != p.Control.Runtime.Life.Loading {
		t.Fatal("actual AddedControl rare flag reregisters in same Page", err)
	}
}
