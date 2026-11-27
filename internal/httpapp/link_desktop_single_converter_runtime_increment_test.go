package httpapp

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// These are explicit culture/NFI/type/exception fixtures. The numeric path is
// the active NUMBER algorithm, never a saved-buffer lookup or decimal parser.
type linkDesktopSingleCompositionTestException struct {
	Kind string
	Text legacy.Text
}

func (e *linkDesktopSingleCompositionTestException) Error() string {
	return "declared composition fixture " + e.Kind + ": " + e.Text.String()
}

type linkDesktopSingleCompositionTestCulture struct {
	Format *linkDesktopSingleNumberFormat
}

func linkDesktopSingleCompositionTestNumeric() linkDesktopSingleFloat167Runtime {
	return linkDesktopSingleFloat167Runtime{
		ResourceString: func(key string) (legacy.Text, error) {
			return legacy.TextFromString("declared fixture resource " + key), nil
		},
		NewArgumentNull: func(text legacy.Text) error {
			return &linkDesktopSingleCompositionTestException{Kind: "ArgumentNullException", Text: text}
		},
		NewFormatException: func(text legacy.Text) error {
			return &linkDesktopSingleCompositionTestException{Kind: "FormatException", Text: text}
		},
		NewOverflowException: func(text legacy.Text) error {
			return &linkDesktopSingleCompositionTestException{Kind: "OverflowException", Text: text}
		},
		IsFormatException: func(err error) (bool, error) {
			value, ok := err.(*linkDesktopSingleCompositionTestException)
			return ok && value.Kind == "FormatException", nil
		},
	}
}

func linkDesktopSingleCompositionTestFormat(log *[]string, decimal *string) *linkDesktopSingleNumberFormat {
	return &linkDesktopSingleNumberFormat{
		NumberDecimalSeparator: func() (legacy.Text, error) {
			*log = append(*log, "nfi.decimal:"+*decimal)
			return legacy.TextFromString(*decimal), nil
		},
		NumberGroupSeparator: func() (legacy.Text, error) {
			*log = append(*log, "nfi.group")
			return legacy.TextFromString("_"), nil
		},
		ReadTextField: func(name string) (legacy.Text, error) {
			*log = append(*log, "nfi.field:"+name)
			switch name {
			case "positiveSign":
				return legacy.TextFromString("+"), nil
			case "negativeSign":
				return legacy.TextFromString("-"), nil
			default:
				return nil, errors.New("unexpected declared NFI field " + name)
			}
		},
		ReadInt32Field: func(name string) (int32, error) {
			*log = append(*log, "nfi.int:"+name)
			if name != "numberNegativePattern" {
				return 0, errors.New("unexpected declared NFI integer field " + name)
			}
			return 1, nil
		},
		PositiveInfinitySymbol: func() (legacy.Text, error) {
			*log = append(*log, "nfi.positiveInfinity")
			return legacy.TextFromString("fixture Infinity"), nil
		},
		NegativeInfinitySymbol: func() (legacy.Text, error) {
			*log = append(*log, "nfi.negativeInfinity")
			return legacy.TextFromString("fixture -Infinity"), nil
		},
		NaNSymbol: func() (legacy.Text, error) {
			*log = append(*log, "nfi.nan")
			return legacy.TextFromString("fixture NaN"), nil
		},
	}
}

func linkDesktopSingleCompositionTestSingle(t *testing.T, value any, expected float32) {
	t.Helper()
	single, ok := value.(float32)
	if !ok || math.Float32bits(single) != math.Float32bits(expected) {
		t.Fatalf("exact Single box = %T %#v; expected float32 %v", value, value, expected)
	}
}

func linkDesktopSingleCompositionTestOrder(t *testing.T, log, expected []string) {
	t.Helper()
	if !slices.Equal(log, expected) {
		t.Fatalf("call order = %#v; expected %#v", log, expected)
	}
}

