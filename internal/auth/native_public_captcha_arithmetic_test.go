package auth

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativePublicCaptchaArithmeticLatestFourCharacterFold(t *testing.T) {
	for _, test := range []struct {
		code, operator string
		want           int64
	}{
		{"9876", "+", 30}, {"9876", "-", -12}, {"9876", "*", 3024},
		{"1099", "*", 0}, {"1234999", "+", 10}, {"1234", "/", 0},
	} {
		got, err := NativePublicCaptchaArithmetic(legacy.TextFromString(test.code), test.operator)
		if err != nil || got != test.want {
			t.Fatalf("arithmetic %q %q: %d %v", test.code, test.operator, got, err)
		}
	}
}

func TestNativePublicCaptchaArithmeticNullEmptyAndUnknownOriginalBranches(t *testing.T) {
	for _, operator := range []string{"+", "-", "*", "other"} {
		if got, err := NativePublicCaptchaArithmetic(nil, operator); err != nil || got != -88888888 {
			t.Fatal("null sentinel differs", operator, got, err)
		}
	}
	if got, err := NativePublicCaptchaArithmetic(legacy.Text{}, "other"); err != nil || got != 0 {
		t.Fatal("unknown branch parsed unused characters", got, err)
	}
	for _, code := range []legacy.Text{legacy.Text{}, legacy.TextFromString("123"), legacy.TextFromString("1a34"), {0xd800, '2', '3', '4'}} {
		if _, err := NativePublicCaptchaArithmetic(code, "+"); err == nil {
			t.Fatal("original parse/index failure became arithmetic success")
		}
	}
}
