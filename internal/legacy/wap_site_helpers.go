package legacy

// WAPSiteDefault preserves GetSiteDefault's null concatenation, 38 appended
// separators, retained empty entries, and out-of-range fallback to "0".
func WAPSiteDefault(value Text, index int32) Text {
	joined := append(Text{}, value...)
	for range 38 {
		joined = append(joined, '|')
	}
	start, current := 0, int32(0)
	for n := 0; n <= len(joined); n++ {
		if n == len(joined) || joined[n] == '|' {
			if current == index {
				return joined[start:n]
			}
			start, current = n+1, current+1
		}
	}
	return TextFromString("0")
}

// WAPIPToNumber is the legacy string transform, not IPv4 validation. Each
// dot-separated component is right-padded with zeroes and truncated to three
// UTF-16 units. Int64.Parse occurs OUTSIDE the original assembly's try/catch.
func WAPIPToNumber(value Text) (int64, error) {
	if len(value) == 0 {
		return 0, nil
	}
	joined := Text{}
	start := 0
	for n := 0; n <= len(value); n++ {
		if n == len(value) || value[n] == '.' {
			part := append(append(Text{}, value[start:n]...), '0', '0', '0')
			joined = append(joined, part[:3]...)
			start = n + 1
		}
	}
	return ParseInt64(joined.String())
}
