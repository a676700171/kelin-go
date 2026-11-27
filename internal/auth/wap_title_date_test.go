package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPTitleDatabaseDateOriginalSQLRange(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_title_dates.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "86D72ED8A1A807D2B24967328CEC25AAAB40AD4B9F92988502403850673D5763" {
		t.Fatal("original SQL-range date evidence changed", err)
	}
	var fixture struct {
		Empty string `json:"empty_exception"`
		Cases []struct {
			Source       legacy.Text
			Parsed, Kind string
			Formats      []legacy.Text
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 24741 || fixture.Empty != "System.FormatException" {
		t.Fatal("incomplete original SQL-range date evidence", err)
	}
	formats := []string{"{0:MM-dd}", "{0:yyyy-MM-dd}", "{0:yyy-MM-dd}"}
	for n, c := range fixture.Cases {
		d, err := ParseWAPTitleDatabaseDate(c.Source)
		if err != nil || d.Format("2006-01-02T15:04:05") != c.Parsed || c.Kind != "Unspecified" {
			t.Fatal("original SQL datetime cell parse differs", n, err)
		}
		got := []legacy.Text{}
		for _, f := range formats {
			v, err := FormatWAPTitleDate(f, d)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, v)
		}
		if !reflect.DeepEqual(got, c.Formats) {
			t.Fatal("original title date formats differ", n, got, c.Formats)
		}
	}
	if _, err := ParseWAPTitleDatabaseDate(legacy.Text{}); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("DBNull date did not preserve original FormatException", err)
	}
	for _, unknown := range []legacy.Text{nil, legacy.TextFromString("not a SQL datetime"), legacy.TextFromString("2026-02-01 09:03:04"), legacy.TextFromString("2000/1/1 09:03:04")} {
		if _, err := ParseWAPTitleDatabaseDate(unknown); !errors.Is(err, ErrWAPTitlePending) {
			t.Fatal("unverified general DateTime.Parse became a fallback", unknown, err)
		}
	}
}
