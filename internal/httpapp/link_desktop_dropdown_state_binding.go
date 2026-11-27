package httpapp

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

var linkDesktopListSelectedEventKey = &linkDesktopInputEventKey{marker: 4}
var linkDesktopListTextEventKey = &linkDesktopInputEventKey{marker: 5}
var linkDesktopDropDownEventSupportType = &linkDesktopEventSupportType{
	GetCustomAttributes: func(bool) ([]any, error) {
		return []any{&linkDesktopEventSupportAttribute{}}, nil
	},
}

type linkDesktopDropDownStateOwner struct {
	Dispatch     *linkDesktopPageDispatchOwner
	Validators   *linkDesktopPageValidatorOwner
	SupportCache *linkDesktopEventSupportCache
	Controls     map[*linkDesktopControlRuntime]*linkDesktopDropDownStateBinding
	Events       map[*linkDesktopControlRuntime]*linkDesktopButtonEventList
	IsPostBack   func(*linkDesktopPageDispatch) (bool, error)
	IsCallback   func(*linkDesktopPageDispatch) (bool, error)
}

type linkDesktopDropDownStateBinding struct {
	Owner                           *linkDesktopDropDownStateOwner
	Runtime                         *linkDesktopControlRuntime
	ItemsField                      any
	CachedSelectedIndex             int32
	CachedSelectedValue             legacy.Text
	CachedSelectedIndices           any
	Web                             *linkDesktopWebControlStateBinding
	StateSelectedIndicesSlot        func() (any, error)
	SaveIndicesVisibleSlot          func() (bool, error)
	SaveIndicesClientJavaScriptSlot func(*linkDesktopPageDispatch) (bool, error)
	StateRuntimeTypeSlot            func() (any, error)
	StateFrameworkTypeSlot          func(string) (any, error)
	StateTypeReferenceEqualSlot     func(any, any) (bool, error)
	StateLoaded                     bool
	RuntimeType                     func() (*linkDesktopEventSupportType, error)
	ItemsSlot                       func() (any, error)
	SelectedIndexSlot               func() (int32, error)
	SelectedIndexSetSlot            func(int32) error
	ClearSelectionSlot              func() error
	EnsureDataBoundSlot             func() error
	DataBindSlot                    func() error
	LoadSlot                        func(legacy.Text, any) (bool, error)
	ChangedSlot                     func() error
	SelectedChangedSlot             func(any) error
	TextChangedSlot                 func(any) error
	SelectionFailure                func(property string) (exception error, failure error)
	Data                            linkDesktopDropDownDataFields
}

func newLinkDesktopDropDownStateOwner(dispatch *linkDesktopPageDispatchOwner, validators *linkDesktopPageValidatorOwner) (*linkDesktopDropDownStateOwner, error) {
	if dispatch == nil || dispatch.Runtime == nil || dispatch.Controls == nil || validators == nil || validators.Dispatch != dispatch || validators.Pages == nil {
		return nil, linkDesktopStateObjectPending("DropDownList actual dispatch/validator owners")
	}
	return &linkDesktopDropDownStateOwner{
		Dispatch: dispatch, Validators: validators, SupportCache: linkDesktopApplicationEventSupportCache,
		Controls: make(map[*linkDesktopControlRuntime]*linkDesktopDropDownStateBinding), Events: make(map[*linkDesktopControlRuntime]*linkDesktopButtonEventList),
	}, nil
}

func (o *linkDesktopDropDownStateOwner) control(value any) (*linkDesktopDropDownStateBinding, error) {
	r, ok := value.(*linkDesktopControlRuntime)
	if !ok || r == nil || o == nil || o.Dispatch == nil || r.Owner != o.Dispatch.Runtime || o.Controls[r] == nil {
		return nil, linkDesktopStateObjectPending("DropDownList same actual Control binding")
	}
	return o.Controls[r], nil
}

func (o *linkDesktopDropDownStateOwner) viewState(value any) (any, error) {
	b, err := o.control(value)
	if err != nil {
		return nil, err
	}
	return b.Runtime.Life.Loading.Node.Control.viewState()
}

