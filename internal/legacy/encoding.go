package legacy

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf16"
)

//go:embed testdata/cp936_original.bin
var originalCP936 []byte

var ErrEncoding = errors.New("request charset has not been verified against the original CLR")

// DecodeBytes preserves the original .NET Framework UTF-8 fallback grouping and
// Windows CP936 private-use mappings. Generic Go UTF-8/GBK decoders differ here.
func DecodeBytes(input []byte, charset string) (Text, error) {
	switch strings.ToLower(charset) {
	case "utf-8", "utf8":
		return decodeFrameworkUTF8(input), nil
	case "gb2312", "gbk", "cp936", "windows-936":
		if len(originalCP936) != (256+126*256)*2 {
			return nil, errors.New("original CP936 mapping is incomplete")
		}
		out := make(Text, 0, len(input))
		for i := 0; i < len(input); i++ {
			b := input[i]
			index := int(b)
			if b >= 0x81 && b <= 0xfe && i+1 < len(input) {
				i++
				index = 256 + int(b-0x81)*256 + int(input[i])
			}
			out = append(out, binary.LittleEndian.Uint16(originalCP936[index*2:]))
		}
		return out, nil
	default:
		return nil, ErrEncoding
	}
}

func decodeFrameworkUTF8(in []byte) Text {
	out := make(Text, 0, len(in))
	for i := 0; i < len(in); {
		lead := in[i]
		i++
		if lead < 0x80 {
			out = append(out, uint16(lead))
			continue
		}
		remaining, value := 0, rune(0)
		switch {
		case lead >= 0xc2 && lead <= 0xdf:
			remaining, value = 1, rune(lead&0x1f)
		case lead >= 0xe0 && lead <= 0xef:
			remaining, value = 2, rune(lead&0x0f)
		case lead >= 0xf0 && lead <= 0xf4:
			remaining, value = 3, rune(lead&0x07)
		default:
			out = append(out, 0xfffd)
			continue
		}
		valid := true
		for n := 0; n < remaining; n++ {
			if i == len(in) || in[i] < 0x80 || in[i] > 0xbf {
				valid = false
				break
			}
			b := in[i]
			i++
			if n == 0 && ((lead == 0xe0 && b < 0xa0) || (lead == 0xed && b >= 0xa0) || (lead == 0xf0 && b < 0x90) || (lead == 0xf4 && b >= 0x90)) {
				valid = false
				break
			}
			value = value<<6 | rune(b&0x3f)
		}
		if !valid {
			out = append(out, 0xfffd)
		} else if value <= 0xffff {
			out = append(out, uint16(value))
		} else {
			h, l := utf16.EncodeRune(value)
			out = append(out, uint16(h), uint16(l))
		}
	}
	return out
}
