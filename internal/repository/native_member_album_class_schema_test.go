package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// NOTRUN. The generator installs actual metadata fixtures only after a real
// parent capture. These are source tests, not capture or live SQL evidence.
type nativeAlbumClassCaptureCell struct {
	Valid bool    `json:"valid"`
	Text  *string `json:"text"`
}

type nativeAlbumClassCaptureFixture struct {
	Format          string   `json:"format"`
	ReadOnly        bool     `json:"read_only"`
	BindingChecked  bool     `json:"binding_checked_before_metadata"`
	Sessions        int      `json:"mysql_sessions"`
	Committed       bool     `json:"transaction_committed"`
	MetadataColumns []string `json:"metadata_columns"`
	Tables          []struct {
		Name nativeAlbumClassCaptureCell `json:"table_name"`
		Type nativeAlbumClassCaptureCell `json:"table_type"`
	} `json:"tables"`
	Rows []struct {
		Name  string                        `json:"table_name"`
		Cells []nativeAlbumClassCaptureCell `json:"cells"`
	} `json:"column_rows"`
}

func nativeAlbumClassCapturedFixture(t *testing.T) (nativeAlbumClassCaptureFixture, map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile("testdata/native_member_album_class_capture.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture nativeAlbumClassCaptureFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Format != "native-member-album-class-metadata-v1" || !fixture.ReadOnly || !fixture.BindingChecked || fixture.Sessions != 1 || !fixture.Committed {
		t.Fatal("fixture does not describe the parent single-session metadata capture")
	}
	names := map[string]bool{}
	for _, table := range fixture.Tables {
		if table.Name.Valid && table.Name.Text != nil && strings.EqualFold(*table.Name.Text, "classsystypeview") {
			if !table.Type.Valid || table.Type.Text == nil || *table.Type.Text != "VIEW" {
				t.Fatal("actual class object is not a captured view")
			}
			names[*table.Name.Text] = true
		}
	}
	if len(names) == 0 {
		t.Fatal("captured actual class names are missing")
	}
	return fixture, names
}

func TestNativeMemberAlbumClassGeneratedSchemaPreservesOriginalTwentyEntries(t *testing.T) {
	original, err := os.ReadFile("testdata/native_member_userinfo_schema_baseline20.json")
	if err != nil {
		t.Fatal(err)
	}
	var before, after map[string]json.RawMessage
	if err := json.Unmarshal(original, &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(nativeMemberUserInfoSchemaJSON, &after); err != nil {
		t.Fatal(err)
	}
	_, actualNames := nativeAlbumClassCapturedFixture(t)
	if len(before) != 20 || len(after) != 20+len(actualNames) {
		t.Fatal("old schema entry lost, duplicate alias or invented table added")
	}
	for name, expected := range before {
		var originalValue, generatedValue any
		if err := json.Unmarshal(expected, &originalValue); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(after[name], &generatedValue); err != nil {
			t.Fatal(name, err)
		}
		if !reflect.DeepEqual(originalValue, generatedValue) {
			t.Fatal("original full DDL/metadata/NULL semantics changed", name)
		}
	}
}

func TestNativeMemberAlbumClassGeneratedWitnessKeepsActualNamesAndAllMetadataCells(t *testing.T) {
	capture, names := nativeAlbumClassCapturedFixture(t)
	for name := range names {
		witness, err := nativeUserInfoSchema(name)
		if err != nil || witness.Type != "VIEW" || witness.DDL != "" || len(witness.Columns) != 9 || !reflect.DeepEqual(witness.Columns, capture.MetadataColumns) {
			t.Fatal("actual view became a guessed definition/name", name, err)
		}
		expected := [][]nativeAlbumClassCaptureCell{}
		for _, row := range capture.Rows {
			if row.Name == name {
				expected = append(expected, row.Cells)
			}
		}
		if len(expected) == 0 || len(witness.Rows) != len(expected) {
			t.Fatal("captured metadata rows lost", name)
		}
		for i, row := range expected {
			if len(row) != 9 || len(witness.Rows[i]) != 9 {
				t.Fatal("incomplete metadata row", name, i)
			}
			for j, cell := range row {
				actual := witness.Rows[i][j]
				if actual.Valid != cell.Valid || cell.Valid && (cell.Text == nil || actual.Text != *cell.Text) || !cell.Valid && (cell.Text != nil || actual.Text != "") {
					t.Fatal("valid/NULL/empty text metadata cell changed", name, i, j)
				}
			}
		}
	}
}

func TestNativeMemberAlbumClassUnobservedSchemaStillFails(t *testing.T) {
	if _, err := nativeUserInfoSchema("album_class_never_captured_fixture"); err == nil {
		t.Fatal("capture extension admitted an unobserved table")
	}
}

func TestNativeMemberAlbumClassMetadataQueryErrorIsNotSwallowed(t *testing.T) {
	_, names := nativeAlbumClassCapturedFixture(t)
	actualName := ""
	for name := range names {
		actualName = name
		break
	}
	repo, mock := nativeUserInfoTestRepository(t)
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?")).WithArgs(actualName).WillReturnRows(sqlmock.NewRows([]string{"TABLE_TYPE"}).AddRow("VIEW"))
	cause := errors.New("captured album class metadata fixture read failed")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION")).WithArgs(actualName).WillReturnError(cause)
	called := false
	err := repo.with(context.Background(), false, []string{actualName}, func(context.Context, *sql.Conn) error { called = true; return nil })
	if !errors.Is(err, cause) || called {
		t.Fatal("actual metadata failure was swallowed or business read proceeded", err)
	}
}
