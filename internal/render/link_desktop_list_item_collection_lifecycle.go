package render

// Raw collection fields and exact nonvirtual method hosts remain runtime-owned.
type LinkDesktopListItemCollectionLifecycleSteps struct {
	Collection        any
	Allocate          func() (any, error)
	ObjectCtor        func(collection any) error
	NewArrayList      func() (any, error)
	StoreList         func(collection, list any) error
	ReadList          func(collection any) (any, error)
	ReadFlag          func(collection any, field string) (bool, error)
	StoreFlag         func(collection any, field string, value bool) error
	ListAdd           func(list, item any) (int32, error)
	CastItem          func(value any) (any, error)
	NewTextItem       func(text any) (any, error)
	AddItem           func(collection, item any) error
	ItemDirty         func(item any, value bool) error
	Count             func(collection any) (int32, error)
	Item              func(collection any, index int32) (any, error)
	ItemTrack         func(item any) error
	CheckItemReceiver func(item any) error
	TrackBody         func(collection any) error
	ArrayLength       func(array any) (int32, error)
	ArrayItem         func(array any, index int32) (any, error)
	NewArgumentNull   func(parameter string) (any, error)
	Throw             func(exception any) error
}

func linkDesktopListCollectionLifePending(stage string) error {
	return linkDesktopStandardControlPending("ListItemCollection lifecycle " + stage)
}

func (p LinkDesktopListItemCollectionLifecycleSteps) flag(field string) (bool, error) {
	if p.ReadFlag == nil {
		return false, linkDesktopListCollectionLifePending("ldfld " + field)
	}
	return p.ReadFlag(p.Collection, field)
}

func (p LinkDesktopListItemCollectionLifecycleSteps) storeFlag(field string, value bool) error {
	if p.StoreFlag == nil {
		return linkDesktopListCollectionLifePending("stfld " + field)
	}
	return p.StoreFlag(p.Collection, field, value)
}

// Original RVA1208954/32 explicitly initializes marked/saveAll AFTER the new
// ArrayList field store, unlike the ListItem constructor's untouched dirty flags.
func ConstructLinkDesktopListItemCollection(p LinkDesktopListItemCollectionLifecycleSteps) error {
	if p.ObjectCtor == nil {
		return linkDesktopListCollectionLifePending("nonvirtual Object.ctor")
	}
	if err := p.ObjectCtor(p.Collection); err != nil {
		return err
	}
	if p.NewArrayList == nil {
		return linkDesktopListCollectionLifePending("new ArrayList()")
	}
	list, err := p.NewArrayList()
	if err != nil {
		return err
	}
	if p.StoreList == nil {
		return linkDesktopListCollectionLifePending("stfld listItems")
	}
	if err := p.StoreList(p.Collection, list); err != nil {
		return err
	}
	if err := p.storeFlag("marked", false); err != nil {
		return err
	}
	return p.storeFlag("saveAll", false)
}

func NewLinkDesktopListItemCollection(p LinkDesktopListItemCollectionLifecycleSteps) (any, error) {
	if p.Allocate == nil {
		return nil, linkDesktopListCollectionLifePending("newobj zeroed collection allocation")
	}
	collection, err := p.Allocate()
	if err != nil {
		return nil, err
	}
	p.Collection = collection
	if err := ConstructLinkDesktopListItemCollection(p); err != nil {
		return nil, err
	}
	return collection, nil
}

func (p LinkDesktopListItemCollectionLifecycleSteps) append(item any) (int32, error) {
	if p.ReadList == nil {
		return 0, linkDesktopListCollectionLifePending("ldfld listItems")
	}
	list, err := p.ReadList(p.Collection)
	if err != nil {
		return 0, err
	}
	if p.ListAdd == nil {
		return 0, linkDesktopListCollectionLifePending("callvirt ArrayList.Add")
	}
	return p.ListAdd(list, item)
}

func (p LinkDesktopListItemCollectionLifecycleSteps) dirtyIfMarked(item any) error {
	marked, err := p.flag("marked")
	if err != nil || !marked {
		return err
	}
	if p.ItemDirty == nil {
		return linkDesktopListCollectionLifePending("callvirt nonvirtual ListItem.set_Dirty")
	}
	return p.ItemDirty(item, true)
}

// Original RVA1209094/29 appends FIRST, then reads raw marked and sets Dirty.
// It does not Track the newly appended item, query an interface or set saveAll.
func AddLinkDesktopListItemCollectionItem(p LinkDesktopListItemCollectionLifecycleSteps, item any) error {
	if _, err := p.append(item); err != nil {
		return err
	}
	return p.dirtyIfMarked(item)
}

// Original RVA1209080/13 constructs the String item BEFORE entering Add.
func AddLinkDesktopListItemCollectionText(p LinkDesktopListItemCollectionLifecycleSteps, text any) error {
	if p.NewTextItem == nil {
		return linkDesktopListCollectionLifePending("new ListItem(String)")
	}
	item, err := p.NewTextItem(text)
	if err != nil {
		return err
	}
	if p.AddItem == nil {
		return linkDesktopListCollectionLifePending("nonvirtual Add(ListItem)")
	}
	return p.AddItem(p.Collection, item)
}

// Original IList.Add RVA1209124/37 casts before collection field access and
// returns the exact ArrayList.Add result captured before marked/Dirty calls.
func AddLinkDesktopListItemCollectionInterface(p LinkDesktopListItemCollectionLifecycleSteps, value any) (int32, error) {
	if p.CastItem == nil {
		return 0, linkDesktopListCollectionLifePending("castclass ListItem")
	}
	item, err := p.CastItem(value)
	if err != nil {
		return 0, err
	}
	index, err := p.append(item)
	if err != nil {
		return 0, err
	}
	if err := p.dirtyIfMarked(item); err != nil {
		return 0, err
	}
	return index, nil
}

