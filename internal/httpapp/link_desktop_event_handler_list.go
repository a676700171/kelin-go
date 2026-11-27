package httpapp

// Bodies from System 2.0 EventHandlerList 060007A9/060007B0/
// 060007AB/060007AD/060007B1 and ListEntry 060007B2. Steps are external
// execution bindings, not additional CLR fields or native delegate semantics.
type linkDesktopEventHandlerEntry struct {
	Next    *linkDesktopEventHandlerEntry
	Key     any
	Handler any
}

type linkDesktopEventHandlerListSteps struct {
	// beq compares CLR object references, not strings/values or Go interfaces.
	// The provider must reject unmodeled object identities, not guess equality.
	ReferenceEqual       func(left, right any) (bool, error)
	Combine              func(left, right any) (any, error)
	Remove               func(source, value any) (any, error)
	ParentCanRaiseEvents func(parent any) (bool, error)
	NewEntry             func(key, handler any, next *linkDesktopEventHandlerEntry) (*linkDesktopEventHandlerEntry, error)
}

type linkDesktopEventHandlerList struct {
	Head   *linkDesktopEventHandlerEntry
	Parent any
	Steps  linkDesktopEventHandlerListSteps
}

// The selected parameterless ctor only calls Object.ctor. It neither creates
// an entry nor installs a parent; the Component-argument ctor was not selected.
func newLinkDesktopEventHandlerList(steps linkDesktopEventHandlerListSteps) *linkDesktopEventHandlerList {
	return &linkDesktopEventHandlerList{Steps: steps}
}

func newLinkDesktopEventHandlerEntry(key, handler any, next *linkDesktopEventHandlerEntry) *linkDesktopEventHandlerEntry {
	entry := &linkDesktopEventHandlerEntry{}
	entry.Next = next
	entry.Key = key
	entry.Handler = handler
	return entry
}

func linkDesktopEventHandlerListReceiver(value any) (*linkDesktopEventHandlerList, error) {
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "EventHandlerList receiver")
	}
	list, ok := value.(*linkDesktopEventHandlerList)
	if !ok {
		return nil, linkDesktopStateObjectPending("actual EventHandlerList receiver type")
	}
	return list, nil
}

func (list *linkDesktopEventHandlerList) find(key any) (*linkDesktopEventHandlerEntry, error) {
	if list == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "EventHandlerList.Find head load")
	}
	entry := list.Head
	for entry != nil {
		if list.Steps.ReferenceEqual == nil {
			return nil, linkDesktopStateObjectPending("EventHandlerList.Find object reference comparison")
		}
		equal, err := list.Steps.ReferenceEqual(entry.Key, key)
		if err != nil {
			return nil, err
		}
		if equal {
			return entry, nil
		}
		// Read next from the captured current entry, not a fresh head lookup.
		entry = entry.Next
	}
	return entry, nil
}

func (list *linkDesktopEventHandlerList) item(key any) (any, error) {
	if list == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "EventHandlerList.get_Item parent load")
	}
	if !linkDesktopControlStateNull(list.Parent) {
		parent := list.Parent
		if linkDesktopControlStateNull(parent) {
			return nil, linkDesktopStateFailure("NullReferenceException", "Component.get_CanRaiseEventsInternal")
		}
		if list.Steps.ParentCanRaiseEvents == nil {
			return nil, linkDesktopStateObjectPending("actual Component.get_CanRaiseEventsInternal provider")
		}
		allowed, err := list.Steps.ParentCanRaiseEvents(parent)
		if err != nil || !allowed {
			return nil, err
		}
	}
	entry, err := list.find(key)
	if err != nil || entry == nil {
		return nil, err
	}
	return entry.Handler, nil
}

func (list *linkDesktopEventHandlerList) addHandler(key, handler any) error {
	entry, err := list.find(key)
	if err != nil {
		return err
	}
	if entry != nil {
		if list.Steps.Combine == nil {
			return linkDesktopStateObjectPending("actual Delegate.Combine(Delegate,Delegate) provider")
		}
		combined, err := list.Steps.Combine(entry.Handler, handler)
		if err != nil {
			return err
		}
		// The original stfld retains its entry receiver across Combine. A provider
		// may mutate/detach that entry; earlier side effects are never rolled back.
		entry.Handler = combined
		return nil
	}
	next := list.Head
	var created *linkDesktopEventHandlerEntry
	if list.Steps.NewEntry != nil {
		created, err = list.Steps.NewEntry(key, handler, next)
	} else {
		created = newLinkDesktopEventHandlerEntry(key, handler, next)
	}
	if err != nil {
		return err
	}
	if created == nil {
		return linkDesktopStateObjectPending("EventHandlerList.ListEntry newobj returned null")
	}
	// Commit only after the complete constructor returns, overriding a head
	// change made by that callback but not undoing any other earlier mutation.
	list.Head = created
	return nil
}

func (list *linkDesktopEventHandlerList) removeHandler(key, handler any) error {
	entry, err := list.find(key)
	if err != nil || entry == nil {
		return err
	}
	if list.Steps.Remove == nil {
		return linkDesktopStateObjectPending("actual Delegate.Remove(Delegate,Delegate) provider")
	}
	removed, err := list.Steps.Remove(entry.Handler, handler)
	if err != nil {
		return err
	}
	// No unlink occurs, including when Remove returns null. Keep the captured
	// receiver if a provider changed head/next or detached it during Remove.
	entry.Handler = removed
	return nil
}

// The untyped boundary is for the same shared-field get_Item call. It does not
// manufacture a table for an unknown value or read an old owner.Events map.
func linkDesktopEventHandlerListItem(value, key any) (any, error) {
	list, err := linkDesktopEventHandlerListReceiver(value)
	if err != nil {
		return nil, err
	}
	return list.item(key)
}
