package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Exact nonsecret KL_Allow_IP value from reference/legacy/Web.config:107.
const allowIPOriginalRanges20261107 = "192.0.2.13-192.0.2.14|192.0.2.15-192.0.2.16|192.0.2.17-192.0.2.18|192.0.2.19-192.0.2.20|192.0.2.21-192.0.2.22|192.0.2.23-192.0.2.24|192.0.2.25-192.0.2.26|192.0.2.27-192.0.2.28|192.0.2.29-192.0.2.30"

type allowIPBoundLeaf20261107 struct {
	name string
	call func(legacy.Text) (bool, error)
}

func allowIPBoundLeaves20261107(t *testing.T, value *string) []allowIPBoundLeaf20261107 {
	t.Helper()
	values := map[string]*string{}
	if value != nil {
		values["KL_Allow_IP"] = value
	}
	settings, err := legacy.NewAppSettings(values)
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPSettings: settings, WAPCache: &auth.WAPCacheRuntime{}}
	_, mobile := f.wapMobileAccess()
	frame := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	charge := f.bindBookViewCharge(context.Background(), frame, nil, nil,
		auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{}, auth.WAPBookViewChargeSteps{})
	if mobile == nil || charge.AllowIP == nil {
		t.Fatal("actual AllowIP binding absent")
	}
	return []allowIPBoundLeaf20261107{{"mobile", mobile}, {"book-view", charge.AllowIP}}
}

func TestWAPAllowIPOriginalNineRangesAppSettingsBinding20261107(t *testing.T) {
	ranges := strings.Split(allowIPOriginalRanges20261107, "|")
	inside := []string{"192.0.2.31", "192.0.2.32", "192.0.2.33", "192.0.2.34", "192.0.2.35", "192.0.2.36", "192.0.2.37", "192.0.2.38", "192.0.2.39"}
	below := []string{"192.0.2.40", "192.0.2.41", "192.0.2.42", "192.0.2.43", "192.0.2.44", "192.0.2.45", "192.0.2.46", "192.0.2.47", "192.0.2.48"}
	above := []string{"192.0.2.49", "192.0.2.50", "192.0.2.51", "192.0.2.52", "192.0.2.53", "192.0.2.54", "192.0.2.55", "192.0.2.56", "192.0.2.57"}
	if len(ranges) != 9 {
		t.Fatal("original nine-range setting changed")
	}
	value := allowIPOriginalRanges20261107
	for _, leaf := range allowIPBoundLeaves20261107(t, &value) {
		for i, span := range ranges {
			endpoints := strings.Split(span, "-")
			if len(endpoints) != 2 {
				t.Fatal("original endpoint shape changed", span)
			}
			cases := []struct {
				name, ip string
				want     bool
			}{{"lower", endpoints[0], true}, {"inside", inside[i], true}, {"upper", endpoints[1], true}, {"below", below[i], false}, {"above", above[i], false}}
			for _, c := range cases {
				t.Run(fmt.Sprintf("%s/range-%d/%s", leaf.name, i+1, c.name), func(t *testing.T) {
					allowed, err := leaf.call(legacy.TextFromString(c.ip))
					if err != nil || allowed != c.want {
						t.Fatalf("original range %q IP %q: allowed=%v want=%v err=%v", span, c.ip, allowed, c.want, err)
					}
				})
			}
		}
		// Original right-padding is not ordinary IPv4 ordering: 64 becomes 640.
		if allowed, err := leaf.call(legacy.TextFromString("192.0.2.58")); err != nil || allowed {
			t.Fatal("AllowIP was broadened into ordinary IPv4 range membership", leaf.name, allowed, err)
		}
	}
}

func TestWAPAllowIPMissingAndEmptyAppSettingsDenyNonNull20261107(t *testing.T) {
	empty := ""
	for _, setting := range []struct {
		name  string
		value *string
	}{{"absent", nil}, {"empty", &empty}} {
		for _, leaf := range allowIPBoundLeaves20261107(t, setting.value) {
			for _, ip := range []string{"192.0.2.31", "192.0.2.32", "192.0.2.33", "192.0.2.34", "192.0.2.35", "192.0.2.36", "192.0.2.37", "192.0.2.38", "192.0.2.39", ""} {
				if allowed, err := leaf.call(legacy.TextFromString(ip)); err != nil || allowed {
					t.Fatal("missing/empty ranges granted a non-null IP", setting.name, leaf.name, ip, allowed, err)
				}
			}
			if allowed, err := leaf.call(nil); err != nil || !allowed {
				t.Fatal("original nil-IP fast path changed", setting.name, leaf.name, allowed, err)
			}
		}
	}
}

func TestWAPAllowIPUsesExistingOriginalCLRNumberVectors20261107(t *testing.T) {
	raw, err := os.ReadFile("../auth/testdata/csharp_site_check.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "751D13927A966E0BF06C55843808A9B76298C58B1837D5DC5DF25664CD06EF60" {
		t.Fatal("existing original CLR site-check vectors absent/changed", err)
	}
	var fixture struct {
		Cases []struct {
			Method string
			Value  *string
			Result struct {
				Number *int64
				Error  *string
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	wanted := map[string]bool{"192.0.2.1": true, "10.0.0.1": true, "10.0.0.10": true}
	seen := map[string]int{}
	for _, c := range fixture.Cases {
		if c.Method != "number" || c.Value == nil {
			continue
		}
		// Saved CLR strings are hexadecimal UTF-16 units, not JSON arrays.
		if len(*c.Value)%4 != 0 {
			t.Fatal("invalid original UTF-16 transport length")
		}
		value := make(legacy.Text, len(*c.Value)/4)
		for i := range value {
			unit, err := strconv.ParseUint((*c.Value)[i*4:i*4+4], 16, 16)
			if err != nil {
				t.Fatal("invalid original UTF-16 transport", err)
			}
			value[i] = uint16(unit)
		}
		if !wanted[value.String()] {
			continue
		}
		seen[value.String()]++
		if c.Result.Number == nil || c.Result.Error != nil {
			t.Fatal("selected original CLR numeric vector changed")
		}
		mobile, err := legacy.WAPIPToNumber(value)
		if err != nil || mobile != *c.Result.Number {
			t.Fatal("mobile IP transform diverged from original CLR", value.String(), mobile, err)
		}
		bbs, err := auth.WAPBBSIPToNum(value, auth.WAPBBSAccessSteps{})
		if err != nil || bbs != *c.Result.Number {
			t.Fatal("BBS IP transform diverged from original CLR", value.String(), bbs, err)
		}
	}
	for value := range wanted {
		if seen[value] != 1 {
			t.Fatal("selected original CLR vector not unique", value, seen[value])
		}
	}
}
