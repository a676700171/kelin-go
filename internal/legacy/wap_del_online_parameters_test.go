package legacy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
)

type delOnlineSQLNumberEvidence struct {
	Number *int64
	Error  *int
}

type delOnlineSQLParameterEvidence struct {
	Input struct {
		Site, Interval Text
	}
	Site        Text                        `json:"converted_site"`
	Interval    Text                        `json:"converted_interval"`
	IntervalHex *string                     `json:"interval_hex"`
	Filtered    bool                        `json:"filtered"`
	SiteBigInt  *delOnlineSQLNumberEvidence `json:"site_bigint"`
	IntervalInt delOnlineSQLNumberEvidence  `json:"interval_int"`
}

func readDelOnlineEvidence(t *testing.T, path, hash string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
		t.Fatal("original DelOnline evidence missing or changed", path, err)
	}
	return raw
}

func compareDelOnlineParameters(t *testing.T, c delOnlineSQLParameterEvidence) {
	t.Helper()
	actual, err := PrepareWAPDelOnlineParameters(c.Input.Site, c.Input.Interval, nil)
	if actual == nil {
		t.Fatal("missing parameter plan", err)
	}
	if len(c.Input.Interval) == 1 && c.Input.Interval[0] == '0' {
		if err != nil || !reflect.DeepEqual(actual, &WAPDelOnlineParameters{Skip: true}) {
			t.Fatal("exact CLR zero reached SQL coercion", actual, err)
		}
		return
	}
	if actual.Skip || !reflect.DeepEqual(actual.Site, c.Site) || !reflect.DeepEqual(actual.Interval, c.Interval) || actual.Filtered != c.Filtered {
		t.Fatalf("transport, assignment, or zero branch differs: actual=%#v original=%#v error=%v", actual, c, err)
	}
	var wire []byte
	if c.IntervalHex != nil {
		wire, _ = hex.DecodeString(*c.IntervalHex)
	}
	if !bytes.Equal(actual.IntervalBytes, wire) || (actual.IntervalBytes == nil) != (wire == nil) {
		t.Fatalf("varchar(6) DBCS bytes/null differ: actual=%X original=%v", actual.IntervalBytes, c.IntervalHex)
	}
	var expectedNumber *int
	expectedParameter := "@delTime"
	if c.IntervalInt.Error != nil {
		expectedNumber = c.IntervalInt.Error
	} else if c.Filtered && c.SiteBigInt.Error != nil {
		expectedNumber, expectedParameter = c.SiteBigInt.Error, "@SiteID"
	}
	if expectedNumber != nil {
		var conversion *WAPDelOnlineParameterError
		if !errors.As(err, &conversion) || conversion.Number != *expectedNumber || conversion.Parameter != expectedParameter {
			t.Fatal("original SQL error number/order differs", expectedNumber, expectedParameter, err)
		}
	} else if err != nil {
		t.Fatal("unexpected conversion/pending error", err)
	}
	if c.IntervalInt.Error != nil {
		if actual.IntervalMinutes != nil || actual.SiteID != nil {
			t.Fatal("conversion continued after original interval error", actual)
		}
		return
	}
	if (actual.IntervalMinutes == nil) != (c.IntervalInt.Number == nil) ||
		(actual.IntervalMinutes != nil && int64(*actual.IntervalMinutes) != *c.IntervalInt.Number) {
		t.Fatal("original SQL int/null conversion differs", actual.IntervalMinutes, c.IntervalInt.Number)
	}
	var siteID *int64
	if c.SiteBigInt != nil {
		siteID = c.SiteBigInt.Number
	}
	if !reflect.DeepEqual(actual.SiteID, siteID) {
		t.Fatal("original SQL bigint/null conversion differs", actual.SiteID, siteID)
	}
}

