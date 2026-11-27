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

func readPrefixText(r io.Reader) ([]uint16, error) {
	var n int32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	if n == -1 {
		return nil, nil
	}
	if n < 0 || n > 1<<20 {
		return nil, fmt.Errorf("invalid prefix text length %d", n)
	}
	s := make([]uint16, n)
	if err := binary.Read(r, binary.LittleEndian, s); err != nil {
		return nil, err
	}
	return s, nil
}

func TestCLRPrefixFullEvidence(t *testing.T) {
	path, oracle := os.Getenv("KELIN_TEST_NLS_TABLE"), os.Getenv("KELIN_TEST_CLR_PREFIX")
	if path == "" || oracle == "" {
		t.Skip("requires explicit private NLS table and original prefix evidence")
	}
	engine, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(oracle)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "705AA1611D5E29A844B1E0F4E060B8E6193E67F1B887F7584D94E8283FF682DF" {
		t.Fatal("prefix oracle metadata changed")
	}
	var metadata struct {
		Count int    `json:"cases"`
		Hash  string `json:"cases_sha256"`
	}
	if err := json.Unmarshal(raw, &metadata); err != nil || metadata.Count != 468466 || metadata.Hash != "98B9DCD192E212CB453D19CCCB3613857D78E906B01CAD645CF36038527A93B3" {
		t.Fatal("prefix evidence incomplete", err)
	}
	f, err := os.Open(oracle + ".cases.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	hash := sha256.New()
	r := bufio.NewReader(io.TeeReader(f, hash))
	var header [8]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || string(header[:]) != "KLNPF02\x00" {
		t.Fatal("prefix header differs", err)
	}
	var count int32
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil || int(count) != metadata.Count {
		t.Fatal("prefix count differs", err)
	}
	differences := 0
	indexDifferences := 0
	for n := 0; n < int(count); n++ {
		source, err := readPrefixText(r)
		if err != nil {
			t.Fatal(err)
		}
		value, err := readPrefixText(r)
		if err != nil {
			t.Fatal(err)
		}
		starts, err := r.ReadByte()
		if err != nil {
			t.Fatal(err)
		}
		exception, err := r.ReadByte()
		if err != nil {
			t.Fatal(err)
		}
		var index int32
		if err := binary.Read(r, binary.LittleEndian, &index); err != nil {
			t.Fatal(err)
		}
		same, err := r.ReadByte()
		if err != nil {
			t.Fatal(err)
		}
		if same == 1 && source != nil && value != nil {
			value = source
		}
		got, err := engine.StartsWith(source, value)
		if exception != 0 {
			want := ErrNullSource
			if exception == 2 {
				want = ErrNullValue
			}
			if !errors.Is(err, want) {
				t.Fatal("CLR prefix exception differs", n, err)
			}
			_, indexErr := engine.IndexOf(source, value)
			if !errors.Is(indexErr, want) {
				t.Fatal("CLR index exception differs", n, indexErr)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got != (starts == 1) {
			if differences < 16 {
				t.Logf("prefix %d: %s / %s want=%v got=%v index=%d", n, fmt.Sprintf("%04X", source), fmt.Sprintf("%04X", value), starts == 1, got, index)
			}
			differences++
		}
		candidate, err := engine.IndexOf(source, value)
		if err != nil {
			t.Fatal(err)
		}
		if candidate != int(index) {
			if indexDifferences < 16 {
				t.Logf("index %d: %s / %s want=%d got=%d", n, fmt.Sprintf("%04X", source), fmt.Sprintf("%04X", value), index, candidate)
			}
			indexDifferences++
		}
	}
	if _, err := r.ReadByte(); err != io.EOF {
		t.Fatal("prefix trailing data")
	}
	if fmt.Sprintf("%X", hash.Sum(nil)) != metadata.Hash {
		t.Fatal("prefix sidecar hash changed")
	}
	if differences != 0 || indexDifferences != 0 {
		t.Fatalf("%d prefix differences; %d index differences", differences, indexDifferences)
	}
	t.Logf("%d actual CLR prefix cases matched", count)
}
