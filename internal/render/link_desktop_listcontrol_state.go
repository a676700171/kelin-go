package render

// Same-control storage, exact collection/Triplet/type identities and exception
// hosts remain runtime providers. Base calls and internal helpers are nonvirtual.
type LinkDesktopListControlStateSteps struct {
	Control             any
	BaseLoad            func(control, state any) error
	BaseSave            func(control any) (any, error)
	CastTriplet         func(state any) (any, error)
	TripletField        func(triplet any, field string) (any, error)
	NewTriplet          func(first, second, third any) (any, error)
	Items               func(control any) (any, error)
	Count               func(items any) (int32, error)
	Item                func(items any, index int32) (any, error)
	ItemSelected        func(item any) (bool, error)
	CollectionLoad      func(items, state any) error
	CollectionSave      func(items any) (any, error)
	IsArrayList         func(value any) (any, error)
	SelectInternal      func(control, indices any) error
	StoreStateLoaded    func(control any, loaded bool) error
	SaveSelectedIndices func(control any) (bool, error)
	SelectedIndices     func(control any) (any, error)
	NewArrayList        func(capacity int32) (any, error)
	CachedIndices       func(control any) (any, error)
	StoreCachedIndices  func(control, indices any) error
	BoxInt32            func(value int32) (any, error)
	ArrayListAdd        func(list, value any) (int32, error)
	Events              func(control any) (any, error)
	EventSelectedKey    func() (any, error)
	EventTextKey        func() (any, error)
	EventItem           func(events, key any) (any, error)
	IsEnabled           func(control any) (bool, error)
	Visible             func(control any) (bool, error)
	AutoPostBack        func(control any) (bool, error)
	Page                func(control any) (any, error)
	ClientJavaScript    func(page any) (bool, error)
	GetEnumerator       func(items any) (any, error)
	MoveNext            func(enumerator any) (bool, error)
	Current             func(enumerator any) (any, error)
	CastListItem        func(value any) (any, error)
	ItemEnabled         func(item any) (bool, error)
	IsDisposable        func(value any) (any, error)
	Dispose             func(disposable any) error
	RuntimeType         func(control any) (any, error)
	FrameworkType       func(name string) (any, error)
	ReferenceEqual      func(left, right any) (bool, error)
}

func linkDesktopListControlStatePending(stage string) error {
	return linkDesktopStandardControlPending("ListControl state " + stage)
}

func (p LinkDesktopListControlStateSteps) items() (any, error) {
	if p.Items == nil {
		return nil, linkDesktopListControlStatePending("virtual ListControl.get_Items")
	}
	return p.Items(p.Control)
}

func (p LinkDesktopListControlStateSteps) tripletField(triplet any, field string) (any, error) {
	if p.TripletField == nil {
		return nil, linkDesktopListControlStatePending("ldfld Triplet." + field)
	}
	return p.TripletField(triplet, field)
}

