package httpapp

import (
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type linkDesktopStateItem struct {
	Value any
	Dirty bool
}

type linkDesktopStateBagEntry struct {
	Key  legacy.Text
	Item *linkDesktopStateItem
}

// The observed HybridDictionary list path preserves insertion order and item
// identity. Hashtable cutover and non-ASCII OrdinalIgnoreCase remain explicit
// unsupported boundaries, rather than silently using Go map/culture semantics.
type linkDesktopStateBag struct {
	Tracking          bool
	IgnoreCase        bool
	Entries           []linkDesktopStateBagEntry
	OrdinalIgnoreCase func(legacy.Text, legacy.Text) (bool, error)
}

func linkDesktopStateFailure(typ, operation string) error {
	return &linkDesktopPageFrameworkFailure{Type: "System." + typ, Operation: operation}
}

func (b *linkDesktopStateBag) find(key legacy.Text) (int, error) {
	if b == nil {
		return -1, linkDesktopStateFailure("NullReferenceException", "StateBag receiver")
	}
	if key == nil {
		return -1, linkDesktopStateFailure("ArgumentNullException", "HybridDictionary key")
	}
	for i, entry := range b.Entries {
		if !b.IgnoreCase || slices.Equal(entry.Key, key) {
			if slices.Equal(entry.Key, key) {
				return i, nil
			}
			continue
		}
		if b.OrdinalIgnoreCase != nil {
			equal, err := b.OrdinalIgnoreCase(entry.Key, key)
			if err != nil {
				return -1, err
			}
			if equal {
				return i, nil
			}
			continue
		}
		// ASCII comparison is exact; differing non-ASCII strings require the
		// original ordinal case table, not strings.EqualFold/ToLower.
		for _, text := range []legacy.Text{entry.Key, key} {
			for _, unit := range text {
				if unit > 127 {
					return -1, linkDesktopStateObjectPending("StringComparer.OrdinalIgnoreCase non-ASCII")
				}
			}
		}
		if len(entry.Key) != len(key) {
			continue
		}
		equal := true
		for j, unit := range entry.Key {
			other := key[j]
			if unit >= 'a' && unit <= 'z' {
				unit -= 'a' - 'A'
			}
			if other >= 'a' && other <= 'z' {
				other -= 'a' - 'A'
			}
			if unit != other {
				equal = false
				break
			}
		}
		if equal {
			return i, nil
		}
	}
	return -1, nil
}

func (b *linkDesktopStateBag) get(key legacy.Text) (any, error) {
	if b == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "StateBag.get_Item")
	}
	if len(key) == 0 {
		return nil, linkDesktopStateFailure("ArgumentException", "StateBag key null or empty")
	}
	i, err := b.find(key)
	if err != nil || i < 0 {
		return nil, err
	}
	return b.Entries[i].Item.Value, nil
}

func (b *linkDesktopStateBag) add(key legacy.Text, value any) (*linkDesktopStateItem, error) {
	if b == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "StateBag.Add")
	}
	if len(key) == 0 {
		return nil, linkDesktopStateFailure("ArgumentException", "StateBag key null or empty")
	}
	i, err := b.find(key)
	if err != nil {
		return nil, err
	}
	var item *linkDesktopStateItem
	if i < 0 {
		if value == nil && !b.Tracking {
			return nil, nil
		}
		if len(b.Entries)+1 >= 9 {
			return nil, linkDesktopStateObjectPending("HybridDictionary.Add Hashtable cutover")
		}
		item = &linkDesktopStateItem{Value: value}
		b.Entries = append(b.Entries, linkDesktopStateBagEntry{Key: slices.Clone(key), Item: item})
	} else {
		item = b.Entries[i].Item
		if value == nil && !b.Tracking {
			// Remove returns the detached ORIGINAL StateItem without clearing it.
			b.Entries = slices.Delete(b.Entries, i, i+1)
		} else {
			item.Value = value
		}
	}
	if b.Tracking {
		item.Dirty = true
	}
	return item, nil
}

func (b *linkDesktopStateBag) remove(key legacy.Text) error {
	i, err := b.find(key)
	if err == nil && i >= 0 {
		b.Entries = slices.Delete(b.Entries, i, i+1)
	}
	return err
}

func (b *linkDesktopStateBag) setItemDirty(key legacy.Text, dirty bool) error {
	i, err := b.find(key)
	if err == nil && i >= 0 {
		b.Entries[i].Item.Dirty = dirty
	}
	return err
}

func (b *linkDesktopStateBag) setDirty(dirty bool) {
	for _, entry := range b.Entries {
		entry.Item.Dirty = dirty
	}
}

