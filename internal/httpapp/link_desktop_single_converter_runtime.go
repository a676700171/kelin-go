package httpapp

import (
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// API: newLinkDesktopSingleConverterRuntime(deps) -> runtime; newConverter()
// -> fresh CLR SingleConverter receiver; convertFromString(receiver,context,
// culture,text) -> boxed float32; bindUnitInput(input) fills only its two empty
// converter slots. This source composes saved CLR2 calls,not culture fixtures.
type linkDesktopSingleConverterDependencies struct {
	ObjectConstructor        func(receiver any) error
	CurrentCulture           func() (any, error)
	StartsWith               func(value, prefix legacy.Text) (bool, error)
	Substring                func(value legacy.Text, start int32) (legacy.Text, error)
	NumberFormatInfoType     func() (any, error)
	CultureGetFormat         func(culture, formatType any) (any, error)
	CastNumberFormatInfo     func(value any) (*linkDesktopSingleNumberFormat, error)
	CurrentNumberFormatInfo  func() (*linkDesktopSingleNumberFormat, error)
	FromStringRadix          func(receiver any, value legacy.Text, radix int32) (any, error)
	TypeConverterConvertFrom func(receiver, context, culture, value any) (any, error)
	IsSystemException        func(error) (bool, error)
	FromStringError          func(receiver any, value legacy.Text, cause error) (thrown error, callFailure error)
	NewArgumentNull          func(legacy.Text) error
	ResourceString           func(string) (legacy.Text, error)
	NewFormatException       func(legacy.Text) error
	NewOverflowException     func(legacy.Text) error
	IsFormatException        func(error) (bool, error)
}

type linkDesktopSingleConverterObject struct {
	objectConstructed bool
}

type linkDesktopSingleConverterRuntime struct {
	dependencies linkDesktopSingleConverterDependencies
	number       linkDesktopSingleFloat167Runtime
}

func newLinkDesktopSingleConverterRuntime(deps linkDesktopSingleConverterDependencies) *linkDesktopSingleConverterRuntime {
	return &linkDesktopSingleConverterRuntime{
		dependencies: deps,
		number: linkDesktopSingleFloat167Runtime{
			NumberBufferToDouble: linkDesktopCLR2NumberDoubleValue,
			NewArgumentNull:      deps.NewArgumentNull,
			ResourceString:       deps.ResourceString,
			NewFormatException:   deps.NewFormatException,
			NewOverflowException: deps.NewOverflowException,
			IsFormatException:    deps.IsFormatException,
		},
	}
}

func (p *linkDesktopSingleConverterRuntime) newConverter() (any, error) {
	if p == nil {
		return nil, linkDesktopStateObjectPending("SingleConverter runtime")
	}
	value := &linkDesktopSingleConverterObject{}
	// Single ctor06000A55 -> Base ctor060005DD -> TypeConverter ctor06000518
	// only call their base constructors. The last Object ctor remains supplied.
	if p.dependencies.ObjectConstructor == nil {
		return nil, linkDesktopStateObjectPending("SingleConverter System.Object constructor")
	}
	if err := p.dependencies.ObjectConstructor(value); err != nil {
		return nil, err
	}
	value.objectConstructed = true
	return value, nil
}

func linkDesktopSingleConverterReceiver(value any) (*linkDesktopSingleConverterObject, error) {
	if value == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "TypeConverter.ConvertFromString receiver")
	}
	receiver, ok := value.(*linkDesktopSingleConverterObject)
	if !ok {
		return nil, linkDesktopStateObjectPending("SingleConverter receiver type outside fixed production entry")
	}
	if receiver == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "TypeConverter.ConvertFromString receiver")
	}
	if !receiver.objectConstructed {
		return nil, linkDesktopStateObjectPending("SingleConverter receiver has not completed constructor chain")
	}
	return receiver, nil
}

func (p *linkDesktopSingleConverterRuntime) convertFromString(converter, context, culture any, text legacy.Text) (any, error) {
	// A CLR string argument passed to an object parameter is null when the
	// string is null,not a non-null boxed typed-nil Go slice.
	var value any
	if text != nil {
		value = text
	}
	return p.convertFrom(converter, context, culture, value)
}

func (p *linkDesktopSingleConverterRuntime) convertFrom(converter, context, culture, value any) (any, error) {
	if p == nil {
		return nil, linkDesktopStateObjectPending("SingleConverter runtime")
	}
	receiver, err := linkDesktopSingleConverterReceiver(converter)
	if err != nil {
		return nil, err
	}
	text, isString := value.(legacy.Text)
	if !isString || text == nil {
		if p.dependencies.TypeConverterConvertFrom == nil {
			return nil, linkDesktopStateObjectPending("non-string TypeConverter.ConvertFrom060004F7")
		}
		return p.dependencies.TypeConverterConvertFrom(receiver, context, culture, value)
	}
	// Base ConvertFrom060005DA invokes String.Trim at17 OUTSIDE both catches.
	trimmed, err := render.LinkDesktopRendererCLR2Trim(text)
	if err != nil {
		return nil, err
	}
	result, original := p.convertStringTry(receiver, culture, trimmed)
	if original == nil || !linkDesktopUnitInputCatchObject(original) {
		return result, original
	}
	if p.dependencies.IsSystemException == nil {
		return nil, linkDesktopStateObjectPending("BaseNumberConverter System.Exception catch predicate")
	}
	isException, err := p.dependencies.IsSystemException(original)
	if err != nil {
		return nil, err
	}
	if !isException {
		// The following System.Object catch at194 rethrows the SAME object.
		return nil, original
	}
	if p.dependencies.FromStringError == nil {
		return nil, linkDesktopStateObjectPending("Single receiver FromStringError virtual dispatch060005D7")
	}
	// This call/throw is in the handler,not its protected try;its own errors
	// must not be fed back through FromStringError a second time.
	thrown, callFailure := p.dependencies.FromStringError(receiver, trimmed, original)
	if callFailure != nil {
		return nil, callFailure
	}
	if thrown == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "BaseNumberConverter throw null")
	}
	return nil, thrown
}

