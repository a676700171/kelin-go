package httpapp

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Allocation/registry helpers and all virtual/static callbacks here are
// SYNTHETIC. These tests do not qualify CLR/Page constructors, delegate Invoke,
// HTTP, native slots or whole Page/FreeTextBox lifecycle completion.
func sharedLoadIncrementCollection(t *testing.T, r *linkDesktopControlRuntime) *linkDesktopControlCollectionState {
	t.Helper()
	c, err := newLinkDesktopControlCollectionDefault(r)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sharedLoadIncrementChild(t *testing.T, p *linkDesktopAddUserOrderedProvider, h *linkDesktopAddUserSharedFieldHost) *linkDesktopControlRuntime {
	t.Helper()
	object, err := p.allocate(linkDesktopAddUserOrderedTextBox)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.bindControl(object.Runtime); err != nil {
		t.Fatal(err)
	}
	return object.Runtime
}

func TestAddUserSharedLoadIncrementSelfAndEmpty(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	r.Life.Loading.Node.Control.State = 4
	args := &struct{ Marker int }{Marker: 17}
	var trace []string
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) {
		t.Fatal("LoadRecursive allocated occasional fields")
		return nil, nil
	}
	s := linkDesktopAddUserSharedLoadSteps{
		EventArgsEmpty: func() (any, error) { trace = append(trace, "empty"); return args, nil },
		OnLoadVirtual: func(actual *linkDesktopControlRuntime, value any) error {
			trace = append(trace, "self")
			if actual != r || value != args || r.Life.Loading.Node.Control.State != 4 {
				t.Fatal("OnLoad receiver/Empty argument/order changed")
			}
			return nil
		},
	}
	if err := h.loadRecursive(r, s); err != nil || !slices.Equal(trace, []string{"empty", "self"}) || r.Life.Loading.Node.Control.State != 5 {
		t.Fatalf("self load: trace=%v state=%d err=%v", trace, r.Life.Loading.Node.Control.State, err)
	}
	if h.Controls[r].Occasional != nil || r.Rare != nil || r.Life.Loading.Occasional || r.Life.Loading.Node.Children != nil {
		t.Fatal("shared load allocated or synchronized legacy split fields")
	}

	_, failedHost, failed := linkDesktopSharedFieldsFirstFixture(t)
	failed.Life.Loading.Node.Control.State = 4
	boom := errors.New("SYNTHETIC Empty static failure")
	s.EventArgsEmpty = func() (any, error) { return args, boom }
	s.OnLoadVirtual = func(*linkDesktopControlRuntime, any) error {
		t.Fatal("OnLoad ran after Empty failed")
		return nil
	}
	if err := failedHost.loadRecursive(failed, s); err != boom || failed.Life.Loading.Node.Control.State != 4 || failedHost.Controls[failed].Occasional != nil {
		t.Fatalf("Empty failure effects: %v", err)
	}
}

