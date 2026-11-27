package legacy

import (
	"errors"
	"math/big"
	"strconv"
	"strings"
)

var ErrCLRRuleFormatPending = errors.New("original rule composite format is outside the implemented numeric format domain")

// FormatCLRRuleCompositeZhCN preserves Framework composite parsing over UTF-16.
// Rule rows box their first argument as Int32 and the remaining arguments as strings.
func FormatCLRRuleCompositeZhCN(format Text, args []any) (Text, error) {
	if format == nil || args == nil {
		return nil, &CLRRuleFormatError{"System.ArgumentNullException"}
	}
	out := Text{}
	pos := 0
	digit := func(c uint16) bool { return c >= '0' && c <= '9' }
	spaces := func() {
		for pos < len(format) && format[pos] == ' ' {
			pos++
		}
	}
	parseNumber := func() (int, bool) {
		if pos >= len(format) || !digit(format[pos]) {
			return 0, false
		}
		n := 0
		for pos < len(format) && digit(format[pos]) && n < 1000000 {
			n = n*10 + int(format[pos]-'0')
			pos++
		}
		return n, true
	}
	for pos < len(format) {
		c := format[pos]
		pos++
		if c != '{' && c != '}' {
			out = append(out, c)
			continue
		}
		if pos < len(format) && format[pos] == c {
			out = append(out, c)
			pos++
			continue
		}
		if c == '}' {
			return nil, ErrCLRFormat
		}
		index, ok := parseNumber()
		if !ok || index >= len(args) {
			return nil, ErrCLRFormat
		}
		spaces()
		width, left := 0, false
		if pos < len(format) && format[pos] == ',' {
			pos++
			spaces()
			if pos < len(format) && format[pos] == '-' {
				left = true
				pos++
			}
			width, ok = parseNumber()
			if !ok {
				return nil, ErrCLRFormat
			}
			spaces()
		}
		spec := Text{}
		if pos < len(format) && format[pos] == ':' {
			pos++
			for pos < len(format) {
				c = format[pos]
				pos++
				if c == '{' || c == '}' {
					if pos < len(format) && format[pos] == c {
						pos++
					} else if c == '}' {
						pos--
						break
					} else {
						return nil, ErrCLRFormat
					}
				}
				spec = append(spec, c)
			}
		}
		if pos >= len(format) || format[pos] != '}' {
			return nil, ErrCLRFormat
		}
		pos++
		var value Text
		var err error
		switch arg := args[index].(type) {
		case nil:
			value = Text{}
		case Text:
			value = arg
		case int32:
			value, err = formatCLRRuleInt32(arg, spec)
		default:
			return nil, ErrCLRRuleFormatPending
		}
		if err != nil {
			return nil, err
		}
		padding := width - len(value)
		if !left {
			for i := 0; i < padding; i++ {
				out = append(out, ' ')
			}
		}
		out = append(out, value...)
		if left {
			for i := 0; i < padding; i++ {
				out = append(out, ' ')
			}
		}
	}
	return out, nil
}

type CLRRuleFormatError struct{ Kind string }

func (e *CLRRuleFormatError) Error() string   { return e.Kind }
func (e *CLRRuleFormatError) CLRType() string { return e.Kind }

