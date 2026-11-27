package httpapp

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkDesktopTreeSaveTestNode(value any) *linkDesktopControlTree {
	return &linkDesktopControlTree{Control: &linkDesktopControlState{}, SaveSelf: func() (any, error) { return value, nil }, LoadByID: func() (bool, error) { return false, nil }}
}

func linkDesktopTreeSaveTestSparse(parent *linkDesktopControlTree, index int32, child *linkDesktopControlTree) {
	parent.Children = &linkDesktopControlTreeCollection{Items: make([]*linkDesktopControlTree, index+1)}
	for i := range parent.Children.Items {
		parent.Children.Items[i] = &linkDesktopControlTree{Control: &linkDesktopControlState{}}
	}
	parent.Children.Items[index] = child
}

func TestLinkDesktopControlTreeSaveIncrementNativeParentChain(t *testing.T) {
	for _, profile := range []string{"ie6-canonical-path-first", "netscape7-canonical-path-first", "lynx-canonical-path-first"} {
		page, _ := linkDesktopObjectPageFixture(t, profile, "01-get", "__VIEWSTATE")
		view := page.(*linkDesktopStatePair).First.(*linkDesktopStatePair).Second.(*linkDesktopStatePair)
		form := view.Second.(*linkDesktopStateList).Items[1].(*linkDesktopStatePair)
		editor := form.Second.(*linkDesktopStateList).Items[1].(*linkDesktopStatePair)
		if view.First != nil || form.First != nil || editor.Second != nil || len(view.Second.(*linkDesktopStateList).Items) != 2 || len(form.Second.(*linkDesktopStateList).Items) != 2 {
			t.Fatal("Saved native parent structure outside this comparison")
		}
		control := &linkDesktopControlState{}
		control.track()
		lifecycle := bindLinkDesktopFreeTextBoxState(auth.LinkDesktopFreeTextBoxLifecycleSteps{}, control)
		styles := &auth.LinkDesktopFreeTextBoxStyleOwner{}
		if err := auth.LinkDesktopFreeTextBoxLoadViewState(lifecycle, styles, editor.First); err != nil {
			t.Fatal(err)
		}
		leaf := &linkDesktopControlTree{Control: control, SaveSelf: func() (any, error) { return auth.LinkDesktopFreeTextBoxSaveViewState(lifecycle, styles) }}
		formNode, root := linkDesktopTreeSaveTestNode(nil), linkDesktopTreeSaveTestNode(nil)
		linkDesktopTreeSaveTestSparse(formNode, form.Second.(*linkDesktopStateList).Items[0].(int32), leaf)
		linkDesktopTreeSaveTestSparse(root, view.Second.(*linkDesktopStateList).Items[0].(int32), formNode)
		saved, err := root.saveViewStateRecursive()
		if err != nil {
			t.Fatal(err)
		}
		actual, err := encodeLinkDesktopStateObject(saved)
		if err != nil {
			t.Fatal(err)
		}
		want, err := encodeLinkDesktopStateObject(view)
		if err != nil || !bytes.Equal(actual, want) {
			t.Fatalf("%s newly generated parent/child tree differs: %v", profile, err)
		}
		// Only the recursive Control subtree is compared, not Page hash/MAC.
	}
}

func TestLinkDesktopControlTreeSaveIncrementEnvelopes(t *testing.T) {
	n := &linkDesktopControlTree{Control: &linkDesktopControlState{}}
	if saved, err := n.saveViewStateRecursive(); saved != nil || err != nil {
		t.Fatal("Empty base control emitted state", err)
	}
	n.Control.track()
	bag, err := n.Control.viewState()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bag.add(legacy.TextFromString("Text"), legacy.TextFromString("actual")); err != nil {
		t.Fatal(err)
	}
	if saved, err := n.saveViewStateRecursive(); err != nil || saved.(*linkDesktopStatePair).First.(*linkDesktopStateList).Items[1].(legacy.Text).String() != "actual" {
		t.Fatal("Base StateBag not saved", err)
	}
	n.Adapter = &linkDesktopControlTreeAdapter{Save: func() (any, error) { return int32(7), nil }}
	saved, err := n.saveViewStateRecursive()
	if err != nil || saved.(*linkDesktopStateTriplet).Second != int32(7) || saved.(*linkDesktopStateTriplet).Third != nil {
		t.Fatal("Adapter envelope/order differs", err)
	}
	n.Control.Bag.setDirty(false)
	n.Adapter.Save = func() (any, error) { return nil, nil }
	if saved, err := n.saveViewStateRecursive(); saved != nil || err != nil {
		t.Fatal("Empty adapter envelope should be omitted", err)
	}
}

