package auth

import (
	"errors"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

var ErrWAPCultureValueNull = errors.New("original CLR culture value argument was null")
var ErrWAPCultureStartIndex = errors.New("original CLR culture startIndex argument was out of range")

type WAPCultureSteps struct {
	IndexOf     WAPCultureIndexOf
	StartsWith  WAPCultureStartsWith
	IndexOfFrom WAPIndexOfFrom
	EndsWith    func(legacy.Text, legacy.Text) (bool, error)
}

// Missing data leaves dependencies absent, so each stage keeps its own pending
// boundary. A loaded engine is pure Go and does not call a CLR/tool process.
func NewWAPCultureSteps(engine *clrculture.Engine) WAPCultureSteps {
	if engine == nil {
		return WAPCultureSteps{}
	}
	mapError := func(err error) error {
		if errors.Is(err, clrculture.ErrNullSource) {
			return legacy.ErrCLRNullString
		}
		if errors.Is(err, clrculture.ErrNullValue) {
			return ErrWAPCultureValueNull
		}
		if errors.Is(err, clrculture.ErrStartIndex) {
			return ErrWAPCultureStartIndex
		}
		return err
	}
	return WAPCultureSteps{
		IndexOf: func(source, value legacy.Text) (int, error) {
			index, err := engine.IndexOf(source, value)
			return index, mapError(err)
		},
		StartsWith: func(source, value legacy.Text) (bool, error) {
			starts, err := engine.StartsWith(source, value)
			return starts, mapError(err)
		},
		IndexOfFrom: func(source, value legacy.Text, start int) (int, error) {
			index, err := engine.IndexOfFrom(source, value, start)
			return index, mapError(err)
		},
		EndsWith: func(source, value legacy.Text) (bool, error) {
			ends, err := engine.EndsWith(source, value)
			return ends, mapError(err)
		},
	}
}
