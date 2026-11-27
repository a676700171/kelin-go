package render

import "kelin-go/internal/legacy"

// All fields and allocations belong to the same runtime ListItem. Constructor,
// AttributeCollection count and StateBag semantics are B-owned adapters.
type LinkDesktopListItemReadonlySteps struct {
	Item                   any
	EnabledField           func(item any) (bool, error)
	SelectedField          func(item any) (bool, error)
	TextField              func(item any) (legacy.Text, error)
	ValueField             func(item any) (legacy.Text, error)
	AttributesField        func(item any) (any, error)
	StoreAttributes        func(item, attributes any) error
	NewStateBag            func(ignoreCase bool) (any, error)
	NewAttributeCollection func(bag any) (any, error)
	AttributeCount         func(attributes any) (int32, error)
}

func linkDesktopListItemReadonlyPending(stage string) error {
	return linkDesktopStandardControlPending("ListItem readonly " + stage)
}
func ReadLinkDesktopListItemEnabled(p LinkDesktopListItemReadonlySteps) (bool, error) {
	if p.EnabledField == nil {
		return false, linkDesktopListItemReadonlyPending("ldfld enabled")
	}
	return p.EnabledField(p.Item)
}
func ReadLinkDesktopListItemSelected(p LinkDesktopListItemReadonlySteps) (bool, error) {
	if p.SelectedField == nil {
		return false, linkDesktopListItemReadonlyPending("ldfld selected")
	}
	return p.SelectedField(p.Item)
}
func (p LinkDesktopListItemReadonlySteps) attributes() (any, error) {
	if p.AttributesField == nil {
		return nil, linkDesktopListItemReadonlyPending("ldfld _attributes")
	}
	return p.AttributesField(p.Item)
}

// Original HasAttributes25 tests one field, then rereads it for Count > 0.
// This is not get_Attributes and must not create a collection for an unset item.
func ReadLinkDesktopListItemHasAttributes(p LinkDesktopListItemReadonlySteps) (bool, error) {
	attributes, err := p.attributes()
	if err != nil || attributes == nil {
		return false, err
	}
	attributes, err = p.attributes()
	if err != nil {
		return false, err
	}
	if p.AttributeCount == nil {
		return false, linkDesktopListItemReadonlyPending("AttributeCollection.get_Count")
	}
	count, err := p.AttributeCount(attributes)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Original Attributes32 constructs StateBag(true), then AttributeCollection,
// stores the actual owner's field and returns a fresh read. There is NO Track
// call, including after allocation; do not infer one from ListItem state flags.
func ReadLinkDesktopListItemAttributes(p LinkDesktopListItemReadonlySteps) (any, error) {
	attributes, err := p.attributes()
	if err != nil {
		return nil, err
	}
	if attributes == nil {
		if p.NewStateBag == nil {
			return nil, linkDesktopListItemReadonlyPending("new StateBag(true)")
		}
		bag, err := p.NewStateBag(true)
		if err != nil {
			return nil, err
		}
		if p.NewAttributeCollection == nil {
			return nil, linkDesktopListItemReadonlyPending("new AttributeCollection(StateBag)")
		}
		attributes, err = p.NewAttributeCollection(bag)
		if err != nil {
			return nil, err
		}
		if p.StoreAttributes == nil {
			return nil, linkDesktopListItemReadonlyPending("stfld _attributes")
		}
		if err := p.StoreAttributes(p.Item, attributes); err != nil {
			return nil, err
		}
	}
	return p.attributes()
}

func (p LinkDesktopListItemReadonlySteps) textField(name string) (legacy.Text, error) {
	switch name {
	case "text":
		if p.TextField == nil {
			return nil, linkDesktopListItemReadonlyPending("ldfld text")
		}
		return p.TextField(p.Item)
	case "value":
		if p.ValueField == nil {
			return nil, linkDesktopListItemReadonlyPending("ldfld value")
		}
		return p.ValueField(p.Item)
	default:
		return nil, linkDesktopListItemReadonlyPending("unobserved field " + name)
	}
}

// Both getter bodies are 36 IL bytes. Null alone enables fallback. A selected
// field is read again for the return, so its later value can itself be null.
func (p LinkDesktopListItemReadonlySteps) text(primary, secondary string) (legacy.Text, error) {
	value, err := p.textField(primary)
	if err != nil {
		return nil, err
	}
	if value != nil {
		return p.textField(primary)
	}
	value, err = p.textField(secondary)
	if err != nil {
		return nil, err
	}
	if value != nil {
		return p.textField(secondary)
	}
	return legacy.Text{}, nil
}
func ReadLinkDesktopListItemText(p LinkDesktopListItemReadonlySteps) (legacy.Text, error) {
	return p.text("text", "value")
}
func ReadLinkDesktopListItemValue(p LinkDesktopListItemReadonlySteps) (legacy.Text, error) {
	return p.text("value", "text")
}

// Only a callback dispatcher for the existing ListControl renderer, not CLR API.
func ReadLinkDesktopListItemBoolean(p LinkDesktopListItemReadonlySteps, property string) (bool, error) {
	switch property {
	case "Enabled":
		return ReadLinkDesktopListItemEnabled(p)
	case "Selected":
		return ReadLinkDesktopListItemSelected(p)
	case "HasAttributes":
		return ReadLinkDesktopListItemHasAttributes(p)
	default:
		return false, linkDesktopListItemReadonlyPending("unobserved Boolean " + property)
	}
}

// Replace only the four ListItem getter callbacks. The live item argument is
// forwarded each time; items, count, Page/events/writer/attribute rendering stay.
func LinkDesktopListItemStandardRenderSteps(p LinkDesktopStandardListRenderSteps, h LinkDesktopListItemReadonlySteps) LinkDesktopStandardListRenderSteps {
	p.ItemBoolean = func(item any, property string) (bool, error) {
		steps := h
		steps.Item = item
		return ReadLinkDesktopListItemBoolean(steps, property)
	}
	p.ItemValue = func(item any) (legacy.Text, error) {
		steps := h
		steps.Item = item
		return ReadLinkDesktopListItemValue(steps)
	}
	p.ItemText = func(item any) (legacy.Text, error) {
		steps := h
		steps.Item = item
		return ReadLinkDesktopListItemText(steps)
	}
	p.ItemAttributes = func(item any) (any, error) {
		steps := h
		steps.Item = item
		return ReadLinkDesktopListItemAttributes(steps)
	}
	return p
}
