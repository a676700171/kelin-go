package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeDefaultsTestInput() NativeAdminDefaultsInput {
	var input NativeAdminDefaultsInput
	for field := range input.Params {
		input.Params[field] = legacy.Text{}
	}
	return input
}

func nativeDefaultsTestFallbacks() map[int]string {
	values := map[int]string{}
	for _, field := range []int{0, 1, 2, 3, 4, 5, 6, 7, 9, 13, 14, 15, 17, 18, 19, 23, 24, 25, 26, 27, 28, 30, 31, 36, 37, 38, 39, 46, 52, 53, 54, 57, 60, 66} {
		values[field] = "0"
	}
	for field, fallback := range map[int]string{8: "130", 22: "1000", 40: "1", 47: "5", 48: "16", 49: "50", 50: "50", 51: "1", 55: "1", 56: "1", 65: "1"} {
		values[field] = fallback
	}
	return values
}

func nativeDefaultsTestError(t *testing.T, result NativeAdminDefaultsResult, err error, kind NativeAdminDefaultsErrorKind, field int) {
	t.Helper()
	var typed *NativeAdminDefaultsError
	if !errors.As(err, &typed) || typed.Kind != kind || typed.Field != field {
		t.Fatalf("error = %v, want %s at %d", err, kind, field)
	}
	if result.Version != nil {
		t.Fatal("error exposed a partial Version")
	}
	for _, value := range result.Params {
		if value != nil {
			t.Fatal("error exposed partial Params")
		}
	}
	category := ErrNativeAdminDefaultsUnsupported
	if kind == NativeAdminDefaultsMissingField || kind == NativeAdminDefaultsInvalidInt32 {
		category = ErrNativeAdminDefaultsInput
	}
	if !errors.Is(err, category) {
		t.Fatal("missing typed error category", err)
	}
}

func TestNativeAdminDefaultsAll67Defaults(t *testing.T) {
	result, err := NormalizeNativeAdminDefaults(nativeDefaultsTestInput())
	if err != nil {
		t.Fatal(err)
	}
	expected := make([]string, 67)
	for field, fallback := range nativeDefaultsTestFallbacks() {
		expected[field] = fallback
	}
	expected[29] = "这家伙很懒，什么都没留下！"
	for field, value := range result.Params {
		if value == nil || value.String() != expected[field] {
			t.Fatalf("par%d = %q, want %q", field, value.String(), expected[field])
		}
	}
	if result.Version.String() != strings.Join(expected, "|") || strings.Count(result.Version.String(), "|") != 66 {
		t.Fatal("Version did not pack all 67 fields in order")
	}
}

func TestNativeAdminDefaultsPacksEveryDistinctFieldInOrder(t *testing.T) {
	input := nativeDefaultsTestInput()
	expected := make([]string, 67)
	for field := range input.Params {
		expected[field] = fmt.Sprint(1000 + field)
		input.Params[field] = legacy.TextFromString(expected[field])
	}
	expected[8], expected[9] = "500", "500"
	result, err := NormalizeNativeAdminDefaults(input)
	if err != nil {
		t.Fatal(err)
	}
	for field, value := range result.Params {
		if value.String() != expected[field] {
			t.Fatalf("par%d = %q, want %q", field, value.String(), expected[field])
		}
	}
	if result.Version.String() != strings.Join(expected, "|") {
		t.Fatal("complete 67-field order or a hidden field changed")
	}
}

func TestNativeAdminDefaultsMissingEachFieldIncluding64(t *testing.T) {
	for field := 0; field < 67; field++ {
		t.Run(fmt.Sprint(field), func(t *testing.T) {
			input := nativeDefaultsTestInput()
			input.Params[field] = nil
			result, err := NormalizeNativeAdminDefaults(input)
			nativeDefaultsTestError(t, result, err, NativeAdminDefaultsMissingField, field)
		})
	}
}

