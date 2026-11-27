package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

const (
	NativeAdminDefaultsFieldCount    = 67
	NativeAdminDefaultsMaxUTF16Units = 4000
	NativeAdminDefaultsSignature     = "这家伙很懒，什么都没留下！"
)

var (
	ErrNativeAdminDefaultsInput       = errors.New("native admin defaults input is invalid")
	ErrNativeAdminDefaultsUnsupported = errors.New("native admin defaults value is unsupported")
)

type NativeAdminDefaultsErrorKind string

const (
	NativeAdminDefaultsMissingField         NativeAdminDefaultsErrorKind = "missing_field"
	NativeAdminDefaultsInvalidInt32         NativeAdminDefaultsErrorKind = "invalid_int32"
	NativeAdminDefaultsUnsupportedDelimiter NativeAdminDefaultsErrorKind = "unsupported_delimiter"
	NativeAdminDefaultsUnsupportedUnicode   NativeAdminDefaultsErrorKind = "unsupported_unicode"
	NativeAdminDefaultsUnsupportedLength    NativeAdminDefaultsErrorKind = "unsupported_length"
)

// Field is -1 for a whole-Version error. Errors never include submitted values.
type NativeAdminDefaultsError struct {
	Kind  NativeAdminDefaultsErrorKind
	Field int
	Cause error
}

func (e *NativeAdminDefaultsError) Error() string {
	if e.Field < 0 {
		return fmt.Sprintf("native admin defaults: %s", e.Kind)
	}
	return fmt.Sprintf("native admin defaults par%d: %s", e.Field, e.Kind)
}

func (e *NativeAdminDefaultsError) Unwrap() error { return e.Cause }

func (e *NativeAdminDefaultsError) Is(target error) bool {
	switch e.Kind {
	case NativeAdminDefaultsMissingField, NativeAdminDefaultsInvalidInt32:
		return target == ErrNativeAdminDefaultsInput
	case NativeAdminDefaultsUnsupportedDelimiter, NativeAdminDefaultsUnsupportedUnicode, NativeAdminDefaultsUnsupportedLength:
		return target == ErrNativeAdminDefaultsUnsupported
	default:
		return false
	}
}

// Params are already business-filtered. Nil means missing, not an empty value.
// The caller supplies par64 from the server's original value, not from a form.
type NativeAdminDefaultsInput struct {
	Params     [NativeAdminDefaultsFieldCount]legacy.Text
	ForceAudit bool
}

type NativeAdminDefaultsResult struct {
	Params  [NativeAdminDefaultsFieldCount]legacy.Text
	Version legacy.Text
}

