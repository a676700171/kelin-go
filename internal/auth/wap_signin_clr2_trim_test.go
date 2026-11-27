package auth

import (
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSigninCLR2TrimEmpty(t *testing.T) {
	for _, name := range []string{"null", "empty", "all-units", "all-whitespace", "leading-text", "trailing-text", "middle-text", "nul", "surrogate-pair", "unpaired-high", "unpaired-low", "unchanged-input"} {
		t.Run(name, func(t *testing.T) {
			// An independent range predicate from the captured 50-byte table.
			wantUnit := func(unit uint16) bool {
				return (unit >= 0x0009 && unit <= 0x000d) || unit == 0x0020 || unit == 0x0085 || unit == 0x00a0 || unit == 0x1680 || (unit >= 0x2000 && unit <= 0x200b) || unit == 0x2028 || unit == 0x2029 || unit == 0x3000 || unit == 0xfeff
			}
			if name == "all-units" {
				members := 0
				for n := 0; n <= 0xffff; n++ {
					unit := uint16(n)
					got, err := WAPSigninCLR2TrimEmpty(legacy.Text{unit})
					if err != nil || got != wantUnit(unit) {
						t.Fatalf("unit U+%04X differs: %v %v", n, got, err)
					}
					if got {
						members++
					}
				}
				if members != 25 {
					t.Fatal("default table is not exactly 25 UTF-16 units")
				}
				return
			}
			text, want := legacy.Text{}, true
			var wantErr error
			switch name {
			case "null":
				text, want, wantErr = nil, false, legacy.ErrCLRNullString
			case "all-whitespace":
				for n := 0; n <= 0xffff; n++ {
					if wantUnit(uint16(n)) {
						text = append(text, uint16(n))
					}
				}
			case "leading-text":
				text, want = legacy.Text{'x', 0x200b, 0xfeff}, false
			case "trailing-text":
				text, want = legacy.Text{0x200b, 0xfeff, 'x'}, false
			case "middle-text":
				text, want = legacy.Text{0x200b, 'x', 0xfeff}, false
			case "nul":
				text, want = legacy.Text{0x200b, 0x0000, 0xfeff}, false
			case "surrogate-pair":
				text, want = legacy.Text{0x200b, 0xd83d, 0xde00, 0xfeff}, false
			case "unpaired-high":
				text, want = legacy.Text{0x200b, 0xd800, 0xfeff}, false
			case "unpaired-low":
				text, want = legacy.Text{0x200b, 0xdc00, 0xfeff}, false
			case "unchanged-input":
				text, want = legacy.Text{0x200b, 0x202f, 0x205f, 0xfeff}, false
			}
			before := slices.Clone(text)
			got, err := WAPSigninCLR2TrimEmpty(text)
			if got != want || err != wantErr || (text == nil) != (before == nil) || !slices.Equal(text, before) {
				t.Fatal("empty/null/raw UTF-16 behavior differs", got, err)
			}
		})
	}
}