// Original RVA1021168/78: captured Items precedes the fresh Triplet.Second read.
// Third uses isinst ArrayList, not a cast; _stateLoaded is stored only on success.
func LoadLinkDesktopListControlViewState(p LinkDesktopListControlStateSteps, state any) error {
	if state == nil {
		if p.BaseLoad == nil {
			return linkDesktopListControlStatePending("nonvirtual WebControl.LoadViewState")
		}
		if err := p.BaseLoad(p.Control, nil); err != nil {
			return err
		}
	} else {
		if p.CastTriplet == nil {
			return linkDesktopListControlStatePending("castclass Triplet")
		}
		triplet, err := p.CastTriplet(state)
		if err != nil {
			return err
		}
		first, err := p.tripletField(triplet, "First")
		if err != nil {
			return err
		}
		if p.BaseLoad == nil {
			return linkDesktopListControlStatePending("nonvirtual WebControl.LoadViewState")
		}
		if err := p.BaseLoad(p.Control, first); err != nil {
			return err
		}
		items, err := p.items()
		if err != nil {
			return err
		}
		second, err := p.tripletField(triplet, "Second")
		if err != nil {
			return err
		}
		if p.CollectionLoad == nil {
			return linkDesktopListControlStatePending("nonvirtual ListItemCollection.LoadViewState")
		}
		if err := p.CollectionLoad(items, second); err != nil {
			return err
		}
		third, err := p.tripletField(triplet, "Third")
		if err != nil {
			return err
		}
		if p.IsArrayList == nil {
			return linkDesktopListControlStatePending("isinst ArrayList")
		}
		indices, err := p.IsArrayList(third)
		if err != nil {
			return err
		}
		if indices != nil {
			if p.SelectInternal == nil {
				return linkDesktopListControlStatePending("nonvirtual ListControl.SelectInternal")
			}
			if err := p.SelectInternal(p.Control, indices); err != nil {
				return err
			}
		}
	}
	if p.StoreStateLoaded == nil {
		return linkDesktopListControlStatePending("stfld _stateLoaded")
	}
	return p.StoreStateLoaded(p.Control, true)
}

// Original RVA1022384/56 always saves base/items before the internal predicate.
// An empty but non-null selected ArrayList still requires a Triplet.
func SaveLinkDesktopListControlViewState(p LinkDesktopListControlStateSteps) (any, error) {
	if p.BaseSave == nil {
		return nil, linkDesktopListControlStatePending("nonvirtual WebControl.SaveViewState")
	}
	first, err := p.BaseSave(p.Control)
	if err != nil {
		return nil, err
	}
	items, err := p.items()
	if err != nil {
		return nil, err
	}
	if p.CollectionSave == nil {
		return nil, linkDesktopListControlStatePending("nonvirtual ListItemCollection.SaveViewState")
	}
	second, err := p.CollectionSave(items)
	if err != nil {
		return nil, err
	}
	if p.SaveSelectedIndices == nil {
		return nil, linkDesktopListControlStatePending("nonvirtual get_SaveSelectedIndicesViewState")
	}
	save, err := p.SaveSelectedIndices(p.Control)
	if err != nil {
		return nil, err
	}
	var third any
	if save {
		if p.SelectedIndices == nil {
			return nil, linkDesktopListControlStatePending("virtual get_SelectedIndicesInternal")
		}
		third, err = p.SelectedIndices(p.Control)
		if err != nil {
			return nil, err
		}
	}
	if third == nil && second == nil && first == nil {
		return nil, nil
	}
	if p.NewTriplet == nil {
		return nil, linkDesktopListControlStatePending("new Triplet(base,items,indices)")
	}
	return p.NewTriplet(first, second, third)
}

// Original RVA1020296/78 overwrites cachedSelectedIndices with ArrayList(3)
// on every getter, rereads it BEFORE boxing every selected index and on return.
func ReadLinkDesktopListControlSelectedIndices(p LinkDesktopListControlStateSteps) (any, error) {
	if p.NewArrayList == nil {
		return nil, linkDesktopListControlStatePending("new ArrayList(3)")
	}
	list, err := p.NewArrayList(3)
	if err != nil {
		return nil, err
	}
	if p.StoreCachedIndices == nil {
		return nil, linkDesktopListControlStatePending("stfld cachedSelectedIndices")
	}
	if err := p.StoreCachedIndices(p.Control, list); err != nil {
		return nil, err
	}
	for index := int32(0); ; index++ {
		items, err := p.items()
		if err != nil {
			return nil, err
		}
		if p.Count == nil {
			return nil, linkDesktopListControlStatePending("final ListItemCollection.get_Count")
		}
		count, err := p.Count(items)
		if err != nil {
			return nil, err
		}
		if index >= count {
			break
		}
		items, err = p.items()
		if err != nil {
			return nil, err
		}
		if p.Item == nil {
			return nil, linkDesktopListControlStatePending("nonvirtual ListItemCollection.get_Item")
		}
		item, err := p.Item(items, index)
		if err != nil {
			return nil, err
		}
		if p.ItemSelected == nil {
			return nil, linkDesktopListControlStatePending("nonvirtual ListItem.get_Selected")
		}
		selected, err := p.ItemSelected(item)
		if err != nil {
			return nil, err
		}
		if !selected {
			continue
		}
		list, err := p.cachedIndices()
		if err != nil {
			return nil, err
		}
		if p.BoxInt32 == nil {
			return nil, linkDesktopListControlStatePending("box Int32")
		}
		boxed, err := p.BoxInt32(index)
		if err != nil {
			return nil, err
		}
		if p.ArrayListAdd == nil {
			return nil, linkDesktopListControlStatePending("ArrayList.Add")
		}
		if _, err := p.ArrayListAdd(list, boxed); err != nil {
			return nil, err
		}
	}
	return p.cachedIndices()
}