func ruleGroupDigits(s string) string {
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func ruleSignificant(digits string, precision int) (string, int) {
	exponent := len(digits) - 1
	if len(digits) > precision {
		round := digits[precision] >= '5'
		digits = digits[:precision]
		if round {
			b := []byte(digits)
			i := len(b) - 1
			for i >= 0 && b[i] == '9' {
				b[i] = '0'
				i--
			}
			if i < 0 {
				digits = "1" + string(b[:len(b)-1])
				exponent++
			} else {
				b[i]++
				digits = string(b)
			}
		}
	}
	return digits, exponent
}

func formatCLRRuleInt32(value int32, spec Text) (Text, error) {
	for i, c := range spec {
		if c == 0 {
			spec = spec[:i]
			break
		}
	}
	n := int64(value)
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	if len(spec) == 0 {
		return TextFromString(sign + digits), nil
	}
	letter := spec[0]
	standard := letter >= 'A' && letter <= 'Z' || letter >= 'a' && letter <= 'z'
	precision := -1
	if len(spec) > 1 {
		precision = 0
		for _, c := range spec[1:] {
			if c < '0' || c > '9' || precision > 99 {
				standard = false
				break
			}
			precision = precision*10 + int(c-'0')
		}
		if precision > 99 {
			standard = false
		}
	}
	if !standard {
		return formatCLRRuleCustom(value, spec)
	}
	lower := letter | 32
	pad := func(s string, width int) string {
		if width > len(s) {
			return strings.Repeat("0", width-len(s)) + s
		}
		return s
	}
	if lower == 'd' {
		return TextFromString(sign + pad(digits, precision)), nil
	}
	if lower == 'x' {
		s := strconv.FormatUint(uint64(uint32(value)), 16)
		if letter == 'X' {
			s = strings.ToUpper(s)
		}
		return TextFromString(pad(s, precision)), nil
	}
	if lower == 'g' && (precision <= 0 || precision >= len(digits)) {
		return TextFromString(sign + digits), nil
	}
	if lower == 'e' || lower == 'g' {
		if precision < 0 {
			precision = 6
		}
		significant := precision + 1
		if lower == 'g' {
			significant = precision
		}
		s, exp := ruleSignificant(digits, significant)
		if lower == 'e' {
			s += strings.Repeat("0", significant-len(s))
		} else {
			s = strings.TrimRight(s, "0")
			if s == "" {
				s = "0"
			}
		}
		if len(s) > 1 {
			s = s[:1] + "." + s[1:]
		}
		expWidth := 3
		if lower == 'g' {
			expWidth = 2
		}
		e := "E"
		if letter >= 'a' {
			e = "e"
		}
		return TextFromString(sign + s + e + "+" + pad(strconv.Itoa(exp), expWidth)), nil
	}
	if lower == 'f' || lower == 'n' || lower == 'c' || lower == 'p' {
		if precision < 0 {
			precision = 2
		}
		if lower == 'p' {
			digits = strconv.FormatInt(n*100, 10)
		}
		if lower != 'f' {
			digits = ruleGroupDigits(digits)
		}
		if precision > 0 {
			digits += "." + strings.Repeat("0", precision)
		}
		s := sign + digits
		if lower == 'c' {
			s = "\u00a5" + s
		}
		if lower == 'p' {
			s += "%"
		}
		return TextFromString(s), nil
	}
	return nil, ErrCLRFormat
}

// Custom formats used in an origin can inject their own literals/placeholders.
// Unknown valid numeric constructs remain pending rather than becoming a fake
// FormatException swallowed by the page's catch(Exception).
func formatCLRRuleCustom(value int32, spec Text) (Text, error) {
	sections := []Text{{}}
	quote := uint16(0)
	for i := 0; i < len(spec); i++ {
		c := spec[i]
		if c == '\\' && i+1 < len(spec) {
			sections[len(sections)-1] = append(sections[len(sections)-1], c, spec[i+1])
			i++
			continue
		}
		if c == '\'' || c == '"' {
			if quote == 0 {
				quote = c
			} else if quote == c {
				quote = 0
			}
		}
		if c == ';' && quote == 0 {
			sections = append(sections, Text{})
			continue
		}
		sections[len(sections)-1] = append(sections[len(sections)-1], c)
	}
	section := 0
	if value < 0 && len(sections) > 1 && len(sections[1]) > 0 {
		section = 1
	}
	if value == 0 && len(sections) > 2 && len(sections[2]) > 0 {
		section = 2
	}
	f := sections[section]
	first, last := -1, -1
	quote = 0
	for i := 0; i < len(f); i++ {
		c := f[i]
		if c == '\\' {
			i++
			continue
		}
		if c == '\'' || c == '"' {
			if quote == 0 {
				quote = c
			} else if quote == c {
				quote = 0
			}
			continue
		}
		if quote == 0 && (c == '0' || c == '#') {
			if first < 0 {
				first = i
			}
			last = i
		}
		if quote == 0 && (c == 'E' || c == 'e') {
			j := i + 1
			if j < len(f) && (f[j] == '+' || f[j] == '-') {
				j++
			}
			if j < len(f) && f[j] == '0' {
				return nil, ErrCLRRuleFormatPending
			}
		}
	}
	unquote := func(t Text) Text {
		out := Text{}
		q := uint16(0)
		for i := 0; i < len(t); i++ {
			c := t[i]
			if c == '\\' {
				if i+1 < len(t) {
					i++
					out = append(out, t[i])
				}
				continue
			}
			if c == '\'' || c == '"' {
				if q == 0 {
					q = c
					continue
				}
				if q == c {
					q = 0
					continue
				}
			}
			out = append(out, c)
		}
		return out
	}
	negative := value < 0 && section == 0
	if first < 0 {
		result := unquote(f)
		if negative {
			result = append(TextFromString("-"), result...)
		}
		return result, nil
	}
	if first > 0 && f[first-1] == '.' && (first < 2 || f[first-2] != '\\') {
		first--
	}
	for last+1 < len(f) && (f[last+1] == ',' || f[last+1] == '.') {
		last++
	}
	pattern := f[first : last+1]
	type formatToken struct {
		unit    uint16
		numeric bool
	}
	tokens := []formatToken{}
	quote = 0
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' {
			if i+1 < len(pattern) {
				i++
				tokens = append(tokens, formatToken{pattern[i], false})
			}
			continue
		}
		if c == '\'' || c == '"' {
			if quote == 0 {
				quote = c
				continue
			}
			if quote == c {
				quote = 0
				continue
			}
		}
		tokens = append(tokens, formatToken{c, quote == 0})
	}
	integer, fraction, maxFraction, integerSlots := 0, 0, 0, 0
	decimal, grouping := false, false
	firstMandatory, trailingCommas, scaleCommas := -1, 0, 0
	for _, token := range tokens {
		if !token.numeric {
			continue
		}
		c := token.unit
		switch c {
		case '.':
			if decimal {
				return nil, ErrCLRRuleFormatPending
			}
			decimal = true
			scaleCommas = trailingCommas
		case ',':
			if decimal {
				return nil, ErrCLRRuleFormatPending
			}
			trailingCommas++
		case '0':
			if decimal {
				maxFraction++
				fraction = maxFraction
			} else {
				if trailingCommas > 0 {
					grouping = true
					trailingCommas = 0
				}
				if firstMandatory < 0 {
					firstMandatory = integerSlots
				}
				integerSlots++
			}
		case '#':
			if decimal {
				maxFraction++
			} else {
				if trailingCommas > 0 {
					grouping = true
					trailingCommas = 0
				}
				integerSlots++
			}
		default:
			// Other characters are literals, including digits 1 through 9.
		}
	}
	if !decimal {
		scaleCommas = trailingCommas
	}
	if firstMandatory >= 0 {
		integer = integerSlots - firstMandatory
	}
	// Quoted or escaped percent signs are literals and do not scale the number.
	scale := 0
	quote = 0
	affixes := f
	for i := 0; i < len(affixes); i++ {
		c := affixes[i]
		if c == '\\' {
			i++
			continue
		}
		if c == '\'' || c == '"' {
			if quote == 0 {
				quote = c
			} else if quote == c {
				quote = 0
			}
			continue
		}
		if quote != 0 {
			continue
		}
		switch c {
		case '%':
			scale += 2
		case 0x2030:
			scale += 3
		}
	}
	n := int64(value)
	if n < 0 {
		n = -n
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale+maxFraction)), nil)
	numerator := new(big.Int).Mul(big.NewInt(n), factor)
	denominator := new(big.Int).Exp(big.NewInt(1000), big.NewInt(int64(scaleCommas)), nil)
	rounded, remainder := new(big.Int), new(big.Int)
	rounded.QuoRem(numerator, denominator, remainder)
	if remainder.Lsh(remainder, 1).Cmp(denominator) >= 0 {
		rounded.Add(rounded, big.NewInt(1))
	}
	if rounded.Sign() == 0 {
		negative = false
		if value != 0 && len(sections) > 2 && len(sections[2]) > 0 {
			return formatCLRRuleCustom(0, spec)
		}
	}
	digits := rounded.String()
	if len(digits) <= maxFraction {
		digits = strings.Repeat("0", maxFraction+1-len(digits)) + digits
	}
	decimals := digits[len(digits)-maxFraction:]
	digits = digits[:len(digits)-maxFraction]
	if digits == "0" && integer == 0 {
		digits = ""
	}
	if len(digits) < integer {
		digits = strings.Repeat("0", integer-len(digits)) + digits
	}
	for len(decimals) > fraction && decimals[len(decimals)-1] == '0' {
		decimals = decimals[:len(decimals)-1]
	}
	result := Text{}
	if negative {
		result = append(result, '-')
	}
	result = append(result, unquote(f[:first])...)
	extra := len(digits) - integerSlots
	if extra < 0 {
		extra = 0
	}
	skip := integerSlots - (len(digits) - extra)
	integerAt, fractionAt, emitted := 0, 0, 0
	afterDecimal := false
	emitDigit := func(c byte) {
		if grouping && emitted > 0 && (len(digits)-emitted)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, uint16(c))
		emitted++
	}
	for _, token := range tokens {
		c := token.unit
		if !token.numeric {
			result = append(result, c)
			continue
		}
		switch c {
		case '0', '#':
			if afterDecimal {
				if fractionAt < len(decimals) {
					result = append(result, uint16(decimals[fractionAt]))
				}
				fractionAt++
			} else {
				if integerAt == 0 {
					for i := 0; i < extra; i++ {
						emitDigit(digits[i])
					}
				}
				if integerAt >= skip {
					emitDigit(digits[extra+integerAt-skip])
				}
				integerAt++
			}
		case '.':
			// A leading decimal format still emits a nonzero integer part.
			if integerSlots == 0 {
				for i := 0; i < len(digits); i++ {
					emitDigit(digits[i])
				}
			}
			if len(decimals) > 0 {
				result = append(result, '.')
			}
			afterDecimal = true
		case ',':
		default:
			result = append(result, c)
		}
	}
	result = append(result, unquote(f[last+1:])...)
	return result, nil
}
