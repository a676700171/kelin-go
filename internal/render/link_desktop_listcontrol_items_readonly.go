package render

// Fields, construction and tracking act on B's actual same-owner objects.
// The getter is lazy and mutating, despite the historical readonly file suffix.
type LinkDesktopListControlItemsReadonlySteps struct {
	Control             any
	ItemsField          func(control any) (any, error)
	NewCollection       func() (any, error)
	StoreItemsField     func(control, collection any) error
	IsTrackingViewState func(control any) (bool, error)
	TrackViewState      func(collection any) error
}

func linkDesktopListControlItemsPending(stage string) error {
	return linkDesktopStandardControlPending("ListControl.Items " + stage)
}

func (p LinkDesktopListControlItemsReadonlySteps) itemsField() (any, error) {
	if p.ItemsField == nil {
		return nil, linkDesktopListControlItemsPending("ldfld items")
	}
	return p.ItemsField(p.Control)
}

// Original RVA1019742/45 bytes: store before checking tracking; the tracking
// receiver and return value are separate fresh field reads, not constructor locals.
func ReadLinkDesktopListControlItems(p LinkDesktopListControlItemsReadonlySteps) (any, error) {
	items, err := p.itemsField()
	if err != nil {
		return nil, err
	}
	if items == nil {
		if p.NewCollection == nil {
			return nil, linkDesktopListControlItemsPending("new ListItemCollection()")
		}
		created, err := p.NewCollection()
		if err != nil {
			return nil, err
		}
		if p.StoreItemsField == nil {
			return nil, linkDesktopListControlItemsPending("stfld items")
		}
		if err := p.StoreItemsField(p.Control, created); err != nil {
			return nil, err
		}
		if p.IsTrackingViewState == nil {
			return nil, linkDesktopListControlItemsPending("Control.get_IsTrackingViewState")
		}
		tracking, err := p.IsTrackingViewState(p.Control)
		if err != nil {
			return nil, err
		}
		if tracking {
			collection, err := p.itemsField()
			if err != nil {
				return nil, err
			}
			if p.TrackViewState == nil {
				return nil, linkDesktopListControlItemsPending("ListItemCollection.TrackViewState")
			}
			// callvirt is a null check, not an IStateManager cast or override slot.
			if err := p.TrackViewState(collection); err != nil {
				return nil, err
			}
		}
	}
	return p.itemsField()
}

// Select the original body only after resolving the virtual Items getter.
func LinkDesktopListControlItemsBaseReader(p LinkDesktopListControlItemsReadonlySteps) func(any) (any, error) {
	return func(control any) (any, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopListControlItems(steps)
	}
}

// The supplied reader is already resolved; a missing reader never implies that
// an unknown subclass inherits the original body. Existing overrides stay intact.
func LinkDesktopListControlItemsStandardRenderSteps(p LinkDesktopStandardListRenderSteps, resolved func(any) (any, error)) LinkDesktopStandardListRenderSteps {
	if p.Items == nil {
		p.Items = resolved
	}
	return p
}

func LinkDesktopListControlItemsSelectionSteps(p LinkDesktopDropDownListSelectionSteps, resolved func(any) (any, error)) LinkDesktopDropDownListSelectionSteps {
	if p.Items == nil {
		p.Items = resolved
	}
	return p
}