func TestAddUserSharedLoadIncrementAdapterCapturedReceiver(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	r.Life.Loading.Node.Control.State = 4
	before := &linkDesktopControlTreeAdapter{}
	after := &linkDesktopControlTreeAdapter{}
	r.Life.Loading.Node.Adapter = before
	args := &struct{ Marker int }{Marker: 23}
	var trace []string
	s := linkDesktopAddUserSharedLoadSteps{
		EventArgsEmpty: func() (any, error) {
			trace = append(trace, "empty")
			r.Life.Loading.Node.Adapter = after
			return args, nil
		},
		AdapterOnLoadVirtual: func(actual *linkDesktopControlTreeAdapter, value any) error {
			trace = append(trace, "adapter")
			if actual != before || value != args || r.Life.Loading.Node.Adapter != after {
				t.Fatal("adapter receiver was reloaded after Empty static evaluation")
			}
			return nil
		},
		OnLoadVirtual: func(*linkDesktopControlRuntime, any) error {
			t.Fatal("self OnLoad used in selected adapter branch")
			return nil
		},
	}
	if err := h.loadRecursive(r, s); err != nil || !slices.Equal(trace, []string{"empty", "adapter"}) || r.Life.Loading.Node.Control.State != 5 {
		t.Fatalf("adapter selection: trace=%v err=%v", trace, err)
	}

	_, plainHost, plain := linkDesktopSharedFieldsFirstFixture(t)
	plain.Life.Loading.Node.Control.State = 4
	trace = nil
	s.EventArgsEmpty = func() (any, error) {
		trace = append(trace, "empty")
		plain.Life.Loading.Node.Adapter = after
		return args, nil
	}
	s.OnLoadVirtual = func(actual *linkDesktopControlRuntime, value any) error {
		trace = append(trace, "self")
		if actual != plain || value != args {
			t.Fatal("plain receiver/args changed")
		}
		return nil
	}
	s.AdapterOnLoadVirtual = func(*linkDesktopControlTreeAdapter, any) error {
		t.Fatal("Empty mutation changed the already selected no-adapter branch")
		return nil
	}
	if err := plainHost.loadRecursive(plain, s); err != nil || !slices.Equal(trace, []string{"empty", "self"}) {
		t.Fatalf("no-adapter branch changed: trace=%v err=%v", trace, err)
	}
}

func TestAddUserSharedLoadIncrementLiveCollectionAndCapturedCount(t *testing.T) {
	p, h, r := linkDesktopSharedFieldsFirstFixture(t)
	r.Life.Loading.Node.Control.State = 5
	first := sharedLoadIncrementCollection(t, r)
	countReceiver := sharedLoadIncrementCollection(t, r)
	item0Receiver := sharedLoadIncrementCollection(t, r)
	item1Receiver := sharedLoadIncrementCollection(t, r)
	restoreReceiver := sharedLoadIncrementCollection(t, r)
	left, right := sharedLoadIncrementChild(t, p, h), sharedLoadIncrementChild(t, p, h)
	h.Controls[r].Occasional = &linkDesktopAddUserOccasionalFields{linkDesktopAddUserConcreteCollectionFields: linkDesktopAddUserConcreteCollectionFields{Controls: first}}
	seed := legacy.TextFromString("prior read-only message")
	if _, err := linkDesktopAddUserConcreteSetCollectionReadOnly(first, seed); err != nil {
		t.Fatal(err)
	}
	var trace []string
	countCalls := 0
	s := linkDesktopAddUserSharedLoadSteps{
		SetCollectionReadOnly: func(c *linkDesktopControlCollectionState, value legacy.Text) (legacy.Text, error) {
			if c == first {
				trace = append(trace, "lock-first")
				if value.String() != "Parent_collections_readonly" {
					t.Fatal("wrong lock message")
				}
				h.Controls[r].Occasional = &linkDesktopAddUserOccasionalFields{linkDesktopAddUserConcreteCollectionFields: linkDesktopAddUserConcreteCollectionFields{Controls: countReceiver}}
			} else {
				trace = append(trace, "restore-current")
				if c != restoreReceiver || !slices.Equal(value, seed) {
					t.Fatal("restore did not reread current collection/use captured old message")
				}
			}
			return linkDesktopAddUserConcreteSetCollectionReadOnly(c, value)
		},
		CollectionCountVirtual: func(c *linkDesktopControlCollectionState) (int32, error) {
			trace = append(trace, "count-current")
			countCalls++
			if c != countReceiver || countCalls != 1 {
				t.Fatal("Count receiver cached or Count repeated")
			}
			h.Controls[r].Occasional.Controls = item0Receiver
			return 2, nil
		},
		CollectionItemVirtual: func(c *linkDesktopControlCollectionState, index int32) (*linkDesktopControlRuntime, error) {
			if index == 0 && c == item0Receiver {
				trace = append(trace, "item0-current")
				return left, nil
			}
			if index == 1 && c == item1Receiver {
				trace = append(trace, "item1-current")
				return right, nil
			}
			t.Fatal("Item did not reread current shared collection with captured loop index")
			return nil, nil
		},
		ChildLoadVirtual: func(child *linkDesktopControlRuntime) error {
			if child == left {
				trace = append(trace, "left")
				h.Controls[r].Occasional = &linkDesktopAddUserOccasionalFields{linkDesktopAddUserConcreteCollectionFields: linkDesktopAddUserConcreteCollectionFields{Controls: item1Receiver}}
			} else if child == right {
				trace = append(trace, "right")
				h.Controls[r].Occasional.Controls = restoreReceiver
			} else {
				t.Fatal("wrong child Load receiver")
			}
			return nil
		},
	}
	if err := h.loadRecursive(r, s); err != nil || countCalls != 1 || !slices.Equal(trace, []string{"lock-first", "count-current", "item0-current", "left", "item1-current", "right", "restore-current"}) {
		t.Fatalf("live shared fields: trace=%v count=%d err=%v", trace, countCalls, err)
	}
	if r.Owner.Lifecycle.ReadOnly[first.Collection].String() != "Parent_collections_readonly" || !slices.Equal(r.Owner.Lifecycle.ReadOnly[restoreReceiver.Collection], seed) {
		t.Fatal("read-only restore reverted the captured first collection instead of current collection")
	}
	if r.Life.Loading.Occasional || r.Life.Loading.Node.Children != nil {
		t.Fatal("shared children were projected into legacy view")
	}
}

