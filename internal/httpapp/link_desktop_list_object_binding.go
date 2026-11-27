package httpapp

import (
	"math"
	"slices"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type linkDesktopListItemAttributes struct{ Bag *linkDesktopStateBag }

type linkDesktopListItemObject struct {
	Text, Value                         legacy.Text
	Enabled, Selected, Marked           bool
	TextDirty, ValueDirty, EnabledDirty bool
	Attributes                          *linkDesktopListItemAttributes
}

// This is the actual same-control list object, not a text/value projection.
type linkDesktopListItemCollectionObject struct {
	List            *linkDesktopListArrayObject
	Marked, SaveAll bool
}

func linkDesktopListItemCast(value any) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, nil
	}
	if _, ok := value.(*linkDesktopListItemObject); !ok {
		return nil, linkDesktopStateFailure("InvalidCastException", "castclass ListItem")
	}
	return value, nil
}

func linkDesktopListItemReceiver(value any) (*linkDesktopListItemObject, error) {
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "ListItem receiver")
	}
	item, ok := value.(*linkDesktopListItemObject)
	if !ok {
		return nil, linkDesktopStateObjectPending("actual ListItem object")
	}
	return item, nil
}

func linkDesktopListItemFlag(value any, field string) (bool, error) {
	item, err := linkDesktopListItemReceiver(value)
	if err != nil {
		return false, err
	}
	switch field {
	case "enabled":
		return item.Enabled, nil
	case "selected":
		return item.Selected, nil
	case "marked":
		return item.Marked, nil
	case "textisdirty":
		return item.TextDirty, nil
	case "valueisdirty":
		return item.ValueDirty, nil
	case "enabledisdirty":
		return item.EnabledDirty, nil
	default:
		return false, linkDesktopStateObjectPending("ListItem field " + field)
	}
}

func linkDesktopListItemStoreFlag(value any, field string, flag bool) error {
	item, err := linkDesktopListItemReceiver(value)
	if err != nil {
		return err
	}
	switch field {
	case "enabled":
		item.Enabled = flag
	case "selected":
		item.Selected = flag
	case "marked":
		item.Marked = flag
	case "textisdirty":
		item.TextDirty = flag
	case "valueisdirty":
		item.ValueDirty = flag
	case "enabledisdirty":
		item.EnabledDirty = flag
	default:
		return linkDesktopStateObjectPending("ListItem field " + field)
	}
	return nil
}

func linkDesktopListItemLifeSteps() render.LinkDesktopListItemLifecycleSteps {
	p := render.LinkDesktopListItemLifecycleSteps{
		Allocate: func() (any, error) { return &linkDesktopListItemObject{}, nil },
		ObjectCtor: func(value any) error {
			_, err := linkDesktopListItemReceiver(value)
			return err
		},
		StoreString: func(value any, field string, raw any) error {
			item, err := linkDesktopListItemReceiver(value)
			if err != nil {
				return err
			}
			text, err := linkDesktopInputStateString(raw)
			if err != nil {
				return err
			}
			switch field {
			case "text":
				item.Text = text
			case "value":
				item.Value = text
			default:
				return linkDesktopStateObjectPending("ListItem String field " + field)
			}
			return nil
		},
		ReadFlag: linkDesktopListItemFlag, StoreFlag: linkDesktopListItemStoreFlag,
	}
	p = render.LinkDesktopListItemConstructorBodyBindings(p)
	p.Tracking = render.LinkDesktopListItemTrackingBaseReader(p)
	p.TrackBody = render.LinkDesktopListItemTrackBaseReader(p)
	return p
}

func linkDesktopListStringObject(text legacy.Text) any {
	if text == nil {
		return nil
	}
	return slices.Clone(text)
}

func linkDesktopNewListItem(text, value legacy.Text) (any, error) {
	return render.NewLinkDesktopListItemFull(linkDesktopListItemLifeSteps(), linkDesktopListStringObject(text), linkDesktopListStringObject(value), true)
}

