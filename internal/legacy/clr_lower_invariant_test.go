package legacy

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"unicode/utf16"
)

func TestCLRLowerInvariantAgainstFramework(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_clr_invariant_lower.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "5337D5E4A60D8C83B843C5BFB4D65C8F849F3B1A50521235D3B4ECD0660A7B96" || fmt.Sprintf("%X", sha256.Sum256(clrInvariantLower)) != "F87987D22F8163AF26F510A665A0BAEDA9C4D431A4E51D67077A01BABC1980EB" {
		t.Fatal("invariant oracle changed")
	}
	var f struct {
		Culture           string
		CheckedCodepoints int `json:"checked_codepoints"`
		Mappings          [][2]uint32
		Cases             []struct{ Input, Output string }
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Culture != "invariant" || f.CheckedCodepoints != 0x110000 || len(f.Mappings) != 1013 || len(f.Cases) != 3375 {
		t.Fatal("incomplete invariant oracle")
	}
	m := map[uint32]uint32{}
	for n, p := range f.Mappings {
		if n > 0 && p[0] <= f.Mappings[n-1][0] {
			t.Fatal("unsorted mapping")
		}
		m[p[0]] = p[1]
	}
	unit := func(cp uint32) Text {
		if cp <= 0xffff {
			return Text{uint16(cp)}
		}
		a, b := utf16.EncodeRune(rune(cp))
		return Text{uint16(a), uint16(b)}
	}
	for cp := uint32(0); cp <= 0x10ffff; cp++ {
		want := cp
		if v, ok := m[cp]; ok {
			want = v
		}
		input := unit(cp)
		got, err := CLRLowerInvariant(input)
		if err != nil || !reflect.DeepEqual(got, unit(want)) || !reflect.DeepEqual(input, unit(cp)) {
			t.Fatalf("U+%04X got %04X want %04X err %v", cp, got, unit(want), err)
		}
	}
	for n, c := range f.Cases {
		got, err := CLRLowerInvariant(lowerHex(t, c.Input))
		if err != nil || !reflect.DeepEqual(got, lowerHex(t, c.Output)) {
			t.Fatalf("case %d: %04X %v", n, got, err)
		}
	}
	if _, err := CLRLowerInvariant(nil); !errors.Is(err, ErrCLRNullString) {
		t.Fatal(err)
	}
}
