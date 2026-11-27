package httpapp

import (
	"errors"
	"testing"
)

// Delegate markers and injected callbacks are SYNTHETIC. Only the captured
// table bodies are qualified here, not CLR Delegate operations or a real Page.
func TestLinkDesktopEventTableFirstDefaultsAndReferenceKeys(t *testing.T) {
	list := newLinkDesktopEventHandlerList(linkDesktopEventHandlerListSteps{})
	if list.Head != nil || list.Parent != nil {
		t.Fatal("default constructor allocated a node or parent")
	}
	if got, err := list.item(nil); err != nil || got != nil {
		t.Fatal("empty item required a comparison provider")
	}
	if err := list.removeHandler(nil, nil); err != nil {
		t.Fatal("empty Remove called a missing delegate provider")
	}
	list.Steps.ReferenceEqual = linkDesktopInputEventKeyReferenceEqual
	k1, k2 := &linkDesktopInputEventKey{marker: 30}, &linkDesktopInputEventKey{marker: 30}
	handler := &struct{ ID int }{1}
	if err := list.addHandler(k1, handler); err != nil {
		t.Fatal(err)
	}
	if got, err := list.item(k1); err != nil || got != handler {
		t.Fatal("identical key did not find the stored handler")
	}
	if got, err := list.item(k2); err != nil || got != nil {
		t.Fatal("equal key values were mistaken for object identity")
	}
	if _, err := list.item("unmodeled key"); err == nil {
		t.Fatal("string value silently received reference semantics")
	}
	if err := list.addHandler(nil, nil); err != nil || list.Head.Next == nil || list.Head.Key != nil || list.Head.Handler != nil {
		t.Fatal("null key/handler was dropped instead of stored in a new head")
	}
	if entry, err := list.find(nil); err != nil || entry != list.Head {
		t.Fatal("null reference key lookup changed")
	}
}

func TestLinkDesktopEventTableFirstCapturedNodeAndRetainedNull(t *testing.T) {
	key := &linkDesktopInputEventKey{marker: 31}
	old, value, combined := &struct{ ID int }{1}, &struct{ ID int }{2}, &struct{ ID int }{3}
	list := newLinkDesktopEventHandlerList(linkDesktopEventHandlerListSteps{ReferenceEqual: linkDesktopInputEventKeyReferenceEqual})
	if err := list.addHandler(key, old); err != nil {
		t.Fatal(err)
	}
	captured := list.Head
	other := newLinkDesktopEventHandlerEntry(nil, nil, nil)
	list.Steps.Combine = func(a, b any) (any, error) {
		if a != old || b != value {
			t.Fatal("Combine operands changed")
		}
		list.Head = other
		return combined, nil
	}
	if err := list.addHandler(key, value); err != nil || list.Head != other || captured.Handler != combined {
		t.Fatal("Combine stored through a fresh head rather than its captured entry")
	}
	list.Head = captured
	list.Steps.Remove = func(a, b any) (any, error) {
		if a != combined || b != value {
			t.Fatal("Remove operands changed")
		}
		return nil, nil
	}
	if err := list.removeHandler(key, value); err != nil || list.Head != captured || captured.Handler != nil {
		t.Fatal("Remove unlinked a null-handler node")
	}
	boom := errors.New("synthetic delegate failure")
	list.Steps.Combine = func(a, b any) (any, error) {
		captured.Next = other
		return combined, boom
	}
	if err := list.addHandler(key, value); err != boom || captured.Handler != nil || captured.Next != other {
		t.Fatal("failed Combine committed its result or rolled back earlier mutations")
	}
	list.Steps.Remove = nil
	if err := list.removeHandler(key, value); err == nil {
		t.Fatal("existing entry hid a missing Remove provider")
	}
}

func TestLinkDesktopEventTableFirstParentAndEntryCommitOrder(t *testing.T) {
	key := &linkDesktopInputEventKey{marker: 32}
	list := newLinkDesktopEventHandlerList(linkDesktopEventHandlerListSteps{})
	list.Parent = &struct{ ID int }{1}
	list.Head = newLinkDesktopEventHandlerEntry(key, "synthetic handler", nil)
	list.Steps.ParentCanRaiseEvents = func(any) (bool, error) { return false, nil }
	if got, err := list.item(key); err != nil || got != nil {
		t.Fatal("parent-false branch tried a missing comparison provider")
	}
	list.Steps.ParentCanRaiseEvents = nil
	if _, err := list.item(key); err == nil {
		t.Fatal("nonnull parent used an invented CanRaiseEvents value")
	}
	list.Parent, list.Head = nil, nil
	mutated := newLinkDesktopEventHandlerEntry(nil, nil, nil)
	created := newLinkDesktopEventHandlerEntry(key, nil, nil)
	boom := errors.New("synthetic ListEntry constructor failure")
	list.Steps.NewEntry = func(k, handler any, next *linkDesktopEventHandlerEntry) (*linkDesktopEventHandlerEntry, error) {
		if k != key || next != nil {
			t.Fatal("newobj did not capture the old head")
		}
		list.Head = mutated
		return created, boom
	}
	if err := list.addHandler(key, nil); err != boom || list.Head != mutated {
		t.Fatal("failed newobj committed its return or rolled back its mutation")
	}
	list.Head = nil
	list.Steps.NewEntry = func(k, handler any, next *linkDesktopEventHandlerEntry) (*linkDesktopEventHandlerEntry, error) {
		list.Head = mutated
		return newLinkDesktopEventHandlerEntry(k, handler, next), nil
	}
	if err := list.addHandler(key, nil); err != nil || list.Head == mutated || list.Head.Next != nil || list.Head.Key != key {
		t.Fatal("successful newobj failed its final head store")
	}
	var null *linkDesktopEventHandlerList
	if _, err := null.item(key); err == nil {
		t.Fatal("null table receiver succeeded")
	}
	if _, err := linkDesktopEventHandlerListItem(&struct{ ID int }{1}, key); err == nil {
		t.Fatal("unknown receiver manufactured a linked table")
	}
}
