package httpapp

import (
	"errors"
	"slices"
	"testing"
)

// Only the two entry bodies and canonical linked-table wiring are real source
// implementations here. Delegate objects/native/virtual callbacks are SYNTHETIC.
func TestLinkDesktopDelegateEntryFirstCanonicalTableBinding(t *testing.T) {
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	owner := &linkDesktopControlRuntimeOwner{Lifecycle: life}
	provider, err := newLinkDesktopAddUserOrderedProvider(owner, linkDesktopAddUserOrderedProviderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	button, err := provider.allocate(linkDesktopAddUserOrderedButton)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := newLinkDesktopAddUserSharedFieldHost(provider, linkDesktopAddUserSharedFieldSteps{})
	if err != nil {
		t.Fatal(err)
	}
	if err := fields.bindControl(button.Runtime); err != nil {
		t.Fatal(err)
	}
	host := &linkDesktopAddUserSharedEventDispatchHost{Fields: fields}
	foreign := linkDesktopEventHandlerListSteps{Combine: func(any, any) (any, error) { t.Fatal("foreign slot entered"); return nil, nil }}
	if err := bindLinkDesktopAddUserEventTableDelegateEntries(host, foreign, linkDesktopDelegateEntrySteps{}); !errors.Is(err, errLinkDesktopStateObjectPending) || fields.Steps.NewEvents != nil || host.Steps.EventItem != nil {
		t.Fatal("occupied entry slot mutated a fresh host")
	}
	left, right, combined := &struct{ ID int }{1}, &struct{ ID int }{2}, &struct{ ID int }{3}
	trace := []string{}
	var table *linkDesktopEventHandlerList
	delegateSteps := linkDesktopDelegateEntrySteps{
		InternalEqualTypes: func(a, b any) (bool, error) {
			trace = append(trace, "types")
			if a != left || b != right {
				t.Fatal("table removal changed entry arguments")
			}
			return true, nil
		},
		RemoveImpl: func(a, b any) (any, error) {
			trace = append(trace, "remove")
			if a != left || b != right {
				t.Fatal("virtual removal changed receiver/value")
			}
			return nil, nil
		},
		CombineImpl: func(a, b any) (any, error) {
			trace = append(trace, "combine")
			if a != left || b != right {
				t.Fatal("virtual combine changed receiver/value")
			}
			// The source stfld still targets the captured entry after this effect.
			table.Head = nil
			return combined, nil
		},
	}
	if err := bindLinkDesktopAddUserEventTableDelegateEntries(host, linkDesktopEventHandlerListSteps{}, delegateSteps); err != nil {
		t.Fatal(err)
	}
	valueTable, err := fields.events(button.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	table, err = linkDesktopEventHandlerListReceiver(valueTable)
	if err != nil {
		t.Fatal(err)
	}
	key := linkDesktopButtonClickKey
	if err := table.addHandler(key, left); err != nil {
		t.Fatal(err)
	}
	entry := table.Head
	if err := table.removeHandler(key, right); err != nil || entry.Handler != nil || table.Head != entry || !slices.Equal(trace, []string{"types", "remove"}) {
		t.Fatal("table did not retain the null removal result after actual entry calls")
	}
	trace = nil
	if err := table.addHandler(key, left); err != nil || entry.Handler != left || len(trace) != 0 {
		t.Fatal("null-node Combine skipped the captured entry short circuit")
	}
	if err := table.addHandler(key, right); err != nil || entry.Handler != combined || table.Head != nil || !slices.Equal(trace, []string{"combine"}) {
		t.Fatal("Combine invented a type gate or stored to a fresh head instead of its captured node")
	}
	if err := bindLinkDesktopAddUserEventTableDelegateEntries(host, linkDesktopEventHandlerListSteps{}, delegateSteps); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("table entry bindings were silently replaced")
	}
}
