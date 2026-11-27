package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSigninSubmitNativeDoubleIncrement(t *testing.T) {
	file := os.Getenv("KELIN_SIGNIN_SUBMIT_NATIVE_ORACLE")
	if file == "" {
		t.Skip("explicit saved native CLR2 submit arithmetic oracle required")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Complete bool `json:"complete"`
		Count    int  `json:"case_count"`
		Cases    []struct {
			ID, Kind        string
			Input           *string
			Ratio           string
			Count           int
			Bits, Exception string
			Initial         string `json:"initial_bits"`
			RatioBits       string `json:"ratio_bits"`
			Final           string `json:"final_bits"`
			Result          string
			Steps           []string
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &oracle); err != nil || !oracle.Complete || oracle.Count != 44 || len(oracle.Cases) != 44 {
		t.Fatal("saved native oracle differs", err)
	}
	bits := func(value float64) string { return fmt.Sprintf("%016X", math.Float64bits(value)) }
	t.Run("original-four-unit-ratio-column", func(t *testing.T) {
		observed := 0
		for _, c := range oracle.Cases {
			if c.Kind != "text" {
				continue
			}
			var input legacy.Text
			if c.Input != nil {
				input = legacy.TextFromString(*c.Input)
			}
			if len(input) > 4 {
				continue
			}
			observed++
			value, err := WAPSigninRatioDoubleCLR2ZhCN(input)
			if c.Exception != "" {
				if c.Exception != "System.FormatException" || !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatal(c.ID, c.Exception, err)
				}
			} else if err != nil || bits(value) != c.Bits {
				t.Fatal(c.ID, "actual", bits(value), "native", c.Bits, err)
			}
		}
		if observed != 29 {
			t.Fatal("bounded ratio case membership", observed)
		}
	})
	t.Run("long-mul-final-conv-i8-native-bits", func(t *testing.T) {
		observed := 0
		for _, c := range oracle.Cases {
			if c.Kind != "arithmetic" {
				continue
			}
			observed++
			n, err := strconv.ParseInt(*c.Input, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			value, err := WAPSigninLongDoubleCLR2X64(n)
			if err != nil || bits(value) != c.Initial {
				t.Fatal(c.ID, "long double", bits(value), c.Initial, err)
			}
			ratio, err := WAPSigninRatioDoubleCLR2ZhCN(legacy.TextFromString(c.Ratio))
			if err != nil || bits(ratio) != c.RatioBits {
				t.Fatal(c.ID, "ratio", bits(ratio), c.RatioBits, err)
			}
			for i, expected := range c.Steps {
				value, err = WAPSigninDoubleMultiplyCLR2X64(value, ratio)
				if err != nil || bits(value) != expected {
					t.Fatal(c.ID, "mul", i, bits(value), expected, err)
				}
			}
			result, err := WAPSigninDoubleToLongCLR2X64(value)
			if err != nil || bits(value) != c.Final || strconv.FormatInt(result, 10) != c.Result {
				t.Fatal(c.ID, result, c.Result, err)
			}
		}
		if observed != 10 {
			t.Fatal("native arithmetic membership", observed)
		}
	})
}