func TestNativeAdminDefaultsEveryNumericFallbackAndNegativeRejection(t *testing.T) {
	for field, fallback := range nativeDefaultsTestFallbacks() {
		for _, invalid := range []string{"", "nonnumeric", "-0", " -12 ", "1.0", "1,000", "1e2", "１２", "9223372036854775808", "0|1"} {
			t.Run(fmt.Sprintf("%d/%q", field, invalid), func(t *testing.T) {
				input := nativeDefaultsTestInput()
				input.Params[field] = legacy.TextFromString(invalid)
				result, err := NormalizeNativeAdminDefaults(input)
				if err != nil || result.Params[field].String() != fallback {
					t.Fatalf("par%d = %q, err %v, want %q", field, result.Params[field].String(), err, fallback)
				}
			})
		}
	}
}

func TestNativeAdminDefaultsNumericSpellingAndNoEnumWhitelist(t *testing.T) {
	input := nativeDefaultsTestInput()
	for field := range nativeDefaultsTestFallbacks() {
		input.Params[field] = legacy.TextFromString("  +0007  ")
	}
	input.Params[8] = legacy.TextFromString(" +00130 ")
	result, err := NormalizeNativeAdminDefaults(input)
	if err != nil {
		t.Fatal(err)
	}
	for field := range nativeDefaultsTestFallbacks() {
		expected := "  +0007  "
		if field == 8 {
			expected = " +00130 "
		}
		if field == 57 {
			expected = "  +0"
		}
		if result.Params[field].String() != expected {
			t.Fatalf("par%d spelling changed to %q", field, result.Params[field].String())
		}
	}
	// These select/text fields have no source numeric normalization at all.
	for _, field := range []int{32, 33, 34, 41, 58, 59, 61, 62, 63, 64} {
		input.Params[field] = legacy.TextFromString(" -nonnumeric &amp; ")
	}
	input.Params[58] = legacy.TextFromString(" ")
	input.Params[59] = legacy.TextFromString("first@example.test;second@example.test")
	result, err = NormalizeNativeAdminDefaults(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []int{32, 33, 34, 41, 58, 59, 61, 62, 63, 64} {
		if !slices.Equal(result.Params[field], input.Params[field]) {
			t.Fatalf("raw par%d was normalized or entity-encoded", field)
		}
	}
}

func TestNativeAdminDefaultsInt32ClampsAndOverflow(t *testing.T) {
	for _, tc := range []struct {
		field       int
		value, want string
		overflow    bool
	}{
		{5, "0", "0", false}, {5, "1000000", "1000000", false}, {5, "1000001", "1000000", false},
		{5, "2147483647", "1000000", false}, {5, "2147483648", "", true},
		{8, "0", "50", false}, {8, "49", "50", false}, {8, "050", "050", false},
		{8, "500", "500", false}, {8, "501", "500", false}, {8, "2147483647", "500", false}, {8, "2147483648", "", true},
		{9, "0", "0", false}, {9, "1", "1", false}, {9, "500", "500", false},
		{9, "501", "500", false}, {9, "2147483647", "500", false}, {9, "2147483648", "", true},
	} {
		t.Run(fmt.Sprintf("%d/%s", tc.field, tc.value), func(t *testing.T) {
			input := nativeDefaultsTestInput()
			input.Params[tc.field] = legacy.TextFromString(tc.value)
			result, err := NormalizeNativeAdminDefaults(input)
			if tc.overflow {
				nativeDefaultsTestError(t, result, err, NativeAdminDefaultsInvalidInt32, tc.field)
				if !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("missing Int32 overflow cause")
				}
				return
			}
			if err != nil || result.Params[tc.field].String() != tc.want {
				t.Fatalf("result %q, err %v, want %q", result.Params[tc.field].String(), err, tc.want)
			}
		})
	}
	input := nativeDefaultsTestInput()
	input.Params[51] = legacy.TextFromString("9223372036854775807")
	result, err := NormalizeNativeAdminDefaults(input)
	if err != nil || result.Params[51].String() != "9223372036854775807" {
		t.Fatal("numeric fields without an Int32 parse were narrowed", err)
	}
}

