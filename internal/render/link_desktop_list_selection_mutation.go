package render

type LinkDesktopListSelectionMutationSteps struct {
	Control         any
	Items           func(control any) (any, error)
	Count           func(items any) (int32, error)
	Item            func(items any, index int32) (any, error)
	SetItemSelected func(item any, selected bool) error
	StoreSelected   func(item any, selected bool) error
}

func linkDesktopListSelectionMutationPending(stage string) error {
	return linkDesktopStandardControlPending("List selection mutation " + stage)
}

func (p LinkDesktopListSelectionMutationSteps) items() (any, error) {
	if p.Items == nil {
		return nil, linkDesktopListSelectionMutationPending("virtual ListControl.get_Items")
	}
	return p.Items(p.Control)
}

// Original ListControl.ClearSelection RVA1021112/41: fresh Items for the
// condition and each item lookup; no Selected/Enabled read or collection snapshot.
func ClearLinkDesktopListSelection(p LinkDesktopListSelectionMutationSteps) error {
	for index := int32(0); ; index++ {
		items, err := p.items()
		if err != nil {
			return err
		}
		if p.Count == nil {
			return linkDesktopListSelectionMutationPending("final ListItemCollection.get_Count")
		}
		count, err := p.Count(items)
		if err != nil {
			return err
		}
		if index >= count {
			return nil
		}
		items, err = p.items()
		if err != nil {
			return err
		}
		if p.Item == nil {
			return linkDesktopListSelectionMutationPending("nonvirtual ListItemCollection.get_Item")
		}
		item, err := p.Item(items, index)
		if err != nil {
			return err
		}
		if p.SetItemSelected == nil {
			return linkDesktopListSelectionMutationPending("nonvirtual ListItem.set_Selected")
		}
		if err := p.SetItemSelected(item, false); err != nil {
			return err
		}
	}
}

// Original nonvirtual ListItem.set_Selected RVA1208108/8 only stores private
// Boolean selected. It does not compare, touch StateBag, mark dirty or raise events.
func WriteLinkDesktopListItemSelected(p LinkDesktopListSelectionMutationSteps, item any, selected bool) error {
	if p.StoreSelected == nil {
		return linkDesktopListSelectionMutationPending("stfld ListItem.selected")
	}
	return p.StoreSelected(item, selected)
}

func LinkDesktopListItemSelectedWriter(p LinkDesktopListSelectionMutationSteps) func(any, bool) error {
	return func(item any, selected bool) error {
		return WriteLinkDesktopListItemSelected(p, item, selected)
	}
}

// Explicit original-body selection; an already supplied exact setter stays intact.
func LinkDesktopListSelectionMutationSelectedBinding(p LinkDesktopListSelectionMutationSteps) LinkDesktopListSelectionMutationSteps {
	if p.SetItemSelected == nil {
		p.SetItemSelected = LinkDesktopListItemSelectedWriter(p)
	}
	return p
}

func LinkDesktopListClearSelectionBaseReader(p LinkDesktopListSelectionMutationSteps) func(any) error {
	return func(control any) error {
		steps := p
		steps.Control = control
		return ClearLinkDesktopListSelection(steps)
	}
}

func LinkDesktopListSelectionMutationRenderBindings(p LinkDesktopListSelectionMutationSteps, h LinkDesktopStandardListRenderSteps) LinkDesktopListSelectionMutationSteps {
	if p.Items == nil {
		p.Items = h.Items
	}
	if p.Count == nil {
		p.Count = h.Count
	}
	if p.Item == nil {
		p.Item = h.Item
	}
	return p
}

// Callers supply the actual resolved virtual ClearSelection slot separately.
// Nil is not automatic inheritance; never replace a derived slot with the base.
func LinkDesktopDropDownPostDataMutationBindings(p LinkDesktopDropDownPostDataSteps, m LinkDesktopListSelectionMutationSteps, resolvedClear func(any) error) LinkDesktopDropDownPostDataSteps {
	if p.ClearSelection == nil {
		p.ClearSelection = resolvedClear
	}
	if p.SetItemSelected == nil {
		p.SetItemSelected = m.SetItemSelected
	}
	return p
}
