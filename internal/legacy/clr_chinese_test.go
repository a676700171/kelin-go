package legacy

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestOriginalCLRChineseZhCN(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_language.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Culture           string
		LCID              int
		CheckedCodepoints int      `json:"checked_codepoints"`
		CheckedCodeunits  int      `json:"checked_codeunits"`
		Simplified        [][2]int `json:"simplified_mappings"`
		Traditional       [][2]int `json:"traditional_mappings"`
		SimplifiedHash    string   `json:"simplified_table_sha256"`
		TraditionalHash   string   `json:"traditional_table_sha256"`
		Cases             []struct{ Source, Simplified, Traditional Text }
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || fixture.Culture != "zh-CN" || fixture.LCID != 2052 || fixture.CheckedCodepoints != 0x110000 || fixture.CheckedCodeunits != 65536 || len(fixture.Simplified) != 43940 || len(fixture.Traditional) != 43657 || len(fixture.Cases) != 12180 {
		t.Fatal("original VB language evidence incomplete", err)
	}
	var expected [2][65536]uint16
	for i, data := range []struct {
		Table []byte
		Hash  string
		Pairs [][2]int
	}{{clrZhCNSimplified, fixture.SimplifiedHash, fixture.Simplified}, {clrZhCNTraditional, fixture.TraditionalHash, fixture.Traditional}} {
		hash := sha256.Sum256(data.Table)
		if len(data.Table) != 65536*2 || strings.ToUpper(hex.EncodeToString(hash[:])) != data.Hash {
			t.Fatal("embedded original VB map hash/length differs")
		}
		for unit := range expected[i] {
			expected[i][unit] = uint16(unit)
		}
		previous := -1
		for _, pair := range data.Pairs {
			if pair[0] <= previous || pair[0] > 65535 || pair[1] < 0 || pair[1] > 65535 {
				t.Fatal("invalid original sparse UTF16 map", pair)
			}
			expected[i][pair[0]] = uint16(pair[1])
			previous = pair[0]
		}
		for unit, value := range expected[i] {
			if binary.LittleEndian.Uint16(data.Table[unit*2:]) != value {
				t.Fatal("dense table differs from original sparse evidence", i, unit)
			}
		}
	}
	for cp := 0; cp <= 0x10ffff; cp++ {
		source := Text{uint16(cp)}
		if cp > 65535 {
			hi, lo := utf16.EncodeRune(rune(cp))
			source = Text{uint16(hi), uint16(lo)}
		}
		for mode, convert := range []func(Text) (Text, error){CLRChineseSimplifyZhCN, CLRChineseTraditionalZhCN} {
			result, err := convert(source)
			if err != nil || len(result) != len(source) {
				t.Fatal("original converter length/error differs", cp, err)
			}
			for i, unit := range source {
				if result[i] != expected[mode][unit] {
					t.Fatal("original converter UTF16 mapping differs", mode, cp, i)
				}
			}
		}
	}
	for i, c := range fixture.Cases {
		simple, err := CLRChineseSimplifyZhCN(c.Source)
		if err != nil || !reflect.DeepEqual(simple, c.Simplified) {
			t.Fatal("original mixed simplified text differs", i, err, simple, c.Simplified)
		}
		traditional, err := CLRChineseTraditionalZhCN(c.Source)
		if err != nil || !reflect.DeepEqual(traditional, c.Traditional) {
			t.Fatal("original mixed traditional text differs", i, err, traditional, c.Traditional)
		}
	}
}

func TestCLRChineseTableIsNotAnIdentityFallback(t *testing.T) {
	for _, source := range []Text{nil, {}} {
		result, err := clrChineseZhCN(source, nil)
		if err != nil || result == nil || len(result) != 0 {
			t.Fatal("original null/empty StrConv returns non-null empty")
		}
	}
	if _, err := clrChineseZhCN(TextFromString("text"), nil); !errors.Is(err, ErrCLRChineseTable) {
		t.Fatal("missing mapping must not pass text unchanged", err)
	}
}
