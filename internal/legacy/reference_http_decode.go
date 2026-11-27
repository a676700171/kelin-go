package legacy

// ReferenceURLDecode is the HttpUtility string overload. Literal UTF-16 units
// use AddChar; percent bytes still pass through the existing UTF-8 decoder.
// Do not convert the input to Go UTF-8 before deciding those two paths.
func ReferenceURLDecode(value Text) (Text, error) {
	if value == nil {
		return nil, nil
	}
	const hex = "0123456789abcdef"
	projected := make([]byte, 0, len(value))
	for _, unit := range value {
		if unit < 0x80 {
			projected = append(projected, byte(unit))
		} else {
			projected = append(projected, '%', 'u', hex[unit>>12], hex[unit>>8&15], hex[unit>>4&15], hex[unit&15])
		}
	}
	return URLDecode(projected, "utf-8")
}

// ReferenceHTMLDecode preserves the captured Framework compatibility mode:
// numeric references decode only 1..FFFF (including lone UTF-16 surrogates).
// HTML5 decoding has different entities, semicolon and supplementary rules.
func ReferenceHTMLDecode(value Text) (Text, error) {
	if value == nil {
		return nil, nil
	}
	out := make(Text, 0, len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '&' {
			end := i + 1
			for end < len(value) && value[end] != ';' && value[end] != '&' {
				end++
			}
			if end < len(value) && value[end] == ';' {
				entity := value[i+1 : end]
				var decoded uint16
				var ok bool
				if len(entity) > 0 && entity[0] == '#' {
					decoded, ok = referenceHTMLNumber(entity[1:])
				} else {
					decoded, ok = referenceHTMLEntities[entity.String()]
				}
				if ok {
					out = append(out, decoded)
					i = end
					continue
				}
			}
		}
		out = append(out, value[i])
	}
	return out, nil
}

func referenceHTMLNumber(value Text) (uint16, bool) {
	if len(value) == 0 {
		return 0, false
	}
	if value[0] != 'x' && value[0] != 'X' {
		n, err := ParseCLRInt64ZhCN(value)
		return uint16(n), err == nil && n > 0 && n <= 0xffff
	}
	value = value[1:]
	i := 0
	start, n := i, uint32(0)
	for i < len(value) {
		var digit uint16
		switch c := value[i]; {
		case c >= '0' && c <= '9':
			digit = c - '0'
		case c >= 'a' && c <= 'f':
			digit = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			digit = c - 'A' + 10
		default:
			goto tail
		}
		n = n*16 + uint32(digit)
		if n > 0xffff {
			return 0, false
		}
		i++
	}
tail:
	if i == start || n == 0 {
		return 0, false
	}
	for i < len(value) && value[i] == 0 {
		i++
	}
	return uint16(n), i == len(value)
}
