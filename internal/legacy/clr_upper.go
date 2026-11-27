package legacy

import (
	_ "embed"
	"encoding/binary"
	"sort"
	"unicode/utf16"
)

//go:embed testdata/clr_zh_cn_upper.bin
var clrZhCNUpper []byte

// CLRUpperZhCN uses original Framework zh-CN mappings for machine codes.
func CLRUpperZhCN(text Text) Text {
	result := make(Text, 0, len(text))
	for i := 0; i < len(text); i++ {
		cp := uint32(text[i])
		if cp >= 0xd800 && cp <= 0xdbff && i+1 < len(text) && text[i+1] >= 0xdc00 && text[i+1] <= 0xdfff {
			cp = uint32(utf16.DecodeRune(rune(cp), rune(text[i+1])))
			i++
		}
		pos := sort.Search(len(clrZhCNUpper)/8, func(n int) bool { return binary.LittleEndian.Uint32(clrZhCNUpper[n*8:]) >= cp })
		if pos < len(clrZhCNUpper)/8 && binary.LittleEndian.Uint32(clrZhCNUpper[pos*8:]) == cp {
			cp = binary.LittleEndian.Uint32(clrZhCNUpper[pos*8+4:])
		}
		if cp <= 0xffff {
			result = append(result, uint16(cp))
		} else {
			hi, lo := utf16.EncodeRune(rune(cp))
			result = append(result, uint16(hi), uint16(lo))
		}
	}
	return result
}
