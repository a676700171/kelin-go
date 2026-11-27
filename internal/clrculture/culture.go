// SPDX-License-Identifier: LGPL-2.1-or-later
package clrculture

import (
	"errors"
	"io"
	"os"
)

var (
	ErrNullSource = errors.New("original CLR string receiver was null")
	ErrNullValue  = errors.New("original CLR value argument was null")
	ErrStartIndex = errors.New("original CLR startIndex argument was out of range")
)

// Engine is immutable after construction and safe for concurrent searches.
// Its data must be explicitly supplied; there is no OS or ordinal fallback.
type Engine struct{ table *nlsTable }

func LoadFile(path string) (*Engine, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 3371405))
	if err != nil {
		return nil, err
	}
	table, err := loadNLSTable(data)
	if err != nil {
		return nil, err
	}
	return &Engine{table: table}, nil
}

func (e *Engine) IndexOf(source, value []uint16) (int, error) {
	if source == nil {
		return 0, ErrNullSource
	}
	if value == nil {
		return 0, ErrNullValue
	}
	index, _, err := e.table.searchCandidate(source, value)
	return index, err
}

func (e *Engine) StartsWith(source, value []uint16) (bool, error) {
	if source == nil {
		return false, ErrNullSource
	}
	if value == nil {
		return false, ErrNullValue
	}
	// Nonempty Text references retain object identity through shared storage.
	// Empty strings take the ordinary empty-value branch; nil remains null.
	same := len(source) > 0 && len(source) == len(value) && &source[0] == &value[0]
	return e.table.prefixCandidate(source, value, same)
}

// IndexOfFrom uses UTF-16 offsets and an explicit count through the end of the
// string. The range is a new NLS search context, including split surrogate and
// compression boundaries; it must not filter the first whole-string match.
func (e *Engine) IndexOfFrom(source, value []uint16, start int) (int, error) {
	if source == nil {
		return 0, ErrNullSource
	}
	if value == nil {
		return 0, ErrNullValue
	}
	if start < 0 || start > len(source) {
		return 0, ErrStartIndex
	}
	if len(source) > 0 && start == len(source) && len(value) > 0 {
		want, err := e.table.comparisonState(value, true)
		if err != nil {
			return 0, err
		}
		// A zero-count native search of a nonempty original receiver can match
		// an ignorable needle. String.IndexOf on an empty receiver cannot.
		if compareStates(want, &keyState{}) == 0 {
			return start, nil
		}
	}
	index, _, err := e.table.searchCandidate(source[start:], value)
	if err != nil || index < 0 {
		return index, err
	}
	return start + index, nil
}

func (e *Engine) EndsWith(source, value []uint16) (bool, error) {
	if source == nil {
		return false, ErrNullSource
	}
	if value == nil {
		return false, ErrNullValue
	}
	same := len(source) > 0 && len(source) == len(value) && &source[0] == &value[0]
	return e.table.suffixCandidate(source, value, same)
}
