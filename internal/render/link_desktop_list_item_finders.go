package render

import "kelin-go/internal/legacy"

// Providers preserve the live ArrayList enumerator, exact casts and CLR calls.
type LinkDesktopListItemFinderSteps struct {
	Collection        any
	ReadList          func(collection any) (any, error)
	GetEnumerator     func(list any) (any, error)
	MoveNext          func(enumerator any) (bool, error)
	Current           func(enumerator any) (any, error)
	CastItem          func(value any) (any, error)
	ItemText          func(item any) (legacy.Text, error)
	ItemValue         func(item any) (legacy.Text, error)
	ItemEnabled       func(item any) (bool, error)
	CheckItemReceiver func(item any) error
	StringEquals      func(receiver, argument legacy.Text) (bool, error)
	AsDisposable      func(enumerator any) (any, error)
	Dispose           func(disposable any) error
	TextInternal      func(collection any, text legacy.Text, includeDisabled bool) (int32, error)
	ValueInternal     func(collection any, value legacy.Text, includeDisabled bool) (int32, error)
	ListItem          func(list any, index int32) (any, error)
}

func linkDesktopListItemFinderPending(stage string) error {
	return linkDesktopStandardControlPending("ListItem finder " + stage)
}

func (p LinkDesktopListItemFinderSteps) list() (any, error) {
	if p.ReadList == nil {
		return nil, linkDesktopListItemFinderPending("ldfld listItems")
	}
	return p.ReadList(p.Collection)
}

// The original [14,71) finally always isinst-checks the captured enumerator.
// A finally failure replaces a body failure or a successful leave/return.
func (p LinkDesktopListItemFinderSteps) finish(enumerator any) error {
	if p.AsDisposable == nil {
		return linkDesktopListItemFinderPending("isinst IDisposable")
	}
	disposable, err := p.AsDisposable(enumerator)
	if err != nil || disposable == nil {
		return err
	}
	if p.Dispose == nil {
		return linkDesktopListItemFinderPending("callvirt IDisposable.Dispose")
	}
	return p.Dispose(disposable)
}

// Original internal Text/Value bodies RVA1209352/1209524, each95 IL bytes.
// Enumerator acquisition is OUTSIDE the try. Compare the property BEFORE the
// includeDisabled/Enabled gate; String.Equals is an instance call,not op_Equality.
func linkDesktopFindListItemInternal(p LinkDesktopListItemFinderSteps, key legacy.Text, includeDisabled, text bool) (index int32, err error) {
	index = -1
	list, err := p.list()
	if err != nil {
		return -1, err
	}
	if p.GetEnumerator == nil {
		return -1, linkDesktopListItemFinderPending("callvirt ArrayList.GetEnumerator")
	}
	enumerator, err := p.GetEnumerator(list)
	if err != nil {
		return -1, err
	}
	defer func() {
		if failure := p.finish(enumerator); failure != nil {
			index, err = -1, failure
		}
	}()
	for position := int32(0); ; position++ {
		if p.MoveNext == nil {
			return -1, linkDesktopListItemFinderPending("callvirt IEnumerator.MoveNext")
		}
		next, err := p.MoveNext(enumerator)
		if err != nil {
			return -1, err
		}
		if !next {
			return -1, nil
		}
		if p.Current == nil {
			return -1, linkDesktopListItemFinderPending("callvirt IEnumerator.Current")
		}
		raw, err := p.Current(enumerator)
		if err != nil {
			return -1, err
		}
		if p.CastItem == nil {
			return -1, linkDesktopListItemFinderPending("castclass ListItem")
		}
		item, err := p.CastItem(raw)
		if err != nil {
			return -1, err
		}
		getter := p.ItemValue
		if text {
			getter = p.ItemText
		}
		if getter == nil {
			return -1, linkDesktopListItemFinderPending("callvirt nonvirtual ListItem String getter")
		}
		property, err := getter(item)
		if err != nil {
			return -1, err
		}
		if p.StringEquals == nil {
			return -1, linkDesktopListItemFinderPending("callvirt String.Equals(String)")
		}
		matches, err := p.StringEquals(property, key)
		if err != nil {
			return -1, err
		}
		if !matches {
			continue
		}
		if !includeDisabled {
			if p.ItemEnabled == nil {
				return -1, linkDesktopListItemFinderPending("callvirt nonvirtual ListItem.Enabled")
			}
			enabled, err := p.ItemEnabled(item)
			if err != nil {
				return -1, err
			}
			if !enabled {
				continue
			}
		}
		return position, nil
	}
}

func FindLinkDesktopListItemTextInternal(p LinkDesktopListItemFinderSteps, text legacy.Text, includeDisabled bool) (int32, error) {
	return linkDesktopFindListItemInternal(p, text, includeDisabled, true)
}

