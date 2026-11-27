package httpapp

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopRuntimeTestOwner() *linkDesktopControlRuntimeOwner {
	return &linkDesktopControlRuntimeOwner{
		Lifecycle:       &linkDesktopControlLifecycleOwner{TreeOwner: &linkDesktopControlTreeOwner{}},
		PageDesignMode:  func(any) (bool, error) { return false, nil },
		PageSeparator:   func(any) (uint16, error) { return '$', nil },
		ConfigSeparator: func() (uint16, error) { return '$', nil },
	}
}

func linkDesktopRuntimeTestNode(t *testing.T, o *linkDesktopControlRuntimeOwner, id string) *linkDesktopControlRuntime {
	t.Helper()
	b, err := o.Lifecycle.TreeOwner.bind(&linkDesktopControlTree{Control: &linkDesktopControlState{Flags: 8}, LoadByID: func() (bool, error) { return false, nil }}, legacy.TextFromString(id))
	if err != nil {
		t.Fatal(err)
	}
	b.LegacyRendering = func() (bool, error) { return false, nil }
	b.ResolveAdapter = func() error { return nil }
	b.IsPostBack = func(any) (bool, error) { return true, nil }
	l, err := o.Lifecycle.bind(b)
	if err != nil {
		t.Fatal(err)
	}
	l.OnInit = func() error { return nil }
	l.Track = func() error { b.Node.Control.track(); return nil }
	l.OnLoad = func() error { return nil }
	l.ContainsTheme = func(any) (bool, error) { return false, nil }
	r, err := o.bind(l)
	if err != nil {
		t.Fatal(err)
	}
	r.OnPreRender = func() error { return nil }
	r.Unload = func(bool) error { return nil }
	return r
}

func linkDesktopRuntimeTestChildren(parent *linkDesktopControlRuntime, children ...*linkDesktopControlRuntime) {
	parent.Life.Loading.Occasional = true
	parent.Life.Loading.Node.Children = &linkDesktopControlTreeCollection{}
	for _, child := range children {
		parent.Life.Loading.Node.Children.Items = append(parent.Life.Loading.Node.Children.Items, child.Life.Loading.Node)
		child.Life.Loading.Parent = parent.Life.Loading
	}
}

