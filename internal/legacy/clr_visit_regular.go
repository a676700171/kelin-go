package legacy

// CLRVisitLevelRegularZhCN preserves the raw UTF-16/int32 getLvLRegular leaf
// and its independent catch(Exception)-and-return-zero boundary.
func CLRVisitLevelRegularZhCN(value Text, key int32) int64 {
	if value == nil || key < 0 {
		return 0
	}
	start, part := 0, int64(0)
	for i, unit := range value {
		if unit != '|' {
			continue
		}
		if part == int64(key) {
			result, _ := parseCLRVisitRegularInt64ZhCN(value[start:i])
			return result
		}
		part++
		start = i + 1
	}
	if part != int64(key) {
		return 0
	}
	result, _ := parseCLRVisitRegularInt64ZhCN(value[start:])
	return result
}

func clrVisitRegularNumberSpace(unit uint16) bool {
	return unit == ' ' || unit >= '\t' && unit <= '\r'
}

func parseCLRVisitRegularInt64ZhCN(value Text) (int64, error) {
	i := 0
	for i < len(value) && clrVisitRegularNumberSpace(value[i]) {
		i++
	}
	negative := false
	if i < len(value) && (value[i] == '+' || value[i] == '-') {
		negative = value[i] == '-'
		i++
	}
	start := i
	for i < len(value) && value[i] >= '0' && value[i] <= '9' {
		i++
	}
	end := i
	if start == end {
		return 0, ErrCLRFormat
	}
	for i < len(value) && clrVisitRegularNumberSpace(value[i]) {
		i++
	}
	// The original parser accepts only an all-NUL suffix after whitespace.
	for i < len(value) && value[i] == 0 {
		i++
	}
	if i != len(value) {
		return 0, ErrCLRFormat
	}
	limit := uint64(1<<63 - 1)
	if negative {
		limit++
	}
	var magnitude uint64
	for _, unit := range value[start:end] {
		digit := uint64(unit - '0')
		if magnitude > limit/10 || magnitude == limit/10 && digit > limit%10 {
			return 0, ErrCLROverflow
		}
		magnitude = magnitude*10 + digit
	}
	if negative {
		if magnitude == 1<<63 {
			return -1 << 63, nil
		}
		return -int64(magnitude), nil
	}
	return int64(magnitude), nil
}
