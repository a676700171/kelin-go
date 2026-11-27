package httpapp

import (
	"errors"
	"testing"
)

func TestNativeMessageReadHTMLUnicodeBOMDecodesActualWellFormedText(t *testing.T) {
	for _, item := range []struct {
		name string
		raw  []byte
		want string
	}{
		{"utf16-le", []byte{0xff, 0xfe, 0x41, 0, 0x3d, 0xd8, 0, 0xde}, "A\U0001f600"},
		{"utf16-be", []byte{0xfe, 0xff, 0, 0x41, 0xd8, 0x3d, 0xde, 0}, "A\U0001f600"},
		{"utf32-le-priority", []byte{0xff, 0xfe, 0, 0, 0x41, 0, 0, 0, 0, 0xf6, 1, 0}, "A\U0001f600"},
		{"utf32-be", []byte{0, 0, 0xfe, 0xff, 0, 0, 0, 0x41, 0, 1, 0xf6, 0}, "A\U0001f600"},
		{"one-bom-only", []byte{0xff, 0xfe, 0xff, 0xfe}, "\ufeff"},
		{"utf16-empty", []byte{0xfe, 0xff}, ""},
		{"utf32-empty", []byte{0, 0, 0xfe, 0xff}, ""},
	} {
		t.Run(item.name, func(t *testing.T) {
			got, e := nativeMessageReadHTMLText(item.raw)
			if e != nil || got != item.want {
				t.Fatalf("%q %v", got, e)
			}
		})
	}
}

func TestNativeMessageReadHTMLMalformedUnicodeNeverGuessesCLRReplacement(t *testing.T) {
	for _, raw := range [][]byte{{0xff, 0xfe, 0x41}, {0xfe, 0xff, 0xd8, 0}, {0xfe, 0xff, 0xdc, 0}, {0xff, 0xfe, 0, 0xd8, 0x41, 0}, {0xff, 0xfe, 0, 0, 0}, {0, 0, 0xfe, 0xff, 0, 0, 0xd8, 0}, {0xff, 0xfe, 0, 0, 0, 0, 0x11, 0}} {
		if _, e := nativeMessageReadHTMLText(raw); !errors.Is(e, ErrNativeMemberMessageContentCapability) {
			t.Fatalf("%v: %v", raw, e)
		}
	}
}