func TestNativeAdminDefaultsDelimiterRulesAndAmbiguity(t *testing.T) {
	input := nativeDefaultsTestInput()
	expected := map[int]string{}
	for _, field := range []int{10, 11} {
		input.Params[field] = legacy.TextFromString("&lt;x&gt;|tail")
		expected[field] = "&lt;x&gt;｜tail"
	}
	for _, field := range []int{12, 16, 20, 21, 29} {
		input.Params[field] = legacy.TextFromString("left|right")
		expected[field] = "leftright"
	}
	for _, field := range []int{35, 42, 43, 44, 45} {
		input.Params[field] = legacy.TextFromString("1|3|7")
		expected[field] = "1,3,7"
	}
	result, err := NormalizeNativeAdminDefaults(input)
	if err != nil {
		t.Fatal(err)
	}
	for field, want := range expected {
		if result.Params[field].String() != want {
			t.Fatalf("par%d delimiter result %q, want %q", field, result.Params[field].String(), want)
		}
	}
	for _, field := range []int{32, 33, 34, 41, 58, 59, 61, 62, 63, 64} {
		t.Run(fmt.Sprint(field), func(t *testing.T) {
			input := nativeDefaultsTestInput()
			input.Params[field] = legacy.TextFromString("opaque|value")
			result, err := NormalizeNativeAdminDefaults(input)
			nativeDefaultsTestError(t, result, err, NativeAdminDefaultsUnsupportedDelimiter, field)
			if strings.Contains(err.Error(), "opaque") {
				t.Fatal("error leaked a submitted value")
			}
		})
	}
}

func TestNativeAdminDefaultsSignatureUTF16AndCacheRawLeft(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"|", "这家伙很懒，什么都没留下！"},
		{strings.Repeat("a", 51), strings.Repeat("a", 50)},
		{strings.Repeat("中", 51), strings.Repeat("中", 50)},
		{strings.Repeat("😀", 26), strings.Repeat("😀", 25)},
		{strings.Repeat("a", 48) + "😀z", strings.Repeat("a", 48) + "😀"},
	} {
		input := nativeDefaultsTestInput()
		input.Params[29] = legacy.TextFromString(tc.value)
		result, err := NormalizeNativeAdminDefaults(input)
		if err != nil || result.Params[29].String() != tc.want {
			t.Fatal("signature did not follow UTF-16 left50", err)
		}
	}
	input := nativeDefaultsTestInput()
	input.Params[29] = legacy.TextFromString(strings.Repeat("a", 49) + "😀")
	result, err := NormalizeNativeAdminDefaults(input)
	nativeDefaultsTestError(t, result, err, NativeAdminDefaultsUnsupportedUnicode, 29)
	for _, tc := range []struct{ value, want string }{{"123456", "1234"}, {"+12345", "+123"}, {"    12345", "    "}, {"-12345", "0"}} {
		input := nativeDefaultsTestInput()
		input.Params[57] = legacy.TextFromString(tc.value)
		result, err := NormalizeNativeAdminDefaults(input)
		if err != nil || result.Params[57].String() != tc.want {
			t.Fatalf("cache raw-left result %q, err %v, want %q", result.Params[57].String(), err, tc.want)
		}
	}
}

func TestNativeAdminDefaultsRejectsUnpairedSurrogates(t *testing.T) {
	for _, value := range []legacy.Text{{0xd800}, {0xdc00}, {0xdc00, 0xd800}, {'a', 0xd800, 'b'}} {
		for _, field := range []int{1, 29, 64} {
			input := nativeDefaultsTestInput()
			input.Params[field] = value
			result, err := NormalizeNativeAdminDefaults(input)
			nativeDefaultsTestError(t, result, err, NativeAdminDefaultsUnsupportedUnicode, field)
		}
	}
	input := nativeDefaultsTestInput()
	input.Params[64] = legacy.Text{0xd83d, 0xde00, 0, 'x'}
	result, err := NormalizeNativeAdminDefaults(input)
	if err != nil || !slices.Equal(result.Params[64], input.Params[64]) {
		t.Fatal("valid surrogate pair or embedded NUL was changed", err)
	}
}

