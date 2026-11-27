package render

// String objects, isinst, receiver checks and virtual Object calls are runtime
// providers. No Go pointer equality or String hash substitutes these calls.
type LinkDesktopListItemEqualitySteps struct {
	Item              any
	IsListItem        func(value any) (any, error)
	NonvirtualValue   func(item any) (any, error)
	NonvirtualText    func(item any) (any, error)
	OtherValue        func(item any) (any, error)
	OtherText         func(item any) (any, error)
	CheckItemReceiver func(item any) error
	StringEquals      func(receiver, argument any) (bool, error)
	ObjectGetHashCode func(receiver any) (int32, error)
	CombineHashCodes  func(valueHash, textHash int32) (int32, error)
}

func linkDesktopListItemEqualityPending(stage string) error {
	return linkDesktopStandardControlPending("ListItem equality " + stage)
}

func (p LinkDesktopListItemEqualitySteps) compare(other any, text bool) (bool, error) {
	selfGetter, otherGetter := p.NonvirtualValue, p.OtherValue
	property := "Value"
	if text {
		selfGetter, otherGetter = p.NonvirtualText, p.OtherText
		property = "Text"
	}
	if selfGetter == nil {
		return false, linkDesktopListItemEqualityPending("nonvirtual self get_" + property)
	}
	receiver, err := selfGetter(p.Item)
	if err != nil {
		return false, err
	}
	if otherGetter == nil {
		return false, linkDesktopListItemEqualityPending("callvirt other get_" + property)
	}
	argument, err := otherGetter(other)
	if err != nil {
		return false, err
	}
	if p.StringEquals == nil {
		return false, linkDesktopListItemEqualityPending("callvirt String.Equals(String)")
	}
	return p.StringEquals(receiver, argument)
}

// Original Equals RVA1208268/51: isinst first, Value comparison first. Even
// self==other executes the getters; the body has no reference-equality shortcut.
func EqualLinkDesktopListItem(p LinkDesktopListItemEqualitySteps, value any) (bool, error) {
	if p.IsListItem == nil {
		return false, linkDesktopListItemEqualityPending("isinst ListItem")
	}
	other, err := p.IsListItem(value)
	if err != nil || other == nil {
		return false, err
	}
	equal, err := p.compare(other, false)
	if err != nil || !equal {
		return equal, err
	}
	return p.compare(other, true)
}

func (p LinkDesktopListItemEqualitySteps) hash(text bool) (int32, error) {
	getter, property := p.NonvirtualValue, "Value"
	if text {
		getter, property = p.NonvirtualText, "Text"
	}
	if getter == nil {
		return 0, linkDesktopListItemEqualityPending("nonvirtual self get_" + property)
	}
	value, err := getter(p.Item)
	if err != nil {
		return 0, err
	}
	if p.ObjectGetHashCode == nil {
		return 0, linkDesktopListItemEqualityPending("callvirt Object.GetHashCode")
	}
	return p.ObjectGetHashCode(value)
}

// Original GetHashCode RVA1208239/28 calls virtual Object.GetHashCode on the
// Value object BEFORE reading Text, then combines the two exact Int32 results.
func HashLinkDesktopListItem(p LinkDesktopListItemEqualitySteps) (int32, error) {
	valueHash, err := p.hash(false)
	if err != nil {
		return 0, err
	}
	textHash, err := p.hash(true)
	if err != nil {
		return 0, err
	}
	if p.CombineHashCodes == nil {
		return 0, linkDesktopListItemEqualityPending("static CombineHashCodes(Int32,Int32)")
	}
	return p.CombineHashCodes(valueHash, textHash)
}

// Original helper RVA1515053/8 is shl(5),add,xor without overflow checking.
func CombineLinkDesktopListItemHashCodes(valueHash, textHash int32) int32 {
	return int32((uint32(valueHash)<<5)+uint32(valueHash)) ^ textHash
}

// Select the original nonvirtual getter bodies for the OTHER callvirt sites
// only with a real receiver-check provider; preserve explicitly supplied hosts.
func LinkDesktopListItemEqualityBodyBindings(p LinkDesktopListItemEqualitySteps) LinkDesktopListItemEqualitySteps {
	if p.OtherValue == nil {
		template := p
		p.OtherValue = func(item any) (any, error) {
			if template.CheckItemReceiver == nil {
				return nil, linkDesktopListItemEqualityPending("callvirt ListItem receiver check")
			}
			if err := template.CheckItemReceiver(item); err != nil {
				return nil, err
			}
			if template.NonvirtualValue == nil {
				return nil, linkDesktopListItemEqualityPending("nonvirtual other get_Value")
			}
			return template.NonvirtualValue(item)
		}
	}
	if p.OtherText == nil {
		template := p
		p.OtherText = func(item any) (any, error) {
			if template.CheckItemReceiver == nil {
				return nil, linkDesktopListItemEqualityPending("callvirt ListItem receiver check")
			}
			if err := template.CheckItemReceiver(item); err != nil {
				return nil, err
			}
			if template.NonvirtualText == nil {
				return nil, linkDesktopListItemEqualityPending("nonvirtual other get_Text")
			}
			return template.NonvirtualText(item)
		}
	}
	if p.CombineHashCodes == nil {
		p.CombineHashCodes = func(valueHash, textHash int32) (int32, error) {
			return CombineLinkDesktopListItemHashCodes(valueHash, textHash), nil
		}
	}
	return p
}