func (b *linkDesktopStateBag) load(saved any) error {
	if b == nil {
		return linkDesktopStateFailure("NullReferenceException", "StateBag.LoadViewState")
	}
	if saved == nil {
		return nil
	}
	list, ok := saved.(*linkDesktopStateList)
	if !ok {
		return linkDesktopStateFailure("InvalidCastException", "StateBag.LoadViewState ArrayList")
	}
	if list == nil {
		return linkDesktopStateFailure("NullReferenceException", "ArrayList.Count")
	}
	for i := 0; i < len(list.Items); i += 2 {
		if list.Items[i] == nil {
			return linkDesktopStateFailure("NullReferenceException", "IndexedString.Value")
		}
		key, ok := list.Items[i].(*linkDesktopStateIndexedString)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "StateBag.LoadViewState IndexedString")
		}
		if key == nil {
			return linkDesktopStateFailure("NullReferenceException", "IndexedString.Value")
		}
		if i+1 >= len(list.Items) {
			return linkDesktopStateFailure("ArgumentOutOfRangeException", "ArrayList index")
		}
		if _, err := b.add(key.Text, list.Items[i+1]); err != nil {
			return err
		}
	}
	return nil
}

func (b *linkDesktopStateBag) save() any {
	var saved *linkDesktopStateList
	for _, entry := range b.Entries {
		if !entry.Item.Dirty {
			continue
		}
		if saved == nil {
			saved = &linkDesktopStateList{}
		}
		saved.Items = append(saved.Items, &linkDesktopStateIndexedString{Text: slices.Clone(entry.Key)}, entry.Item.Value)
	}
	if saved == nil {
		return nil
	}
	return saved
}

type linkDesktopControlState struct {
	Flags           uint32
	State           int32
	Bag             *linkDesktopStateBag
	IgnoreCase      bool
	ViewStateGetter func() (*linkDesktopStateBag, error)
}

func (c *linkDesktopControlState) viewState() (*linkDesktopStateBag, error) {
	if c.ViewStateGetter != nil {
		return c.ViewStateGetter()
	}
	if c.Bag == nil {
		c.Bag = &linkDesktopStateBag{IgnoreCase: c.IgnoreCase, Tracking: c.Flags&2 != 0}
	}
	return c.Bag, nil
}

func (c *linkDesktopControlState) track() {
	if c.Bag != nil {
		c.Bag.Tracking = true
	}
	c.Flags |= 2
}

func (c *linkDesktopControlState) load(saved any) error {
	if saved == nil {
		return nil
	}
	bag, err := c.viewState()
	if err != nil {
		return err
	}
	if err := bag.load(saved); err != nil {
		return err
	}
	bag, err = c.viewState()
	if err != nil {
		return err
	}
	visible, err := bag.get(legacy.TextFromString("Visible"))
	if err != nil || visible == nil {
		return err
	}
	flag, ok := visible.(bool)
	if !ok {
		return linkDesktopStateFailure("InvalidCastException", "Control.Visible unbox Boolean")
	}
	if flag {
		c.Flags &^= 16
	} else {
		c.Flags |= 16
	}
	c.Flags |= 32
	return nil
}

func (c *linkDesktopControlState) save() (any, error) {
	if c.Flags&32 != 0 {
		bag, err := c.viewState()
		if err != nil {
			return nil, err
		}
		if _, err := bag.add(legacy.TextFromString("Visible"), c.Flags&16 == 0); err != nil {
			return nil, err
		}
	}
	if c.Bag == nil {
		return nil, nil
	}
	return c.Bag.save(), nil
}

// Recursive loading preserves the native pre-try envelope casts and catches
// only InvalidCast/IndexOutOfRange thrown INSIDE adapter/control/child loading.
// Child lookup is not implemented here; it must come from the real tree owner.
type linkDesktopControlRecursiveLoad struct {
	Page                func() (any, error)
	IsPostBack          func(any) (bool, error)
	AdapterLoad         func(any) error
	Load                func(any) error
	LoadByID            func() (bool, error)
	LoadChildrenByID    func(*linkDesktopStateList) error
	LoadChildrenByIndex func(*linkDesktopStateList) error
}

