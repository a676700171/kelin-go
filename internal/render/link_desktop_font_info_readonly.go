package render

import "kelin-go/internal/legacy"

// Adapters read the same runtime FontInfo/Style/StateBag objects; they do not
// create replacement state. Arrays keep their CLR identity until a view is asked
// for explicitly. Exact casts/unboxes and static field initialization are host.
type LinkDesktopFontInfoReadonlySteps struct {
	Font                        any
	Owner                       func(font any) (any, error)
	IsSet                       func(style any, mask int32) (bool, error)
	ViewState                   func(style any) (any, error)
	StateItem                   func(state any, key legacy.Text) (any, error)
	UnboxBoolean                func(value any) (bool, error)
	CastStringArray             func(value any) (any, error)
	NewStringArray              func(length int32) (any, error)
	StringArrayLength           func(array any) (int32, error)
	StringArrayItem             func(array any, index int32) (legacy.Text, error)
	UnboxFontUnit               func(value any) (LinkDesktopStyleFontUnitValue, error)
	FontUnitEmpty               func() (LinkDesktopStyleFontUnitValue, error)
	InvariantCulture            func() (any, error)
	FontUnitToStringWithCulture func(value LinkDesktopStyleFontUnitValue, culture any) (legacy.Text, error)
}

func linkDesktopFontInfoReadonlyPending(stage string) error {
	return linkDesktopStandardControlPending("FontInfo readonly " + stage)
}

func ReadLinkDesktopFontInfoOwner(p LinkDesktopFontInfoReadonlySteps) (any, error) {
	if p.Owner == nil {
		return nil, linkDesktopFontInfoReadonlyPending("ldfld owner")
	}
	return p.Owner(p.Font)
}

func (p LinkDesktopFontInfoReadonlySteps) isSet(mask int32) (bool, error) {
	owner, err := ReadLinkDesktopFontInfoOwner(p)
	if err != nil {
		return false, err
	}
	if p.IsSet == nil {
		return false, linkDesktopFontInfoReadonlyPending("Style.IsSet")
	}
	return p.IsSet(owner, mask)
}

// Every taken branch performs another raw owner read, even if IsSet changed it.
func (p LinkDesktopFontInfoReadonlySteps) stateItem(key string) (any, error) {
	owner, err := ReadLinkDesktopFontInfoOwner(p)
	if err != nil {
		return nil, err
	}
	if p.ViewState == nil {
		return nil, linkDesktopFontInfoReadonlyPending("Style.get_ViewState")
	}
	state, err := p.ViewState(owner)
	if err != nil {
		return nil, err
	}
	if p.StateItem == nil {
		return nil, linkDesktopFontInfoReadonlyPending("StateBag.get_Item")
	}
	return p.StateItem(state, legacy.TextFromString(key))
}

func (p LinkDesktopFontInfoReadonlySteps) boolean(mask int32, key string) (bool, error) {
	set, err := p.isSet(mask)
	if err != nil || !set {
		return false, err
	}
	value, err := p.stateItem(key)
	if err != nil {
		return false, err
	}
	if p.UnboxBoolean == nil {
		return false, linkDesktopFontInfoReadonlyPending("unbox.any System.Boolean")
	}
	return p.UnboxBoolean(value)
}

func ReadLinkDesktopFontInfoBold(p LinkDesktopFontInfoReadonlySteps) (bool, error) {
	return p.boolean(2048, "Font_Bold")
}
func ReadLinkDesktopFontInfoItalic(p LinkDesktopFontInfoReadonlySteps) (bool, error) {
	return p.boolean(4096, "Font_Italic")
}
func ReadLinkDesktopFontInfoUnderline(p LinkDesktopFontInfoReadonlySteps) (bool, error) {
	return p.boolean(8192, "Font_Underline")
}
func ReadLinkDesktopFontInfoOverline(p LinkDesktopFontInfoReadonlySteps) (bool, error) {
	return p.boolean(16384, "Font_Overline")
}
func ReadLinkDesktopFontInfoStrikeout(p LinkDesktopFontInfoReadonlySteps) (bool, error) {
	return p.boolean(32768, "Font_Strikeout")
}

// This dispatcher binds Style's existing property callback; it is not a CLR API.
func ReadLinkDesktopFontInfoBoolean(p LinkDesktopFontInfoReadonlySteps, property string) (bool, error) {
	switch property {
	case "Bold":
		return ReadLinkDesktopFontInfoBold(p)
	case "Italic":
		return ReadLinkDesktopFontInfoItalic(p)
	case "Underline":
		return ReadLinkDesktopFontInfoUnderline(p)
	case "Overline":
		return ReadLinkDesktopFontInfoOverline(p)
	case "Strikeout":
		return ReadLinkDesktopFontInfoStrikeout(p)
	default:
		return false, linkDesktopFontInfoReadonlyPending("unobserved Boolean property " + property)
	}
}

func ReadLinkDesktopFontInfoNames(p LinkDesktopFontInfoReadonlySteps) (any, error) {
	set, err := p.isSet(512)
	if err != nil {
		return nil, err
	}
	if set {
		value, err := p.stateItem("Font_Names")
		if err != nil {
			return nil, err
		}
		if p.CastStringArray == nil {
			return nil, linkDesktopFontInfoReadonlyPending("castclass System.String[]")
		}
		array, err := p.CastStringArray(value)
		if err != nil {
			return nil, err
		}
		if array != nil {
			return array, nil
		}
	}
	if p.NewStringArray == nil {
		return nil, linkDesktopFontInfoReadonlyPending("newarr System.String[0]")
	}
	return p.NewStringArray(0)
}

