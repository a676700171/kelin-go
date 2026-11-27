package clrculture

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func smallEngine() *Engine {
	t := &nlsTable{Flags: 1, Compressions: map[[2]uint16]weight{}}
	t.Weights['a'] = makeWeight(2, 14, 2, 2)
	t.Weights['A'] = makeWeight(2, 14, 2, 18)
	t.Weights['e'] = makeWeight(0x21, 14, 2, 2)
	t.Weights[0xe9] = makeWeight(0x21, 14, 14, 2)
	t.Weights[0x301] = makeWeight(0, 1, 12, 0)
	return &Engine{table: t}
}

func TestRuntimeCultureNullIdentityAndBoundaries(t *testing.T) {
	e := smallEngine()
	for _, c := range []struct {
		Source, Value []uint16
		Starts        bool
		Index         int
	}{
		{[]uint16{}, []uint16{0xad}, true, -1},
		{[]uint16{0xad, 'a'}, []uint16{'a'}, true, 1},
		{[]uint16{'a'}, []uint16{'A'}, false, -1},
		{[]uint16{'e', 0x301}, []uint16{'e'}, false, -1},
		{[]uint16{'e', 0x301}, []uint16{0xe9}, true, 0},
		{[]uint16{'a', 0}, []uint16{'a', 0xad}, false, -1},
		{[]uint16{'a', 0xad, 0x301}, []uint16{'a', 0xad}, false, -1},
		{[]uint16{0xad, 0}, []uint16{0xad, 0}, false, -1},
	} {
		starts, err := e.StartsWith(c.Source, c.Value)
		if err != nil || starts != c.Starts {
			t.Fatal("prefix boundary differs", c, starts, err)
		}
		index, err := e.IndexOf(c.Source, c.Value)
		if err != nil || index != c.Index {
			t.Fatal("index boundary differs", c, index, err)
		}
	}
	same := []uint16{0xad, 0}
	if starts, err := e.StartsWith(same, same); err != nil || !starts {
		t.Fatal("same original string reference lost", starts, err)
	}
	for _, c := range []struct {
		Source, Value []uint16
		Want          error
	}{{nil, nil, ErrNullSource}, {nil, []uint16{}, ErrNullSource}, {[]uint16{}, nil, ErrNullValue}} {
		_, a := e.StartsWith(c.Source, c.Value)
		_, b := e.IndexOf(c.Source, c.Value)
		if !errors.Is(a, c.Want) || !errors.Is(b, c.Want) {
			t.Fatal("null precedence differs", a, b)
		}
	}
}

func TestRuntimeResourceNoFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.nls")
	if _, err := LoadFile(path); err == nil {
		t.Fatal("missing resource accepted")
	}
	if err := os.WriteFile(path, []byte("not a verified sorting resource"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Fatal("unknown resource silently substituted")
	}
}