func linkDesktopSingleCompositionTestStartsWith(log *[]string) func(legacy.Text, legacy.Text) (bool, error) {
	return func(text, prefix legacy.Text) (bool, error) {
		*log = append(*log, "starts:"+prefix.String())
		// Deliberately declared ASCII fixture, not CLR2 culture-sensitive proof.
		return strings.HasPrefix(text.String(), prefix.String()), nil
	}
}

func linkDesktopSingleCompositionTestDependencies(log *[]string, culture *linkDesktopSingleCompositionTestCulture) linkDesktopSingleConverterDependencies {
	numeric := linkDesktopSingleCompositionTestNumeric()
	formatType := &struct{ Marker byte }{Marker: 1}
	return linkDesktopSingleConverterDependencies{
		ObjectConstructor: func(receiver any) error {
			*log = append(*log, "ctor.object")
			object, ok := receiver.(*linkDesktopSingleConverterObject)
			if !ok || object == nil || object.objectConstructed {
				return errors.New("declared Object constructor receiver mismatch")
			}
			return nil
		},
		CurrentCulture: func() (any, error) {
			*log = append(*log, "culture.current")
			return culture, nil
		},
		StartsWith: linkDesktopSingleCompositionTestStartsWith(log),
		Substring: func(value legacy.Text, start int32) (legacy.Text, error) {
			*log = append(*log, "substring")
			if start < 0 || int(start) > len(value) {
				return nil, errors.New("declared substring fixture range")
			}
			return slices.Clone(value[start:]), nil
		},
		NumberFormatInfoType: func() (any, error) {
			*log = append(*log, "nfi.type")
			return formatType, nil
		},
		CultureGetFormat: func(actualCulture, actualType any) (any, error) {
			*log = append(*log, "culture.format")
			if actualCulture != culture || actualType != formatType {
				return nil, errors.New("declared culture/type identity mismatch")
			}
			if culture.Format == nil {
				return nil, nil
			}
			return culture.Format, nil
		},
		CastNumberFormatInfo: func(value any) (*linkDesktopSingleNumberFormat, error) {
			*log = append(*log, "nfi.cast")
			if value == nil {
				return nil, nil
			}
			nfi, ok := value.(*linkDesktopSingleNumberFormat)
			if !ok {
				return nil, errors.New("declared NFI cast fixture mismatch")
			}
			return nfi, nil
		},
		IsSystemException: func(err error) (bool, error) {
			*log = append(*log, "catch.system")
			switch err.(type) {
			case *linkDesktopSingleCompositionTestException, *linkDesktopPageFrameworkFailure:
				return true, nil
			default:
				return false, nil
			}
		},
		NewArgumentNull:      numeric.NewArgumentNull,
		ResourceString:       numeric.ResourceString,
		NewFormatException:   numeric.NewFormatException,
		NewOverflowException: numeric.NewOverflowException,
		IsFormatException:    numeric.IsFormatException,
	}
}

