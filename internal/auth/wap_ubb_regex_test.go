package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type wapUBBOracleCapture struct {
	Index, Length int
	Value         legacy.Text
}

type wapUBBOracleGroup struct {
	Success bool
	wapUBBOracleCapture
	Captures []wapUBBOracleCapture
}

type wapUBBOracleMatch struct {
	Success bool
	wapUBBOracleCapture
	Groups []wapUBBOracleGroup
}

func wapUBBRegexError(err error) *string {
	if err == nil {
		return nil
	}
	name := "UNEXPECTED: " + err.Error()
	switch {
	case errors.Is(err, ErrWAPUBBRegexNull):
		name = "System.ArgumentNullException"
	case errors.Is(err, ErrWAPUBBRegexReplace):
		name = "System.ArgumentException"
	case errors.Is(err, ErrWAPUBBRegexCount):
		name = "System.ArgumentOutOfRangeException"
	}
	return &name
}

func TestOriginalWAPUBBRegex(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_ubb_regex.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != "6f75bd64376e7b99c2e1b8f8e864abf21ecd2f2bfeeed5c23a13f6ae5865a553" {
		t.Fatal("original UBB Regex evidence changed")
	}
	var fixture struct {
		Assembly     string `json:"assembly_sha256"`
		Instructions int
		Handlers     []struct {
			Type     string
			TryStart int `json:"try_start"`
			TryEnd   int `json:"try_end"`
			Start    int `json:"handler_start"`
			End      int `json:"handler_end"`
		}
		Catalog []struct {
			Offset  int
			Pattern string
			Numbers []int
			Names   []string
			Example legacy.Text
			Cases   []struct {
				Source, Replacement, Result legacy.Text
				Count                       int32
				Matches                     []wapUBBOracleMatch
				MatchError                  *string `json:"match_exception"`
				ReplaceError                *string `json:"replace_exception"`
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Instructions != 6460 || len(fixture.Handlers) != 5 || len(fixture.Catalog) != 69 || len(wapUBBRegexPatterns) != 69 {
		t.Fatal("original UBB catalog shape changed")
	}
	if fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("original assembly provenance changed")
	}
	for n, offsets := range [][4]int{{4953, 5496, 5496, 5516}, {5618, 5850, 5850, 5870}, {5972, 6756, 6756, 6776}, {6878, 7057, 7057, 7077}, {17232, 17314, 17314, 17334}} {
		h := fixture.Handlers[n]
		if h.Type != "System.Exception" || [4]int{h.TryStart, h.TryEnd, h.Start, h.End} != offsets {
			t.Fatal("original catch boundaries changed")
		}
	}
	total := 0
	for p, item := range fixture.Catalog {
		if item.Pattern != wapUBBRegexPatterns[p] {
			t.Fatalf("catalog %d: %q != %q", p, wapUBBRegexPatterns[p], item.Pattern)
		}
		r, err := NewWAPUBBRegex(item.Pattern)
		if err != nil {
			t.Fatal(err)
		}
		if len(item.Numbers) != r.regex.NumSubexp()+1 || len(item.Names) != len(item.Numbers) {
			t.Fatal("original group catalog changed")
		}
		for n := range item.Numbers {
			if item.Numbers[n] != n || item.Names[n] != strconv.Itoa(n) {
				t.Fatal("original group numbering changed")
			}
		}
		if item.Offset <= 0 || (p > 0 && item.Offset <= fixture.Catalog[p-1].Offset) {
			t.Fatal("original constructor order changed")
		}
		for c, test := range item.Cases {
			total++
			matches, err := r.Matches(test.Source)
			if !reflect.DeepEqual(wapUBBRegexError(err), test.MatchError) {
				t.Fatalf("pattern %d case %d: Match error %v != %v", p, c, wapUBBRegexError(err), test.MatchError)
			}
			var actual []wapUBBOracleMatch
			if matches != nil {
				actual = make([]wapUBBOracleMatch, len(matches))
				for n, m := range matches {
					actual[n] = wapUBBOracleMatch{Success: m.Success, wapUBBOracleCapture: wapUBBOracleCapture{m.Index, m.Length, m.Value}, Groups: make([]wapUBBOracleGroup, len(m.Groups))}
					for g, group := range m.Groups {
						value := wapUBBOracleGroup{Success: group.Success, wapUBBOracleCapture: wapUBBOracleCapture{group.Index, group.Length, group.Value}, Captures: make([]wapUBBOracleCapture, len(group.Captures))}
						for k, capture := range group.Captures {
							value.Captures[k] = wapUBBOracleCapture{capture.Index, capture.Length, capture.Value}
						}
						actual[n].Groups[g] = value
					}
				}
			}
			if !reflect.DeepEqual(actual, test.Matches) {
				t.Fatalf("pattern %d case %d source=%v: Match/NextMatch/Group/Capture\ngot=%#v\nwant=%#v", p, c, test.Source, actual, test.Matches)
			}
			result, err := r.Replace(test.Source, test.Replacement, test.Count)
			if !reflect.DeepEqual(wapUBBRegexError(err), test.ReplaceError) || !reflect.DeepEqual(result, test.Result) {
				t.Fatalf("pattern %d case %d: Replace input=%v replacement=%v count=%d\ngot=%v error=%v\nwant=%v error=%v", p, c, test.Source, test.Replacement, test.Count, result, wapUBBRegexError(err), test.Result, test.ReplaceError)
			}
		}
	}
	if total != 83643 {
		t.Fatalf("original vector count %d", total)
	}
}

func TestWAPUBBRegexRejectsGeneralPatterns(t *testing.T) {
	for _, pattern := range []string{"", "(.*)", "(?i)" + wapUBBRegexPatterns[0], "(.)\\1", "[arbitrary]"} {
		if _, err := NewWAPUBBRegex(pattern); !errors.Is(err, ErrWAPUBBRegexPattern) {
			t.Fatalf("arbitrary pattern accepted: %q %v", pattern, err)
		}
	}
}

func TestWAPUBBRegexInputsRemainImmutable(t *testing.T) {
	r, err := NewWAPUBBRegex(wapUBBRegexPatterns[20])
	if err != nil {
		t.Fatal(err)
	}
	source := legacy.TextFromString("prefix[b]body[/b]suffix")
	original := append(legacy.Text{}, source...)
	matches, err := r.Matches(source)
	if err != nil {
		t.Fatal(err)
	}
	matches[0].Value[0] = 'x'
	matches[0].Groups[2].Value[0] = 'x'
	result, err := r.Replace(source, legacy.TextFromString("$2"), -1)
	if err != nil {
		t.Fatal(err)
	}
	result[0] = 'x'
	if !reflect.DeepEqual(source, original) {
		t.Fatal("mutable output changed original input")
	}
}
