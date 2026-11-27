package httpapp

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"testing"
)

// Only the failed table branch is repaired. Five prior top-level PASS nodes
// and their native fixtures are not invoked again by these new tests.
func TestLinkDesktopCLR2NumberDoubleRepairNewExactTablesAndSourceDelta(t *testing.T) {
	const oldSHA = "A1A10717BB0AA917E60EC709A895D9ED30214E047744108F5378FCA9EBC2198A"
	old, err := os.ReadFile(`D:\kelin-go\docs\staging\link-desktop\link_desktop_clr2_number_double-first-source-a1a10717.go.draft`)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(old)) != oldSHA {
		t.Fatalf("first executed source snapshot differs: %v", err)
	}
	current, err := os.ReadFile(`D:\kelin-go\internal\httpapp\link_desktop_clr2_number_double.go`)
	if err != nil {
		t.Fatal(err)
	}
	before, after := []byte("0xdbe6fecedbedd5c2"), []byte("0xdbe6fecebdedd5c2")
	if bytes.Count(old, before) != 1 || bytes.Count(current, after) != 1 ||
		!bytes.Equal(bytes.Replace(current, after, before, 1), old) {
		t.Fatal("repair changed more than the single proven table literal")
	}
	tables := clr2NumberDoubleNewTablesLoad(t)
	for i, value := range linkDesktopCLR2NumberLowPower {
		if value != tables.Low[i] {
			t.Fatalf("low power index %d: %016X want %016X", i, value, tables.Low[i])
		}
	}
	for i, value := range linkDesktopCLR2NumberHighPower {
		if value != tables.High[i] {
			t.Fatalf("high power index %d differs", i)
		}
	}
	for i, value := range linkDesktopCLR2NumberLowExponent {
		if int32(value) != tables.LowExponent[i] {
			t.Fatalf("low exponent index %d differs", i)
		}
	}
	for i, value := range linkDesktopCLR2NumberHighExponent {
		if int32(value) != tables.HighExponent[i] {
			t.Fatalf("high exponent index %d differs", i)
		}
	}
}

func TestLinkDesktopCLR2NumberDoubleRepairNewScaleMatrix(t *testing.T) {
	// Saved integer CFG + actual data, not newly captured native observations.
	tables := clr2NumberDoubleNewTablesLoad(t)
	regression := clr2NumberDoubleNewRaw(t, "1", -9, 0, 1)
	value, ok, err := linkDesktopCLR2NumberDoubleValue(regression)
	if err != nil || !ok || math.Float64bits(value) != 0x3DDB7CDFD9D7BDBB {
		t.Fatalf("failed 10^-10 branch: %016X/%v/%v", math.Float64bits(value), ok, err)
	}
	for absolute := int32(0); absolute <= 352; absolute++ {
		for _, direction := range []int32{-1, 1} {
			exponent := absolute * direction
			for _, number := range []struct {
				digits   string
				mantissa uint64
			}{
				{"17", 17},
				{"123456789", 123456789},
				{"999999999999999999", 999999999999999999},
			} {
				for _, negative := range []bool{false, true} {
					sign := int32(0)
					if negative {
						sign = -7
					}
					raw := clr2NumberDoubleNewRaw(t, number.digits, int32(len(number.digits))+exponent, sign, -123)
					want := clr2NumberDoubleNewSpecBits(number.mantissa, exponent, negative, tables)
					got, err := linkDesktopCLR2NumberDoubleBits(raw)
					if err != nil || got != want {
						t.Fatalf("new M=%d e=%d sign=%v: %016X/%v want %016X", number.mantissa, exponent, negative, got, err, want)
					}
					const sentinel = uint64(0x3FE1020304050607)
					output := math.Float64frombits(sentinel)
					ok, err := linkDesktopCLR2NumberBufferToDouble(raw, &output)
					accepted := (want>>52)&0x7ff != 0x7ff
					if err != nil || ok != accepted {
						t.Fatalf("new wrapper status: %v/%v want %v", ok, err, accepted)
					}
					if !accepted {
						want = sentinel
					} else if want&0x7fffffffffffffff == 0 {
						want = 0
					}
					if math.Float64bits(output) != want {
						t.Fatal("new scale-matrix wrapper output/zero canonicalization differs")
					}
				}
			}
		}
	}
}