func TestLinkDesktopSingleCompositionNewConstructorNativeNormal(t *testing.T) {
	var log []string
	decimal := "."
	culture := &linkDesktopSingleCompositionTestCulture{Format: linkDesktopSingleCompositionTestFormat(&log, &decimal)}
	p := newLinkDesktopSingleConverterRuntime(linkDesktopSingleCompositionTestDependencies(&log, culture))
	one, err := p.newConverter()
	if err != nil {
		t.Fatal(err)
	}
	two, err := p.newConverter()
	if err != nil || one == two {
		t.Fatalf("fresh constructor identities: one=%p two=%p error=%v", one, two, err)
	}
	linkDesktopSingleCompositionTestOrder(t, log, []string{"ctor.object", "ctor.object"})
	for _, value := range []any{one, two} {
		object, ok := value.(*linkDesktopSingleConverterObject)
		if !ok || !object.objectConstructed {
			t.Fatalf("constructor did not complete the actual receiver: %T", value)
		}
	}
	log = nil
	actualNumber := p.number.NumberBufferToDouble
	if actualNumber == nil {
		t.Fatal("concrete NUMBER provider is missing")
	}
	nativeCalls := 0
	p.number.NumberBufferToDouble = func(raw [114]byte) (float64, bool, error) {
		nativeCalls++
		if binary.LittleEndian.Uint32(raw[0:4]) != 7 || binary.LittleEndian.Uint32(raw[4:8]) != 3 || binary.LittleEndian.Uint32(raw[8:12]) != 1 {
			t.Fatalf("NUMBER precision/scale/sign = %x", raw[:12])
		}
		for index, digit := range []uint16{'9', '3', '6', '5', '6', '2', '5', 0} {
			if binary.LittleEndian.Uint16(raw[12+index*2:14+index*2]) != digit {
				t.Fatalf("NUMBER digit %d differs", index)
			}
		}
		// Only instrumentation: the installed concrete algorithm executes.
		return actualNumber(raw)
	}
	value, err := p.convertFromString(one, nil, culture, legacy.TextFromString("\u2009-936.5625\u2009"))
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopSingleCompositionTestSingle(t, value, -936.5625)
	if nativeCalls != 1 {
		t.Fatalf("concrete NUMBER calls = %d", nativeCalls)
	}
	linkDesktopSingleCompositionTestOrder(t, log, []string{
		"starts:0X", "starts:&h", "starts:&H", "nfi.type", "culture.format", "nfi.cast",
		"nfi.decimal:.", "nfi.group", "nfi.field:positiveSign", "nfi.field:negativeSign",
	})
	if _, err = p.convertFromString(&linkDesktopSingleConverterObject{}, nil, culture, legacy.TextFromString("31")); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("unconstructed receiver was accepted: %v", err)
	}
}

func TestLinkDesktopSingleCompositionNewFreshCultureNFI(t *testing.T) {
	var log []string
	decimal := "."
	firstFormat := linkDesktopSingleCompositionTestFormat(&log, &decimal)
	culture := &linkDesktopSingleCompositionTestCulture{Format: firstFormat}
	p := newLinkDesktopSingleConverterRuntime(linkDesktopSingleCompositionTestDependencies(&log, culture))
	converter, err := p.newConverter()
	if err != nil {
		t.Fatal(err)
	}
	log = nil
	value, err := p.convertFromString(converter, nil, nil, legacy.TextFromString("432.1875"))
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopSingleCompositionTestSingle(t, value, 432.1875)
	if len(log) < 7 || !slices.Equal(log[:7], []string{"starts:0X", "starts:&h", "starts:&H", "culture.current", "nfi.type", "culture.format", "nfi.cast"}) {
		t.Fatalf("null-culture order = %#v", log)
	}
	log = nil
	decimal = ","
	secondFormat := linkDesktopSingleCompositionTestFormat(&log, &decimal)
	culture.Format = secondFormat
	firstFormat.NumberDecimalSeparator = func() (legacy.Text, error) {
		t.Fatal("previous NFI was cached across conversions")
		return nil, nil
	}
	value, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("654,8125"))
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopSingleCompositionTestSingle(t, value, 654.8125)
	if !slices.Contains(log, "nfi.decimal:,") || slices.Contains(log, "culture.current") {
		t.Fatalf("supplied culture/NFI was replaced or cached: %#v", log)
	}
	log = nil
	culture.Format = nil
	p.dependencies.CurrentNumberFormatInfo = func() (*linkDesktopSingleNumberFormat, error) {
		log = append(log, "nfi.currentInfo")
		return secondFormat, nil
	}
	value, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("728,3125"))
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopSingleCompositionTestSingle(t, value, 728.3125)
	if len(log) < 7 || !slices.Equal(log[:7], []string{"starts:0X", "starts:&h", "starts:&H", "nfi.type", "culture.format", "nfi.cast", "nfi.currentInfo"}) {
		t.Fatalf("null NFI must enter actual CurrentInfo seam before parsing: %#v", log)
	}
	log = nil
	p.dependencies.CurrentCulture = func() (any, error) {
		log = append(log, "culture.current")
		return nil, nil
	}
	thrown := &linkDesktopSingleCompositionTestException{Kind: "declared null culture wrapper"}
	p.dependencies.FromStringError = func(_ any, _ legacy.Text, cause error) (error, error) {
		log = append(log, "from.error")
		failure, ok := cause.(*linkDesktopPageFrameworkFailure)
		if !ok || failure.Type != "System.NullReferenceException" || failure.Operation != "CultureInfo.GetFormat receiver" {
			t.Fatalf("null-culture cause = %T %#v", cause, cause)
		}
		return thrown, nil
	}
	_, err = p.convertFromString(converter, nil, nil, legacy.TextFromString("849,6875"))
	if err != thrown {
		t.Fatalf("null-culture declared throw identity = %v", err)
	}
	linkDesktopSingleCompositionTestOrder(t, log, []string{"starts:0X", "starts:&h", "starts:&H", "culture.current", "nfi.type", "catch.system", "from.error"})
}

