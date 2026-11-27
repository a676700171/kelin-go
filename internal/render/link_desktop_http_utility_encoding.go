package render

import "kelin-go/internal/legacy"

// CLR encodings, number formatting, array allocation and unbound writer calls
// stay explicit. HTML algorithms operate on raw immutable UTF16 views.
type LinkDesktopHttpUtilityEncodingHost struct {
	TextWriterSink        func(writer any, method, signature string, args ...any) error
	HttpWriterWriteString func(writer any, value legacy.Text, start, count int32) error
	InvariantNumberFormat func() (any, error)
	Int32ToString         func(int32, any) (legacy.Text, error)
	UTF8, ASCII           func() (any, error)
	EncodingGetBytes      func(encoding any, value legacy.Text) ([]byte, error)
	EncodingGetString     func(encoding any, value []byte) (legacy.Text, error)
	AllocateBytes         func(int32) ([]byte, error)
}

func linkDesktopHttpUtilityEncodingPending(stage string) error {
	return linkDesktopStandardControlPending("HttpUtility encoding " + stage)
}
func (h LinkDesktopHttpUtilityEncodingHost) write(writer any, method, sig string, args ...any) error {
	if writer == nil {
		return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	switch w := writer.(type) {
	case *LinkDesktopHtmlTextWriter:
		if w == nil {
			return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		return w.WriteOverload(method, sig, args...)
	case *LinkDesktopCssTextWriter:
		if w == nil {
			return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		return w.Forward(method, sig, args...)
	}
	if h.TextWriterSink == nil {
		return linkDesktopHttpUtilityEncodingPending("TextWriter." + method + " sig=" + sig)
	}
	return h.TextWriterSink(writer, method, sig, args...)
}
func (h LinkDesktopHttpUtilityEncodingHost) number(c uint16) (legacy.Text, error) {
	if h.InvariantNumberFormat == nil {
		return nil, linkDesktopHttpUtilityEncodingPending("NumberFormatInfo.InvariantInfo")
	}
	provider, err := h.InvariantNumberFormat()
	if err != nil {
		return nil, err
	}
	if h.Int32ToString == nil {
		return nil, linkDesktopHttpUtilityEncodingPending("Int32.ToString(InvariantInfo)")
	}
	return h.Int32ToString(int32(c), provider)
}
func linkDesktopHttpUtilityAttributeEntity(c uint16) legacy.Text {
	switch c {
	case '"':
		return legacy.TextFromString("&quot;")
	case '&':
		return legacy.TextFromString("&amp;")
	case '<':
		return legacy.TextFromString("&lt;")
	default:
		return nil
	}
}
func linkDesktopHttpUtilityHtmlEntity(c uint16) legacy.Text {
	if c == '>' {
		return legacy.TextFromString("&gt;")
	}
	return linkDesktopHttpUtilityAttributeEntity(c)
}
func linkDesktopHttpUtilityEncodingIndex(value legacy.Text, start int, attribute bool) int {
	for i := start; i < len(value); i++ {
		c := value[i]
		if c == '"' || c == '&' || c == '<' || (!attribute && (c == '>' || (c >= 160 && c < 256))) {
			return i
		}
	}
	return -1
}

// CLR2 encodes only quote/ampersand/less-than in attributes. In particular,
// apostrophe, greater-than, Latin1 and isolated surrogates are unchanged.
func EncodeLinkDesktopHttpAttribute(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, nil
	}
	at := linkDesktopHttpUtilityEncodingIndex(value, 0, true)
	if at < 0 {
		return value, nil
	}
	result := make(legacy.Text, 0, len(value)+5)
	start := 0
	for {
		if at > start {
			result = append(result, value[start:at]...)
		}
		result = append(result, linkDesktopHttpUtilityAttributeEntity(value[at])...)
		start = at + 1
		if start >= len(value) {
			break
		}
		at = linkDesktopHttpUtilityEncodingIndex(value, start, true)
		if at < 0 {
			result = append(result, value[start:]...)
			break
		}
	}
	return result, nil
}
func EncodeLinkDesktopHttpHtml(value legacy.Text, h LinkDesktopHttpUtilityEncodingHost) (legacy.Text, error) {
	if value == nil {
		return nil, nil
	}
	at := linkDesktopHttpUtilityEncodingIndex(value, 0, false)
	if at < 0 {
		return value, nil
	}
	result := make(legacy.Text, 0, len(value)+5)
	start := 0
	for {
		if at > start {
			result = append(result, value[start:at]...)
		}
		c := value[at]
		if c <= 62 {
			result = append(result, linkDesktopHttpUtilityHtmlEntity(c)...)
		} else {
			result = append(result, legacy.TextFromString("&#")...)
			number, err := h.number(c)
			if err != nil {
				return nil, err
			}
			result = append(result, number...)
			result = append(result, ';')
		}
		start = at + 1
		if start >= len(value) {
			break
		}
		at = linkDesktopHttpUtilityEncodingIndex(value, start, false)
		if at < 0 {
			result = append(result, value[start:]...)
			break
		}
	}
	return result, nil
}

// Public writer overloads emit one string only on the no-escape path. Once an
// escape exists, every ordinary UTF16 unit, including the prefix, uses Write(char).
func encodeLinkDesktopHttpTo(value legacy.Text, writer any, attribute bool, h LinkDesktopHttpUtilityEncodingHost) error {
	if value == nil {
		return nil
	}
	at := linkDesktopHttpUtilityEncodingIndex(value, 0, attribute)
	if at < 0 {
		return h.write(writer, "Write", "2001010E", value)
	}
	for i := 0; i < at; i++ {
		if err := h.write(writer, "Write", "20010103", value[i]); err != nil {
			return err
		}
	}
	for i := at; i < len(value); i++ {
		c := value[i]
		entity := linkDesktopHttpUtilityAttributeEntity(c)
		if !attribute && c == '>' {
			entity = legacy.TextFromString("&gt;")
		}
		if entity != nil {
			if err := h.write(writer, "Write", "2001010E", entity); err != nil {
				return err
			}
		} else if !attribute && c >= 160 && c < 256 {
			if err := h.write(writer, "Write", "2001010E", legacy.TextFromString("&#")); err != nil {
				return err
			}
			number, err := h.number(c)
			if err != nil {
				return err
			}
			if err := h.write(writer, "Write", "2001010E", number); err != nil {
				return err
			}
			if err := h.write(writer, "Write", "20010103", uint16(';')); err != nil {
				return err
			}
		} else if err := h.write(writer, "Write", "20010103", c); err != nil {
			return err
		}
	}
	return nil
}
func EncodeLinkDesktopHttpAttributeTo(value legacy.Text, writer any, h LinkDesktopHttpUtilityEncodingHost) error {
	return encodeLinkDesktopHttpTo(value, writer, true, h)
}
func EncodeLinkDesktopHttpHtmlTo(value legacy.Text, writer any, h LinkDesktopHttpUtilityEncodingHost) error {
	return encodeLinkDesktopHttpTo(value, writer, false, h)
}

// The internal HttpWriter overload has no null-value guard. It emits the original
// string plus start/count via HttpWriter.WriteString for ordinary segments.
func EncodeLinkDesktopHttpAttributeInternal(value legacy.Text, writer any, h LinkDesktopHttpUtilityEncodingHost) error {
	if value == nil {
		return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	at := linkDesktopHttpUtilityEncodingIndex(value, 0, true)
	if at < 0 {
		return h.write(writer, "Write", "2001010E", value)
	}
	writeSegment := func(start, end int) error {
		if writer == nil {
			return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		if h.HttpWriterWriteString == nil {
			return linkDesktopHttpUtilityEncodingPending("HttpWriter.WriteString(string,start,count)")
		}
		return h.HttpWriterWriteString(writer, value, int32(start), int32(end-start))
	}
	start := 0
	for {
		if at > start {
			if err := writeSegment(start, at); err != nil {
				return err
			}
		}
		if err := h.write(writer, "Write", "2001010E", linkDesktopHttpUtilityAttributeEntity(value[at])); err != nil {
			return err
		}
		start = at + 1
		if start >= len(value) {
			return nil
		}
		at = linkDesktopHttpUtilityEncodingIndex(value, start, true)
		if at < 0 {
			return writeSegment(start, len(value))
		}
	}
}
func LinkDesktopHttpStringStartsWithChar(value legacy.Text, c uint16) (bool, error) {
	if value == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	return len(value) != 0 && value[0] == c, nil
}
func LinkDesktopHttpStringEndsWithChar(value legacy.Text, c uint16) (bool, error) {
	if value == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	return len(value) != 0 && value[len(value)-1] == c, nil
}
func LinkDesktopHttpStringStartsWith(value, prefix legacy.Text) (bool, error) {
	if prefix == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if value == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if len(prefix) > len(value) {
		return false, nil
	}
	for i, c := range prefix {
		if value[i] != c {
			return false, nil
		}
	}
	return true, nil
}
func LinkDesktopHttpStringEndsWith(value, suffix legacy.Text) (bool, error) {
	if value == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if suffix == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	start := len(value) - len(suffix)
	if start < 0 {
		return false, nil
	}
	for i, c := range suffix {
		if value[start+i] != c {
			return false, nil
		}
	}
	return true, nil
}
func LinkDesktopHttpIsNonAsciiByte(value byte) bool { return value >= 127 || value < 32 }
func LinkDesktopHttpIntToHex(value int32) uint16 {
	if value <= 9 {
		return uint16(value + 48)
	}
	return uint16(value - 10 + 97)
}
func linkDesktopHttpUtilityReadByte(value []byte, index int32) (byte, error) {
	if value == nil {
		return 0, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if index < 0 || int64(index) >= int64(len(value)) {
		return 0, linkDesktopHtmlWriterIndexError()
	}
	return value[index], nil
}

// No up-front offset/count validation is added. With no escaped byte and
// alwaysCreate=false, the original returns the WHOLE input array, not its slice.
func EncodeLinkDesktopHttpNonAsciiBytes(value []byte, offset, count int32, alwaysCreate bool, h LinkDesktopHttpUtilityEncodingHost) ([]byte, error) {
	escaped := int32(0)
	for i := int32(0); i < count; i++ {
		b, err := linkDesktopHttpUtilityReadByte(value, offset+i)
		if err != nil {
			return nil, err
		}
		if LinkDesktopHttpIsNonAsciiByte(b) {
			escaped++
		}
	}
	if !alwaysCreate && escaped == 0 {
		return value, nil
	}
	if h.AllocateBytes == nil {
		return nil, linkDesktopHttpUtilityEncodingPending("newarr Byte")
	}
	output, err := h.AllocateBytes(count + escaped*2)
	if err != nil {
		return nil, err
	}
	position := int32(0)
	put := func(b byte) error {
		index := position
		position++
		if output == nil {
			return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		if index < 0 || int64(index) >= int64(len(output)) {
			return linkDesktopHtmlWriterIndexError()
		}
		output[index] = b
		return nil
	}
	for i := int32(0); i < count; i++ {
		b, err := linkDesktopHttpUtilityReadByte(value, offset+i)
		if err != nil {
			return nil, err
		}
		if LinkDesktopHttpIsNonAsciiByte(b) {
			if err := put('%'); err != nil {
				return nil, err
			}
			if err := put(byte(LinkDesktopHttpIntToHex(int32(b>>4) & 15))); err != nil {
				return nil, err
			}
			if err := put(byte(LinkDesktopHttpIntToHex(int32(b) & 15))); err != nil {
				return nil, err
			}
		} else if err := put(b); err != nil {
			return nil, err
		}
	}
	return output, nil
}
func EncodeLinkDesktopHttpUrlNonAscii(value legacy.Text, encoding any, h LinkDesktopHttpUtilityEncodingHost) (legacy.Text, error) {
	if len(value) == 0 {
		return value, nil
	}
	if encoding == nil {
		if h.UTF8 == nil {
			return nil, linkDesktopHttpUtilityEncodingPending("Encoding.UTF8")
		}
		var err error
		encoding, err = h.UTF8()
		if err != nil {
			return nil, err
		}
	}
	if encoding == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if h.EncodingGetBytes == nil {
		return nil, linkDesktopHttpUtilityEncodingPending("Encoding.GetBytes")
	}
	bytes, err := h.EncodingGetBytes(encoding, value)
	if err != nil {
		return nil, err
	}
	if bytes == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	bytes, err = EncodeLinkDesktopHttpNonAsciiBytes(bytes, 0, int32(len(bytes)), false, h)
	if err != nil {
		return nil, err
	}
	if h.ASCII == nil {
		return nil, linkDesktopHttpUtilityEncodingPending("Encoding.ASCII")
	}
	ascii, err := h.ASCII()
	if err != nil {
		return nil, err
	}
	if ascii == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if h.EncodingGetString == nil {
		return nil, linkDesktopHttpUtilityEncodingPending("Encoding.GetString")
	}
	return h.EncodingGetString(ascii, bytes)
}
func EncodeLinkDesktopHttpUrlSpaces(value legacy.Text) legacy.Text {
	found := false
	for _, c := range value {
		if c == ' ' {
			found = true
			break
		}
	}
	if !found {
		return value
	}
	result := make(legacy.Text, 0, len(value))
	for _, c := range value {
		if c == ' ' {
			result = append(result, '%', '2', '0')
		} else {
			result = append(result, c)
		}
	}
	return result
}
func EncodeLinkDesktopHttpUrlPath(value legacy.Text, h LinkDesktopHttpUtilityEncodingHost) (legacy.Text, error) {
	if value == nil {
		return nil, nil
	}
	for at, c := range value {
		if c == '?' {
			prefix, err := EncodeLinkDesktopHttpUrlPath(value[:at], h)
			if err != nil {
				return nil, err
			}
			return linkDesktopHtmlWriterConcat(prefix, value[at:]), nil
		}
	}
	if h.UTF8 == nil {
		return nil, linkDesktopHttpUtilityEncodingPending("Encoding.UTF8")
	}
	encoding, err := h.UTF8()
	if err != nil {
		return nil, err
	}
	result, err := EncodeLinkDesktopHttpUrlNonAscii(value, encoding, h)
	if err != nil {
		return nil, err
	}
	return EncodeLinkDesktopHttpUrlSpaces(result), nil
}

// Only the encoding fields change; retain the caller's output/culture/Trim/URL
// ownership. HtmlEncodeTo writes through virtual TextWriter overloads, not the
// separate HtmlTextWriter.WriteEncodedText NBSP-splitting state machine.
func LinkDesktopHttpUtilityHtmlWriterHost(p LinkDesktopHtmlTextWriterHost, h LinkDesktopHttpUtilityEncodingHost) LinkDesktopHtmlTextWriterHost {
	p.HtmlAttributeEncode = EncodeLinkDesktopHttpAttribute
	p.HtmlAttributeEncodeTo = func(value legacy.Text, writer any, internal bool) error {
		if internal {
			return EncodeLinkDesktopHttpAttributeInternal(value, writer, h)
		}
		return EncodeLinkDesktopHttpAttributeTo(value, writer, h)
	}
	p.HtmlEncodeTo = func(value legacy.Text, writer *LinkDesktopHtmlTextWriter) error {
		return EncodeLinkDesktopHttpHtmlTo(value, writer, h)
	}
	p.CssStartsWith = LinkDesktopHttpStringStartsWith
	p.CssEndsWith = LinkDesktopHttpStringEndsWithChar
	p.UrlPathEncode = func(value legacy.Text) (legacy.Text, error) { return EncodeLinkDesktopHttpUrlPath(value, h) }
	return p
}
