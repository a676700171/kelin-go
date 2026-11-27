package legacy

import (
	"math/big"
	"strings"
)

// Decimal preserves CLR's 96-bit coefficient and decimal scale without float64.
// Its zero value is the original decimal zero. Fields are immutable to callers.
type Decimal struct {
	coefficient string
	scale       int
	negative    bool
}

func (d Decimal) String() string {
	digits := d.coefficient
	if digits == "" {
		digits = "0"
	}
	if d.scale > 0 {
		if len(digits) <= d.scale {
			digits = strings.Repeat("0", d.scale-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-d.scale] + "." + digits[len(digits)-d.scale:]
	}
	if d.negative && d.coefficient != "0" && d.coefficient != "" {
		return "-" + digits
	}
	return digits
}

// ParseDecimal implements the zh-CN NumberStyles.Number boundary used by the
// original DAL. Group separators are permissive in CLR; scientific notation
// is not enabled. Precision reduction rounds once, with ties to even.
func ParseDecimal(value string) (Decimal, error) {
	fail := func(err error) (Decimal, error) { return Decimal{}, err }
	value = strings.Trim(strings.TrimRight(value, "\x00"), " \t\r\n\v\f")
	negative, sign := false, false
	if len(value) > 0 && (value[0] == '+' || value[0] == '-') {
		sign, negative = true, value[0] == '-'
		value = value[1:]
	}
	if len(value) > 0 && (value[len(value)-1] == '+' || value[len(value)-1] == '-') {
		if sign {
			return fail(ErrCLRFormat)
		}
		negative = value[len(value)-1] == '-'
		value = strings.TrimRight(value[:len(value)-1], " \t\r\n\v\f")
	}
	var digits strings.Builder
	decimal, seen := false, false
	scale := 0
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c >= '0' && c <= '9':
			digits.WriteByte(c)
			seen = true
			if decimal {
				scale++
			}
		case c == '.' && !decimal:
			decimal = true
		case c == ',' && seen && !decimal:
		default:
			return fail(ErrCLRFormat)
		}
	}
	if !seen {
		return fail(ErrCLRFormat)
	}
	coefficient, _ := new(big.Int).SetString(digits.String(), 10)
	maximum, _ := new(big.Int).SetString("79228162514264337593543950335", 10)
	for target := min(scale, 28); target >= 0; target-- {
		divisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale-target)), nil)
		rounded, remainder := new(big.Int), new(big.Int)
		rounded.QuoRem(coefficient, divisor, remainder)
		comparison := remainder.Lsh(remainder, 1).Cmp(divisor)
		if comparison > 0 || (comparison == 0 && rounded.Bit(0) == 1) {
			rounded.Add(rounded, big.NewInt(1))
		}
		if rounded.Cmp(maximum) <= 0 {
			return Decimal{coefficient: rounded.String(), scale: target, negative: negative}, nil
		}
	}
	return fail(ErrCLROverflow)
}