// NormalizeNativeAdminDefaults is a pure 67-field business operation. It neither
// reads old packed strings nor invokes a page lifecycle, SQL, or shared state.
func NormalizeNativeAdminDefaults(input NativeAdminDefaultsInput) (NativeAdminDefaultsResult, error) {
	var result NativeAdminDefaultsResult
	for field, value := range input.Params {
		if value == nil {
			return NativeAdminDefaultsResult{}, &NativeAdminDefaultsError{Kind: NativeAdminDefaultsMissingField, Field: field}
		}
		if !nativeAdminDefaultsValidUTF16(value) {
			return NativeAdminDefaultsResult{}, &NativeAdminDefaultsError{Kind: NativeAdminDefaultsUnsupportedUnicode, Field: field}
		}
		result.Params[field] = append(legacy.Text{}, value...)
	}

	for _, field := range []int{10, 11} {
		result.Params[field] = result.Params[field].Replace("|", "\uff5c")
	}
	for _, field := range []int{12, 16, 20, 21, 29} {
		result.Params[field] = result.Params[field].Replace("|", "")
	}
	for _, field := range []int{35, 42, 43, 44, 45} {
		result.Params[field] = result.Params[field].Replace("|", ",")
	}
	if len(result.Params[29]) == 0 {
		result.Params[29] = legacy.TextFromString(NativeAdminDefaultsSignature)
	}
	if len(result.Params[29]) > 50 {
		result.Params[29] = result.Params[29][:50]
	}

	defaults := map[int]string{
		0: "0", 1: "0", 2: "0", 3: "0", 4: "0", 5: "0", 6: "0", 7: "0", 8: "130", 9: "0",
		13: "0", 14: "0", 15: "0", 17: "0", 18: "0", 19: "0", 22: "1000",
		23: "0", 24: "0", 25: "0", 26: "0", 27: "0", 28: "0", 30: "0", 31: "0",
		36: "0", 37: "0", 38: "0", 39: "0", 40: "1", 46: "0", 47: "5", 48: "16", 49: "50", 50: "50",
		51: "1", 52: "0", 53: "0", 54: "0", 55: "1", 56: "1", 57: "0", 60: "0", 65: "1", 66: "0",
	}
	for field, fallback := range defaults {
		if !nativeAdminDefaultsNumeric(result.Params[field]) {
			result.Params[field] = legacy.TextFromString(fallback)
		}
	}

	// Int64 admission does not authorize clamping an Int32-overflowing value.
	for _, limit := range []struct{ field, minimum, maximum int }{{5, 0, 1000000}, {8, 50, 500}, {9, 0, 500}} {
		value, err := legacy.ParseCLRInt64ZhCN(result.Params[limit.field])
		if err != nil || value < -1<<31 || value > 1<<31-1 {
			if err == nil {
				err = legacy.ErrCLROverflow
			}
			return NativeAdminDefaultsResult{}, &NativeAdminDefaultsError{Kind: NativeAdminDefaultsInvalidInt32, Field: limit.field, Cause: err}
		}
		if value > int64(limit.maximum) {
			result.Params[limit.field] = legacy.TextFromString(fmt.Sprint(limit.maximum))
		}
		if limit.field == 8 && value < int64(limit.minimum) {
			result.Params[limit.field] = legacy.TextFromString("50")
		}
	}
	if input.ForceAudit {
		result.Params[30] = legacy.TextFromString("1")
	}
	if len(result.Params[57]) > 4 {
		result.Params[57] = result.Params[57][:4]
	}

	units := NativeAdminDefaultsFieldCount - 1
	for field, value := range result.Params {
		if !nativeAdminDefaultsValidUTF16(value) {
			return NativeAdminDefaultsResult{}, &NativeAdminDefaultsError{Kind: NativeAdminDefaultsUnsupportedUnicode, Field: field}
		}
		for _, unit := range value {
			if unit == '|' {
				return NativeAdminDefaultsResult{}, &NativeAdminDefaultsError{Kind: NativeAdminDefaultsUnsupportedDelimiter, Field: field}
			}
		}
		if len(value) > NativeAdminDefaultsMaxUTF16Units-units {
			return NativeAdminDefaultsResult{}, &NativeAdminDefaultsError{Kind: NativeAdminDefaultsUnsupportedLength, Field: -1}
		}
		units += len(value)
	}
	result.Version = make(legacy.Text, 0, units)
	for field, value := range result.Params {
		if field > 0 {
			result.Version = append(result.Version, '|')
		}
		result.Version = append(result.Version, value...)
	}
	return result, nil
}

func nativeAdminDefaultsNumeric(value legacy.Text) bool {
	if len(value) == 0 {
		return false
	}
	trimmed := value.Trim()
	if len(trimmed) > 0 && trimmed[0] == '-' {
		return false
	}
	_, err := legacy.ParseCLRInt64ZhCN(value)
	return err == nil
}

func nativeAdminDefaultsValidUTF16(value legacy.Text) bool {
	for i := 0; i < len(value); i++ {
		switch unit := value[i]; {
		case unit >= 0xd800 && unit <= 0xdbff:
			if i+1 >= len(value) || value[i+1] < 0xdc00 || value[i+1] > 0xdfff {
				return false
			}
			i++
		case unit >= 0xdc00 && unit <= 0xdfff:
			return false
		}
	}
	return true
}
