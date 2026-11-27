package httpapp

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These boxes carry actual Color value fields, not wire nodes or HTML colors.
// Unit/string parsing, other enum boxes and formatter codecs remain separate.
type linkDesktopFreeTextBoxColorBox struct {
	Value auth.LinkDesktopFreeTextBoxToolbarColor
}

type linkDesktopFreeTextBoxColorAddress struct {
	Box *linkDesktopFreeTextBoxColorBox
}

func linkDesktopFreeTextBoxColorCopy(value auth.LinkDesktopFreeTextBoxToolbarColor) auth.LinkDesktopFreeTextBoxToolbarColor {
	value.Name = slices.Clone(value.Name)
	return value
}

func bindLinkDesktopFreeTextBoxColorValues(p auth.LinkDesktopFreeTextBoxConfigurationSteps) auth.LinkDesktopFreeTextBoxConfigurationSteps {
	box, unbox, read := p.Box, p.Unbox, p.ReadUnboxed
	p.Box = func(value auth.LinkDesktopFreeTextBoxConfigurationValue) (any, error) {
		if value.Type == "System.Drawing.Color" {
			return &linkDesktopFreeTextBoxColorBox{Value: linkDesktopFreeTextBoxColorCopy(value.Color)}, nil
		}
		if box == nil {
			return nil, linkDesktopStateObjectPending("box " + value.Type)
		}
		return box(value)
	}
	p.Unbox = func(value any, name string) (any, error) {
		if name != "System.Drawing.Color" {
			if unbox == nil {
				return nil, linkDesktopStateObjectPending("unbox " + name)
			}
			return unbox(value, name)
		}
		if linkDesktopControlStateNull(value) {
			return nil, linkDesktopStateFailure("NullReferenceException", "unbox Color")
		}
		color, ok := value.(*linkDesktopFreeTextBoxColorBox)
		if !ok {
			return nil, linkDesktopStateFailure("InvalidCastException", "unbox Color")
		}
		return &linkDesktopFreeTextBoxColorAddress{Box: color}, nil
	}
	p.ReadUnboxed = func(value any, opcode, name string) (auth.LinkDesktopFreeTextBoxConfigurationValue, error) {
		if name != "System.Drawing.Color" {
			if read == nil {
				return auth.LinkDesktopFreeTextBoxConfigurationValue{}, linkDesktopStateObjectPending("ldobj " + name)
			}
			return read(value, opcode, name)
		}
		result := auth.LinkDesktopFreeTextBoxConfigurationValue{Type: name}
		address, ok := value.(*linkDesktopFreeTextBoxColorAddress)
		if !ok || address == nil || address.Box == nil || opcode != "ldobj" {
			return result, linkDesktopStateObjectPending("Color unbox address/ldobj identity")
		}
		result.Color = linkDesktopFreeTextBoxColorCopy(address.Box.Value)
		return result, nil
	}
	return p
}

type linkDesktopFreeTextBoxStyleContext struct {
	Kind  string
	Style *auth.LinkDesktopFreeTextBoxDerivedStyle
}

// One persistent style owner per actual registered FTB. Each derived object
// contains its own lazy base Style bag, never the parent Control's StateBag.
type linkDesktopFreeTextBoxStyleBinding struct {
	Bridge   *linkDesktopAddUserControlBridge
	Binding  *linkDesktopFreeTextBoxStateBinding
	Runtime  *linkDesktopControlRuntime
	Owner    *auth.LinkDesktopFreeTextBoxStyleOwner
	Styles   auth.LinkDesktopFreeTextBoxStylesSteps
	Contexts map[*linkDesktopStyleStateHost]*linkDesktopFreeTextBoxStyleContext
}

