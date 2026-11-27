package httpapp

import (
	"bytes"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkDesktopTreeLoadTestNode(t *testing.T, owner *linkDesktopControlTreeOwner, id string, naming bool) *linkDesktopControlTreeLoading {
	t.Helper()
	node := &linkDesktopControlTree{Control: &linkDesktopControlState{Flags: 8, State: 3}, LoadByID: func() (bool, error) { return false, nil }}
	node.Control.track()
	if naming {
		node.Control.Flags |= 128
	}
	b, err := owner.bind(node, legacy.TextFromString(id))
	if err != nil {
		t.Fatal(err)
	}
	page := new(int)
	b.Page = func() (any, error) { return page, nil }
	b.IsPostBack = func(any) (bool, error) { return true, nil }
	return b
}

func linkDesktopTreeLoadTestChildren(parent *linkDesktopControlTreeLoading, children ...*linkDesktopControlTreeLoading) {
	parent.Occasional = true
	parent.Node.Children = &linkDesktopControlTreeCollection{}
	for _, child := range children {
		parent.Node.Children.Items = append(parent.Node.Children.Items, child.Node)
		child.Parent = parent
	}
}

func linkDesktopTreeLoadTestState(value string) *linkDesktopStatePair {
	return &linkDesktopStatePair{First: linkDesktopLoadingList("Text", legacy.TextFromString(value))}
}

func TestLinkDesktopControlTreeLoadingIncrementNativePostSave(t *testing.T) {
	for _, profile := range []string{"ie6-canonical-path-first", "netscape7-canonical-path-first", "lynx-canonical-path-first"} {
		page, _ := linkDesktopObjectPageFixture(t, profile, "01-get", "__VIEWSTATE")
		editedPage, _ := linkDesktopObjectPageFixture(t, profile, "03-post-edited", "__VIEWSTATE")
		view := page.(*linkDesktopStatePair).First.(*linkDesktopStatePair).Second
		editedView := editedPage.(*linkDesktopStatePair).First.(*linkDesktopStatePair).Second
		owner := &linkDesktopControlTreeOwner{}
		root, form, leaf := linkDesktopTreeLoadTestNode(t, owner, "page", true), linkDesktopTreeLoadTestNode(t, owner, "form1", false), linkDesktopTreeLoadTestNode(t, owner, "FreeTextBox1", false)
		rootEmpty, formEmpty := make([]*linkDesktopControlTreeLoading, 3), make([]*linkDesktopControlTreeLoading, 3)
		for i := 0; i < 3; i++ {
			rootEmpty[i] = linkDesktopTreeLoadTestNode(t, owner, "", false)
			formEmpty[i] = linkDesktopTreeLoadTestNode(t, owner, "", false)
		}
		linkDesktopTreeLoadTestChildren(root, append(rootEmpty, form)...)
		linkDesktopTreeLoadTestChildren(form, append(formEmpty, leaf)...)
		requestPage := new(int)
		for _, control := range owner.Nodes {
			control.Page = func() (any, error) { return requestPage, nil }
			control.IsPostBack = func(page any) (bool, error) {
				if page != requestPage {
					t.Fatal("Control left the same request Page owner")
				}
				return true, nil
			}
		}
		styles := &auth.LinkDesktopFreeTextBoxStyleOwner{}
		lifecycle := bindLinkDesktopFreeTextBoxState(auth.LinkDesktopFreeTextBoxLifecycleSteps{}, leaf.Node.Control)
		leaf.LoadSelf = func(saved any) error { return auth.LinkDesktopFreeTextBoxLoadViewState(lifecycle, styles, saved) }
		leaf.Node.SaveSelf = func() (any, error) { return auth.LinkDesktopFreeTextBoxSaveViewState(lifecycle, styles) }
		if err := root.loadRecursive(view); err != nil {
			t.Fatal(err)
		}
		if root.Node.Control.State != 4 || form.Node.Control.State != 4 || leaf.Node.Control.State != 4 || root.Delayed != nil || form.Delayed != nil {
			t.Fatal("Real indexed controls did not receive saved state")
		}
		original, err := root.Node.saveViewStateRecursive()
		if err != nil {
			t.Fatal(err)
		}
		actual, err := encodeLinkDesktopStateObject(original)
		if err != nil {
			t.Fatal(err)
		}
		want, err := encodeLinkDesktopStateObject(view)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(actual, want) {
			t.Fatal("New recursive load/save subtree differs")
		}
		binding := newLinkDesktopFreeTextBoxStateBinding(leaf.Node.Control)
		binding.ID = leaf.Node.ID
		raw := linkDesktopLoadingEditor(t, editedPage).First.(*linkDesktopStateArray).at(0).(*linkDesktopStateList).Items[1].(legacy.Text)
		changed, err := binding.loadPostData(nil, &linkDesktopPageValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
			if key.String() != "FreeTextBox1" {
				t.Fatal("POST ID bypassed same control owner")
			}
			return raw, nil
		}})
		if err != nil || !changed {
			t.Fatal("New tree/POST flow failed", err)
		}
		saved, err := root.Node.saveViewStateRecursive()
		if err != nil {
			t.Fatal(err)
		}
		actual, err = encodeLinkDesktopStateObject(saved)
		if err != nil {
			t.Fatal(err)
		}
		want, err = encodeLinkDesktopStateObject(editedView)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(actual, want) {
			t.Fatal("New tree/POST/save native edited subtree differs")
		}
	}
}

