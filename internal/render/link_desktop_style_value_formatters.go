package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These are raw value-field views, not CLR constructors, boxes, or state codecs.
type LinkDesktopStyleUnitValue = auth.LinkDesktopFreeTextBoxToolbarUnit
type LinkDesktopStyleColorValue = auth.LinkDesktopFreeTextBoxToolbarColor
type LinkDesktopStyleFontUnitValue struct {
	Type  int32
	Value LinkDesktopStyleUnitValue
}

// Numeric conversion/formatting and lazy CLR table/enum operations must be
// supplied by the runtime adapter. No Go strconv or guessed culture fallback.
type LinkDesktopStyleValueFormatHost struct {
	CurrentCulture         func() (any, error)
	ConvI4                 func(float64) (int32, error)
	ConvR4                 func(float64) (float32, error)
	Int32ToString          func(int32, any) (legacy.Text, error)
	SingleToString         func(float32, any) (legacy.Text, error)
	FontSizeEnumFormat     func(int32, legacy.Text) (legacy.Text, error)
	KnownColorToName       func(int32) (legacy.Text, error)
	KnownColorEnumToString func(int32) (legacy.Text, error)
	KnownColorToArgb       func(int32) (int32, error)
	Int64ToStringBase      func(int64, int32) (legacy.Text, error)
	ByteToString           func(uint8, legacy.Text, any) (legacy.Text, error)
}

func linkDesktopStyleValueFormatPending(stage string) error {
	return linkDesktopStandardControlPending("Unit/FontUnit/Color " + stage)
}

func LinkDesktopStyleUnitIsEmpty(value LinkDesktopStyleUnitValue) bool {
	return value.Type == 0
}
func LinkDesktopStyleUnitType(value LinkDesktopStyleUnitValue) int32 {
	if LinkDesktopStyleUnitIsEmpty(value) {
		return 1
	}
	return value.Type
}
func LinkDesktopStyleUnitNumber(value LinkDesktopStyleUnitValue) float64 {
	return value.Value
}
func LinkDesktopStyleUnitSuffix(unitType int32) legacy.Text {
	switch unitType {
	case 1:
		return legacy.TextFromString("px")
	case 2:
		return legacy.TextFromString("pt")
	case 3:
		return legacy.TextFromString("pc")
	case 4:
		return legacy.TextFromString("in")
	case 5:
		return legacy.TextFromString("mm")
	case 6:
		return legacy.TextFromString("cm")
	case 7:
		return legacy.TextFromString("%")
	case 8:
		return legacy.TextFromString("em")
	case 9:
		return legacy.TextFromString("ex")
	default:
		return legacy.Text{}
	}
}

// The no-argument overload obtains CurrentCulture even for an empty value.
func FormatLinkDesktopStyleUnit(value LinkDesktopStyleUnitValue, h LinkDesktopStyleValueFormatHost) (legacy.Text, error) {
	if h.CurrentCulture == nil {
		return nil, linkDesktopStyleValueFormatPending("CultureInfo.CurrentCulture")
	}
	provider, err := h.CurrentCulture()
	if err != nil {
		return nil, err
	}
	return FormatLinkDesktopStyleUnitWithProvider(value, provider, h)
}
func FormatLinkDesktopStyleUnitWithCulture(value LinkDesktopStyleUnitValue, culture any, h LinkDesktopStyleValueFormatHost) (legacy.Text, error) {
	return FormatLinkDesktopStyleUnitWithProvider(value, culture, h)
}

// The original reads the raw type, not get_Type's empty-to-Pixel default.
// Pixel uses conv.i4/Int32; every other nonempty type uses conv.r4/Single.
func FormatLinkDesktopStyleUnitWithProvider(value LinkDesktopStyleUnitValue, provider any, h LinkDesktopStyleValueFormatHost) (legacy.Text, error) {
	if LinkDesktopStyleUnitIsEmpty(value) {
		return legacy.Text{}, nil
	}
	var text legacy.Text
	var err error
	if value.Type == 1 {
		if h.ConvI4 == nil {
			return nil, linkDesktopStyleValueFormatPending("conv.i4")
		}
		number, conversionErr := h.ConvI4(value.Value)
		if conversionErr != nil {
			return nil, conversionErr
		}
		if h.Int32ToString == nil {
			return nil, linkDesktopStyleValueFormatPending("Int32.ToString(provider)")
		}
		text, err = h.Int32ToString(number, provider)
	} else {
		if h.ConvR4 == nil {
			return nil, linkDesktopStyleValueFormatPending("conv.r4")
		}
		number, conversionErr := h.ConvR4(value.Value)
		if conversionErr != nil {
			return nil, conversionErr
		}
		if h.SingleToString == nil {
			return nil, linkDesktopStyleValueFormatPending("Single.ToString(provider)")
		}
		text, err = h.SingleToString(number, provider)
	}
	if err != nil {
		return nil, err
	}
	return linkDesktopHtmlWriterConcat(text, LinkDesktopStyleUnitSuffix(value.Type)), nil
}

