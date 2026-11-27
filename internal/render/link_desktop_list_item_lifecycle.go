package render

type LinkDesktopListItemLifecycleSteps struct {
	Item          any
	Allocate      func() (any, error)
	ObjectCtor    func(item any) error
	CtorTextValue func(item, text, value any) error
	CtorFull      func(item, text, value any, enabled bool) error
	StoreString   func(item any, field string, value any) error
	ReadFlag      func(item any, field string) (bool, error)
	StoreFlag     func(item any, field string, value bool) error
	Tracking      func(item any) (bool, error)
	TrackBody     func(item any) error
}

func linkDesktopListItemLifecyclePending(stage string) error {
	return linkDesktopStandardControlPending("ListItem lifecycle " + stage)
}

func (p LinkDesktopListItemLifecycleSteps) storeString(field string, value any) error {
	if p.StoreString == nil {
		return linkDesktopListItemLifecyclePending("stfld " + field)
	}
	return p.StoreString(p.Item, field, value)
}

func (p LinkDesktopListItemLifecycleSteps) storeFlag(field string, value bool) error {
	if p.StoreFlag == nil {
		return linkDesktopListItemLifecyclePending("stfld " + field)
	}
	return p.StoreFlag(p.Item, field, value)
}

func (p LinkDesktopListItemLifecycleSteps) flag(field string) (bool, error) {
	if p.ReadFlag == nil {
		return false, linkDesktopListItemLifecyclePending("ldfld " + field)
	}
	return p.ReadFlag(p.Item, field)
}

// Original overloads RVA1207900/9,1207910/9,1207920/10 call constructors
// nonvirtually, preserving String-null rather than substituting String.Empty.
func ConstructLinkDesktopListItemDefault(p LinkDesktopListItemLifecycleSteps) error {
	if p.CtorTextValue == nil {
		return linkDesktopListItemLifecyclePending("nonvirtual .ctor(String,String)")
	}
	return p.CtorTextValue(p.Item, nil, nil)
}

func ConstructLinkDesktopListItemText(p LinkDesktopListItemLifecycleSteps, text any) error {
	if p.CtorTextValue == nil {
		return linkDesktopListItemLifecyclePending("nonvirtual .ctor(String,String)")
	}
	return p.CtorTextValue(p.Item, text, nil)
}

func ConstructLinkDesktopListItemTextValue(p LinkDesktopListItemLifecycleSteps, text, value any) error {
	if p.CtorFull == nil {
		return linkDesktopListItemLifecyclePending("nonvirtual .ctor(String,String,Boolean)")
	}
	return p.CtorFull(p.Item, text, value, true)
}

// Original RVA1207931/28: Object.ctor,then raw text/value/enabled stores.
// It never calls setters,Tracking or Dirty,including on a nonzero host object.
func ConstructLinkDesktopListItemFull(p LinkDesktopListItemLifecycleSteps, text, value any, enabled bool) error {
	if p.ObjectCtor == nil {
		return linkDesktopListItemLifecyclePending("nonvirtual Object.ctor")
	}
	if err := p.ObjectCtor(p.Item); err != nil {
		return err
	}
	if err := p.storeString("text", text); err != nil {
		return err
	}
	if err := p.storeString("value", value); err != nil {
		return err
	}
	return p.storeFlag("enabled", enabled)
}

// Explicit selection of both original nonvirtual constructor bodies.
func LinkDesktopListItemConstructorBodyBindings(p LinkDesktopListItemLifecycleSteps) LinkDesktopListItemLifecycleSteps {
	if p.CtorFull == nil {
		template := p
		p.CtorFull = func(item, text, value any, enabled bool) error {
			steps := template
			steps.Item = item
			return ConstructLinkDesktopListItemFull(steps, text, value, enabled)
		}
	}
	if p.CtorTextValue == nil {
		template := p
		p.CtorTextValue = func(item, text, value any) error {
			steps := template
			steps.Item = item
			return ConstructLinkDesktopListItemTextValue(steps, text, value)
		}
	}
	return p
}

func (p LinkDesktopListItemLifecycleSteps) allocated() (LinkDesktopListItemLifecycleSteps, error) {
	if p.Allocate == nil {
		return p, linkDesktopListItemLifecyclePending("newobj zeroed ListItem allocation")
	}
	item, err := p.Allocate()
	if err != nil {
		return p, err
	}
	p.Item = item
	return p, nil
}

func NewLinkDesktopListItemDefault(p LinkDesktopListItemLifecycleSteps) (any, error) {
	steps, err := p.allocated()
	if err != nil {
		return nil, err
	}
	if err := ConstructLinkDesktopListItemDefault(steps); err != nil {
		return nil, err
	}
	return steps.Item, nil
}

func NewLinkDesktopListItemFull(p LinkDesktopListItemLifecycleSteps, text, value any, enabled bool) (any, error) {
	steps, err := p.allocated()
	if err != nil {
		return nil, err
	}
	if steps.CtorFull == nil {
		return nil, linkDesktopListItemLifecyclePending("nonvirtual .ctor(String,String,Boolean)")
	}
	if err := steps.CtorFull(steps.Item, text, value, enabled); err != nil {
		return nil, err
	}
	return steps.Item, nil
}

