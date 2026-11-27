package httpapp

import (
	"errors"
	"math"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func linkDesktopListStateReference(value any) any {
	if linkDesktopControlStateNull(value) {
		return nil
	}
	return value
}

func linkDesktopListStateIsPair(value any) (any, error) {
	if pair, ok := value.(*linkDesktopStatePair); ok && pair != nil {
		return pair, nil
	}
	return nil, nil
}

func linkDesktopListStateCastPair(value any) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, nil
	}
	if pair, ok := value.(*linkDesktopStatePair); ok {
		return pair, nil
	}
	return nil, linkDesktopStateFailure("InvalidCastException", "List state castclass Pair")
}

func linkDesktopListStateIsTriplet(value any) (any, error) {
	if triplet, ok := value.(*linkDesktopStateTriplet); ok && triplet != nil {
		return triplet, nil
	}
	return nil, nil
}

func linkDesktopListStateCastTriplet(value any) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, nil
	}
	if triplet, ok := value.(*linkDesktopStateTriplet); ok {
		return triplet, nil
	}
	return nil, linkDesktopStateFailure("InvalidCastException", "List state castclass Triplet")
}

func linkDesktopListStateField(value any, field string) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "List state ldfld "+field)
	}
	var raw any
	switch state := value.(type) {
	case *linkDesktopStatePair:
		switch field {
		case "First":
			raw = state.First
		case "Second":
			raw = state.Second
		default:
			return nil, linkDesktopStateObjectPending("Pair field " + field)
		}
	case *linkDesktopStateTriplet:
		switch field {
		case "First":
			raw = state.First
		case "Second":
			raw = state.Second
		case "Third":
			raw = state.Third
		default:
			return nil, linkDesktopStateObjectPending("Triplet field " + field)
		}
	default:
		return nil, linkDesktopStateObjectPending("actual Pair/Triplet field receiver")
	}
	return linkDesktopListStateReference(raw), nil
}

func linkDesktopListStateIsArrayList(value any) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, nil
	}
	switch value.(type) {
	case *linkDesktopStateList, *linkDesktopListArrayObject:
		return value, nil
	default:
		return nil, nil
	}
}

func linkDesktopListStateCastArrayList(value any) (any, error) {
	list, err := linkDesktopListStateIsArrayList(value)
	if err != nil || list != nil || linkDesktopControlStateNull(value) {
		return list, err
	}
	return nil, linkDesktopStateFailure("InvalidCastException", "List state castclass ArrayList")
}

func linkDesktopListStateArrayListCount(value any) (int32, error) {
	if list, ok := value.(*linkDesktopStateList); ok && list != nil {
		if len(list.Items) > math.MaxInt32 {
			return 0, linkDesktopStateObjectPending("state ArrayList Count outside Int32")
		}
		return int32(len(list.Items)), nil
	}
	return linkDesktopListArrayCount(value)
}

func linkDesktopListStateArrayListItem(value any, index int32) (any, error) {
	if list, ok := value.(*linkDesktopStateList); ok && list != nil {
		if index < 0 || int64(index) >= int64(len(list.Items)) {
			return nil, linkDesktopStateFailure("ArgumentOutOfRangeException", "state ArrayList.Item index")
		}
		return linkDesktopListStateReference(list.Items[index]), nil
	}
	return linkDesktopListArrayItem(value, index)
}

func linkDesktopListStateArrayListAdd(value, item any) (int32, error) {
	if list, ok := value.(*linkDesktopStateList); ok && list != nil {
		if len(list.Items) > math.MaxInt32 || cap(list.Items) > math.MaxInt32 {
			return 0, linkDesktopStateObjectPending("state ArrayList storage outside Int32")
		}
		// Keep the codec object and cached reference; delegate backing growth to
		// the same real ArrayList host used by the item collection.
		buffer := list.Items[:cap(list.Items)]
		if buffer == nil {
			buffer = []any{}
		}
		host := &linkDesktopListArrayObject{Buffer: buffer, Size: int32(len(list.Items))}
		index, err := linkDesktopListArrayAdd(host, linkDesktopListStateReference(item))
		list.Items = host.Buffer[:host.Size]
		return index, err
	}
	return linkDesktopListArrayAdd(value, linkDesktopListStateReference(item))
}

