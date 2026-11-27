package render

// Providers preserve exact CLR object/array/string identity, raw fields and
// exception matching. This adapter does not own storage or a wire codec.
type LinkDesktopListStatePrimitiveSteps struct {
	Control, Collection, ItemOwner any
	ClearSelection                 func(control any) error
	ControlItems                   func(control any) (any, error)
	CollectionCount                func(collection any) (int32, error)
	CollectionItem                 func(collection any, index int32) (any, error)
	SetSelected                    func(item any, selected bool) error
	ArrayListCount                 func(list any) (int32, error)
	ArrayListItem                  func(list any, index int32) (any, error)
	ArrayListAdd                   func(list, value any) (int32, error)
	UnboxInt32                     func(value any) (int32, error)
	StoreCachedIndices             func(control, indices any) error
	IsTriplet, IsPair              func(value any) (any, error)
	CastTriplet, CastPair          func(value any) (any, error)
	CastArrayList                  func(value any) (any, error)
	Field                          func(owner any, field string) (any, error)
	CastString                     func(value any) (any, error)
	SetText, SetValue              func(item, text any) error
	UnboxBool                      func(value any) (bool, error)
	SetEnabled                     func(item any, enabled bool) error
	CatchObjectFailure             func(failure error) (bool, error)
	DirtyField                     func(item any, field string) (bool, error)
	GetText, GetValue              func(item any) (any, error)
	GetEnabled                     func(item any) (bool, error)
	BoxBool                        func(value bool) (any, error)
	BoxInt32                       func(value int32) (any, error)
	NewPair                        func(first, second any) (any, error)
	NewTriplet                     func(first, second, third any) (any, error)
	CollectionSaveAll              func(collection any) (bool, error)
	NewArray                       func(element string, length int32) (any, error)
	ArrayStoreRef                  func(array any, index int32, value any) error
	ArrayStoreBool                 func(array any, index int32, value bool) error
	ArrayItemRef                   func(array any, index int32) (any, error)
	ArrayItemBool                  func(array any, index int32) (bool, error)
	ArrayLength                    func(array any) (int32, error)
	CastStringArray, CastBoolArray func(value any) (any, error)
	NewArrayListDefault            func() (any, error)
	NewArrayList                   func(capacity int32) (any, error)
	NewDefaultItem                 func() (any, error)
	NewItem                        func(text, value any, enabled bool) (any, error)
	LoadItem                       func(item, state any) error
	SaveItem                       func(item any) (any, error)
	AddItem                        func(collection, item any) error
	StoreCollectionList            func(collection, list any) error
	StoreCollectionSaveAll         func(collection any, saveAll bool) error
}

func linkDesktopListPrimitivePending(stage string) error {
	return linkDesktopStandardControlPending("List state primitive " + stage)
}

func linkDesktopListPrimitiveValue(stage string, read func(any) (any, error), receiver any) (any, error) {
	if read == nil {
		return nil, linkDesktopListPrimitivePending(stage)
	}
	return read(receiver)
}

func linkDesktopListPrimitiveInt(stage string, read func(any) (int32, error), receiver any) (int32, error) {
	if read == nil {
		return 0, linkDesktopListPrimitivePending(stage)
	}
	return read(receiver)
}

func linkDesktopListPrimitiveBool(stage string, read func(any) (bool, error), receiver any) (bool, error) {
	if read == nil {
		return false, linkDesktopListPrimitivePending(stage)
	}
	return read(receiver)
}

func linkDesktopListPrimitiveItem(stage string, read func(any, int32) (any, error), receiver any, index int32) (any, error) {
	if read == nil {
		return nil, linkDesktopListPrimitivePending(stage)
	}
	return read(receiver, index)
}

func linkDesktopListPrimitiveWrite(stage string, write func(any, any) error, receiver, value any) error {
	if write == nil {
		return linkDesktopListPrimitivePending(stage)
	}
	return write(receiver, value)
}

