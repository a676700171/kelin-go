package httpapp

import (
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// These are fields of the SAME WebControl whose inherited Control lives in
// Runtime. Style providers must operate on this binding, not a copied Style.
type linkDesktopWebControlStateBinding struct {
	Runtime                 *linkDesktopControlRuntime
	WebControlFlags         uint32
	AttrState               *linkDesktopStateBag
	ControlStyle            any
	ControlStyleCreatedSlot func(*linkDesktopWebControlStateBinding) (bool, error)
	ControlStyleSlot        func(*linkDesktopWebControlStateBinding) (any, error)
	StyleLoadSlot           func(style, saved any) error
	StyleSaveSlot           func(style any) (any, error)
	StyleTrackSlot          func(style any) error
}

func linkDesktopWebControlRuntimeState(r *linkDesktopControlRuntime, owner *linkDesktopControlRuntimeOwner) (*linkDesktopControlState, error) {
	if r == nil || owner == nil || r.Owner != owner || r.Life == nil || r.Life.Loading == nil ||
		r.Life.Loading.Node == nil || r.Life.Loading.Node.Control == nil || owner.Nodes[r.Life.Loading] != r {
		return nil, linkDesktopStateObjectPending("WebControl same actual Control runtime owner")
	}
	return r.Life.Loading.Node.Control, nil
}

func (b *linkDesktopWebControlStateBinding) control() (*linkDesktopControlState, error) {
	if b == nil || b.Runtime == nil {
		return nil, linkDesktopStateObjectPending("WebControl state binding receiver")
	}
	return linkDesktopWebControlRuntimeState(b.Runtime, b.Runtime.Owner)
}

func (b *linkDesktopWebControlStateBinding) viewState() (*linkDesktopStateBag, error) {
	c, err := b.control()
	if err != nil {
		return nil, err
	}
	return c.viewState()
}

func (b *linkDesktopWebControlStateBinding) controlStyleCreated() (bool, error) {
	if b.ControlStyleCreatedSlot == nil {
		return false, linkDesktopStateObjectPending("WebControl.get_ControlStyleCreated actual field body")
	}
	return b.ControlStyleCreatedSlot(b)
}

func (b *linkDesktopWebControlStateBinding) controlStyle() (any, error) {
	if b.ControlStyleSlot == nil {
		return nil, linkDesktopStateObjectPending("WebControl.get_ControlStyle actual creation/track/load body")
	}
	style, err := b.ControlStyleSlot(b)
	if err != nil || linkDesktopControlStateNull(style) {
		return nil, err
	}
	return style, nil
}

func (b *linkDesktopWebControlStateBinding) styleLoad(style, saved any) error {
	if linkDesktopControlStateNull(style) {
		return linkDesktopStateFailure("NullReferenceException", "Style.LoadViewState receiver")
	}
	if b.StyleLoadSlot == nil {
		return linkDesktopStateObjectPending("actual Style.LoadViewState slot")
	}
	return b.StyleLoadSlot(style, saved)
}

func (b *linkDesktopWebControlStateBinding) styleSave(style any) (any, error) {
	if linkDesktopControlStateNull(style) {
		return nil, linkDesktopStateFailure("NullReferenceException", "Style.SaveViewState receiver")
	}
	if b.StyleSaveSlot == nil {
		return nil, linkDesktopStateObjectPending("actual Style.SaveViewState slot")
	}
	return b.StyleSaveSlot(style)
}

func (b *linkDesktopWebControlStateBinding) styleTrack(style any) error {
	if linkDesktopControlStateNull(style) {
		return linkDesktopStateFailure("NullReferenceException", "Style.TrackViewState receiver")
	}
	if b.StyleTrackSlot == nil {
		return linkDesktopStateObjectPending("actual Style.TrackViewState slot")
	}
	return b.StyleTrackSlot(style)
}

// System.Web WebControl.LoadViewState 06003970: the Enabled/Contains tail runs
// even for null saved state; only the Pair/base/style/attribute prefix is gated.
func (b *linkDesktopWebControlStateBinding) load(saved any) error {
	if _, err := b.control(); err != nil {
		return err
	}
	if !linkDesktopControlStateNull(saved) {
		pair, ok := saved.(*linkDesktopStatePair)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "WebControl.LoadViewState Pair")
		}
		c, err := b.control()
		if err != nil {
			return err
		}
		first := pair.First
		if linkDesktopControlStateNull(first) {
			first = nil
		}
		if err := c.load(first); err != nil {
			return err
		}
		created, err := b.controlStyleCreated()
		if err != nil {
			return err
		}
		loadStyle := created
		if !created {
			bag, err := b.viewState()
			if err != nil {
				return err
			}
			value, err := bag.get(legacy.TextFromString("_!SB"))
			if err != nil {
				return err
			}
			loadStyle = !linkDesktopControlStateNull(value)
		}
		if loadStyle {
			style, err := b.controlStyle()
			if err != nil {
				return err
			}
			if err := b.styleLoad(style, nil); err != nil {
				return err
			}
		} else {
			b.WebControlFlags |= 1
		}
		if !linkDesktopControlStateNull(pair.Second) {
			if b.AttrState == nil {
				b.AttrState = &linkDesktopStateBag{IgnoreCase: true}
				b.AttrState.Tracking = true
			}
			if err := b.AttrState.load(pair.Second); err != nil {
				return err
			}
		}
	}
	bag, err := b.viewState()
	if err != nil {
		return err
	}
	value, err := bag.get(legacy.TextFromString("Enabled"))
	if err != nil {
		return err
	}
	if !linkDesktopControlStateNull(value) {
		enabled, ok := value.(bool)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "WebControl.Enabled unbox Boolean")
		}
		c, err := b.control()
		if err != nil {
			return err
		}
		if enabled {
			c.Flags &^= 524288
		} else {
			c.Flags |= 524288
		}
		b.WebControlFlags |= 2
	}
	for _, attribute := range []struct {
		key  string
		mask uint32
	}{{"AccessKey", 4}, {"TabIndex", 16}, {"ToolTip", 8}} {
		bag, err := b.viewState()
		if err != nil {
			return err
		}
		// IDictionary.Contains tests membership, including a present null item.
		index, err := bag.find(legacy.TextFromString(attribute.key))
		if err != nil {
			return err
		}
		if index >= 0 {
			b.WebControlFlags |= attribute.mask
		}
	}
	return nil
}

