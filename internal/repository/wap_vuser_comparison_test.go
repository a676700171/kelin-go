package repository

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type vuserEqualityOriginalFixture struct {
	Class    string      `json:"class_sha256"`
	Backup   string      `json:"backup_sha256"`
	Verified bool        `json:"canonical_verified"`
	Glyphs   legacy.Text `json:"allowed_glyphs_utf16"`
	Stored   []struct {
		ID    int         `json:"rowid"`
		Group int         `json:"group"`
		Text  legacy.Text `json:"stored_utf16"`
	} `json:"stored_rows"`
	Cases []struct {
		ID        string
		Group     int         `json:"group"`
		Mode      string      `json:"request_mode"`
		Requested legacy.Text `json:"requested_utf16"`
		Effective legacy.Text `json:"effective_requested_utf16"`
		Matched   []int       `json:"matching_rowids"`
		Supported bool        `json:"supported_comparison"`
		Admitted  bool        `json:"effective_domain_admitted"`
		Exception json.RawMessage
	} `json:"cases"`
	SchemaBefore json.RawMessage `json:"schema_before"`
	SchemaAfter  json.RawMessage `json:"schema_after"`
	SourceBefore json.RawMessage `json:"source_before"`
	SourceAfter  json.RawMessage `json:"source_after"`
	DDLBefore    json.RawMessage `json:"ddl_before"`
	DDLAfter     json.RawMessage `json:"ddl_after"`
}

func readVuserEqualityOriginalFixture(t *testing.T) vuserEqualityOriginalFixture {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_vuser_ascii_fullwidth_equality.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "57355955ED895E99C6696F0E3D763FF4B596893FFD9B97CD5FC855DC0CD65C54" {
		t.Fatal("independent original restricted vuser equality fixture changed/missing", err)
	}
	var f vuserEqualityOriginalFixture
	if err := json.Unmarshal(raw, &f); err != nil || f.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.Backup != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || !f.Verified || len(f.Glyphs) != 131 || len(f.Stored) != 550 || len(f.Cases) != 1134 {
		t.Fatal("independent restricted vuser equality identity/completeness failed", err)
	}
	if len(f.SourceBefore) == 0 || !slices.Equal(f.SourceBefore, f.SourceAfter) || !slices.Equal(f.SchemaBefore, f.SchemaAfter) || !slices.Equal(f.DDLBefore, f.DDLAfter) {
		t.Fatal("original restricted vuser capture changed persistent source rows/schema/DDL")
	}
	return f
}

func TestWAPVuserComparisonAgainstOriginalRestrictedEquality(t *testing.T) {
	f := readVuserEqualityOriginalFixture(t)
	allowed := make(map[uint16]bool, len(f.Glyphs))
	for _, unit := range f.Glyphs {
		if allowed[unit] {
			t.Fatal("duplicate original allowed glyph")
		}
		allowed[unit] = true
	}
	keys := make(map[int]string)
	eligible := make(map[int]bool)
	for _, row := range f.Stored {
		wantDomain := true
		for _, unit := range row.Text {
			wantDomain = wantDomain && allowed[unit]
		}
		key, err := wapVuserComparisonKey(row.Text.String())
		if (err == nil) != wantDomain || len(row.Text) > 50 {
			t.Fatal("stored vuser domain differs from independent original glyph set", row.ID, err)
		}
		keys[row.ID] = key
		eligible[row.ID] = wantDomain && row.Text != nil
	}
	supported, diagnostic, pairs := 0, 0, 0
	for _, c := range f.Cases {
		if string(c.Exception) != "null" {
			t.Fatal("original restricted equality call failed", c.ID)
		}
		var effective legacy.Text
		var err error
		switch c.Mode {
		case "non-N-literal":
			if c.Requested != nil {
				effective, err = legacy.SQLVarCharCP936(c.Requested)
			}
		case "original-VarChar50-parameter":
			effective, err = counterUserParameter(counterTestParameter(c.Requested))
		default:
			t.Fatal("unknown original restricted equality request mode", c.Mode)
		}
		if err != nil || !reflect.DeepEqual(effective, c.Effective) {
			t.Fatal("literal/Size50 CP936 effective request differs from original", c.ID, err)
		}
		key, err := wapVuserComparisonKey(effective.String())
		if (err == nil) != c.Admitted {
			t.Fatal("effective vuser domain differs from original captured admission", c.ID, err)
		}
		if !c.Supported {
			diagnostic++
			continue
		}
		supported++
		for _, row := range f.Stored {
			if !eligible[row.ID] || row.Group != c.Group {
				continue
			}
			pairs++
			matched := effective != nil && key == keys[row.ID]
			if matched != slices.Contains(c.Matched, row.ID) {
				t.Fatal("original Chinese_PRC_CI_AS restricted equality differs", c.ID, row.ID)
			}
		}
	}
	if supported != 1104 || diagnostic != 30 {
		t.Fatal("restricted original equality/diagnostic accounting changed", supported, diagnostic)
	}
	t.Logf("131 original glyphs, 550 stored vectors, 1104 supported original literal/VarChar50 requests: %d independent stored/request pairs exact; 30 nearby diagnostics do not expand domain", pairs)
}