func linkDesktopListPrimitiveWriteBool(stage string, write func(any, bool) error, receiver any, value bool) error {
	if write == nil {
		return linkDesktopListPrimitivePending(stage)
	}
	return write(receiver, value)
}

func (p LinkDesktopListStatePrimitiveSteps) field(owner any, field string) (any, error) {
	if p.Field == nil {
		return nil, linkDesktopListPrimitivePending("ldfld " + field)
	}
	return p.Field(owner, field)
}

func (p LinkDesktopListStatePrimitiveSteps) dirty(field string) (bool, error) {
	if p.DirtyField == nil {
		return false, linkDesktopListPrimitivePending("ldfld ListItem." + field)
	}
	return p.DirtyField(p.ItemOwner, field)
}

func (p LinkDesktopListStatePrimitiveSteps) pair(first, second any) (any, error) {
	if p.NewPair == nil {
		return nil, linkDesktopListPrimitivePending("new Pair")
	}
	return p.NewPair(first, second)
}

func (p LinkDesktopListStatePrimitiveSteps) triplet(first, second, third any) (any, error) {
	if p.NewTriplet == nil {
		return nil, linkDesktopListPrimitivePending("new Triplet")
	}
	return p.NewTriplet(first, second, third)
}

// Original SelectInternal RVA1022452/80: clear before Count/unbox; skip invalid
// selection indices, then store the original ArrayList reference only on success.
func SelectLinkDesktopListControlInternal(p LinkDesktopListStatePrimitiveSteps, indices any) error {
	if p.ClearSelection == nil {
		return linkDesktopListPrimitivePending("virtual ClearSelection")
	}
	if err := p.ClearSelection(p.Control); err != nil {
		return err
	}
	for position := int32(0); ; position++ {
		count, err := linkDesktopListPrimitiveInt("ArrayList.Count", p.ArrayListCount, indices)
		if err != nil {
			return err
		}
		if position >= count {
			break
		}
		raw, err := linkDesktopListPrimitiveItem("ArrayList.Item", p.ArrayListItem, indices, position)
		if err != nil {
			return err
		}
		index, err := linkDesktopListPrimitiveInt("unbox Int32", p.UnboxInt32, raw)
		if err != nil {
			return err
		}
		if index < 0 {
			continue
		}
		items, err := linkDesktopListPrimitiveValue("virtual Items", p.ControlItems, p.Control)
		if err != nil {
			return err
		}
		length, err := linkDesktopListPrimitiveInt("final collection Count", p.CollectionCount, items)
		if err != nil {
			return err
		}
		if index >= length {
			continue
		}
		items, err = linkDesktopListPrimitiveValue("virtual Items", p.ControlItems, p.Control)
		if err != nil {
			return err
		}
		item, err := linkDesktopListPrimitiveItem("nonvirtual collection Item", p.CollectionItem, items, index)
		if err != nil {
			return err
		}
		if err := linkDesktopListPrimitiveWriteBool("nonvirtual ListItem.Selected", p.SetSelected, item, true); err != nil {
			return err
		}
	}
	return linkDesktopListPrimitiveWrite("stfld cachedSelectedIndices", p.StoreCachedIndices, p.Control, indices)
}

func (p LinkDesktopListStatePrimitiveSteps) loadStringField(state any, field string, write func(any, any) error, conditional bool) error {
	value, err := p.field(state, field)
	if err != nil {
		return err
	}
	if conditional {
		if value == nil {
			return nil
		}
		value, err = p.field(state, field)
		if err != nil {
			return err
		}
	}
	text, err := linkDesktopListPrimitiveValue("castclass String", p.CastString, value)
	if err != nil {
		return err
	}
	return linkDesktopListPrimitiveWrite("nonvirtual ListItem string setter", write, p.ItemOwner, text)
}

