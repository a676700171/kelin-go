package httpapp

import (
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// These are the original primitive/runtime calls, not an alternate parser.
// Missing culture, CLR2 casing, converter or resource providers stay pending.
type linkDesktopUnitInputRuntime struct {
	CurrentCulture        func() (any, error)
	InvariantCulture      func() (any, error)
	ToLower               func(legacy.Text, any) (legacy.Text, error)
	NewSingleConverter    func() (any, error)
	ConvertFromString     func(converter, context, culture any, text legacy.Text) (any, error)
	PixelInt32            func(float64) (int32, error)
	UnitTypeToString      func(int32) (legacy.Text, error)
	ResourceString        func(key string, args []any) (legacy.Text, error)
	NewFormatException    func(legacy.Text) error
	NewArgumentOutOfRange func(legacy.Text) error
}

func (p linkDesktopUnitInputRuntime) argumentRange() error {
	if p.NewArgumentOutOfRange == nil {
		return linkDesktopStateObjectPending("Unit ArgumentOutOfRangeException constructor")
	}
	err := p.NewArgumentOutOfRange(legacy.TextFromString("value"))
	if err == nil {
		return linkDesktopStateObjectPending("Unit range exception constructor returned null")
	}
	return err
}

// GetTypeFromString performs exact ordinal String.Equals. Its caller, not
// this method, trims and lowercases; null/empty returns Pixel.
func (p linkDesktopUnitInputRuntime) typeFromString(value legacy.Text) (int32, error) {
	if len(value) == 0 {
		return 1, nil
	}
	for _, unit := range []struct {
		Text string
		Type int32
	}{{"px", 1}, {"pt", 2}, {"%", 7}, {"pc", 3}, {"in", 4}, {"mm", 5}, {"cm", 6}, {"em", 8}, {"ex", 9}} {
		if slices.Equal(value, legacy.TextFromString(unit.Text)) {
			return unit.Type, nil
		}
	}
	return 0, p.argumentRange()
}

func (p linkDesktopUnitInputRuntime) formatFailure(key string, args []any) error {
	if p.ResourceString == nil {
		return linkDesktopStateObjectPending("System.Web.SR.GetString: " + key)
	}
	message, err := p.ResourceString(key, args)
	if err != nil {
		return err
	}
	if p.NewFormatException == nil {
		return linkDesktopStateObjectPending("Unit FormatException constructor")
	}
	failure := p.NewFormatException(message)
	if failure == nil {
		return linkDesktopStateObjectPending("Unit FormatException constructor returned null")
	}
	return failure
}

func linkDesktopUnitInputCatchObject(err error) bool {
	// Unsupported adapters are not original thrown CLR objects. Do not hide a
	// missing provider by turning it into an apparently compatible format error.
	return err != nil && !errors.Is(err, errLinkDesktopStateObjectPending) &&
		!errors.Is(err, auth.ErrLinkDesktopFreeTextBoxPending) &&
		!errors.Is(err, auth.ErrLinkDesktopAddUserSavePending)
}

// This models the THREE-ARG value-type constructor on the same destination.
// Type/value writes before a later failure are not rolled back.
func (p linkDesktopUnitInputRuntime) construct(target *render.LinkDesktopStyleUnitValue, value legacy.Text, culture any, defaultType int32) error {
	if target == nil {
		return linkDesktopStateFailure("NullReferenceException", "Unit constructor address")
	}
	if len(value) == 0 {
		target.Value, target.Type = 0, 0
		return nil
	}
	if linkDesktopControlStateNull(culture) {
		if p.CurrentCulture == nil {
			return linkDesktopStateObjectPending("Unit CultureInfo.CurrentCulture")
		}
		var err error
		culture, err = p.CurrentCulture()
		if err != nil {
			return err
		}
	}
	trimmed, err := render.LinkDesktopRendererCLR2Trim(value)
	if err != nil {
		return err
	}
	if p.InvariantCulture == nil {
		return linkDesktopStateObjectPending("Unit CultureInfo.InvariantCulture")
	}
	invariant, err := p.InvariantCulture()
	if err != nil {
		return err
	}
	if p.ToLower == nil {
		return linkDesktopStateObjectPending("Unit String.ToLower(CLR2 InvariantCulture)")
	}
	normalized, err := p.ToLower(trimmed, invariant)
	if err != nil {
		return err
	}
	if normalized == nil {
		return linkDesktopStateFailure("NullReferenceException", "Unit normalized String.Length")
	}
	last := -1
	for index, char := range normalized {
		if (char < '0' || char > '9') && char != '-' && char != '.' && char != ',' {
			break
		}
		last = index
	}
	if last == -1 {
		return p.formatFailure("UnitParseNoDigits", []any{value})
	}
	if last < len(normalized)-1 {
		suffix, err := render.LinkDesktopRendererCLR2Trim(normalized[last+1:])
		if err != nil {
			return err
		}
		kind, err := p.typeFromString(suffix)
		if err != nil {
			return err
		}
		target.Type = kind
	} else {
		target.Type = defaultType
	}
	numeric := normalized[:last+1]
	err = func() error {
		if p.NewSingleConverter == nil {
			return linkDesktopStateObjectPending("Unit new SingleConverter")
		}
		converter, err := p.NewSingleConverter()
		if err != nil {
			return err
		}
		if linkDesktopControlStateNull(converter) {
			return linkDesktopStateObjectPending("SingleConverter constructor adapter returned null")
		}
		if p.ConvertFromString == nil {
			return linkDesktopStateObjectPending("Unit TypeConverter.ConvertFromString three-arg")
		}
		boxed, err := p.ConvertFromString(converter, nil, culture, numeric)
		if err != nil {
			return err
		}
		if linkDesktopControlStateNull(boxed) {
			return linkDesktopStateFailure("NullReferenceException", "Unit unbox.any Single")
		}
		single, ok := boxed.(float32)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "Unit unbox.any Single")
		}
		target.Value = float64(single)
		if target.Type == 1 {
			if p.PixelInt32 == nil {
				return linkDesktopStateObjectPending("Unit unchecked floating conv.i4")
			}
			integer, err := p.PixelInt32(target.Value)
			if err != nil {
				return err
			}
			target.Value = float64(integer)
		}
		return nil
	}()
	if err != nil {
		if !linkDesktopUnitInputCatchObject(err) {
			return err
		}
		if p.UnitTypeToString == nil {
			return linkDesktopStateObjectPending("UnitType Enum.ToString G")
		}
		kind, err := p.UnitTypeToString(target.Type)
		if err != nil {
			return err
		}
		return p.formatFailure("UnitParseNumericPart", []any{value, numeric, kind})
	}
	// The final bounds check is outside the catch. Both comparisons are false
	// for NaN, matching the source's upper ble.un rather than rejecting NaN.
	if target.Value < -32768 || target.Value > 32767 {
		return p.argumentRange()
	}
	return nil
}

