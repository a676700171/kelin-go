package httpapp

import (
	"kelin-go/internal/legacy"
)

// These are the original same-control fields, not a parallel source slice.
// Source views/IListSource/Select/adapter callbacks are still unresolved hosts;
// no method below silently substitutes an empty view or successful no-op.
type linkDesktopDropDownDataFields struct {
	Source                    any
	RequiresBinding           bool
	RequiresBindToNull        bool
	PreRendered               bool
	Initialized               bool
	ThrowOnDataPropertyChange bool
	CurrentViewValid          bool
	CurrentSourceValid        bool
	CurrentSource             any
	CurrentView               *linkDesktopReadOnlyTypeView
	CurrentViewFromSourceID   bool
	IgnoreSourceViewChanged   bool
	Arguments                 *linkDesktopTypeSelectArguments
	TypeSource                *linkDesktopTypeDataSourceOwner
	GetDataSlot               func() (*linkDesktopReadOnlyTypeView, error)
	GetDataSourceSlot         func() (any, error)
	DataSourceIDSlot          func() (legacy.Text, error)
	DataMemberSlot            func() (legacy.Text, error)
	SourceSlot                func() (any, error)
	DataFieldSlot             func(string) (legacy.Text, error)
	AppendItemsSlot           func() (bool, error)
	CreateArgumentsSlot       func() (*linkDesktopTypeSelectArguments, error)
	OnDataBindingSlot         func(any) error
	BaseOnDataBindingSlot     func(any) error
	OnDataBoundSlot           func(any) error
	PerformBindingSlot        func(any) error
	BindingSelectionFailure   func(string) (exception error, failure error)
	ValidateSourceSlot        func(any) error
	PerformSelectSlot         func() error
	GetDesignModeState        func() (any, error)
	DesignStateItem           func(any, legacy.Text) (any, error)
	InvalidDataPropertyChange func() (exception error, failure error)
}

func (b *linkDesktopDropDownStateBinding) stateString(property string) (legacy.Text, error) {
	state, err := b.Owner.viewState(b.Runtime)
	if err != nil {
		return nil, err
	}
	value, err := linkDesktopInputStateItem(state, legacy.TextFromString(property))
	if err != nil {
		return nil, err
	}
	if value == nil {
		return legacy.Text{}, nil
	}
	return linkDesktopInputStateString(value)
}

func (b *linkDesktopDropDownStateBinding) setRequiresDataBinding(value bool) error {
	if value && b.Data.PreRendered {
		id, err := b.dataSourceID()
		if err != nil {
			return err
		}
		if id == nil {
			return linkDesktopStateFailure("NullReferenceException", "DataSourceID.Length")
		}
		if len(id) > 0 {
			page, err := b.Runtime.Life.page()
			if err != nil {
				return err
			}
			if page != nil {
				page, err = b.Runtime.Life.page()
				if err != nil {
					return err
				}
				actual, err := linkDesktopInputDispatchPage(b.Owner.Dispatch, page)
				if err != nil {
					return err
				}
				if b.Owner.IsCallback == nil {
					return linkDesktopStateObjectPending("same Page.IsCallback actual request state")
				}
				callback, err := b.Owner.IsCallback(actual)
				if err != nil {
					return err
				}
				if !callback {
					b.Data.RequiresBinding = true
					if b.EnsureDataBoundSlot == nil {
						return linkDesktopStateObjectPending("actual EnsureDataBound virtual slot")
					}
					return b.EnsureDataBoundSlot()
				}
			}
		}
	}
	b.Data.RequiresBinding = value
	return nil
}