func (p LinkDesktopListControlStateSteps) cachedIndices() (any, error) {
	if p.CachedIndices == nil {
		return nil, linkDesktopListControlStatePending("ldfld cachedSelectedIndices")
	}
	return p.CachedIndices(p.Control)
}

func (p LinkDesktopListControlStateSteps) eventValue(text bool) (any, error) {
	if p.Events == nil {
		return nil, linkDesktopListControlStatePending("nonvirtual Control.get_Events")
	}
	events, err := p.Events(p.Control)
	if err != nil {
		return nil, err
	}
	keyReader := p.EventSelectedKey
	if text {
		keyReader = p.EventTextKey
	}
	if keyReader == nil {
		return nil, linkDesktopListControlStatePending("private static ListControl event key")
	}
	key, err := keyReader()
	if err != nil {
		return nil, err
	}
	if p.EventItem == nil {
		return nil, linkDesktopListControlStatePending("EventHandlerList.get_Item")
	}
	return p.EventItem(events, key)
}

func (p LinkDesktopListControlStateSteps) page() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopListControlStatePending("virtual Control.get_Page")
	}
	return p.Page(p.Control)
}

// Original finally [95,131)/[131,151): disposal runs on early true and every
// body error, BEFORE type checks. A disposal error replaces the body's error.
func (p LinkDesktopListControlStateSteps) hasDisabledItem(enumerator any) (disabled bool, err error) {
	defer func() {
		if p.IsDisposable == nil {
			err = linkDesktopListControlStatePending("isinst IDisposable")
			return
		}
		disposable, failure := p.IsDisposable(enumerator)
		if failure != nil {
			err = failure
			return
		}
		if disposable != nil {
			if p.Dispose == nil {
				err = linkDesktopListControlStatePending("IDisposable.Dispose")
				return
			}
			if failure := p.Dispose(disposable); failure != nil {
				err = failure
			}
		}
	}()
	for {
		if p.MoveNext == nil {
			return false, linkDesktopListControlStatePending("IEnumerator.MoveNext")
		}
		next, failure := p.MoveNext(enumerator)
		if failure != nil {
			return false, failure
		}
		if !next {
			return false, nil
		}
		if p.Current == nil {
			return false, linkDesktopListControlStatePending("IEnumerator.get_Current")
		}
		value, failure := p.Current(enumerator)
		if failure != nil {
			return false, failure
		}
		if p.CastListItem == nil {
			return false, linkDesktopListControlStatePending("castclass ListItem")
		}
		item, failure := p.CastListItem(value)
		if failure != nil {
			return false, failure
		}
		if p.ItemEnabled == nil {
			return false, linkDesktopListControlStatePending("nonvirtual ListItem.get_Enabled")
		}
		enabled, failure := p.ItemEnabled(item)
		if failure != nil {
			return false, failure
		}
		if !enabled {
			return true, nil
		}
	}
}

