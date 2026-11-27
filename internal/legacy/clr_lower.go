package legacy

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"sort"
	"unicode/utf16"
)

//go:embed testdata/clr_zh_cn_lower.bin
var clrZhCNLower []byte

var ErrCLRNullString = errors.New("legacy CLR instance string was null")

// CLRLowerZhCN uses the captured .NET Framework zh-CN casing, not Go Unicode
// case folding or SQL collation. Lone surrogate units remain unchanged.
func CLRLowerZhCN(text Text) (Text, error) {
	if text == nil {
		return nil, ErrCLRNullString
	}
	if len(clrZhCNLower) != 1026*8 {
		return nil, errors.New("verified CLR lowercase table is incomplete")
	}
	result := make(Text, 0, len(text))
	for i := 0; i < len(text); i++ {
		cp := uint32(text[i])
		if cp >= 0xd800 && cp <= 0xdbff && i+1 < len(text) && text[i+1] >= 0xdc00 && text[i+1] <= 0xdfff {
			cp = uint32(utf16.DecodeRune(rune(cp), rune(text[i+1])))
			i++
		}
		pos := sort.Search(len(clrZhCNLower)/8, func(n int) bool {
			return binary.LittleEndian.Uint32(clrZhCNLower[n*8:]) >= cp
		})
		if pos < len(clrZhCNLower)/8 && binary.LittleEndian.Uint32(clrZhCNLower[pos*8:]) == cp {
			cp = binary.LittleEndian.Uint32(clrZhCNLower[pos*8+4:])
		}
		if cp <= 0xffff {
			result = append(result, uint16(cp))
		} else {
			hi, lo := utf16.EncodeRune(rune(cp))
			result = append(result, uint16(hi), uint16(lo))
		}
	}
	return result, nil
}
