package auth

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceIncludeCodeCLRSourceDerivedVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/reference_include_code_20261109.txt")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "FD3D175E7C3E1A56A37D3424544C9240373845EE6C1EA6D8C3089AE43ACACF09" {
		t.Fatal("native source-derived fixture changed")
	}
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	count := 0
	for scanner.Scan() {
		fields := strings.Split(strings.TrimPrefix(scanner.Text(), "\ufeff"), "|")
		if len(fields) != 6 {
			t.Fatal(fields)
		}
		values := make([]int64, 5)
		for i := range values {
			values[i], err = strconv.ParseInt(fields[i], 10, 64)
			if err != nil {
				t.Fatal(err)
			}
		}
		rep := int32(values[1])
		p := WAPReferenceCodeSteps{
			Ticks:  func() (int64, error) { return values[0], nil },
			Rep:    func() (int32, error) { return rep, nil },
			SetRep: func(v int32) error { rep = v; return nil },
			NewRandom: func(seed int32) (WAPReferenceCodeRandom, error) {
				if seed != int32(values[3]) {
					t.Fatal("native seed differs", fields, seed)
				}
				return referenceCodeRandom{legacy.NewFrameworkRandom(seed)}, nil
			},
		}
		got, err := GenerateWAPReferenceIncludeCode(int32(values[2]), p)
		if err != nil || got.String() != fields[5] || rep != int32(values[4]) {
			t.Fatal(fields, got, err, rep)
		}
		count++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count != 72 {
		t.Fatal("incomplete CLR source-derived matrix", count)
	}
}

func TestWAPReferenceIncludeCodeSeparateRepReadsAndZeroCountConstruction(t *testing.T) {
	var trace []string
	reads := 0
	p := WAPReferenceCodeSteps{
		Ticks: func() (int64, error) { trace = append(trace, "ticks"); return 64, nil },
		Rep:   func() (int32, error) { trace = append(trace, "rep"); reads++; return []int32{0, 31, 65}[reads-1], nil },
		SetRep: func(value int32) error {
			trace = append(trace, "set")
			if value != 32 {
				t.Fatal(value)
			}
			return nil
		},
		NewRandom: func(seed int32) (WAPReferenceCodeRandom, error) {
			trace = append(trace, "new")
			if seed != 96 {
				t.Fatal(seed)
			}
			return nil, nil
		},
	}
	got, err := GenerateWAPReferenceIncludeCode(0, p)
	if err != nil || got == nil || len(got) != 0 || !reflect.DeepEqual(trace, []string{"ticks", "rep", "rep", "set", "rep", "new"}) {
		t.Fatal(got, err, trace)
	}
}
