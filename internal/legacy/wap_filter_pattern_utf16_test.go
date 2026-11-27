package legacy

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

//go:embed testdata/csharp_wap_filter_pattern.json
var wapFilterPatternUTF16Oracle []byte

func TestWAPFilterPatternAgainstOriginalFrameworkUTF16(t *testing.T) {
	if got := fmt.Sprintf("%X", sha256.Sum256(wapFilterPatternUTF16Oracle)); got != "0930898F97CF60184212D4157766AABF2E53B40071834D3DF578486E3ECF14C4" {
		t.Fatalf("original Framework UTF-16 filter-pattern fixture changed: %s", got)
	}
	var oracle struct {
		WebsiteSHA256 string `json:"website_sha256"`
		Culture       string
		Shape         struct {
			Instructions  int
			Catches       int
			RegexOverload string `json:"regex_overload"`
			Replacement  string
			Options      int
		}
		Cases []struct {
			Value, Pattern, Result Text
			Supported              bool
			Exception              string
		}
	}
	if err := json.Unmarshal(wapFilterPatternUTF16Oracle, &oracle); err != nil {
		t.Fatal(err)
	}
	if oracle.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		oracle.Culture != "zh-CN" || oracle.Shape.Instructions != 591 || oracle.Shape.Catches != 2 ||
		oracle.Shape.RegexOverload != "System.String System.Text.RegularExpressions.Regex::Replace(System.String,System.String,System.String,System.Text.RegularExpressions.RegexOptions)" ||
		oracle.Shape.Replacement != "*" || oracle.Shape.Options != 1 || len(oracle.Cases) != 238 {
		t.Fatal("original Framework filter-pattern boundary is incomplete")
	}
	supported, unsupported := 0, 0
	for index, c := range oracle.Cases {
		if c.Supported {
			supported++
		} else {
			unsupported++
		}
		t.Run(fmt.Sprintf("%03d/%t", index, c.Supported), func(t *testing.T) {
			originalValue := append(Text{}, c.Value...)
			originalPattern := append(Text{}, c.Pattern...)
			got, err := WAPFilterPattern(c.Value, c.Pattern)
			if !reflect.DeepEqual(c.Value, originalValue) || !reflect.DeepEqual(c.Pattern, originalPattern) {
				t.Fatal("filter-pattern adapter mutated original UTF-16 input")
			}
			if !c.Supported {
				// Both valid and invalid original escaped/metachar patterns remain
				// pending, rather than manufacturing a matching or caught result.
				if !errors.Is(err, ErrWAPFilterPatternPending) || got != nil {
					t.Fatalf("unverified surrogate syntax became a filter result: %04X %v", got, err)
				}
				return
			}
			if c.Exception != "" || err != nil || !reflect.DeepEqual(got, c.Result) {
				t.Fatalf("original Regex.Replace UTF-16 differs: got %04X %v; want %04X %s", got, err, c.Result, c.Exception)
			}
		})
	}
	if supported != 140 || unsupported != 98 {
		t.Fatalf("original support-boundary counts changed: %d/%d", supported, unsupported)
	}
}

func TestWAPFilterPatternConversionPreservesNonSurrogateSyntax(t *testing.T) {
	for _, pattern := range []Text{nil, {}, TextFromString(`(?<=x)y`), TextFromString(`\d+`), TextFromString("\u0130\u4e2d")} {
		got, err := wapFilterPatternUTF16(pattern)
		if err != nil || got != pattern.String() {
			t.Fatalf("existing non-surrogate pattern changed: %q %v", got, err)
		}
	}
	if _, err := wapFilterPatternUTF16(Text{0x0130, 0xd800}); !errors.Is(err, ErrWAPFilterPatternPending) {
		t.Fatalf("unverified mixed Unicode/surrogate casing was added: %v", err)
	}
}