func linkDesktopListStateNewArrayList(capacity int32) (any, error) {
	if capacity < 0 {
		return nil, linkDesktopStateFailure("ArgumentOutOfRangeException", "ArrayList capacity")
	}
	if capacity != 3 && capacity != 4 {
		return nil, linkDesktopStateObjectPending("List state general ArrayList capacity/allocation")
	}
	return &linkDesktopStateList{Items: make([]any, 0, int(capacity))}, nil
}

func linkDesktopListStateElement(kind string) (*linkDesktopStateObjectType, error) {
	if kind != "String" && kind != "Boolean" {
		return nil, linkDesktopStateObjectPending("List state array element " + kind)
	}
	return resolveLinkDesktopStateObjectType(linkDesktopStateWireType{
		Name: legacy.TextFromString("System." + kind + ", " + linkDesktopStateCoreAssembly),
	})
}

func linkDesktopListStateCastArray(value any, kind string) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, nil
	}
	element, err := linkDesktopListStateElement(kind)
	if err != nil {
		return nil, err
	}
	array, ok := value.(*linkDesktopStateArray)
	if !ok || array.Element != element {
		return nil, linkDesktopStateFailure("InvalidCastException", "List state castclass "+kind+"[]")
	}
	return array, nil
}

func linkDesktopListStateArrayReceiver(value any) (*linkDesktopStateArray, error) {
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "List state array receiver")
	}
	array, ok := value.(*linkDesktopStateArray)
	if !ok || array.Element == nil || array.Length < 0 {
		return nil, linkDesktopStateObjectPending("List state actual array object")
	}
	return array, nil
}

func linkDesktopListStateArrayCell(value any, index int32) (*linkDesktopStateArray, error) {
	array, err := linkDesktopListStateArrayReceiver(value)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= array.Length {
		return nil, linkDesktopStateFailure("IndexOutOfRangeException", "List state array index")
	}
	return array, nil
}

func linkDesktopListStateUnboxInt32(value any) (int32, error) {
	if linkDesktopControlStateNull(value) {
		return 0, linkDesktopStateFailure("NullReferenceException", "List state unbox Int32")
	}
	if number, ok := value.(int32); ok {
		return number, nil
	}
	return 0, linkDesktopStateFailure("InvalidCastException", "List state unbox Int32")
}

func linkDesktopListStateUnboxBool(value any) (bool, error) {
	if linkDesktopControlStateNull(value) {
		return false, linkDesktopStateFailure("NullReferenceException", "List state unbox Boolean")
	}
	return linkDesktopInputStateBoolean(value)
}