// token06003986 finally is unconditional, including a getter/DataBind failure.
// RequiresBindToNull is cleared only after the real DataBind returns normally.
func (b *linkDesktopDropDownStateBinding) ensureDataBound() error {
	defer func() { b.Data.ThrowOnDataPropertyChange = false }()
	b.Data.ThrowOnDataPropertyChange = true
	if !b.Data.RequiresBinding {
		return nil
	}
	id, err := b.dataSourceID()
	if err != nil {
		return err
	}
	if id == nil {
		return linkDesktopStateFailure("NullReferenceException", "DataSourceID.Length")
	}
	if len(id) <= 0 && !b.Data.RequiresBindToNull {
		return nil
	}
	if b.DataBindSlot == nil {
		return linkDesktopStateObjectPending("actual Control.DataBind virtual slot")
	}
	if err := b.DataBindSlot(); err != nil {
		return err
	}
	b.Data.RequiresBindToNull = false
	return nil
}

func (b *linkDesktopDropDownStateBinding) dataPropertyChanged() error {
	// DataBoundControl override invalidates both caches BEFORE entering base.
	b.Data.CurrentViewValid = false
	b.Data.CurrentSourceValid = false
	if b.Data.ThrowOnDataPropertyChange {
		if b.Data.InvalidDataPropertyChange == nil {
			return linkDesktopStateObjectPending("original data-property SR.GetString/HttpException")
		}
		exception, err := b.Data.InvalidDataPropertyChange()
		if err != nil {
			return err
		}
		if exception == nil {
			return linkDesktopStateObjectPending("data-property exception constructor returned null")
		}
		return exception
	}
	if b.Data.Initialized {
		return b.setRequiresDataBinding(true)
	}
	return nil
}

func (b *linkDesktopDropDownStateBinding) setDataSource(source any) error {
	if !linkDesktopControlStateNull(source) {
		if b.Data.ValidateSourceSlot == nil {
			return linkDesktopStateObjectPending("actual DataBoundControl.ValidateDataSource IListSource/IEnumerable/IDataSource")
		}
		if err := b.Data.ValidateSourceSlot(source); err != nil {
			return err
		}
	} else {
		source = nil
	}
	b.Data.Source = source
	return b.dataPropertyChanged()
}

func (b *linkDesktopDropDownStateBinding) setDataField(property string, field legacy.Text) error {
	if property != "DataTextField" && property != "DataValueField" {
		return linkDesktopStateObjectPending("unobserved data-field setter " + property)
	}
	state, err := b.Owner.viewState(b.Runtime)
	if err != nil {
		return err
	}
	bag, ok := state.(*linkDesktopStateBag)
	if !ok || bag == nil {
		return linkDesktopStateObjectPending("data-field actual Control.StateBag")
	}
	if _, err := bag.add(legacy.TextFromString(property), linkDesktopListStringObject(field)); err != nil {
		return err
	}
	if b.Data.Initialized {
		return b.setRequiresDataBinding(true)
	}
	return nil
}

// token06003985 selects BaseDataBoundControl.DataBind only. Its inherited
// PerformSelect must still execute the real ListControl/source-view flow.
func (b *linkDesktopDropDownStateBinding) dataBind() error {
	design, err := b.Runtime.designMode()
	if err != nil {
		return err
	}
	if design {
		if b.Data.GetDesignModeState == nil {
			return linkDesktopStateObjectPending("actual Control.GetDesignModeState virtual slot")
		}
		state, err := b.Data.GetDesignModeState()
		if err != nil {
			return err
		}
		enabled := false
		if !linkDesktopControlStateNull(state) {
			if b.Data.DesignStateItem == nil {
				return linkDesktopStateObjectPending("actual design IDictionary.Item")
			}
			value, err := b.Data.DesignStateItem(state, legacy.TextFromString("EnableDesignTimeDataBinding"))
			if err != nil {
				return err
			}
			// This branch is reference truthiness, not Boolean unboxing.
			enabled = !linkDesktopControlStateNull(value)
		}
		if !enabled {
			site, err := b.Runtime.site()
			if err != nil {
				return err
			}
			if site == nil {
				return nil
			}
		}
	}
	if b.Data.PerformSelectSlot == nil {
		return linkDesktopStateObjectPending("actual DataBoundControl.PerformSelect/ListControl.OnDataBinding/source-view chain")
	}
	return b.Data.PerformSelectSlot()
}