func TestNativeAdminDefaultsUnicodeWholeVersion4000(t *testing.T) {
	expected := make([]string, 67)
	for field, value := range nativeDefaultsTestFallbacks() {
		expected[field] = value
	}
	expected[29] = "这家伙很懒，什么都没留下！"
	baselineUnits := len(legacy.TextFromString(strings.Join(expected, "|")))
	for _, units := range []int{3999, 4000, 4001} {
		for _, fill := range []string{"a", "中"} {
			t.Run(fmt.Sprintf("%d/%s", units, fill), func(t *testing.T) {
				input := nativeDefaultsTestInput()
				input.Params[58] = legacy.TextFromString(strings.Repeat(fill, units-baselineUnits))
				result, err := NormalizeNativeAdminDefaults(input)
				if units == 4001 {
					nativeDefaultsTestError(t, result, err, NativeAdminDefaultsUnsupportedLength, -1)
					return
				}
				if err != nil || len(result.Version) != units || !slices.Equal(result.Params[58], input.Params[58]) {
					t.Fatalf("Unicode units %d, err %v, want %d", len(result.Version), err, units)
				}
			})
		}
	}
	input := nativeDefaultsTestInput()
	remaining := 4000 - baselineUnits
	input.Params[58] = legacy.TextFromString(strings.Repeat("😀", remaining/2) + strings.Repeat("a", remaining%2))
	result, err := NormalizeNativeAdminDefaults(input)
	if err != nil || len(result.Version) != 4000 {
		t.Fatal("supplementary characters were not counted as two UTF-16 units", err)
	}
}

func TestNativeAdminDefaultsForcedAuditAndOpaque64(t *testing.T) {
	for _, forced := range []bool{false, true} {
		for _, submitted := range []string{"0", "1", "2", "-1", "invalid"} {
			input := nativeDefaultsTestInput()
			input.ForceAudit = forced
			input.Params[30] = legacy.TextFromString(submitted)
			input.Params[64] = legacy.TextFromString("server-original-key")
			result, err := NormalizeNativeAdminDefaults(input)
			want := submitted
			if submitted == "-1" || submitted == "invalid" {
				want = "0"
			}
			if forced {
				want = "1"
			}
			if err != nil || result.Params[30].String() != want || !slices.Equal(result.Params[64], input.Params[64]) {
				t.Fatal("forced audit or preserved server par64 changed", err)
			}
		}
	}
}

func TestNativeAdminDefaultsNeverMutatesOrSharesBuffers(t *testing.T) {
	input := nativeDefaultsTestInput()
	input.Params[8] = legacy.TextFromString("501")
	input.Params[10] = legacy.TextFromString("top|tail")
	input.Params[29] = legacy.TextFromString(strings.Repeat("a", 51))
	input.Params[64] = legacy.TextFromString("original-key")
	var before [67]legacy.Text
	for field, value := range input.Params {
		before[field] = append(legacy.Text{}, value...)
	}
	result, err := NormalizeNativeAdminDefaults(input)
	if err != nil || !reflect.DeepEqual(input.Params, before) {
		t.Fatal("normalization mutated its input", err)
	}
	version := append(legacy.Text{}, result.Version...)
	result.Params[64][0] = 'X'
	if !reflect.DeepEqual(input.Params, before) || !slices.Equal(version, result.Version) {
		t.Fatal("result fields shared input or Version buffers")
	}
	result.Version[0] = 'X'
	if result.Params[0].String() != "0" {
		t.Fatal("Version shared a field buffer")
	}
}
