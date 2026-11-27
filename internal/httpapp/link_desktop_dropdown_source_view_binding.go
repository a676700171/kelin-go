package httpapp

import (
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type linkDesktopTypeSelectArguments struct {
	Requested, Supported uint32
	TotalRowCount        int32
	RaiseUnsupported     func(uint32) error
}

func newLinkDesktopTypeEmptyArguments() *linkDesktopTypeSelectArguments {
	// get_Empty constructs a NEW object on every call (0600302A).
	return &linkDesktopTypeSelectArguments{TotalRowCount: -1}
}

type linkDesktopReadOnlyTypeSource struct {
	Owner  *linkDesktopTypeDataSourceOwner
	Source any
	Member legacy.Text
}

type linkDesktopReadOnlyTypeView struct {
	Source *linkDesktopReadOnlyTypeSource
	Data   any
}

func (s *linkDesktopReadOnlyTypeSource) view() (*linkDesktopReadOnlyTypeView, error) {
	if s == nil || s.Owner == nil {
		return nil, linkDesktopStateObjectPending("ReadOnlyDataSource same source owner")
	}
	data, err := s.Owner.resolve(s.Source, s.Member)
	if err != nil {
		return nil, err
	}
	return &linkDesktopReadOnlyTypeView{Source: s, Data: data}, nil
}

func (v *linkDesktopReadOnlyTypeView) execute(arguments *linkDesktopTypeSelectArguments) (any, error) {
	if v == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "DataSourceView.ExecuteSelect")
	}
	if arguments == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "DataSourceSelectArguments.RaiseUnsupportedCapabilitiesError")
	}
	unsupported := arguments.Requested &^ arguments.Supported
	for _, mask := range []uint32{1, 2, 4} {
		if unsupported&mask != 0 {
			if arguments.RaiseUnsupported == nil {
				return nil, linkDesktopStateObjectPending("DataSourceView.RaiseUnsupportedCapabilityError localized host")
			}
			if err := arguments.RaiseUnsupported(mask); err != nil {
				return nil, err
			}
		}
	}
	return v.Data, nil
}

func (v *linkDesktopReadOnlyTypeView) selectData(arguments *linkDesktopTypeSelectArguments, callback func(any) error) error {
	// Select validates callback BEFORE the virtual ExecuteSelect (0600304D).
	if callback == nil {
		return linkDesktopStateFailure("ArgumentNullException", "callback")
	}
	data, err := v.execute(arguments)
	if err != nil {
		return err
	}
	return callback(data)
}

func (b *linkDesktopDropDownStateBinding) dataSourceID() (legacy.Text, error) {
	if b.Data.DataSourceIDSlot != nil {
		return b.Data.DataSourceIDSlot()
	}
	return b.stateString("DataSourceID")
}

func linkDesktopBindingStringLength(value legacy.Text) (int, error) {
	if value == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "String.Length data binding")
	}
	return len(value), nil
}

func (b *linkDesktopDropDownStateBinding) dataMember() (legacy.Text, error) {
	if b.Data.DataMemberSlot != nil {
		return b.Data.DataMemberSlot()
	}
	return b.stateString("DataMember")
}

func (b *linkDesktopDropDownStateBinding) sourceValue() (any, error) {
	if b.Data.SourceSlot != nil {
		return b.Data.SourceSlot()
	}
	return b.Data.Source, nil
}

func (b *linkDesktopDropDownStateBinding) getDataSourceBase() (any, error) {
	design, err := b.Runtime.designMode()
	if err != nil {
		return nil, err
	}
	if !design && b.Data.CurrentSourceValid && !linkDesktopControlStateNull(b.Data.CurrentSource) {
		return b.Data.CurrentSource, nil
	}
	id, err := b.dataSourceID()
	if err != nil {
		return nil, err
	}
	length, err := linkDesktopBindingStringLength(id)
	if err != nil {
		return nil, err
	}
	if length > 0 {
		return nil, linkDesktopStateObjectPending("DataSourceID FindControl/IDataSource and original localized failures")
	}
	return nil, nil
}