func ReadLinkDesktopFontInfoName(p LinkDesktopFontInfoReadonlySteps) (legacy.Text, error) {
	array, err := ReadLinkDesktopFontInfoNames(p)
	if err != nil {
		return nil, err
	}
	if p.StringArrayLength == nil {
		return nil, linkDesktopFontInfoReadonlyPending("ldlen String[] / conv.i4")
	}
	length, err := p.StringArrayLength(array)
	if err != nil {
		return nil, err
	}
	if length <= 0 {
		return legacy.Text{}, nil
	}
	if p.StringArrayItem == nil {
		return nil, linkDesktopFontInfoReadonlyPending("ldelem.ref String[]")
	}
	return p.StringArrayItem(array, 0)
}

func ReadLinkDesktopFontInfoSize(p LinkDesktopFontInfoReadonlySteps) (LinkDesktopStyleFontUnitValue, error) {
	set, err := p.isSet(1024)
	if err != nil {
		return LinkDesktopStyleFontUnitValue{}, err
	}
	if set {
		value, err := p.stateItem("Font_Size")
		if err != nil {
			return LinkDesktopStyleFontUnitValue{}, err
		}
		if p.UnboxFontUnit == nil {
			return LinkDesktopStyleFontUnitValue{}, linkDesktopFontInfoReadonlyPending("unbox.any FontUnit")
		}
		return p.UnboxFontUnit(value)
	}
	if p.FontUnitEmpty == nil {
		return LinkDesktopStyleFontUnitValue{}, linkDesktopFontInfoReadonlyPending("ldsfld FontUnit.Empty")
	}
	return p.FontUnitEmpty()
}

// Original ToString62: Name is read even for empty/null size text, before Length.
func FormatLinkDesktopFontInfo(p LinkDesktopFontInfoReadonlySteps) (legacy.Text, error) {
	size, err := ReadLinkDesktopFontInfoSize(p)
	if err != nil {
		return nil, err
	}
	if p.InvariantCulture == nil {
		return nil, linkDesktopFontInfoReadonlyPending("CultureInfo.InvariantCulture")
	}
	culture, err := p.InvariantCulture()
	if err != nil {
		return nil, err
	}
	if p.FontUnitToStringWithCulture == nil {
		return nil, linkDesktopFontInfoReadonlyPending("FontUnit.ToString(CultureInfo)")
	}
	sizeText, err := p.FontUnitToStringWithCulture(size, culture)
	if err != nil {
		return nil, err
	}
	name, err := ReadLinkDesktopFontInfoName(p)
	if err != nil {
		return nil, err
	}
	if sizeText == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if len(sizeText) == 0 {
		return name, nil
	}
	if name == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if len(name) == 0 {
		return sizeText, nil
	}
	return linkDesktopHtmlWriterConcat(linkDesktopHtmlWriterConcat(name, legacy.TextFromString(", ")), sizeText), nil
}

// Only the formatting callback is replaced. Unboxing, Empty and cultures remain
// owned by the caller; this binding does not simulate a CLR static initializer.
func LinkDesktopFontInfoValueFormatSteps(p LinkDesktopFontInfoReadonlySteps, h LinkDesktopStyleValueFormatHost) LinkDesktopFontInfoReadonlySteps {
	p.FontUnitToStringWithCulture = func(value LinkDesktopStyleFontUnitValue, culture any) (legacy.Text, error) {
		return FormatLinkDesktopStyleFontUnitWithCulture(value, culture, h)
	}
	return p
}

// Reuse the existing Style field/state adapters, forwarding the freshly read
// owner instead of s.Style. Style.IsSet15 is exactly (setBits & mask) != 0.
func LinkDesktopFontInfoStyleStateSteps(p LinkDesktopFontInfoReadonlySteps, s LinkDesktopStyleRenderSteps) LinkDesktopFontInfoReadonlySteps {
	p.IsSet = func(owner any, mask int32) (bool, error) {
		if s.SetBits == nil {
			return false, linkDesktopFontInfoReadonlyPending("ldfld Style.setBits")
		}
		bits, err := s.SetBits(owner)
		if err != nil {
			return false, err
		}
		return bits&mask != 0, nil
	}
	p.ViewState = s.ViewState
	p.StateItem = s.StateItem
	return p
}

// The supplied array view must alias live elements, not clone them. Only these
// three FontInfo callbacks are replaced; all other Style adapters are preserved.
func LinkDesktopFontInfoStyleRenderSteps(p LinkDesktopStyleRenderSteps, f LinkDesktopFontInfoReadonlySteps, arrayView func(any) ([]legacy.Text, error)) LinkDesktopStyleRenderSteps {
	p.FontNames = func(font any) ([]legacy.Text, error) {
		steps := f
		steps.Font = font
		array, err := ReadLinkDesktopFontInfoNames(steps)
		if err != nil {
			return nil, err
		}
		if arrayView == nil {
			return nil, linkDesktopFontInfoReadonlyPending("live String[] view for Style")
		}
		return arrayView(array)
	}
	p.FontSize = func(font any) (any, error) {
		steps := f
		steps.Font = font
		size, err := ReadLinkDesktopFontInfoSize(steps)
		if err != nil {
			return nil, err
		}
		return size, nil // Raw value-field view, not a CLR box or serialization token.
	}
	p.FontBoolean = func(font any, property string) (bool, error) {
		steps := f
		steps.Font = font
		return ReadLinkDesktopFontInfoBoolean(steps, property)
	}
	return p
}
