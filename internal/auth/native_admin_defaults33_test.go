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

func nativeDefaults33TestInput() NativeAdminDefaults33Input {
	var input NativeAdminDefaults33Input
	for field := range input.Params {
		input.Params[field] = legacy.Text{}
	}
	return input
}

func nativeDefaults33TestFallbacks() map[int]string {
	values := map[int]string{22: "1000", 8: "50"}
	for _, field := range []int{0, 1, 2, 3, 4, 5, 6, 7, 9, 13, 14, 15, 17, 18, 19, 23, 24, 25, 26, 27, 28, 30, 31} {
		values[field] = "0"
	}
	return values
}

func nativeDefaults33TestError(t *testing.T, result NativeAdminDefaults33Result, err error, kind NativeAdminDefaults33ErrorKind, field int) {
	t.Helper()
	var typed *NativeAdminDefaults33Error
	if !errors.As(err, &typed) || typed.Kind != kind || typed.Field != field {
		t.Fatalf("error %v, want %s at %d", err, kind, field)
	}
	if result.Version != nil {
		t.Fatal("failed normalization exposed a Version")
	}
	for _, value := range result.Params {
		if value != nil {
			t.Fatal("failed normalization exposed partial Params")
		}
	}
	want := ErrNativeAdminDefaults33Unsupported
	if kind == NativeAdminDefaults33MissingField || kind == NativeAdminDefaults33InvalidInt32 {
		want = ErrNativeAdminDefaults33Input
	}
	if !errors.Is(err, want) {
		t.Fatal("typed error category missing", err)
	}
}

func TestNativeAdminDefaults33AllDefaultsAndCompleteOrder(t *testing.T) {
	expected := make([]string, 33)
	for field, fallback := range nativeDefaults33TestFallbacks() {
		expected[field] = fallback
	}
	expected[29] = "这家伙很懒，什么都没留下！"
	result, err := NormalizeNativeAdminDefaults33(nativeDefaults33TestInput())
	if err != nil || result.Version.String() != strings.Join(expected, "|") {
		t.Fatal("old 33 defaults changed", err)
	}
	for field, value := range result.Params {
		if value == nil || value.String() != expected[field] {
			t.Fatal("default mismatch", field, value.String())
		}
	}
	input := nativeDefaults33TestInput()
	for field := range input.Params {
		expected[field] = fmt.Sprint(1000 + field)
		input.Params[field] = legacy.TextFromString(expected[field])
	}
	expected[8], expected[9] = "500", "500"
	result, err = NormalizeNativeAdminDefaults33(input)
	if err != nil || result.Version.String() != strings.Join(expected, "|") || strings.Count(result.Version.String(), "|") != 32 {
		t.Fatal("33-field order/count changed or expanded to 67", err)
	}
}

func TestNativeAdminDefaults33MissingEveryField(t *testing.T) {
	for field := 0; field < 33; field++ {
		t.Run(fmt.Sprint(field), func(t *testing.T) {
			input := nativeDefaults33TestInput()
			input.Params[field] = nil
			result, err := NormalizeNativeAdminDefaults33(input)
			nativeDefaults33TestError(t, result, err, NativeAdminDefaults33MissingField, field)
		})
	}
}

func TestNativeAdminDefaults33NumericFallbacksAndSignedSpelling(t *testing.T) {
	for field, fallback := range nativeDefaults33TestFallbacks() {
		for _, invalid := range []string{"", "nonnumeric", "1.0", "1,000", "1e3", "１２", "9223372036854775808", "-9223372036854775809", "1|2"} {
			input := nativeDefaults33TestInput()
			input.Params[field] = legacy.TextFromString(invalid)
			result, err := NormalizeNativeAdminDefaults33(input)
			if err != nil || result.Params[field].String() != fallback {
				t.Fatalf("par%d invalid %q result %q, err %v, want %q", field, invalid, result.Params[field].String(), err, fallback)
			}
		}
		for _, valid := range []string{" -0007 ", "-0", " +0007 "} {
			input := nativeDefaults33TestInput()
			input.Params[field] = legacy.TextFromString(valid)
			result, err := NormalizeNativeAdminDefaults33(input)
			want := valid
			if field == 8 {
				want = "50"
			}
			if err != nil || result.Params[field].String() != want {
				t.Fatalf("signed par%d %q result %q, err %v", field, valid, result.Params[field].String(), err)
			}
		}
	}
	input := nativeDefaults33TestInput()
	input.Params[0] = legacy.TextFromString("-9223372036854775808")
	input.Params[1] = legacy.Text{'0', 0, 0}
	result, err := NormalizeNativeAdminDefaults33(input)
	if err != nil || result.Params[0].String() != "-9223372036854775808" || !slices.Equal(result.Params[1], input.Params[1]) {
		t.Fatal("raw signed Int64 or original numeric NUL suffix changed", err)
	}
}

