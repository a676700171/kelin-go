package legacy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"testing"
)

type clrVisitRegularCase struct {
	ID, Group         string
	Value             Text  `json:"value_utf16"`
	Key               int32 `json:"key"`
	Result            string
	ResultCLRType     string  `json:"result_clr_type"`
	MethodException   *string `json:"method_exception"`
	Selected          Text    `json:"selected_utf16"`
	BoundaryStage     string  `json:"boundary_stage"`
	BoundaryException *string `json:"boundary_exception"`
}

func clrVisitRegularCases(t *testing.T) []clrVisitRegularCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/clr_visit_regular.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != "6b9114ce49f35ee7d968190d310cc89ec252d89b32f0ea169d8970e95037a42f" {
		t.Fatal("frozen original raw regular evidence changed")
	}
	var fixture struct {
		ClassHash string `json:"class_sha256"`
		Culture   string
		Audit     struct {
			Count    int    `json:"instruction_count"`
			ILHash   string `json:"il_sha256"`
			Handlers []struct {
				Catch string `json:"catch_type"`
			}
		}
		Cases []clrVisitRegularCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 114 || fixture.Culture != "zh-CN" || fixture.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Audit.Count != 40 || fixture.Audit.ILHash != "63A9C1D3D61D555C569AB3938FF0D0211041AA143E1B381EFA08FF5C135EEF10" || len(fixture.Audit.Handlers) != 1 || fixture.Audit.Handlers[0].Catch != "System.Exception" {
		t.Fatal("original raw regular leaf/culture/evidence profile changed")
	}
	return fixture.Cases
}

func TestCLRVisitLevelRegularZhCNAgainstOriginal(t *testing.T) {
	groups := make(map[string]int)
	for _, c := range clrVisitRegularCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			groups[c.Group]++
			before := slices.Clone(c.Value)
			want, err := strconv.ParseInt(c.Result, 10, 64)
			if err != nil || c.MethodException != nil || c.ResultCLRType != "System.Int64" {
				t.Fatal("original method result evidence invalid", c.ID, err)
			}
			if got := CLRVisitLevelRegularZhCN(c.Value, c.Key); got != want {
				t.Fatalf("raw helper differs: key=%d input=%v got=%d want=%d", c.Key, c.Value, got, want)
			}
			if !slices.Equal(c.Value, before) {
				t.Fatal("raw helper altered its input")
			}
			if c.BoundaryStage != "parse" && c.BoundaryStage != "return" {
				return
			}
			parsed, parseErr := parseCLRVisitRegularInt64ZhCN(c.Selected)
			if c.BoundaryException == nil {
				if parseErr != nil || parsed != want {
					t.Fatal("raw Int64 parser differs from real CLR boundary", parsed, want, parseErr)
				}
				return
			}
			wantErr := ErrCLRFormat
			if *c.BoundaryException == "System.OverflowException" {
				wantErr = ErrCLROverflow
			} else if *c.BoundaryException != "System.FormatException" {
				t.Fatal("unproved CLR Parse exception", *c.BoundaryException)
			}
			if parsed != 0 || !errors.Is(parseErr, wantErr) {
				t.Fatal("raw Int64 syntax/range/catch differs", parsed, parseErr, wantErr)
			}
		})
	}
	if len(groups) != 6 {
		t.Fatal("raw regular evidence groups changed", groups)
	}
}

func TestCLRVisitRegularPreservesPriorEvidence(t *testing.T) {
	raw, err := os.ReadFile("../repository/testdata/csharp_visit_storage.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Levels []struct {
			Value  *string
			Key    int32
			Result int64
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Levels) != 40 {
		t.Fatal("prior regular evidence invalid", err)
	}
	for _, c := range fixture.Levels {
		var value Text
		if c.Value != nil {
			value = TextFromString(*c.Value)
		}
		if got := CLRVisitLevelRegularZhCN(value, c.Key); got != c.Result {
			t.Fatal("new raw API differs from prior original fixture", value, c.Key, got, c.Result)
		}
		if c.Value != nil && LevelRegular(*c.Value, int(c.Key)) != c.Result {
			t.Fatal("old business API evidence unexpectedly differs")
		}
	}
}