func linkDesktopListStatePrimitiveBindings(b *linkDesktopDropDownStateBinding) render.LinkDesktopListStatePrimitiveSteps {
	p := render.LinkDesktopListStatePrimitiveSteps{
		Control: b.Runtime, ControlItems: b.Owner.items,
		ClearSelection: func(control any) error {
			current, err := b.Owner.control(control)
			if err != nil {
				return err
			}
			if current.ClearSelectionSlot == nil {
				return linkDesktopStateObjectPending("actual ListControl.ClearSelection virtual slot")
			}
			return current.ClearSelectionSlot()
		},
		CollectionCount: linkDesktopListCollectionCount, CollectionItem: linkDesktopListCollectionItem,
		SetSelected:    b.mutationSteps().SetItemSelected,
		ArrayListCount: linkDesktopListStateArrayListCount, ArrayListItem: linkDesktopListStateArrayListItem,
		ArrayListAdd: linkDesktopListStateArrayListAdd, UnboxInt32: linkDesktopListStateUnboxInt32,
		StoreCachedIndices: func(control, indices any) error {
			current, err := b.Owner.control(control)
			if err != nil {
				return err
			}
			current.CachedSelectedIndices = linkDesktopListStateReference(indices)
			return nil
		},
		IsTriplet: linkDesktopListStateIsTriplet, IsPair: linkDesktopListStateIsPair,
		CastTriplet: linkDesktopListStateCastTriplet, CastPair: linkDesktopListStateCastPair,
		CastArrayList: linkDesktopListStateCastArrayList, Field: linkDesktopListStateField,
		CastString: func(value any) (any, error) {
			text, err := linkDesktopInputStateString(linkDesktopListStateReference(value))
			return linkDesktopListStateReference(text), err
		},
		UnboxBool: linkDesktopListStateUnboxBool,
		CatchObjectFailure: func(failure error) (bool, error) {
			var framework *linkDesktopPageFrameworkFailure
			if errors.As(failure, &framework) && framework != nil {
				return true, nil
			}
			return false, nil
		},
		DirtyField: linkDesktopListItemFlag,
		GetText: func(item any) (any, error) {
			steps := linkDesktopListItemReadSteps()
			steps.Item = item
			text, err := render.ReadLinkDesktopListItemText(steps)
			return linkDesktopListStateReference(text), err
		},
		GetValue: func(item any) (any, error) {
			steps := linkDesktopListItemReadSteps()
			steps.Item = item
			text, err := render.ReadLinkDesktopListItemValue(steps)
			return linkDesktopListStateReference(text), err
		},
		GetEnabled: func(item any) (bool, error) {
			steps := linkDesktopListItemReadSteps()
			steps.Item = item
			return render.ReadLinkDesktopListItemEnabled(steps)
		},
		BoxBool:  func(value bool) (any, error) { return value, nil },
		BoxInt32: func(value int32) (any, error) { return value, nil },
		NewPair: func(first, second any) (any, error) {
			return &linkDesktopStatePair{First: first, Second: second}, nil
		},
		NewTriplet: func(first, second, third any) (any, error) {
			return &linkDesktopStateTriplet{First: first, Second: second, Third: third}, nil
		},
		CollectionSaveAll: func(collection any) (bool, error) {
			current, err := linkDesktopListCollectionReceiver(collection)
			if err != nil {
				return false, err
			}
			return current.SaveAll, nil
		},
		NewArray: func(kind string, length int32) (any, error) {
			element, err := linkDesktopListStateElement(kind)
			if err != nil {
				return nil, err
			}
			if length < 0 {
				return nil, linkDesktopStateFailure("OverflowException", "List state newarr length")
			}
			return &linkDesktopStateArray{Element: element, Length: length, Values: make(map[int32]any)}, nil
		},
		ArrayStoreRef: func(value any, index int32, cell any) error {
			array, err := linkDesktopListStateArrayCell(value, index)
			if err != nil {
				return err
			}
			element, err := linkDesktopListStateElement("String")
			if err != nil {
				return err
			}
			if array.Element != element {
				return linkDesktopStateObjectPending("List state stelem.ref non-String[]")
			}
			cell = linkDesktopListStateReference(cell)
			if cell != nil {
				if _, ok := cell.(legacy.Text); !ok {
					return linkDesktopStateFailure("ArrayTypeMismatchException", "List state stelem.ref String[]")
				}
			}
			return array.set(index, cell)
		},
		ArrayStoreBool: func(value any, index int32, cell bool) error {
			array, err := linkDesktopListStateArrayCell(value, index)
			if err != nil {
				return err
			}
			element, err := linkDesktopListStateElement("Boolean")
			if err != nil {
				return err
			}
			if array.Element != element {
				return linkDesktopStateObjectPending("List state stelem.i1 non-Boolean[]")
			}
			return array.set(index, cell)
		},
		ArrayItemRef: func(value any, index int32) (any, error) {
			array, err := linkDesktopListStateArrayCell(value, index)
			if err != nil {
				return nil, err
			}
			return linkDesktopListStateReference(array.at(index)), nil
		},
		ArrayItemBool: func(value any, index int32) (bool, error) {
			array, err := linkDesktopListStateArrayCell(value, index)
			if err != nil {
				return false, err
			}
			return linkDesktopListStateUnboxBool(array.at(index))
		},
		ArrayLength: func(value any) (int32, error) {
			array, err := linkDesktopListStateArrayReceiver(value)
			if err != nil {
				return 0, err
			}
			return array.Length, nil
		},
		CastStringArray:     func(value any) (any, error) { return linkDesktopListStateCastArray(value, "String") },
		CastBoolArray:       func(value any) (any, error) { return linkDesktopListStateCastArray(value, "Boolean") },
		NewArrayListDefault: func() (any, error) { return newLinkDesktopListArrayDefault(), nil },
		NewArrayList:        linkDesktopListStateNewArrayList,
		AddItem: func(collection, item any) error {
			steps := linkDesktopListCollectionLifeSteps()
			steps.Collection = collection
			return render.AddLinkDesktopListItemCollectionItem(steps, item)
		},
		StoreCollectionList: func(collection, list any) error {
			return linkDesktopListCollectionLifeSteps().StoreList(collection, list)
		},
		StoreCollectionSaveAll: func(collection any, saveAll bool) error {
			return linkDesktopListCollectionLifeSteps().StoreFlag(collection, "saveAll", saveAll)
		},
	}
	p = render.LinkDesktopListItemLifecyclePrimitiveBindings(p, linkDesktopListItemLifeSteps())
	return render.LinkDesktopListStatePrimitiveItemBodyBindings(p)
}