// Original AddRange RVA1209176/42 checks the typed array reference for null,
// then uses indexed fresh element/length reads and the nonvirtual Add host.
func AddLinkDesktopListItemCollectionRange(p LinkDesktopListItemCollectionLifecycleSteps, items any) error {
	if items == nil {
		if p.NewArgumentNull == nil {
			return linkDesktopListCollectionLifePending("new ArgumentNullException(items)")
		}
		exception, err := p.NewArgumentNull("items")
		if err != nil {
			return err
		}
		if p.Throw == nil {
			return linkDesktopListCollectionLifePending("throw ArgumentNullException")
		}
		if err := p.Throw(exception); err != nil {
			return err
		}
		return linkDesktopListCollectionLifePending("throw returned normally")
	}
	array := items
	for index := int32(0); ; index++ {
		if p.ArrayLength == nil {
			return linkDesktopListCollectionLifePending("ldlen/conv.i4 ListItem[]")
		}
		length, err := p.ArrayLength(array)
		if err != nil {
			return err
		}
		if index >= length {
			return nil
		}
		if p.ArrayItem == nil {
			return linkDesktopListCollectionLifePending("ldelem.ref ListItem[]")
		}
		item, err := p.ArrayItem(array, index)
		if err != nil {
			return err
		}
		if p.AddItem == nil {
			return linkDesktopListCollectionLifePending("nonvirtual Add(ListItem)")
		}
		if err := p.AddItem(p.Collection, item); err != nil {
			return err
		}
	}
}

// Original internal Track RVA1210188/37: marked=true, then fresh Count/Item
// per index and callvirt the NONVIRTUAL item Track body (including null failure).
func TrackLinkDesktopListItemCollectionViewState(p LinkDesktopListItemCollectionLifecycleSteps) error {
	if err := p.storeFlag("marked", true); err != nil {
		return err
	}
	for index := int32(0); ; index++ {
		if p.Count == nil {
			return linkDesktopListCollectionLifePending("nonvirtual collection Count")
		}
		count, err := p.Count(p.Collection)
		if err != nil {
			return err
		}
		if index >= count {
			return nil
		}
		if p.Item == nil {
			return linkDesktopListCollectionLifePending("nonvirtual collection Item")
		}
		item, err := p.Item(p.Collection, index)
		if err != nil {
			return err
		}
		if p.ItemTrack == nil {
			return linkDesktopListCollectionLifePending("callvirt nonvirtual ListItem.TrackViewState")
		}
		if err := p.ItemTrack(item); err != nil {
			return err
		}
	}
}

func TrackLinkDesktopListItemCollectionViewStateInterface(p LinkDesktopListItemCollectionLifecycleSteps) error {
	if p.TrackBody == nil {
		return linkDesktopListCollectionLifePending("nonvirtual collection TrackViewState")
	}
	return p.TrackBody(p.Collection)
}

func ReadLinkDesktopListItemCollectionTracking(p LinkDesktopListItemCollectionLifecycleSteps) (bool, error) {
	return p.flag("marked")
}

// Explicit original-body selection, never an inferred derived/interface slot.
func LinkDesktopListItemCollectionLifecycleBodyBindings(p LinkDesktopListItemCollectionLifecycleSteps) LinkDesktopListItemCollectionLifecycleSteps {
	template := p
	if p.AddItem == nil {
		p.AddItem = func(collection, item any) error {
			steps := template
			steps.Collection = collection
			return AddLinkDesktopListItemCollectionItem(steps, item)
		}
	}
	if p.TrackBody == nil {
		p.TrackBody = func(collection any) error {
			steps := template
			steps.Collection = collection
			return TrackLinkDesktopListItemCollectionViewState(steps)
		}
	}
	return p
}

func LinkDesktopListItemCollectionLifecycleItemBindings(p LinkDesktopListItemCollectionLifecycleSteps, lifecycle LinkDesktopListItemLifecycleSteps) LinkDesktopListItemCollectionLifecycleSteps {
	if p.NewTextItem == nil {
		p.NewTextItem = func(text any) (any, error) {
			steps, err := lifecycle.allocated()
			if err != nil {
				return nil, err
			}
			if err := ConstructLinkDesktopListItemText(steps, text); err != nil {
				return nil, err
			}
			return steps.Item, nil
		}
	}
	if p.ItemDirty == nil {
		p.ItemDirty = func(item any, value bool) error {
			if p.CheckItemReceiver == nil {
				return linkDesktopListCollectionLifePending("callvirt ListItem receiver check")
			}
			if err := p.CheckItemReceiver(item); err != nil {
				return err
			}
			steps := lifecycle
			steps.Item = item
			return WriteLinkDesktopListItemDirty(steps, value)
		}
	}
	if p.ItemTrack == nil {
		p.ItemTrack = func(item any) error {
			if p.CheckItemReceiver == nil {
				return linkDesktopListCollectionLifePending("callvirt ListItem receiver check")
			}
			if err := p.CheckItemReceiver(item); err != nil {
				return err
			}
			steps := lifecycle
			steps.Item = item
			return TrackLinkDesktopListItemViewState(steps)
		}
	}
	return p
}

func LinkDesktopListStatePrimitiveCollectionLifecycleBindings(p LinkDesktopListStatePrimitiveSteps, collection LinkDesktopListItemCollectionLifecycleSteps) LinkDesktopListStatePrimitiveSteps {
	if p.AddItem == nil {
		p.AddItem = func(owner, item any) error {
			steps := collection
			steps.Collection = owner
			return AddLinkDesktopListItemCollectionItem(steps, item)
		}
	}
	return p
}
