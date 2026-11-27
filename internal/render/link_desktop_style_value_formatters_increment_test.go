package render

import (
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic tracing only. These callbacks are not a CLR numeric/culture oracle.
type desktopStyleValueIncrementFixture struct {
	h                              LinkDesktopStyleValueFormatHost
	events                         []string
	provider                       any
	fail                           error
	failAt                         string
	intResult                      int32
	singleResult                   float32
	intText, singleText            legacy.Text
	enumText, knownName, knownEnum legacy.Text
	argb                           int32
}

func desktopStyleValueIncrementText(s string) legacy.Text { return legacy.TextFromString(s) }
func (f *desktopStyleValueIncrementFixture) step(s string) error {
	f.events = append(f.events, s)
	if s == f.failAt {
		return f.fail
	}
	return nil
}
func desktopStyleValueIncrementNew(t *testing.T) *desktopStyleValueIncrementFixture {
	t.Helper()
	f := &desktopStyleValueIncrementFixture{
		provider: &struct{ name string }{"provider"}, fail: errors.New("synthetic formatter failure"),
		intResult: 12, singleResult: 1.25, intText: desktopStyleValueIncrementText("12"),
		singleText: desktopStyleValueIncrementText("1.25"), enumText: desktopStyleValueIncrementText("Medium"),
		knownName: desktopStyleValueIncrementText("LightGray"), knownEnum: desktopStyleValueIncrementText("175"),
		argb: -65536,
	}
	f.h = LinkDesktopStyleValueFormatHost{
		CurrentCulture: func() (any, error) { return f.provider, f.step("culture") },
		ConvI4:         func(float64) (int32, error) { return f.intResult, f.step("conv.i4") },
		ConvR4:         func(float64) (float32, error) { return f.singleResult, f.step("conv.r4") },
		Int32ToString: func(v int32, p any) (legacy.Text, error) {
			if v != f.intResult || p != f.provider {
				t.Fatal("Int32 value/provider identity")
			}
			return f.intText, f.step("int-format")
		},
		SingleToString: func(v float32, p any) (legacy.Text, error) {
			if math.Float32bits(v) != math.Float32bits(f.singleResult) || p != f.provider {
				t.Fatal("Single bits/provider identity")
			}
			return f.singleText, f.step("single-format")
		},
		FontSizeEnumFormat: func(v int32, format legacy.Text) (legacy.Text, error) {
			if format.String() != "G" {
				t.Fatal("FontSize format")
			}
			return f.enumText, f.step("font-enum:" + strconv.FormatInt(int64(v), 10))
		},
		KnownColorToName: func(v int32) (legacy.Text, error) {
			return f.knownName, f.step("known-name:" + strconv.FormatInt(int64(v), 10))
		},
		KnownColorEnumToString: func(v int32) (legacy.Text, error) {
			return f.knownEnum, f.step("known-enum:" + strconv.FormatInt(int64(v), 10))
		},
		KnownColorToArgb: func(v int32) (int32, error) {
			return f.argb, f.step("known-argb:" + strconv.FormatInt(int64(v), 10))
		},
		Int64ToStringBase: func(v int64, base int32) (legacy.Text, error) {
			if base != 16 {
				t.Fatal("base")
			}
			return desktopStyleValueIncrementText("hex-fixture"), f.step("int64-base:" + strconv.FormatInt(v, 10))
		},
		ByteToString: func(v uint8, format legacy.Text, p any) (legacy.Text, error) {
			if format.String() != "X2" || p != nil {
				t.Fatal("Byte format/provider")
			}
			const digits = "0123456789ABCDEF"
			return legacy.Text{uint16(digits[v>>4]), uint16(digits[v&15])}, f.step("byte:" + strconv.Itoa(int(v)))
		},
	}
	return f
}
func desktopStyleValueIncrementResult(t *testing.T, got legacy.Text, err error, want string) {
	t.Helper()
	if err != nil || got == nil || got.String() != want {
		t.Fatal(got, err, "want", want)
	}
}
func desktopStyleValueIncrementTrace(t *testing.T, f *desktopStyleValueIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}

func TestDesktopStyleValueIncrementRawUnitGetters(t *testing.T) {
	v := LinkDesktopStyleUnitValue{Type: 0, Value: 91.5}
	if !LinkDesktopStyleUnitIsEmpty(v) || LinkDesktopStyleUnitType(v) != 1 || LinkDesktopStyleUnitNumber(v) != 91.5 {
		t.Fatal(v)
	}
	v.Type = -71
	if LinkDesktopStyleUnitIsEmpty(v) || LinkDesktopStyleUnitType(v) != -71 {
		t.Fatal(v)
	}
}
func TestDesktopStyleValueIncrementUnitSuffixTable(t *testing.T) {
	suffix := []string{"", "px", "pt", "pc", "in", "mm", "cm", "%", "em", "ex"}
	for i, want := range suffix {
		if got := LinkDesktopStyleUnitSuffix(int32(i)); got == nil || got.String() != want {
			t.Fatal(i, got)
		}
	}
	for _, key := range []int32{-2147483648, -1, 10, 2147483647} {
		if got := LinkDesktopStyleUnitSuffix(key); got == nil || len(got) != 0 {
			t.Fatal(key, got)
		}
	}
}
func TestDesktopStyleValueIncrementEmptyUnitProviderHasNoCalls(t *testing.T) {
	got, err := FormatLinkDesktopStyleUnitWithProvider(LinkDesktopStyleUnitValue{Value: math.NaN()}, nil, LinkDesktopStyleValueFormatHost{})
	desktopStyleValueIncrementResult(t, got, err, "")
}
func TestDesktopStyleValueIncrementEmptyUnitStillReadsCurrentCulture(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	got, err := FormatLinkDesktopStyleUnit(LinkDesktopStyleUnitValue{}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "")
	desktopStyleValueIncrementTrace(t, f, "culture")
}
func TestDesktopStyleValueIncrementUnitCurrentCultureFailureBeforeEmpty(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.failAt = "culture"
	got, err := FormatLinkDesktopStyleUnit(LinkDesktopStyleUnitValue{}, f.h)
	if got != nil || !errors.Is(err, f.fail) {
		t.Fatal(got, err)
	}
	desktopStyleValueIncrementTrace(t, f, "culture")
}
func TestDesktopStyleValueIncrementPixelUsesConvI4AndInt32(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	got, err := FormatLinkDesktopStyleUnit(LinkDesktopStyleUnitValue{Type: 1, Value: 12.9}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "12px")
	desktopStyleValueIncrementTrace(t, f, "culture", "conv.i4", "int-format")
}
func TestDesktopStyleValueIncrementNonPixelUsesConvR4AndSingle(t *testing.T) {
	for _, kind := range []int32{2, 3, 4, 5, 6, 7, 8, 9, -1, 10} {
		f := desktopStyleValueIncrementNew(t)
		got, err := FormatLinkDesktopStyleUnitWithProvider(LinkDesktopStyleUnitValue{Type: kind, Value: 1.2500000000000002}, f.provider, f.h)
		desktopStyleValueIncrementResult(t, got, err, "1.25"+LinkDesktopStyleUnitSuffix(kind).String())
		desktopStyleValueIncrementTrace(t, f, "conv.r4", "single-format")
	}
}
func TestDesktopStyleValueIncrementCultureOverloadForwardsNullUnchanged(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.provider = nil
	got, err := FormatLinkDesktopStyleUnitWithCulture(LinkDesktopStyleUnitValue{Type: 2}, nil, f.h)
	desktopStyleValueIncrementResult(t, got, err, "1.25pt")
	desktopStyleValueIncrementTrace(t, f, "conv.r4", "single-format")
}
func TestDesktopStyleValueIncrementUnitFormattingDoesNotValidateConstructorBounds(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.h.ConvI4 = func(v float64) (int32, error) {
		if !math.IsInf(v, 1) {
			t.Fatal(v)
		}
		return f.intResult, f.step("conv.i4")
	}
	got, err := FormatLinkDesktopStyleUnitWithProvider(LinkDesktopStyleUnitValue{Type: 1, Value: math.Inf(1)}, f.provider, f.h)
	desktopStyleValueIncrementResult(t, got, err, "12px")
}
func TestDesktopStyleValueIncrementConversionFailuresStopFormatting(t *testing.T) {
	for _, c := range []struct {
		kind  int32
		stage string
	}{{1, "conv.i4"}, {2, "conv.r4"}} {
		f := desktopStyleValueIncrementNew(t)
		f.failAt = c.stage
		got, err := FormatLinkDesktopStyleUnitWithProvider(LinkDesktopStyleUnitValue{Type: c.kind}, f.provider, f.h)
		if got != nil || !errors.Is(err, f.fail) {
			t.Fatal(got, err)
		}
		desktopStyleValueIncrementTrace(t, f, c.stage)
	}
}
func TestDesktopStyleValueIncrementNumericFormattingFailuresAreNotWrapped(t *testing.T) {
	for _, c := range []struct {
		kind        int32
		conv, stage string
	}{{1, "conv.i4", "int-format"}, {2, "conv.r4", "single-format"}} {
		f := desktopStyleValueIncrementNew(t)
		f.failAt = c.stage
		got, err := FormatLinkDesktopStyleUnitWithProvider(LinkDesktopStyleUnitValue{Type: c.kind}, f.provider, f.h)
		if got != nil || err != f.fail {
			t.Fatal(got, err)
		}
		desktopStyleValueIncrementTrace(t, f, c.conv, c.stage)
	}
}
func TestDesktopStyleValueIncrementMissingNumericFormatterDoesNotSkipConversion(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.h.Int32ToString = nil
	_, err := FormatLinkDesktopStyleUnitWithProvider(LinkDesktopStyleUnitValue{Type: 1}, f.provider, f.h)
	if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopStyleValueIncrementTrace(t, f, "conv.i4")
}
func TestDesktopStyleValueIncrementMissingConversionAndCultureArePending(t *testing.T) {
	h := LinkDesktopStyleValueFormatHost{}
	for _, v := range []LinkDesktopStyleUnitValue{{Type: 1}, {Type: 2}} {
		if _, err := FormatLinkDesktopStyleUnitWithProvider(v, nil, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err)
		}
	}
	if _, err := FormatLinkDesktopStyleUnit(LinkDesktopStyleUnitValue{}, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopStyleValueIncrementUnitNullNumericTextUsesConcat(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.intText = nil
	got, err := FormatLinkDesktopStyleUnitWithProvider(LinkDesktopStyleUnitValue{Type: 1}, f.provider, f.h)
	desktopStyleValueIncrementResult(t, got, err, "px")
}
func TestDesktopStyleValueIncrementRawValueCopiedBeforeCultureCallback(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	v := LinkDesktopStyleUnitValue{Type: 1, Value: 77}
	f.h.CurrentCulture = func() (any, error) { v.Type = 2; v.Value = 88; return f.provider, nil }
	f.h.ConvI4 = func(n float64) (int32, error) {
		if n != 77 {
			t.Fatal(n)
		}
		return f.intResult, nil
	}
	got, err := FormatLinkDesktopStyleUnit(v, f.h)
	desktopStyleValueIncrementResult(t, got, err, "12px")
	if v.Type != 2 {
		t.Fatal("fixture mutation not observed")
	}
}
func TestDesktopStyleValueIncrementRawFontUnitGetters(t *testing.T) {
	v := LinkDesktopStyleFontUnitValue{Type: 0, Value: LinkDesktopStyleUnitValue{Type: 9, Value: 2}}
	if !LinkDesktopStyleFontUnitIsEmpty(v) || LinkDesktopStyleFontUnitType(v) != 0 || LinkDesktopStyleFontUnitUnit(v) != v.Value {
		t.Fatal(v)
	}
}
func TestDesktopStyleValueIncrementFontEmptyAndCurrentCulture(t *testing.T) {
	got, err := FormatLinkDesktopStyleFontUnitWithProvider(LinkDesktopStyleFontUnitValue{}, nil, LinkDesktopStyleValueFormatHost{})
	desktopStyleValueIncrementResult(t, got, err, "")
	f := desktopStyleValueIncrementNew(t)
	got, err = FormatLinkDesktopStyleFontUnit(LinkDesktopStyleFontUnitValue{}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "")
	desktopStyleValueIncrementTrace(t, f, "culture")
}
func TestDesktopStyleValueIncrementFontSpecialSizeLiteralsBypassHost(t *testing.T) {
	for _, c := range []struct {
		kind int32
		text string
	}{{4, "XX-Small"}, {5, "X-Small"}, {9, "X-Large"}, {10, "XX-Large"}} {
		got, err := FormatLinkDesktopStyleFontUnitWithCulture(LinkDesktopStyleFontUnitValue{Type: c.kind}, nil, LinkDesktopStyleValueFormatHost{})
		desktopStyleValueIncrementResult(t, got, err, c.text)
	}
}
func TestDesktopStyleValueIncrementFontAsUnitDelegatesSameProvider(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	got, err := FormatLinkDesktopStyleFontUnitWithCulture(LinkDesktopStyleFontUnitValue{Type: 1, Value: LinkDesktopStyleUnitValue{Type: 2}}, f.provider, f.h)
	desktopStyleValueIncrementResult(t, got, err, "1.25pt")
	desktopStyleValueIncrementTrace(t, f, "conv.r4", "single-format")
}
func TestDesktopStyleValueIncrementFontAsUnitEmptyDoesNotFallBackEnum(t *testing.T) {
	got, err := FormatLinkDesktopStyleFontUnitWithProvider(LinkDesktopStyleFontUnitValue{Type: 1}, nil, LinkDesktopStyleValueFormatHost{})
	desktopStyleValueIncrementResult(t, got, err, "")
}
func TestDesktopStyleValueIncrementFontDefaultEnumCasesUseGeneralFormat(t *testing.T) {
	for _, kind := range []int32{2, 3, 6, 7, 8, -2147483648, 2147483647} {
		f := desktopStyleValueIncrementNew(t)
		got, err := FormatLinkDesktopStyleFontUnitWithProvider(LinkDesktopStyleFontUnitValue{Type: kind}, nil, f.h)
		desktopStyleValueIncrementResult(t, got, err, "Medium")
		desktopStyleValueIncrementTrace(t, f, "font-enum:"+strconv.FormatInt(int64(kind), 10))
	}
}
func TestDesktopStyleValueIncrementEnumReplacePreservesUTF16AndInput(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.enumText = legacy.Text{32, 'A', '_', 0xD800, '_', 32}
	before := append(legacy.Text{}, f.enumText...)
	got, err := FormatLinkDesktopStyleFontUnitWithProvider(LinkDesktopStyleFontUnitValue{Type: 7}, nil, f.h)
	if err != nil || !reflect.DeepEqual(got, legacy.Text{32, 'A', '-', 0xD800, '-', 32}) || !reflect.DeepEqual(f.enumText, before) {
		t.Fatal(got, err, f.enumText)
	}
}
func TestDesktopStyleValueIncrementEnumNullThrowsAtReplace(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.enumText = nil
	_, err := FormatLinkDesktopStyleFontUnitWithProvider(LinkDesktopStyleFontUnitValue{Type: 7}, nil, f.h)
	var e *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &e) || e.Kind != "NullReferenceException" {
		t.Fatal(err)
	}
}
func TestDesktopStyleValueIncrementFontFailuresAndPendingRemainDistinct(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.failAt = "font-enum:7"
	_, err := FormatLinkDesktopStyleFontUnitWithProvider(LinkDesktopStyleFontUnitValue{Type: 7}, nil, f.h)
	if err != f.fail {
		t.Fatal(err)
	}
	f.h.FontSizeEnumFormat = nil
	if _, err = FormatLinkDesktopStyleFontUnitWithProvider(LinkDesktopStyleFontUnitValue{Type: 7}, nil, f.h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	f.failAt = "culture"
	if _, err = FormatLinkDesktopStyleFontUnit(LinkDesktopStyleFontUnitValue{Type: 4}, f.h); err != f.fail {
		t.Fatal(err)
	}
	if _, err = FormatLinkDesktopStyleFontUnit(LinkDesktopStyleFontUnitValue{}, LinkDesktopStyleValueFormatHost{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopStyleValueIncrementColorFlagsUseRawState(t *testing.T) {
	v := LinkDesktopStyleColorValue{State: 0, KnownColor: 95, Value: 123, Name: desktopStyleValueIncrementText("name")}
	if !LinkDesktopStyleColorIsEmpty(v) || LinkDesktopStyleColorIsNamed(v) || LinkDesktopStyleColorIsKnown(v) || LinkDesktopStyleColorIsSystem(v) {
		t.Fatal(v)
	}
	v.State = 8
	if LinkDesktopStyleColorIsEmpty(v) || !LinkDesktopStyleColorIsNamed(v) || LinkDesktopStyleColorIsKnown(v) {
		t.Fatal(v)
	}
	v.State = 1
	v.KnownColor = -3
	if !LinkDesktopStyleColorIsSystem(v) || LinkDesktopStyleColorKnown(v) != -3 {
		t.Fatal(v)
	}
}
func TestDesktopStyleValueIncrementColorSystemHtmlSwitch(t *testing.T) {
	expected := []string{"", "activeborder", "activecaption", "captiontext", "appworkspace", "buttonface", "buttonshadow", "threeddarkshadow", "buttonface", "buttonhighlight", "buttontext", "background", "graytext", "highlight", "highlighttext", "highlight", "inactiveborder", "inactivecaption", "inactivecaptiontext", "infobackground", "infotext", "menu", "menutext", "scrollbar", "window", "windowframe", "windowtext"}
	for key, want := range expected {
		got, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{State: 1, KnownColor: int16(key)}, LinkDesktopStyleValueFormatHost{})
		desktopStyleValueIncrementResult(t, got, err, want)
	}
	for _, c := range []struct {
		key  int16
		text string
	}{{171, "activecaption"}, {172, "inactivecaption"}, {173, "menu"}, {174, "highlighttext"}, {168, ""}, {169, ""}, {170, ""}, {175, ""}, {-1, ""}} {
		got, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{State: 1, KnownColor: c.key}, LinkDesktopStyleValueFormatHost{})
		desktopStyleValueIncrementResult(t, got, err, c.text)
	}
}
func TestDesktopStyleValueIncrementColorSystemBoundary(t *testing.T) {
	for _, c := range []struct {
		key    int16
		system bool
	}{{26, true}, {27, false}, {167, false}, {168, true}, {-1, true}} {
		v := LinkDesktopStyleColorValue{State: 1, KnownColor: c.key}
		if LinkDesktopStyleColorIsSystem(v) != c.system {
			t.Fatal(c)
		}
		v.State = 2
		if LinkDesktopStyleColorIsSystem(v) {
			t.Fatal(v)
		}
	}
}
func TestDesktopStyleValueIncrementColorEmptyIgnoresAllOtherFields(t *testing.T) {
	got, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{KnownColor: 1, Value: 99, Name: desktopStyleValueIncrementText("x")}, LinkDesktopStyleValueFormatHost{})
	desktopStyleValueIncrementResult(t, got, err, "")
}
func TestDesktopStyleValueIncrementLightGreyRequiresFullRawEquality(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	base := LinkDesktopStyleColorValue{State: 1, KnownColor: 95}
	got, err := FormatLinkDesktopStyleColorHtml(base, LinkDesktopStyleValueFormatHost{})
	desktopStyleValueIncrementResult(t, got, err, "LightGrey")
	for _, v := range []LinkDesktopStyleColorValue{
		{State: 1, KnownColor: 95, Value: 1}, {State: 3, KnownColor: 95},
		{State: 1, KnownColor: 95, Name: legacy.Text{}}, {State: 1, KnownColor: 95, Name: desktopStyleValueIncrementText("LightGray")},
	} {
		got, err = FormatLinkDesktopStyleColorHtml(v, f.h)
		desktopStyleValueIncrementResult(t, got, err, "LightGray")
	}
	if len(f.events) != 4 {
		t.Fatal(f.events)
	}
}
func TestDesktopStyleValueIncrementNamedColorPreservesNameNullAndUTF16(t *testing.T) {
	for _, name := range []legacy.Text{nil, {}, {0xD800, '_'}} {
		got, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{State: 8, Name: name}, LinkDesktopStyleValueFormatHost{})
		if err != nil || !reflect.DeepEqual(got, name) {
			t.Fatal(got, err, name)
		}
	}
}
func TestDesktopStyleValueIncrementNamedFlagWinsKnownName(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	got, err := LinkDesktopStyleColorName(LinkDesktopStyleColorValue{State: 9, KnownColor: 95, Name: desktopStyleValueIncrementText("custom")}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "custom")
	if len(f.events) != 0 {
		t.Fatal(f.events)
	}
}
func TestDesktopStyleValueIncrementKnownNameNullOnlyFallsBackToBoxedEnum(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.knownName = nil
	got, err := LinkDesktopStyleColorName(LinkDesktopStyleColorValue{State: 1, KnownColor: 175}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "175")
	desktopStyleValueIncrementTrace(t, f, "known-name:175", "known-enum:175")
	f = desktopStyleValueIncrementNew(t)
	f.knownName = legacy.Text{}
	got, err = LinkDesktopStyleColorName(LinkDesktopStyleColorValue{State: 1, KnownColor: 175}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "")
	desktopStyleValueIncrementTrace(t, f, "known-name:175")
}
func TestDesktopStyleValueIncrementKnownNameSignedKeyAndError(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.failAt = "known-name:-1"
	_, err := LinkDesktopStyleColorName(LinkDesktopStyleColorValue{State: 1, KnownColor: -1}, f.h)
	if err != f.fail {
		t.Fatal(err)
	}
	desktopStyleValueIncrementTrace(t, f, "known-name:-1")
}
func TestDesktopStyleValueIncrementNonKnownNameUsesRawInt64Base16(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	got, err := LinkDesktopStyleColorName(LinkDesktopStyleColorValue{State: 2, Value: -2147483649}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "hex-fixture")
	desktopStyleValueIncrementTrace(t, f, "int64-base:-2147483649")
}
func TestDesktopStyleValueIncrementColorNumberPrecedenceAndSignedExtension(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	got, err := LinkDesktopStyleColorNumber(LinkDesktopStyleColorValue{State: 3, KnownColor: 141, Value: 0x123456789}, f.h)
	if err != nil || got != 0x123456789 || len(f.events) != 0 {
		t.Fatal(got, err, f.events)
	}
	got, err = LinkDesktopStyleColorNumber(LinkDesktopStyleColorValue{State: 1, KnownColor: 141}, f.h)
	if err != nil || got != -65536 {
		t.Fatal(got, err)
	}
	desktopStyleValueIncrementTrace(t, f, "known-argb:141")
	got, err = LinkDesktopStyleColorNumber(LinkDesktopStyleColorValue{State: 4, Value: 91}, LinkDesktopStyleValueFormatHost{})
	if err != nil || got != 0 {
		t.Fatal(got, err)
	}
}
func TestDesktopStyleValueIncrementColorChannelsReloadKnownValue(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	numbers := []int32{0x00120000, 0x00003400, 0x00000056}
	index := 0
	f.h.KnownColorToArgb = func(v int32) (int32, error) {
		if v != -1 {
			t.Fatal(v)
		}
		n := numbers[index]
		index++
		return n, nil
	}
	for i, ch := range []string{"R", "G", "B"} {
		got, err := LinkDesktopStyleColorChannel(LinkDesktopStyleColorValue{State: 1, KnownColor: -1}, ch, f.h)
		if err != nil || got != []uint8{0x12, 0x34, 0x56}[i] {
			t.Fatal(got, err)
		}
	}
	if index != 3 {
		t.Fatal(index)
	}
}
func TestDesktopStyleValueIncrementUnnamedColorByteOrderAndNullProvider(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	got, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{State: 2, Value: 0xFE0A01FF}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "#0A01FF")
	desktopStyleValueIncrementTrace(t, f, "byte:10", "byte:1", "byte:255")
}
func TestDesktopStyleValueIncrementUnnamedColorWithoutArgbReturnsBlack(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	got, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{State: 4, Value: 0xFFFFFF}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "#000000")
	desktopStyleValueIncrementTrace(t, f, "byte:0", "byte:0", "byte:0")
}
func TestDesktopStyleValueIncrementColorByteFailureStopsFollowingChannel(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.failAt = "byte:1"
	got, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{State: 2, Value: 0x0A01FF}, f.h)
	if got != nil || err != f.fail {
		t.Fatal(got, err)
	}
	desktopStyleValueIncrementTrace(t, f, "byte:10", "byte:1")
}
func TestDesktopStyleValueIncrementColorNullByteTextUsesFourStringConcat(t *testing.T) {
	f := desktopStyleValueIncrementNew(t)
	f.h.ByteToString = func(v uint8, format legacy.Text, p any) (legacy.Text, error) { return nil, f.step("byte") }
	got, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{State: 2}, f.h)
	desktopStyleValueIncrementResult(t, got, err, "#")
	desktopStyleValueIncrementTrace(t, f, "byte", "byte", "byte")
}
func TestDesktopStyleValueIncrementMissingColorAdaptersRemainPending(t *testing.T) {
	h := LinkDesktopStyleValueFormatHost{}
	if _, err := LinkDesktopStyleColorNumber(LinkDesktopStyleColorValue{State: 1}, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := LinkDesktopStyleColorName(LinkDesktopStyleColorValue{State: 1}, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := LinkDesktopStyleColorName(LinkDesktopStyleColorValue{State: 2}, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := FormatLinkDesktopStyleColorHtml(LinkDesktopStyleColorValue{State: 2}, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	h.KnownColorToName = func(int32) (legacy.Text, error) { return nil, nil }
	if _, err := LinkDesktopStyleColorName(LinkDesktopStyleColorValue{State: 1}, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopStyleValueIncrementActualStyleCollectionWriterSourceContract(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	h := desktopStyleValueIncrementNew(t)
	h.provider = "invariant"
	h.intResult = 2
	h.intText = desktopStyleValueIncrementText("2")
	f.bits = 4
	f.state["bag:ForeColor"] = LinkDesktopStyleColorValue{State: 1, KnownColor: 95}
	f.p.ColorIsEmpty = func(v any) (bool, error) { return LinkDesktopStyleColorIsEmpty(v.(LinkDesktopStyleColorValue)), nil }
	f.p.ColorToHtml = func(v any) (legacy.Text, error) {
		return FormatLinkDesktopStyleColorHtml(v.(LinkDesktopStyleColorValue), h.h)
	}
	f.p.BorderWidth = func(any) (any, error) { return LinkDesktopStyleUnitValue{Type: 1, Value: 2.9}, nil }
	f.p.UnitIsEmpty = func(v any) (bool, error) { return LinkDesktopStyleUnitIsEmpty(v.(LinkDesktopStyleUnitValue)), nil }
	f.p.UnitValue = func(v any) (float64, error) { return LinkDesktopStyleUnitNumber(v.(LinkDesktopStyleUnitValue)), nil }
	f.p.UnitToString = func(v, p any) (legacy.Text, error) {
		return FormatLinkDesktopStyleUnitWithProvider(v.(LinkDesktopStyleUnitValue), p, h.h)
	}
	f.p.FontSize = func(any) (any, error) {
		return LinkDesktopStyleFontUnitValue{Type: 1, Value: LinkDesktopStyleUnitValue{Type: 2}}, nil
	}
	f.p.FontUnitIsEmpty = func(v any) (bool, error) {
		return LinkDesktopStyleFontUnitIsEmpty(v.(LinkDesktopStyleFontUnitValue)), nil
	}
	f.p.FontUnitToString = func(v, p any) (legacy.Text, error) {
		return FormatLinkDesktopStyleFontUnitWithProvider(v.(LinkDesktopStyleFontUnitValue), p, h.h)
	}
	output := legacy.Text{}
	writer, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(any) (any, error) { return nil, nil },
		LowerInvariant: func(v legacy.Text) (legacy.Text, error) {
			return desktopStyleValueIncrementText(strings.ToLower(v.String())), nil
		},
		HtmlAttributeEncode: func(v legacy.Text) (legacy.Text, error) { return v, nil },
		Sink: func(inner any, method, sig string, args ...any) error {
			if inner != "inner" {
				t.Fatal(inner)
			}
			if len(args) == 1 {
				switch v := args[0].(type) {
				case legacy.Text:
					output = append(output, v...)
				case uint16:
					output = append(output, v)
				}
			}
			return nil
		},
	}, "inner", legacy.Text{9}, false)
	desktopStyleIncrementOK(t, err)
	f.p.Writer = writer
	desktopStyleIncrementOK(t, AddLinkDesktopStyleAttributesForOwner(f.p))
	desktopStyleIncrementOK(t, writer.RenderBeginTag(76))
	desktopStyleIncrementOK(t, writer.RenderEndTag())
	if output.String() != "<span style=\"color:LightGrey;border-width:2px;border-style:solid;font-size:1.25pt;\"></span>" {
		t.Fatal(output.String())
	}
	desktopStyleValueIncrementTrace(t, h, "conv.i4", "int-format", "conv.r4", "single-format")
}
func TestDesktopStyleValueIncrementActualStyleFormatFailurePreservesEarlierColor(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	h := desktopStyleValueIncrementNew(t)
	h.provider = "invariant"
	h.failAt = "conv.r4"
	f.bits = 4
	f.state["bag:ForeColor"] = LinkDesktopStyleColorValue{State: 1, KnownColor: 95}
	f.p.ColorIsEmpty = func(v any) (bool, error) { return LinkDesktopStyleColorIsEmpty(v.(LinkDesktopStyleColorValue)), nil }
	f.p.ColorToHtml = func(v any) (legacy.Text, error) {
		return FormatLinkDesktopStyleColorHtml(v.(LinkDesktopStyleColorValue), h.h)
	}
	f.p.BorderWidth = func(any) (any, error) { return LinkDesktopStyleUnitValue{Type: 2, Value: 2}, nil }
	f.p.UnitIsEmpty = func(v any) (bool, error) { return LinkDesktopStyleUnitIsEmpty(v.(LinkDesktopStyleUnitValue)), nil }
	f.p.UnitValue = func(v any) (float64, error) { return LinkDesktopStyleUnitNumber(v.(LinkDesktopStyleUnitValue)), nil }
	f.p.UnitToString = func(v, p any) (legacy.Text, error) {
		return FormatLinkDesktopStyleUnitWithProvider(v.(LinkDesktopStyleUnitValue), p, h.h)
	}
	c := NewLinkDesktopCssStyleCollection(f.css.host, nil)
	if err := FillLinkDesktopStyleAttributes(f.p, c, f.p.Resolver); err != h.fail {
		t.Fatal(err)
	}
	items := desktopStyleIncrementItems(t, c)
	if len(items) != 1 || items[6].String() != "LightGrey" {
		t.Fatal(items)
	}
	desktopStyleValueIncrementTrace(t, h, "conv.r4")
}