func TestLinkDesktopSingleCompositionNewPendingAndCatchBoundary(t *testing.T) {
	var log []string
	decimal := "."
	culture := &linkDesktopSingleCompositionTestCulture{Format: linkDesktopSingleCompositionTestFormat(&log, &decimal)}
	p := newLinkDesktopSingleConverterRuntime(linkDesktopSingleCompositionTestDependencies(&log, culture))
	converter, err := p.newConverter()
	if err != nil {
		t.Fatal(err)
	}
	log = nil
	p.dependencies.StartsWith = nil
	_, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("359.4375"))
	if !errors.Is(err, errLinkDesktopStateObjectPending) || len(log) != 0 {
		t.Fatalf("missing StartsWith was caught or coerced: error=%v log=%#v", err, log)
	}
	p.dependencies.StartsWith = linkDesktopSingleCompositionTestStartsWith(&log)
	log = nil
	_, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("-unresolved"))
	if !errors.Is(err, errLinkDesktopStateObjectPending) || !strings.Contains(err.Error(), "FromStringError virtual") {
		t.Fatalf("unproved virtual error wrapper was guessed: %v", err)
	}
	if slices.Index(log, "catch.system") < 0 {
		t.Fatalf("numeric fixture exception did not reach the actual base catch: %#v", log)
	}
	log = nil
	wrapped := &linkDesktopSingleCompositionTestException{Kind: "declared converter wrapper"}
	var original error
	wrappers := 0
	p.dependencies.FromStringError = func(receiver any, text legacy.Text, cause error) (error, error) {
		wrappers++
		if receiver != converter || text.String() != "-unresolved" {
			t.Fatalf("virtual wrapper arguments: receiver=%p text=%q", receiver, text.String())
		}
		value, ok := cause.(*linkDesktopSingleCompositionTestException)
		if !ok || value.Kind != "FormatException" {
			t.Fatalf("original typed numeric cause = %T %v", cause, cause)
		}
		original = cause
		return wrapped, nil
	}
	_, err = p.convertFromString(converter, nil, culture, legacy.TextFromString(" -unresolved "))
	if err != wrapped || original == nil || wrappers != 1 {
		t.Fatalf("declared wrapper/original identities or handler count differ: err=%v cause=%v count=%d", err, original, wrappers)
	}
	callFailure := errors.New("declared handler call failure")
	p.dependencies.FromStringError = func(_ any, _ legacy.Text, _ error) (error, error) {
		wrappers++
		return nil, callFailure
	}
	_, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("-unresolved"))
	if err != callFailure || wrappers != 2 {
		t.Fatalf("handler failure was recaught/replaced: err=%v count=%d", err, wrappers)
	}
	objectFailure := errors.New("declared System.Object throw")
	p.dependencies.StartsWith = func(_, _ legacy.Text) (bool, error) { return false, objectFailure }
	_, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("107.5625"))
	if err != objectFailure || wrappers != 2 {
		t.Fatalf("System.Object catch did not rethrow the same object: err=%v count=%d", err, wrappers)
	}
	providerPending := linkDesktopStateObjectPending("declared unimplemented culture comparison")
	p.dependencies.StartsWith = func(_, _ legacy.Text) (bool, error) { return false, providerPending }
	log = nil
	_, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("293.8125"))
	if err != providerPending || len(log) != 0 || wrappers != 2 {
		t.Fatalf("provider pending crossed numeric catches: err=%v log=%#v count=%d", err, log, wrappers)
	}
}

