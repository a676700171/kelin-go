package httpapp

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopLifecycleTestNode(t *testing.T, o *linkDesktopControlLifecycleOwner, id string) *linkDesktopControlLifecycle {
	t.Helper()
	b := linkDesktopTreeLoadTestNode(t, o.TreeOwner, id, false)
	b.Node.Control.State = 0
	b.Node.Control.Flags &^= 2
	b.ResolveAdapter = func() error { return nil }
	l, err := o.bind(b)
	if err != nil {
		t.Fatal(err)
	}
	l.GetPage = func() (any, error) { return l.PageField, nil }
	l.OwnerControl = func() (any, error) { return nil, nil }
	l.DesignMode = func() (bool, error) { return false, nil }
	l.ContainsTheme = func(any) (bool, error) { return false, nil }
	l.OnInit = func() error { return nil }
	l.Track = func() error { b.Node.Control.track(); return nil }
	l.OnLoad = func() error { return nil }
	l.RareFields = func() (*linkDesktopControlRequiredState, error) { return nil, nil }
	b.LegacyRendering = func() (bool, error) { return false, nil }
	return l
}

func linkDesktopLifecycleTestOwner() *linkDesktopControlLifecycleOwner {
	return &linkDesktopControlLifecycleOwner{TreeOwner: &linkDesktopControlTreeOwner{}}
}