func (b *linkDesktopDropDownStateBinding) listControlStateSteps() render.LinkDesktopListControlStateSteps {
	primitive := linkDesktopListStatePrimitiveBindings(b)
	post := b.postDataSteps()
	finder := linkDesktopListFinderSteps()
	p := render.LinkDesktopListControlStateSteps{
		Control: b.Runtime,
		BaseLoad: func(control, state any) error {
			current, err := b.Owner.control(control)
			if err != nil {
				return err
			}
			if current.Web == nil || current.Web.Runtime != current.Runtime {
				return linkDesktopStateObjectPending("ListControl actual WebControl.LoadViewState binding")
			}
			return current.Web.load(state)
		},
		BaseSave: func(control any) (any, error) {
			current, err := b.Owner.control(control)
			if err != nil {
				return nil, err
			}
			if current.Web == nil || current.Web.Runtime != current.Runtime {
				return nil, linkDesktopStateObjectPending("ListControl actual WebControl.SaveViewState binding")
			}
			return current.Web.save()
		},
		CastTriplet: primitive.CastTriplet, TripletField: primitive.Field, NewTriplet: primitive.NewTriplet,
		Items: b.Owner.items, Count: linkDesktopListCollectionCount, Item: linkDesktopListCollectionItem,
		ItemSelected: func(item any) (bool, error) {
			steps := linkDesktopListItemReadSteps()
			steps.Item = item
			return render.ReadLinkDesktopListItemSelected(steps)
		},
		IsArrayList: linkDesktopListStateIsArrayList,
		StoreStateLoaded: func(control any, loaded bool) error {
			current, err := b.Owner.control(control)
			if err != nil {
				return err
			}
			current.StateLoaded = loaded
			return nil
		},
		SelectedIndices: func(control any) (any, error) {
			current, err := b.Owner.control(control)
			if err != nil {
				return nil, err
			}
			if current.StateSelectedIndicesSlot == nil {
				return nil, linkDesktopStateObjectPending("ListControl actual SelectedIndicesInternal virtual slot")
			}
			return current.StateSelectedIndicesSlot()
		},
		NewArrayList: primitive.NewArrayList, StoreCachedIndices: primitive.StoreCachedIndices,
		CachedIndices: func(control any) (any, error) {
			current, err := b.Owner.control(control)
			if err != nil {
				return nil, err
			}
			return linkDesktopListStateReference(current.CachedSelectedIndices), nil
		},
		BoxInt32: primitive.BoxInt32, ArrayListAdd: primitive.ArrayListAdd,
		Events: post.Events, EventSelectedKey: post.EventSelectedIndex, EventTextKey: post.EventText, EventItem: post.EventItem,
		IsEnabled: func(control any) (bool, error) {
			current, err := b.Owner.control(control)
			if err != nil {
				return false, err
			}
			if current.Web == nil || current.Web.Runtime != current.Runtime {
				return false, linkDesktopStateObjectPending("ListControl actual WebControl.IsEnabled")
			}
			return current.Web.isEnabled()
		},
		Visible: func(control any) (bool, error) {
			current, err := b.Owner.control(control)
			if err != nil {
				return false, err
			}
			if current.SaveIndicesVisibleSlot != nil {
				return current.SaveIndicesVisibleSlot()
			}
			return current.Runtime.visibleValue()
		},
		AutoPostBack: post.AutoPostBack, Page: post.Page,
		ClientJavaScript: func(value any) (bool, error) {
			page, err := linkDesktopInputDispatchPage(b.Owner.Dispatch, value)
			if err != nil {
				return false, err
			}
			if b.SaveIndicesClientJavaScriptSlot == nil {
				return false, linkDesktopStateObjectPending("ListControl same Page.ClientSupportsJavaScript")
			}
			return b.SaveIndicesClientJavaScriptSlot(page)
		},
		GetEnumerator: func(collection any) (any, error) {
			steps := linkDesktopListCollectionReadSteps()
			steps.Collection = collection
			return render.ReadLinkDesktopListItemCollectionEnumerator(steps)
		},
		MoveNext: finder.MoveNext, Current: finder.Current, CastListItem: linkDesktopListItemCast,
		ItemEnabled: primitive.GetEnabled, IsDisposable: finder.AsDisposable, Dispose: finder.Dispose,
		RuntimeType: func(control any) (any, error) {
			current, err := b.Owner.control(control)
			if err != nil {
				return nil, err
			}
			if current.StateRuntimeTypeSlot == nil {
				return nil, linkDesktopStateObjectPending("ListControl exact Object.GetType identity")
			}
			return current.StateRuntimeTypeSlot()
		},
		FrameworkType: func(name string) (any, error) {
			if b.StateFrameworkTypeSlot == nil {
				return nil, linkDesktopStateObjectPending("ListControl exact framework Type " + name)
			}
			return b.StateFrameworkTypeSlot(name)
		},
		ReferenceEqual: func(left, right any) (bool, error) {
			if b.StateTypeReferenceEqualSlot == nil {
				return false, linkDesktopStateObjectPending("ListControl exact Type reference comparison")
			}
			return b.StateTypeReferenceEqualSlot(left, right)
		},
	}
	p = render.LinkDesktopListControlStatePrimitiveBindings(p, primitive)
	return render.LinkDesktopListControlSaveIndicesBodyBinding(p)
}

func (b *linkDesktopDropDownStateBinding) selectedIndicesBase() (any, error) {
	return render.ReadLinkDesktopListControlSelectedIndices(b.listControlStateSteps())
}

func (b *linkDesktopDropDownStateBinding) loadListState(state any) error {
	return render.LoadLinkDesktopListControlViewState(b.listControlStateSteps(), linkDesktopListStateReference(state))
}

func (b *linkDesktopDropDownStateBinding) saveListState() (any, error) {
	return render.SaveLinkDesktopListControlViewState(b.listControlStateSteps())
}