// Original internal NONVIRTUAL predicate RVA1019788/216. Event values are only
// null-tested (no delegate cast); concrete types compare exact Type references.
func ReadLinkDesktopListControlSaveSelectedIndices(p LinkDesktopListControlStateSteps) (bool, error) {
	value, err := p.eventValue(false)
	if err != nil || value != nil {
		return err == nil, err
	}
	value, err = p.eventValue(true)
	if err != nil || value != nil {
		return err == nil, err
	}
	if p.IsEnabled == nil {
		return false, linkDesktopListControlStatePending("nonvirtual WebControl.get_IsEnabled")
	}
	enabled, err := p.IsEnabled(p.Control)
	if err != nil || !enabled {
		return err == nil, err
	}
	if p.Visible == nil {
		return false, linkDesktopListControlStatePending("virtual Control.get_Visible")
	}
	visible, err := p.Visible(p.Control)
	if err != nil || !visible {
		return err == nil, err
	}
	if p.AutoPostBack == nil {
		return false, linkDesktopListControlStatePending("virtual ListControl.get_AutoPostBack")
	}
	auto, err := p.AutoPostBack(p.Control)
	if err != nil {
		return false, err
	}
	if auto {
		page, err := p.page()
		if err != nil {
			return false, err
		}
		if page != nil {
			page, err = p.page()
			if err != nil {
				return false, err
			}
			if p.ClientJavaScript == nil {
				return false, linkDesktopListControlStatePending("Page.get_ClientSupportsJavaScript")
			}
			supported, err := p.ClientJavaScript(page)
			if err != nil || !supported {
				return err == nil, err
			}
		}
	}
	items, err := p.items()
	if err != nil {
		return false, err
	}
	if p.GetEnumerator == nil {
		return false, linkDesktopListControlStatePending("final ListItemCollection.GetEnumerator")
	}
	enumerator, err := p.GetEnumerator(items)
	if err != nil {
		return false, err
	}
	disabled, err := p.hasDisabledItem(enumerator)
	if err != nil || disabled {
		return err == nil && disabled, err
	}
	if p.RuntimeType == nil {
		return false, linkDesktopListControlStatePending("nonvirtual Object.GetType")
	}
	kind, err := p.RuntimeType(p.Control)
	if err != nil {
		return false, err
	}
	for _, name := range []string{"DropDownList", "ListBox", "CheckBoxList", "RadioButtonList"} {
		if p.FrameworkType == nil {
			return false, linkDesktopListControlStatePending("Type.GetTypeFromHandle " + name)
		}
		framework, err := p.FrameworkType(name)
		if err != nil {
			return false, err
		}
		if p.ReferenceEqual == nil {
			return false, linkDesktopListControlStatePending("Type reference equality")
		}
		same, err := p.ReferenceEqual(kind, framework)
		if err != nil {
			return false, err
		}
		if same {
			return false, nil
		}
	}
	return true, nil
}

func LinkDesktopListControlStateBaseLoadReader(p LinkDesktopListControlStateSteps) func(any, any) error {
	return func(control, state any) error {
		steps := p
		steps.Control = control
		return LoadLinkDesktopListControlViewState(steps, state)
	}
}

func LinkDesktopListControlStateBaseSaveReader(p LinkDesktopListControlStateSteps) func(any) (any, error) {
	return func(control any) (any, error) {
		steps := p
		steps.Control = control
		return SaveLinkDesktopListControlViewState(steps)
	}
}

func LinkDesktopListControlSelectedIndicesBaseReader(p LinkDesktopListControlStateSteps) func(any) (any, error) {
	return func(control any) (any, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopListControlSelectedIndices(steps)
	}
}

func LinkDesktopListControlSaveIndicesBodyBinding(p LinkDesktopListControlStateSteps) LinkDesktopListControlStateSteps {
	if p.SaveSelectedIndices == nil {
		template := p
		p.SaveSelectedIndices = func(control any) (bool, error) {
			steps := template
			steps.Control = control
			return ReadLinkDesktopListControlSaveSelectedIndices(steps)
		}
	}
	return p
}
