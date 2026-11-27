package auth

import "kelin-go/internal/legacy"

// WAPSigninCLR2TrimEmpty only answers String.Trim() == String.Empty for the
// Signin CLR2 default table. It neither materializes a trimmed string nor uses
// Go's Unicode whitespace categories; the original raw UTF-16 stays intact.
func WAPSigninCLR2TrimEmpty(text legacy.Text) (bool, error) {
	if text == nil {
		return false, legacy.ErrCLRNullString
	}
	for _, unit := range text {
		switch unit {
		case 0x0009, 0x000a, 0x000b, 0x000c, 0x000d,
			0x0020, 0x0085, 0x00a0, 0x1680,
			0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005,
			0x2006, 0x2007, 0x2008, 0x2009, 0x200a, 0x200b,
			0x2028, 0x2029, 0x3000, 0xfeff:
		default:
			return false, nil
		}
	}
	return true, nil
}
