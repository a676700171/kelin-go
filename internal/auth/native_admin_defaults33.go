package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

const (
	NativeAdminDefaults33FieldCount    = 33
	NativeAdminDefaults33MaxCP936Bytes = 8000
	nativeAdminDefaults33Signature     = "这家伙很懒，什么都没留下！"
)

var (
	ErrNativeAdminDefaults33Input       = errors.New("native admin defaults33 input is invalid")
	ErrNativeAdminDefaults33Unsupported = errors.New("native admin defaults33 value is unsupported")
	ErrNativeAdminDefaults33Encoding    = errors.New("native admin defaults33 encoding failed")
)

type NativeAdminDefaults33ErrorKind string

const (
	NativeAdminDefaults33MissingField         NativeAdminDefaults33ErrorKind = "missing_field"
	NativeAdminDefaults33InvalidInt32         NativeAdminDefaults33ErrorKind = "invalid_int32"
	NativeAdminDefaults33UnsupportedUnicode   NativeAdminDefaults33ErrorKind = "unsupported_unicode"
	NativeAdminDefaults33UnsupportedDelimiter NativeAdminDefaults33ErrorKind = "unsupported_delimiter"
	NativeAdminDefaults33UnsupportedLength    NativeAdminDefaults33ErrorKind = "unsupported_length"
	NativeAdminDefaults33EncodingFailure      NativeAdminDefaults33ErrorKind = "encoding_failure"
)

// Field is -1 for a whole-Version error. Submitted text is never in an error.
type NativeAdminDefaults33Error struct {
	Kind  NativeAdminDefaults33ErrorKind
	Field int
	Cause error
}

func (e *NativeAdminDefaults33Error) Error() string {
	if e.Field < 0 {
		return fmt.Sprintf("native admin defaults33: %s", e.Kind)
	}
	return fmt.Sprintf("native admin defaults33 par%d: %s", e.Field, e.Kind)
}

func (e *NativeAdminDefaults33Error) Unwrap() error { return e.Cause }

func (e *NativeAdminDefaults33Error) Is(target error) bool {
	switch e.Kind {
	case NativeAdminDefaults33MissingField, NativeAdminDefaults33InvalidInt32:
		return target == ErrNativeAdminDefaults33Input
	case NativeAdminDefaults33UnsupportedUnicode, NativeAdminDefaults33UnsupportedDelimiter, NativeAdminDefaults33UnsupportedLength:
		return target == ErrNativeAdminDefaults33Unsupported
	case NativeAdminDefaults33EncodingFailure:
		return target == ErrNativeAdminDefaults33Encoding
	default:
		return false
	}
}

// Params are already business-filtered; nil denotes a missing form field.
type NativeAdminDefaults33Input struct {
	Params     [NativeAdminDefaults33FieldCount]legacy.Text
	ForceAudit bool
}

// Both Params and Version are the effective old non-N CP936 storage values,
// not the original Unicode submission or the newer 67-field Unicode protocol.
type NativeAdminDefaults33Result struct {
	Params  [NativeAdminDefaults33FieldCount]legacy.Text
	Version legacy.Text
}

// NormalizeNativeAdminDefaults33 retains the old 33-field business rules in Go,
// without a page lifecycle, SQL string, shared state, or database operation.
func NormalizeNativeAdminDefaults33(input NativeAdminDefaults33Input) (NativeAdminDefaults33Result, error) {
	var result NativeAdminDefaults33Result
	for field, value := range input.Params {
		if value == nil {
			return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33MissingField, Field: field}
		}
		if !nativeAdminDefaults33ValidUTF16(value) {
			return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33UnsupportedUnicode, Field: field}
		}
		result.Params[field] = append(legacy.Text{}, value...)
	}
	for _, field := range []int{10, 11} {
		result.Params[field] = result.Params[field].Replace("|", "\uff5c")
	}
	for _, field := range []int{12, 16, 20, 21, 29} {
		result.Params[field] = result.Params[field].Replace("|", "")
	}
	if len(result.Params[29]) == 0 {
		result.Params[29] = legacy.TextFromString(nativeAdminDefaults33Signature)
	}
	if len(result.Params[29]) > 50 {
		result.Params[29] = result.Params[29][:50]
	}
	for _, field := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 13, 14, 15, 17, 18, 19, 22, 23, 24, 25, 26, 27, 28, 30, 31} {
		// This pure Go predicate catches numeric parse errors and returns nil error.
		numeric, _ := legacy.CLRIsNumericZhCN(result.Params[field])
		if !numeric {
			fallback := "0"
			if field == 22 {
				fallback = "1000"
			}
			result.Params[field] = legacy.TextFromString(fallback)
		}
	}
	for _, limit := range []struct{ field, maximum int }{{5, 10000}, {8, 500}, {9, 500}} {
		value, err := legacy.ParseCLRInt64ZhCN(result.Params[limit.field])
		if err != nil || value < -1<<31 || value > 1<<31-1 {
			if err == nil {
				err = legacy.ErrCLROverflow
			}
			return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33InvalidInt32, Field: limit.field, Cause: err}
		}
		if value > int64(limit.maximum) {
			result.Params[limit.field] = legacy.TextFromString(strconv.Itoa(limit.maximum))
		}
		if limit.field == 8 && value < 50 {
			result.Params[8] = legacy.TextFromString("50")
		}
	}
	if input.ForceAudit {
		result.Params[30] = legacy.TextFromString("1")
	}

	bytes := NativeAdminDefaults33FieldCount - 1
	for field, value := range result.Params {
		if !nativeAdminDefaults33ValidUTF16(value) {
			return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33UnsupportedUnicode, Field: field}
		}
		for _, unit := range value {
			if unit == '|' {
				return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33UnsupportedDelimiter, Field: field}
			}
		}
		encoded, err := legacy.EncodeSQLVarCharCP936(value)
		if err != nil {
			return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33EncodingFailure, Field: field, Cause: err}
		}
		if len(encoded) > NativeAdminDefaults33MaxCP936Bytes-bytes {
			return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33UnsupportedLength, Field: -1}
		}
		bytes += len(encoded)
		stored, err := legacy.DecodeBytes(encoded, "cp936")
		if err != nil || !nativeAdminDefaults33ValidUTF16(stored) {
			return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33EncodingFailure, Field: field, Cause: err}
		}
		for _, unit := range stored {
			if unit == '|' {
				return NativeAdminDefaults33Result{}, &NativeAdminDefaults33Error{Kind: NativeAdminDefaults33UnsupportedDelimiter, Field: field}
			}
		}
		result.Params[field] = append(legacy.Text{}, stored...)
	}
	result.Version = make(legacy.Text, 0, bytes)
	for field, value := range result.Params {
		if field > 0 {
			result.Version = append(result.Version, '|')
		}
		result.Version = append(result.Version, value...)
	}
	return result, nil
}

func nativeAdminDefaults33ValidUTF16(value legacy.Text) bool {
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
