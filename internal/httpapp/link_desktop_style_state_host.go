package httpapp

import (
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// One Style object; shared styles use the actual owning Control's StateBag.
// Raw Unit boxes are deliberately distinct from renderer field views/codecs.
type linkDesktopStyleStateHost struct {
	Bag                    *linkDesktopStateBag
	OwnStateBag            bool
	Marked                 bool
	SetBits                int32
	MarkedBits             int32
	FinalizationSuppressed bool
	Web                    *linkDesktopWebControlStateBinding
}

type linkDesktopStyleUnitBox struct {
	Value render.LinkDesktopStyleUnitValue
}

func newLinkDesktopSharedStyleStateHost(bag *linkDesktopStateBag) *linkDesktopStyleStateHost {
	return &linkDesktopStyleStateHost{Bag: bag, FinalizationSuppressed: true}
}

func newLinkDesktopOwnedStyleStateHost() *linkDesktopStyleStateHost {
	s := newLinkDesktopSharedStyleStateHost(nil)
	s.OwnStateBag = true
	return s
}

func (s *linkDesktopStyleStateHost) viewState() (*linkDesktopStateBag, error) {
	if s == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Style.get_ViewState")
	}
	if s.Bag == nil {
		s.Bag = &linkDesktopStateBag{Tracking: s.Marked}
	}
	return s.Bag, nil
}

func (s *linkDesktopStyleStateHost) track() error {
	if s == nil {
		return linkDesktopStateFailure("NullReferenceException", "Style.TrackViewState")
	}
	if s.OwnStateBag {
		bag, err := s.viewState()
		if err != nil {
			return err
		}
		bag.Tracking = true
	}
	s.Marked = true
	return nil
}

func (s *linkDesktopStyleStateHost) setBit(mask int32) error {
	if s == nil {
		return linkDesktopStateFailure("NullReferenceException", "Style.SetBit")
	}
	s.SetBits |= mask
	if s.Marked {
		s.MarkedBits |= mask
	}
	return nil
}

func (s *linkDesktopStyleStateHost) load(saved any) error {
	if s == nil {
		return linkDesktopStateFailure("NullReferenceException", "Style.LoadViewState")
	}
	if !linkDesktopControlStateNull(saved) && s.OwnStateBag {
		bag, err := s.viewState()
		if err != nil {
			return err
		}
		if err := bag.load(saved); err != nil {
			return err
		}
	}
	if s.Bag == nil {
		return nil
	}
	bag, err := s.viewState()
	if err != nil {
		return err
	}
	value, err := bag.get(legacy.TextFromString("_!SB"))
	if err != nil || linkDesktopControlStateNull(value) {
		return err
	}
	bits, ok := value.(int32)
	if !ok {
		return linkDesktopStateFailure("InvalidCastException", "Style._!SB unbox Int32")
	}
	s.MarkedBits = bits
	s.SetBits |= s.MarkedBits
	return nil
}

func (s *linkDesktopStyleStateHost) save() (any, error) {
	if s == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Style.SaveViewState")
	}
	if s.Bag == nil {
		return nil, nil
	}
	if s.MarkedBits != 0 {
		bag, err := s.viewState()
		if err != nil {
			return nil, err
		}
		if _, err := bag.add(legacy.TextFromString("_!SB"), s.MarkedBits); err != nil {
			return nil, err
		}
	}
	if !s.OwnStateBag {
		return nil, nil
	}
	bag, err := s.viewState()
	if err != nil {
		return nil, err
	}
	return bag.save(), nil
}

func (s *linkDesktopStyleStateHost) setWidth(value render.LinkDesktopStyleUnitValue) error {
	if s == nil {
		return linkDesktopStateFailure("NullReferenceException", "Style.set_Width")
	}
	// bge.un accepts NaN. The failure precedes ViewState allocation/bit mutation.
	if value.Value < 0 {
		return linkDesktopStateFailure("ArgumentOutOfRangeException", "value: Style_InvalidWidth")
	}
	bag, err := s.viewState()
	if err != nil {
		return err
	}
	if _, err := bag.add(legacy.TextFromString("Width"), &linkDesktopStyleUnitBox{Value: value}); err != nil {
		return err
	}
	return s.setBit(256)
}

func linkDesktopStylePixelUnit(value int32) (render.LinkDesktopStyleUnitValue, error) {
	if value < -32768 || value > 32767 {
		return render.LinkDesktopStyleUnitValue{}, linkDesktopStateFailure("ArgumentOutOfRangeException", "value: Unit value range")
	}
	return render.LinkDesktopStyleUnitValue{Type: 1, Value: float64(value)}, nil
}

func linkDesktopStyleExactReceiver(value any) (*linkDesktopStyleStateHost, error) {
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "Style receiver")
	}
	s, ok := value.(*linkDesktopStyleStateHost)
	if !ok {
		return nil, linkDesktopStateObjectPending("exact original Style runtime type")
	}
	return s, nil
}

