package legacy

import (
	"fmt"
	"slices"
)

var ErrWAPWatermarkColorPending = fmt.Errorf("%w: original WebColorConverter qualification is pending", ErrWAPGDIPending)

type WAPWatermarkColorCulture struct {
	Name                       string
	ListSeparator              Text
	PositiveSign, NegativeSign Text
}

type WAPWatermarkColorSteps struct {
	Culture func() (*WAPWatermarkColorCulture, error)
	Observe func(string) error
}

type WAPWatermarkColorConverter struct{ steps WAPWatermarkColorSteps }

// Construct before Graphics and Font as the original does. Culture and number
// data are not read until ConvertFromString, after Font construction.
func NewWAPWatermarkColorConverter(p WAPWatermarkColorSteps) *WAPWatermarkColorConverter {
	return &WAPWatermarkColorConverter{steps: p}
}

// This explicit named numeric profile is qualified by the new CLR oracle. It
// is not a fallback for missing culture data or a generic culture comparer.
func WAPWatermarkColorCultureProfile(name string) (*WAPWatermarkColorCulture, error) {
	var separator uint16
	switch name {
	case "zh-CN":
		separator = ','
	case "fr-FR":
		separator = ';'
	default:
		return nil, watermarkColorPending("unqualified numeric culture")
	}
	return &WAPWatermarkColorCulture{Name: name, ListSeparator: Text{separator}, PositiveSign: Text{'+'}, NegativeSign: Text{'-'}}, nil
}

func watermarkColorPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPWatermarkColorPending, stage)
}

func (c *WAPWatermarkColorConverter) observe(stage string) error {
	if c.steps.Observe != nil {
		return c.steps.Observe(stage)
	}
	return nil
}

func watermarkColorProfile(p *WAPWatermarkColorCulture) error {
	if p == nil {
		return watermarkColorPending("missing numeric culture profile")
	}
	expected, err := WAPWatermarkColorCultureProfile(p.Name)
	if err != nil {
		return err
	}
	if !slices.Equal(p.ListSeparator, expected.ListSeparator) || !slices.Equal(p.PositiveSign, expected.PositiveSign) || !slices.Equal(p.NegativeSign, expected.NegativeSign) {
		return watermarkColorPending("custom ListSeparator/NumberFormat profile")
	}
	return nil
}

func watermarkColorHex(value Text) (int32, error) {
	// Convert.ToInt32(value,16) accepts a nested 0x after BaseNumberConverter
	// has removed '#'. Other sign/space/NUL/radix-error domains stay Pending.
	if len(value) >= 2 && value[0] == '0' && (value[1] == 'x' || value[1] == 'X') {
		value = value[2:]
	}
	if len(value) == 0 || len(value) > 8 {
		return 0, watermarkColorPending("Int32Converter radix length/error wrapper")
	}
	var bits uint32
	for _, unit := range value {
		var digit uint32
		switch {
		case unit >= '0' && unit <= '9':
			digit = uint32(unit - '0')
		case unit >= 'a' && unit <= 'f':
			digit = uint32(unit-'a') + 10
		case unit >= 'A' && unit <= 'F':
			digit = uint32(unit-'A') + 10
		default:
			return 0, watermarkColorPending("Int32Converter radix syntax/error wrapper")
		}
		bits = bits<<4 | digit
	}
	return int32(bits), nil
}

func watermarkColorInteger(value Text) (int32, error) {
	// This is BaseNumberConverter's own Trim, separate from ColorConverter's
	// trim and from NumberStyles.Integer's ASCII whitespace/NUL grammar.
	value = value.Trim()
	if len(value) == 0 {
		return 0, watermarkColorPending("empty Int32Converter IndexOutOfRange wrapper")
	}
	if value[0] == '#' {
		return watermarkColorHex(value[1:])
	}
	if len(value) >= 2 && ((value[0] == '0' && (value[1] == 'x' || value[1] == 'X')) || (value[0] == '&' && (value[1] == 'h' || value[1] == 'H'))) {
		return watermarkColorHex(value[2:])
	}
	value64, err := ParseCLRInt64ZhCN(value)
	if err != nil || value64 < -2147483648 || value64 > 2147483647 {
		return 0, watermarkColorPending("decimal Int32Converter parse/range/error wrapper")
	}
	return int32(value64), nil
}

// ConvertFromString is the observable ARGB projection used by AddWater only:
// its input is '#' plus exactly six UTF16 units. It is not a general Color
// name/identity API. CLR's numeric normalization uses get_Colors, whose 141
// Color constants have only KnownColor IDs27..167 (not SystemColor IDs); the
// resulting SolidBrush therefore has identical ARGB and IsSystemColor=false.
// Reflection/cache/allocation and complete CLR error text remain unqualified.
func (c *WAPWatermarkColorConverter) ConvertFromString(input Text) (uint32, error) {
	if c == nil {
		return 0, watermarkColorPending("null converter")
	}
	if len(input) != 7 || input[0] != '#' {
		return 0, watermarkColorPending("AddWater normalized UTF16 input domain")
	}
	if err := c.observe("web-trim"); err != nil {
		return 0, err
	}
	text := input.Trim()
	if err := c.observe("color-trim"); err != nil {
		return 0, err
	}
	// WebColorConverter passes the original argument to the base converter.
	text = input.Trim()
	if err := c.observe("culture"); err != nil {
		return 0, err
	}
	if c.steps.Culture == nil {
		return 0, watermarkColorPending("CurrentCulture numeric dependency")
	}
	profile, err := c.steps.Culture()
	if err != nil {
		return 0, fmt.Errorf("%w: numeric culture provider: %w", ErrWAPWatermarkColorPending, err)
	}
	if err = watermarkColorProfile(profile); err != nil {
		return 0, err
	}
	if err = c.observe("list-separator"); err != nil {
		return 0, err
	}
	separator := profile.ListSeparator[0]
	if !slices.Contains(text, separator) && len(text) == 7 && text[0] == '#' {
		if err = c.observe("six-hex"); err != nil {
			return 0, err
		}
		value, parseErr := watermarkColorInteger(text)
		if parseErr != nil {
			return 0, parseErr
		}
		return uint32(value) | 0xff000000, nil
	}
	parts := []Text{}
	start := 0
	for at, unit := range text {
		if unit == separator {
			parts = append(parts, text[start:at])
			start = at + 1
		}
	}
	parts = append(parts, text[start:])
	values := make([]int32, len(parts))
	for at, part := range parts {
		if err = c.observe(fmt.Sprintf("integer:%d", at)); err != nil {
			return 0, err
		}
		values[at], err = watermarkColorInteger(part)
		if err != nil {
			return 0, err
		}
	}
	// All members have been converted before Color checks the argument count.
	switch len(values) {
	case 1:
		return uint32(values[0]), nil
	case 3:
		for _, value := range values {
			if value < 0 || value > 255 {
				return 0, watermarkColorPending("Color.FromArgb RGB range/error text")
			}
		}
		return 0xff000000 | uint32(values[0])<<16 | uint32(values[1])<<8 | uint32(values[2]), nil
	default:
		return 0, watermarkColorPending("ColorConverter argument-count/error text")
	}
}
