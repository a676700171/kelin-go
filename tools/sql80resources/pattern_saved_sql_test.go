package sql80resources

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Opt-in qualification of the NEW embedded resource/caller, not a replay of
// the old tool binder. Oracle bytes are not part of the execution bundle.
func TestPatternEmbeddedSavedSQL(t *testing.T) {
	out := os.Getenv("KELIN_PATTERN_BUNDLE_REPORT")
	if out == "" {
		t.Skip("explicit embedded pattern qualification output required")
	}
	if !filepath.IsAbs(out) {
		t.Fatal("absolute report directory required")
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "legacy", "testdata", "sql_semantics_vectors.json"))
	if err != nil || !strings.EqualFold(hash(raw), "C0FAE4DEEF97C42B312B6EBA9D10EBA263A3AAA8250F28DC4C0053590C08D548") {
		t.Fatal("original SQL observation pin differs", err)
	}
	var native struct {
		Engine        string `json:"engine_version"`
		Collation     string `json:"collation"`
		Compatibility int    `json:"compatibility_level"`
		Pairs         []struct {
			ID       string   `json:"id"`
			Subject  []uint16 `json:"left_utf16"`
			Pattern  []uint16 `json:"right_utf16"`
			Expected *int     `json:"expected_like"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &native); err != nil || native.Engine != "10.50.4000.0" || native.Collation != "Chinese_PRC_CI_AS" || native.Compatibility != 80 || len(native.Pairs) != 54 {
		t.Fatal("original observation profile/membership differs", err)
	}
	b, err := OriginalPatternBundle()
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, row := range native.Pairs {
		if row.ID == "" || seen[row.ID] || strings.ContainsAny(row.ID, `/\.`) {
			t.Fatal("invalid duplicate case ID")
		}
		seen[row.ID] = true
		t.Run(row.ID, func(t *testing.T) {
			if row.Expected == nil || (*row.Expected != 0 && *row.Expected != 1) {
				t.Fatal("non-NULL Boolean observation required")
			}
			value, stats, err := b.invokePattern(SQLText{Units: row.Subject}, SQLText{Units: row.Pattern})
			validation := ""
			if err != nil {
				validation = err.Error()
			} else if value != SQLTruth(*row.Expected) {
				validation = "embedded result differs from saved native SQL"
			}
			report := map[string]any{"id": row.ID, "subject": row.Subject, "pattern": row.Pattern, "expected": *row.Expected,
				"result": value, "confluence": stats, "validation_error": validation, "passed": validation == "", "bundle_sha256": PatternBundleSHA256}
			encoded, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(out, "case-"+row.ID+".json")
			file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, writeErr := file.Write(encoded)
			closeErr := file.Close()
			if writeErr != nil || closeErr != nil {
				t.Fatalf("report write %v / %v", writeErr, closeErr)
			}
			info, err := os.Stat(name)
			if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(encoded)) {
				t.Fatal("report not persisted as a regular file", err)
			}
			if validation != "" {
				t.Fatal(validation)
			}
			t.Logf("embedded native observation matched; stats=%+v", stats)
		})
	}
}
