package httpapp

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE ONLY. These tests consume a future independently pinned native24
// receipt. Native DOUBLE bits, NFI fields and CLR exception/type constructors
// are explicit fixtures, NOT production culture or native conversion providers.
type singleFloat167NewErrorGraph struct {
	Type      string                       `json:"type"`
	HResult   string                       `json:"hresult_hex"`
	Message   *string                      `json:"message_utf16_hex"`
	ParamName *string                      `json:"param_name_utf16_hex"`
	Inner     *singleFloat167NewErrorGraph `json:"inner"`
}

type singleFloat167NewObservation struct {
	Status     string                       `json:"status"`
	Origin     string                       `json:"origin"`
	Reason     string                       `json:"reason"`
	Error      *singleFloat167NewErrorGraph `json:"error"`
	Precision  *int32                       `json:"precision"`
	Scale      *int32                       `json:"scale"`
	Sign       *bool                        `json:"sign"`
	Digits     *string                      `json:"digits_utf16_hex"`
	Terminator *int                         `json:"terminator"`
	Converted  *bool                        `json:"converted"`
	DoubleBits string                       `json:"double_bits_hex"`
	ConvR4Bits string                       `json:"conv_r4_bits_hex"`
	SingleBits string                       `json:"single_bits_hex"`
}

type singleFloat167NewFormat struct {
	Origin          string  `json:"origin"`
	Decimal         *string `json:"number_decimal_separator_utf16_hex"`
	Group           *string `json:"number_group_separator_utf16_hex"`
	PositiveSign    *string `json:"positive_sign_utf16_hex"`
	NegativeSign    *string `json:"negative_sign_utf16_hex"`
	NegativePattern *int32  `json:"number_negative_pattern"`
	NaN             *string `json:"nan_symbol_utf16_hex"`
	PositiveInf     *string `json:"positive_infinity_symbol_utf16_hex"`
	NegativeInf     *string `json:"negative_infinity_symbol_utf16_hex"`
}

type singleFloat167NewVector struct {
	Name       string                       `json:"name"`
	Input      *string                      `json:"input_utf16_hex"`
	Format     singleFloat167NewFormat      `json:"number_format"`
	BufferNode string                       `json:"buffer_node"`
	NativeNode string                       `json:"native_node"`
	PublicNode string                       `json:"public_single_node"`
	Buffer     singleFloat167NewObservation `json:"buffer"`
	Native     singleFloat167NewObservation `json:"native_double"`
	Public     singleFloat167NewObservation `json:"public_single"`
}

type singleFloat167NewDocument struct {
	Source         string                    `json:"source_kind"`
	Runtime        string                    `json:"runtime"`
	PointerBytes   *int                      `json:"pointer_bytes"`
	Style          *int                      `json:"style"`
	ParseDecimal   *bool                     `json:"parse_decimal"`
	StorageBytes   *int                      `json:"scratch_storage_bytes"`
	Count          *int                      `json:"vector_count"`
	BoundaryFailed *bool                     `json:"reflection_boundary_failed"`
	CoreLocation   string                    `json:"mscorlib_location"`
	Assemblies     []json.RawMessage         `json:"loaded_assemblies"`
	Vectors        []singleFloat167NewVector `json:"vectors"`
}

var singleFloat167NewNames = []string{
	"float167_invariant_decimal",
	"float167_zhcn_comma_rejected",
	"float167_explicit_decimal_comma",
	"float167_grouping_rejected",
	"float167_six_ascii_whitespace",
	"float167_leading_nbsp_not_white",
	"float167_exponent_positive",
	"float167_incomplete_exponent",
	"float167_sign_space_pattern1",
	"float167_sign_space_pattern2",
	"float167_multichar_signs",
	"float167_expected_nbsp_accepts_space",
	"float167_expected_space_rejects_nbsp",
	"float167_stored50_late_nonzero",
	"float167_nul_tail",
	"float167_nul_nonzero_tail",
	"float167_negative_integer_zero",
	"float167_negative_decimal_zero",
	"float167_double_round_midpoint",
	"float167_exponent_saturates9999",
	"float167_conv_r4_overflow",
	"float167_nan_fallback",
	"float167_positive_infinity_fallback",
	"float167_negative_infinity_fallback",
}

