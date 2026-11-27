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

func TestCLRInt64AndIsNumericRawAgainstOriginal(t *testing.T) {
	raw, err := os.ReadFile("testdata/clr_int64.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != "8de71792d32846361ae0bb90ee74ad8eeb6e1a9db2d7bcb45686df529c263468" {
		t.Fatal("frozen original raw Int64/IsNumeric evidence changed")
	}
	var fixture struct {
		ClassHash   string `json:"class_sha256"`
		RegularHash string `json:"regular_sha256"`
		Culture     string
		Audit       struct {
			Count    int `json:"instruction_count"`
			Handlers []struct {
				Catch string `json:"catch_type"`
			}
		}
		Cases []struct {
			ID        string
			Value     Text `json:"value_utf16"`
			Result    *string
			Exception *string
			Numeric   bool
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.RegularHash != "6B9114CE49F35EE7D968190D310CC89EC252D89B32F0EA169D8970E95037A42F" || fixture.Culture != "zh-CN" || fixture.Audit.Count != 64 || len(fixture.Audit.Handlers) != 1 || fixture.Audit.Handlers[0].Catch != "System.Object" || len(fixture.Cases) != 144 {
		t.Fatal("original raw numeric audit/profile/count changed")
	}
	for _, c := range fixture.Cases {
		t.Run(c.ID, func(t *testing.T) {
			before := slices.Clone(c.Value)
			got, err := ParseCLRInt64ZhCN(c.Value)
			if c.Exception == nil {
				if c.Result == nil {
					t.Fatal("missing original result")
				}
				want, parseErr := strconv.ParseInt(*c.Result, 10, 64)
				if parseErr != nil || err != nil || got != want {
					t.Fatal("raw Int64 result differs", got, err, want, parseErr)
				}
			} else {
				var want error
				switch *c.Exception {
				case "System.ArgumentNullException":
					want = ErrCLRInt64ArgumentNull
				case "System.FormatException":
					want = ErrCLRFormat
				case "System.OverflowException":
					want = ErrCLROverflow
				default:
					t.Fatal("unproved original exception", *c.Exception)
				}
				if got != 0 || !errors.Is(err, want) || c.Result != nil {
					t.Fatal("raw Int64 exception differs", got, err, want)
				}
			}
			if numeric, err := CLRIsNumericZhCN(c.Value); err != nil || numeric != c.Numeric {
				t.Fatal("original IsNumeric catch/fast path differs", numeric, err, c.Numeric)
			}
			if !slices.Equal(before, c.Value) || (before == nil) != (c.Value == nil) {
				t.Fatal("raw numeric operation changed input")
			}
		})
	}
}
