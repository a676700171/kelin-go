package legacy

import "math/big"

// .NET Framework's fixed-point display rounds midpoints away from zero;
// Decimal parsing's precision reduction has its separate ties-to-even rule.
func FormatCLRDecimalFixed2ZhCN(value Decimal) (Text, error) {
	n, ok := new(big.Rat).SetString(value.String())
	if !ok {
		return nil, ErrCLRFormat
	}
	s := n.FloatString(2)
	if s == "-0.00" {
		s = "0.00"
	}
	return TextFromString(s), nil
}