func TestLinkDesktopControlTreeSaveIncrementDisabledSubtrees(t *testing.T) {
	n := linkDesktopTreeSaveTestNode(int32(1))
	n.Control.Flags |= 4
	n.SaveSelf = func() (any, error) { t.Fatal("Disabled self saved"); return nil, nil }
	n.Adapter = &linkDesktopControlTreeAdapter{Save: func() (any, error) { t.Fatal("Disabled adapter saved"); return nil, nil }}
	n.HasControls = func() (bool, error) { t.Fatal("Disabled children inspected"); return true, nil }
	if saved, err := n.saveViewStateRecursive(); saved != nil || err != nil {
		t.Fatal("Disabled branch not omitted", err)
	}
	parent := linkDesktopTreeSaveTestNode(nil)
	linkDesktopTreeSaveTestSparse(parent, 0, n)
	if saved, err := parent.saveViewStateRecursive(); saved != nil || err != nil {
		t.Fatal("Empty disabled child caused a parent envelope", err)
	}
}

func TestLinkDesktopControlTreeSaveIncrementOrderingAndFreshAdapter(t *testing.T) {
	var trace []string
	n := linkDesktopTreeSaveTestNode(nil)
	n.Adapter = &linkDesktopControlTreeAdapter{Save: func() (any, error) { trace = append(trace, "adapter"); return int32(4), nil }}
	n.SaveSelf = func() (any, error) { trace = append(trace, "self"); return nil, nil }
	n.HasControls = func() (bool, error) { trace = append(trace, "has"); return true, nil }
	n.LoadByID = func() (bool, error) { trace = append(trace, "by-id"); return false, nil }
	child := linkDesktopTreeSaveTestNode(nil)
	child.SaveOverride = func() (any, error) { trace = append(trace, "child"); n.Adapter = nil; return int32(8), nil }
	n.Children = &linkDesktopControlTreeCollection{Items: []*linkDesktopControlTree{child}, Item: func(index int32) (*linkDesktopControlTree, error) { trace = append(trace, "item"); return child, nil }}
	saved, err := n.saveViewStateRecursive()
	if err != nil || !reflect.DeepEqual(trace, []string{"adapter", "self", "has", "by-id", "item", "child"}) {
		t.Fatal("Native save order changed", trace, err)
	}
	if _, ok := saved.(*linkDesktopStatePair); !ok {
		t.Fatal("Adapter presence was cached before child callbacks")
	}
	n.Adapter = nil
	child.SaveOverride = func() (any, error) { n.Adapter = &linkDesktopControlTreeAdapter{}; return int32(8), nil }
	saved, err = n.saveViewStateRecursive()
	if err != nil || saved.(*linkDesktopStateTriplet).Second != nil {
		t.Fatal("New adapter was incorrectly saved retroactively", err)
	}
}

func TestLinkDesktopControlTreeSaveIncrementFixedCountLiveItems(t *testing.T) {
	n := linkDesktopTreeSaveTestNode(nil)
	first, old, replacement, added := linkDesktopTreeSaveTestNode(int32(1)), linkDesktopTreeSaveTestNode(int32(2)), linkDesktopTreeSaveTestNode(int32(3)), linkDesktopTreeSaveTestNode(int32(4))
	old.SaveSelf = func() (any, error) { t.Fatal("Replaced child was cached"); return nil, nil }
	added.SaveSelf = func() (any, error) { t.Fatal("New child exceeded captured count"); return nil, nil }
	collection := &linkDesktopControlTreeCollection{Items: []*linkDesktopControlTree{first, old}}
	countCalls := 0
	collection.Count = func() (int32, error) { countCalls++; return int32(len(collection.Items)), nil }
	n.Children = collection
	n.HasControls = func() (bool, error) { return true, nil }
	first.SaveSelf = func() (any, error) {
		collection.Items[1] = replacement
		collection.Items = append(collection.Items, added)
		n.Children = &linkDesktopControlTreeCollection{}
		return int32(1), nil
	}
	saved, err := n.saveViewStateRecursive()
	if err != nil || countCalls != 1 {
		t.Fatal(err)
	}
	items := saved.(*linkDesktopStatePair).Second.(*linkDesktopStateList).Items
	if !reflect.DeepEqual(items, []any{int32(0), &linkDesktopStatePair{First: int32(1)}, int32(1), &linkDesktopStatePair{First: int32(3)}}) {
		t.Fatal("Collection/Count snapshot and live items differ", items)
	}
}

func TestLinkDesktopControlTreeSaveIncrementRangeErrorPreservesEffects(t *testing.T) {
	n := linkDesktopTreeSaveTestNode(nil)
	first := linkDesktopTreeSaveTestNode(nil)
	n.Children = &linkDesktopControlTreeCollection{Items: []*linkDesktopControlTree{first, linkDesktopTreeSaveTestNode(nil)}}
	first.SaveSelf = func() (any, error) {
		n.Control.Flags |= 32
		n.Children.Items = n.Children.Items[:1]
		return int32(1), nil
	}
	if _, err := n.saveViewStateRecursive(); linkDesktopLoadingFailureType(err) != "System.ArgumentOutOfRangeException" || n.Control.Flags&32 == 0 {
		t.Fatal("Save swallowed/retyped range failure or rolled back effects", err)
	}
}