// ConnectToDataSourceView keeps the original raw cache commits. This exact
// typed-table path does not claim other IDataSource or source-ID event adapters.
func (b *linkDesktopDropDownStateBinding) connectTypeView() (*linkDesktopReadOnlyTypeView, error) {
	if b.Data.CurrentViewValid {
		design, err := b.Runtime.designMode()
		if err != nil {
			return nil, err
		}
		if !design {
			return b.Data.CurrentView, nil
		}
	}
	if b.Data.CurrentView != nil && b.Data.CurrentViewFromSourceID {
		return nil, linkDesktopStateObjectPending("DataSourceViewChanged remove handler source-ID path")
	}
	getSource := b.Data.GetDataSourceSlot
	if getSource == nil {
		return nil, linkDesktopStateObjectPending("DataBoundControl.GetDataSource virtual slot")
	}
	source, err := getSource()
	if err != nil {
		return nil, err
	}
	b.Data.CurrentSource = source
	member, err := b.dataMember()
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(b.Data.CurrentSource) {
		value, err := b.sourceValue()
		if err != nil {
			return nil, err
		}
		b.Data.CurrentSource = &linkDesktopReadOnlyTypeSource{Owner: b.Data.TypeSource, Source: value, Member: member}
	} else {
		value, err := b.sourceValue()
		if err != nil {
			return nil, err
		}
		if !linkDesktopControlStateNull(value) {
			return nil, b.bindingFailure("DataSource_DataSourceID_MutuallyExclusive")
		}
	}
	b.Data.CurrentSourceValid = true
	readOnly, ok := b.Data.CurrentSource.(*linkDesktopReadOnlyTypeSource)
	if !ok || readOnly == nil || readOnly.Owner != b.Data.TypeSource {
		return nil, linkDesktopStateObjectPending("IDataSource.GetView other actual source")
	}
	view, err := readOnly.view()
	if err != nil {
		return nil, err
	}
	id, err := b.dataSourceID()
	if err != nil {
		return nil, err
	}
	length, err := linkDesktopBindingStringLength(id)
	if err != nil {
		return nil, err
	}
	b.Data.CurrentViewFromSourceID = length > 0
	b.Data.CurrentView = view
	if b.Data.CurrentViewFromSourceID {
		return nil, linkDesktopStateObjectPending("DataSourceViewChanged add handler source-ID path")
	}
	b.Data.CurrentViewValid = true
	return b.Data.CurrentView, nil
}

func (b *linkDesktopDropDownStateBinding) bindingFailure(reason string) error {
	if b.Data.BindingSelectionFailure == nil {
		return linkDesktopStateObjectPending("data-binding SR.GetString/exception " + reason)
	}
	exception, err := b.Data.BindingSelectionFailure(reason)
	if err != nil {
		return err
	}
	if exception == nil {
		return linkDesktopStateObjectPending("data-binding exception constructor returned null")
	}
	return exception
}

func (b *linkDesktopDropDownStateBinding) getTypeData() (*linkDesktopReadOnlyTypeView, error) {
	if b.Data.GetDataSlot == nil {
		return nil, linkDesktopStateObjectPending("DataBoundControl.GetData virtual slot")
	}
	return b.Data.GetDataSlot()
}

func (b *linkDesktopDropDownStateBinding) performTypeBinding(data any) error {
	if b.Data.PerformBindingSlot == nil {
		return linkDesktopStateObjectPending("ListControl.PerformDataBinding virtual slot")
	}
	return b.Data.PerformBindingSlot(data)
}

func (b *linkDesktopDropDownStateBinding) onTypeDataBinding(args any) error {
	if b.Data.BaseOnDataBindingSlot == nil {
		return linkDesktopStateObjectPending("nonvirtual Control.OnDataBinding actual event list")
	}
	if err := b.Data.BaseOnDataBindingSlot(args); err != nil {
		return err
	}
	view, err := b.getTypeData()
	if err != nil {
		return err
	}
	data, err := view.execute(newLinkDesktopTypeEmptyArguments())
	if err != nil {
		return err
	}
	return b.performTypeBinding(data)
}

func (b *linkDesktopDropDownStateBinding) selectTypeCallback(data any) error {
	b.Data.IgnoreSourceViewChanged = false
	id, err := b.dataSourceID()
	if err != nil {
		return err
	}
	length, err := linkDesktopBindingStringLength(id)
	if err != nil {
		return err
	}
	if length > 0 {
		if b.Data.OnDataBindingSlot == nil {
			return linkDesktopStateObjectPending("Control.OnDataBinding virtual slot")
		}
		if err := b.Data.OnDataBindingSlot(linkDesktopInputEventArgsEmpty); err != nil {
			return err
		}
	}
	if b.Runtime.Life.Loading.Node.Adapter != nil {
		return linkDesktopStateObjectPending("DataBoundControlAdapter.PerformDataBinding actual adapter type")
	}
	if err := b.performTypeBinding(data); err != nil {
		return err
	}
	if b.Data.OnDataBoundSlot == nil {
		return linkDesktopStateObjectPending("BaseDataBoundControl.OnDataBound virtual event slot")
	}
	return b.Data.OnDataBoundSlot(linkDesktopInputEventArgsEmpty)
}