// Only [79,98) is protected by the original catch System.Object. The outer
// Third null-test and both Text/Value paths are outside this catch.
func (p LinkDesktopListStatePrimitiveSteps) loadEnabledThird(state any) error {
	value, failure := p.field(state, "Third")
	if failure == nil {
		var enabled bool
		enabled, failure = linkDesktopListPrimitiveBool("unbox Boolean", p.UnboxBool, value)
		if failure == nil {
			failure = linkDesktopListPrimitiveWriteBool("nonvirtual ListItem.Enabled", p.SetEnabled, p.ItemOwner, enabled)
		}
	}
	if failure == nil {
		return nil
	}
	if p.CatchObjectFailure == nil {
		return linkDesktopListPrimitivePending("catch System.Object matching")
	}
	caught, err := p.CatchObjectFailure(failure)
	if err != nil {
		return err
	}
	if caught {
		return nil
	}
	return failure
}

// Original ListItem.LoadViewState RVA1208364/172. Pair.Second is unconditional,
// Triplet fields have separate gate/value reads, and string state sets only Text.
func LoadLinkDesktopListItemViewState(p LinkDesktopListStatePrimitiveSteps, state any) error {
	if state == nil {
		return nil
	}
	instance, err := linkDesktopListPrimitiveValue("isinst Triplet", p.IsTriplet, state)
	if err != nil {
		return err
	}
	if instance != nil {
		triplet, err := linkDesktopListPrimitiveValue("castclass Triplet", p.CastTriplet, state)
		if err != nil {
			return err
		}
		if err := p.loadStringField(triplet, "First", p.SetText, true); err != nil {
			return err
		}
		if err := p.loadStringField(triplet, "Second", p.SetValue, true); err != nil {
			return err
		}
		third, err := p.field(triplet, "Third")
		if err != nil || third == nil {
			return err
		}
		return p.loadEnabledThird(triplet)
	}
	instance, err = linkDesktopListPrimitiveValue("isinst Pair", p.IsPair, state)
	if err != nil {
		return err
	}
	if instance != nil {
		pair, err := linkDesktopListPrimitiveValue("castclass Pair", p.CastPair, state)
		if err != nil {
			return err
		}
		if err := p.loadStringField(pair, "First", p.SetText, true); err != nil {
			return err
		}
		return p.loadStringField(pair, "Second", p.SetValue, false)
	}
	text, err := linkDesktopListPrimitiveValue("castclass String", p.CastString, state)
	if err != nil {
		return err
	}
	return linkDesktopListPrimitiveWrite("nonvirtual ListItem.Text", p.SetText, p.ItemOwner, text)
}

// Original ListItem.SaveViewState RVA1208612/89 rereads value/text dirty flags
// on the final branches; locals retain the earlier getter results or null.
func SaveLinkDesktopListItemViewState(p LinkDesktopListStatePrimitiveSteps) (any, error) {
	var text, value any
	dirty, err := p.dirty("textisdirty")
	if err != nil {
		return nil, err
	}
	if dirty {
		text, err = linkDesktopListPrimitiveValue("nonvirtual ListItem.Text", p.GetText, p.ItemOwner)
		if err != nil {
			return nil, err
		}
	}
	dirty, err = p.dirty("valueisdirty")
	if err != nil {
		return nil, err
	}
	if dirty {
		value, err = linkDesktopListPrimitiveValue("nonvirtual ListItem.Value", p.GetValue, p.ItemOwner)
		if err != nil {
			return nil, err
		}
	}
	dirty, err = p.dirty("enabledisdirty")
	if err != nil {
		return nil, err
	}
	if dirty {
		enabled, err := linkDesktopListPrimitiveBool("nonvirtual ListItem.Enabled", p.GetEnabled, p.ItemOwner)
		if err != nil {
			return nil, err
		}
		if p.BoxBool == nil {
			return nil, linkDesktopListPrimitivePending("box Boolean")
		}
		boxed, err := p.BoxBool(enabled)
		if err != nil {
			return nil, err
		}
		return p.triplet(text, value, boxed)
	}
	dirty, err = p.dirty("valueisdirty")
	if err != nil {
		return nil, err
	}
	if dirty {
		return p.pair(text, value)
	}
	dirty, err = p.dirty("textisdirty")
	if err != nil {
		return nil, err
	}
	if dirty {
		return text, nil
	}
	return nil, nil
}

