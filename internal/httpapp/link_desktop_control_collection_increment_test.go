package httpapp

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopCollectionTestNode(t *testing.T, o *linkDesktopControlUnloadOwner, id string) *linkDesktopControlUnload {
	t.Helper()
	r := linkDesktopRuntimeTestNode(t, o.Runtime, id)
	r.Unload = nil
	u, err := o.bind(r)
	if err != nil {
		t.Fatal(err)
	}
	u.OnUnload = func() error { return nil }
	u.Reloadable = func() (bool, error) { return false, nil }
	return u
}

func linkDesktopCollectionTestOwner() *linkDesktopControlUnloadOwner {
	return &linkDesktopControlUnloadOwner{Runtime: linkDesktopRuntimeTestOwner(), Requires: func(any, *linkDesktopControlRuntime) (bool, error) { return false, nil }}
}

func linkDesktopCollectionTestCollection(t *testing.T, owner *linkDesktopControlRuntime) *linkDesktopControlCollectionState {
	t.Helper()
	c, err := newLinkDesktopControlCollectionDefault(owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.attach(); err != nil {
		t.Fatal(err)
	}
	c.Equals = func(a, b *linkDesktopControlTree) (bool, error) { return a == b, nil }
	return c
}

func linkDesktopCollectionTestFailure(t *testing.T, err error, typ string) {
	t.Helper()
	var framework *linkDesktopPageFrameworkFailure
	if !errors.As(err, &framework) || framework.Type != "System."+typ {
		t.Fatal("framework failure", typ, err)
	}
}

func TestLinkDesktopControlCollectionIncrementConstructorAndView(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p := linkDesktopCollectionTestNode(t, o, "p")
	_, err := newLinkDesktopControlCollectionDefault(nil)
	linkDesktopCollectionTestFailure(t, err, "ArgumentNullException")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	if c.DefaultCapacity != 5 || c.GrowthFactor != 4 || c.Buffer != nil || c.Size != 0 || c.Version != 0 || p.Runtime.Life.Loading.Node.Children != c.Collection {
		t.Fatal("native constructor/default/attachment")
	}
	count, err := linkDesktopControlCollectionCount(c.Collection)
	if err != nil || count != 0 {
		t.Fatal("real Count", err)
	}
	other, err := newLinkDesktopControlCollectionDefault(p.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.attach(); err == nil || p.Runtime.Life.Loading.Node.Children != c.Collection {
		t.Fatal("another collection overwrote actual owner")
	}
}

func TestLinkDesktopControlCollectionIncrementAppendGrowth(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p := linkDesktopCollectionTestNode(t, o, "p")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	for i := 0; i < 6; i++ {
		child := linkDesktopCollectionTestNode(t, o, "child")
		if err := c.add(child.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
		if child.Runtime.Life.Loading.Parent != p.Runtime.Life.Loading {
			t.Fatal("AddedControl did not bind actual parent")
		}
	}
	if c.Size != 6 || c.Version != 6 || len(c.Buffer) != 20 || len(c.Collection.Items) != 6 {
		t.Fatal("native 5 ->20 growth/size/version")
	}
	count, err := c.Collection.Count()
	if err != nil || count != 6 {
		t.Fatal("Count not live", err)
	}
	for i := int32(0); i < 6; i++ {
		node, err := c.Collection.at(i)
		if err != nil || node != c.Buffer[i] {
			t.Fatal("live Item", err)
		}
	}
	for _, node := range c.Buffer[6:] {
		if node != nil {
			t.Fatal("new capacity not zero initialized")
		}
	}
}

func TestLinkDesktopControlCollectionIncrementAddedFailureCommit(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	failure := errors.New("AddedControl failed")
	c.Added = func(node *linkDesktopControlTree, index int32) error {
		if node != x.Runtime.Life.Loading.Node || index != 0 || c.Size != 1 || c.Version != 1 || c.Buffer[0] != node {
			t.Fatal("array/size/version must commit before AddedControl")
		}
		return failure
	}
	if err := c.add(x.Runtime.Life.Loading.Node); !errors.Is(err, failure) || c.Size != 1 || c.Version != 1 || len(c.Buffer) != 5 {
		t.Fatal("AddedControl failure rolled back collection", err)
	}
	nullOwner, err := newLinkDesktopControlCollectionDefault(p.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	nullOwner.Owner = nil
	linkDesktopCollectionTestFailure(t, nullOwner.add(x.Runtime.Life.Loading.Node), "NullReferenceException")
	if nullOwner.Size != 1 || nullOwner.Version != 1 {
		t.Fatal("owner field is read only after collection commits")
	}
}

func TestLinkDesktopControlCollectionIncrementInsertAndShift(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, a, b, x, y := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "a"), linkDesktopCollectionTestNode(t, o, "b"), linkDesktopCollectionTestNode(t, o, "x"), linkDesktopCollectionTestNode(t, o, "y")
	c, err := newLinkDesktopControlCollection(p.Runtime, 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	c.Added = func(*linkDesktopControlTree, int32) error { return nil }
	for _, child := range []*linkDesktopControlUnload{a, b} {
		if err := c.add(child.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.addAt(1, x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	if err := c.addAt(0, y.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	want := []*linkDesktopControlTree{y.Runtime.Life.Loading.Node, a.Runtime.Life.Loading.Node, x.Runtime.Life.Loading.Node, b.Runtime.Life.Loading.Node}
	if c.Size != 4 || c.Version != 4 || len(c.Buffer) != 8 || !reflect.DeepEqual(c.Buffer[:4], want) {
		t.Fatal("grow/copy/in-place overlap", c.Buffer)
	}
}

func TestLinkDesktopControlCollectionIncrementGuardOrdering(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	_, err := o.Runtime.Lifecycle.setReadOnly(c.Collection, legacy.Text{})
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopCollectionTestFailure(t, c.add(nil), "ArgumentNullException")
	linkDesktopCollectionTestFailure(t, c.add(x.Runtime.Life.Loading.Node), "Web.HttpException")
	linkDesktopCollectionTestFailure(t, c.addAt(4, nil), "ArgumentNullException")
	linkDesktopCollectionTestFailure(t, c.addAt(4, x.Runtime.Life.Loading.Node), "ArgumentOutOfRangeException")
	linkDesktopCollectionTestFailure(t, c.removeAt(4), "Web.HttpException")
	if c.Buffer != nil || c.Size != 0 || c.Version != 0 {
		t.Fatal("guard mutated storage")
	}
}

func TestLinkDesktopControlCollectionIncrementZeroAndCopyFailure(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x, y := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x"), linkDesktopCollectionTestNode(t, o, "y")
	zero, err := newLinkDesktopControlCollection(p.Runtime, 0, 4)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopCollectionTestFailure(t, zero.add(x.Runtime.Life.Loading.Node), "IndexOutOfRangeException")
	if zero.Buffer == nil || len(zero.Buffer) != 0 || zero.Size != 0 || zero.Version != 0 {
		t.Fatal("zero array must commit before store failure")
	}
	c, err := newLinkDesktopControlCollection(p.Runtime, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	c.Added = func(*linkDesktopControlTree, int32) error { return nil }
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	old := c.Buffer
	linkDesktopCollectionTestFailure(t, c.add(y.Runtime.Life.Loading.Node), "ArgumentException")
	if len(c.Buffer) != 1 || &old[0] != &c.Buffer[0] || c.Size != 1 || c.Version != 1 || c.Buffer[0] != x.Runtime.Life.Loading.Node {
		t.Fatal("growth Copy failed before array-field replacement")
	}
}

func TestLinkDesktopControlCollectionIncrementArithmeticAndVersion(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c, err := newLinkDesktopControlCollection(p.Runtime, 1, -1)
	if err != nil {
		t.Fatal(err)
	}
	c.Added = func(*linkDesktopControlTree, int32) error { return nil }
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	linkDesktopCollectionTestFailure(t, c.add(x.Runtime.Life.Loading.Node), "OverflowException")
	if c.Size != 1 || c.Version != 1 || len(c.Buffer) != 1 {
		t.Fatal("negative growth overflow changed fields")
	}
	c.GrowthFactor = 4
	c.Version = 1<<31 - 1
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil || c.Version != -1<<31 || c.Size != 2 {
		t.Fatal("unchecked Int32 version wrap", err)
	}
}

func TestLinkDesktopControlCollectionIncrementIndexOfLiveEquality(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, a, b, target := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "a"), linkDesktopCollectionTestNode(t, o, "b"), linkDesktopCollectionTestNode(t, o, "target")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	c.Buffer = []*linkDesktopControlTree{a.Runtime.Life.Loading.Node, b.Runtime.Life.Loading.Node}
	c.Size = 2
	old := c.Buffer
	calls := 0
	c.Equals = func(item, value *linkDesktopControlTree) (bool, error) {
		calls++
		if calls == 1 {
			old[1] = target.Runtime.Life.Loading.Node
			c.Buffer = []*linkDesktopControlTree{}
			c.Size = 0
		}
		return item == value, nil
	}
	index, err := c.indexOf(target.Runtime.Life.Loading.Node)
	if err != nil || index != 1 || calls != 2 {
		t.Fatal("Array.IndexOf captures array/count but reads items live", err, index, calls)
	}
}

func TestLinkDesktopControlCollectionIncrementNullAndPendingEquality(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	c.Buffer = []*linkDesktopControlTree{nil, x.Runtime.Life.Loading.Node}
	c.Size = 2
	c.Equals = nil
	if index, err := c.indexOf(nil); err != nil || index != 0 {
		t.Fatal("null equality does not call Object.Equals", err)
	}
	if _, err := c.indexOf(x.Runtime.Life.Loading.Node); err == nil {
		t.Fatal("missing generic equality was silently pointer equality")
	}
	c.Equals = func(*linkDesktopControlTree, *linkDesktopControlTree) (bool, error) { return false, nil }
	_, err := o.Runtime.Lifecycle.setReadOnly(c.Collection, legacy.TextFromString("locked"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.remove(x.Runtime.Life.Loading.Node); err != nil || c.Size != 2 {
		t.Fatal("not-found Remove bypasses read-only guard", err)
	}
}

func TestLinkDesktopControlCollectionIncrementRemoveCommitBeforeEvent(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, a, b, d := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "a"), linkDesktopCollectionTestNode(t, o, "b"), linkDesktopCollectionTestNode(t, o, "d")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	c.Buffer = []*linkDesktopControlTree{a.Runtime.Life.Loading.Node, b.Runtime.Life.Loading.Node, d.Runtime.Life.Loading.Node}
	c.Size = 3
	c.Version = 3
	failure := errors.New("RemovedControl failed")
	c.Removed = func(child *linkDesktopControlTree) error {
		if child != b.Runtime.Life.Loading.Node || c.Size != 2 || c.Version != 4 || c.Buffer[1] != d.Runtime.Life.Loading.Node || c.Buffer[2] != nil {
			t.Fatal("remove shift/clear/version before event")
		}
		return failure
	}
	if err := c.removeAt(1); !errors.Is(err, failure) || c.Size != 2 || c.Version != 4 {
		t.Fatal("RemovedControl failure rolled back fields", err)
	}
}

func TestLinkDesktopControlCollectionIncrementDispatchBoundaries(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	failure := errors.New("virtual Add")
	c.AddOverride = func(node *linkDesktopControlTree) error {
		if node != nil {
			t.Fatal("AddAt(-1) child value")
		}
		return failure
	}
	if err := c.addAt(-1, nil); !errors.Is(err, failure) {
		t.Fatal("-1 delegates before AddAt guards", err)
	}
	c.IndexOfOverride = func(*linkDesktopControlTree) (int32, error) { return 9, nil }
	c.RemoveAtOverride = func(index int32) error {
		if index != 9 {
			t.Fatal("IndexOf result was narrowed")
		}
		return nil
	}
	if err := c.remove(x.Runtime.Life.Loading.Node); err != nil || c.Size != 0 {
		t.Fatal("Remove dispatch boundary", err)
	}
}

func TestLinkDesktopControlCollectionIncrementMoveAndDelayedIndex(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	p.Runtime.Life.PageField = p.Runtime.Life.Loading
	p.Runtime.Life.Loading.Node.Control.State = 5
	x.Runtime.Life.RemoveFromParent = func(parent *linkDesktopControlTreeLoading) error {
		if parent != p.Runtime.Life.Loading {
			t.Fatal("old parent identity")
		}
		return c.remove(x.Runtime.Life.Loading.Node)
	}
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	if err := p.Runtime.Life.Loading.delay(int32(1), linkDesktopTreeLoadTestState("moved")); err != nil {
		t.Fatal(err)
	}
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	text, err := x.Runtime.Life.Loading.Node.Control.Bag.get(legacy.TextFromString("Text"))
	if err != nil || text.(legacy.Text).String() != "moved" || c.Size != 1 || c.Version != 3 || c.Buffer[0] != x.Runtime.Life.Loading.Node || c.Buffer[1] != nil || x.Runtime.Life.Loading.Parent != p.Runtime.Life.Loading || x.Runtime.Life.Loading.Node.Control.State != 5 || len(p.Runtime.Life.Loading.Delayed.Items) != 0 {
		t.Fatal("same-collection move uses captured Add index after actual removal", err)
	}
}

func TestLinkDesktopControlCollectionIncrementUnloadRegistrationAndAutoID(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	u := linkDesktopCollectionTestNode(t, o, "auto")
	r := u.Runtime
	r.Life.PageField = r.Life.Loading
	r.Life.Loading.Node.Control.State = 5
	r.Life.Loading.Node.Control.Flags |= 2097152
	var order []string
	o.Requires = func(page any, control *linkDesktopControlRuntime) (bool, error) {
		if page != r.Life.Loading || control != r || r.Life.Loading.RawID.String() != "auto" {
			t.Fatal("Page/local Control before autoID clearing")
		}
		order = append(order, "requires")
		return true, nil
	}
	o.Unregister = func(page any, control *linkDesktopControlRuntime) error {
		if page != r.Life.Loading || control != r || r.Rare != nil {
			t.Fatal("unregister before rare allocation")
		}
		order = append(order, "unregister")
		return nil
	}
	u.OnUnload = func() error {
		if r.Life.Loading.RawID != nil || r.Life.Loading.Node.Control.Flags&2097152 != 0 || r.Rare == nil || !r.Rare.Required.Required || r.Life.Loading.Node.Control.State != 5 {
			t.Fatal("autoID/rare commits before event")
		}
		order = append(order, "event")
		return nil
	}
	if err := r.Unload(false); err != nil || !reflect.DeepEqual(order, []string{"requires", "unregister", "event"}) || r.Life.Loading.Node.Control.State != 0 {
		t.Fatal("real unload phase ordering", err, order)
	}
}

func TestLinkDesktopControlCollectionIncrementUnloadChildrenDispose(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	p.Runtime.Life.Loading.Node.Control.State = 5
	x.Runtime.Life.Loading.Node.Control.State = 5
	var order []string
	x.OnUnload = func() error {
		linkDesktopCollectionTestFailure(t, c.add(x.Runtime.Life.Loading.Node), "Web.HttpException")
		order = append(order, "child-event")
		return nil
	}
	x.Dispose = func() error { order = append(order, "child-dispose"); return nil }
	p.OnUnload = func() error {
		if o.Runtime.Lifecycle.ReadOnly[c.Collection] != nil || x.Runtime.Life.Loading.Node.Control.State != 0 {
			t.Fatal("normal lock restoration/child reset")
		}
		order = append(order, "parent-event")
		return nil
	}
	p.Dispose = func() error { order = append(order, "parent-dispose"); return nil }
	if err := p.Runtime.Unload(true); err != nil || !reflect.DeepEqual(order, []string{"child-event", "child-dispose", "parent-event", "parent-dispose"}) || p.Runtime.Life.Loading.Node.Control.State != 0 || c.Size != 1 || c.Version != 1 {
		t.Fatal("child-first unload/dispose without collection deletion", err, order)
	}
}

func TestLinkDesktopControlCollectionIncrementUnloadFailurePartial(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*linkDesktopControlUnload{p, x} {
		u.Runtime.Life.Loading.Node.Control.State = 5
		u.Runtime.Life.Loading.Node.Control.Flags |= 2097152
	}
	failure := errors.New("child OnUnload failed")
	x.OnUnload = func() error { return failure }
	p.OnUnload = func() error { t.Fatal("parent event after failed child"); return nil }
	if err := p.Runtime.Unload(false); !errors.Is(err, failure) || o.Runtime.Lifecycle.ReadOnly[c.Collection] == nil || p.Runtime.Life.Loading.RawID != nil || x.Runtime.Life.Loading.RawID != nil || p.Runtime.Life.Loading.Node.Control.State != 5 || x.Runtime.Life.Loading.Node.Control.State != 5 {
		t.Fatal("unload no finally/state rollback", err)
	}
}

func TestLinkDesktopControlCollectionIncrementUnloadLiveCollection(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x, y := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x"), linkDesktopCollectionTestNode(t, o, "y")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	for _, u := range []*linkDesktopControlUnload{x, y} {
		if err := c.add(u.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
	}
	p.Runtime.Life.Loading.Node.Control.State = 5
	x.Runtime.Life.Loading.Node.Control.State = 5
	x.OnUnload = func() error { p.Runtime.Life.Loading.Node.Children = &linkDesktopControlTreeCollection{}; return nil }
	err := p.Runtime.Unload(false)
	linkDesktopCollectionTestFailure(t, err, "ArgumentOutOfRangeException")
	if x.Runtime.Life.Loading.Node.Control.State != 0 || p.Runtime.Life.Loading.Node.Control.State != 5 || o.Runtime.Lifecycle.ReadOnly[c.Collection] == nil {
		t.Fatal("captured count/live collection after unload")
	}
}

func TestLinkDesktopControlCollectionIncrementUnloadDisposeReloadable(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	x, y := linkDesktopCollectionTestNode(t, o, "x"), linkDesktopCollectionTestNode(t, o, "y")
	x.Runtime.Life.Loading.Node.Control.State = 6
	failure := errors.New("Dispose failed")
	x.Dispose = func() error { return failure }
	x.Reloadable = func() (bool, error) { t.Fatal("Reloadable after failed Dispose"); return false, nil }
	if err := x.Runtime.Unload(true); !errors.Is(err, failure) || x.Runtime.Life.Loading.Node.Control.State != 6 {
		t.Fatal("Dispose failure before state reset", err)
	}
	y.Runtime.Life.Loading.Node.Control.State = 6
	y.Reloadable = func() (bool, error) { return true, nil }
	if err := y.Runtime.Unload(false); err != nil || y.Runtime.Life.Loading.Node.Control.State != 6 {
		t.Fatal("reloadable keeps state", err)
	}
}

func TestLinkDesktopControlCollectionIncrementUnloadAdapterFreshness(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	var order []string
	x.OnUnload = func() error {
		p.Runtime.Life.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
		order = append(order, "child")
		return nil
	}
	p.OnUnload = func() error { t.Fatal("stale parent adapter decision"); return nil }
	p.AdapterOnUnload = func() error { order = append(order, "adapter"); return nil }
	if err := p.Runtime.Unload(false); err != nil || !reflect.DeepEqual(order, []string{"child", "adapter"}) {
		t.Fatal("fresh adapter after child unload", err, order)
	}
}

func TestLinkDesktopControlCollectionIncrementActualStateSave(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	p, x := linkDesktopCollectionTestNode(t, o, "p"), linkDesktopCollectionTestNode(t, o, "x")
	c := linkDesktopCollectionTestCollection(t, p.Runtime)
	p.Runtime.Life.Loading.Node.Control.State = 4
	p.Runtime.Life.PageField = p.Runtime.Life.Loading
	if err := p.Runtime.Life.Loading.delay(int32(0), linkDesktopTreeLoadTestState("saved")); err != nil {
		t.Fatal(err)
	}
	if err := c.add(x.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	state, err := p.Runtime.Life.Loading.Node.saveViewStateRecursive()
	if err != nil {
		t.Fatal(err)
	}
	children := state.(*linkDesktopStatePair).Second.(*linkDesktopStateList)
	leaf := children.Items[1].(*linkDesktopStatePair).First.(*linkDesktopStateList)
	if len(children.Items) != 2 || children.Items[0] != int32(0) || leaf.Items[1].(legacy.Text).String() != "saved" || x.Runtime.Life.Loading.Node.Control.State != 4 || c.Size != 1 || c.Version != 1 {
		t.Fatal("actual collection -> Init -> delayed load -> same StateBag -> recursive save")
	}
}

func TestLinkDesktopControlCollectionIncrementOmittedProviders(t *testing.T) {
	o := linkDesktopCollectionTestOwner()
	u := linkDesktopCollectionTestNode(t, o, "u")
	u.Runtime.Life.PageField = u.Runtime.Life.Loading
	o.Requires = nil
	u.Runtime.Life.Loading.Node.Control.Flags |= 2097152
	if err := u.Runtime.Unload(false); err == nil || u.Runtime.Life.Loading.RawID == nil {
		t.Fatal("missing Page service must not advance to autoID clearing")
	}
	u.Runtime.Life.PageField = nil
	u.Reloadable = nil
	if err := u.Runtime.Unload(false); err == nil || u.Runtime.Life.Loading.RawID != nil {
		t.Fatal("missing type service remains visible after earlier autoID commit")
	}
	if _, err := o.bind(u.Runtime); err == nil {
		t.Fatal("duplicate unload owner")
	}
	other := linkDesktopCollectionTestOwner()
	if _, err := other.bind(u.Runtime); err == nil {
		t.Fatal("cross-runtime unload owner")
	}
}