func (b *linkDesktopDropDownStateBinding) performTypeSelect() error {
	id, err := b.dataSourceID()
	if err != nil {
		return err
	}
	length, err := linkDesktopBindingStringLength(id)
	if err != nil {
		return err
	}
	if length == 0 {
		if b.Data.OnDataBindingSlot == nil {
			return linkDesktopStateObjectPending("Control.OnDataBinding virtual slot")
		}
		if err := b.Data.OnDataBindingSlot(linkDesktopInputEventArgsEmpty); err != nil {
			return err
		}
	}
	view, err := b.getTypeData()
	if err != nil {
		return err
	}
	if b.Data.CreateArgumentsSlot == nil {
		return linkDesktopStateObjectPending("CreateDataSourceSelectArguments virtual slot")
	}
	arguments, err := b.Data.CreateArgumentsSlot()
	if err != nil {
		return err
	}
	b.Data.Arguments = arguments
	b.Data.IgnoreSourceViewChanged = true
	if err := b.setRequiresDataBinding(false); err != nil {
		return err
	}
	bag, err := b.Owner.viewState(b.Runtime)
	if err != nil {
		return err
	}
	state, ok := bag.(*linkDesktopStateBag)
	if !ok || state == nil {
		return linkDesktopStateObjectPending("MarkAsDataBound actual StateBag")
	}
	if _, err := state.add(legacy.TextFromString("_!DataBound"), true); err != nil {
		return err
	}
	return view.selectData(b.Data.Arguments, b.selectTypeCallback)
}

func (b *linkDesktopDropDownStateBinding) dataField(property string) (legacy.Text, error) {
	if b.Data.DataFieldSlot != nil {
		return b.Data.DataFieldSlot(property)
	}
	return b.stateString(property)
}

func (b *linkDesktopDropDownStateBinding) appendDataItems() (bool, error) {
	if b.Data.AppendItemsSlot != nil {
		return b.Data.AppendItemsSlot()
	}
	bag, err := b.Owner.viewState(b.Runtime)
	if err != nil {
		return false, err
	}
	value, err := linkDesktopInputStateItem(bag, legacy.TextFromString("AppendDataBoundItems"))
	if err != nil || linkDesktopControlStateNull(value) {
		return false, err
	}
	return linkDesktopInputStateBoolean(value)
}

func (b *linkDesktopDropDownStateBinding) bindTypeRows(data any) (err error) {
	if !linkDesktopControlStateNull(data) {
		text, err := b.dataField("DataTextField")
		if err != nil {
			return err
		}
		value, err := b.dataField("DataValueField")
		if err != nil {
			return err
		}
		format, err := b.dataField("DataTextFormatString")
		if err != nil {
			return err
		}
		appendItems, err := b.appendDataItems()
		if err != nil {
			return err
		}
		if !appendItems {
			items, err := b.Owner.items(b.Runtime)
			if err != nil {
				return err
			}
			if err := linkDesktopListCollectionClear(items); err != nil {
				return err
			}
		}
		if b.Data.TypeSource == nil {
			return linkDesktopStateObjectPending("actual typed data-source owner")
		}
		collection, err := b.Data.TypeSource.asCollection(data)
		if err != nil {
			return err
		}
		if collection {
			items, err := b.Owner.items(b.Runtime)
			if err != nil {
				return err
			}
			count, err := b.Data.TypeSource.count(data)
			if err != nil {
				return err
			}
			fresh, err := b.Owner.items(b.Runtime)
			if err != nil {
				return err
			}
			existing, err := linkDesktopListCollectionCount(fresh)
			if err != nil {
				return err
			}
			target, err := linkDesktopListCollectionReceiver(items)
			if err != nil {
				return err
			}
			list, err := linkDesktopListArrayReceiver(target.List)
			if err != nil {
				return err
			}
			if err := list.setCapacity(count + existing); err != nil {
				return err
			}
		}
		textLength, err := linkDesktopBindingStringLength(text)
		if err != nil {
			return err
		}
		valueLength := 0
		if textLength == 0 {
			valueLength, err = linkDesktopBindingStringLength(value)
			if err != nil {
				return err
			}
		}
		properties := textLength != 0 || valueLength != 0
		formatLength, err := linkDesktopBindingStringLength(format)
		if err != nil {
			return err
		}
		enumerator, err := b.Data.TypeSource.enumerator(data)
		if err != nil {
			return err
		}
		// The finally belongs ONLY to enumeration, not to the cached-selection
		// tail. Keep Dispose failure replacement before entering that tail.
		err = b.enumerateTypeRows(enumerator, text, value, format, properties, formatLength != 0)
		if err != nil {
			return err
		}
	}
	if b.CachedSelectedValue != nil {
		items, err := b.Owner.items(b.Runtime)
		if err != nil {
			return err
		}
		finder := linkDesktopListFinderSteps()
		finder.Collection = items
		index, err := render.FindLinkDesktopListItemValueInternal(finder, b.CachedSelectedValue, true)
		if err != nil {
			return err
		}
		if index == -1 {
			return b.bindingFailure("SelectedValue")
		}
		if b.CachedSelectedIndex != -1 && b.CachedSelectedIndex != index {
			return b.bindingFailure("SelectedIndex_SelectedValue")
		}
		if b.SelectedIndexSetSlot == nil {
			return linkDesktopStateObjectPending("ListControl.SelectedIndex virtual setter")
		}
		if err := b.SelectedIndexSetSlot(index); err != nil {
			return err
		}
		b.CachedSelectedValue = nil
		b.CachedSelectedIndex = -1
		return nil
	}
	if b.CachedSelectedIndex != -1 {
		if b.SelectedIndexSetSlot == nil {
			return linkDesktopStateObjectPending("ListControl.SelectedIndex virtual setter")
		}
		if err := b.SelectedIndexSetSlot(b.CachedSelectedIndex); err != nil {
			return err
		}
		b.CachedSelectedIndex = -1
	}
	return nil
}