// Original collection LoadViewState RVA1209916/252. Sparse indices have only
// an upper-bound check (negative reaches Item); a high index appends ONE item.
func LoadLinkDesktopListItemCollectionViewState(p LinkDesktopListStatePrimitiveSteps, state any) error {
	if state == nil {
		return nil
	}
	instance, err := linkDesktopListPrimitiveValue("isinst Pair", p.IsPair, state)
	if err != nil {
		return err
	}
	if instance != nil {
		pair, err := linkDesktopListPrimitiveValue("castclass Pair", p.CastPair, state)
		if err != nil {
			return err
		}
		first, err := p.field(pair, "First")
		if err != nil {
			return err
		}
		indices, err := linkDesktopListPrimitiveValue("castclass ArrayList", p.CastArrayList, first)
		if err != nil {
			return err
		}
		second, err := p.field(pair, "Second")
		if err != nil {
			return err
		}
		states, err := linkDesktopListPrimitiveValue("castclass ArrayList", p.CastArrayList, second)
		if err != nil {
			return err
		}
		for position := int32(0); ; position++ {
			count, err := linkDesktopListPrimitiveInt("ArrayList.Count", p.ArrayListCount, indices)
			if err != nil {
				return err
			}
			if position >= count {
				return nil
			}
			raw, err := linkDesktopListPrimitiveItem("ArrayList.Item", p.ArrayListItem, indices, position)
			if err != nil {
				return err
			}
			index, err := linkDesktopListPrimitiveInt("unbox Int32", p.UnboxInt32, raw)
			if err != nil {
				return err
			}
			length, err := linkDesktopListPrimitiveInt("nonvirtual collection Count", p.CollectionCount, p.Collection)
			if err != nil {
				return err
			}
			var item any
			appendItem := index >= length
			if !appendItem {
				item, err = linkDesktopListPrimitiveItem("nonvirtual collection Item", p.CollectionItem, p.Collection, index)
			} else {
				if p.NewDefaultItem == nil {
					return linkDesktopListPrimitivePending("new ListItem()")
				}
				item, err = p.NewDefaultItem()
			}
			if err != nil {
				return err
			}
			saved, err := linkDesktopListPrimitiveItem("ArrayList.Item", p.ArrayListItem, states, position)
			if err != nil {
				return err
			}
			if err := linkDesktopListPrimitiveWrite("nonvirtual ListItem.LoadViewState", p.LoadItem, item, saved); err != nil {
				return err
			}
			if appendItem {
				if err := linkDesktopListPrimitiveWrite("nonvirtual collection Add", p.AddItem, p.Collection, item); err != nil {
					return err
				}
			}
		}
	}
	triplet, err := linkDesktopListPrimitiveValue("castclass Triplet", p.CastTriplet, state)
	if err != nil {
		return err
	}
	if p.NewArrayListDefault == nil {
		return linkDesktopListPrimitivePending("new ArrayList()")
	}
	list, err := p.NewArrayListDefault()
	if err != nil {
		return err
	}
	if err := linkDesktopListPrimitiveWrite("stfld listItems", p.StoreCollectionList, p.Collection, list); err != nil {
		return err
	}
	if err := linkDesktopListPrimitiveWriteBool("stfld saveAll", p.StoreCollectionSaveAll, p.Collection, true); err != nil {
		return err
	}
	first, err := p.field(triplet, "First")
	if err != nil {
		return err
	}
	texts, err := linkDesktopListPrimitiveValue("castclass String[]", p.CastStringArray, first)
	if err != nil {
		return err
	}
	second, err := p.field(triplet, "Second")
	if err != nil {
		return err
	}
	values, err := linkDesktopListPrimitiveValue("castclass String[]", p.CastStringArray, second)
	if err != nil {
		return err
	}
	third, err := p.field(triplet, "Third")
	if err != nil {
		return err
	}
	enabledArray, err := linkDesktopListPrimitiveValue("castclass Boolean[]", p.CastBoolArray, third)
	if err != nil {
		return err
	}
	for index := int32(0); ; index++ {
		length, err := linkDesktopListPrimitiveInt("ldlen/conv.i4 String[]", p.ArrayLength, texts)
		if err != nil {
			return err
		}
		if index >= length {
			return nil
		}
		text, err := linkDesktopListPrimitiveItem("ldelem.ref text", p.ArrayItemRef, texts, index)
		if err != nil {
			return err
		}
		value, err := linkDesktopListPrimitiveItem("ldelem.ref value", p.ArrayItemRef, values, index)
		if err != nil {
			return err
		}
		if p.ArrayItemBool == nil {
			return linkDesktopListPrimitivePending("ldelem.i1 Boolean")
		}
		enabled, err := p.ArrayItemBool(enabledArray, index)
		if err != nil {
			return err
		}
		if p.NewItem == nil {
			return linkDesktopListPrimitivePending("new ListItem(text,value,enabled)")
		}
		item, err := p.NewItem(text, value, enabled)
		if err != nil {
			return err
		}
		if err := linkDesktopListPrimitiveWrite("nonvirtual collection Add", p.AddItem, p.Collection, item); err != nil {
			return err
		}
	}
}