func TestWAPDelOnlineParametersAgainstOriginalSQL(t *testing.T) {
	var primitive struct {
		ReadOnly  bool `json:"read_only"`
		Synthetic bool `json:"synthetic_select_only"`
		Data      struct {
			Cases []delOnlineSQLParameterEvidence `json:"parameter_cases"`
		}
	}
	if err := json.Unmarshal(readDelOnlineEvidence(t, "../auth/testdata/sql_wap_del_online_primitives.json", "37BF63DE3BD159B79BEA4E04443350E5BA14A082481AD4DA66D19D2F0961E293"), &primitive); err != nil || !primitive.ReadOnly || !primitive.Synthetic || len(primitive.Data.Cases) != 280 {
		t.Fatal("incomplete original primitive parameter evidence", err)
	}
	var expanded struct {
		ReadOnly  bool                            `json:"read_only"`
		Synthetic bool                            `json:"synthetic_select_only"`
		Cases     []delOnlineSQLParameterEvidence `json:"cases"`
	}
	if err := json.Unmarshal(readDelOnlineEvidence(t, "testdata/sql_wap_del_online_parameters.json", "CC531F1D8A3ADDEB1671890BF16F3316BDF428D60189A266701B0538DB4E4D59"), &expanded); err != nil || !expanded.ReadOnly || !expanded.Synthetic || len(expanded.Cases) != 2784 {
		t.Fatal("incomplete expanded original parameter evidence", err)
	}
	for n, c := range append(primitive.Data.Cases, expanded.Cases...) {
		t.Run(fmt.Sprint(n), func(t *testing.T) { compareDelOnlineParameters(t, c) })
	}
}

type delOnlineSQLZeroEvidence struct {
	ReadOnly  bool `json:"read_only"`
	Synthetic bool `json:"synthetic_select_only"`
	Cases     []struct {
		Admitted bool
		Data     delOnlineSQLParameterEvidence
	}
}

func readDelOnlineZeroEvidence(t *testing.T) delOnlineSQLZeroEvidence {
	t.Helper()
	var fixture delOnlineSQLZeroEvidence
	if err := json.Unmarshal(readDelOnlineEvidence(t, "testdata/sql_wap_del_online_zero.json", "0DB3431FC9055A4E910991C896DFF1E280C7CD553F31B2AF41C712B68850D2E5"), &fixture); err != nil || !fixture.ReadOnly || !fixture.Synthetic || len(fixture.Cases) != 1339 {
		t.Fatal("incomplete narrow zero evidence", err)
	}
	return fixture
}

// This describes the intentionally supported comparison-input alphabet,
// independently of the oracle's raw-input sample grouping and SQL equality.
func delOnlineCapturedZeroDomain(value Text) bool {
	for _, unit := range value {
		if (unit >= 0x20 && unit <= 0x7e) || (unit >= 0xff10 && unit <= 0xff19) ||
			slices.Contains(Text{0, '\t', '\r', '\n', 0x3000, 0x7ad9, 0x4e2d}, unit) {
			continue
		}
		return false
	}
	return true
}

func TestWAPDelOnlineNarrowZeroAgainstOriginalSQL(t *testing.T) {
	fixture := readDelOnlineZeroEvidence(t)
	rawAdmitted, convertedAdmitted := 0, 0
	for n, c := range fixture.Cases {
		if c.Admitted {
			rawAdmitted++
		}
		if delOnlineCapturedZeroDomain(c.Data.Site) {
			convertedAdmitted++
		}
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			equal, err := WAPDelOnlineSQLZeroEqual(c.Data.Site)
			// Comparison follows transport. Raw U+0080 is in the oracle's
			// non-admitted sample category, but its CP936 fallback '?' is known.
			if !delOnlineCapturedZeroDomain(c.Data.Site) {
				if !errors.Is(err, ErrWAPDelOnlineParameterPending) {
					t.Fatal("unknown comparator unit silently accepted", c.Data.Site, equal, err)
				}
				return
			}
			if err != nil || equal == c.Data.Filtered {
				t.Fatal("original SQL narrow zero comparison differs", c.Data.Site, equal, c.Data.Filtered, err)
			}
		})
	}
	if rawAdmitted != 1248 || convertedAdmitted != 1249 {
		t.Fatal("raw/transported domain coverage differs", rawAdmitted, convertedAdmitted)
	}
	if equal, err := WAPDelOnlineSQLZeroEqual(nil); equal || err != nil {
		t.Fatal("NULL IF comparison must take ELSE", equal, err)
	}
}