func (p linkDesktopUnitInputRuntime) newString(value legacy.Text) (auth.LinkDesktopFreeTextBoxToolbarUnit, error) {
	result := render.LinkDesktopStyleUnitValue{}
	// String entry obtains CurrentCulture even for null/empty input, BEFORE
	// delegating to the three-arg constructor's early empty return.
	if p.CurrentCulture == nil {
		return auth.LinkDesktopFreeTextBoxToolbarUnit{}, linkDesktopStateObjectPending("Unit String entry CurrentCulture")
	}
	culture, err := p.CurrentCulture()
	if err == nil {
		err = p.construct(&result, value, culture, 1)
	}
	return auth.LinkDesktopFreeTextBoxToolbarUnit{Type: result.Type, Value: result.Value}, err
}

type linkDesktopFreeTextBoxUnitAddress struct {
	Box *linkDesktopStyleUnitBox
}

// Share the actual CLR Unit box identity with existing WebControl/Style units.
// This value adapter does not materialize/serialize any wire Unit token.
func bindLinkDesktopFreeTextBoxUnitValues(p auth.LinkDesktopFreeTextBoxConfigurationSteps, input linkDesktopUnitInputRuntime) auth.LinkDesktopFreeTextBoxConfigurationSteps {
	box, unbox, read := p.Box, p.Unbox, p.ReadUnboxed
	p.NewUnit = input.newString
	p.Box = func(value auth.LinkDesktopFreeTextBoxConfigurationValue) (any, error) {
		if value.Type == "System.Web.UI.WebControls.Unit" {
			return &linkDesktopStyleUnitBox{Value: render.LinkDesktopStyleUnitValue{Type: value.Unit.Type, Value: value.Unit.Value}}, nil
		}
		if box == nil {
			return nil, linkDesktopStateObjectPending("box " + value.Type)
		}
		return box(value)
	}
	p.Unbox = func(value any, name string) (any, error) {
		if name != "System.Web.UI.WebControls.Unit" {
			if unbox == nil {
				return nil, linkDesktopStateObjectPending("unbox " + name)
			}
			return unbox(value, name)
		}
		if linkDesktopControlStateNull(value) {
			return nil, linkDesktopStateFailure("NullReferenceException", "unbox Unit")
		}
		unit, ok := value.(*linkDesktopStyleUnitBox)
		if !ok {
			return nil, linkDesktopStateFailure("InvalidCastException", "unbox Unit")
		}
		return &linkDesktopFreeTextBoxUnitAddress{Box: unit}, nil
	}
	p.ReadUnboxed = func(value any, opcode, name string) (auth.LinkDesktopFreeTextBoxConfigurationValue, error) {
		if name != "System.Web.UI.WebControls.Unit" {
			if read == nil {
				return auth.LinkDesktopFreeTextBoxConfigurationValue{}, linkDesktopStateObjectPending("ldobj " + name)
			}
			return read(value, opcode, name)
		}
		result := auth.LinkDesktopFreeTextBoxConfigurationValue{Type: name}
		address, ok := value.(*linkDesktopFreeTextBoxUnitAddress)
		if !ok || address == nil || address.Box == nil || opcode != "ldobj" {
			return result, linkDesktopStateObjectPending("Unit unbox address/ldobj identity")
		}
		result.Unit = auth.LinkDesktopFreeTextBoxToolbarUnit{Type: address.Box.Value.Type, Value: address.Box.Value.Value}
		return result, nil
	}
	return p
}

func bindLinkDesktopFreeTextBoxStyleUnitInput(h *linkDesktopFreeTextBoxStyleBinding, input linkDesktopUnitInputRuntime) error {
	if _, err := h.control(); err != nil {
		return err
	}
	if h.Binding.Configuration.NewUnit != nil {
		return linkDesktopStateObjectPending("FTB Unit String factory already owned")
	}
	configuration := bindLinkDesktopFreeTextBoxUnitValues(h.Binding.Configuration, input)
	h.Binding.Configuration, h.Styles.Configuration = configuration, configuration
	return nil
}
