package legacy

import (
	"slices"
	"unicode"
	"unicode/utf16"
)

// Text preserves .NET UTF-16 code units, including lone surrogates introduced
// by a regex replacement. Convert to UTF-8 only at an actual encoding boundary.
type Text []uint16

func TextFromString(s string) Text {
	return Text(utf16.Encode([]rune(s)))
}

func (s Text) String() string {
	return string(utf16.Decode(s))
}

func (s Text) Replace(old, replacement string) Text {
	find, value := TextFromString(old), TextFromString(replacement)
	if len(find) == 0 {
		panic("legacy Text.Replace requires a nonempty old value")
	}
	if s == nil {
		return nil
	}
	out := make(Text, 0, len(s))
	for i := 0; i < len(s); {
		if i+len(find) <= len(s) && slices.Equal(s[i:i+len(find)], find) {
			out = append(out, value...)
			i += len(find)
		} else {
			out = append(out, s[i])
			i++
		}
	}
	return out
}

func (s Text) Trim() Text {
	i, end := 0, len(s)
	for i < end && unicode.IsSpace(rune(s[i])) {
		i++
	}
	for end > i && unicode.IsSpace(rune(s[end-1])) {
		end--
	}
	return s[i:end]
}

func CleanWAPCredential(s Text) Text {
	return s.Replace("\n", "").Trim().Replace("=", "").Replace(" ", "")
}

func CleanAdminCredential(s Text) Text {
	return s.Trim().Replace("=", "").Replace(" ", "")
}
