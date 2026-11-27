package clrculture

import (
	"errors"
	"testing"
)

func TestRangeAndSuffixDistinctOriginalBoundaries(t *testing.T) {
	e := smallEngine()
	for _, c := range []struct {
		Source, Value []uint16
		Start, Index  int
		Ends          bool
	}{
		{[]uint16{'a'}, []uint16{0xad}, 1, 1, true},
		{[]uint16{}, []uint16{0xad}, 0, -1, false},
		{[]uint16{'a'}, []uint16{}, 1, 1, true},
		{[]uint16{'a', 'a'}, []uint16{'a'}, 1, 1, true},
		{[]uint16{'e', 0x301}, []uint16{0xe9}, 1, -1, true},
		{[]uint16{'e', 0x301}, []uint16{0x301}, 1, 1, true},
		{[]uint16{0xad, 0}, []uint16{0xad, 0}, 0, -1, true},
	} {
		got, err := e.IndexOfFrom(c.Source, c.Value, c.Start)
		if err != nil || got != c.Index {
			t.Fatal("range differs", c, got, err)
		}
		ends, err := e.EndsWith(c.Source, c.Value)
		if err != nil || ends != c.Ends {
			t.Fatal("suffix differs", c, ends, err)
		}
	}
	for _, c := range []struct {
		Source, Value []uint16
		Start         int
		Want          error
	}{
		{nil, nil, -1, ErrNullSource}, {nil, []uint16{}, 1, ErrNullSource}, {[]uint16{}, nil, -1, ErrNullValue},
		{[]uint16{}, []uint16{}, -1, ErrStartIndex}, {[]uint16{'a'}, []uint16{}, 2, ErrStartIndex},
	} {
		_, err := e.IndexOfFrom(c.Source, c.Value, c.Start)
		if !errors.Is(err, c.Want) {
			t.Fatal("original argument precedence differs", c, err)
		}
	}
}
