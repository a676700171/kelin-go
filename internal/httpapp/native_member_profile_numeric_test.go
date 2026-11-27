package httpapp

import (
	"strings"
	"testing"
)

func TestNativeMemberProfileLatestNumericDefaultsBeforeInt32(t *testing.T) {
	for _, slot := range []struct {
		index    int32
		fallback string
		want     int
	}{{48, "16", 16}, {49, "50", 50}, {50, "50", 50}} {
		for _, value := range []string{"-1", "-0", "  -0 ", "1.5", "9223372036854775808"} {
			version := make([]string, 55)
			version[slot.index] = value
			if got, err := nativeMemberProfileLimit(strings.Join(version, "|"), slot.index, slot.fallback); err != nil || got != slot.want {
				t.Fatalf("slot %d, value %q: %d %v", slot.index, value, got, err)
			}
		}
		version := make([]string, 55)
		version[slot.index] = "2147483648"
		if _, err := nativeMemberProfileLimit(strings.Join(version, "|"), slot.index, slot.fallback); err == nil {
			t.Fatal("numeric Int64 value bypassed original Int32.Parse overflow")
		}
	}
}