func (o *linkDesktopDropDownStateOwner) items(value any) (any, error) {
	b, err := o.control(value)
	if err != nil {
		return nil, err
	}
	if b.ItemsSlot == nil {
		return nil, linkDesktopStateObjectPending("actual ListControl.Items virtual slot")
	}
	return b.ItemsSlot()
}

func (b *linkDesktopDropDownStateBinding) itemsBase() (any, error) {
	return render.ReadLinkDesktopListControlItems(render.LinkDesktopListControlItemsReadonlySteps{
		Control: b.Runtime,
		ItemsField: func(value any) (any, error) {
			current, err := b.Owner.control(value)
			if err != nil {
				return nil, err
			}
			return current.ItemsField, nil
		},
		NewCollection: func() (any, error) {
			return render.NewLinkDesktopListItemCollection(linkDesktopListCollectionLifeSteps())
		},
		StoreItemsField: func(value, collection any) error {
			current, err := b.Owner.control(value)
			if err != nil {
				return err
			}
			if _, err := linkDesktopListCollectionReceiver(collection); err != nil {
				return err
			}
			current.ItemsField = collection
			return nil
		},
		IsTrackingViewState: func(value any) (bool, error) {
			current, err := b.Owner.control(value)
			if err != nil {
				return false, err
			}
			return current.Runtime.Life.Loading.Node.Control.Flags&2 != 0, nil
		},
		TrackViewState: func(collection any) error {
			p := linkDesktopListCollectionLifeSteps()
			p.Collection = collection
			return render.TrackLinkDesktopListItemCollectionViewState(p)
		},
	})
}

func (b *linkDesktopDropDownStateBinding) mutationSteps() render.LinkDesktopListSelectionMutationSteps {
	return render.LinkDesktopListSelectionMutationSelectedBinding(render.LinkDesktopListSelectionMutationSteps{
		Control: b.Runtime, Items: b.Owner.items, Count: linkDesktopListCollectionCount, Item: linkDesktopListCollectionItem,
		StoreSelected: func(item any, selected bool) error { return linkDesktopListItemStoreFlag(item, "selected", selected) },
	})
}

func (b *linkDesktopDropDownStateBinding) selectionSteps() render.LinkDesktopDropDownListSelectionSteps {
	return render.LinkDesktopDropDownListSelectionSteps{
		Control: b.Runtime, Items: b.Owner.items, Count: linkDesktopListCollectionCount, Item: linkDesktopListCollectionItem,
		ItemSelected:    func(item any) (bool, error) { return linkDesktopListItemFlag(item, "selected") },
		SetItemSelected: b.mutationSteps().SetItemSelected,
	}
}

func (b *linkDesktopDropDownStateBinding) itemsCount() (int32, error) {
	items, err := b.Owner.items(b.Runtime)
	if err != nil {
		return 0, err
	}
	return linkDesktopListCollectionCount(items)
}

func (b *linkDesktopDropDownStateBinding) selectionError(property string) error {
	if b.SelectionFailure == nil {
		return linkDesktopStateObjectPending("SR.GetString/ArgumentOutOfRangeException " + property)
	}
	exception, err := b.SelectionFailure(property)
	if err != nil {
		return err
	}
	if exception == nil {
		return linkDesktopStateObjectPending("selection exception constructor returned null")
	}
	return exception
}

// New passive token06003B1B: out-of-range before state load is cached, not
// clamped. Negative <-1 is normalized only when the live Items count is zero.
func (b *linkDesktopDropDownStateBinding) setSelectedIndex(index int32) error {
	if index < -1 {
		count, err := b.itemsCount()
		if err != nil {
			return err
		}
		if count == 0 {
			index = -1
		} else {
			return b.selectionError("SelectedIndex")
		}
	}
	count, err := b.itemsCount()
	if err != nil {
		return err
	}
	within := false
	if count != 0 {
		count, err = b.itemsCount()
		if err != nil {
			return err
		}
		within = index < count
	}
	if within || index == -1 {
		if b.ClearSelectionSlot == nil {
			return linkDesktopStateObjectPending("actual ListControl.ClearSelection virtual slot")
		}
		if err := b.ClearSelectionSlot(); err != nil {
			return err
		}
		if index >= 0 {
			items, err := b.Owner.items(b.Runtime)
			if err != nil {
				return err
			}
			item, err := linkDesktopListCollectionItem(items, index)
			if err != nil {
				return err
			}
			if err := b.mutationSteps().SetItemSelected(item, true); err != nil {
				return err
			}
		}
	} else if b.StateLoaded {
		return b.selectionError("SelectedIndex")
	}
	b.CachedSelectedIndex = index
	return nil
}

