package auth

import "kelin-go/internal/legacy"

// Latest WapTool.CheckCodeNum: four UTF-16 characters, left-associated
// arithmetic, null sentinel and a zero result for unknown operators.
func NativePublicCaptchaArithmetic(code legacy.Text, operator string) (int64, error) {
	if code == nil {
		return -88888888, nil
	}
	if operator != "+" && operator != "-" && operator != "*" {
		return 0, nil
	}
	if len(code) < 4 {
		return 0, legacy.ErrLegacySubstring
	}
	var digits [4]int64
	for i := range digits {
		value, err := legacy.ParseCLRInt64ZhCN(code[i : i+1])
		if err != nil {
			return 0, err
		}
		digits[i] = value
	}
	result := digits[0]
	for _, digit := range digits[1:] {
		switch operator {
		case "+":
			result += digit
		case "-":
			result -= digit
		case "*":
			result *= digit
		}
	}
	return result, nil
}
