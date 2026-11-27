package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type wapTitlePrefixCall struct {
	Name           string
	Source, Search legacy.Text
	Start, Length  int
	Result         int
	Value          legacy.Text
	Values         []legacy.Text
}

type wapTitlePrefixCase struct {
	Source, Search legacy.Text
	Times          int32
	FailIndex      bool `json:"fail_index"`
	Result         *int32
	Complete       bool
	Exception      *string
	Calls          []wapTitlePrefixCall
}

var errWAPTitleProbe = errors.New("original observed IndexOf failure")

func wapTitlePrefixException(err error) *string {
	if err == nil {
		return nil
	}
	name := "unclassified:" + err.Error()
	switch {
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, ErrWAPCountStart), errors.Is(err, legacy.ErrLegacySubstring):
		name = "System.ArgumentOutOfRangeException"
	case errors.Is(err, errWAPTitleProbe):
		name = "System.InvalidOperationException"
	}
	return &name
}

func wapTitleTestSteps(t *testing.T, c wapTitlePrefixCase) (WAPTitlePrefixSteps, func()) {
	t.Helper()
	position := 0
	consume := func(name string, source legacy.Text) wapTitlePrefixCall {
		t.Helper()
		if position >= len(c.Calls) {
			t.Fatal("unobserved original prefix operation", name)
		}
		want := c.Calls[position]
		position++
		if want.Name != name || !reflect.DeepEqual(want.Source, source) {
			t.Fatalf("original prefix operation %d differs: %s/%s %v/%v", position, name, want.Name, source, want.Source)
		}
		return want
	}
	p := WAPTitlePrefixSteps{
		IndexOfFrom: func(source, search legacy.Text, start int) (int, error) {
			want := consume("index", source)
			if !reflect.DeepEqual(search, want.Search) || start != want.Start {
				t.Fatalf("CountTime native search arguments differ: %v/%v %d/%d", search, want.Search, start, want.Start)
			}
			if c.FailIndex {
				return 0, errWAPTitleProbe
			}
			// Culture is a named observation, not an implementation from fixtures.
			return want.Result, nil
		},
		ObserveSplit: func(source legacy.Text, values []legacy.Text) error {
			want := consume("split", source)
			if !reflect.DeepEqual(values, want.Values) {
				t.Fatalf("real UTF-16 Split differs: %v/%v", values, want.Values)
			}
			return nil
		},
		ObserveTail: func(source legacy.Text, start, length int, value legacy.Text) error {
			want := consume("tail", source)
			if start != want.Start || length != want.Length || !reflect.DeepEqual(value, want.Value) {
				t.Fatalf("real UTF-16 Substring differs: %d/%d %d/%d %v/%v", start, want.Start, length, want.Length, value, want.Value)
			}
			return nil
		},
	}
	return p, func() {
		if position != len(c.Calls) {
			t.Fatalf("missing original prefix operations: %d/%d", position, len(c.Calls))
		}
	}
}