func (b *linkDesktopDropDownStateBinding) selectedValue() (legacy.Text, error) {
	if b.SelectedIndexSlot == nil {
		return nil, linkDesktopStateObjectPending("actual DropDownList.SelectedIndex virtual slot")
	}
	index, err := b.SelectedIndexSlot()
	if err != nil {
		return nil, err
	}
	if index < 0 {
		return legacy.Text{}, nil
	}
	items, err := b.Owner.items(b.Runtime)
	if err != nil {
		return nil, err
	}
	item, err := linkDesktopListCollectionItem(items, index)
	if err != nil {
		return nil, err
	}
	p := linkDesktopListItemReadSteps()
	p.Item = item
	return render.ReadLinkDesktopListItemValue(p)
}

func (b *linkDesktopDropDownStateBinding) setSelectedValue(value legacy.Text) error {
	count, err := b.itemsCount()
	if err != nil {
		return err
	}
	if count != 0 {
		clearSelection := value == nil
		if value != nil {
			design, err := b.Runtime.designMode()
			if err != nil {
				return err
			}
			clearSelection = design && len(value) == 0
		}
		if clearSelection {
			if b.ClearSelectionSlot == nil {
				return linkDesktopStateObjectPending("actual ListControl.ClearSelection virtual slot")
			}
			// This return deliberately leaves cachedSelectedValue unchanged.
			return b.ClearSelectionSlot()
		}
		items, err := b.Owner.items(b.Runtime)
		if err != nil {
			return err
		}
		finder := linkDesktopListFinderSteps()
		finder.Collection = items
		item, err := render.FindLinkDesktopListItemByValue(finder, value)
		if err != nil {
			return err
		}
		page, err := b.Runtime.Life.page()
		if err != nil {
			return err
		}
		loadedPostBack := false
		if page != nil {
			page, err = b.Runtime.Life.page()
			if err != nil {
				return err
			}
			actual, err := linkDesktopInputDispatchPage(b.Owner.Dispatch, page)
			if err != nil {
				return err
			}
			if b.Owner.IsPostBack == nil {
				return linkDesktopStateObjectPending("same Page.IsPostBack actual transport state")
			}
			postBack, err := b.Owner.IsPostBack(actual)
			if err != nil {
				return err
			}
			loadedPostBack = postBack && b.StateLoaded
		}
		if loadedPostBack && item == nil {
			return b.selectionError("SelectedValue")
		}
		if item != nil {
			if b.ClearSelectionSlot == nil {
				return linkDesktopStateObjectPending("actual ListControl.ClearSelection virtual slot")
			}
			if err := b.ClearSelectionSlot(); err != nil {
				return err
			}
			if err := b.mutationSteps().SetItemSelected(item, true); err != nil {
				return err
			}
		}
	}
	b.CachedSelectedValue = slices.Clone(value)
	return nil
}

func (b *linkDesktopDropDownStateBinding) properties() render.LinkDesktopPostBackPropertyReadonlySteps {
	return render.LinkDesktopPostBackPropertyReadonlySteps{
		Control: b.Runtime, BaseType: "ListControl", ViewState: b.Owner.viewState,
		StateItem: linkDesktopInputStateItem, UnboxBoolean: linkDesktopInputStateBoolean, CastString: linkDesktopInputStateString,
	}
}

func (o *linkDesktopDropDownStateOwner) eventList(control *linkDesktopControlRuntime) *linkDesktopButtonEventList {
	control.Life.Loading.Occasional = true
	if control.Rare == nil {
		control.Rare = &linkDesktopControlRuntimeRare{}
	}
	if o.Events[control] == nil {
		o.Events[control] = &linkDesktopButtonEventList{Handlers: make(map[*linkDesktopInputEventKey]any)}
	}
	return o.Events[control]
}