func singleFloat167NewHex(t *testing.T, value string, width int) uint64 {
	t.Helper()
	if len(value) != width || strings.ToUpper(value) != value {
		t.Fatalf("noncanonical native hex %q, width %d", value, width)
	}
	for _, char := range value {
		if !(char >= '0' && char <= '9') && !(char >= 'A' && char <= 'F') {
			t.Fatalf("invalid native hex %q", value)
		}
	}
	result, err := strconv.ParseUint(value, 16, width*4)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func singleFloat167NewText(t *testing.T, value *string) legacy.Text {
	t.Helper()
	if value == nil {
		return nil
	}
	if len(*value)%4 != 0 {
		t.Fatalf("invalid native UTF16 hex length %d", len(*value))
	}
	text := make(legacy.Text, len(*value)/4)
	for index := range text {
		text[index] = uint16(singleFloat167NewHex(t, (*value)[index*4:index*4+4], 4))
	}
	return text
}

func singleFloat167NewEncode(text legacy.Text) *string {
	if text == nil {
		return nil
	}
	var value strings.Builder
	for _, char := range text {
		fmt.Fprintf(&value, "%04X", char)
	}
	result := value.String()
	return &result
}

func singleFloat167NewGraph(t *testing.T, graph *singleFloat167NewErrorGraph, depth int) {
	t.Helper()
	if graph == nil || depth > 12 || graph.Type == "" || graph.Message == nil {
		t.Fatal("missing or over-deep native error graph")
	}
	singleFloat167NewHex(t, graph.HResult, 8)
	singleFloat167NewText(t, graph.Message)
	singleFloat167NewText(t, graph.ParamName)
	if graph.Inner != nil {
		singleFloat167NewGraph(t, graph.Inner, depth+1)
	}
}

func singleFloat167NewLoad(t *testing.T) singleFloat167NewDocument {
	t.Helper()
	path := os.Getenv("KELIN_TEST_SINGLE_FLOAT167_NATIVE")
	if !filepath.IsAbs(path) {
		t.Fatal("new pinned KELIN_TEST_SINGLE_FLOAT167_NATIVE file is required")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 1<<20 {
		t.Fatalf("native receipt file boundary: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document singleFloat167NewDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	if document.Source != "new CLR2 Float167 numeric vectors only; no old Page/Unit/Main replay" ||
		!strings.HasPrefix(document.Runtime, "2.0.50727.") || document.PointerBytes == nil || *document.PointerBytes != 8 ||
		document.Style == nil || *document.Style != 167 || document.ParseDecimal == nil || *document.ParseDecimal ||
		document.StorageBytes == nil || *document.StorageBytes != 114 || document.Count == nil || *document.Count != 24 ||
		document.BoundaryFailed == nil || *document.BoundaryFailed || len(document.Vectors) != 24 ||
		!strings.EqualFold(document.CoreLocation, `C:\Windows\Microsoft.NET\Framework64\v2.0.50727\mscorlib.dll`) || len(document.Assemblies) == 0 {
		t.Fatal("new native24 scope/runtime/complete reflection boundary differs")
	}
	for index, vector := range document.Vectors {
		if vector.Name != singleFloat167NewNames[index] || vector.BufferNode != vector.Name+":string_to_number" ||
			vector.NativeNode != vector.Name+":number_buffer_to_double" || vector.PublicNode != vector.Name+":public_single_parse" || vector.Input == nil {
			t.Fatalf("new vector membership at %d", index)
		}
		singleFloat167NewText(t, vector.Input)
		fields := []*string{vector.Format.Decimal, vector.Format.Group, vector.Format.PositiveSign, vector.Format.NegativeSign,
			vector.Format.NaN, vector.Format.PositiveInf, vector.Format.NegativeInf}
		if vector.Format.Origin == "" || vector.Format.NegativePattern == nil {
			t.Fatalf("%s missing native NFI identity/negative pattern", vector.Name)
		}
		for _, field := range fields {
			if field == nil {
				t.Fatalf("%s missing native NFI field", vector.Name)
			}
			singleFloat167NewText(t, field)
		}
		switch vector.Buffer.Status {
		case "ok":
			buffer := vector.Buffer
			if buffer.Error != nil || buffer.Precision == nil || *buffer.Precision < 0 || *buffer.Precision > 50 ||
				buffer.Scale == nil || buffer.Sign == nil || buffer.Digits == nil || buffer.Terminator == nil || *buffer.Terminator != 0 {
				t.Fatalf("%s incomplete native buffer", vector.Name)
			}
			if digits := singleFloat167NewText(t, buffer.Digits); len(digits) != int(*buffer.Precision) {
				t.Fatalf("%s native precision/digit length differs", vector.Name)
			}
			if vector.Native.Status != "ok" || vector.Native.Error != nil || vector.Native.Converted == nil {
				t.Fatalf("%s native conversion was not observed", vector.Name)
			}
			singleFloat167NewHex(t, vector.Native.DoubleBits, 16)
			singleFloat167NewHex(t, vector.Native.ConvR4Bits, 8)
		case "error":
			if vector.Buffer.Origin != "original_target" || vector.Buffer.Error == nil || vector.Buffer.Error.Type != "System.FormatException" ||
				vector.Native.Status != "skipped" || vector.Native.Reason != "no_successful_number_buffer" || vector.Native.Error != nil {
				t.Fatalf("%s invalid/unproved native buffer prerequisite, not a format result", vector.Name)
			}
			singleFloat167NewGraph(t, vector.Buffer.Error, 0)
		default:
			t.Fatalf("%s missing native buffer observation", vector.Name)
		}
		if vector.Public.Status == "ok" {
			if vector.Public.Error != nil {
				t.Fatalf("%s public success has an error", vector.Name)
			}
			singleFloat167NewHex(t, vector.Public.SingleBits, 8)
		} else if vector.Public.Status == "error" {
			if vector.Public.Origin != "original_target" || vector.Public.Error == nil ||
				(vector.Public.Error.Type != "System.FormatException" && vector.Public.Error.Type != "System.OverflowException") {
				t.Fatalf("%s unproved public Single boundary", vector.Name)
			}
			singleFloat167NewGraph(t, vector.Public.Error, 0)
		} else {
			t.Fatalf("%s missing public Single observation", vector.Name)
		}
	}
	return document
}

func singleFloat167NewFind(t *testing.T, document singleFloat167NewDocument, name string) singleFloat167NewVector {
	t.Helper()
	for _, vector := range document.Vectors {
		if vector.Name == name {
			return vector
		}
	}
	t.Fatalf("missing exact new native vector %s", name)
	return singleFloat167NewVector{}
}

func singleFloat167NewNFI(t *testing.T, vector singleFloat167NewVector, trace *[]string) *linkDesktopSingleNumberFormat {
	t.Helper()
	read := func(name string, field *string) (legacy.Text, error) {
		if trace != nil {
			*trace = append(*trace, name)
		}
		return singleFloat167NewText(t, field), nil
	}
	return &linkDesktopSingleNumberFormat{
		NumberDecimalSeparator: func() (legacy.Text, error) { return read("NumberDecimalSeparator", vector.Format.Decimal) },
		NumberGroupSeparator:   func() (legacy.Text, error) { return read("NumberGroupSeparator", vector.Format.Group) },
		ReadTextField: func(name string) (legacy.Text, error) {
			switch name {
			case "positiveSign":
				return read(name, vector.Format.PositiveSign)
			case "negativeSign":
				return read(name, vector.Format.NegativeSign)
			default:
				return nil, linkDesktopStateObjectPending("undeclared NFI fixture field " + name)
			}
		},
		ReadInt32Field: func(name string) (int32, error) {
			if name != "numberNegativePattern" {
				return 0, linkDesktopStateObjectPending("undeclared NFI fixture field " + name)
			}
			if trace != nil {
				*trace = append(*trace, name)
			}
			return *vector.Format.NegativePattern, nil
		},
		PositiveInfinitySymbol: func() (legacy.Text, error) { return read("PositiveInfinitySymbol", vector.Format.PositiveInf) },
		NegativeInfinitySymbol: func() (legacy.Text, error) { return read("NegativeInfinitySymbol", vector.Format.NegativeInf) },
		NaNSymbol:              func() (legacy.Text, error) { return read("NaNSymbol", vector.Format.NaN) },
	}
}

func singleFloat167NewBuffer(t *testing.T, vector singleFloat167NewVector, buffer linkDesktopSingleNumberBuffer) {
	t.Helper()
	want := vector.Buffer
	if want.Status != "ok" || buffer.Precision != *want.Precision || buffer.Scale != *want.Scale || buffer.Negative != *want.Sign ||
		!slices.Equal(buffer.Digits[:buffer.Precision], singleFloat167NewText(t, want.Digits)) || buffer.Digits[buffer.Precision] != 0 {
		t.Fatalf("%s native NUMBER mismatch: %+v", vector.Name, buffer)
	}
}

type singleFloat167NewFixtureError struct {
	Graph singleFloat167NewErrorGraph
}

func (e *singleFloat167NewFixtureError) Error() string { return "declared CLR fixture " + e.Graph.Type }

func singleFloat167NewRuntime(t *testing.T, document singleFloat167NewDocument, vector singleFloat167NewVector, trace *[]string, nativeCalls *int) linkDesktopSingleFloat167Runtime {
	t.Helper()
	resources := map[string]*singleFloat167NewErrorGraph{}
	for _, row := range document.Vectors {
		if row.Buffer.Status == "error" && row.Buffer.Error.Type == "System.FormatException" {
			resources["Format_InvalidString"] = row.Buffer.Error
		}
		if row.Public.Status == "error" && row.Public.Error.Type == "System.OverflowException" {
			resources["Overflow_Single"] = row.Public.Error
		}
	}
	if resources["Format_InvalidString"] == nil || resources["Overflow_Single"] == nil {
		t.Fatal("new native fixture lacks format/overflow templates")
	}
	constructor := func(key, name string, message legacy.Text) error {
		if trace != nil {
			*trace = append(*trace, name)
		}
		prototype := resources[key]
		return &singleFloat167NewFixtureError{Graph: singleFloat167NewErrorGraph{
			Type: prototype.Type, HResult: prototype.HResult, Message: singleFloat167NewEncode(message),
		}}
	}
	return linkDesktopSingleFloat167Runtime{
		// This exact-vector mapping is ONLY a raw native DOUBLE fixture. It is
		// not a general converter and must never be installed into production.
		NumberBufferToDouble: func(raw [114]byte) (float64, bool, error) {
			if nativeCalls != nil {
				*nativeCalls = *nativeCalls + 1
			}
			if vector.Buffer.Status != "ok" || vector.Native.Status != "ok" {
				t.Fatalf("%s called native fixture after a format failure", vector.Name)
			}
			want := vector.Buffer
			if int32(binary.LittleEndian.Uint32(raw[:4])) != *want.Precision || int32(binary.LittleEndian.Uint32(raw[4:8])) != *want.Scale ||
				binary.LittleEndian.Uint32(raw[8:12]) != map[bool]uint32{false: 0, true: 1}[*want.Sign] {
				t.Fatalf("%s native fixture received different packed NUMBER header", vector.Name)
			}
			digits := singleFloat167NewText(t, want.Digits)
			for i, char := range append(digits, 0) {
				if binary.LittleEndian.Uint16(raw[12+i*2:14+i*2]) != char {
					t.Fatalf("%s native fixture received different effective digit %d", vector.Name, i)
				}
			}
			// The native oracle intentionally does not attest uninitialized tail
			// bytes beyond the precision terminator; neither does this fixture.
			return math.Float64frombits(singleFloat167NewHex(t, vector.Native.DoubleBits, 16)), *vector.Native.Converted, nil
		},
		ResourceString: func(key string) (legacy.Text, error) {
			if trace != nil {
				*trace = append(*trace, "resource:"+key)
			}
			prototype := resources[key]
			if prototype == nil {
				t.Fatalf("unknown Single numeric resource %s", key)
			}
			return singleFloat167NewText(t, prototype.Message), nil
		},
		NewFormatException: func(message legacy.Text) error {
			return constructor("Format_InvalidString", "new:FormatException", message)
		},
		NewOverflowException: func(message legacy.Text) error {
			return constructor("Overflow_Single", "new:OverflowException", message)
		},
		IsFormatException: func(err error) (bool, error) {
			if trace != nil {
				*trace = append(*trace, "is:FormatException")
			}
			fixture, ok := err.(*singleFloat167NewFixtureError)
			return ok && fixture.Graph.Type == "System.FormatException", nil
		},
	}
}

func singleFloat167NewError(t *testing.T, name string, err error, want *singleFloat167NewErrorGraph) {
	t.Helper()
	fixture, ok := err.(*singleFloat167NewFixtureError)
	if !ok || want == nil || !reflect.DeepEqual(fixture.Graph, *want) {
		t.Fatalf("%s managed error differs: %v, want %+v", name, err, want)
	}
}

func TestLinkDesktopSingleFloat167NewNativeBuffers(t *testing.T) {
	document := singleFloat167NewLoad(t)
	for _, vector := range document.Vectors {
		var buffer linkDesktopSingleNumberBuffer
		text := singleFloat167NewText(t, vector.Input)
		index, parsed, err := linkDesktopSingleParseFloat167Number(&buffer, text, singleFloat167NewNFI(t, vector, nil))
		if err != nil || index < 0 || index > len(text) {
			t.Fatalf("%s scanner frontier: index=%d err=%v", vector.Name, index, err)
		}
		accepted := parsed && (index >= len(text) || linkDesktopSingleNumberTrailingZeros(text, index))
		if accepted != (vector.Buffer.Status == "ok") {
			t.Fatalf("%s StringToNumber grammar differs from native: parsed=%v index=%d", vector.Name, parsed, index)
		}
		if accepted {
			singleFloat167NewBuffer(t, vector, buffer)
		}
	}
}

func TestLinkDesktopSingleFloat167NewNativeGrammar(t *testing.T) {
	document := singleFloat167NewLoad(t)
	for _, vector := range document.Vectors {
		trace, nativeCalls := []string{}, 0
		runtime := singleFloat167NewRuntime(t, document, vector, &trace, &nativeCalls)
		runtime.NumberBufferToDouble = nil
		_, err := runtime.number(singleFloat167NewText(t, vector.Input), singleFloat167NewNFI(t, vector, &trace))
		if len(trace) < 2 || !slices.Equal(trace[:2], []string{"NumberDecimalSeparator", "NumberGroupSeparator"}) || nativeCalls != 0 {
			t.Fatalf("%s original getter/native order differs: %v", vector.Name, trace)
		}
		if vector.Buffer.Status == "ok" {
			if !errors.Is(err, errLinkDesktopStateObjectPending) || slices.Contains(trace, "resource:Format_InvalidString") {
				t.Fatalf("%s valid grammar did not reach pending native boundary: %v", vector.Name, err)
			}
		} else {
			singleFloat167NewError(t, vector.Name, err, vector.Buffer.Error)
		}
	}
	for _, name := range []string{"float167_nul_tail", "float167_nul_nonzero_tail"} {
		vector := singleFloat167NewFind(t, document, name)
		text := singleFloat167NewText(t, vector.Input)
		var buffer linkDesktopSingleNumberBuffer
		index, parsed, err := linkDesktopSingleParseFloat167Number(&buffer, text, singleFloat167NewNFI(t, vector, nil))
		if err != nil || !parsed || index != 4 || linkDesktopSingleNumberTrailingZeros(text, index) != (name == "float167_nul_tail") {
			t.Fatalf("%s UTF16 NUL suffix frontier differs", name)
		}
	}
	for _, char := range []uint16{0x20, 9, 10, 11, 12, 13} {
		if !linkDesktopSingleNumberWhite(char) {
			t.Fatalf("missing numeric whitespace %04X", char)
		}
	}
	for _, char := range []uint16{0xa0, 0x85, 0x2000, 0xfeff} {
		if linkDesktopSingleNumberWhite(char) {
			t.Fatalf("numeric whitespace incorrectly uses CLR2 Trim table: %04X", char)
		}
	}
}

func TestLinkDesktopSingleFloat167NewManagedConversion(t *testing.T) {
	document := singleFloat167NewLoad(t)
	for _, vector := range document.Vectors {
		nativeCalls := 0
		runtime := singleFloat167NewRuntime(t, document, vector, nil, &nativeCalls)
		value, err := runtime.number(singleFloat167NewText(t, vector.Input), singleFloat167NewNFI(t, vector, nil))
		if vector.Buffer.Status == "error" {
			singleFloat167NewError(t, vector.Name, err, vector.Buffer.Error)
			if nativeCalls != 0 {
				t.Fatalf("%s native entered after format error", vector.Name)
			}
			continue
		}
		if nativeCalls != 1 {
			t.Fatalf("%s native call count %d", vector.Name, nativeCalls)
		}
		conv := uint32(singleFloat167NewHex(t, vector.Native.ConvR4Bits, 8))
		if !*vector.Native.Converted || conv&0x7fffffff == 0x7f800000 {
			if vector.Public.Status != "error" || vector.Public.Error.Type != "System.OverflowException" {
				t.Fatalf("%s raw native overflow has different public result", vector.Name)
			}
			singleFloat167NewError(t, vector.Name, err, vector.Public.Error)
		} else if err != nil || vector.Public.Status != "ok" || math.Float32bits(value) != conv ||
			math.Float32bits(value) != uint32(singleFloat167NewHex(t, vector.Public.SingleBits, 8)) {
			t.Fatalf("%s NUMBER->DOUBLE->Single mismatch: bits=%08X err=%v", vector.Name, math.Float32bits(value), err)
		}
	}
}

func TestLinkDesktopSingleFloat167NewSymbolFallback(t *testing.T) {
	document := singleFloat167NewLoad(t)
	for _, vector := range document.Vectors {
		trace, nativeCalls := []string{}, 0
		runtime := singleFloat167NewRuntime(t, document, vector, &trace, &nativeCalls)
		var created error
		constructor := runtime.NewFormatException
		runtime.NewFormatException = func(message legacy.Text) error { created = constructor(message); return created }
		value, err := runtime.parse(singleFloat167NewText(t, vector.Input), singleFloat167NewNFI(t, vector, &trace))
		if vector.Public.Status == "ok" {
			if err != nil || math.Float32bits(value) != uint32(singleFloat167NewHex(t, vector.Public.SingleBits, 8)) {
				t.Fatalf("%s public parse mismatch: bits=%08X err=%v", vector.Name, math.Float32bits(value), err)
			}
		} else {
			singleFloat167NewError(t, vector.Name, err, vector.Public.Error)
			if vector.Buffer.Status == "error" && err != created {
				t.Fatalf("%s no-match fallback did not rethrow original format error", vector.Name)
			}
		}
		if vector.Public.Status == "error" && vector.Public.Error.Type == "System.OverflowException" &&
			(slices.Contains(trace, "PositiveInfinitySymbol") || slices.Contains(trace, "NegativeInfinitySymbol") || slices.Contains(trace, "NaNSymbol")) {
			t.Fatalf("%s overflow incorrectly entered FormatException-only symbol fallback", vector.Name)
		}
		var suffix []string
		switch vector.Name {
		case "float167_positive_infinity_fallback":
			suffix = []string{"PositiveInfinitySymbol"}
		case "float167_negative_infinity_fallback":
			suffix = []string{"PositiveInfinitySymbol", "NegativeInfinitySymbol"}
		case "float167_nan_fallback":
			suffix = []string{"PositiveInfinitySymbol", "NegativeInfinitySymbol", "NaNSymbol"}
		}
		if suffix != nil && (nativeCalls != 0 || len(trace) < len(suffix) || !slices.Equal(trace[len(trace)-len(suffix):], suffix)) {
			t.Fatalf("%s lazy symbol getter order differs: %v", vector.Name, trace)
		}
	}
}

func TestLinkDesktopSingleFloat167NewDoubleRoundOrder(t *testing.T) {
	document := singleFloat167NewLoad(t)
	vector := singleFloat167NewFind(t, document, "float167_double_round_midpoint")
	if vector.Buffer.Status != "ok" || vector.Native.Status != "ok" || !*vector.Native.Converted || vector.Public.Status != "ok" {
		t.Fatal("midpoint native NUMBER/DOUBLE/public Single evidence incomplete")
	}
	double := math.Float64frombits(singleFloat167NewHex(t, vector.Native.DoubleBits, 16))
	want := uint32(singleFloat167NewHex(t, vector.Public.SingleBits, 8))
	conv := uint32(singleFloat167NewHex(t, vector.Native.ConvR4Bits, 8))
	if math.Float32bits(float32(double)) != conv || conv != want {
		t.Fatal("midpoint original native DOUBLE conv.r4 differs from public Single")
	}
	// ParseFloat32 is a contrast ONLY. Production still requires the true CLR2
	// NumberBufferToDouble provider, not this Go parser or a fixture lookup.
	direct, err := strconv.ParseFloat(singleFloat167NewText(t, vector.Input).String(), 32)
	if err != nil || math.Float32bits(float32(direct)) == want {
		t.Fatalf("midpoint no longer distinguishes direct decimal->float32: %v", err)
	}
	nativeCalls := 0
	value, err := singleFloat167NewRuntime(t, document, vector, nil, &nativeCalls).parse(
		singleFloat167NewText(t, vector.Input), singleFloat167NewNFI(t, vector, nil))
	if err != nil || nativeCalls != 1 || math.Float32bits(value) != want {
		t.Fatalf("managed midpoint pipeline differs: nativeCalls=%d bits=%08X err=%v", nativeCalls, math.Float32bits(value), err)
	}
}

func TestLinkDesktopSingleFloat167NewPendingFrontiers(t *testing.T) {
	document := singleFloat167NewLoad(t)
	vector := singleFloat167NewFind(t, document, "float167_invariant_decimal")
	text := singleFloat167NewText(t, vector.Input)
	nativeCalls, predicateCalls, symbolCalls := 0, 0, 0
	runtime := singleFloat167NewRuntime(t, document, vector, nil, &nativeCalls)
	runtime.NumberBufferToDouble = nil
	runtime.IsFormatException = func(error) (bool, error) { predicateCalls++; return true, nil }
	nfi := singleFloat167NewNFI(t, vector, nil)
	nfi.PositiveInfinitySymbol = func() (legacy.Text, error) { symbolCalls++; return legacy.TextFromString("12.5000"), nil }
	if _, err := runtime.parse(text, nfi); !errors.Is(err, errLinkDesktopStateObjectPending) || predicateCalls != 0 || symbolCalls != 0 {
		t.Fatalf("missing native provider was hidden by format fallback: %v", err)
	}
	nfi.NumberDecimalSeparator = nil
	if _, err := runtime.parse(text, nfi); !errors.Is(err, errLinkDesktopStateObjectPending) || predicateCalls != 0 {
		t.Fatalf("missing decimal getter was hidden: %v", err)
	}
	nfi = singleFloat167NewNFI(t, vector, nil)
	nfi.NumberGroupSeparator = nil
	if _, err := runtime.parse(text, nfi); !errors.Is(err, errLinkDesktopStateObjectPending) || predicateCalls != 0 {
		t.Fatalf("unused group getter was bypassed: %v", err)
	}
	nfi = singleFloat167NewNFI(t, vector, nil)
	nfi.ReadTextField = nil
	if _, err := runtime.parse(text, nfi); !errors.Is(err, errLinkDesktopStateObjectPending) || predicateCalls != 0 {
		t.Fatalf("missing sign field reader was hidden: %v", err)
	}
	if _, err := runtime.parse(nil, singleFloat167NewNFI(t, vector, nil)); !errors.Is(err, errLinkDesktopStateObjectPending) || predicateCalls != 0 {
		t.Fatalf("missing ArgumentNull constructor was hidden: %v", err)
	}
	bad := singleFloat167NewFind(t, document, "float167_nan_fallback")
	runtime = singleFloat167NewRuntime(t, document, bad, nil, &nativeCalls)
	runtime.ResourceString = nil
	runtime.IsFormatException = func(error) (bool, error) { predicateCalls++; return true, nil }
	if _, err := runtime.parse(singleFloat167NewText(t, bad.Input), singleFloat167NewNFI(t, bad, nil)); !errors.Is(err, errLinkDesktopStateObjectPending) || predicateCalls != 0 {
		t.Fatalf("missing format resource was converted to a compatible symbol: %v", err)
	}
	runtime = singleFloat167NewRuntime(t, document, bad, nil, &nativeCalls)
	runtime.NewFormatException = func(legacy.Text) error { return nil }
	if _, err := runtime.parse(singleFloat167NewText(t, bad.Input), singleFloat167NewNFI(t, bad, nil)); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("null exception constructor did not stay pending: %v", err)
	}
	runtime = singleFloat167NewRuntime(t, document, bad, nil, &nativeCalls)
	runtime.IsFormatException = nil
	if _, err := runtime.parse(singleFloat167NewText(t, bad.Input), singleFloat167NewNFI(t, bad, nil)); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing FormatException predicate did not stay pending: %v", err)
	}
	pattern := singleFloat167NewFind(t, document, "float167_sign_space_pattern2")
	trace := []string{}
	nfi = singleFloat167NewNFI(t, pattern, &trace)
	nfi.ReadInt32Field = nil
	buffer := linkDesktopSingleNumberBuffer{Precision: 7, Scale: 90, Negative: true}
	_, _, err := linkDesktopSingleParseFloat167Number(&buffer, singleFloat167NewText(t, pattern.Input), nfi)
	if !errors.Is(err, errLinkDesktopStateObjectPending) || buffer.Scale != 0 || !buffer.Negative || buffer.Precision != 7 ||
		!slices.Equal(trace, []string{"NumberDecimalSeparator", "NumberGroupSeparator", "positiveSign", "negativeSign"}) {
		t.Fatalf("sign-space field frontier/partial buffer/order differs: %+v trace=%v err=%v", buffer, trace, err)
	}
}
