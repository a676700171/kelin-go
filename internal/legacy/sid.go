package legacy

import (
	"errors"
	"strings"
)

var ErrSID = errors.New("invalid legacy SID payload")

// DecodeSIDText mirrors the general UTF-16 Decode_KL method, including odd or
// malformed markers. A decoded value is NOT a validated identity or signature.
func DecodeSIDText(s Text) (Text, error) {
	if len(s) == 0 {
		return nil, ErrLegacySubstring
	}
	length := len(s)
	marker := s[length-1]
	body := s[:length-1]
	if marker == '0' || marker == '2' {
		length = len(body)
	}
	width := 2
	if length%2 != 0 {
		width = 3
	}
	var blocks []Text
	for i := 0; i < length; i += width {
		if i > len(body) {
			return nil, ErrLegacySubstring
		}
		block := body[i:min(i+width, len(body))]
		if i == 0 && (marker == '1' || marker == '2') {
			keep := 3 - int(marker-'0')
			if len(block) < keep {
				return nil, ErrLegacySubstring
			}
			block = block[len(block)-keep:]
		}
		blocks = append(blocks, block)
	}
	out := make(Text, 0, len(body))
	for i := len(blocks) - 1; i >= 0; i-- {
		out = append(out, blocks[i]...)
	}
	return out, nil
}

// SID payloads contain only ASCII IDs, separators and digest characters.
// This is the original block reversal, not encryption or a new signed token.
func EncodeSIDPayload(s string) (string, error) {
	if !ascii(s) {
		return "", ErrSID
	}
	width := 2
	if len(s)%2 != 0 {
		width = 3
	}
	var blocks []string
	padding := 0
	for i := 0; i < len(s); i += width {
		end := min(i+width, len(s))
		block := s[i:end]
		if width == 3 && len(block) < 3 {
			padding = 3 - len(block)
			block = strings.Repeat("0", padding) + block
		}
		blocks = append(blocks, block)
	}
	var out strings.Builder
	for i := len(blocks) - 1; i >= 0; i-- {
		out.WriteString(blocks[i])
	}
	out.WriteByte('0' + byte(padding))
	return out.String(), nil
}

func DecodeSIDPayload(s string) (string, error) {
	if s == "" || !ascii(s) {
		return "", ErrSID
	}
	marker := s[len(s)-1]
	if marker < '0' || marker > '2' {
		return "", ErrSID
	}
	originalLength := len(s)
	body := s[:len(s)-1]
	if marker == '0' || marker == '2' {
		originalLength = len(body)
	}
	width := 2
	if originalLength%2 != 0 {
		width = 3
	}
	var blocks []string
	for i := 0; i < len(body); i += width {
		block := body[i:min(i+width, len(body))]
		if i == 0 && marker != '0' {
			keep := 3 - int(marker-'0')
			if len(block) < keep {
				return "", ErrSID
			}
			block = block[len(block)-keep:]
		}
		blocks = append(blocks, block)
	}
	var out strings.Builder
	for i := len(blocks) - 1; i >= 0; i-- {
		out.WriteString(blocks[i])
	}
	return out.String(), nil
}

func ascii(s string) bool {
	for i := range len(s) {
		if s[i] > 127 {
			return false
		}
	}
	return true
}