func LinkDesktopStyleFontUnitIsEmpty(value LinkDesktopStyleFontUnitValue) bool {
	return value.Type == 0
}
func LinkDesktopStyleFontUnitType(value LinkDesktopStyleFontUnitValue) int32 {
	return value.Type
}
func LinkDesktopStyleFontUnitUnit(value LinkDesktopStyleFontUnitValue) LinkDesktopStyleUnitValue {
	return value.Value
}
func FormatLinkDesktopStyleFontUnit(value LinkDesktopStyleFontUnitValue, h LinkDesktopStyleValueFormatHost) (legacy.Text, error) {
	if h.CurrentCulture == nil {
		return nil, linkDesktopStyleValueFormatPending("CultureInfo.CurrentCulture")
	}
	provider, err := h.CurrentCulture()
	if err != nil {
		return nil, err
	}
	return FormatLinkDesktopStyleFontUnitWithProvider(value, provider, h)
}
func FormatLinkDesktopStyleFontUnitWithCulture(value LinkDesktopStyleFontUnitValue, culture any, h LinkDesktopStyleValueFormatHost) (legacy.Text, error) {
	return FormatLinkDesktopStyleFontUnitWithProvider(value, culture, h)
}

// EnumToString uses Enum.Format(FontSize, boxed value, "G"), then char Replace.
// Only the four hyphenated size literals bypass that call.
func FormatLinkDesktopStyleFontUnitWithProvider(value LinkDesktopStyleFontUnitValue, provider any, h LinkDesktopStyleValueFormatHost) (legacy.Text, error) {
	if LinkDesktopStyleFontUnitIsEmpty(value) {
		return legacy.Text{}, nil
	}
	switch value.Type {
	case 1:
		return FormatLinkDesktopStyleUnitWithProvider(value.Value, provider, h)
	case 4:
		return legacy.TextFromString("XX-Small"), nil
	case 5:
		return legacy.TextFromString("X-Small"), nil
	case 9:
		return legacy.TextFromString("X-Large"), nil
	case 10:
		return legacy.TextFromString("XX-Large"), nil
	}
	if h.FontSizeEnumFormat == nil {
		return nil, linkDesktopStyleValueFormatPending("Enum.Format(FontSize, boxed value, G)")
	}
	text, err := h.FontSizeEnumFormat(value.Type, legacy.TextFromString("G"))
	if err != nil {
		return nil, err
	}
	if text == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	result := append(legacy.Text{}, text...)
	for i, c := range result {
		if c == '_' {
			result[i] = '-'
		}
	}
	return result, nil
}