func FindLinkDesktopListItemValueInternal(p LinkDesktopListItemFinderSteps, value legacy.Text, includeDisabled bool) (int32, error) {
	return linkDesktopFindListItemInternal(p, value, includeDisabled, false)
}

// Public wrappers each33 IL bytes call the internal finder with TRUE, then
// read the CURRENT list field and ArrayList.Item and cast; only index==-1 is null.
func linkDesktopFindListItemPublic(p LinkDesktopListItemFinderSteps, key legacy.Text, text bool) (any, error) {
	finder := p.ValueInternal
	if text {
		finder = p.TextInternal
	}
	if finder == nil {
		return nil, linkDesktopListItemFinderPending("nonvirtual internal finder")
	}
	index, err := finder(p.Collection, key, true)
	if err != nil {
		return nil, err
	}
	if index == -1 {
		return nil, nil
	}
	list, err := p.list()
	if err != nil {
		return nil, err
	}
	if p.ListItem == nil {
		return nil, linkDesktopListItemFinderPending("callvirt ArrayList.Item")
	}
	raw, err := p.ListItem(list, index)
	if err != nil {
		return nil, err
	}
	if p.CastItem == nil {
		return nil, linkDesktopListItemFinderPending("castclass ListItem")
	}
	return p.CastItem(raw)
}

func FindLinkDesktopListItemByText(p LinkDesktopListItemFinderSteps, text legacy.Text) (any, error) {
	return linkDesktopFindListItemPublic(p, text, true)
}

func FindLinkDesktopListItemByValue(p LinkDesktopListItemFinderSteps, value legacy.Text) (any, error) {
	return linkDesktopFindListItemPublic(p, value, false)
}

func LinkDesktopListItemFinderBodyBindings(p LinkDesktopListItemFinderSteps) LinkDesktopListItemFinderSteps {
	template := p
	if p.TextInternal == nil {
		p.TextInternal = func(collection any, text legacy.Text, includeDisabled bool) (int32, error) {
			steps := template
			steps.Collection = collection
			return FindLinkDesktopListItemTextInternal(steps, text, includeDisabled)
		}
	}
	if p.ValueInternal == nil {
		p.ValueInternal = func(collection any, value legacy.Text, includeDisabled bool) (int32, error) {
			steps := template
			steps.Collection = collection
			return FindLinkDesktopListItemValueInternal(steps, value, includeDisabled)
		}
	}
	return p
}

func (p LinkDesktopListItemFinderSteps) checkItem(item any) error {
	if p.CheckItemReceiver == nil {
		return linkDesktopListItemFinderPending("callvirt ListItem receiver check")
	}
	return p.CheckItemReceiver(item)
}

func LinkDesktopListItemFinderItemBindings(p LinkDesktopListItemFinderSteps, item LinkDesktopListItemReadonlySteps) LinkDesktopListItemFinderSteps {
	if p.ItemText == nil {
		p.ItemText = func(owner any) (legacy.Text, error) {
			if err := p.checkItem(owner); err != nil {
				return nil, err
			}
			steps := item
			steps.Item = owner
			return ReadLinkDesktopListItemText(steps)
		}
	}
	if p.ItemValue == nil {
		p.ItemValue = func(owner any) (legacy.Text, error) {
			if err := p.checkItem(owner); err != nil {
				return nil, err
			}
			steps := item
			steps.Item = owner
			return ReadLinkDesktopListItemValue(steps)
		}
	}
	if p.ItemEnabled == nil {
		p.ItemEnabled = func(owner any) (bool, error) {
			if err := p.checkItem(owner); err != nil {
				return false, err
			}
			steps := item
			steps.Item = owner
			return ReadLinkDesktopListItemEnabled(steps)
		}
	}
	return p
}

func LinkDesktopListItemFinderCollectionBindings(p LinkDesktopListItemFinderSteps, collection LinkDesktopListItemCollectionReadonlySteps) LinkDesktopListItemFinderSteps {
	if p.ReadList == nil {
		p.ReadList = collection.ListItemsField
	}
	if p.GetEnumerator == nil {
		p.GetEnumerator = collection.ArrayListEnumerator
	}
	if p.ListItem == nil {
		p.ListItem = collection.ArrayListItem
	}
	if p.CastItem == nil {
		p.CastItem = collection.CastListItem
	}
	return p
}

func LinkDesktopDropDownPostDataFinderBindings(p LinkDesktopDropDownPostDataSteps, finder LinkDesktopListItemFinderSteps) LinkDesktopDropDownPostDataSteps {
	if p.FindByValueInternal == nil {
		p.FindByValueInternal = func(collection any, value legacy.Text, includeDisabled bool) (int32, error) {
			steps := finder
			steps.Collection = collection
			return FindLinkDesktopListItemValueInternal(steps, value, includeDisabled)
		}
	}
	return p
}