func (p LinkDesktopListStatePrimitiveSteps) newArray(kind string, length int32) (any, error) {
	if p.NewArray == nil {
		return nil, linkDesktopListPrimitivePending("newarr " + kind)
	}
	return p.NewArray(kind, length)
}

func (p LinkDesktopListStatePrimitiveSteps) saveStringArrayCell(array any, index int32, getter func(any) (any, error)) error {
	item, err := linkDesktopListPrimitiveItem("nonvirtual collection Item", p.CollectionItem, p.Collection, index)
	if err != nil {
		return err
	}
	text, err := linkDesktopListPrimitiveValue("nonvirtual ListItem string getter", getter, item)
	if err != nil {
		return err
	}
	if p.ArrayStoreRef == nil {
		return linkDesktopListPrimitivePending("stelem.ref String[]")
	}
	return p.ArrayStoreRef(array, index, text)
}

func (p LinkDesktopListStatePrimitiveSteps) add(list, value any) error {
	if p.ArrayListAdd == nil {
		return linkDesktopListPrimitivePending("ArrayList.Add")
	}
	_, err := p.ArrayListAdd(list, value)
	return err
}

// Original collection SaveViewState RVA1210248/215: full save captures Count
// once and gets Item THREE times per row; sparse save uses fresh Count each time.
func SaveLinkDesktopListItemCollectionViewState(p LinkDesktopListStatePrimitiveSteps) (any, error) {
	all, err := linkDesktopListPrimitiveBool("ldfld saveAll", p.CollectionSaveAll, p.Collection)
	if err != nil {
		return nil, err
	}
	if all {
		length, err := linkDesktopListPrimitiveInt("nonvirtual collection Count", p.CollectionCount, p.Collection)
		if err != nil {
			return nil, err
		}
		texts, err := p.newArray("String", length)
		if err != nil {
			return nil, err
		}
		values, err := p.newArray("String", length)
		if err != nil {
			return nil, err
		}
		enabledArray, err := p.newArray("Boolean", length)
		if err != nil {
			return nil, err
		}
		for index := int32(0); index < length; index++ {
			if err := p.saveStringArrayCell(texts, index, p.GetText); err != nil {
				return nil, err
			}
			if err := p.saveStringArrayCell(values, index, p.GetValue); err != nil {
				return nil, err
			}
			item, err := linkDesktopListPrimitiveItem("nonvirtual collection Item", p.CollectionItem, p.Collection, index)
			if err != nil {
				return nil, err
			}
			enabled, err := linkDesktopListPrimitiveBool("nonvirtual ListItem.Enabled", p.GetEnabled, item)
			if err != nil {
				return nil, err
			}
			if p.ArrayStoreBool == nil {
				return nil, linkDesktopListPrimitivePending("stelem.i1 Boolean[]")
			}
			if err := p.ArrayStoreBool(enabledArray, index, enabled); err != nil {
				return nil, err
			}
		}
		return p.triplet(texts, values, enabledArray)
	}
	if p.NewArrayList == nil {
		return nil, linkDesktopListPrimitivePending("new ArrayList(4)")
	}
	indices, err := p.NewArrayList(4)
	if err != nil {
		return nil, err
	}
	states, err := p.NewArrayList(4)
	if err != nil {
		return nil, err
	}
	for index := int32(0); ; index++ {
		length, err := linkDesktopListPrimitiveInt("nonvirtual collection Count", p.CollectionCount, p.Collection)
		if err != nil {
			return nil, err
		}
		if index >= length {
			break
		}
		item, err := linkDesktopListPrimitiveItem("nonvirtual collection Item", p.CollectionItem, p.Collection, index)
		if err != nil {
			return nil, err
		}
		state, err := linkDesktopListPrimitiveValue("nonvirtual ListItem.SaveViewState", p.SaveItem, item)
		if err != nil {
			return nil, err
		}
		if state == nil {
			continue
		}
		if p.BoxInt32 == nil {
			return nil, linkDesktopListPrimitivePending("box Int32")
		}
		boxed, err := p.BoxInt32(index)
		if err != nil {
			return nil, err
		}
		if err := p.add(indices, boxed); err != nil {
			return nil, err
		}
		if err := p.add(states, state); err != nil {
			return nil, err
		}
	}
	length, err := linkDesktopListPrimitiveInt("ArrayList.Count", p.ArrayListCount, indices)
	if err != nil {
		return nil, err
	}
	if length > 0 {
		return p.pair(indices, states)
	}
	return nil, nil
}