// Color's static initializer assigns Known=1, ARGB/ValueMask=2, Name=8,
// NotDefinedValue=0. These getters preserve raw flags and signed Int16 key.
func LinkDesktopStyleColorIsEmpty(value LinkDesktopStyleColorValue) bool {
	return value.State == 0
}
func LinkDesktopStyleColorIsKnown(value LinkDesktopStyleColorValue) bool {
	return value.State&1 != 0
}
func LinkDesktopStyleColorIsNamed(value LinkDesktopStyleColorValue) bool {
	return value.State&8 != 0 || LinkDesktopStyleColorIsKnown(value)
}
func LinkDesktopStyleColorIsSystem(value LinkDesktopStyleColorValue) bool {
	return LinkDesktopStyleColorIsKnown(value) && (value.KnownColor <= 26 || value.KnownColor > 167)
}
func LinkDesktopStyleColorKnown(value LinkDesktopStyleColorValue) int32 {
	return int32(value.KnownColor)
}
func LinkDesktopStyleColorName(value LinkDesktopStyleColorValue, h LinkDesktopStyleValueFormatHost) (legacy.Text, error) {
	if value.State&8 != 0 {
		return value.Name, nil
	}
	if LinkDesktopStyleColorIsKnown(value) {
		if h.KnownColorToName == nil {
			return nil, linkDesktopStyleValueFormatPending("KnownColorTable.KnownColorToName")
		}
		name, err := h.KnownColorToName(int32(value.KnownColor))
		if err != nil {
			return nil, err
		}
		if name != nil {
			return name, nil
		}
		if h.KnownColorEnumToString == nil {
			return nil, linkDesktopStyleValueFormatPending("boxed KnownColor.Object.ToString")
		}
		return h.KnownColorEnumToString(int32(value.KnownColor))
	}
	if h.Int64ToStringBase == nil {
		return nil, linkDesktopStyleValueFormatPending("Convert.ToString(Int64,16)")
	}
	return h.Int64ToStringBase(value.Value, 16)
}
func LinkDesktopStyleColorNumber(value LinkDesktopStyleColorValue, h LinkDesktopStyleValueFormatHost) (int64, error) {
	if value.State&2 != 0 {
		return value.Value, nil
	}
	if LinkDesktopStyleColorIsKnown(value) {
		if h.KnownColorToArgb == nil {
			return 0, linkDesktopStyleValueFormatPending("KnownColorTable.KnownColorToArgb")
		}
		number, err := h.KnownColorToArgb(int32(value.KnownColor))
		return int64(number), err
	}
	return 0, nil
}
func LinkDesktopStyleColorChannel(value LinkDesktopStyleColorValue, channel string, h LinkDesktopStyleValueFormatHost) (uint8, error) {
	shift := uint(0)
	switch channel {
	case "R":
		shift = 16
	case "G":
		shift = 8
	case "B":
	default:
		return 0, linkDesktopStyleValueFormatPending("unobserved Color channel " + channel)
	}
	number, err := LinkDesktopStyleColorNumber(value, h)
	if err != nil {
		return 0, err
	}
	return uint8((number >> shift) & 255), nil
}
func linkDesktopStyleColorSystemHtml(known int32) legacy.Text {
	switch known {
	case 1:
		return legacy.TextFromString("activeborder")
	case 2, 171:
		return legacy.TextFromString("activecaption")
	case 3:
		return legacy.TextFromString("captiontext")
	case 4:
		return legacy.TextFromString("appworkspace")
	case 5, 8:
		return legacy.TextFromString("buttonface")
	case 6:
		return legacy.TextFromString("buttonshadow")
	case 7:
		return legacy.TextFromString("threeddarkshadow")
	case 9:
		return legacy.TextFromString("buttonhighlight")
	case 10:
		return legacy.TextFromString("buttontext")
	case 11:
		return legacy.TextFromString("background")
	case 12:
		return legacy.TextFromString("graytext")
	case 13, 15:
		return legacy.TextFromString("highlight")
	case 14, 174:
		return legacy.TextFromString("highlighttext")
	case 16:
		return legacy.TextFromString("inactiveborder")
	case 17, 172:
		return legacy.TextFromString("inactivecaption")
	case 18:
		return legacy.TextFromString("inactivecaptiontext")
	case 19:
		return legacy.TextFromString("infobackground")
	case 20:
		return legacy.TextFromString("infotext")
	case 21, 173:
		return legacy.TextFromString("menu")
	case 22:
		return legacy.TextFromString("menutext")
	case 23:
		return legacy.TextFromString("scrollbar")
	case 24:
		return legacy.TextFromString("window")
	case 25:
		return legacy.TextFromString("windowframe")
	case 26:
		return legacy.TextFromString("windowtext")
	default:
		return legacy.Text{}
	}
}

// This is System.Drawing.ColorTranslator.ToHtml, not FTB.ColorToHtml's
// independent suffix-padding routine. LightGrey requires raw Color equality.
func FormatLinkDesktopStyleColorHtml(value LinkDesktopStyleColorValue, h LinkDesktopStyleValueFormatHost) (legacy.Text, error) {
	if LinkDesktopStyleColorIsEmpty(value) {
		return legacy.Text{}, nil
	}
	if LinkDesktopStyleColorIsSystem(value) {
		return linkDesktopStyleColorSystemHtml(int32(value.KnownColor)), nil
	}
	if LinkDesktopStyleColorIsNamed(value) {
		if value.Value == 0 && value.State == 1 && value.KnownColor == 95 && value.Name == nil {
			return legacy.TextFromString("LightGrey"), nil
		}
		return LinkDesktopStyleColorName(value, h)
	}
	parts := [4]legacy.Text{legacy.TextFromString("#")}
	for i, channel := range []string{"R", "G", "B"} {
		number, err := LinkDesktopStyleColorChannel(value, channel, h)
		if err != nil {
			return nil, err
		}
		if h.ByteToString == nil {
			return nil, linkDesktopStyleValueFormatPending("Byte.ToString(X2,null)")
		}
		text, err := h.ByteToString(number, legacy.TextFromString("X2"), nil)
		if err != nil {
			return nil, err
		}
		parts[i+1] = text
	}
	result := legacy.Text{}
	for _, text := range parts {
		result = append(result, text...)
	}
	return result, nil
}