func newLinkDesktopFreeTextBoxStyleBinding(bridge *linkDesktopAddUserControlBridge) (*linkDesktopFreeTextBoxStyleBinding, error) {
	if bridge == nil || bridge.Editor == nil {
		return nil, linkDesktopStateObjectPending("FTB Style same-Page bridge")
	}
	binding, err := bridge.editor(bridge.Editor)
	if err != nil {
		return nil, err
	}
	runtime := bridge.Editor
	pageValue, err := runtime.Life.page()
	if err != nil {
		return nil, err
	}
	page, err := linkDesktopInputDispatchPage(bridge.Page.Owner, pageValue)
	if err != nil {
		return nil, err
	}
	if page != bridge.Page || runtime.Life.Track != nil || runtime.Life.Loading.LoadSelf != nil || runtime.Life.Loading.Node.SaveSelf != nil {
		return nil, linkDesktopStateObjectPending("FTB Style Page mismatch or lifecycle slots already owned")
	}
	h := &linkDesktopFreeTextBoxStyleBinding{
		Bridge: bridge, Binding: binding, Runtime: runtime,
		Owner:    &auth.LinkDesktopFreeTextBoxStyleOwner{},
		Contexts: make(map[*linkDesktopStyleStateHost]*linkDesktopFreeTextBoxStyleContext),
	}
	configuration := bindLinkDesktopFreeTextBoxColorValues(binding.Configuration)
	h.Styles = auth.LinkDesktopFreeTextBoxStylesSteps{
		Configuration: configuration,
		NewBaseStyle: func(kind string) (any, error) {
			if _, err := h.control(); err != nil {
				return nil, err
			}
			if kind != "ScrollbarStyle" && kind != "ToolbarButtonStyle" {
				return nil, linkDesktopStateObjectPending("FTB original derived Style type " + kind)
			}
			s := newLinkDesktopOwnedStyleStateHost()
			h.Contexts[s] = &linkDesktopFreeTextBoxStyleContext{Kind: kind}
			return s, nil
		},
		StyleViewState: func(style *auth.LinkDesktopFreeTextBoxDerivedStyle) (any, error) {
			s, err := h.context(style)
			if err != nil {
				return nil, err
			}
			bag, err := s.viewState()
			if bag == nil {
				return nil, err
			}
			return bag, err
		},
		IsTrackingViewState: func() (bool, error) {
			c, err := h.control()
			if err != nil {
				return false, err
			}
			return c.Flags&2 != 0, nil
		},
		TrackViewState: func(style *auth.LinkDesktopFreeTextBoxDerivedStyle) error {
			s, err := h.context(style)
			if err != nil {
				return err
			}
			return s.track()
		},
		SetBaseBorderColor: func(style *auth.LinkDesktopFreeTextBoxDerivedStyle, value auth.LinkDesktopFreeTextBoxToolbarColor) error {
			s, err := h.context(style)
			if err != nil {
				return err
			}
			bag, err := s.viewState()
			if err != nil {
				return err
			}
			boxed, err := configuration.Box(auth.LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color", Color: value})
			if err != nil {
				return err
			}
			if _, err := bag.add(legacy.TextFromString("BorderColor"), boxed); err != nil {
				return err
			}
			return s.setBit(16)
		},
	}
	binding.Configuration = configuration
	runtime.Life.Track = h.track
	runtime.Life.Loading.LoadSelf = h.load
	runtime.Life.Loading.Node.SaveSelf = h.save
	return h, nil
}

func (h *linkDesktopFreeTextBoxStyleBinding) control() (*linkDesktopControlState, error) {
	if h == nil || h.Bridge == nil || h.Runtime == nil || h.Runtime != h.Bridge.Editor || h.Owner == nil {
		return nil, linkDesktopStateObjectPending("FTB persistent Style owner")
	}
	binding, err := h.Bridge.editor(h.Runtime)
	if err != nil {
		return nil, err
	}
	if binding != h.Binding {
		return nil, linkDesktopStateObjectPending("FTB Style control binding replaced")
	}
	return binding.Control, nil
}

func (h *linkDesktopFreeTextBoxStyleBinding) context(style *auth.LinkDesktopFreeTextBoxDerivedStyle) (*linkDesktopStyleStateHost, error) {
	if _, err := h.control(); err != nil {
		return nil, err
	}
	if style == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "FTB derived Style receiver")
	}
	s, ok := style.Context.(*linkDesktopStyleStateHost)
	if !ok || s == nil || !s.OwnStateBag || s.Web != nil {
		return nil, linkDesktopStateObjectPending("FTB derived Style own base context")
	}
	context := h.Contexts[s]
	if context == nil || context.Kind != style.Kind || (context.Style != nil && context.Style != style) {
		return nil, linkDesktopStateObjectPending("FTB derived Style belongs to another owner/type")
	}
	context.Style = style
	return s, nil
}

// FTB declares no TrackViewState override. Base Control tracking does NOT
// track previously cached Styles; only a newly created cached getter does so.
func (h *linkDesktopFreeTextBoxStyleBinding) track() error {
	c, err := h.control()
	if err != nil {
		return err
	}
	c.track()
	return nil
}

func (h *linkDesktopFreeTextBoxStyleBinding) lifecycle() (auth.LinkDesktopFreeTextBoxLifecycleSteps, error) {
	c, err := h.control()
	if err != nil {
		return auth.LinkDesktopFreeTextBoxLifecycleSteps{}, err
	}
	p := bindLinkDesktopFreeTextBoxState(auth.LinkDesktopFreeTextBoxLifecycleSteps{
		Control: h.Runtime, Configuration: h.Binding.Configuration, Styles: h.Styles,
	}, c)
	p.SaveStyleViewState = func(style *auth.LinkDesktopFreeTextBoxDerivedStyle) (any, error) {
		s, err := h.context(style)
		if err != nil {
			return nil, err
		}
		return s.save()
	}
	p.LoadStyleViewState = func(style *auth.LinkDesktopFreeTextBoxDerivedStyle, saved any) error {
		s, err := h.context(style)
		if err != nil {
			return err
		}
		return s.load(saved)
	}
	return p, nil
}

func (h *linkDesktopFreeTextBoxStyleBinding) save() (any, error) {
	p, err := h.lifecycle()
	if err != nil {
		return nil, err
	}
	return auth.LinkDesktopFreeTextBoxSaveViewState(p, h.Owner)
}

func (h *linkDesktopFreeTextBoxStyleBinding) load(saved any) error {
	p, err := h.lifecycle()
	if err != nil {
		return err
	}
	return auth.LinkDesktopFreeTextBoxLoadViewState(p, h.Owner, saved)
}
