package legacy

import "errors"

var ErrCLRMD5ArgumentNull = errors.New("legacy PubConstant.md5 UTF8 argument was null")

// This conversion is at the original Encoding.UTF8 boundary; isolated UTF-16
// surrogates receive one replacement character each, as in Framework UTF8.
func MD5Text(value Text) (Text, error) {
	if value == nil {
		return nil, ErrCLRMD5ArgumentNull
	}
	return TextFromString(MD5(value.String())), nil
}
