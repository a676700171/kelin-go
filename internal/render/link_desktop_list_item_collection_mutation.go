package render

// Lifecycle supplies the same raw collection/String/cast hosts. ArrayList
// mutation, IndexOf equality and all managed failures remain runtime-owned.
type LinkDesktopListItemCollectionMutationSteps struct {
	Lifecycle    LinkDesktopListItemCollectionLifecycleSteps
	ListSetItem  func(list any, index int32, item any) error
	ListClear    func(list any) error
	ListInsert   func(list any, index int32, item any) error
	ListRemoveAt func(list any, index int32) error
	ListIndexOf  func(list, item any) (int32, error)
	IndexOf      func(collection, item any) (int32, error)
	RemoveAt     func(collection any, index int32) error
	InsertItem   func(collection any, index int32, item any) error
	RemoveItem   func(collection, item any) error
}

func linkDesktopListCollectionMutationPending(stage string) error {
	return linkDesktopStandardControlPending("ListItemCollection mutation " + stage)
}

func (p LinkDesktopListItemCollectionMutationSteps) list() (any, error) {
	if p.Lifecycle.ReadList == nil {
		return nil, linkDesktopListCollectionMutationPending("ldfld listItems")
	}
	return p.Lifecycle.ReadList(p.Lifecycle.Collection)
}

func (p LinkDesktopListItemCollectionMutationSteps) markFullIfMarked() error {
	marked, err := p.Lifecycle.flag("marked")
	if err != nil || !marked {
		return err
	}
	return p.Lifecycle.storeFlag("saveAll", true)
}

// Original IList.set_Item RVA1209020/19 captures list BEFORE cast. There is
// NO marked/saveAll/Dirty/Track branch,even on a tracked collection.
func WriteLinkDesktopListItemCollectionInterfaceItem(p LinkDesktopListItemCollectionMutationSteps, index int32, value any) error {
	list, err := p.list()
	if err != nil {
		return err
	}
	if p.Lifecycle.CastItem == nil {
		return linkDesktopListCollectionMutationPending("castclass ListItem")
	}
	item, err := p.Lifecycle.CastItem(value)
	if err != nil {
		return err
	}
	if p.ListSetItem == nil {
		return linkDesktopListCollectionMutationPending("callvirt ArrayList.set_Item")
	}
	return p.ListSetItem(list, index, item)
}

// Original IndexOf RVA1209661/13 delegates to the live ArrayList. It is not a
// FindByText/Value loop or a Go reference-equality implementation.
func IndexLinkDesktopListItemCollectionItem(p LinkDesktopListItemCollectionMutationSteps, item any) (int32, error) {
	list, err := p.list()
	if err != nil {
		return 0, err
	}
	if p.ListIndexOf == nil {
		return 0, linkDesktopListCollectionMutationPending("callvirt ArrayList.IndexOf")
	}
	return p.ListIndexOf(list, item)
}

// Clear/Insert/RemoveAt complete the ArrayList call BEFORE reading raw marked.
// If marked,they set saveAll=true;they never Dirty or Track an individual item.
func ClearLinkDesktopListItemCollection(p LinkDesktopListItemCollectionMutationSteps) error {
	list, err := p.list()
	if err != nil {
		return err
	}
	if p.ListClear == nil {
		return linkDesktopListCollectionMutationPending("callvirt ArrayList.Clear")
	}
	if err := p.ListClear(list); err != nil {
		return err
	}
	return p.markFullIfMarked()
}

func InsertLinkDesktopListItemCollectionItem(p LinkDesktopListItemCollectionMutationSteps, index int32, item any) error {
	list, err := p.list()
	if err != nil {
		return err
	}
	if p.ListInsert == nil {
		return linkDesktopListCollectionMutationPending("callvirt ArrayList.Insert")
	}
	if err := p.ListInsert(list, index, item); err != nil {
		return err
	}
	return p.markFullIfMarked()
}

func InsertLinkDesktopListItemCollectionText(p LinkDesktopListItemCollectionMutationSteps, index int32, text any) error {
	if p.Lifecycle.NewTextItem == nil {
		return linkDesktopListCollectionMutationPending("new ListItem(String)")
	}
	item, err := p.Lifecycle.NewTextItem(text)
	if err != nil {
		return err
	}
	if p.InsertItem == nil {
		return linkDesktopListCollectionMutationPending("nonvirtual Insert(Int32,ListItem)")
	}
	return p.InsertItem(p.Lifecycle.Collection, index, item)
}