func TestWAPDelOnlineU0080TransportReachesOriginalSQLBigIntError(t *testing.T) {
	fixture := readDelOnlineZeroEvidence(t)
	matched := 0
	for _, c := range fixture.Cases {
		if !reflect.DeepEqual(c.Data.Input.Site, Text{0x80}) {
			continue
		}
		matched++
		if c.Admitted || !reflect.DeepEqual(c.Data.Site, Text{'?'}) || !c.Data.Filtered ||
			c.Data.SiteBigInt == nil || c.Data.SiteBigInt.Error == nil || *c.Data.SiteBigInt.Error != 8114 ||
			c.Data.IntervalInt.Error != nil || c.Data.IntervalInt.Number == nil || *c.Data.IntervalInt.Number != 1 {
			t.Fatal("original U+0080 transport/IF/bigint evidence differs", c)
		}
		compareDelOnlineParameters(t, c.Data)
		actual, err := PrepareWAPDelOnlineParameters(c.Data.Input.Site, c.Data.Input.Interval, nil)
		var conversion *WAPDelOnlineParameterError
		if errors.Is(err, ErrWAPDelOnlineParameterPending) || !errors.As(err, &conversion) ||
			conversion.Number != 8114 || conversion.Parameter != "@SiteID" || !actual.Filtered ||
			!reflect.DeepEqual(actual.Site, Text{'?'}) || actual.IntervalMinutes == nil || *actual.IntervalMinutes != 1 {
			t.Fatal("U+0080 must reach transported '?' then SQL 8114, not pending", actual, err)
		}
	}
	if matched != 1 {
		t.Fatal("missing or duplicated original U+0080 capture", matched)
	}
}

func TestWAPDelOnlineEagerErrorsAgainstTemporaryOriginalProcedure(t *testing.T) {
	var fixture struct {
		SourceReadOnly bool   `json:"source_read_only"`
		TemporaryOnly  bool   `json:"tempdb_objects_only"`
		DefinitionSHA  string `json:"definition_sha256"`
		Cases          []struct {
			Input struct {
				Dataset        int
				Site, Interval Text
			}
			Error *int
		}
	}
	if err := json.Unmarshal(readDelOnlineEvidence(t, "testdata/sql_wap_del_online_delete_timing.json", "36D602E610E6F0117578BDDD8E9F3B0279445393ED41A7B1F6B2151AC473F1C5"), &fixture); err != nil || !fixture.SourceReadOnly || !fixture.TemporaryOnly || fixture.DefinitionSHA != "C8A03D29188626994434A5E33C2D1855BC04C6B4CB488FEB692F206AE83E5767" || len(fixture.Cases) != 891 {
		t.Fatal("incomplete temporary original DELETE evidence", err)
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			actual, err := PrepareWAPDelOnlineParameters(c.Input.Site, c.Input.Interval, nil)
			if len(c.Input.Interval) == 1 && c.Input.Interval[0] == '0' {
				if err != nil || !actual.Skip {
					t.Fatal("DAL early return reached original procedure", err)
				}
				return
			}
			if c.Error == nil {
				if err != nil {
					t.Fatal("unexpected eager conversion error", c.Input.Dataset, err)
				}
				return
			}
			var conversion *WAPDelOnlineParameterError
			if !errors.As(err, &conversion) || conversion.Number != *c.Error {
				t.Fatal("empty/nonmatching/NULL/old/future dataset error differs", c.Input.Dataset, c.Error, err)
			}
		})
	}
}

func TestWAPDelOnlineParameterPendingAndEarlyReturn(t *testing.T) {
	callback := func(Text) (bool, error) { t.Fatal("exact zero evaluated its site"); return false, nil }
	if actual, err := PrepareWAPDelOnlineParameters(Text{1}, TextFromString("0"), callback); err != nil || !actual.Skip {
		t.Fatal("exact zero did not return before transport/comparison", actual, err)
	}
	for _, interval := range []Text{nil, TextFromString("1"), TextFromString("invalid")} {
		actual, err := PrepareWAPDelOnlineParameters(Text{1}, interval, nil)
		if !errors.Is(err, ErrWAPDelOnlineParameterPending) || actual.IntervalMinutes != nil || actual.SiteID != nil {
			t.Fatal("unknown IF domain fell through to SQL conversion", actual, err)
		}
	}
}
