package auth

import (
	"errors"
	"math"
	"math/big"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceDateTextPending = errors.New("original DateToString default Double.ToString is outside the verified domain")

type WAPReferenceDateTextSteps struct {
	DefaultDoubleText func(float64) (legacy.Text, error)
}

func WAPReferenceDateText(date, now legacy.CLRDateTimeValue, lang legacy.Text, longOrShort int32) (legacy.Text, error) {
	return WAPReferenceDateTextWithSteps(date, now, lang, longOrShort, WAPReferenceDateTextSteps{DefaultDoubleText: wapReferenceDateDefaultDoubleText})
}

// Framework's default G uses 15 digits with midpoint rounding away from zero.
// Round the exact binary value, not Go's ties-to-even decimal formatter.
func wapReferenceDateDefaultDoubleText(value float64) (legacy.Text, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > float64(legacy.CLRDateTimeMaxTicks)*1e-7 {
		return nil, ErrWAPReferenceDateTextPending
	}
	if value == 0 {
		return legacy.TextFromString("0"), nil
	}
	ratio := new(big.Rat).SetFloat64(math.Abs(value))
	numerator := new(big.Int).Set(ratio.Num())
	denominator := new(big.Int).Set(ratio.Denom())
	power10 := func(power int) *big.Int {
		return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(power)), nil)
	}
	exponent := len(numerator.String()) - len(denominator.String())
	if exponent >= 0 {
		if numerator.Cmp(new(big.Int).Mul(denominator, power10(exponent))) < 0 {
			exponent--
		}
	} else if new(big.Int).Mul(numerator, power10(-exponent)).Cmp(denominator) < 0 {
		exponent--
	}
	if shift := 14 - exponent; shift >= 0 {
		numerator.Mul(numerator, power10(shift))
	} else {
		denominator.Mul(denominator, power10(-shift))
	}
	coefficient, remainder := new(big.Int), new(big.Int)
	coefficient.QuoRem(numerator, denominator, remainder)
	if new(big.Int).Lsh(remainder, 1).Cmp(denominator) >= 0 {
		coefficient.Add(coefficient, big.NewInt(1))
	}
	if len(coefficient.String()) > 15 {
		coefficient.Quo(coefficient, big.NewInt(10))
		exponent++
	}
	digits := strings.TrimRight(coefficient.String(), "0")
	sign := ""
	if value < 0 {
		sign = "-"
	}
	if exponent < -4 || exponent >= 15 {
		mantissa := digits[:1]
		if len(digits) > 1 {
			mantissa += "." + digits[1:]
		}
		exponentSign := "+"
		if exponent < 0 {
			exponent, exponentSign = -exponent, "-"
		}
		exponentText := strconv.Itoa(exponent)
		if len(exponentText) < 2 {
			exponentText = "0" + exponentText
		}
		return legacy.TextFromString(sign + mantissa + "E" + exponentSign + exponentText), nil
	}
	point := exponent + 1
	if point <= 0 {
		return legacy.TextFromString(sign + "0." + strings.Repeat("0", -point) + digits), nil
	}
	if point >= len(digits) {
		return legacy.TextFromString(sign + digits + strings.Repeat("0", point-len(digits))), nil
	}
	return legacy.TextFromString(sign + digits[:point] + "." + digits[point:]), nil
}

// WapTool.cs:5138-5142: subtract civil ticks, TotalSeconds, default formatting,
// Split('.')[0], then Int64.Parse. Scientific notation is not a truncation path.
func WAPReferenceDateTextWithSteps(date, now legacy.CLRDateTimeValue, lang legacy.Text, longOrShort int32, p WAPReferenceDateTextSteps) (legacy.Text, error) {
	ticks, err := legacy.CLRDateTimeSubtract(now, date)
	if err != nil {
		return nil, err
	}
	if p.DefaultDoubleText == nil {
		return nil, ErrWAPReferenceDateTextPending
	}
	formatted, err := p.DefaultDoubleText(float64(ticks) * 1e-7)
	if err != nil {
		return nil, err
	}
	head, err := wapReferenceDateSecondsHead(formatted)
	if err != nil {
		return nil, err
	}
	seconds, err := legacy.ParseCLRInt64ZhCN(head)
	if err != nil {
		return nil, err
	}
	return WAPReferenceDateSecondsText(seconds, lang, longOrShort)
}

func wapReferenceDateSecondsHead(formatted legacy.Text) (legacy.Text, error) {
	if formatted == nil {
		return nil, legacy.ErrCLRNullString
	}
	for i, unit := range formatted {
		if unit == '.' {
			return formatted[:i], nil
		}
	}
	return formatted, nil
}

// WapTool.cs:5215-5300. lang is deliberately unused, including null; all
// nonzero modes are short. Strict thresholds retain 60 minutes and 24 hours.
func WAPReferenceDateSecondsText(seconds int64, lang legacy.Text, longOrShort int32) (legacy.Text, error) {
	n := strconv.FormatInt
	out := func(value string) (legacy.Text, error) { return legacy.TextFromString(value), nil }
	num := seconds
	if num > 60 {
		minutes := num / 60
		num -= 60 * minutes
		if minutes > 60 {
			hours := minutes / 60
			minutes -= hours * 60
			if hours > 24 {
				days := hours / 24
				hours -= days * 24
				if days > 30 {
					months := days / 30
					days -= months * 30
					if months > 12 {
						years := months / 12
						months -= years * 12
						if longOrShort == 0 {
							return out(n(years, 10) + "\u5e74" + n(months, 10) + "\u4e2a\u6708" + n(days, 10) + "\u5929" + n(hours, 10) + "\u5c0f\u65f6" + n(minutes, 10) + "\u5206" + n(num, 10) + "\u79d2")
						}
						return out(n(years, 10) + "\u5e74")
					}
					if longOrShort == 0 {
						return out(n(months, 10) + "\u4e2a\u6708" + n(days, 10) + "\u5929" + n(hours, 10) + "\u5c0f\u65f6" + n(minutes, 10) + "\u5206" + n(num, 10) + "\u79d2")
					}
					return out(n(months, 10) + "\u4e2a\u6708")
				}
				if longOrShort == 0 {
					return out(n(days, 10) + "\u5929" + n(hours, 10) + "\u5c0f\u65f6" + n(minutes, 10) + "\u5206" + n(num, 10) + "\u79d2")
				}
				if days < 2 {
					return out("\u6628\u5929")
				}
				if days < 3 {
					return out("\u524d\u5929")
				}
				if days > 15 {
					return out("\u534a\u6708")
				}
				if days > 7 {
					return out("\u4e00\u5468")
				}
				return out(n(days, 10) + "\u5929")
			}
			if longOrShort == 0 {
				return out(n(hours, 10) + "\u5c0f\u65f6" + n(minutes, 10) + "\u5206" + n(num, 10) + "\u79d2")
			}
			if hours > 12 {
				return out("\u534a\u5929")
			}
			return out(n(hours, 10) + "\u5c0f\u65f6")
		}
		if longOrShort == 0 {
			return out(n(minutes, 10) + "\u5206" + n(num, 10) + "\u79d2")
		}
		if minutes > 30 {
			return out("\u534a\u5c0f\u65f6")
		}
		return out(n(minutes, 10) + "\u5206\u949f")
	}
	if num < 0 {
		num = 1
	}
	return out(n(num, 10) + "\u79d2")
}