func TestLinkDesktopControlTreeLifecycleIncrementInitChildFirst(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	parent, child := linkDesktopLifecycleTestNode(t, o, "parent"), linkDesktopLifecycleTestNode(t, o, "child")
	parent.Loading.Node.Control.Flags |= 128
	page := new(int)
	parent.PageField = page
	linkDesktopTreeLoadTestChildren(parent.Loading, child.Loading)
	var order []string
	parent.Loading.ResolveAdapter = func() error { order = append(order, "parent-resolve"); return nil }
	child.Loading.ResolveAdapter = func() error { order = append(order, "child-resolve"); return nil }
	child.OnInit = func() error {
		if child.PageField != page || child.Loading.Naming != parent.Loading || parent.Loading.Node.Control.State != 0 || child.Loading.Node.Control.State != 2 {
			t.Fatal("Init child owner/state ordering")
		}
		order = append(order, "child-init")
		return nil
	}
	child.Track = func() error { order = append(order, "child-track"); child.Loading.Node.Control.track(); return nil }
	parent.OnInit = func() error { order = append(order, "parent-init"); return nil }
	parent.Track = func() error { order = append(order, "parent-track"); parent.Loading.Node.Control.track(); return nil }
	if err := parent.initRecursive(nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"parent-resolve", "child-resolve", "child-init", "child-track", "parent-init", "parent-track"}) || parent.Loading.Node.Control.State != 3 || child.Loading.Node.Control.State != 3 || o.ReadOnly[parent.Loading.Node.Children] != nil {
		t.Fatal("Init sequence/normal read-only restoration", order)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementInitFailureRetainsLock(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "c")
	linkDesktopTreeLoadTestChildren(p.Loading, c.Loading)
	failure := errors.New("child init failed")
	c.OnInit = func() error { return failure }
	if err := p.initRecursive(nil); !errors.Is(err, failure) || p.Loading.Node.Control.State != 0 || c.Loading.Node.Control.State != 2 || c.Loading.Node.Control.Flags&2 != 0 || o.ReadOnly[p.Loading.Node.Children].String() != "Parent_collections_readonly" {
		t.Fatal("Failed Init must retain lock/partial states", err)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementInitFreshCollection(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, a, b := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "a"), linkDesktopLifecycleTestNode(t, o, "b")
	linkDesktopTreeLoadTestChildren(p.Loading, a.Loading, a.Loading)
	old := p.Loading.Node.Children
	_, _ = o.setReadOnly(old, legacy.TextFromString("prior"))
	next := &linkDesktopControlTreeCollection{Items: []*linkDesktopControlTree{a.Loading.Node, b.Loading.Node}}
	seen := 0
	a.OnInit = func() error { seen++; p.Loading.Node.Children = next; return nil }
	b.OnInit = func() error { seen++; return nil }
	if err := p.initRecursive(nil); err != nil || seen != 2 || o.ReadOnly[old].String() != "Parent_collections_readonly" || o.ReadOnly[next].String() != "prior" {
		t.Fatal("Native uses live collection fields, restores fresh collection only", err, seen)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementInitThemeFreshPages(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	l := linkDesktopLifecycleTestNode(t, o, "l")
	pages := []any{new(int), new(int), new(int)}
	reads := 0
	var order []string
	l.GetPage = func() (any, error) {
		if reads >= len(pages) {
			t.Fatal("unexpected Page read")
		}
		p := pages[reads]
		reads++
		order = append(order, "page")
		return p, nil
	}
	l.DesignMode = func() (bool, error) { order = append(order, "design"); return false, nil }
	l.ContainsTheme = func(p any) (bool, error) {
		if p != pages[1] {
			t.Fatal("ContainsTheme used stale Page")
		}
		order = append(order, "contains")
		return true, nil
	}
	l.EnableTheming = func() (bool, error) { order = append(order, "enabled"); return true, nil }
	l.ApplySkin = func(p any) error {
		if p != pages[2] || l.Loading.Node.Control.State != 2 {
			t.Fatal("Skin receiver/state")
		}
		order = append(order, "skin")
		l.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
		return nil
	}
	l.OnInit = func() error { t.Fatal("stale adapter choice"); return nil }
	l.AdapterOnInit = func() error { order = append(order, "adapter-init"); return nil }
	if err := l.initRecursive(nil); err != nil || !reflect.DeepEqual(order, []string{"page", "design", "page", "contains", "enabled", "page", "skin", "adapter-init"}) {
		t.Fatal("Theme ordering", err, order)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementInitTrackAfterCommit(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	l := linkDesktopLifecycleTestNode(t, o, "l")
	failure := errors.New("track failed")
	l.Track = func() error { return failure }
	if err := l.initRecursive(nil); !errors.Is(err, failure) || l.Loading.Node.Control.State != 3 {
		t.Fatal("Track follows Init state commit", err)
	}
	l.Loading.Node.Control.State = 6
	resolves, tracks := 0, 0
	l.Loading.ResolveAdapter = func() error { resolves++; return nil }
	l.OnInit = func() error { t.Fatal("Init repeated at state>=3"); return nil }
	l.Track = func() error { tracks++; return nil }
	if err := l.initRecursive(nil); err != nil || resolves != 1 || tracks != 1 || l.Loading.Node.Control.State != 6 {
		t.Fatal("Advanced state still resolves/tracks", err)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementInitAutomaticIdentity(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "c")
	p.Loading.Node.Control.Flags |= 128
	c.Loading.RawID = nil
	c.Loading.Node.Control.Flags &^= 1
	linkDesktopTreeLoadTestChildren(p.Loading, c.Loading)
	if err := p.initRecursive(nil); err != nil || c.Loading.RawID.String() != "ctl00" || c.Loading.Naming != p.Loading || p.Loading.NamedID != 1 {
		t.Fatal("Init native auto identity", err)
	}
	id, err := c.Loading.id()
	if err != nil || id != nil {
		t.Fatal("raw auto ID must not enable public ID flag", err)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementLoadSelfFirst(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "c")
	linkDesktopTreeLoadTestChildren(p.Loading, c.Loading)
	var order []string
	p.OnLoad = func() error { order = append(order, "parent"); return nil }
	c.OnLoad = func() error {
		if p.Loading.Node.Control.State != 0 || o.ReadOnly[p.Loading.Node.Children] == nil {
			t.Fatal("Load commits parent after children")
		}
		order = append(order, "child")
		return nil
	}
	if err := p.loadRecursive(); err != nil || !reflect.DeepEqual(order, []string{"parent", "child"}) || p.Loading.Node.Control.State != 5 || c.Loading.Node.Control.State != 5 || o.ReadOnly[p.Loading.Node.Children] != nil {
		t.Fatal("Load order/state", err, order)
	}
	c.Loading.Node.Control.State = 0
	p.OnLoad = func() error { t.Fatal("state5 parent OnLoad repeated"); return nil }
	c.OnLoad = func() error { return nil }
	if err := p.loadRecursive(); err != nil || c.Loading.Node.Control.State != 5 {
		t.Fatal("advanced parent still loads descendants", err)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementLoadFailureRetainsState(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "c")
	linkDesktopTreeLoadTestChildren(p.Loading, c.Loading)
	failure := errors.New("adapter load failed")
	c.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
	c.OnLoad = func() error { t.Fatal("Control.OnLoad instead of adapter"); return nil }
	c.AdapterOnLoad = func() error { return failure }
	if err := p.loadRecursive(); !errors.Is(err, failure) || p.Loading.Node.Control.State != 0 || c.Loading.Node.Control.State != 0 || o.ReadOnly[p.Loading.Node.Children] == nil {
		t.Fatal("Load failed partial state", err)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementAddedSameOwnerPostLoad(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "c")
	p.Loading.Node.Control.State = 5
	p.PageField = new(int)
	p.Loading.Occasional = true
	if err := p.Loading.delay(int32(2), linkDesktopTreeLoadTestState("saved")); err != nil {
		t.Fatal(err)
	}
	var order []string
	c.OnInit = func() error { order = append(order, "init"); return nil }
	c.Track = func() error { order = append(order, "track"); c.Loading.Node.Control.track(); return nil }
	c.Loading.LoadSelf = func(v any) error {
		if _, exists := p.Loading.Delayed.Items[linkDesktopDelayedStateKey{Index: 2}]; exists || c.PageField != p.PageField {
			t.Fatal("remove-before-load/same page")
		}
		order = append(order, "state")
		return c.Loading.Node.Control.load(v)
	}
	c.OnLoad = func() error {
		text, err := c.Loading.Node.Control.Bag.get(legacy.TextFromString("Text"))
		if err != nil || text.(legacy.Text).String() != "saved" || c.Loading.Node.Control.State != 4 {
			t.Fatal("actual StateBag not loaded before OnLoad", err)
		}
		order = append(order, "load")
		return nil
	}
	if err := p.addedControl(c, 2); err != nil || !reflect.DeepEqual(order, []string{"init", "track", "state", "load"}) || c.Loading.Parent != p.Loading || c.Loading.Node.Control.State != 5 {
		t.Fatal("AddedControl same-state lifecycle", err, order)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementAddedOwnerAndParentFailures(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, old, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "old"), linkDesktopLifecycleTestNode(t, o, "c")
	c.Loading.Parent = old.Loading
	c.OwnerControl = func() (any, error) { return new(int), nil }
	c.RemoveFromParent = func(*linkDesktopControlTreeLoading) error {
		t.Fatal("OwnerControl guard must precede old parent removal")
		return nil
	}
	err := p.addedControl(c, 0)
	var framework *linkDesktopPageFrameworkFailure
	if !errors.As(err, &framework) || framework.Type != "System.InvalidOperationException" || c.Loading.Parent != old.Loading {
		t.Fatal("substitution guard", err)
	}
	failure := errors.New("remove failed")
	c.OwnerControl = func() (any, error) { return nil, nil }
	c.RemoveFromParent = func(parent *linkDesktopControlTreeLoading) error {
		if parent != old.Loading {
			t.Fatal("old parent identity")
		}
		return failure
	}
	if err := p.addedControl(c, 0); !errors.Is(err, failure) || c.Loading.Parent != old.Loading {
		t.Fatal("remove-before-parent-write", err)
	}
	c.RemoveFromParent = func(*linkDesktopControlTreeLoading) error { return nil }
	p.GetPage = func() (any, error) { return nil, failure }
	c.Loading.Node.Control.Flags |= 131072
	if err := p.addedControl(c, 0); !errors.Is(err, failure) || c.Loading.Parent != p.Loading || c.Loading.Node.Control.Flags&131072 == 0 {
		t.Fatal("parent commits before Page/flag", err)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementAddedRareFieldsFreshness(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "c")
	p.Loading.Node.Control.State = 3
	p.PageField = new(int)
	reads := 0
	c.RareFields = func() (*linkDesktopControlRequiredState, error) {
		reads++
		if reads == 1 {
			return &linkDesktopControlRequiredState{}, nil
		}
		return &linkDesktopControlRequiredState{Required: true}, nil
	}
	registered := 0
	p.RegisterControlState = func(page any, target *linkDesktopControlLifecycle) error {
		if page != p.PageField || target != c {
			t.Fatal("registration owner")
		}
		registered++
		return nil
	}
	if err := p.addedControl(c, 0); err != nil || reads != 2 || registered != 1 {
		t.Fatal("fresh RareFields values", err, reads, registered)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementAddedFreshStageGates(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "c")
	p.Loading.Node.Control.State = 4
	c.OnLoad = func() error { p.Loading.Node.Control.State = 6; return nil }
	c.RareFields = func() (*linkDesktopControlRequiredState, error) { p.Loading.Node.Control.State = 5; return nil, nil }
	pre := 0
	c.PreRender = func() error { pre++; return nil }
	if err := p.addedControl(c, 0); err != nil || pre != 1 || c.Loading.Node.Control.State != 5 {
		t.Fatal("fresh parent state checks after callbacks", err)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementNamingFailureAndSkip(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	p, old, c := linkDesktopLifecycleTestNode(t, o, "p"), linkDesktopLifecycleTestNode(t, o, "old"), linkDesktopLifecycleTestNode(t, o, "c")
	p.Loading.Node.Control.Flags |= 128
	c.Loading.Naming = old.Loading
	failure := errors.New("clear unique ID failed")
	c.ClearUniqueID = func() error { return failure }
	if err := p.addedControl(c, 0); !errors.Is(err, failure) || c.Loading.Naming != old.Loading || c.Loading.Parent != p.Loading {
		t.Fatal("cache invalidation precedes naming commit", err)
	}
	c.Loading.Parent = nil
	c.ClearUniqueID = func() error { return nil }
	c.Loading.RawID = nil
	c.Loading.Node.Control.Flags |= 64
	c.Loading.Node.Control.Flags &^= 1
	p.Loading.Occasional = true
	p.Loading.Named = &linkDesktopStateBag{}
	c.Loading.Occasional = true
	c.Loading.Node.Children = &linkDesktopControlTreeCollection{}
	if err := p.addedControl(c, 0); err != nil || c.Loading.RawID != nil || p.Loading.Named != nil || c.Loading.Naming != p.Loading {
		t.Fatal("flag64 skips ID but child collection dirties naming table", err)
	}
}

func TestLinkDesktopControlTreeLifecycleIncrementPendingProviders(t *testing.T) {
	o := linkDesktopLifecycleTestOwner()
	l := linkDesktopLifecycleTestNode(t, o, "l")
	l.Loading.ResolveAdapter = nil
	if err := l.initRecursive(nil); err == nil || l.Loading.Node.Control.State != 0 {
		t.Fatal("missing adapter owner must remain visible")
	}
	l.Loading.ResolveAdapter = func() error { return nil }
	l.Track = nil
	if err := l.initRecursive(nil); err == nil || l.Loading.Node.Control.State != 3 {
		t.Fatal("missing virtual Track not silently defaulted")
	}
	other := linkDesktopLifecycleTestOwner()
	if _, err := other.bind(l.Loading); err == nil {
		t.Fatal("cross-owner lifecycle binding accepted")
	}
	if _, err := o.bind(l.Loading); err == nil {
		t.Fatal("duplicate binding accepted")
	}
	l.OnLoad = nil
	if err := l.loadRecursive(); err == nil {
		t.Fatal("missing OnLoad not silently ignored")
	}
}
