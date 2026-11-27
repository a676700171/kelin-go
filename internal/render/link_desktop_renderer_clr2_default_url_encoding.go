package render

import "kelin-go/internal/legacy"

// These helpers provide default output values only. They are not Encoding
// objects, singleton/type identities, custom fallbacks or streaming encoders.
func linkDesktopRendererCLR2UTF8DefaultNext(value legacy.Text, at int) (uint32, int) {
	c := uint32(value[at])
	if c >= 0xd800 && c <= 0xdbff {
		if at+1 < len(value) {
			low := uint32(value[at+1])
			if low >= 0xdc00 && low <= 0xdfff {
				return ((c - 0xd800) << 10) + (low - 0xdc00) + 0x10000, at + 2
			}
		}
		return 0xfffd, at + 1
	}
	if c >= 0xdc00 && c <= 0xdfff {
		return 0xfffd, at + 1
	}
	return c, at + 1
}

// Encoding.GetBytes(string) first converts to Char[], counts, allocates the
// exact Byte[] and writes through UTF8Encoding with a null EncoderNLS. Its
// emitUTF8Identifier flag is never read on this path: no preamble is emitted.
func LinkDesktopRendererCLR2UTF8DefaultGetBytes(value legacy.Text) ([]byte, error) {
	if value == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "ArgumentNullException", Parameter: "s", Resource: "ArgumentNull_String"}
	}
	if int64(len(value)) > 0x7fffffff {
		return nil, linkDesktopHttpUtilityEncodingPending("default UTF8 input outside CLR Int32 string/array domain")
	}
	var count int64
	for at := 0; at < len(value); {
		c, next := linkDesktopRendererCLR2UTF8DefaultNext(value, at)
		at = next
		switch {
		case c <= 0x7f:
			count++
		case c <= 0x7ff:
			count += 2
		case c <= 0xffff:
			count += 3
		default:
			count += 4
		}
		if count > 0x7fffffff {
			return nil, &LinkDesktopHtmlTextWriterException{Kind: "ArgumentException", Resource: "Argument_ConversionOverflow"}
		}
	}
	result := make([]byte, int(count))
	out := 0
	for at := 0; at < len(value); {
		c, next := linkDesktopRendererCLR2UTF8DefaultNext(value, at)
		at = next
		switch {
		case c <= 0x7f:
			result[out] = byte(c)
			out++
		case c <= 0x7ff:
			result[out] = 0xc0 | byte(c>>6)
			result[out+1] = 0x80 | byte(c&0x3f)
			out += 2
		case c <= 0xffff:
			result[out] = 0xe0 | byte(c>>12)
			result[out+1] = 0x80 | byte((c>>6)&0x3f)
			result[out+2] = 0x80 | byte(c&0x3f)
			out += 3
		default:
			result[out] = 0xf0 | byte(c>>18)
			result[out+1] = 0x80 | byte((c>>12)&0x3f)
			result[out+2] = 0x80 | byte((c>>6)&0x3f)
			result[out+3] = 0x80 | byte(c&0x3f)
			out += 4
		}
	}
	return result, nil
}

// Default ASCII's replacement is one literal '?', not U+FFFD. Its count fast
// path returns byteCount; GetChars maps every byte >=128 to that one unit.
func LinkDesktopRendererCLR2ASCIIDefaultGetString(value []byte) (legacy.Text, error) {
	if value == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "ArgumentNullException", Parameter: "bytes", Resource: "ArgumentNull_Array"}
	}
	if int64(len(value)) > 0x7fffffff {
		return nil, linkDesktopHttpUtilityEncodingPending("default ASCII input outside CLR Int32 byte-array domain")
	}
	result := make(legacy.Text, len(value))
	for i, b := range value {
		if b >= 128 {
			result[i] = '?'
		} else {
			result[i] = uint16(b)
		}
	}
	return result, nil
}