func TestLinkDesktopSingleCompositionNewNonStringHexAndUnitSlots(t *testing.T) {
	var log []string
	decimal := "."
	culture := &linkDesktopSingleCompositionTestCulture{Format: linkDesktopSingleCompositionTestFormat(&log, &decimal)}
	p := newLinkDesktopSingleConverterRuntime(linkDesktopSingleCompositionTestDependencies(&log, culture))
	converter, err := p.newConverter()
	if err != nil {
		t.Fatal(err)
	}
	log = nil
	_, err = p.convertFromString(converter, nil, culture, nil)
	if !errors.Is(err, errLinkDesktopStateObjectPending) || len(log) != 0 {
		t.Fatalf("null string must select unresolved non-string base entry: err=%v log=%#v", err, log)
	}
	context := &struct{ Marker byte }{Marker: 3}
	result := &struct{ Marker byte }{Marker: 4}
	p.dependencies.TypeConverterConvertFrom = func(receiver, actualContext, actualCulture, value any) (any, error) {
		log = append(log, "base.convert")
		if receiver != converter || actualContext != context || actualCulture != culture || value != nil {
			t.Fatalf("non-string direct base arguments: receiver=%p context=%p culture=%p value=%#v", receiver, actualContext, actualCulture, value)
		}
		return result, nil
	}
	value, err := p.convertFromString(converter, context, culture, nil)
	if err != nil || value != result {
		t.Fatalf("direct base result identity: value=%v error=%v", value, err)
	}
	linkDesktopSingleCompositionTestOrder(t, log, []string{"base.convert"})
	log = nil
	_, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("0X73"))
	if !errors.Is(err, errLinkDesktopStateObjectPending) || !strings.Contains(err.Error(), "FromString(String,Int32)") {
		t.Fatalf("Single AllowHex=false must retain the unconditional uppercase branch: %v", err)
	}
	linkDesktopSingleCompositionTestOrder(t, log, []string{"starts:0X", "substring"})
	log = nil
	p.dependencies.FromStringRadix = func(receiver any, text legacy.Text, radix int32) (any, error) {
		log = append(log, "radix.provider")
		if receiver != converter || text.String() != "73" || radix != 16 {
			t.Fatalf("declared radix provider arguments: receiver=%p text=%q radix=%d", receiver, text.String(), radix)
		}
		// This marker tests callback dispatch only,not CLR radix conversion.
		return result, nil
	}
	value, err = p.convertFromString(converter, nil, culture, legacy.TextFromString("&H73"))
	if err != nil || value != result {
		t.Fatalf("declared radix dispatch result identity: value=%v error=%v", value, err)
	}
	linkDesktopSingleCompositionTestOrder(t, log, []string{"starts:0X", "starts:&h", "starts:&H", "substring", "radix.provider"})
	currentCultureCalls := 0
	originalInput := linkDesktopUnitInputRuntime{CurrentCulture: func() (any, error) {
		currentCultureCalls++
		return culture, nil
	}}
	bound, err := p.bindUnitInput(originalInput)
	if err != nil || bound.NewSingleConverter == nil || bound.ConvertFromString == nil || originalInput.NewSingleConverter != nil || originalInput.ConvertFromString != nil {
		t.Fatalf("Unit binding did not fill only the new value's converter slots: %v", err)
	}
	if _, err = bound.CurrentCulture(); err != nil || currentCultureCalls != 1 {
		t.Fatalf("Unit binding replaced unrelated provider: %v count=%d", err, currentCultureCalls)
	}
	if _, err = p.bindUnitInput(bound); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("Unit occupied converter slots were overwritten: %v", err)
	}
}
