package sql80resources

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Consume independent saved SQL observations only through fresh scalar calls.
// Previously closed interface cases are excluded, not re-executed here.
func TestNewOriginalBundleRemainingSequenceObservations(t *testing.T) {
	bundlePath := os.Getenv("KELIN_SQL80_EXTENSION_BUNDLE")
	fixturePath := os.Getenv("KELIN_SQL80_EXTENSION_NATIVE")
	if bundlePath == "" && fixturePath == "" {
		t.Skip("explicit original bundle and remaining saved native observations not supplied")
	}
	if !filepath.IsAbs(bundlePath) || !filepath.IsAbs(fixturePath) {
		t.Fatal("explicit absolute bundle and observation paths required")
	}
	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := LoadBundle(raw, originalBundleSHA)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(fixturePath)
	if err != nil || !strings.EqualFold(hash(raw), "048E478D18903D560F9A508EC14A006809BFD72BBBA5E8F25BFB3C3157AB6664") {
		t.Fatalf("independent saved native fixture changed: %v", err)
	}
	var fixture struct {
		Version     int    `json:"version"`
		Identity    string `json:"identity"`
		Count       int    `json:"case_count"`
		RawStored   bool   `json:"raw_stored_utf16_verified"`
		RawLiteral  bool   `json:"raw_non_n_ascii_literal_verified"`
		Removed     bool   `json:"temporary_fixture_removed"`
		Independent bool   `json:"independent_physical_fixture_absent"`
		Cases       []struct {
			Input struct {
				ID   uint64 `json:"id"`
				Name string `json:"name"`
			} `json:"input"`
			Stored  []uint16 `json:"stored_utf16"`
			Literal []uint16 `json:"literal_utf16"`
			SQL     *uint64  `json:"sql_equal"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Version != 1 ||
		fixture.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" ||
		fixture.Count != 144 || len(fixture.Cases) != 144 || !fixture.RawStored ||
		!fixture.RawLiteral || !fixture.Removed || !fixture.Independent {
		t.Fatal("saved native identity/storage/cleanup ledger differs", err)
	}
	closed := map[uint64]bool{1: true, 2: true, 3: true, 14: true, 15: true, 16: true, 55: true, 56: true, 138: true, 139: true}
	seen := make(map[uint64]bool)
	checked, passed := 0, 0
	for _, row := range fixture.Cases {
		id := row.Input.ID
		if id >= 144 || seen[id] || row.Input.Name == "" || len(row.Stored) > 50 {
			t.Fatal("saved native case identity/domain differs", id)
		}
		seen[id] = true
		if closed[id] {
			continue
		}
		if row.SQL != nil && *row.SQL > 1 {
			t.Fatal("saved SQL truth is outside NULL/0/1", id)
		}
		checked++
		if t.Run(fmt.Sprintf("saved-%d-%s", id, row.Input.Name), func(t *testing.T) {
			stored, literal := slices.Clone(row.Stored), slices.Clone(row.Literal)
			want := SQLUnknown
			if row.SQL != nil {
				want = SQLTruth(*row.SQL)
			}
			truth, err := bundle.Equal(SQLText{Null: row.Stored == nil, Units: stored}, SQLText{Null: row.Literal == nil, Units: literal})
			if err != nil || truth != want {
				t.Fatalf("new remaining bundle call id=%d truth=%d expected=%d: %v", id, truth, want, err)
			}
			if !slices.Equal(stored, row.Stored) || !slices.Equal(literal, row.Literal) {
				t.Fatal("comparison changed caller input units")
			}
		}) {
			passed++
		}
	}
	if len(seen) != 144 || checked != 134 {
		t.Fatal("remaining saved case accounting differs", len(seen), checked)
	}
	t.Logf("remaining saved SQL observations checked=%d passed=%d failed=%d; closed interface cases excluded=%d; no native SQL/Python/old CPU replay", checked, passed, checked-passed, len(closed))
}