func (c *linkDesktopControlState) loadRecursive(saved any, p linkDesktopControlRecursiveLoad) error {
	if saved == nil || c.Flags&4 != 0 {
		return nil
	}
	if p.Page == nil {
		return linkDesktopStateObjectPending("Control.Page for LoadViewStateRecursive")
	}
	page, err := p.Page()
	if err != nil {
		return err
	}
	if page == nil {
		c.State = 4
		return nil
	}
	page, err = p.Page()
	if err != nil {
		return err
	}
	if page == nil {
		return linkDesktopStateFailure("NullReferenceException", "Page.IsPostBack")
	}
	if p.IsPostBack == nil {
		return linkDesktopStateObjectPending("Page.IsPostBack for LoadViewStateRecursive")
	}
	post, err := p.IsPostBack(page)
	if err != nil {
		return err
	}
	if !post {
		c.State = 4
		return nil
	}
	var control, adapter, children any
	if pair, ok := saved.(*linkDesktopStatePair); ok && pair != nil {
		control, children = pair.First, pair.Second
	} else {
		triplet, ok := saved.(*linkDesktopStateTriplet)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "Control recursive Triplet")
		}
		if triplet == nil {
			return linkDesktopStateFailure("NullReferenceException", "Triplet.First")
		}
		control, adapter, children = triplet.First, triplet.Second, triplet.Third
	}
	var list *linkDesktopStateList
	if children != nil {
		var ok bool
		list, ok = children.(*linkDesktopStateList)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "Control recursive child ArrayList")
		}
	}
	load := func() error {
		if adapter != nil && p.AdapterLoad != nil {
			if err := p.AdapterLoad(adapter); err != nil {
				return err
			}
		}
		if control != nil {
			if p.Load != nil {
				err = p.Load(control)
			} else {
				err = c.load(control)
			}
			if err != nil {
				return err
			}
		}
		if list != nil {
			if p.LoadByID == nil {
				return linkDesktopStateObjectPending("Control.LoadViewStateByID")
			}
			byID, err := p.LoadByID()
			if err != nil {
				return err
			}
			loader := p.LoadChildrenByIndex
			if byID {
				loader = p.LoadChildrenByID
			}
			if loader == nil {
				return linkDesktopStateObjectPending("Control child ViewState loading")
			}
			return loader(list)
		}
		return nil
	}
	if err := load(); err != nil {
		var failure *linkDesktopPageFrameworkFailure
		if errors.As(err, &failure) && (failure.Type == "System.InvalidCastException" || failure.Type == "System.IndexOutOfRangeException") {
			return &linkDesktopPageFrameworkFailure{Type: "System.Web.HttpException", Operation: "Controls_Cant_Change_Between_Posts"}
		}
		return err
	}
	c.State = 4
	return nil
}

// Connect A's real lifecycle to B's materialized CLR arrays and base Control.
// Style callbacks are deliberately NOT guessed from a StateBag: Style also
// owns bit flags and must receive its separately implemented runtime owner.
func bindLinkDesktopFreeTextBoxState(p auth.LinkDesktopFreeTextBoxLifecycleSteps, c *linkDesktopControlState) auth.LinkDesktopFreeTextBoxLifecycleSteps {
	p.BaseLoadViewState, p.BaseSaveViewState = c.load, c.save
	p.NewObjectArray = func(length int32) (any, error) {
		if length < 0 {
			return nil, linkDesktopStateFailure("OverflowException", "newarr Object")
		}
		element := linkDesktopStateObjectTypes[linkDesktopStateTextKey(legacy.TextFromString("System.Object, "+linkDesktopStateCoreAssembly))]
		return &linkDesktopStateArray{Element: element, Length: length, Values: make(map[int32]any)}, nil
	}
	p.CastObjectArray = func(saved any) (any, error) {
		if saved == nil {
			return nil, nil
		}
		array, ok := saved.(*linkDesktopStateArray)
		if !ok {
			return nil, linkDesktopStateFailure("InvalidCastException", "castclass Object[]")
		}
		if array == nil {
			return nil, nil
		}
		if array.Element == nil {
			return nil, linkDesktopStateObjectPending("Object[] element type identity")
		}
		if array.Element.Assembly != linkDesktopStateCoreAssembly || (array.Element.Name != "System.Object" && array.Element.Name != "System.String") {
			return nil, linkDesktopStateFailure("InvalidCastException", "castclass Object[] value-type array")
		}
		return array, nil
	}
	p.ObjectArrayElement = func(value any, index int32) (any, error) {
		array, ok := value.(*linkDesktopStateArray)
		if value == nil || (ok && array == nil) {
			return nil, linkDesktopStateFailure("NullReferenceException", "ldelem.ref")
		}
		if !ok {
			return nil, linkDesktopStateObjectPending("ldelem.ref array receiver")
		}
		if index < 0 || index >= array.Length {
			return nil, linkDesktopStateFailure("IndexOutOfRangeException", "ldelem.ref")
		}
		return array.at(index), nil
	}
	p.SetObjectArrayElement = func(value any, index int32, item any) error {
		array, ok := value.(*linkDesktopStateArray)
		if value == nil || (ok && array == nil) {
			return linkDesktopStateFailure("NullReferenceException", "stelem.ref")
		}
		if !ok {
			return linkDesktopStateObjectPending("stelem.ref array receiver")
		}
		if index < 0 || index >= array.Length {
			return linkDesktopStateFailure("IndexOutOfRangeException", "stelem.ref")
		}
		if array.Element == nil {
			return linkDesktopStateObjectPending("stelem.ref element identity")
		}
		if array.Element.Name != "System.Object" {
			return linkDesktopStateObjectPending("stelem.ref covariant store type check")
		}
		return array.set(index, item)
	}
	return p
}