func (b *linkDesktopDropDownStateBinding) postDataSteps() render.LinkDesktopDropDownPostDataSteps {
	o := b.Owner
	p := render.LinkDesktopDropDownPostDataSteps{
		Control: b.Runtime,
		GetValues: func(value any, key legacy.Text) (any, error) {
			if linkDesktopControlStateNull(value) {
				return nil, linkDesktopStateFailure("NullReferenceException", "NameValueCollection.GetValues")
			}
			collection, ok := value.(*linkDesktopPageValueCollection)
			if !ok || collection.GetValues == nil {
				return nil, linkDesktopStateObjectPending("DropDownList complete postdata collection")
			}
			values, err := collection.GetValues(key)
			if err != nil || values == nil {
				return nil, err
			}
			return values, nil
		},
		StringArrayItem: func(value any, index int32) (legacy.Text, error) {
			values, ok := value.([]legacy.Text)
			if !ok {
				return nil, linkDesktopStateObjectPending("actual String[] postdata")
			}
			if values == nil {
				return nil, linkDesktopStateFailure("NullReferenceException", "String[] receiver")
			}
			if index < 0 || int64(index) >= int64(len(values)) {
				return nil, linkDesktopStateFailure("IndexOutOfRangeException", "String[] index")
			}
			return slices.Clone(values[index]), nil
		},
		EnsureDataBound: func(value any) error {
			current, err := o.control(value)
			if err != nil {
				return err
			}
			if current.EnsureDataBoundSlot == nil {
				return linkDesktopStateObjectPending("actual EnsureDataBound virtual slot")
			}
			return current.EnsureDataBoundSlot()
		},
		ValidateEvent: func(value any, key, argument legacy.Text) error {
			current, err := o.control(value)
			if err != nil {
				return err
			}
			return linkDesktopControlValidateInputEvent(o.Dispatch, current.Runtime, o.SupportCache, current.RuntimeType, key, argument)
		},
		Items: o.items, Count: linkDesktopListCollectionCount, Item: linkDesktopListCollectionItem,
		SelectedIndex: func(value any) (int32, error) {
			current, err := o.control(value)
			if err != nil {
				return 0, err
			}
			if current.SelectedIndexSlot == nil {
				return 0, linkDesktopStateObjectPending("actual SelectedIndex virtual slot")
			}
			return current.SelectedIndexSlot()
		},
		ClearSelection: func(value any) error {
			current, err := o.control(value)
			if err != nil {
				return err
			}
			if current.ClearSelectionSlot == nil {
				return linkDesktopStateObjectPending("actual ClearSelection virtual slot")
			}
			return current.ClearSelectionSlot()
		},
		SetItemSelected: b.mutationSteps().SetItemSelected,
		AutoPostBack: func(value any) (bool, error) {
			current, err := o.control(value)
			if err != nil {
				return false, err
			}
			return render.ReadLinkDesktopPostBackPropertyBoolean(current.properties(), "AutoPostBack")
		},
		CausesValidation: func(value any) (bool, error) {
			current, err := o.control(value)
			if err != nil {
				return false, err
			}
			return render.ReadLinkDesktopPostBackPropertyBoolean(current.properties(), "CausesValidation")
		},
		ValidationGroup: func(value any) (legacy.Text, error) {
			current, err := o.control(value)
			if err != nil {
				return nil, err
			}
			return render.ReadLinkDesktopPostBackValidationGroup(current.properties())
		},
		Page: func(value any) (any, error) {
			current, err := o.control(value)
			if err != nil {
				return nil, err
			}
			return current.Runtime.Life.page()
		},
		IsEventControlRegistered: func(value any) (bool, error) {
			page, err := linkDesktopInputDispatchPage(o.Dispatch, value)
			if err != nil {
				return false, err
			}
			return page.isPostBackEventControlRegistered(), nil
		},
		SetAutoPostBackControl: func(value, control any) error {
			page, err := linkDesktopInputDispatchPage(o.Dispatch, value)
			if err != nil {
				return err
			}
			current, err := o.control(control)
			if err != nil {
				return err
			}
			page.AutoPostBack = current.Runtime
			return nil
		},
		ValidatePage: func(value any, group legacy.Text) error {
			page, err := linkDesktopInputDispatchPage(o.Dispatch, value)
			if err != nil {
				return err
			}
			state := o.Validators.Pages[page]
			if state == nil {
				return linkDesktopStateObjectPending("same Page actual validator state")
			}
			return state.validateGroup(group)
		},
		EventArgsEmpty: func() (any, error) { return linkDesktopInputEventArgsEmpty, nil },
		OnSelectedIndexChanged: func(value, args any) error {
			current, err := o.control(value)
			if err != nil {
				return err
			}
			if current.SelectedChangedSlot != nil {
				return current.SelectedChangedSlot(args)
			}
			return render.OnLinkDesktopListSelectedIndexChanged(current.postDataSteps(), args)
		},
		OnTextChanged: func(value, args any) error {
			current, err := o.control(value)
			if err != nil {
				return err
			}
			if current.TextChangedSlot != nil {
				return current.TextChangedSlot(args)
			}
			return render.OnLinkDesktopListTextChanged(current.postDataSteps(), args)
		},
		Events: func(value any) (any, error) {
			current, err := o.control(value)
			if err != nil {
				return nil, err
			}
			return o.eventList(current.Runtime), nil
		},
		EventSelectedIndex: func() (any, error) { return linkDesktopListSelectedEventKey, nil },
		EventText:          func() (any, error) { return linkDesktopListTextEventKey, nil },
		EventItem: func(value, rawKey any) (any, error) {
			events, ok := value.(*linkDesktopButtonEventList)
			key, keyOK := rawKey.(*linkDesktopInputEventKey)
			if !ok || events == nil || !keyOK || key == nil {
				return nil, linkDesktopStateObjectPending("ListControl actual EventHandlerList/key")
			}
			return events.Handlers[key], nil
		},
		CastEventHandler: func(value any) (any, error) {
			if linkDesktopControlStateNull(value) {
				return nil, nil
			}
			if _, ok := value.([]linkDesktopInputEventHandler); !ok {
				return nil, linkDesktopStateFailure("InvalidCastException", "ListControl castclass EventHandler")
			}
			return value, nil
		},
		InvokeEventHandler: func(value, sender, args any) error {
			handlers, ok := value.([]linkDesktopInputEventHandler)
			current, err := o.control(sender)
			if err != nil {
				return err
			}
			if !ok {
				return linkDesktopStateObjectPending("ListControl actual EventHandler invocation")
			}
			for _, handler := range slices.Clone(handlers) {
				if handler == nil {
					return linkDesktopStateObjectPending("ListControl actual nonnull multicast entry")
				}
				if err := handler(current.Runtime, args); err != nil {
					return err
				}
			}
			return nil
		},
	}
	p = render.LinkDesktopDropDownPostDataFinderBindings(p, linkDesktopListFinderSteps())
	return render.LinkDesktopDropDownPostDataSelectionBinding(p)
}