func linkDesktopListItemReadSteps() render.LinkDesktopListItemReadonlySteps {
	return render.LinkDesktopListItemReadonlySteps{
		EnabledField:  func(value any) (bool, error) { return linkDesktopListItemFlag(value, "enabled") },
		SelectedField: func(value any) (bool, error) { return linkDesktopListItemFlag(value, "selected") },
		TextField: func(value any) (legacy.Text, error) {
			item, err := linkDesktopListItemReceiver(value)
			if err != nil {
				return nil, err
			}
			return slices.Clone(item.Text), nil
		},
		ValueField: func(value any) (legacy.Text, error) {
			item, err := linkDesktopListItemReceiver(value)
			if err != nil {
				return nil, err
			}
			return slices.Clone(item.Value), nil
		},
		AttributesField: func(value any) (any, error) {
			item, err := linkDesktopListItemReceiver(value)
			if err != nil || item.Attributes == nil {
				return nil, err
			}
			return item.Attributes, nil
		},
		StoreAttributes: func(value, attributes any) error {
			item, err := linkDesktopListItemReceiver(value)
			if err != nil {
				return err
			}
			collection, ok := attributes.(*linkDesktopListItemAttributes)
			if !ok || collection == nil {
				return linkDesktopStateObjectPending("actual AttributeCollection")
			}
			item.Attributes = collection
			return nil
		},
		NewStateBag: func(ignoreCase bool) (any, error) { return &linkDesktopStateBag{IgnoreCase: ignoreCase}, nil },
		NewAttributeCollection: func(value any) (any, error) {
			bag, ok := value.(*linkDesktopStateBag)
			if !ok || bag == nil {
				return nil, linkDesktopStateObjectPending("AttributeCollection actual StateBag")
			}
			return &linkDesktopListItemAttributes{Bag: bag}, nil
		},
		AttributeCount: func(value any) (int32, error) {
			collection, ok := value.(*linkDesktopListItemAttributes)
			if !ok || collection == nil || collection.Bag == nil || len(collection.Bag.Entries) > math.MaxInt32 {
				return 0, linkDesktopStateObjectPending("AttributeCollection actual Count")
			}
			return int32(len(collection.Bag.Entries)), nil
		},
	}
}

func linkDesktopListCollectionReceiver(value any) (*linkDesktopListItemCollectionObject, error) {
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "ListItemCollection receiver")
	}
	collection, ok := value.(*linkDesktopListItemCollectionObject)
	if !ok {
		return nil, linkDesktopStateObjectPending("actual ListItemCollection object")
	}
	return collection, nil
}

func linkDesktopListCollectionReadSteps() render.LinkDesktopListItemCollectionReadonlySteps {
	return render.LinkDesktopListItemCollectionReadonlySteps{
		ListItemsField: func(value any) (any, error) {
			collection, err := linkDesktopListCollectionReceiver(value)
			if err != nil || collection.List == nil {
				return nil, err
			}
			return collection.List, nil
		},
		ArrayListCount: linkDesktopListArrayCount, ArrayListItem: linkDesktopListArrayItem,
		ArrayListEnumerator: linkDesktopListArrayEnumerator, CastListItem: linkDesktopListItemCast,
	}
}

func linkDesktopListCollectionCount(value any) (int32, error) {
	p := linkDesktopListCollectionReadSteps()
	p.Collection = value
	return render.ReadLinkDesktopListItemCollectionCount(p)
}

func linkDesktopListCollectionItem(value any, index int32) (any, error) {
	p := linkDesktopListCollectionReadSteps()
	p.Collection = value
	return render.ReadLinkDesktopListItemCollectionItem(p, index)
}