func (*linkDesktopSingleConverterObject) allowHex() bool {
	// Actual Single override06000A4F is ldc.i4.0;ret.
	return false
}

func (p *linkDesktopSingleConverterRuntime) convertStringTry(receiver *linkDesktopSingleConverterObject, culture any, text legacy.Text) (any, error) {
	// These are TWO actual virtual calls at24/64. false skips the first
	// character read,and lowercase0x only;0X/&h/&H checks remain unconditional.
	if receiver.allowHex() {
		return nil, linkDesktopStateObjectPending("unreached Single AllowHex=true branch")
	}
	if receiver.allowHex() {
		return nil, linkDesktopStateObjectPending("unreached Single AllowHex=true branch")
	}
	for _, prefix := range []string{"0X", "&h", "&H"} {
		if p.dependencies.StartsWith == nil {
			return nil, linkDesktopStateObjectPending("CLR2 String.StartsWith ambient-culture overload")
		}
		matches, err := p.dependencies.StartsWith(text, legacy.TextFromString(prefix))
		if err != nil {
			return nil, err
		}
		if !matches {
			continue
		}
		if p.dependencies.Substring == nil {
			return nil, linkDesktopStateObjectPending("CLR2 String.Substring(Int32) for radix entry")
		}
		raw, err := p.dependencies.Substring(text, 2)
		if err != nil {
			return nil, err
		}
		if p.dependencies.FromStringRadix == nil {
			return nil, linkDesktopStateObjectPending("Single.FromString(String,Int32)06000A51")
		}
		return p.dependencies.FromStringRadix(receiver, raw, 16)
	}
	if culture == nil {
		if p.dependencies.CurrentCulture == nil {
			return nil, linkDesktopStateObjectPending("converter CultureInfo.CurrentCulture")
		}
		var err error
		culture, err = p.dependencies.CurrentCulture()
		if err != nil {
			return nil, err
		}
	}
	if p.dependencies.NumberFormatInfoType == nil {
		return nil, linkDesktopStateObjectPending("converter NumberFormatInfo Type.GetTypeFromHandle")
	}
	formatType, err := p.dependencies.NumberFormatInfoType()
	if err != nil {
		return nil, err
	}
	// IL evaluates Type.GetTypeFromHandle BEFORE checking the null callvirt
	// CultureInfo receiver. The actual format object argument is passed intact.
	if culture == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "CultureInfo.GetFormat receiver")
	}
	if p.dependencies.CultureGetFormat == nil {
		return nil, linkDesktopStateObjectPending("converter CultureInfo.GetFormat(Type)")
	}
	format, err := p.dependencies.CultureGetFormat(culture, formatType)
	if err != nil {
		return nil, err
	}
	if p.dependencies.CastNumberFormatInfo == nil {
		return nil, linkDesktopStateObjectPending("converter castclass NumberFormatInfo")
	}
	numberFormat, err := p.dependencies.CastNumberFormatInfo(format)
	if err != nil {
		return nil, err
	}
	// Public Single.Parse fixed167 passes ValidateParseStyleFloatingPoint.
	// GetInstance receives the cast NFI,returns that SAME non-null object;
	// a null NFI instead reaches CurrentInfo,never directly the numeric parser.
	if numberFormat == nil {
		if p.dependencies.CurrentNumberFormatInfo == nil {
			return nil, linkDesktopStateObjectPending("NumberFormatInfo.CurrentInfo for null Single provider")
		}
		numberFormat, err = p.dependencies.CurrentNumberFormatInfo()
		if err != nil {
			return nil, err
		}
	}
	single, err := p.number.parse(text, numberFormat)
	if err != nil {
		return nil, err
	}
	return single, nil
}

func (p *linkDesktopSingleConverterRuntime) bindUnitInput(input linkDesktopUnitInputRuntime) (linkDesktopUnitInputRuntime, error) {
	if p == nil {
		return input, linkDesktopStateObjectPending("SingleConverter runtime for Unit")
	}
	if input.NewSingleConverter != nil || input.ConvertFromString != nil {
		return input, linkDesktopStateObjectPending("Unit converter slots already owned")
	}
	input.NewSingleConverter = p.newConverter
	input.ConvertFromString = p.convertFromString
	return input, nil
}