// Exact DropDownList body selection; the actual type/attribute provider is
// required, not fabricated from the control ID or a Boolean support flag.
func (o *linkDesktopDropDownStateOwner) bindDropDownList(control *linkDesktopControlRuntime, runtimeType func() (*linkDesktopEventSupportType, error)) (*linkDesktopDropDownStateBinding, error) {
	if o == nil || o.Dispatch == nil || o.Controls == nil || o.Events == nil || control == nil || control.Owner != o.Dispatch.Runtime || control.Life == nil || control.Life.Loading == nil || o.Dispatch.Runtime.Nodes[control.Life.Loading] != control || control.Life.Loading.Node == nil || control.Life.Loading.Node.Control == nil || runtimeType == nil || o.Controls[control] != nil || o.Dispatch.Controls[control] != nil {
		return nil, linkDesktopStateObjectPending("DropDownList original type/same Control binding")
	}
	b := &linkDesktopDropDownStateBinding{Owner: o, Runtime: control, RuntimeType: runtimeType, CachedSelectedIndex: -1}
	o.Controls[control] = b
	b.ItemsSlot = b.itemsBase
	b.SelectedIndexSlot = func() (int32, error) { return render.ReadLinkDesktopDropDownListSelectedIndex(b.selectionSteps()) }
	b.SelectedIndexSetSlot = b.setSelectedIndex
	b.ClearSelectionSlot = func() error { return render.ClearLinkDesktopListSelection(b.mutationSteps()) }
	b.StateSelectedIndicesSlot = b.selectedIndicesBase
	b.Web = &linkDesktopWebControlStateBinding{Runtime: control}
	b.EnsureDataBoundSlot = b.ensureDataBound
	b.DataBindSlot = b.dataBind
	b.LoadSlot = func(key legacy.Text, collection any) (bool, error) {
		return render.LoadLinkDesktopDropDownPostData(b.postDataSteps(), key, collection)
	}
	b.ChangedSlot = func() error { return render.RaiseLinkDesktopDropDownPostDataChangedEvent(b.postDataSteps()) }
	if err := o.Dispatch.bindControl(control, &linkDesktopDispatchHandlers{Data: &linkDesktopDispatchDataHandler{
		Load: func(key legacy.Text, collection *linkDesktopPageValueCollection) (bool, error) {
			return render.LoadLinkDesktopDropDownPostDataInterface(func(_ any, key legacy.Text, values any) (bool, error) {
				if b.LoadSlot == nil {
					return false, linkDesktopStateObjectPending("actual DropDownList.LoadPostData virtual slot")
				}
				return b.LoadSlot(key, values)
			}, control, key, collection)
		},
		Changed: func() error {
			return render.RaiseLinkDesktopDropDownPostDataChangedEventInterface(func(any) error {
				if b.ChangedSlot == nil {
					return linkDesktopStateObjectPending("actual DropDownList.changed virtual slot")
				}
				return b.ChangedSlot()
			}, control)
		},
	}}); err != nil {
		delete(o.Controls, control)
		return nil, err
	}
	return b, nil
}