func TestNativeAdminDefaults33Int32BoundariesAndOnlyOriginalClamps(t *testing.T) {
	for _, tc := range []struct {
		field       int
		value, want string
		overflow    bool
	}{
		{5, "10000", "10000", false}, {5, "10001", "10000", false}, {5, "1000000", "10000", false},
		{5, "-2147483648", "-2147483648", false}, {5, "2147483647", "10000", false}, {5, "2147483648", "", true}, {5, "-2147483649", "", true},
		{8, "invalid", "50", false}, {8, "-1", "50", false}, {8, "49", "50", false}, {8, "050", "050", false},
		{8, "500", "500", false}, {8, "501", "500", false}, {8, "-2147483648", "50", false}, {8, "2147483648", "", true}, {8, "-2147483649", "", true},
		{9, "-2147483648", "-2147483648", false}, {9, "-0007", "-0007", false}, {9, "0", "0", false},
		{9, "500", "500", false}, {9, "501", "500", false}, {9, "2147483648", "", true}, {9, "-2147483649", "", true},
	} {
		t.Run(fmt.Sprintf("%d/%s", tc.field, tc.value), func(t *testing.T) {
			input := nativeDefaults33TestInput()
			input.Params[tc.field] = legacy.TextFromString(tc.value)
			result, err := NormalizeNativeAdminDefaults33(input)
			if tc.overflow {
				nativeDefaults33TestError(t, result, err, NativeAdminDefaults33InvalidInt32, tc.field)
				if !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("Int32 overflow cause missing")
				}
				return
			}
			if err != nil || result.Params[tc.field].String() != tc.want {
				t.Fatalf("par%d result %q, err %v, want %q", tc.field, result.Params[tc.field].String(), err, tc.want)
			}
		})
	}
}

func TestNativeAdminDefaults33DelimitersAndCP936BestFitAmbiguity(t *testing.T) {
	input := nativeDefaults33TestInput()
	for _, field := range []int{10, 11, 12, 16, 20, 21, 29} {
		input.Params[field] = legacy.TextFromString("left|right")
	}
	result, err := NormalizeNativeAdminDefaults33(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []int{10, 11, 12, 16, 20, 21, 29} {
		want := "leftright"
		if field == 10 || field == 11 {
			want = "left｜right"
		}
		if result.Params[field].String() != want {
			t.Fatal("old delimiter transform changed", field)
		}
	}
	input = nativeDefaults33TestInput()
	input.Params[32] = legacy.TextFromString("opaque|value")
	result, err = NormalizeNativeAdminDefaults33(input)
	nativeDefaults33TestError(t, result, err, NativeAdminDefaults33UnsupportedDelimiter, 32)
	if strings.Contains(err.Error(), "opaque") {
		t.Fatal("error leaked submitted data")
	}
	// The saved CP936 best-fit table maps U+00A6 to ASCII |, not to itself.
	for _, field := range []int{10, 12, 29, 32} {
		input = nativeDefaults33TestInput()
		input.Params[field] = legacy.TextFromString("left¦right")
		result, err = NormalizeNativeAdminDefaults33(input)
		nativeDefaults33TestError(t, result, err, NativeAdminDefaults33UnsupportedDelimiter, field)
	}
}

func TestNativeAdminDefaults33ParameterValuesAreNotRawSQLGrammar(t *testing.T) {
	for _, value := range []string{"unescaped'quote", "two''quotes", "x'; DELETE FROM user; --"} {
		input := nativeDefaults33TestInput()
		input.Params[32] = legacy.TextFromString(value)
		result, err := NormalizeNativeAdminDefaults33(input)
		if err != nil || result.Params[32].String() != value || !strings.HasSuffix(result.Version.String(), "|"+value) {
			t.Fatal("data API imposed old raw-SQL literal grammar", err)
		}
	}
}

func TestNativeAdminDefaults33EffectiveNonNCP936NotUnicode67(t *testing.T) {
	input := nativeDefaults33TestInput()
	input.Params[32] = legacy.TextFromString("A中😀Z")
	result, err := NormalizeNativeAdminDefaults33(input)
	if err != nil || result.Params[32].String() != "A中??Z" || !strings.HasSuffix(result.Version.String(), "|A中??Z") {
		t.Fatal("33 effective CP936 storage was silently replaced with Unicode", err)
	}
	if input.Params[32].String() != "A中😀Z" {
		t.Fatal("CP936 conversion modified its input")
	}
	encoded, err := legacy.EncodeSQLVarCharCP936(result.Params[32])
	if err != nil || !slices.Equal(encoded, []byte{'A', 0xd6, 0xd0, '?', '?', 'Z'}) {
		t.Fatal("effective CP936 bytes differ", encoded, err)
	}
}

func TestNativeAdminDefaults33SignatureUTF16BeforeCP936AndInvalidSurrogates(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"|", "这家伙很懒，什么都没留下！"},
		{strings.Repeat("a", 51), strings.Repeat("a", 50)},
		{strings.Repeat("中", 51), strings.Repeat("中", 50)},
		{strings.Repeat("😀", 26), strings.Repeat("?", 50)},
	} {
		input := nativeDefaults33TestInput()
		input.Params[29] = legacy.TextFromString(tc.value)
		result, err := NormalizeNativeAdminDefaults33(input)
		if err != nil || result.Params[29].String() != tc.want {
			t.Fatal("signature was not UTF-16 left50 before CP936", err)
		}
	}
	input := nativeDefaults33TestInput()
	input.Params[29] = legacy.TextFromString(strings.Repeat("a", 49) + "😀")
	result, err := NormalizeNativeAdminDefaults33(input)
	nativeDefaults33TestError(t, result, err, NativeAdminDefaults33UnsupportedUnicode, 29)
	for _, field := range []int{0, 29, 32} {
		for _, invalid := range []legacy.Text{{0xd800}, {0xdc00}, {0xdc00, 0xd800}, {'a', 0xd800, 'b'}} {
			input = nativeDefaults33TestInput()
			input.Params[field] = invalid
			result, err = NormalizeNativeAdminDefaults33(input)
			nativeDefaults33TestError(t, result, err, NativeAdminDefaults33UnsupportedUnicode, field)
		}
	}
}

