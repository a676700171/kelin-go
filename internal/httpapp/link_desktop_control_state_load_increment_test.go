package httpapp

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopControlStateLoadTestOwner(t *testing.T) *linkDesktopControlStateLoadOwner {
	t.Helper()
	o, err := newLinkDesktopControlStateLoadOwner(linkDesktopPageServicesTestOwner(t))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func linkDesktopControlStateLoadTestPage(t *testing.T, o *linkDesktopControlStateLoadOwner) *linkDesktopControlStateLoadPage {
	t.Helper()
	p, err := o.bindPage(linkDesktopPageServicesTestPage(t, o.Services))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func linkDesktopControlStateLoadTestControl(t *testing.T, o *linkDesktopControlStateLoadOwner, id string) *linkDesktopControlStateLoad {
	t.Helper()
	l, err := o.bind(linkDesktopPageServicesTestControl(t, o.Services, id, false), false)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func linkDesktopControlStateLoadTestKeys(values ...any) *linkDesktopControlStateKeyEnumerator {
	i := -1
	return &linkDesktopControlStateKeyEnumerator{MoveNext: func() (bool, error) { i++; return i < len(values), nil }, Current: func() (any, error) { return values[i], nil }}
}

func TestLinkDesktopControlStateLoadIncrementOwnerBoundaries(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	if _, err := o.bind(l.Control, false); err == nil {
		t.Fatal("duplicate control-state binding")
	}
	p := linkDesktopControlStateLoadTestPage(t, o)
	if _, err := o.bindPage(p.Page); err == nil {
		t.Fatal("duplicate Page control-state binding")
	}
	other := linkDesktopControlStateLoadTestOwner(t)
	foreign := linkDesktopControlStateLoadTestControl(t, other, "y")
	if _, err := o.bind(foreign.Control, false); err == nil {
		t.Fatal("foreign service owner")
	}
	if _, err := newLinkDesktopControlStateLoadOwner(nil); err == nil {
		t.Fatal("missing owner")
	}
}

func TestLinkDesktopControlStateLoadIncrementNullAndFlag(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	l.Control.Runtime.Life.GetPage = func() (any, error) { t.Fatal("Page getter after null pair"); return nil, nil }
	if err := l.load((*linkDesktopStatePair)(nil)); err != nil || l.Control.Runtime.Life.Loading.Node.Control.Flags&1048576 == 0 {
		t.Fatal("typed-null Pair commits loaded flag only", err)
	}
	if err := l.load(int32(123)); err != nil {
		t.Fatal("already-loaded flag must precede even invalid cast", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementBadCastPartial(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	linkDesktopCollectionTestFailure(t, l.load(&linkDesktopStateList{}), "InvalidCastException")
	if l.Control.Runtime.Life.Loading.Node.Control.Flags&1048576 == 0 {
		t.Fatal("flag rolled back after cast")
	}
	l.LoadSelf = func(any) error { t.Fatal("load after failed cast already committed flag"); return nil }
	if err := l.load(&linkDesktopStatePair{First: int32(1)}); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopControlStateLoadIncrementDetachedBase(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	l.BaseControl = true
	adapter := &linkDesktopControlTreeAdapter{}
	l.Control.Runtime.Life.Loading.Node.Adapter = adapter
	l.BaseAdapters[adapter] = true
	if err := l.load(&linkDesktopStatePair{First: int32(1), Second: int32(2)}); err != nil {
		t.Fatal("declared original base methods are no-ops even without Page", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementFreshAdapter(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	old, fresh := &linkDesktopControlTreeAdapter{}, &linkDesktopControlTreeAdapter{}
	l.Control.Runtime.Life.Loading.Node.Adapter = old
	pair := &linkDesktopStatePair{First: int32(1), Second: int32(2)}
	var calls []string
	l.LoadSelf = func(value any) error {
		if value != int32(1) {
			t.Fatal(value)
		}
		l.Control.Runtime.Life.Loading.Node.Adapter = fresh
		pair.Second = int32(3)
		calls = append(calls, "self")
		return nil
	}
	l.LoadAdapter = func(adapter *linkDesktopControlTreeAdapter, value any) error {
		if adapter != fresh || value != int32(3) {
			t.Fatal("stale adapter/Second")
		}
		calls = append(calls, "adapter")
		return nil
	}
	if err := l.load(pair); err != nil || !reflect.DeepEqual(calls, []string{"self", "adapter"}) {
		t.Fatal("self then fresh adapter/Pair.Second", err, calls)
	}
}

func TestLinkDesktopControlStateLoadIncrementHookFailure(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	failure := errors.New("LoadControlState failed")
	l.Control.Runtime.Life.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
	l.LoadSelf = func(any) error { return failure }
	l.LoadAdapter = func(*linkDesktopControlTreeAdapter, any) error { t.Fatal("adapter after self failure"); return nil }
	if err := l.load(&linkDesktopStatePair{First: true, Second: true}); !errors.Is(err, failure) || l.Control.Runtime.Life.Loading.Node.Control.Flags&1048576 == 0 {
		t.Fatal("load failure preserves flag and skips adapter", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementDerivedBoundary(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	if err := l.load(&linkDesktopStatePair{First: int32(1)}); err == nil {
		t.Fatal("derived self became fake no-op")
	}
	m := linkDesktopControlStateLoadTestControl(t, o, "y")
	m.Control.Runtime.Life.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
	if err := m.load(&linkDesktopStatePair{Second: int32(1)}); err == nil {
		t.Fatal("derived adapter became fake no-op")
	}
}

func TestLinkDesktopControlStateLoadIncrementDescendentFreshParent(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	a, b, c := linkDesktopControlStateLoadTestControl(t, o, "a"), linkDesktopControlStateLoadTestControl(t, o, "b"), linkDesktopControlStateLoadTestControl(t, o, "c")
	reads := 0
	c.Control.Runtime.Life.Loading.GetParent = func() (*linkDesktopControlTreeLoading, error) {
		reads++
		if reads == 1 {
			return a.Control.Runtime.Life.Loading, nil
		}
		return b.Control.Runtime.Life.Loading, nil
	}
	if value, err := linkDesktopControlIsDescendentOf(c.Control.Runtime, b.Control.Runtime); err != nil || !value || reads != 2 {
		t.Fatal("Parent checked then freshly read for update", err, reads)
	}
	if value, err := linkDesktopControlIsDescendentOf(b.Control.Runtime, b.Control.Runtime); err != nil || !value {
		t.Fatal("self is descendent in original method", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementShouldRootDescendant(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	root, child := linkDesktopControlStateLoadTestControl(t, o, "root"), linkDesktopControlStateLoadTestControl(t, o, "child")
	child.Control.Runtime.Life.Loading.Parent = root.Control.Runtime.Life.Loading
	if err := p.registerClear(root.Control.Runtime); err != nil {
		t.Fatal(err)
	}
	if value, err := p.shouldLoad(root.Control.Runtime); err != nil || !value {
		t.Fatal("clear-root is not suppressed by ShouldLoad", err)
	}
	if value, err := p.shouldLoad(child.Control.Runtime); err != nil || value {
		t.Fatal("descendant is suppressed", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementEnumeratorCapture(t *testing.T) {
	list := &linkDesktopPageObjectSet{Allocated: true}
	e := newLinkDesktopControlStateListKeys(list)
	list.Head = &linkDesktopPageSetNode{Key: legacy.TextFromString("late-head")}
	if value, err := e.MoveNext(); err != nil || !value {
		t.Fatal("head captured at first MoveNext, not constructor", err)
	}
	list.Version++
	if value, err := e.Current(); err != nil || value.(legacy.Text).String() != "late-head" {
		t.Fatal("Current has no version check", err)
	}
	_, err := e.MoveNext()
	linkDesktopCollectionTestFailure(t, err, "InvalidOperationException")
}

func TestLinkDesktopControlStateLoadIncrementEnumeratorEnd(t *testing.T) {
	e := newLinkDesktopControlStateListKeys(&linkDesktopPageObjectSet{Allocated: true})
	_, err := e.Current()
	linkDesktopCollectionTestFailure(t, err, "InvalidOperationException")
	if value, err := e.MoveNext(); err != nil || value {
		t.Fatal("first empty move", err)
	}
	_, err = e.MoveNext()
	linkDesktopCollectionTestFailure(t, err, "NullReferenceException")
}

func TestLinkDesktopControlStateLoadIncrementShouldDisposePrecedence(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	p.ClearChildren = newLinkDesktopControlStateClearDictionary(nil)
	first, final := errors.New("current failed"), errors.New("dispose failed")
	e := linkDesktopControlStateLoadTestKeys(int32(1))
	e.Current = func() (any, error) { return nil, first }
	e.Dispose = func() error { return final }
	p.ClearKeys = func() (*linkDesktopControlStateKeyEnumerator, error) { return e, nil }
	if _, err := p.shouldLoad(nil); !errors.Is(err, final) {
		t.Fatal("finally Dispose replaces original failure", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementShouldAcquireFailure(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	p.ClearChildren = newLinkDesktopControlStateClearDictionary(nil)
	failure := errors.New("GetEnumerator failed")
	p.ClearKeys = func() (*linkDesktopControlStateKeyEnumerator, error) {
		return &linkDesktopControlStateKeyEnumerator{Dispose: func() error { t.Fatal("dispose before try began"); return nil }}, failure
	}
	if _, err := p.shouldLoad(nil); !errors.Is(err, failure) {
		t.Fatal("acquisition occurs outside try", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementClearGuardFlag(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	l.Control.Runtime.Life.GetPage = func() (any, error) { t.Fatal("Page getter below state3"); return nil, nil }
	if err := l.clearChildControlState(); err != nil || l.Control.Runtime.Life.Loading.Node.Control.Flags&262144 != 0 {
		t.Fatal("early clear guard", err)
	}
	l.Control.Runtime.Life.Loading.Node.Control.State = 3
	l.Control.Runtime.Life.GetPage = func() (any, error) { return nil, nil }
	if err := l.clearChildControlState(); err != nil || l.Control.Runtime.Life.Loading.Node.Control.Flags&262144 == 0 {
		t.Fatal("detached clear commits flag", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementClearFreshPage(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	l.Control.Runtime.Life.Loading.Node.Control.State = 3
	reads := 0
	l.Control.Runtime.Life.GetPage = func() (any, error) {
		reads++
		if reads == 1 {
			return p.Page.Control.Runtime.Life.Loading, nil
		}
		return nil, nil
	}
	linkDesktopCollectionTestFailure(t, l.clearChildControlState(), "NullReferenceException")
	if reads != 2 || l.Control.Runtime.Life.Loading.Node.Control.Flags&262144 == 0 || p.ClearChildren != nil {
		t.Fatal("fresh Page null after clear flag")
	}
}

func TestLinkDesktopControlStateLoadIncrementClearRegistryValues(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	reads := 0
	p.Page.PersisterControlState = func() (any, error) { reads++; return nil, nil }
	for i := 0; i < 2; i++ {
		if err := p.registerClear(l.Control.Runtime); err != nil {
			t.Fatal(err)
		}
	}
	value, err := p.ClearChildren.get(l.Control.Runtime)
	if err != nil || value != true || p.ClearChildren.List.Count != 1 || p.ClearChildren.List.Version != 1 || reads != 2 {
		t.Fatal("boxed Boolean true; duplicate still checks persister", err, value)
	}
	p.ClearChildren.Values[p.ClearChildren.List.Head] = nil
	linkDesktopCollectionTestFailure(t, p.registerClear(l.Control.Runtime), "ArgumentException")
}

func TestLinkDesktopControlStateLoadIncrementClearNullPartial(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	linkDesktopCollectionTestFailure(t, p.registerClear(nil), "ArgumentNullException")
	if p.ClearChildren == nil || !p.ClearChildren.List.ListAllocated || p.ClearChildren.List.Count != 0 || p.ClearChildren.List.Version != 0 {
		t.Fatal("dictionary/list allocation before null Add failure")
	}
}

func TestLinkDesktopControlStateLoadIncrementSingleRealFindClear(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	l := linkDesktopControlStateLoadTestControl(t, o, "child")
	p.Page.Control.Runtime.Life.Loading.Node.Control.Flags |= 128
	collection := linkDesktopCollectionTestCollection(t, p.Page.Control.Runtime)
	if err := collection.add(l.Control.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	dictionary := &linkDesktopStateDictionary{Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("child"), Value: &linkDesktopStatePair{First: int32(7)}}}}
	p.Page.PersisterControlState = func() (any, error) { return dictionary, nil }
	if err := p.registerClear(l.Control.Runtime); err != nil || len(dictionary.Entries) != 1 || dictionary.Entries[0].Value != nil {
		t.Fatal("actual same-owner FindControl clears root's stored value, not its key", err)
	}
	if value, err := p.shouldLoad(l.Control.Runtime); err != nil || !value {
		t.Fatal("root gating remains allowed even though persisted value is now null", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementCollectBeforeWrite(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	l := linkDesktopControlStateLoadTestControl(t, o, "root")
	d := &linkDesktopStateDictionary{Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("a"), Value: int32(1)}, {Key: legacy.TextFromString("b"), Value: int32(2)}}}
	p.Page.PersisterControlState = func() (any, error) { return d, nil }
	var order []string
	e := linkDesktopControlStateLoadTestKeys(d.Entries[0].Key, d.Entries[1].Key)
	e.Dispose = func() error { order = append(order, "dispose"); return nil }
	p.DictionaryKeys = func(*linkDesktopStateDictionary) (*linkDesktopControlStateKeyEnumerator, error) { return e, nil }
	p.FindControl = func(key legacy.Text) (*linkDesktopControlRuntime, error) {
		order = append(order, "find-"+key.String())
		return l.Control.Runtime, nil
	}
	p.DictionarySet = func(d *linkDesktopStateDictionary, key legacy.Text, value any) error {
		order = append(order, "set-"+key.String())
		return linkDesktopControlStateDictionarySet(d, key, value)
	}
	if err := p.registerClear(l.Control.Runtime); err != nil || !reflect.DeepEqual(order, []string{"find-a", "find-b", "dispose", "set-a", "set-b"}) || len(d.Entries) != 2 || d.Entries[0].Value != nil || d.Entries[1].Value != nil {
		t.Fatal("all selected keys collected/disposed before writes", err, order)
	}
}

func TestLinkDesktopControlStateLoadIncrementFindFailureNoWrite(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	l := linkDesktopControlStateLoadTestControl(t, o, "root")
	d := &linkDesktopStateDictionary{Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("a"), Value: int32(1)}}}
	p.Page.PersisterControlState = func() (any, error) { return d, nil }
	failure := errors.New("FindControl failed")
	p.FindControl = func(legacy.Text) (*linkDesktopControlRuntime, error) { return nil, failure }
	if err := p.registerClear(l.Control.Runtime); !errors.Is(err, failure) || d.Entries[0].Value != int32(1) || p.ClearChildren.List.Count != 1 {
		t.Fatal("find failure leaves persister values and committed registry", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementWriteFailurePartial(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	l := linkDesktopControlStateLoadTestControl(t, o, "root")
	d := &linkDesktopStateDictionary{Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("a"), Value: int32(1)}, {Key: legacy.TextFromString("b"), Value: int32(2)}}}
	p.Page.PersisterControlState = func() (any, error) { return d, nil }
	p.DictionaryKeys = func(*linkDesktopStateDictionary) (*linkDesktopControlStateKeyEnumerator, error) {
		return linkDesktopControlStateLoadTestKeys(d.Entries[0].Key, d.Entries[1].Key), nil
	}
	p.FindControl = func(legacy.Text) (*linkDesktopControlRuntime, error) { return l.Control.Runtime, nil }
	failure := errors.New("second set failed")
	p.DictionarySet = func(d *linkDesktopStateDictionary, key legacy.Text, value any) error {
		if key.String() == "b" {
			return failure
		}
		return linkDesktopControlStateDictionarySet(d, key, value)
	}
	if err := p.registerClear(l.Control.Runtime); !errors.Is(err, failure) || d.Entries[0].Value != nil || d.Entries[1].Value != int32(2) {
		t.Fatal("prior null write is not rolled back", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementRegistrationRealLoad(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	l.Control.Runtime.Life.PageField = p.Page.Control.Runtime.Life.Loading
	state := &linkDesktopStatePair{First: int32(9)}
	p.Page.PersisterControlState = func() (any, error) {
		return &linkDesktopStateDictionary{Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("x"), Value: state}}}, nil
	}
	loads := 0
	l.LoadSelf = func(value any) error {
		loads++
		if value != int32(9) {
			t.Fatal(value)
		}
		return nil
	}
	if err := p.Page.register(l.Control.Runtime); err != nil || loads != 1 || l.Control.Runtime.Life.Loading.Node.Control.Flags&1048576 == 0 || p.Page.LoadedIds.Count != 1 {
		t.Fatal("Page registry now calls actual Control.LoadControlStateInternal", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementRegistrationSuppression(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	p := linkDesktopControlStateLoadTestPage(t, o)
	root, child := linkDesktopControlStateLoadTestControl(t, o, "root"), linkDesktopControlStateLoadTestControl(t, o, "child")
	child.Control.Runtime.Life.Loading.Parent = root.Control.Runtime.Life.Loading
	child.Control.Runtime.Life.PageField = p.Page.Control.Runtime.Life.Loading
	if err := p.registerClear(root.Control.Runtime); err != nil {
		t.Fatal(err)
	}
	p.Page.PersisterControlState = func() (any, error) {
		return &linkDesktopStateDictionary{Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("child"), Value: &linkDesktopStatePair{First: true}}}}, nil
	}
	child.LoadSelf = func(any) error { t.Fatal("suppressed descendant LoadControlState"); return nil }
	if err := p.Page.register(child.Control.Runtime); err != nil || child.Control.Runtime.Life.Loading.Node.Control.Flags&1048576 == 0 || p.Page.LoadedIds.Count != 1 {
		t.Fatal("suppression still commits Control loaded flag and Page loaded ID", err)
	}
}

func TestLinkDesktopControlStateLoadIncrementClearChildStateOrder(t *testing.T) {
	o := linkDesktopControlStateLoadTestOwner(t)
	l := linkDesktopControlStateLoadTestControl(t, o, "x")
	b := l.Control.Runtime.Life.Loading
	b.Occasional, b.Delayed = true, &linkDesktopDelayedControlState{}
	b.Node.Control.State = 3
	failure := errors.New("Page failed")
	l.Control.Runtime.Life.GetPage = func() (any, error) { return nil, failure }
	if err := l.clearChildState(); !errors.Is(err, failure) || b.Delayed == nil || b.Node.Control.Flags&262144 == 0 {
		t.Fatal("view state clearing must follow successful control state clearing", err)
	}
	l.Control.Runtime.Life.GetPage = func() (any, error) { return nil, nil }
	if err := l.clearChildState(); err != nil || b.Delayed != nil {
		t.Fatal("same existing child ViewState owner cleared", err)
	}
}