// Passive type metadata proves the exact DropDownList attribute and ListControl
// singleton event keys. This helper does not select an unknown derived type.
func (o *linkDesktopDropDownStateOwner) bindOriginalDropDownList(control *linkDesktopControlRuntime) (*linkDesktopDropDownStateBinding, error) {
	return o.bindDropDownList(control, func() (*linkDesktopEventSupportType, error) { return linkDesktopDropDownEventSupportType, nil })
}

// Preserve the caller's Title/URL/Editor/Text slots. Only the actual dropdown
// methods are attached; DataBind still requires the genuine source-view chain.
func (b *linkDesktopDropDownStateBinding) pageControls(p auth.LinkDesktopAddUserPageControls) auth.LinkDesktopAddUserPageControls {
	p.Dropdown = func() (any, error) {
		if _, err := b.Owner.control(b.Runtime); err != nil {
			return nil, err
		}
		return b.Runtime, nil
	}
	p.Items, p.ItemCount = b.Owner.items, linkDesktopListCollectionCount
	p.NewListItem, p.InsertItem = linkDesktopNewListItem, linkDesktopListCollectionInsert
	p.FindByValue = func(items any, value legacy.Text) (any, error) {
		steps := linkDesktopListFinderSteps()
		steps.Collection = items
		return render.FindLinkDesktopListItemByValue(steps, value)
	}
	p.SetSelected = b.mutationSteps().SetItemSelected
	p.SetSelectedIndex = func(value any, index int32) error {
		current, err := b.Owner.control(value)
		if err != nil {
			return err
		}
		return current.setSelectedIndex(index)
	}
	p.SetSelectedValue = func(value any, selected legacy.Text) error {
		current, err := b.Owner.control(value)
		if err != nil {
			return err
		}
		return current.setSelectedValue(selected)
	}
	p.SetDataSource = func(value, source any) error {
		current, err := b.Owner.control(value)
		if err != nil {
			return err
		}
		return current.setDataSource(source)
	}
	p.SetDataTextField = func(value any, field legacy.Text) error {
		current, err := b.Owner.control(value)
		if err != nil {
			return err
		}
		return current.setDataField("DataTextField", field)
	}
	p.SetDataValueField = func(value any, field legacy.Text) error {
		current, err := b.Owner.control(value)
		if err != nil {
			return err
		}
		return current.setDataField("DataValueField", field)
	}
	p.DataBind = func(value any) error {
		current, err := b.Owner.control(value)
		if err != nil {
			return err
		}
		if current.DataBindSlot == nil {
			return linkDesktopStateObjectPending("actual Control.DataBind virtual slot")
		}
		return current.DataBindSlot()
	}
	return p
}