func TestLinkDesktopControlTreeSaveIncrementByID(t *testing.T) {
	n := linkDesktopTreeSaveTestNode(nil)
	n.LoadByID = func() (bool, error) { return true, nil }
	var trace []string
	first, empty := linkDesktopTreeSaveTestNode(int32(1)), linkDesktopTreeSaveTestNode(nil)
	id := legacy.TextFromString("child")
	first.EnsureID = func() error { trace = append(trace, "ensure"); return nil }
	first.ID = func() (legacy.Text, error) { trace = append(trace, "id"); return id, nil }
	empty.EnsureID = func() error { t.Fatal("No-state child acquired an ID"); return nil }
	n.Children = &linkDesktopControlTreeCollection{Items: []*linkDesktopControlTree{empty, first}}
	saved, err := n.saveViewStateRecursive()
	if err != nil || !reflect.DeepEqual(trace, []string{"ensure", "id"}) {
		t.Fatal("EnsureID/get_ID order differs", trace, err)
	}
	key := saved.(*linkDesktopStatePair).Second.(*linkDesktopStateList).Items[0].(legacy.Text)
	id[0] = 'X'
	if key.String() != "child" {
		t.Fatal("Saved CLR ID string was aliased")
	}
	first.ID = func() (legacy.Text, error) { return nil, nil }
	saved, err = n.saveViewStateRecursive()
	if err != nil || saved.(*linkDesktopStatePair).Second.(*linkDesktopStateList).Items[0] != nil {
		t.Fatal("ArrayList null key was incorrectly validated", err)
	}
}

func TestLinkDesktopControlTreeSaveIncrementErrorsAndPartialState(t *testing.T) {
	marker := errors.New("save failed")
	n := linkDesktopTreeSaveTestNode(nil)
	n.Adapter = &linkDesktopControlTreeAdapter{Save: func() (any, error) { n.Control.Flags |= 16; return nil, marker }}
	if _, err := n.saveViewStateRecursive(); err != marker || n.Control.Flags&16 == 0 {
		t.Fatal("Adapter error/effect lost", err)
	}
	n.Adapter = nil
	n.SaveSelf = func() (any, error) { return nil, marker }
	if _, err := n.saveViewStateRecursive(); err != marker {
		t.Fatal("Self error lost", err)
	}
	n.SaveSelf = func() (any, error) { return nil, nil }
	child := linkDesktopTreeSaveTestNode(int32(1))
	n.Children = &linkDesktopControlTreeCollection{Items: []*linkDesktopControlTree{child}}
	child.SaveOverride = func() (any, error) { return nil, linkDesktopStateFailure("InvalidCastException", "child save") }
	if _, err := n.saveViewStateRecursive(); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" {
		t.Fatal("Save incorrectly copied load's HttpException catch", err)
	}
	child.SaveOverride = nil
	n.LoadByID = func() (bool, error) { return true, nil }
	child.EnsureID = func() error { n.Control.Flags |= 64; return marker }
	if _, err := n.saveViewStateRecursive(); err != marker || n.Control.Flags&64 == 0 {
		t.Fatal("EnsureID error/effect lost", err)
	}
	child.EnsureID = func() error { return nil }
	child.ID = func() (legacy.Text, error) { return nil, marker }
	if _, err := n.saveViewStateRecursive(); err != marker {
		t.Fatal("ID error lost", err)
	}
}

func TestLinkDesktopControlTreeSaveIncrementNilAndPending(t *testing.T) {
	var n *linkDesktopControlTree
	if _, err := n.saveViewStateRecursive(); linkDesktopLoadingFailureType(err) != "System.NullReferenceException" {
		t.Fatal("Null recursive receiver not surfaced", err)
	}
	n = &linkDesktopControlTree{}
	if _, err := n.saveViewStateRecursive(); linkDesktopLoadingFailureType(err) != "System.NullReferenceException" {
		t.Fatal("Missing base control not surfaced", err)
	}
	n.Control = &linkDesktopControlState{}
	n.Adapter = &linkDesktopControlTreeAdapter{}
	if _, err := n.saveViewStateRecursive(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing adapter silently omitted", err)
	}
	n.Adapter = nil
	n.HasControls = func() (bool, error) { return true, nil }
	if _, err := n.saveViewStateRecursive(); linkDesktopLoadingFailureType(err) != "System.NullReferenceException" {
		t.Fatal("HasControls true with null collection not surfaced", err)
	}
	n.HasControls = nil
	n.Children = &linkDesktopControlTreeCollection{Items: []*linkDesktopControlTree{linkDesktopTreeSaveTestNode(int32(1))}}
	if _, err := n.saveViewStateRecursive(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing type cache silently guessed", err)
	}
	n.LoadByID = func() (bool, error) { return false, nil }
	n.Children.Count = func() (int32, error) { return 1, nil }
	if _, err := n.saveViewStateRecursive(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unqualified custom-collection HasControls guessed", err)
	}
	n.Children.Count = nil
	n.LoadByID = func() (bool, error) { return true, nil }
	if _, err := n.saveViewStateRecursive(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing naming identity silently guessed", err)
	}
	n.Children.Items[0].EnsureID = func() error { return nil }
	if _, err := n.saveViewStateRecursive(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing ID getter silently guessed", err)
	}
}