func linkDesktopListCollectionLifeSteps() render.LinkDesktopListItemCollectionLifecycleSteps {
	p := render.LinkDesktopListItemCollectionLifecycleSteps{
		Allocate: func() (any, error) { return &linkDesktopListItemCollectionObject{}, nil },
		ObjectCtor: func(value any) error {
			_, err := linkDesktopListCollectionReceiver(value)
			return err
		},
		NewArrayList: func() (any, error) { return newLinkDesktopListArrayDefault(), nil },
		StoreList: func(value, raw any) error {
			collection, err := linkDesktopListCollectionReceiver(value)
			if err != nil {
				return err
			}
			list, err := linkDesktopListArrayReceiver(raw)
			if err != nil {
				return err
			}
			collection.List = list
			return nil
		},
		ReadList: linkDesktopListCollectionReadSteps().ListItemsField,
		ReadFlag: func(value any, field string) (bool, error) {
			collection, err := linkDesktopListCollectionReceiver(value)
			if err != nil {
				return false, err
			}
			switch field {
			case "marked":
				return collection.Marked, nil
			case "saveAll":
				return collection.SaveAll, nil
			default:
				return false, linkDesktopStateObjectPending("ListItemCollection field " + field)
			}
		},
		StoreFlag: func(value any, field string, flag bool) error {
			collection, err := linkDesktopListCollectionReceiver(value)
			if err != nil {
				return err
			}
			switch field {
			case "marked":
				collection.Marked = flag
			case "saveAll":
				collection.SaveAll = flag
			default:
				return linkDesktopStateObjectPending("ListItemCollection field " + field)
			}
			return nil
		},
		ListAdd: linkDesktopListArrayAdd,
		CastItem: linkDesktopListItemCast, Count: linkDesktopListCollectionCount, Item: linkDesktopListCollectionItem,
		CheckItemReceiver: func(value any) error { _, err := linkDesktopListItemReceiver(value); return err },
	}
	p = render.LinkDesktopListItemCollectionLifecycleItemBindings(p, linkDesktopListItemLifeSteps())
	return render.LinkDesktopListItemCollectionLifecycleBodyBindings(p)
}

func linkDesktopListCollectionInsert(value any, index int32, item any) error {
	collection, err := linkDesktopListCollectionReceiver(value)
	if err != nil {
		return err
	}
	if err := linkDesktopListArrayInsert(collection.List, index, item); err != nil {
		return err
	}
	// New passive token06004871: Insert marks saveAll, NOT item Dirty/Track.
	if collection.Marked {
		collection.SaveAll = true
	}
	return nil
}

func linkDesktopListCollectionClear(value any) error {
	collection, err := linkDesktopListCollectionReceiver(value)
	if err != nil {
		return err
	}
	if err := linkDesktopListArrayClear(collection.List); err != nil {
		return err
	}
	if collection.Marked {
		collection.SaveAll = true
	}
	return nil
}

func linkDesktopListFinderSteps() render.LinkDesktopListItemFinderSteps {
	p := render.LinkDesktopListItemFinderSteps{
		CheckItemReceiver: func(value any) error { _, err := linkDesktopListItemReceiver(value); return err },
		MoveNext: func(value any) (bool, error) {
			e, ok := value.(*linkDesktopDispatchEnumerator)
			if !ok || e == nil || e.MoveNext == nil {
				return false, linkDesktopStateObjectPending("ListItem actual IEnumerator.MoveNext")
			}
			return e.MoveNext()
		},
		Current: func(value any) (any, error) {
			e, ok := value.(*linkDesktopDispatchEnumerator)
			if !ok || e == nil || e.Current == nil {
				return nil, linkDesktopStateObjectPending("ListItem actual IEnumerator.Current")
			}
			return e.Current()
		},
		StringEquals: func(receiver, argument legacy.Text) (bool, error) {
			if receiver == nil {
				return false, linkDesktopStateFailure("NullReferenceException", "String.Equals receiver")
			}
			return argument != nil && slices.Equal(receiver, argument), nil
		},
		AsDisposable: func(value any) (any, error) {
			e, ok := value.(*linkDesktopDispatchEnumerator)
			if !ok || e == nil {
				return nil, linkDesktopStateObjectPending("ListItem actual enumerator interface identity")
			}
			if e.Dispose == nil {
				return nil, nil
			}
			return e, nil
		},
		Dispose: func(value any) error {
			e, ok := value.(*linkDesktopDispatchEnumerator)
			if !ok || e == nil || e.Dispose == nil {
				return linkDesktopStateObjectPending("ListItem actual IDisposable.Dispose")
			}
			return e.Dispose()
		},
	}
	p = render.LinkDesktopListItemFinderCollectionBindings(p, linkDesktopListCollectionReadSteps())
	p = render.LinkDesktopListItemFinderItemBindings(p, linkDesktopListItemReadSteps())
	return render.LinkDesktopListItemFinderBodyBindings(p)
}