func InsertLinkDesktopListItemCollectionInterface(p LinkDesktopListItemCollectionMutationSteps, index int32, value any) error {
	if p.Lifecycle.CastItem == nil {
		return linkDesktopListCollectionMutationPending("castclass ListItem")
	}
	item, err := p.Lifecycle.CastItem(value)
	if err != nil {
		return err
	}
	if p.InsertItem == nil {
		return linkDesktopListCollectionMutationPending("nonvirtual Insert(Int32,ListItem)")
	}
	return p.InsertItem(p.Lifecycle.Collection, index, item)
}

func RemoveLinkDesktopListItemCollectionAt(p LinkDesktopListItemCollectionMutationSteps, index int32) error {
	list, err := p.list()
	if err != nil {
		return err
	}
	if p.ListRemoveAt == nil {
		return linkDesktopListCollectionMutationPending("callvirt ArrayList.RemoveAt")
	}
	if err := p.ListRemoveAt(list, index); err != nil {
		return err
	}
	return p.markFullIfMarked()
}

func (p LinkDesktopListItemCollectionMutationSteps) removeLocated(item any) error {
	if p.IndexOf == nil {
		return linkDesktopListCollectionMutationPending("nonvirtual IndexOf(ListItem)")
	}
	index, err := p.IndexOf(p.Lifecycle.Collection, item)
	if err != nil {
		return err
	}
	if index < 0 {
		return nil
	}
	if p.RemoveAt == nil {
		return linkDesktopListCollectionMutationPending("nonvirtual RemoveAt(Int32)")
	}
	return p.RemoveAt(p.Lifecycle.Collection, index)
}

// Original Remove(String) constructs a ListItem and calls IndexOf,not the
// Remove(ListItem) host. The latter has the same conditional RemoveAt branch.
func RemoveLinkDesktopListItemCollectionText(p LinkDesktopListItemCollectionMutationSteps, text any) error {
	if p.Lifecycle.NewTextItem == nil {
		return linkDesktopListCollectionMutationPending("new ListItem(String)")
	}
	item, err := p.Lifecycle.NewTextItem(text)
	if err != nil {
		return err
	}
	return p.removeLocated(item)
}

func RemoveLinkDesktopListItemCollectionItem(p LinkDesktopListItemCollectionMutationSteps, item any) error {
	return p.removeLocated(item)
}

func RemoveLinkDesktopListItemCollectionInterface(p LinkDesktopListItemCollectionMutationSteps, value any) error {
	if p.Lifecycle.CastItem == nil {
		return linkDesktopListCollectionMutationPending("castclass ListItem")
	}
	item, err := p.Lifecycle.CastItem(value)
	if err != nil {
		return err
	}
	if p.RemoveItem == nil {
		return linkDesktopListCollectionMutationPending("nonvirtual Remove(ListItem)")
	}
	return p.RemoveItem(p.Lifecycle.Collection, item)
}

// Bind leaf bodies BEFORE the nested Remove body,while preserving supplied
// nonvirtual hosts. Each callback forwards the actual collection argument.
func LinkDesktopListItemCollectionMutationBodyBindings(p LinkDesktopListItemCollectionMutationSteps) LinkDesktopListItemCollectionMutationSteps {
	if p.IndexOf == nil {
		template := p
		p.IndexOf = func(collection, item any) (int32, error) {
			steps := template
			steps.Lifecycle.Collection = collection
			return IndexLinkDesktopListItemCollectionItem(steps, item)
		}
	}
	if p.RemoveAt == nil {
		template := p
		p.RemoveAt = func(collection any, index int32) error {
			steps := template
			steps.Lifecycle.Collection = collection
			return RemoveLinkDesktopListItemCollectionAt(steps, index)
		}
	}
	if p.InsertItem == nil {
		template := p
		p.InsertItem = func(collection any, index int32, item any) error {
			steps := template
			steps.Lifecycle.Collection = collection
			return InsertLinkDesktopListItemCollectionItem(steps, index, item)
		}
	}
	if p.RemoveItem == nil {
		template := p
		p.RemoveItem = func(collection, item any) error {
			steps := template
			steps.Lifecycle.Collection = collection
			return RemoveLinkDesktopListItemCollectionItem(steps, item)
		}
	}
	return p
}

func LinkDesktopListItemCollectionMutationReadonlyBindings(p LinkDesktopListItemCollectionMutationSteps, collection LinkDesktopListItemCollectionReadonlySteps) LinkDesktopListItemCollectionMutationSteps {
	if p.Lifecycle.ReadList == nil {
		p.Lifecycle.ReadList = collection.ListItemsField
	}
	if p.Lifecycle.CastItem == nil {
		p.Lifecycle.CastItem = collection.CastListItem
	}
	return p
}