func (b *linkDesktopDropDownStateBinding) enumerateTypeRows(e *linkDesktopDispatchEnumerator, text, value, format legacy.Text, properties, formatted bool) (err error) {
	if e == nil || e.MoveNext == nil || e.Current == nil {
		return linkDesktopStateObjectPending("actual typed source IEnumerator")
	}
	defer func() {
		if e.Dispose != nil {
			if failure := e.Dispose(); failure != nil {
				err = failure
			}
		}
	}()
	primitive := linkDesktopListStatePrimitiveBindings(b)
	for {
		next, failure := e.MoveNext()
		if failure != nil {
			return failure
		}
		if !next {
			return nil
		}
		row, failure := e.Current()
		if failure != nil {
			return failure
		}
		item, failure := primitive.NewDefaultItem()
		if failure != nil {
			return failure
		}
		if properties {
			length, failure := linkDesktopBindingStringLength(text)
			if failure != nil {
				return failure
			}
			if length > 0 {
				cell, failure := b.Data.TypeSource.propertyText(row, text, format)
				if failure != nil {
					return failure
				}
				if failure := primitive.SetText(item, cell); failure != nil {
					return failure
				}
			}
			length, failure = linkDesktopBindingStringLength(value)
			if failure != nil {
				return failure
			}
			if length > 0 {
				cell, failure := b.Data.TypeSource.propertyText(row, value, nil)
				if failure != nil {
					return failure
				}
				if failure := primitive.SetValue(item, cell); failure != nil {
					return failure
				}
			}
		} else {
			var cell legacy.Text
			if formatted {
				if b.Data.TypeSource.FormatValue == nil {
					return linkDesktopStateObjectPending("String.Format CurrentCulture row")
				}
				cell, failure = b.Data.TypeSource.FormatValue(format, row)
			} else {
				cell, failure = b.Data.TypeSource.toText(row)
			}
			if failure != nil {
				return failure
			}
			if failure := primitive.SetText(item, cell); failure != nil {
				return failure
			}
			cell, failure = b.Data.TypeSource.toText(row)
			if failure != nil {
				return failure
			}
			if failure := primitive.SetValue(item, cell); failure != nil {
				return failure
			}
		}
		items, failure := b.Owner.items(b.Runtime)
		if failure != nil {
			return failure
		}
		if failure := primitive.AddItem(items, item); failure != nil {
			return failure
		}
	}
}

func (b *linkDesktopDropDownStateBinding) bindTypeSource(owner *linkDesktopTypeDataSourceOwner) error {
	if b == nil || b.Owner == nil || owner == nil || owner.Views == nil || owner.RowTables == nil {
		return linkDesktopStateObjectPending("ListControl typed source binding owners")
	}
	if _, err := b.Owner.control(b.Runtime); err != nil {
		return err
	}
	if b.Data.TypeSource != nil {
		return linkDesktopStateObjectPending("typed source already bound")
	}
	b.Data.TypeSource = owner
	b.Data.ValidateSourceSlot = owner.validate
	b.Data.GetDataSourceSlot = b.getDataSourceBase
	b.Data.GetDataSlot = b.connectTypeView
	b.Data.CreateArgumentsSlot = func() (*linkDesktopTypeSelectArguments, error) { return newLinkDesktopTypeEmptyArguments(), nil }
	b.Data.OnDataBindingSlot = b.onTypeDataBinding
	b.Data.PerformBindingSlot = b.bindTypeRows
	b.Data.PerformSelectSlot = b.performTypeSelect
	return nil
}