// System.Web WebControl.SaveViewState 06003977: Style saves into shared state;
// its return value is popped BEFORE the inherited Control saves that state.
func (b *linkDesktopWebControlStateBinding) save() (any, error) {
	if _, err := b.control(); err != nil {
		return nil, err
	}
	if b.WebControlFlags&2 != 0 {
		bag, err := b.viewState()
		if err != nil {
			return nil, err
		}
		c, err := b.control()
		if err != nil {
			return nil, err
		}
		if _, err := bag.add(legacy.TextFromString("Enabled"), c.Flags&524288 == 0); err != nil {
			return nil, err
		}
	}
	created, err := b.controlStyleCreated()
	if err != nil {
		return nil, err
	}
	if created {
		style, err := b.controlStyle()
		if err != nil {
			return nil, err
		}
		if _, err := b.styleSave(style); err != nil {
			return nil, err
		}
	}
	c, err := b.control()
	if err != nil {
		return nil, err
	}
	first, err := c.save()
	if err != nil {
		return nil, err
	}
	var second any
	if b.AttrState != nil {
		second = b.AttrState.save()
	}
	if linkDesktopControlStateNull(first) && linkDesktopControlStateNull(second) {
		return nil, nil
	}
	return &linkDesktopStatePair{First: first, Second: second}, nil
}

// System.Web WebControl.TrackViewState 06003971 preserves partial mutation on
// failure: inherited Control is already tracking if a later Style call fails.
func (b *linkDesktopWebControlStateBinding) track() error {
	c, err := b.control()
	if err != nil {
		return err
	}
	c.track()
	created, err := b.controlStyleCreated()
	if err != nil {
		return err
	}
	if created {
		style, err := b.controlStyle()
		if err != nil {
			return err
		}
		if err := b.styleTrack(style); err != nil {
			return err
		}
	}
	if b.AttrState != nil {
		b.AttrState.Tracking = true
	}
	return nil
}

// A's nonvirtual IsEnabled reads raw Control.flags on ALL ancestors, without a
// WebControl cast or virtual Enabled slot. Preserve each fresh parent lookup.
func (b *linkDesktopWebControlStateBinding) enabledReadonlySteps() render.LinkDesktopWebControlEnabledReadonlySteps {
	return render.LinkDesktopWebControlEnabledReadonlySteps{
		Control: b.Runtime,
		ControlFlag: func(value any, mask int32) (bool, error) {
			r, ok := value.(*linkDesktopControlRuntime)
			if !ok {
				return false, linkDesktopStateObjectPending("Enabled raw Control receiver identity")
			}
			c, err := linkDesktopWebControlRuntimeState(r, b.Runtime.Owner)
			if err != nil {
				return false, err
			}
			return c.Flags&uint32(mask) != 0, nil
		},
		Parent: func(value any) (any, error) {
			r, ok := value.(*linkDesktopControlRuntime)
			if !ok {
				return nil, linkDesktopStateObjectPending("IsEnabled parent Control receiver identity")
			}
			if _, err := linkDesktopWebControlRuntimeState(r, b.Runtime.Owner); err != nil {
				return nil, err
			}
			parent, err := r.Life.Loading.parent()
			if err != nil || parent == nil {
				return nil, err
			}
			return r.Owner.binding(parent)
		},
	}
}

func (b *linkDesktopWebControlStateBinding) enabled() (bool, error) {
	if _, err := b.control(); err != nil {
		return false, err
	}
	return render.ReadLinkDesktopWebControlEnabled(b.enabledReadonlySteps())
}

func (b *linkDesktopWebControlStateBinding) isEnabled() (bool, error) {
	if _, err := b.control(); err != nil {
		return false, err
	}
	return render.ReadLinkDesktopWebControlIsEnabled(b.enabledReadonlySteps())
}
