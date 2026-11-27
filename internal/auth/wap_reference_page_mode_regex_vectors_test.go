package auth

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferencePageModeIncludeCLRRegexVectors(t *testing.T) {
	for _, fixture := range []struct {
		file, hash string
		rows       int
	}{
		{"reference_include_regex_20261109.txt", "341D0D0AA794A60B3A1BBC151830EF4173A7ECEFC0BE6257BF31D8540A07BB3E", 26},
		{"reference_include_grammar_20261109.txt", "14F47CA6193DD07B0DBD653C961474B526E6778DCB4F2887E3B79FDDA33A8B76", 40},
	} {
		t.Run(fixture.file, func(t *testing.T) { referencePageModeRegexVectors(t, fixture.file, fixture.hash, fixture.rows) })
	}
}

func referencePageModeRegexVectors(t *testing.T, filename, hash string, expectedRows int) {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + filename)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
		t.Fatal("native source-derived fixture changed")
	}
	decode := func(raw string) legacy.Text {
		bytes, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(bytes)%2 != 0 {
			t.Fatal(raw, err)
		}
		out := make(legacy.Text, len(bytes)/2)
		for i := range out {
			out[i] = uint16(bytes[i*2]) | uint16(bytes[i*2+1])<<8
		}
		return out
	}
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	rows := 0
	for scanner.Scan() {
		fields := strings.Split(strings.TrimPrefix(scanner.Text(), "\ufeff"), "|")
		if len(fields) != 5 {
			t.Fatal(fields)
		}
		source, include, want := decode(fields[0]), decode(fields[1]), decode(fields[2])
		lookups, codes := 0, 0
		wantLookups, err := strconv.Atoi(fields[3])
		if err != nil {
			t.Fatal(err)
		}
		wantCodes, err := strconv.Atoi(fields[4])
		if err != nil {
			t.Fatal(err)
		}
		p := WAPReferenceIncludeSteps{
			IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
			Lookup: func(legacy.Text, legacy.Text, legacy.Text, int64) (legacy.Text, error) {
				lookups++
				return include, nil
			},
			GenerateCode: func(n int) (legacy.Text, error) {
				codes++
				if n != 8 {
					t.Fatal(n)
				}
				return legacy.TextFromString("12345678"), nil
			},
		}
		got, err := GetWAPReferenceInclude(source, nil, nil, 0, &WAPWMLContext{}, p)
		if err != nil || !slices.Equal(got, want) || lookups != wantLookups || codes != wantCodes {
			t.Errorf("vector %d source=%v include=%v got=%v want=%v lookups=%d/%d codes=%d/%d err=%v", rows, source, include, got, want, lookups, wantLookups, codes, wantCodes, err)
		}
		rows++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if rows != expectedRows {
		t.Fatal("incomplete CLR source-derived regex matrix", rows)
	}
}