func TestAddUserSharedLoadIncrementLateFailureRetainsEffects(t *testing.T) {
	for _, mode := range []string{"self", "child", "restore"} {
		p, h, r := linkDesktopSharedFieldsFirstFixture(t)
		r.Life.Loading.Node.Control.State = 4
		c := sharedLoadIncrementCollection(t, r)
		h.Controls[r].Occasional = &linkDesktopAddUserOccasionalFields{linkDesktopAddUserConcreteCollectionFields: linkDesktopAddUserConcreteCollectionFields{Controls: c}}
		child := sharedLoadIncrementChild(t, p, h)
		boom := errors.New("SYNTHETIC late " + mode + " failure")
		selfEffects, childEffects, readOnlyCalls := 0, 0, 0
		s := linkDesktopAddUserSharedLoadSteps{
			EventArgsEmpty: func() (any, error) { return &struct{ Marker int }{Marker: 1}, nil },
			OnLoadVirtual: func(*linkDesktopControlRuntime, any) error {
				selfEffects++
				c.Version = 23
				if mode == "self" {
					return boom
				}
				return nil
			},
			SetCollectionReadOnly: func(actual *linkDesktopControlCollectionState, value legacy.Text) (legacy.Text, error) {
				readOnlyCalls++
				if mode == "restore" && readOnlyCalls == 2 {
					return nil, boom
				}
				return linkDesktopAddUserConcreteSetCollectionReadOnly(actual, value)
			},
			CollectionCountVirtual: func(*linkDesktopControlCollectionState) (int32, error) { return 1, nil },
			CollectionItemVirtual:  func(*linkDesktopControlCollectionState, int32) (*linkDesktopControlRuntime, error) { return child, nil },
			ChildLoadVirtual: func(*linkDesktopControlRuntime) error {
				childEffects++
				child.Life.Loading.Node.Control.State = 5
				if mode == "child" {
					return boom
				}
				return nil
			},
		}
		if err := h.loadRecursive(r, s); err != boom || selfEffects != 1 || c.Version != 23 || r.Life.Loading.Node.Control.State != 4 {
			t.Fatalf("%s failure lost identity/effects or committed parent: self=%d child=%d state=%d err=%v", mode, selfEffects, childEffects, r.Life.Loading.Node.Control.State, err)
		}
		if mode == "self" {
			if childEffects != 0 || readOnlyCalls != 0 {
				t.Fatal("self failure continued into children/lock")
			}
		} else {
			if childEffects != 1 || child.Life.Loading.Node.Control.State != 5 || r.Owner.Lifecycle.ReadOnly[c.Collection].String() != "Parent_collections_readonly" {
				t.Fatal("late failure rolled back child state/read-only lock")
			}
			if mode == "child" && readOnlyCalls != 1 {
				t.Fatal("child failure ran a finally-style restore")
			}
			if mode == "restore" && readOnlyCalls != 2 {
				t.Fatal("restore failed at unexpected position")
			}
		}
	}
}