// Setters query the actual IStateManager getter AFTER storing the property.
// This is interface dispatch,not a direct read of the original marked field.
func (p LinkDesktopListItemLifecycleSteps) markPropertyDirty(field string) error {
	if p.Tracking == nil {
		return linkDesktopListItemLifecyclePending("IStateManager.get_IsTrackingViewState")
	}
	tracking, err := p.Tracking(p.Item)
	if err != nil {
		return err
	}
	if tracking {
		return p.storeFlag(field, true)
	}
	return nil
}

func WriteLinkDesktopListItemText(p LinkDesktopListItemLifecycleSteps, text any) error {
	if err := p.storeString("text", text); err != nil {
		return err
	}
	return p.markPropertyDirty("textisdirty")
}

func WriteLinkDesktopListItemValue(p LinkDesktopListItemLifecycleSteps, value any) error {
	if err := p.storeString("value", value); err != nil {
		return err
	}
	return p.markPropertyDirty("valueisdirty")
}

func WriteLinkDesktopListItemEnabled(p LinkDesktopListItemLifecycleSteps, enabled bool) error {
	if err := p.storeFlag("enabled", enabled); err != nil {
		return err
	}
	return p.markPropertyDirty("enabledisdirty")
}

// Original internal TrackViewState RVA1208572/8 only stores marked=true.
func TrackLinkDesktopListItemViewState(p LinkDesktopListItemLifecycleSteps) error {
	return p.storeFlag("marked", true)
}

// Original final interface wrapper RVA1208564/7 calls the internal body ONCE.
func TrackLinkDesktopListItemViewStateInterface(p LinkDesktopListItemLifecycleSteps) error {
	if p.TrackBody == nil {
		return linkDesktopListItemLifecyclePending("nonvirtual ListItem.TrackViewState")
	}
	return p.TrackBody(p.Item)
}

// Original explicit IsTracking getter RVA1208347/7 reads raw marked. Select
// this reader only for the resolved ListItem interface slot,not unknown types.
func ReadLinkDesktopListItemTracking(p LinkDesktopListItemLifecycleSteps) (bool, error) {
	return p.flag("marked")
}

func LinkDesktopListItemTrackingBaseReader(p LinkDesktopListItemLifecycleSteps) func(any) (bool, error) {
	return func(item any) (bool, error) {
		steps := p
		steps.Item = item
		return ReadLinkDesktopListItemTracking(steps)
	}
}

func LinkDesktopListItemTrackBaseReader(p LinkDesktopListItemLifecycleSteps) func(any) error {
	return func(item any) error {
		steps := p
		steps.Item = item
		return TrackLinkDesktopListItemViewState(steps)
	}
}

// Original internal get_Dirty RVA1207993/25 short-circuits text,then value,
// then returns the raw enabled flag. No marked/Selected/attribute lookup.
func ReadLinkDesktopListItemDirty(p LinkDesktopListItemLifecycleSteps) (bool, error) {
	dirty, err := p.flag("textisdirty")
	if err != nil || dirty {
		return dirty, err
	}
	dirty, err = p.flag("valueisdirty")
	if err != nil || dirty {
		return dirty, err
	}
	return p.flag("enabledisdirty")
}

// Original internal set_Dirty RVA1208019/22 stores the supplied Boolean into
// all three flags in order,even when false or unchanged;no tracking query.
func WriteLinkDesktopListItemDirty(p LinkDesktopListItemLifecycleSteps, dirty bool) error {
	for _, field := range []string{"textisdirty", "valueisdirty", "enabledisdirty"} {
		if err := p.storeFlag(field, dirty); err != nil {
			return err
		}
	}
	return nil
}

func LinkDesktopListItemLifecyclePrimitiveBindings(p LinkDesktopListStatePrimitiveSteps, lifecycle LinkDesktopListItemLifecycleSteps) LinkDesktopListStatePrimitiveSteps {
	if p.NewDefaultItem == nil {
		p.NewDefaultItem = func() (any, error) { return NewLinkDesktopListItemDefault(lifecycle) }
	}
	if p.NewItem == nil {
		p.NewItem = func(text, value any, enabled bool) (any, error) {
			return NewLinkDesktopListItemFull(lifecycle, text, value, enabled)
		}
	}
	if p.SetText == nil {
		p.SetText = func(item, text any) error {
			steps := lifecycle
			steps.Item = item
			return WriteLinkDesktopListItemText(steps, text)
		}
	}
	if p.SetValue == nil {
		p.SetValue = func(item, value any) error {
			steps := lifecycle
			steps.Item = item
			return WriteLinkDesktopListItemValue(steps, value)
		}
	}
	if p.SetEnabled == nil {
		p.SetEnabled = func(item any, enabled bool) error {
			steps := lifecycle
			steps.Item = item
			return WriteLinkDesktopListItemEnabled(steps, enabled)
		}
	}
	return p
}
