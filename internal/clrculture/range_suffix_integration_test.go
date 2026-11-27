package clrculture

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
)

func TestCLRRangeSuffixFullEvidence(t *testing.T) {
	path, oracle := os.Getenv("KELIN_TEST_NLS_TABLE"), os.Getenv("KELIN_TEST_CLR_RANGE_SUFFIX")
	if path == "" || oracle == "" {
		t.Skip("requires explicit private NLS and original range/suffix evidence")
	}
	engine, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(oracle)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "012A239387445F49BB0F5572B0CC48774CA87042298AFC835D6590245AA0979F" {
		t.Fatal("original range/suffix metadata changed", err)
	}
	var metadata struct {
		Cases, Ranges int
		Hash          string `json:"cases_sha256"`
	}
	if err := json.Unmarshal(raw, &metadata); err != nil || metadata.Cases != 471111 || metadata.Ranges != 2930715 || metadata.Hash != "E854D60FD1C499E4C0029F50563BF2F7AF21239532F81B661832C54FF2C23D19" {
		t.Fatal("range/suffix evidence shape changed", err)
	}
	f, err := os.Open(oracle + ".cases.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	hash := sha256.New()
	r := bufio.NewReader(io.TeeReader(f, hash))
	var header [8]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || string(header[:]) != "KLNRS01\x00" {
		t.Fatal("range/suffix header changed", err)
	}
	readInt := func() int {
		var n int32
		if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
			t.Fatal(err)
		}
		return int(n)
	}
	readByte := func() byte {
		b, err := r.ReadByte()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	wantError := func(code byte) error {
		switch code {
		case 0:
			return nil
		case 1:
			return ErrNullSource
		case 2:
			return ErrNullValue
		case 3:
			return ErrStartIndex
		default:
			t.Fatal("unrecognized original exception", code)
			return nil
		}
	}
	if readInt() != metadata.Cases {
		t.Fatal("pair count changed")
	}
	endsDiff, fromDiff, ranges := 0, 0, 0
	for n := 0; n < metadata.Cases; n++ {
		source, err := readPrefixText(r)
		if err != nil {
			t.Fatal(err)
		}
		value, err := readPrefixText(r)
		if err != nil {
			t.Fatal(err)
		}
		if readByte() == 1 && source != nil {
			value = source
		}
		ends, endsError := readByte() == 1, wantError(readByte())
		got, err := engine.EndsWith(source, value)
		if !errors.Is(err, endsError) || endsError == nil && got != ends {
			if endsDiff < 20 {
				t.Logf("ends %d: %04X / %04X want=%v got=%v err=%v", n, source, value, ends, got, err)
			}
			endsDiff++
		}
		count := readInt()
		for j := 0; j < count; j++ {
			start, want, code := readInt(), readInt(), readByte()
			slice, sliceCode := readInt(), readByte()
			got, err := engine.IndexOfFrom(source, value, start)
			if !errors.Is(err, wantError(code)) || code == 0 && got != want {
				if fromDiff < 20 {
					t.Logf("from %d/%d: %04X / %04X want=%d got=%d err=%v slice=%d/%d", n, start, source, value, want, got, err, slice, sliceCode)
				}
				fromDiff++
			}
			ranges++
		}
	}
	if _, err := r.ReadByte(); err != io.EOF {
		t.Fatal("trailing range/suffix data", err)
	}
	if fmt.Sprintf("%X", hash.Sum(nil)) != metadata.Hash || ranges != metadata.Ranges {
		t.Fatal("range evidence incomplete or hash changed")
	}
	if endsDiff != 0 || fromDiff != 0 {
		t.Fatalf("%d suffix differences; %d range differences", endsDiff, fromDiff)
	}
	t.Logf("%d original suffix states and %d UTF-16 range states matched", metadata.Cases, ranges)
}