func TestAddUserSharedLoadIncrementAdvancedParentVisitsChildren(t *testing.T) {
	p, h, r := linkDesktopSharedFieldsFirstFixture(t)
	r.Life.Loading.Node.Control.State = 5
	child := sharedLoadIncrementChild(t, p, h)
	child.Life.Loading.Node.Control.State = 4
	c := sharedLoadIncrementCollection(t, r)
	h.Controls[r].Occasional = &linkDesktopAddUserOccasionalFields{linkDesktopAddUserConcreteCollectionFields: linkDesktopAddUserConcreteCollectionFields{Controls: c}}
	args := &struct{ Marker int }{Marker: 5}
	emptyCalls, childCalls, selfCalls := 0, 0, 0
	s := linkDesktopAddUserSharedLoadSteps{
		EventArgsEmpty: func() (any, error) { emptyCalls++; return args, nil },
		OnLoadVirtual: func(actual *linkDesktopControlRuntime, value any) error {
			selfCalls++
			if actual != child || value != args {
				t.Fatal("advanced parent repeated self or lost child Empty identity")
			}
			r.Life.Loading.Node.Control.State = 6
			return nil
		},
		SetCollectionReadOnly: linkDesktopAddUserConcreteSetCollectionReadOnly,
		CollectionCountVirtual: func(actual *linkDesktopControlCollectionState) (int32, error) {
			if actual != c {
				t.Fatal("wrong collection count receiver")
			}
			return 1, nil
		},
		CollectionItemVirtual: func(actual *linkDesktopControlCollectionState, index int32) (*linkDesktopControlRuntime, error) {
			if actual != c || index != 0 {
				t.Fatal("wrong collection item receiver/index")
			}
			return child, nil
		},
	}
	s.ChildLoadVirtual = func(actual *linkDesktopControlRuntime) error { childCalls++; return h.loadRecursive(actual, s) }
	if err := h.loadRecursive(r, s); err != nil || emptyCalls != 1 || childCalls != 1 || selfCalls != 1 || child.Life.Loading.Node.Control.State != 5 || r.Life.Loading.Node.Control.State != 6 {
		t.Fatalf("advanced parent/child: empty=%d child=%d self=%d parent=%d err=%v", emptyCalls, childCalls, selfCalls, r.Life.Loading.Node.Control.State, err)
	}
	if child.Life.Loading.Node.Children != nil || r.Life.Loading.Node.Children != nil || child.Life.Loading.Occasional || r.Life.Loading.Occasional || h.Controls[child].Occasional != nil {
		t.Fatal("shared recursion allocated/projected children or occasional fields")
	}
}

