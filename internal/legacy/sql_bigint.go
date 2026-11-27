package legacy

import "errors"

// SqlClient preserves null Value as an unbound parameter, not integer zero.
// Transport/server handling of that parameter remains a separate boundary.
func CoerceSQLBigInt(value Text) (*int64, error) {
	if value == nil {
		return nil, nil
	}
	n, err := ParseInt64(value.String())
	if err != nil {
		return nil, &SQLBigIntConversionError{Cause: err}
	}
	return &n, nil
}

type SQLBigIntConversionError struct{ Cause error }

func (e *SQLBigIntConversionError) Error() string {
	return "Failed to convert parameter value from a String to a Int64."
}

func (e *SQLBigIntConversionError) Unwrap() error { return e.Cause }

func (e *SQLBigIntConversionError) CLRType() string {
	if errors.Is(e.Cause, ErrCLROverflow) {
		return "System.OverflowException"
	}
	return "System.FormatException"
}

func (e *SQLBigIntConversionError) InnerMessage() string {
	if errors.Is(e.Cause, ErrCLROverflow) {
		return "Value was either too large or too small for an Int64."
	}
	return "Input string was not in a correct format."
}