func TestLinkDesktopControlTreeLoadingIncrementIndexOrderingAndCachedCount(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, first, added := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "a", false), linkDesktopTreeLoadTestNode(t, owner, "b", false)
	linkDesktopTreeLoadTestChildren(root, first)
	var trace []string
	root.GetControls = func() (*linkDesktopControlTreeCollection, error) {
		trace = append(trace, "controls")
		return root.Node.Children, nil
	}
	root.Node.Children.Count = func() (int32, error) {
		trace = append(trace, "count")
		return int32(len(root.Node.Children.Items)), nil
	}
	first.LoadSelf = func(any) error {
		trace = append(trace, "first")
		root.Node.Children.Items = append(root.Node.Children.Items, added.Node)
		return nil
	}
	added.LoadSelf = func(any) error { t.Fatal("New control exceeded original captured Count"); return nil }
	list := &linkDesktopStateList{Items: []any{int32(0), &linkDesktopStatePair{First: int32(1)}, int32(1), linkDesktopTreeLoadTestState("late")}}
	if err := root.loadChildrenByIndex(list); err != nil || !reflect.DeepEqual(trace, []string{"controls", "count", "first"}) || !root.hasChildViewState() {
		t.Fatal("Index ordering/count changed", trace, err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementIndexErrorsAndPartialLoad(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "child", false)
	linkDesktopTreeLoadTestChildren(root, child)
	list := &linkDesktopStateList{Items: []any{int32(0), linkDesktopTreeLoadTestState("committed"), int16(1)}}
	if err := root.loadRecursive(&linkDesktopStatePair{Second: list}); linkDesktopLoadingFailureType(err) != "System.Web.HttpException" {
		t.Fatal("Inner index cast not translated", err)
	}
	if value, _ := child.Node.Control.Bag.get(legacy.TextFromString("Text")); value.(legacy.Text).String() != "committed" || root.Node.Control.State != 3 {
		t.Fatal("Earlier child mutation rolled back or parent marked loaded")
	}
	for _, vector := range []struct {
		key any
		typ string
	}{{int32(-1), "System.ArgumentOutOfRangeException"}, {nil, "System.NullReferenceException"}, {int16(0), "System.InvalidCastException"}} {
		if err := root.loadChildrenByIndex(&linkDesktopStateList{Items: []any{vector.key, nil}}); linkDesktopLoadingFailureType(err) != vector.typ {
			t.Fatal("Direct index error changed", err)
		}
	}
	if err := root.loadChildrenByIndex(&linkDesktopStateList{Items: []any{int32(0)}}); linkDesktopLoadingFailureType(err) != "System.ArgumentOutOfRangeException" {
		t.Fatal("Odd tail was prevalidated/retyped", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementMissingStateOverwriteAndNull(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root := linkDesktopTreeLoadTestNode(t, owner, "root", true)
	if err := root.loadChildrenByIndex(&linkDesktopStateList{Items: []any{int32(2), int32(1), int32(2), nil}}); err != nil {
		t.Fatal(err)
	}
	if !root.hasChildViewState() || len(root.Delayed.Items) != 1 {
		t.Fatal("Null value lost occupied Hashtable slot")
	}
	value, err := root.Delayed.get(int32(2))
	if err != nil || value != nil {
		t.Fatal("Duplicate deferred key failed to overwrite", err)
	}
	_ = root.delay(legacy.TextFromString("A"), int32(2))
	_ = root.delay(legacy.TextFromString("a"), int32(3))
	if len(root.Delayed.Items) != 3 {
		t.Fatal("Deferred Hashtable became case-insensitive")
	}
	root.clearChildViewState()
	if root.hasChildViewState() || root.Delayed != nil || !root.Occasional {
		t.Fatal("ClearChildViewState changed other occasional fields")
	}
}

func TestLinkDesktopControlTreeLoadingIncrementFindNamingScopesAndSeparators(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, nested, leaf, panel, peer := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "Nest", true), linkDesktopTreeLoadTestNode(t, owner, "Kid", false), linkDesktopTreeLoadTestNode(t, owner, "panel", false), linkDesktopTreeLoadTestNode(t, owner, "Peer", false)
	linkDesktopTreeLoadTestChildren(root, nested, panel)
	linkDesktopTreeLoadTestChildren(nested, leaf)
	linkDesktopTreeLoadTestChildren(panel, peer)
	for _, vector := range []struct {
		id   string
		node *linkDesktopControlTreeLoading
	}{{"nest:kid", leaf}, {"NEST$KID", leaf}, {"peer", peer}, {"panel:peer", peer}, {"kid", nil}} {
		found, err := root.findControl(legacy.TextFromString(vector.id), 0)
		if err != nil || found != vector.node {
			t.Fatal("Naming scope/ordinal ASCII/separator differs", vector.id, err)
		}
	}
}

func TestLinkDesktopControlTreeLoadingIncrementFindPartialDuplicateTable(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, a, b := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "Same", false), linkDesktopTreeLoadTestNode(t, owner, "same", false)
	linkDesktopTreeLoadTestChildren(root, a, b)
	if _, err := root.findControl(legacy.TextFromString("same"), 0); linkDesktopLoadingFailureType(err) != "System.Web.HttpException" || root.Named == nil || len(root.Named.Entries) != 1 {
		t.Fatal("Duplicate name error discarded partial table", err)
	}
	found, err := root.findControl(legacy.TextFromString("same"), 0)
	if err != nil || found != a {
		t.Fatal("Existing partial table was incorrectly rebuilt", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementFindNullAndUnicodeBoundaries(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	empty := linkDesktopTreeLoadTestNode(t, owner, "empty", true)
	if found, err := empty.findControl(nil, -1); found != nil || err != nil {
		t.Fatal("Null ID validated before missing named table", err)
	}
	root, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "\u00e9", false)
	linkDesktopTreeLoadTestChildren(root, child)
	if _, err := root.findControl(nil, 0); linkDesktopLoadingFailureType(err) != "System.NullReferenceException" {
		t.Fatal("Existing table null ID not surfaced", err)
	}
	if found, err := root.findControl(legacy.TextFromString("\u00e9"), 0); err != nil || found != child {
		t.Fatal("Exact UTF16 key should not require a case approximation", err)
	}
	if _, err := root.findControl(legacy.TextFromString("\u00c9"), 0); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Non-ASCII case comparer silently approximated", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementByIDLoadsActualControl(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "Child", false)
	linkDesktopTreeLoadTestChildren(root, child)
	root.Node.LoadByID = func() (bool, error) { return true, nil }
	if err := root.loadRecursive(&linkDesktopStatePair{Second: &linkDesktopStateList{Items: []any{legacy.TextFromString("child"), linkDesktopTreeLoadTestState("loaded"), legacy.TextFromString("later"), nil}}}); err != nil {
		t.Fatal(err)
	}
	if value, _ := child.Node.Control.Bag.get(legacy.TextFromString("Text")); value.(legacy.Text).String() != "loaded" || !root.hasChildViewState() {
		t.Fatal("By-ID lookup did not load the actual control")
	}
	if err := root.loadChildrenByID(&linkDesktopStateList{Items: []any{int32(0), nil}}); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" {
		t.Fatal("ID cast coerced a non-string", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementDelayedRemoveBeforeFailure(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "child", false)
	root.Node.Control.State = 4
	linkDesktopTreeLoadTestChildren(root, linkDesktopTreeLoadTestNode(t, owner, "a", false), linkDesktopTreeLoadTestNode(t, owner, "b", false), child)
	_ = root.delay(int32(2), &linkDesktopStatePair{First: int32(1)})
	child.LoadSelf = func(any) error {
		child.Node.Control.Flags |= 16
		return linkDesktopStateFailure("InvalidCastException", "load child")
	}
	if err := root.loadAddedChildViewState(child, 2); linkDesktopLoadingFailureType(err) != "System.Web.HttpException" || root.hasChildViewState() || child.Node.Control.Flags&16 == 0 {
		t.Fatal("Deferred state was retained/rolled back after load failure", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementDelayedFreshIDsAndDictionary(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "child", false)
	root.Node.Control.State = 4
	_ = root.delay(legacy.TextFromString("a"), &linkDesktopStatePair{First: legacy.TextFromString("first")})
	_ = root.delay(legacy.TextFromString("b"), &linkDesktopStatePair{First: legacy.TextFromString("second")})
	root.Node.LoadByID = func() (bool, error) { return true, nil }
	var trace []string
	child.Node.EnsureID = func() error { trace = append(trace, "ensure"); return nil }
	child.Node.ID = func() (legacy.Text, error) {
		trace = append(trace, "id")
		if len(trace) == 2 {
			return legacy.TextFromString("a"), nil
		}
		return legacy.TextFromString("b"), nil
	}
	child.LoadSelf = func(state any) error {
		if state.(legacy.Text).String() != "first" {
			t.Fatal("Second ID changed the loaded local")
		}
		return nil
	}
	if err := root.loadAddedChildViewState(child, 3); err != nil || !reflect.DeepEqual(trace, []string{"ensure", "id", "id"}) {
		t.Fatal("EnsureID/independent ID getter calls changed", trace, err)
	}
	if len(root.Delayed.Items) != 1 {
		t.Fatal("Wrong delayed entry removed")
	}
	if value, _ := root.Delayed.get(legacy.TextFromString("a")); value == nil {
		t.Fatal("First ID entry was incorrectly removed")
	}
	old := root.Delayed
	_ = root.delay(int32(4), &linkDesktopStatePair{First: legacy.TextFromString("old")})
	root.Node.LoadByID = func() (bool, error) {
		root.Delayed = &linkDesktopDelayedControlState{Items: map[linkDesktopDelayedStateKey]any{{Index: 4}: &linkDesktopStatePair{First: legacy.TextFromString("new")}}}
		return false, nil
	}
	child.LoadSelf = func(state any) error {
		if state.(legacy.Text).String() != "new" {
			t.Fatal("Dictionary field cached before type callback")
		}
		return nil
	}
	if err := root.loadAddedChildViewState(child, 4); err != nil || len(root.Delayed.Items) != 0 || len(old.Items) != 2 {
		t.Fatal("Fresh dictionary semantics changed", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementAutomaticIDsAndGetterFlags(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "child", false)
	child.RawID = nil
	child.Node.Control.Flags &^= 1
	child.Naming = root
	child.LegacyRendering = func() (bool, error) { return false, nil }
	for _, index := range []int32{0, 9, 10, 127, 128} {
		root.NamedID = index
		if err := child.generateID(); err != nil {
			t.Fatal(err)
		}
		want := "ctl" + strconv.FormatInt(int64(index), 10)
		if index < 10 {
			want = "ctl0" + strconv.FormatInt(int64(index), 10)
		}
		if child.RawID.String() != want || root.NamedID != index+1 {
			t.Fatal("Original automatic ID literal/range differs")
		}
	}
	if id, _ := child.id(); id != nil {
		t.Fatal("Generated raw ID exposed without either getter flag")
	}
	if err := child.ensureID(); err != nil {
		t.Fatal(err)
	}
	if id, _ := child.id(); id.String() != "ctl128" {
		t.Fatal("EnsureID did not expose raw ID")
	}
	child.LegacyRendering = func() (bool, error) { return true, nil }
	root.NamedID = -1
	if err := child.generateID(); err != nil || child.RawID.String() != "_ctl-1" {
		t.Fatal("Legacy invariant ID formatting differs", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementAutomaticIDFailureCommits(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "child", false)
	child.Naming = root
	child.RawID = nil
	child.Node.Control.Flags &^= 1
	if err := child.ensureID(); !errors.Is(err, errLinkDesktopStateObjectPending) || root.NamedID != 1 || child.Node.Control.Flags&2097152 == 0 || child.Node.Control.Flags&2048 != 0 {
		t.Fatal("Pending legacy getter hid counter/flag commits", err)
	}
	child.LegacyRendering = func() (bool, error) { return false, nil }
	root.NamedID = -1
	if err := child.ensureID(); linkDesktopLoadingFailureType(err) != "System.IndexOutOfRangeException" || root.NamedID != 0 {
		t.Fatal("Negative array index failure/commit differs", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementTypeCacheFreshIdentity(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	node := &linkDesktopControlTree{Control: &linkDesktopControlState{}}
	b, err := owner.bind(node, nil)
	if err != nil {
		t.Fatal(err)
	}
	typeID := &linkDesktopControlRuntimeType{Name: legacy.TextFromString("fixture")}
	gets, attributes := 0, 0
	b.GetType = func() (*linkDesktopControlRuntimeType, error) { gets++; return typeID, nil }
	owner.ModeAttribute = func(*linkDesktopControlRuntimeType) (bool, error) { attributes++; return false, nil }
	if value, err := node.LoadByID(); err != nil || value {
		t.Fatal(err)
	}
	owner.ModeAttribute = nil
	if value, err := node.LoadByID(); err != nil || value || gets != 2 || attributes != 1 {
		t.Fatal("False cache entry/get_Type freshness lost", err)
	}
	typeID = &linkDesktopControlRuntimeType{Name: legacy.TextFromString("fixture")}
	if _, err := node.LoadByID(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Different Type identity conflated by name", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementEnsureChildrenFinallyAndRecursion(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	b := linkDesktopTreeLoadTestNode(t, owner, "root", true)
	b.Node.Control.Flags &^= 8
	marker := errors.New("create failed")
	b.ResolveAdapter = func() error { return nil }
	b.CreateChildren = func() error {
		if err := b.ensureChildren(); err != nil {
			t.Fatal("Recursive guard failed", err)
		}
		return marker
	}
	if err := b.ensureChildren(); err != marker || b.Node.Control.Flags&(8|256) != 0 {
		t.Fatal("Create failure lost finally/created flag", err)
	}
	b.Node.Adapter = &linkDesktopControlTreeAdapter{}
	b.AdapterCreateChildren = func() error { return nil }
	b.CreateChildren = func() error { t.Fatal("Adapter CreateChildControls bypassed"); return nil }
	if err := b.ensureChildren(); err != nil || b.Node.Control.Flags&8 == 0 || b.Node.Control.Flags&256 != 0 {
		t.Fatal("Successful creation flags differ", err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementNullOrderingAndPendingOwners(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root := linkDesktopTreeLoadTestNode(t, owner, "root", true)
	if err := root.loadChildrenByIndex(nil); linkDesktopLoadingFailureType(err) != "System.NullReferenceException" || root.Node.Children == nil || !root.Occasional {
		t.Fatal("Controls getter should precede null ArrayList.Count", err)
	}
	other := linkDesktopTreeLoadTestNode(t, owner, "other", true)
	if err := other.loadChildrenByID(&linkDesktopStateList{Items: []any{nil, nil}}); linkDesktopLoadingFailureType(err) != "System.ArgumentNullException" || other.Delayed == nil || len(other.Delayed.Items) != 0 {
		t.Fatal("Deferred null key allocation/order differs", err)
	}
	root.Node.Children.Items = []*linkDesktopControlTree{{Control: &linkDesktopControlState{}}}
	if err := root.loadChildrenByIndex(&linkDesktopStateList{Items: []any{int32(0), linkDesktopTreeLoadTestState("x")}}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unowned child silently loaded", err)
	}
	if _, err := owner.bind(root.Node, nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Second owner accepted")
	}
}

func TestLinkDesktopControlTreeLoadingIncrementNamingParentFreshness(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, replacement, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "replacement", true), linkDesktopTreeLoadTestNode(t, owner, "child", false)
	calls := 0
	child.GetParent = func() (*linkDesktopControlTreeLoading, error) {
		calls++
		if calls == 3 {
			return replacement, nil
		}
		return root, nil
	}
	if found, err := child.namingContainer(); err != nil || found != replacement || calls != 3 {
		t.Fatal("Parent getter cached between native calls", err)
	}
	child.GetParent = func() (*linkDesktopControlTreeLoading, error) {
		t.Fatal("Cached naming container recalculated")
		return nil, nil
	}
	if found, err := child.namingContainer(); err != nil || found != replacement {
		t.Fatal(err)
	}
}

func TestLinkDesktopControlTreeLoadingIncrementDelayedEmptyIdentityAndStage(t *testing.T) {
	owner := &linkDesktopControlTreeOwner{}
	root, child := linkDesktopTreeLoadTestNode(t, owner, "root", true), linkDesktopTreeLoadTestNode(t, owner, "child", false)
	root.Node.LoadByID = func() (bool, error) { t.Fatal("Type property read without delayed dictionary"); return true, nil }
	if err := root.loadAddedChildViewState(child, 0); err != nil {
		t.Fatal(err)
	}
	root.Node.Control.State = 4
	if err := root.loadAddedChildViewState(child, 0); err != nil {
		t.Fatal(err)
	}
	root.Occasional = true
	root.Delayed = &linkDesktopDelayedControlState{Items: make(map[linkDesktopDelayedStateKey]any)}
	root.Node.LoadByID = func() (bool, error) { return true, nil }
	child.Naming = root
	child.RawID = nil
	child.Node.Control.Flags &^= 1
	child.LegacyRendering = func() (bool, error) { return false, nil }
	if err := root.loadAddedChildViewState(child, 0); err != nil || child.RawID.String() != "ctl00" || child.Node.Control.Flags&2048 == 0 || root.NamedID != 1 || child.Node.Control.State != 3 {
		t.Fatal("Empty delayed dictionary must still perform EnsureID but not load null state", err)
	}
}
