package httpapp

import (
	"sync"

	"kelin-go/internal/legacy"
)

type linkDesktopEventSupportType struct {
	GetCustomAttributes func(inherit bool) ([]any, error)
}

type linkDesktopEventSupportAttribute struct{ marker byte }

// These are explicit original type selections, not inheritance-based defaults.
// PE attributes: TextBox02000665/Button020004D6/DropDownList0200056E have the
// support attribute; ListControl020004CF does not. Reflection passes inherit=false.
var linkDesktopTextBoxEventSupportType = &linkDesktopEventSupportType{
	GetCustomAttributes: func(bool) ([]any, error) {
		return []any{&linkDesktopEventSupportAttribute{}}, nil
	},
}

type linkDesktopEventSupportCache struct {
	mu     sync.Mutex
	Values map[*linkDesktopEventSupportType]any
}

var linkDesktopApplicationEventSupportCache = &linkDesktopEventSupportCache{
	Values: make(map[*linkDesktopEventSupportType]any),
}

func (c *linkDesktopEventSupportCache) supports(typ *linkDesktopEventSupportType) (bool, error) {
	if c == nil || c.Values == nil {
		return false, linkDesktopStateObjectPending("SupportsEventValidation synchronized type cache")
	}
	if typ == nil {
		return false, linkDesktopStateFailure("ArgumentNullException", "Hashtable type key")
	}
	// Synchronized Hashtable locks each operation, not the whole reflection call.
	c.mu.Lock()
	value := c.Values[typ]
	c.mu.Unlock()
	if value != nil {
		supported, ok := value.(bool)
		if !ok {
			return false, linkDesktopStateFailure("InvalidCastException", "event support unbox Boolean")
		}
		return supported, nil
	}
	if typ.GetCustomAttributes == nil {
		return false, linkDesktopStateObjectPending("runtime Type.GetCustomAttributes(false)")
	}
	attributes, err := typ.GetCustomAttributes(false)
	if err != nil {
		return false, err
	}
	supported := len(attributes) > 0
	c.mu.Lock()
	c.Values[typ] = supported
	c.mu.Unlock()
	return supported, nil
}

// Resolve the Page through the existing same-owner services/persister/event
// registries. No copied Page fields or independent ClientScript instance.
func linkDesktopInputDispatchPage(owner *linkDesktopPageDispatchOwner, value any) (*linkDesktopPageDispatch, error) {
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "Page event service receiver")
	}
	if owner == nil || owner.Events == nil || owner.Events.Persisters == nil || owner.Events.Persisters.ControlState == nil || owner.Events.Persisters.ControlState.Services == nil {
		return nil, linkDesktopStateObjectPending("input Page owner chain")
	}
	persisters := owner.Events.Persisters
	services, err := persisters.ControlState.Services.page(value)
	if err != nil {
		return nil, err
	}
	state := persisters.ControlState.Pages[services]
	persister := persisters.Pages[state]
	event := owner.Events.Pages[persister]
	page := owner.Pages[event]
	if page == nil || page.Owner != owner || page.Event != event {
		return nil, linkDesktopStateObjectPending("input Page not registered in same dispatch owner")
	}
	return page, nil
}

func linkDesktopControlValidateInputEvent(owner *linkDesktopPageDispatchOwner, control *linkDesktopControlRuntime, cache *linkDesktopEventSupportCache, runtimeType func() (*linkDesktopEventSupportType, error), id, argument legacy.Text) error {
	if control == nil || control.Life == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control.ValidateEvent receiver")
	}
	first, err := control.Life.page()
	if err != nil || linkDesktopControlStateNull(first) {
		return err
	}
	if runtimeType == nil {
		return linkDesktopStateObjectPending("Control.GetType event support binding")
	}
	typ, err := runtimeType()
	if err != nil {
		return err
	}
	supported, err := cache.supports(typ)
	if err != nil || !supported {
		return err
	}
	second, err := control.Life.page()
	if err != nil {
		return err
	}
	page, err := linkDesktopInputDispatchPage(owner, second)
	if err != nil {
		return err
	}
	script, err := page.Event.clientScript()
	if err != nil {
		return err
	}
	return script.validate(id, argument)
}
