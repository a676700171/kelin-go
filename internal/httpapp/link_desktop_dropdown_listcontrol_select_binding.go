package httpapp

import "kelin-go/internal/legacy"

// Actual ListControl override 06003B31/RVA1022104, not the inherited
// DataBoundControl.PerformSelect. It has no source-ID branch, Select callback,
// arguments store or ignoreDataSourceViewChanged mutation.
func (b *linkDesktopDropDownStateBinding) performOriginalListControlSelect() error {
	if b == nil || b.Owner == nil {
		return linkDesktopStateObjectPending("ListControl.PerformSelect actual receiver")
	}
	if _, err := b.Owner.control(b.Runtime); err != nil {
		return err
	}
	if b.Data.OnDataBindingSlot == nil {
		return linkDesktopStateObjectPending("ListControl.OnDataBinding virtual event slot")
	}
	if err := b.Data.OnDataBindingSlot(linkDesktopInputEventArgsEmpty); err != nil {
		return err
	}
	if err := b.setRequiresDataBinding(false); err != nil {
		return err
	}
	value, err := b.Owner.viewState(b.Runtime)
	if err != nil {
		return err
	}
	bag, ok := value.(*linkDesktopStateBag)
	if !ok || bag == nil {
		return linkDesktopStateObjectPending("MarkAsDataBound actual same StateBag")
	}
	if _, err := bag.add(legacy.TextFromString("_!DataBound"), true); err != nil {
		return err
	}
	if b.Data.OnDataBoundSlot == nil {
		return linkDesktopStateObjectPending("BaseDataBoundControl.OnDataBound actual virtual slot")
	}
	return b.Data.OnDataBoundSlot(linkDesktopInputEventArgsEmpty)
}

func (b *linkDesktopDropDownStateBinding) bindOriginalListControlSelect() error {
	if b == nil || b.Owner == nil || b.Data.TypeSource == nil {
		return linkDesktopStateObjectPending("ListControl actual typed source owner")
	}
	if _, err := b.Owner.control(b.Runtime); err != nil {
		return err
	}
	b.Data.PerformSelectSlot = b.performOriginalListControlSelect
	return nil
}

// Future original addUser callers use this composed entrypoint. The sealed
// first-scope source and its wrong inherited-body qualification stay immutable.
func (b *linkDesktopDropDownStateBinding) bindOriginalListControlTypeSource(owner *linkDesktopTypeDataSourceOwner) error {
	if err := b.bindTypeSource(owner); err != nil {
		return err
	}
	return b.bindOriginalListControlSelect()
}
