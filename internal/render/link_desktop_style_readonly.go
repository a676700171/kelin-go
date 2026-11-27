package render

import "kelin-go/internal/legacy"

// The host reads the same Style fields/state and performs exact CLR unboxing,
// Unit.Empty initialization, FontInfo construction and owner-field storage.
// No bit mutation, replacement StateBag, Track/Load/Save or HTTP is here.
type LinkDesktopStyleReadonlySteps struct {
	Style                   any
	SetBits                 func(style any) (int32, error)
	RegisteredCssClassField func(style any) (legacy.Text, error)
	StringLength            func(value legacy.Text) (int32, error)
	ViewState               func(style any) (any, error)
	StateItem               func(state any, key legacy.Text) (any, error)
	UnboxUnit               func(value any) (any, error)
	UnitEmpty               func() (any, error)
	UnboxBorderStyle        func(value any) (int32, error)
	FontField               func(style any) (any, error)
	NewFontInfo             func(style any) (any, error)
	StoreFont               func(style, font any) error
}

func linkDesktopStyleReadonlyPending(stage string) error {
	return linkDesktopStandardControlPending("Style readonly " + stage)
}
func (p LinkDesktopStyleReadonlySteps) bits() (int32, error) {
	if p.SetBits == nil {
		return 0, linkDesktopStyleReadonlyPending("ldfld setBits")
	}
	return p.SetBits(p.Style)
}
func (p LinkDesktopStyleReadonlySteps) item(key string) (any, error) {
	if p.ViewState == nil {
		return nil, linkDesktopStyleReadonlyPending("nonvirtual Style.get_ViewState")
	}
	state, err := p.ViewState(p.Style)
	if err != nil {
		return nil, err
	}
	if p.StateItem == nil {
		return nil, linkDesktopStyleReadonlyPending("StateBag.get_Item")
	}
	return p.StateItem(state, legacy.TextFromString(key))
}

// Style.IsEmpty RVA1123793/25 bytes tests ALL setBits first. Only zero calls
// the existing public RegisteredCssClass getter and then String.Length == 0.
func ReadLinkDesktopStyleIsEmpty(p LinkDesktopStyleReadonlySteps) (bool, error) {
	bits, err := p.bits()
	if err != nil || bits != 0 {
		return false, err
	}
	class, err := ReadLinkDesktopHtmlHeadRegisteredCssClass(LinkDesktopHtmlHeadStylesheetRenderSteps{
		RegisteredCssClassField: p.RegisteredCssClassField,
	}, p.Style)
	if err != nil {
		return false, err
	}
	if p.StringLength == nil {
		return false, linkDesktopStyleReadonlyPending("String.get_Length")
	}
	length, err := p.StringLength(class)
	return length == 0, err
}

// BorderWidth38/Height41/Width41: unset loads original Unit.Empty; set reads
// ViewState/item and unboxes even null/wrong-type values, with no fallback.
func ReadLinkDesktopStyleUnit(p LinkDesktopStyleReadonlySteps, property string) (any, error) {
	var mask int32
	switch property {
	case "BorderWidth":
		mask = 32
	case "Height":
		mask = 128
	case "Width":
		mask = 256
	default:
		return nil, linkDesktopStyleReadonlyPending("unobserved Unit property " + property)
	}
	bits, err := p.bits()
	if err != nil {
		return nil, err
	}
	if bits&mask == 0 {
		if p.UnitEmpty == nil {
			return nil, linkDesktopStyleReadonlyPending("ldsfld Unit.Empty")
		}
		return p.UnitEmpty()
	}
	value, err := p.item(property)
	if err != nil {
		return nil, err
	}
	if p.UnboxUnit == nil {
		return nil, linkDesktopStyleReadonlyPending("unbox.any Unit")
	}
	return p.UnboxUnit(value)
}

// BorderStyle RVA1123392/34 bytes returns zero only for an unset bit. A set
// property always uses the exact enum unbox, including unknown enum values.
func ReadLinkDesktopStyleBorderStyle(p LinkDesktopStyleReadonlySteps) (int32, error) {
	bits, err := p.bits()
	if err != nil || bits&64 == 0 {
		return 0, err
	}
	value, err := p.item("BorderStyle")
	if err != nil {
		return 0, err
	}
	if p.UnboxBorderStyle == nil {
		return 0, linkDesktopStyleReadonlyPending("unbox.any BorderStyle")
	}
	return p.UnboxBorderStyle(value)
}

// Font RVA1123566/27 bytes: gate field, optional new FontInfo(this)/store, then
// fresh field return. No ViewState/bits/Track calls and no cached local return.
func ReadLinkDesktopStyleFont(p LinkDesktopStyleReadonlySteps) (any, error) {
	if p.FontField == nil {
		return nil, linkDesktopStyleReadonlyPending("ldfld fontInfo")
	}
	font, err := p.FontField(p.Style)
	if err != nil {
		return nil, err
	}
	if font == nil {
		if p.NewFontInfo == nil {
			return nil, linkDesktopStyleReadonlyPending("new FontInfo(this)")
		}
		font, err = p.NewFontInfo(p.Style)
		if err != nil {
			return nil, err
		}
		if p.StoreFont == nil {
			return nil, linkDesktopStyleReadonlyPending("stfld fontInfo")
		}
		if err := p.StoreFont(p.Style, font); err != nil {
			return nil, err
		}
	}
	return p.FontField(p.Style)
}

// Share raw read adapters with the existing renderer; do not bind recursive
// property getters as raw fields or replace an explicitly supplied provider.
func LinkDesktopStyleReadonlyStateSteps(p LinkDesktopStyleReadonlySteps, h LinkDesktopStyleRenderSteps) LinkDesktopStyleReadonlySteps {
	if p.SetBits == nil {
		p.SetBits = h.SetBits
	}
	if p.ViewState == nil {
		p.ViewState = h.ViewState
	}
	if p.StateItem == nil {
		p.StateItem = h.StateItem
	}
	if p.RegisteredCssClassField == nil {
		p.RegisteredCssClassField = h.RegisteredCssClass
	}
	return p
}

// These three Style getters are nonvirtual. Actual Style filling, raw fields,
// state/casts, writers and all other runtime providers stay unchanged.
func LinkDesktopStyleReadonlyRenderSteps(p LinkDesktopStyleRenderSteps, h LinkDesktopStyleReadonlySteps) LinkDesktopStyleRenderSteps {
	p.BorderStyle = func(style any) (int32, error) {
		steps := h
		steps.Style = style
		return ReadLinkDesktopStyleBorderStyle(steps)
	}
	p.BorderWidth = func(style any) (any, error) {
		steps := h
		steps.Style = style
		return ReadLinkDesktopStyleUnit(steps, "BorderWidth")
	}
	p.Font = func(style any) (any, error) {
		steps := h
		steps.Style = style
		return ReadLinkDesktopStyleFont(steps)
	}
	return p
}

// Style.IsEmpty is virtual. Bind its proved base body only for an absent slot;
// do not overwrite a derived Style object's explicit virtual provider.
func LinkDesktopStyleReadonlyWebControlSteps(p LinkDesktopWebControlRenderSteps, h LinkDesktopStyleReadonlySteps) LinkDesktopWebControlRenderSteps {
	if p.StyleIsEmpty == nil {
		p.StyleIsEmpty = func(style any) (bool, error) {
			steps := h
			steps.Style = style
			return ReadLinkDesktopStyleIsEmpty(steps)
		}
	}
	return p
}