func TestAddUserSharedLoadIncrementMissingProvidersAndNulls(t *testing.T) {
	for _, mode := range []string{"empty", "self", "adapter", "read-only", "count", "item", "child", "nil-count", "nil-item", "nil-child", "item-error", "nil-restore"} {
		p, h, r := linkDesktopSharedFieldsFirstFixture(t)
		r.Life.Loading.Node.Control.State = 5
		c := sharedLoadIncrementCollection(t, r)
		h.Controls[r].Occasional = &linkDesktopAddUserOccasionalFields{linkDesktopAddUserConcreteCollectionFields: linkDesktopAddUserConcreteCollectionFields{Controls: c}}
		child := sharedLoadIncrementChild(t, p, h)
		boom := errors.New("SYNTHETIC Item failure")
		s := linkDesktopAddUserSharedLoadSteps{}
		want := ""
		switch mode {
		case "empty", "self", "adapter":
			r.Life.Loading.Node.Control.State = 4
			want = "EventArgs.Empty"
			if mode != "empty" {
				s.EventArgsEmpty = func() (any, error) { return nil, nil }
				want = "Control.OnLoad"
			}
			if mode == "adapter" {
				r.Life.Loading.Node.Adapter = &linkDesktopControlTreeAdapter{}
				want = "ControlAdapter.OnLoad"
			}
		case "read-only":
			want = "SetCollectionReadOnly"
		default:
			s.SetCollectionReadOnly = linkDesktopAddUserConcreteSetCollectionReadOnly
			want = "ControlCollection.Count"
			if mode != "count" {
				s.CollectionCountVirtual = func(*linkDesktopControlCollectionState) (int32, error) { return 1, nil }
				want = "ControlCollection.Item"
			}
			if mode == "nil-count" {
				s.SetCollectionReadOnly = func(actual *linkDesktopControlCollectionState, value legacy.Text) (legacy.Text, error) {
					h.Controls[r].Occasional.Controls = nil
					return linkDesktopAddUserConcreteSetCollectionReadOnly(actual, value)
				}
				want = "NullReferenceException"
			}
			if mode == "nil-item" {
				s.CollectionCountVirtual = func(*linkDesktopControlCollectionState) (int32, error) {
					h.Controls[r].Occasional.Controls = nil
					return 1, nil
				}
				want = "NullReferenceException"
			}
			if mode == "child" || mode == "nil-child" || mode == "item-error" {
				s.CollectionItemVirtual = func(*linkDesktopControlCollectionState, int32) (*linkDesktopControlRuntime, error) {
					if mode == "item-error" {
						return nil, boom
					}
					if mode == "nil-child" {
						return nil, nil
					}
					return child, nil
				}
				want = "child LoadRecursive"
				if mode == "nil-child" {
					want = "NullReferenceException"
				}
			}
			if mode == "nil-restore" {
				s.CollectionCountVirtual = func(*linkDesktopControlCollectionState) (int32, error) {
					h.Controls[r].Occasional.Controls = nil
					return 0, nil
				}
				want = "NullReferenceException"
			}
		}
		err := h.loadRecursive(r, s)
		if mode == "item-error" {
			if err != boom {
				t.Fatalf("Item error must precede child-null failure: %v", err)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s provider/null ordering: err=%v want=%s", mode, err, want)
		}
		if r.Life.Loading.Node.Control.State != 5 && mode != "empty" && mode != "self" && mode != "adapter" {
			t.Fatal("failure changed advanced parent state")
		}
		if r.Life.Loading.Node.Children != nil || r.Life.Loading.Occasional {
			t.Fatal("failed shared load synchronized legacy fields")
		}
	}

	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	r.Life.Loading.Node.Control.State = 5
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) {
		t.Fatal("read allocated absent shared fields")
		return nil, nil
	}
	if err := h.loadRecursive(r, linkDesktopAddUserSharedLoadSteps{}); err != nil || h.Controls[r].Occasional != nil {
		t.Fatalf("absent shared fields must skip child callbacks: %v", err)
	}
	if err := h.loadRecursive(nil, linkDesktopAddUserSharedLoadSteps{}); err == nil || !strings.Contains(err.Error(), "NullReferenceException") {
		t.Fatalf("nil receiver: %v", err)
	}
	c := sharedLoadIncrementCollection(t, r)
	h.Controls[r].Occasional = &linkDesktopAddUserOccasionalFields{linkDesktopAddUserConcreteCollectionFields: linkDesktopAddUserConcreteCollectionFields{Controls: c}}
	s := linkDesktopAddUserSharedLoadSteps{SetCollectionReadOnly: linkDesktopAddUserConcreteSetCollectionReadOnly, CollectionCountVirtual: func(*linkDesktopControlCollectionState) (int32, error) { return 0, nil }}
	if err := h.loadRecursive(r, s); err != nil || r.Owner.Lifecycle.ReadOnly[c.Collection] != nil {
		t.Fatalf("empty collection must restore without Item/child providers: %v", err)
	}
}
