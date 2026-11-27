package legacy

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"unicode/utf16"
)

func lowerHex(t *testing.T, s string) Text {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil || len(b)%2 != 0 {
		t.Fatal("invalid UTF16 hex", err)
	}
	out := make(Text, len(b)/2)
	for n := range out {
		out[n] = binary.BigEndian.Uint16(b[n*2:])
	}
	return out
}

func TestCLRLowerZhCNAgainstOriginalFramework(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_clr_lower.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "BC6571DB7BDEC7525A746C8CA2C26421AD8521727B2F82BCBD3932B5749B101F" {
		t.Fatal("CLR fixture changed")
	}
	if fmt.Sprintf("%X", sha256.Sum256(clrZhCNLower)) != "097FE2441027573933F0E8D1069F6B3E0C59F28D0F523257F8F5319C79F33EC5" {
		t.Fatal("CLR casing table changed")
	}
	var fixture struct {
		Culture           string
		CheckedCodepoints int `json:"checked_codepoints"`
		Mappings          [][2]uint32
		Cases             []struct{ Input, Output string }
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Culture != "zh-CN" || fixture.CheckedCodepoints != 0x110000 || len(fixture.Mappings) != 1026 || len(fixture.Cases) != 3375 {
		t.Fatal("incomplete CLR coverage")
	}
	mapping := map[uint32]uint32{}
	for n, pair := range fixture.Mappings {
		if n > 0 && pair[0] <= fixture.Mappings[n-1][0] {
			t.Fatal("mapping not strictly sorted")
		}
		mapping[pair[0]] = pair[1]
	}
	unit := func(cp uint32) Text {
		if cp <= 0xffff {
			return Text{uint16(cp)}
		}
		hi, lo := utf16.EncodeRune(rune(cp))
		return Text{uint16(hi), uint16(lo)}
	}
	for cp := uint32(0); cp <= 0x10ffff; cp++ {
		want := cp
		if v, ok := mapping[cp]; ok {
			want = v
		}
		input := unit(cp)
		got, err := CLRLowerZhCN(input)
		if err != nil || !reflect.DeepEqual(got, unit(want)) || !reflect.DeepEqual(input, unit(cp)) {
			t.Fatalf("U+%04X got %04X, want %04X, err %v", cp, got, unit(want), err)
		}
	}
	for n, c := range fixture.Cases {
		got, err := CLRLowerZhCN(lowerHex(t, c.Input))
		if err != nil || !reflect.DeepEqual(got, lowerHex(t, c.Output)) {
			t.Fatalf("mixed case %d: %04X, %v", n, got, err)
		}
	}
	if _, err := CLRLowerZhCN(nil); !errors.Is(err, ErrCLRNullString) {
		t.Fatal("null must throw", err)
	}
}
