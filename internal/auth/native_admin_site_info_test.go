package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeSiteInfoAuthInput() NativeAdminSiteInfoInput {
	var input NativeAdminSiteInfoInput
	for i, value := range [12]string{"title", "coin", "10", "1000", "1024", "jpg|png", "filter", "UA", "IP", "welcome", "100", "1"} {
		input.Fields[i] = legacy.TextFromString(value)
	}
	return input
}

func TestNativeAdminSiteInfoNormalizeVisibleToOriginalSQLOrder(t *testing.T) {
	input := nativeSiteInfoAuthInput()
	parameters, err := NormalizeNativeAdminSiteInfo(legacy.TextFromString("1000"), input)
	if err != nil || len(parameters) != 12 {
		t.Fatal("original parameter shape", err)
	}
	for i, value := range []string{"title", "10", "1000", "1024", "jpg|png", "filter", "UA_IP", "welcome", "100", "coin", "1", "1000"} {
		if parameters[i].Value.String() != value {
			t.Fatalf("parameter %d = %q", i, parameters[i].Value.String())
		}
	}
	parameters[0].Value[0] = 'X'
	if input.Fields[0].String() != "title" {
		t.Fatal("normalized parameter aliases caller input")
	}
}

func TestNativeAdminSiteInfoNormalizeRequiredAndOriginalUTF16Bounds(t *testing.T) {
	for _, field := range []int{0, 1, 2, 3, 4} {
		t.Run(NativeAdminSiteInfoFieldNames()[field], func(t *testing.T) {
			input := nativeSiteInfoAuthInput()
			input.Fields[field] = legacy.TextFromString(" \t ")
			if _, err := NormalizeNativeAdminSiteInfo(legacy.TextFromString("1000"), input); !errors.Is(err, ErrNativeAdminSiteInfoRequired) {
				t.Fatal("required field admitted", err)
			}
		})
	}
	input := nativeSiteInfoAuthInput()
	input.Fields[0], input.Fields[9] = legacy.TextFromString(strings.Repeat("T", 51)), legacy.TextFromString(strings.Repeat("M", 4001))
	originalTitle := slices.Clone(input.Fields[0])
	parameters, err := NormalizeNativeAdminSiteInfo(legacy.TextFromString("1000"), input)
	if err != nil || len(parameters[0].Value) != 50 || len(parameters[7].Value) != 4000 || !slices.Equal(input.Fields[0], originalTitle) {
		t.Fatal("original substring lengths or input ownership changed", err)
	}
	input.Fields[0] = nil
	if _, err := NormalizeNativeAdminSiteInfo(legacy.TextFromString("1000"), input); !errors.Is(err, ErrNativeAdminSiteInfoInput) {
		t.Fatal("nil visible field silently defaulted", err)
	}
}