func TestOriginalWAPCountAndTitlePrefix(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_title_prefix.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "3AE121019C4BB91C0B9A167292CE7A186BBA0875362BE35420660145A46CD361" {
		t.Fatal("original CountTime/GetTitle prefix evidence changed")
	}
	var fixture struct {
		AssemblySHA256    string `json:"assembly_sha256"`
		Culture           string
		CountInstructions int `json:"count_instructions"`
		Cases, Prefixes   []wapTitlePrefixCase
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || fixture.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Culture != "zh-CN" || fixture.CountInstructions != 82 || len(fixture.Cases) != 2218 || len(fixture.Prefixes) != 1048 {
		t.Fatal("incomplete original prefix evidence", err)
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprintf("count/%d", n), func(t *testing.T) {
			p, finish := wapTitleTestSteps(t, c)
			value, err := CountWAPTime(c.Source, c.Search, c.Times, p.IndexOfFrom)
			finish()
			if !reflect.DeepEqual(wapTitlePrefixException(err), c.Exception) || (err == nil && (c.Result == nil || value != *c.Result)) {
				t.Fatalf("CountTime result/exception differs: %d/%v %v/%v", value, c.Result, err, c.Exception)
			}
		})
	}
	for n, c := range fixture.Prefixes {
		t.Run(fmt.Sprintf("prefix/%d", n), func(t *testing.T) {
			p, finish := wapTitleTestSteps(t, c)
			value, err := ParseWAPTitlePrefix(c.Source, p)
			finish()
			if !reflect.DeepEqual(wapTitlePrefixException(err), c.Exception) || (err == nil) != c.Complete {
				t.Fatal("original prefix completion/exception differs", err, c.Exception, c.Complete)
			}
			if err == nil && (!reflect.DeepEqual(value.Module, c.Calls[0].Values[0]) || !reflect.DeepEqual(value.Arguments, c.Calls[len(c.Calls)-1].Value) || int(value.ArgumentOffset) != c.Calls[len(c.Calls)-1].Start) {
				t.Fatal("original prefix return values differ", value)
			}
			printable := c.Source != nil
			for _, unit := range c.Source {
				printable = printable && unit >= 0x20 && unit <= 0x7e
			}
			if printable {
				actual, actualErr := ParseWAPTitlePrefix(c.Source, WAPTitlePrefixSteps{IndexOfFrom: IndexWAPTitleEqualsASCII})
				if !reflect.DeepEqual(actual, value) || !reflect.DeepEqual(wapTitlePrefixException(actualErr), c.Exception) {
					t.Fatal("bounded REAL ASCII adapter differs from native prefix", actual, value, actualErr)
				}
			}
		})
	}
}

func TestWAPTitlePrefixMissingDependenciesAndCopies(t *testing.T) {
	text := legacy.TextFromString
	for _, times := range []int32{-2147483648, -1, 0} {
		if value, err := CountWAPTime(nil, text("="), times, nil); err != nil || value != 1 {
			t.Fatal("nonpositive count must not dereference source or culture", times, value, err)
		}
	}
	if value, err := CountWAPTime(nil, text(""), 2147483647, nil); err != nil || value != 0 {
		t.Fatal("empty search must return without source access", value, err)
	}
	if _, err := CountWAPTime(nil, nil, 0, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null search must fail before count", err)
	}
	if _, err := ParseWAPTitlePrefix(text("book=2"), WAPTitlePrefixSteps{}); !errors.Is(err, ErrWAPTitlePending) {
		t.Fatal("missing culture must not become successful ordinal parsing", err)
	}
	for _, source := range []legacy.Text{text("book=\u4e2d"), text("book\u00ad=2"), text("x\n=1"), {0xd800, '=', '2'}} {
		if _, err := ParseWAPTitlePrefix(source, WAPTitlePrefixSteps{IndexOfFrom: IndexWAPTitleEqualsASCII}); !errors.Is(err, ErrWAPTitlePending) {
			t.Fatal("bounded ASCII adapter silently accepted Unicode/control", source, err)
		}
	}
	if _, err := IndexWAPTitleEqualsASCII(text("abc"), text("a"), 0); !errors.Is(err, ErrWAPTitlePending) {
		t.Fatal("bounded ASCII adapter accepted a general search", err)
	}
	for _, c := range []struct {
		source, module, args string
		offset               int32
	}{
		{"=x", "", "=x", 0}, {"=x=3", "", "3", 3}, {"book", "book", "book", 0}, {"book=1=2", "book", "1=2", 5}, {"book=", "book", "", 5},
	} {
		source := text(c.source)
		result, err := ParseWAPTitlePrefix(source, WAPTitlePrefixSteps{IndexOfFrom: IndexWAPTitleEqualsASCII})
		if err != nil || !reflect.DeepEqual(result.Module, text(c.module)) || !reflect.DeepEqual(result.Arguments, text(c.args)) || result.ArgumentOffset != c.offset {
			t.Fatal("original offset behavior changed", c, result, err)
		}
		for n := range source {
			source[n] = 'z'
		}
		if !reflect.DeepEqual(result.Module, text(c.module)) || !reflect.DeepEqual(result.Arguments, text(c.args)) {
			t.Fatal("prefix result aliases caller source", c)
		}
	}
}
