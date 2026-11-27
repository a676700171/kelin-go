package legacy

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
)

type clrRuleCompositeOriginalBox struct {
	Kind   string
	Number int32
	Text   Text
}

type clrRuleCompositeOriginalCase struct {
	Name, Group, Exception string
	Format, Output         Text
	Args                   []clrRuleCompositeOriginalBox
	Implemented            bool
}

func TestCLRRuleCompositeOriginalFramework(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_clr_rule_composite_format.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "E059530FC444557C9177CC9D8B0F80319CD54BE31ACAA8467B2931539AA8742D" {
		t.Fatal("closed direct Framework format fixture changed", err)
	}
	var data struct {
		Manifest struct {
			Version, Cases, Implemented, Pending int
			Page, Framework, Culture, Method     string
			Currency                             Text `json:"currency_symbol"`
		}
		Cases []clrRuleCompositeOriginalCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Page != "clr-rule-composite-format" || m.Cases != 1369 || len(data.Cases) != 1369 || m.Implemented != 1345 || m.Pending != 24 || m.Framework != "4.0.30319.42000" || m.Culture != "zh-CN" || m.Method != "System.String.Format(System.String,System.Object[])" || !slices.Equal(m.Currency, Text{0x00a5}) {
		t.Fatal("direct Framework format manifest differs")
	}
	seen, implemented, pending := map[string]bool{}, 0, 0
	for _, c := range data.Cases {
		if seen[c.Name] {
			t.Fatal("duplicate direct Framework case", c.Name)
		}
		seen[c.Name] = true
		if c.Implemented {
			implemented++
		} else {
			pending++
			if c.Group != "pending-custom-exponent" || c.Exception != "" || !slices.Contains([]string{"{0:0.00E+00}", "{0:E+00}", "{0:e-0}"}, c.Format.String()) {
				t.Fatal("pending classification changed the native success domain", c.Name)
			}
		}
		t.Run(c.Name, func(t *testing.T) {
			var args []any
			if c.Args != nil {
				args = make([]any, len(c.Args))
			}
			for i, box := range c.Args {
				switch box.Kind {
				case "int32":
					args[i] = box.Number
				case "text":
					args[i] = box.Text
				case "null":
					args[i] = nil
				default:
					t.Fatal("unexpected native box type", box.Kind)
				}
			}
			got, err := FormatCLRRuleCompositeZhCN(c.Format, args)
			if !c.Implemented {
				if !errors.Is(err, ErrCLRRuleFormatPending) || got != nil {
					t.Fatalf("unimplemented native-success format must stay pending, not a fake FormatException: got=%v err=%v native=%v", got, err, c.Output)
				}
				return
			}
			kind := ""
			if err != nil {
				var typed interface{ CLRType() string }
				if errors.Is(err, ErrCLRFormat) {
					kind = "System.FormatException"
				} else if errors.As(err, &typed) {
					kind = typed.CLRType()
				} else {
					t.Fatalf("implemented case returned untyped/pending error: %v; native output=%v", err, c.Output)
				}
			}
			if kind != c.Exception || !slices.Equal(got, c.Output) {
				t.Fatalf("direct Framework format mismatch: format=%v args=%#v got=%v (%q) error=%q; native=%v (%q) error=%q", c.Format, args, got, got.String(), kind, c.Output, c.Output.String(), c.Exception)
			}
		})
	}
	if implemented != 1345 || pending != 24 {
		t.Fatal("implemented/pending case membership differs", implemented, pending)
	}
}
