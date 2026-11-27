package render

// These callbacks read the same runtime ListItemCollection and ArrayList.
// ArrayList virtual calls, bounds/version behavior and typed casts stay with B.
type LinkDesktopListItemCollectionReadonlySteps struct {
	Collection          any
	ListItemsField      func(collection any) (any, error)
	ArrayListCount      func(list any) (int32, error)
	ArrayListItem       func(list any, index int32) (any, error)
	CastListItem        func(value any) (any, error)
	ArrayListEnumerator func(list any) (any, error)
}

func linkDesktopListItemCollectionReadonlyPending(stage string) error {
	return linkDesktopStandardControlPending("ListItemCollection readonly " + stage)
}
func (p LinkDesktopListItemCollectionReadonlySteps) list() (any, error) {
	if p.ListItemsField == nil {
		return nil, linkDesktopListItemCollectionReadonlyPending("ldfld listItems")
	}
	return p.ListItemsField(p.Collection)
}
func ReadLinkDesktopListItemCollectionCount(p LinkDesktopListItemCollectionReadonlySteps) (int32, error) {
	list, err := p.list()
	if err != nil {
		return 0, err
	}
	if p.ArrayListCount == nil {
		return 0, linkDesktopListItemCollectionReadonlyPending("virtual ArrayList.get_Count")
	}
	return p.ArrayListCount(list)
}

// Original Item18: call ArrayList.get_Item first, then castclass ListItem.
// Null passes the cast unchanged; incompatible objects throw, not isinst/skip.
func ReadLinkDesktopListItemCollectionItem(p LinkDesktopListItemCollectionReadonlySteps, index int32) (any, error) {
	list, err := p.list()
	if err != nil {
		return nil, err
	}
	if p.ArrayListItem == nil {
		return nil, linkDesktopListItemCollectionReadonlyPending("virtual ArrayList.get_Item")
	}
	value, err := p.ArrayListItem(list, index)
	if err != nil {
		return nil, err
	}
	if p.CastListItem == nil {
		return nil, linkDesktopListItemCollectionReadonlyPending("castclass ListItem")
	}
	return p.CastListItem(value)
}
func ReadLinkDesktopListItemCollectionEnumerator(p LinkDesktopListItemCollectionReadonlySteps) (any, error) {
	list, err := p.list()
	if err != nil {
		return nil, err
	}
	if p.ArrayListEnumerator == nil {
		return nil, linkDesktopListItemCollectionReadonlyPending("virtual ArrayList.GetEnumerator")
	}
	return p.ArrayListEnumerator(list)
}

// Only the two collection getter callbacks change. Items is still captured by
// the original ListControl renderer; its Count local is not recomputed per item.
func LinkDesktopListItemCollectionStandardRenderSteps(p LinkDesktopStandardListRenderSteps, h LinkDesktopListItemCollectionReadonlySteps) LinkDesktopStandardListRenderSteps {
	p.Count = func(collection any) (int32, error) {
		steps := h
		steps.Collection = collection
		return ReadLinkDesktopListItemCollectionCount(steps)
	}
	p.Item = func(collection any, index int32) (any, error) {
		steps := h
		steps.Collection = collection
		return ReadLinkDesktopListItemCollectionItem(steps, index)
	}
	return p
}
func LinkDesktopListItemCollectionEnumeratorReader(p LinkDesktopListItemCollectionReadonlySteps) func(any) (any, error) {
	return func(collection any) (any, error) {
		steps := p
		steps.Collection = collection
		return ReadLinkDesktopListItemCollectionEnumerator(steps)
	}
}