func TestNativeAdminDefaults33FullVersion8000CP936BytesNot4000UTF16(t *testing.T) {
	fields := make([]string, 33)
	for field, fallback := range nativeDefaults33TestFallbacks() {
		fields[field] = fallback
	}
	fields[29] = "这家伙很懒，什么都没留下！"
	base, err := legacy.EncodeSQLVarCharCP936(legacy.TextFromString(strings.Join(fields, "|")))
	if err != nil {
		t.Fatal(err)
	}
	for _, length := range []int{7999, 8000, 8001} {
		for _, fill := range []string{"a", "中"} {
			t.Run(fmt.Sprintf("%d/%s", length, fill), func(t *testing.T) {
				input := nativeDefaults33TestInput()
				remaining := length - len(base)
				value := strings.Repeat("a", remaining)
				if fill == "中" {
					value = strings.Repeat("中", remaining/2) + strings.Repeat("a", remaining%2)
				}
				input.Params[32] = legacy.TextFromString(value)
				result, err := NormalizeNativeAdminDefaults33(input)
				if length > 8000 {
					nativeDefaults33TestError(t, result, err, NativeAdminDefaults33UnsupportedLength, -1)
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				encoded, err := legacy.EncodeSQLVarCharCP936(result.Version)
				if err != nil || len(encoded) != length || !slices.Equal(result.Params[32], input.Params[32]) {
					t.Fatal("CP936 whole-string byte boundary changed", err)
				}
				if fill == "a" && len(result.Version) <= 4000 {
					t.Fatal("33 protocol was silently narrowed to Unicode4000")
				}
			})
		}
	}
}

func TestNativeAdminDefaults33ForcedAuditRawTextAndIndependentBuffers(t *testing.T) {
	input := nativeDefaults33TestInput()
	input.Params[8], input.Params[30] = legacy.TextFromString("-1"), legacy.TextFromString("-7")
	input.Params[10] = legacy.TextFromString("&lt;top&gt;|tail")
	input.Params[32] = legacy.Text{'k', 0, 'x'}
	var before [33]legacy.Text
	for field, value := range input.Params {
		before[field] = append(legacy.Text{}, value...)
	}
	result, err := NormalizeNativeAdminDefaults33(input)
	if err != nil || result.Params[30].String() != "-7" || !slices.Equal(result.Params[32], input.Params[32]) || !reflect.DeepEqual(before, input.Params) {
		t.Fatal("signed audit/raw NUL value/input changed", err)
	}
	input.ForceAudit = true
	result, err = NormalizeNativeAdminDefaults33(input)
	if err != nil || result.Params[30].String() != "1" || result.Params[10].String() != "&lt;top&gt;｜tail" {
		t.Fatal("forced audit or entity-preserving transformation changed", err)
	}
	version := append(legacy.Text{}, result.Version...)
	result.Params[32][0] = 'Y'
	if !reflect.DeepEqual(before, input.Params) || !slices.Equal(version, result.Version) {
		t.Fatal("effective Params shared input or Version buffers")
	}
	result.Version[0] = 'Y'
	if result.Params[0].String() != "0" {
		t.Fatal("Version shares Params buffer")
	}
}
