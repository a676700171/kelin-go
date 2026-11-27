package repository

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPAdShowOriginalSQLTypeComparisonDomain(t *testing.T) {
	raw, err := os.ReadFile("testdata/sql_wap_ad_show_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Identity string `json:"identity"`
		Before   string `json:"source_before_sha256"`
		After    string `json:"source_after_sha256"`
		Cases    []struct {
			Name      string      `json:"name"`
			Value     legacy.Text `json:"value"`
			Match     bool        `json:"expected_match"`
			Supported bool        `json:"comparison_supported"`
			Null      bool        `json:"diagnostic"`
		} `json:"comparisons"`
		Commands []struct {
			Source   string `json:"command"`
			Expected struct {
				Columns []struct{ Name, Type string } `json:"columns"`
				Rows    []json.RawMessage             `json:"rows"`
			} `json:"expected"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || fixture.Before != fixture.After || len(fixture.Cases) != 213 || len(fixture.Commands) != 6 {
		t.Fatal("native advertisement evidence identity/accounting", err)
	}
	matched, pending, matches, diagnostic := 0, 0, 0, 0
	for _, tc := range fixture.Cases {
		if tc.Null {
			if tc.Value != nil || tc.Match || tc.Supported {
				t.Fatal("SQL NULL diagnostic is not source NOT NULL storage", tc.Name)
			}
			diagnostic++
			continue
		}
		key, err := adShowTypeKey(tc.Value.String())
		if !tc.Supported {
			if !errors.Is(err, ErrWAPAdShowStoragePending) {
				t.Fatal("unverified type key must not claim no match", tc.Name, err)
			}
			pending++
			continue
		}
		if err != nil || (key == "bbs") != tc.Match {
			t.Fatal("original NVARCHAR(20) comparison", tc.Name, key, tc.Match, err)
		}
		matched++
		if tc.Match {
			matches++
		}
	}
	if matched != 204 || pending != 8 || diagnostic != 1 || matches != 192 {
		t.Fatal("native advertisement supported/unsupported accounting", matched, pending, diagnostic, matches)
	}
	for _, command := range fixture.Commands {
		if len(command.Expected.Rows) != 0 || len(command.Expected.Columns) != 8 {
			t.Fatal("actual source scope is currently empty, not a nonempty MySQL replay")
		}
		if _, _, err := planWAPAdShowQuery(legacy.TextFromString(command.Source)); err != nil {
			t.Fatal("original source command shape", err)
		}
	}
}