type linkDesktopStateBoxAddress struct {
	Value any
	Type  string
}

func bindLinkDesktopFreeTextBoxConfiguration(p auth.LinkDesktopFreeTextBoxConfigurationSteps, c *linkDesktopControlState) auth.LinkDesktopFreeTextBoxConfigurationSteps {
	p.ViewState = func() (any, error) {
		bag, err := c.viewState()
		if bag == nil {
			return nil, err
		}
		return bag, err
	}
	p.StateItem = func(value any, key legacy.Text) (any, error) {
		if value == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "StateBag.get_Item")
		}
		bag, ok := value.(*linkDesktopStateBag)
		if !ok {
			return nil, linkDesktopStateObjectPending("StateBag receiver identity")
		}
		return bag.get(key)
	}
	p.StateSet = func(value any, key legacy.Text, item any) error {
		if value == nil {
			return linkDesktopStateFailure("NullReferenceException", "StateBag.set_Item")
		}
		bag, ok := value.(*linkDesktopStateBag)
		if !ok {
			return linkDesktopStateObjectPending("StateBag receiver identity")
		}
		_, err := bag.add(key, item)
		return err
	}
	p.CastString = func(value any) (legacy.Text, error) {
		if value == nil {
			return nil, nil
		}
		text, ok := value.(legacy.Text)
		if !ok {
			return nil, linkDesktopStateFailure("InvalidCastException", "castclass String")
		}
		return text, nil
	}
	p.Unbox = func(value any, name string) (any, error) {
		if value == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "unbox "+name)
		}
		valid := false
		switch name {
		case "System.Boolean":
			_, valid = value.(bool)
		case "System.Int32":
			_, valid = value.(int32)
		case "FreeTextBoxControls.DownlevelMode", "System.Web.UI.WebControls.BorderStyle":
			box, ok := value.(*linkDesktopStateEnum)
			assembly := linkDesktopStateFTBAssembly
			if name == "System.Web.UI.WebControls.BorderStyle" {
				assembly = linkDesktopStateWebAssembly
			}
			typ := linkDesktopStateObjectTypes[linkDesktopStateTextKey(legacy.TextFromString(name+", "+assembly))]
			valid = ok && box != nil && box.Type == typ
		default:
			return nil, linkDesktopStateObjectPending("unbox " + name)
		}
		if !valid {
			return nil, linkDesktopStateFailure("InvalidCastException", "unbox "+name)
		}
		return &linkDesktopStateBoxAddress{Value: value, Type: name}, nil
	}
	p.ReadUnboxed = func(value any, opcode, name string) (auth.LinkDesktopFreeTextBoxConfigurationValue, error) {
		result := auth.LinkDesktopFreeTextBoxConfigurationValue{Type: name}
		address, ok := value.(*linkDesktopStateBoxAddress)
		if !ok || address == nil || address.Type != name {
			return result, linkDesktopStateObjectPending("unbox address identity")
		}
		switch box := address.Value.(type) {
		case bool:
			if opcode != "ldind.i1" {
				return result, linkDesktopStateObjectPending("Boolean load " + opcode)
			}
			result.Boolean = box
		case int32:
			if opcode != "ldind.i4" {
				return result, linkDesktopStateObjectPending("Int32 load " + opcode)
			}
			result.Int32 = box
		case *linkDesktopStateEnum:
			if opcode != "ldind.i4" {
				return result, linkDesktopStateObjectPending("enum load " + opcode)
			}
			result.Int32 = box.Value
		default:
			return result, linkDesktopStateObjectPending("unboxed load")
		}
		return result, nil
	}
	p.Box = func(value auth.LinkDesktopFreeTextBoxConfigurationValue) (any, error) {
		switch value.Type {
		case "System.Boolean":
			return value.Boolean, nil
		case "System.Int32":
			return value.Int32, nil
		case "FreeTextBoxControls.DownlevelMode", "System.Web.UI.WebControls.BorderStyle":
			assembly := linkDesktopStateFTBAssembly
			if value.Type == "System.Web.UI.WebControls.BorderStyle" {
				assembly = linkDesktopStateWebAssembly
			}
			typ := linkDesktopStateObjectTypes[linkDesktopStateTextKey(legacy.TextFromString(value.Type+", "+assembly))]
			return &linkDesktopStateEnum{Type: typ, Value: value.Int32}, nil
		default:
			return nil, linkDesktopStateObjectPending("box " + value.Type)
		}
	}
	return p
}