func TestLinkDesktopControlRuntimeIncrementPageLazyAndFinalField(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	a, b, c := linkDesktopRuntimeTestNode(t, o, "a"), linkDesktopRuntimeTestNode(t, o, "b"), linkDesktopRuntimeTestNode(t, o, "c")
	a.Life.PageField, b.Life.PageField = a.Life.Loading, b.Life.Loading
	reads := 0
	c.Life.Loading.GetParent = func() (*linkDesktopControlTreeLoading, error) {
		reads++
		if reads == 1 {
			return a.Life.Loading, nil
		}
		return b.Life.Loading, nil
	}
	page, err := c.Life.page()
	if err != nil || page != b.Life.Loading || c.Life.PageField != page || reads != 2 {
		t.Fatal("fresh parent Page/cache", err, reads)
	}
	c.Life.Loading.GetParent = func() (*linkDesktopControlTreeLoading, error) {
		t.Fatal("cached Page still queried parent")
		return nil, nil
	}
	if page, err = c.Life.page(); err != nil || page != b.Life.Loading {
		t.Fatal("cached Page", err)
	}
	c.Life.PageField = nil
	c.Life.Loading.GetParent = func() (*linkDesktopControlTreeLoading, error) { c.Life.PageField = a.Life.Loading; return nil, nil }
	if page, err = c.Life.page(); err != nil || page != a.Life.Loading {
		t.Fatal("final field must be read after parent guard", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementPageFreshFailure(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, c := linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "c")
	reads := 0
	c.Life.Loading.GetParent = func() (*linkDesktopControlTreeLoading, error) {
		reads++
		if reads == 1 {
			return p.Life.Loading, nil
		}
		return nil, nil
	}
	_, err := c.Life.page()
	var framework *linkDesktopPageFrameworkFailure
	if !errors.As(err, &framework) || framework.Type != "System.NullReferenceException" || c.Life.PageField != nil || reads != 2 {
		t.Fatal("fresh null parent/cached field", err)
	}
	failure := errors.New("parent Page failed")
	c.Life.Loading.GetParent = nil
	c.Life.Loading.Parent = p.Life.Loading
	p.Life.GetPage = func() (any, error) { return nil, failure }
	if _, err = c.Life.page(); !errors.Is(err, failure) || c.Life.PageField != nil {
		t.Fatal("Page failure not cached", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementRareAndOwnerSite(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	r, owner := linkDesktopRuntimeTestNode(t, o, "r"), linkDesktopRuntimeTestNode(t, o, "owner")
	site := &linkDesktopControlRuntimeSite{DesignMode: func() (bool, error) { return true, nil }}
	r.Rare = &linkDesktopControlRuntimeRare{OwnerControl: owner.Life.Loading, Site: &linkDesktopControlRuntimeSite{}}
	if value, err := r.Life.OwnerControl(); err != nil || value != nil {
		t.Fatal("Rare ignored without occasional fields", err)
	}
	r.Life.Loading.Occasional = true
	owner.SiteGetter = func() (*linkDesktopControlRuntimeSite, error) { return site, nil }
	value, err := r.Life.OwnerControl()
	if err != nil || value != owner.Life.Loading {
		t.Fatal("actual owner control", err)
	}
	if got, err := r.site(); err != nil || got != site {
		t.Fatal("owner Site precedes own Site", err)
	}
	state, err := r.Life.RareFields()
	if err != nil || state != &r.Rare.Required {
		t.Fatal("same live rare state", err)
	}
	r.Rare.Required.Required = true
	if !state.Required {
		t.Fatal("RareFields was copied")
	}
}

func TestLinkDesktopControlRuntimeIncrementDesignModeFreshSiteAndCache(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	r, owner := linkDesktopRuntimeTestNode(t, o, "r"), linkDesktopRuntimeTestNode(t, o, "owner")
	r.Life.Loading.Occasional = true
	r.Rare = &linkDesktopControlRuntimeRare{OwnerControl: owner.Life.Loading}
	r.SiteGetter = func() (*linkDesktopControlRuntimeSite, error) {
		t.Fatal("nonvirtual base Site was overridden")
		return nil, nil
	}
	reads := 0
	owner.SiteGetter = func() (*linkDesktopControlRuntimeSite, error) {
		reads++
		return &linkDesktopControlRuntimeSite{DesignMode: func() (bool, error) {
			if reads != 2 {
				t.Fatal("Site was not reread")
			}
			return true, nil
		}}, nil
	}
	value, err := r.designMode()
	if err != nil || !value || reads != 2 || r.Life.Loading.Node.Control.Flags&(65536|131072) != (65536|131072) {
		t.Fatal("design-mode Site/cache", err, reads)
	}
	r.Life.GetPage = func() (any, error) { t.Fatal("cache hit reread Page"); return nil, nil }
	if value, err = r.designMode(); err != nil || !value {
		t.Fatal("cached design mode", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementDesignModePartialFlags(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	r := linkDesktopRuntimeTestNode(t, o, "r")
	r.Life.Loading.Node.Control.Flags |= 65536
	if value, err := r.designMode(); err != nil || !value {
		t.Fatal("no-parent path retains prior true bit", err)
	}
	r.Life.Loading.Node.Control.Flags &^= 131072
	r.Life.PageField = r.Life.Loading
	failure := errors.New("Page design mode failed")
	o.PageDesignMode = func(any) (bool, error) { return false, failure }
	if _, err := r.designMode(); !errors.Is(err, failure) || r.Life.Loading.Node.Control.Flags&131072 != 0 || r.Life.Loading.Node.Control.Flags&65536 == 0 {
		t.Fatal("failed mode must not commit cache flag", err)
	}
	o.PageDesignMode = func(any) (bool, error) { return false, nil }
	if value, err := r.designMode(); err != nil || value || r.Life.Loading.Node.Control.Flags&65536 != 0 {
		t.Fatal("Page false clears bit", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementClearUniqueIDsLiveChildren(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, a, b := linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "a"), linkDesktopRuntimeTestNode(t, o, "b")
	linkDesktopRuntimeTestChildren(p, a, a)
	for _, r := range []*linkDesktopControlRuntime{p, a, b} {
		r.CachedUniqueID = legacy.TextFromString("cached")
		r.UniqueIDPrefix = legacy.TextFromString("prefix")
		r.Life.Loading.Occasional = true
	}
	old := p.Life.Loading.Node.Children
	next := &linkDesktopControlTreeCollection{Items: []*linkDesktopControlTree{a.Life.Loading.Node, b.Life.Loading.Node}}
	countReads := 0
	old.Count = func() (int32, error) { countReads++; return 2, nil }
	old.Item = func(i int32) (*linkDesktopControlTree, error) {
		if i != 0 {
			t.Fatal("collection field was cached")
		}
		p.Life.Loading.Node.Children = next
		return a.Life.Loading.Node, nil
	}
	if err := p.clearUniqueIDs(); err != nil || countReads != 1 || p.CachedUniqueID != nil || a.CachedUniqueID != nil || b.CachedUniqueID != nil || p.UniqueIDPrefix != nil || a.UniqueIDPrefix != nil || b.UniqueIDPrefix != nil {
		t.Fatal("recursive live cache clear", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementSetIDPartialCommit(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, c := linkDesktopRuntimeTestNode(t, o, "old"), linkDesktopRuntimeTestNode(t, o, "c")
	linkDesktopRuntimeTestChildren(p, c)
	p.Life.Loading.Node.Control.Flags &^= 1
	p.Life.Loading.Node.Control.Flags |= 2097152
	p.CachedUniqueID = legacy.TextFromString("cached")
	p.UniqueIDPrefix = legacy.TextFromString("prefix")
	failure := errors.New("Count failed")
	p.Life.Loading.Node.Children.Count = func() (int32, error) { return 0, failure }
	if err := p.setID(legacy.TextFromString("new")); !errors.Is(err, failure) || p.Life.Loading.RawID.String() != "new" || p.CachedUniqueID != nil || p.UniqueIDPrefix != nil || p.Life.Loading.Node.Control.Flags&1 != 0 || p.Life.Loading.Node.Control.Flags&2097152 == 0 {
		t.Fatal("ID before clear failure; flags afterward", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementSetIDEmptyAndNaming(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	n, r := linkDesktopRuntimeTestNode(t, o, "n"), linkDesktopRuntimeTestNode(t, o, "old")
	n.Life.Loading.Occasional = true
	n.Life.Loading.Named = &linkDesktopStateBag{}
	r.Life.Loading.Naming = n.Life.Loading
	r.Life.Loading.Node.Control.Flags |= 2097152
	if err := r.setID(legacy.Text{}); err != nil || r.Life.Loading.RawID != nil || n.Life.Loading.Named != nil || r.Life.Loading.Node.Control.Flags&1 == 0 || r.Life.Loading.Node.Control.Flags&2097152 != 0 {
		t.Fatal("empty ID/native flags/naming invalidation", err)
	}
	n.Life.Loading.Named = &linkDesktopStateBag{}
	if err := r.setID(legacy.TextFromString("next")); err != nil || n.Life.Loading.Named == nil {
		t.Fatal("old null ID does not dirty naming table", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementUniqueIDPageAndNested(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	page, n, r := linkDesktopRuntimeTestNode(t, o, ""), linkDesktopRuntimeTestNode(t, o, "scope"), linkDesktopRuntimeTestNode(t, o, "leaf")
	page.Life.PageField = page.Life.Loading
	page.Life.Loading.Node.Control.Flags |= 128
	n.Life.Loading.Naming = page.Life.Loading
	n.Life.PageField = page.Life.Loading
	n.Life.Loading.Node.Control.Flags |= 128
	r.Life.Loading.Naming = n.Life.Loading
	r.Life.PageField = page.Life.Loading
	if id, err := n.uniqueID(); err != nil || id.String() != "scope" || n.CachedUniqueID.String() != "scope" {
		t.Fatal("direct Page scope", err)
	}
	if id, err := r.uniqueID(); err != nil || id.String() != "scope$leaf" || n.UniqueIDPrefix.String() != "scope$" {
		t.Fatal("nested unique ID", err)
	}
	if id, err := r.clientID(); err != nil || id.String() != "scope_leaf" {
		t.Fatal("client ID", err)
	}
	r.Life.GetPage = func() (any, error) { t.Fatal("cached UniqueID still read Page"); return nil, nil }
	if id, err := r.uniqueID(); err != nil || id.String() != "scope$leaf" {
		t.Fatal("cached UniqueID", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementUniqueIDEmptyPrefixAndFailure(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	n, r := linkDesktopRuntimeTestNode(t, o, "n"), linkDesktopRuntimeTestNode(t, o, "leaf")
	r.Life.Loading.Naming = n.Life.Loading
	n.PrefixGetter = func() (legacy.Text, error) { return legacy.Text{}, nil }
	if id, err := r.uniqueID(); err != nil || id.String() != "leaf" || r.CachedUniqueID != nil {
		t.Fatal("empty prefix returns raw ID without cache", err)
	}
	n.PrefixGetter = func() (legacy.Text, error) { return nil, nil }
	_, err := r.uniqueID()
	var framework *linkDesktopPageFrameworkFailure
	if !errors.As(err, &framework) || framework.Type != "System.NullReferenceException" {
		t.Fatal("null prefix Length", err)
	}
	r.Life.Loading.RawID = nil
	r.Life.Loading.Node.Control.Flags &^= 1
	failure := errors.New("Page failed after generated ID")
	r.Life.GetPage = func() (any, error) { return nil, failure }
	if _, err = r.uniqueID(); !errors.Is(err, failure) || r.Life.Loading.RawID.String() != "ctl00" || n.Life.Loading.NamedID != 1 || r.CachedUniqueID != nil {
		t.Fatal("automatic raw ID commits before Page failure", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementUniquePrefixPartialAndEmpty(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	r := linkDesktopRuntimeTestNode(t, o, "r")
	failure := errors.New("separator failed")
	r.SeparatorGetter = func() (uint16, error) { return 0, failure }
	if _, err := r.uniquePrefix(); !errors.Is(err, failure) || !r.Life.Loading.Occasional || r.UniqueIDPrefix != nil {
		t.Fatal("Occasional commits before prefix failure", err)
	}
	r.UniqueIDGetter = func() (legacy.Text, error) { return nil, nil }
	if prefix, err := r.uniquePrefix(); err != nil || prefix == nil || len(prefix) != 0 || r.UniqueIDPrefix == nil {
		t.Fatal("null UniqueID caches real String.Empty", err)
	}
	r.UniqueIDGetter = func() (legacy.Text, error) { t.Fatal("cached empty prefix reread UniqueID"); return nil, nil }
	if prefix, err := r.uniquePrefix(); err != nil || prefix == nil {
		t.Fatal("empty-prefix cache", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementClientIDFreshSeparators(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	r := linkDesktopRuntimeTestNode(t, o, "r")
	r.UniqueIDGetter = func() (legacy.Text, error) { return legacy.Text{65, '$', 66, ':', 0xD800}, nil }
	reads := 0
	r.SeparatorGetter = func() (uint16, error) {
		reads++
		if reads == 1 {
			return '$', nil
		}
		return ':', nil
	}
	id, err := r.clientID()
	if err != nil || reads != 2 || !reflect.DeepEqual(id, legacy.Text{65, '$', 66, '_', 0xD800}) {
		t.Fatal("fresh separator/UTF16 Replace", err, id)
	}
	r.UniqueIDGetter = func() (legacy.Text, error) { return nil, nil }
	r.SeparatorGetter = func() (uint16, error) { t.Fatal("null UniqueID must skip separator"); return 0, nil }
	if id, err = r.clientID(); err != nil || id != nil {
		t.Fatal("null client ID", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementSeparatorFreshPages(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	r := linkDesktopRuntimeTestNode(t, o, "r")
	p1, p2 := new(int), new(int)
	reads := 0
	r.Life.GetPage = func() (any, error) {
		reads++
		if reads == 1 {
			return p1, nil
		}
		return p2, nil
	}
	o.PageSeparator = func(p any) (uint16, error) {
		if p != p2 {
			t.Fatal("separator Page was cached")
		}
		return ':', nil
	}
	if value, err := r.separatorValue(); err != nil || value != ':' || reads != 2 {
		t.Fatal("separator page order", err)
	}
	r.Life.GetPage = func() (any, error) { return nil, nil }
	o.ConfigSeparator = nil
	if _, err := r.separatorValue(); err == nil {
		t.Fatal("missing config must remain pending")
	}
}

func TestLinkDesktopControlRuntimeIncrementVisibilityAncestorAndDesign(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, r := linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "r")
	r.Life.Loading.Parent = p.Life.Loading
	p.Life.Loading.Node.Control.Flags |= 16
	r.Life.Loading.Node.Control.Flags |= 131072
	if visible, err := r.visible(); err != nil || visible {
		t.Fatal("ancestor invisibility", err)
	}
	r.Life.Loading.Node.Control.Flags |= 65536
	if visible, err := r.visible(); err != nil || !visible {
		t.Fatal("design mode bypasses invisible parent", err)
	}
	r.Life.Loading.Node.Control.Flags |= 16
	if visible, err := r.visible(); err != nil || visible {
		t.Fatal("own invisible bit still applies in design mode", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementPreRenderInvisible(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, c := linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "c")
	linkDesktopRuntimeTestChildren(p, c)
	p.VisibleGetter = func() (bool, error) { return false, nil }
	p.EnsureChildren = func() error { t.Fatal("invisible control created children"); return nil }
	p.OnPreRender = func() error { t.Fatal("invisible control event"); return nil }
	if err := p.preRender(); err != nil || p.Life.Loading.Node.Control.State != 6 || p.Life.Loading.Node.Control.Flags&16 == 0 || c.Life.Loading.Node.Control.State != 0 {
		t.Fatal("invisible PreRender short circuit", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementPreRenderSameTreeOrder(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, c := linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "c")
	linkDesktopRuntimeTestChildren(p, c)
	p.Life.PageField = p.Life.Loading
	var order []string
	p.OnPreRender = func() error { order = append(order, "parent"); return nil }
	c.OnPreRender = func() error {
		if p.Life.Loading.Node.Control.State != 0 || o.Lifecycle.ReadOnly[p.Life.Loading.Node.Children] == nil {
			t.Fatal("parent state committed too early")
		}
		order = append(order, "child")
		return nil
	}
	if err := p.Life.PreRender(); err != nil || !reflect.DeepEqual(order, []string{"parent", "child"}) || p.Life.Loading.Node.Control.State != 6 || c.Life.Loading.Node.Control.State != 6 || o.Lifecycle.ReadOnly[p.Life.Loading.Node.Children] != nil {
		t.Fatal("same runtime tree PreRender", err, order)
	}
}

func TestLinkDesktopControlRuntimeIncrementPreRenderLiveCollectionFailure(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, a := linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "a")
	linkDesktopRuntimeTestChildren(p, a, a)
	p.Life.PageField = p.Life.Loading
	old := p.Life.Loading.Node.Children
	a.OnPreRender = func() error { p.Life.Loading.Node.Children = &linkDesktopControlTreeCollection{}; return nil }
	err := p.preRender()
	var framework *linkDesktopPageFrameworkFailure
	if !errors.As(err, &framework) || framework.Type != "System.ArgumentOutOfRangeException" || p.Life.Loading.Node.Control.State != 0 || a.Life.Loading.Node.Control.State != 6 || o.Lifecycle.ReadOnly[old] == nil {
		t.Fatal("captured Count/live field/failure lock", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementPreRenderCreationAndAdapter(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	r := linkDesktopRuntimeTestNode(t, o, "r")
	r.Life.Loading.Node.Control.Flags &^= 8
	r.Life.Loading.Node.Control.Flags |= 16
	r.VisibleGetter = func() (bool, error) { return true, nil }
	var order []string
	r.Life.Loading.ResolveAdapter = func() error {
		order = append(order, "resolve")
		r.Life.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
		return nil
	}
	r.Life.Loading.AdapterCreateChildren = func() error {
		if r.Life.Loading.Node.Control.Flags&16 != 0 || r.Life.Loading.Node.Control.Flags&256 == 0 {
			t.Fatal("visibility/creation flags")
		}
		order = append(order, "create")
		return nil
	}
	r.OnPreRender = func() error { t.Fatal("adapter ignored"); return nil }
	r.AdapterOnPreRender = func() error { order = append(order, "adapter"); return nil }
	if err := r.preRender(); err != nil || !reflect.DeepEqual(order, []string{"resolve", "create", "adapter"}) || r.Life.Loading.Node.Control.State != 6 || r.Life.Loading.Node.Control.Flags&256 != 0 || r.Life.Loading.Node.Control.Flags&8 == 0 {
		t.Fatal("actual ensure/adapter path", err, order)
	}
}

func TestLinkDesktopControlRuntimeIncrementRemovedControlOrdering(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	n, p, c := linkDesktopRuntimeTestNode(t, o, "n"), linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "c")
	n.Life.Loading.Occasional = true
	n.Life.Loading.Named = &linkDesktopStateBag{}
	p.Life.Loading.Naming = n.Life.Loading
	c.Life.Loading.Parent = p.Life.Loading
	c.Life.Loading.Naming = n.Life.Loading
	c.Life.PageField = p.Life.Loading
	c.Life.Loading.Node.Control.Flags |= 2048 | 131072
	c.CachedUniqueID = legacy.TextFromString("cache")
	c.UniqueIDPrefix = legacy.TextFromString("prefix")
	c.Life.Loading.Occasional = true
	c.TemplateControl = new(int)
	directory := new(int)
	c.TemplateSourceDirectory = directory
	c.IsTemplateControl = true
	c.Unload = func(dispose bool) error {
		if dispose || n.Life.Loading.Named != nil || c.Life.Loading.Parent != p.Life.Loading || c.Life.PageField == nil {
			t.Fatal("dirty before Unload, links clear afterward")
		}
		return nil
	}
	if err := p.removedControl(c); err != nil || c.Life.Loading.Parent != nil || c.Life.PageField != nil || c.Life.Loading.Naming != nil || c.TemplateControl != nil || c.TemplateSourceDirectory != directory || c.CachedUniqueID != nil || c.UniqueIDPrefix != nil || c.Life.Loading.Node.Control.Flags&2048 != 0 || c.Life.Loading.Node.Control.Flags&131072 == 0 {
		t.Fatal("RemovedControl fields/type/flags", err)
	}
	c.IsTemplateControl = false
	c.Unload = func(bool) error { return nil }
	if err := p.removedControl(c); err != nil || c.TemplateSourceDirectory != nil {
		t.Fatal("ordinary Control clears source directory", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementRemovedControlFailurePartial(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, c, n := linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "c"), linkDesktopRuntimeTestNode(t, o, "n")
	p.Life.Loading.Naming = n.Life.Loading
	n.Life.Loading.Occasional = true
	n.Life.Loading.Named = &linkDesktopStateBag{}
	c.Life.Loading.Parent = p.Life.Loading
	failure := errors.New("unload failed")
	c.Unload = func(bool) error { return failure }
	if err := p.removedControl(c); !errors.Is(err, failure) || n.Life.Loading.Named != nil || c.Life.Loading.Parent != p.Life.Loading {
		t.Fatal("Unload failure retains earlier dirty effect", err)
	}
	c.Life.Loading.Occasional = true
	c.Rare = &linkDesktopControlRuntimeRare{OwnerControl: p.Life.Loading}
	n.Life.Loading.Named = &linkDesktopStateBag{}
	err := p.removedControl(c)
	var framework *linkDesktopPageFrameworkFailure
	if !errors.As(err, &framework) || framework.Type != "System.InvalidOperationException" || n.Life.Loading.Named == nil {
		t.Fatal("OwnerControl guard precedes dirty/unload", err)
	}
}

func TestLinkDesktopControlRuntimeIncrementAddedThroughActualPreRender(t *testing.T) {
	o := linkDesktopRuntimeTestOwner()
	p, c := linkDesktopRuntimeTestNode(t, o, "p"), linkDesktopRuntimeTestNode(t, o, "c")
	p.Life.PageField = p.Life.Loading
	p.Life.Loading.Node.Control.State = 6
	p.Life.Loading.Node.Control.Flags |= 128
	if err := p.Life.Loading.delay(int32(1), linkDesktopTreeLoadTestState("saved")); err != nil {
		t.Fatal(err)
	}
	c.Life.Loading.LoadSelf = c.Life.Loading.Node.Control.load
	c.OnPreRender = func() error {
		value, err := c.Life.Loading.Node.Control.Bag.get(legacy.TextFromString("Text"))
		if err != nil || value.(legacy.Text).String() != "saved" || c.Life.Loading.Node.Control.State != 5 || c.Life.PageField != p.Life.Loading {
			t.Fatal("actual Page/load/PreRender owner", err)
		}
		return nil
	}
	if err := p.Life.addedControl(c.Life, 1); err != nil || c.Life.Loading.Node.Control.State != 6 || len(p.Life.Loading.Delayed.Items) != 0 {
		t.Fatal("same-owner Init -> deferred load -> Load -> actual PreRender", err)
	}
}