func linkDesktopStyleReadonlyHostSteps() render.LinkDesktopStyleReadonlySteps {
	return render.LinkDesktopStyleReadonlySteps{
		SetBits: func(value any) (int32, error) {
			s, err := linkDesktopStyleExactReceiver(value)
			if err != nil {
				return 0, err
			}
			return s.SetBits, nil
		},
		ViewState: func(value any) (any, error) {
			s, err := linkDesktopStyleExactReceiver(value)
			if err != nil {
				return nil, err
			}
			return s.viewState()
		},
		StateItem: linkDesktopInputStateItem,
		UnitEmpty: func() (any, error) { return render.LinkDesktopStyleUnitValue{}, nil },
		UnboxUnit: func(value any) (any, error) {
			if linkDesktopControlStateNull(value) {
				return nil, linkDesktopStateFailure("NullReferenceException", "unbox Unit")
			}
			box, ok := value.(*linkDesktopStyleUnitBox)
			if !ok {
				return nil, linkDesktopStateFailure("InvalidCastException", "unbox Unit")
			}
			return box.Value, nil
		},
	}
}

// Bind only the original WebControl CreateControlStyle resolution proven for
// TextBox/Button/DropDownList. Derived overrides must supply their own host.
func bindLinkDesktopWebControlStyleHost(b *linkDesktopWebControlStateBinding) error {
	if b == nil {
		return linkDesktopStateObjectPending("WebControl Style host receiver")
	}
	if _, err := b.control(); err != nil {
		return err
	}
	if b.ControlStyleCreatedSlot != nil || b.ControlStyleSlot != nil || b.StyleLoadSlot != nil || b.StyleSaveSlot != nil || b.StyleTrackSlot != nil || !linkDesktopControlStateNull(b.ControlStyle) {
		return linkDesktopStateObjectPending("WebControl Style slots already owned")
	}
	check := func(current *linkDesktopWebControlStateBinding) error {
		if current != b {
			return linkDesktopStateObjectPending("WebControl Style host owner mismatch")
		}
		_, err := current.control()
		return err
	}
	b.ControlStyleCreatedSlot = func(current *linkDesktopWebControlStateBinding) (bool, error) {
		if err := check(current); err != nil {
			return false, err
		}
		return !linkDesktopControlStateNull(current.ControlStyle), nil
	}
	b.StyleLoadSlot = func(value, saved any) error {
		s, err := linkDesktopStyleExactReceiver(value)
		if err != nil {
			return err
		}
		if s.Web != b {
			return linkDesktopStateObjectPending("Style belongs to another WebControl")
		}
		return s.load(saved)
	}
	b.StyleSaveSlot = func(value any) (any, error) {
		s, err := linkDesktopStyleExactReceiver(value)
		if err != nil {
			return nil, err
		}
		if s.Web != b {
			return nil, linkDesktopStateObjectPending("Style belongs to another WebControl")
		}
		return s.save()
	}
	b.StyleTrackSlot = func(value any) error {
		s, err := linkDesktopStyleExactReceiver(value)
		if err != nil {
			return err
		}
		if s.Web != b {
			return linkDesktopStateObjectPending("Style belongs to another WebControl")
		}
		return s.track()
	}
	b.ControlStyleSlot = func(current *linkDesktopWebControlStateBinding) (any, error) {
		if err := check(current); err != nil {
			return nil, err
		}
		if linkDesktopControlStateNull(current.ControlStyle) {
			bag, err := current.viewState()
			if err != nil {
				return nil, err
			}
			s := newLinkDesktopSharedStyleStateHost(bag)
			s.Web = current
			current.ControlStyle = s
			c, err := current.control()
			if err != nil {
				return nil, err
			}
			if c.Flags&2 != 0 {
				if err := current.styleTrack(current.ControlStyle); err != nil {
					return nil, err
				}
			}
			if current.WebControlFlags&1 != 0 {
				current.WebControlFlags &^= 1
				if err := current.styleLoad(current.ControlStyle, nil); err != nil {
					return nil, err
				}
			}
		}
		return current.ControlStyle, nil
	}
	return nil
}

func linkDesktopWebControlStyleHostSetWidth(b *linkDesktopWebControlStateBinding, value render.LinkDesktopStyleUnitValue) error {
	style, err := b.controlStyle()
	if err != nil {
		return err
	}
	s, err := linkDesktopStyleExactReceiver(style)
	if err != nil {
		return err
	}
	return s.setWidth(value)
}

func linkDesktopWebControlStyleHostReadonlySteps(b *linkDesktopWebControlStateBinding) render.LinkDesktopWebControlStyleReadonlySteps {
	return render.LinkDesktopWebControlStyleReadonlyStyleSteps(render.LinkDesktopWebControlStyleReadonlySteps{
		Control: b.Runtime,
		ControlStyleCreated: func(control any) (bool, error) {
			if control != b.Runtime {
				return false, linkDesktopStateObjectPending("WebControl Style readonly owner mismatch")
			}
			return b.controlStyleCreated()
		},
		ControlStyle: func(control any) (any, error) {
			if control != b.Runtime {
				return nil, linkDesktopStateObjectPending("WebControl Style readonly owner mismatch")
			}
			return b.controlStyle()
		},
	}, linkDesktopStyleReadonlyHostSteps())
}