// Explicit selection of original nonvirtual item bodies, not virtual defaults.
func LinkDesktopListStatePrimitiveItemBodyBindings(p LinkDesktopListStatePrimitiveSteps) LinkDesktopListStatePrimitiveSteps {
	template := p
	if p.LoadItem == nil {
		p.LoadItem = func(item, state any) error {
			steps := template
			steps.ItemOwner = item
			return LoadLinkDesktopListItemViewState(steps, state)
		}
	}
	if p.SaveItem == nil {
		p.SaveItem = func(item any) (any, error) {
			steps := template
			steps.ItemOwner = item
			return SaveLinkDesktopListItemViewState(steps)
		}
	}
	return p
}

func LinkDesktopListControlStatePrimitiveBindings(p LinkDesktopListControlStateSteps, primitive LinkDesktopListStatePrimitiveSteps) LinkDesktopListControlStateSteps {
	if p.SelectInternal == nil {
		p.SelectInternal = func(control, indices any) error {
			steps := primitive
			steps.Control = control
			return SelectLinkDesktopListControlInternal(steps, indices)
		}
	}
	if p.CollectionLoad == nil {
		p.CollectionLoad = func(collection, state any) error {
			steps := primitive
			steps.Collection = collection
			return LoadLinkDesktopListItemCollectionViewState(steps, state)
		}
	}
	if p.CollectionSave == nil {
		p.CollectionSave = func(collection any) (any, error) {
			steps := primitive
			steps.Collection = collection
			return SaveLinkDesktopListItemCollectionViewState(steps)
		}
	}
	return p
}
