package httpapp

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestAdminLayoutClassTipNativeWitnessExactSnapshotAndNoAliasing(t *testing.T) {
	for _, input := range []struct {
		name          string
		id            int64
		column, value string
		matched       int64
	}{
		{"top-non-N-unicode", adminIndexClassOwnedFirst, "introduce", "\u680f\u76ee&amp;??  ", 1},
		{"down-empty", adminIndexClassOwnedFirst, "sitedowntip", "", 1},
		{"same-value-matched", adminIndexClassOwnedFirst, "introduce", "old", 1},
		{"MININT-zero", -9223372036854775808, "introduce", "absent", 0},
		{"cross-site-zero", adminIndexClassOwnedOther, "sitedowntip", "other", 0},
	} {
		t.Run(input.name, func(t *testing.T) {
			before := map[string]homepageChargeTableWitness{}
			for _, table := range homepageFullOwnedTables {
				before[table.name] = homepageChargeTableWitness{DDL: "fixed " + table.name}
			}
			class := before["class"]
			class.Rows.Columns = []string{"classid", "userid", "introduce", "sitedowntip", "rank"}
			cell := func(value string) sql.NullString { return sql.NullString{String: value, Valid: true} }
			class.Rows.Rows = [][]sql.NullString{
				{cell("9000001"), cell("1000"), cell("old"), cell("down"), cell("1")},
				{cell("9000003"), cell("2000"), cell("other-top"), cell("other-down"), cell("3")},
			}
			homepageFullOwnedSort(&class.Rows)
			before["class"] = class
			beforeHash := homepageFullOwnedHashes(before)
			after := map[string]homepageChargeTableWitness{}
			for name, value := range before {
				after[name] = value
			}
			if input.matched == 1 {
				actual := class
				actual.Rows.Rows = make([][]sql.NullString, len(class.Rows.Rows))
				for index, row := range class.Rows.Rows {
					actual.Rows.Rows[index] = append([]sql.NullString{}, row...)
					if row[0].String == "9000001" {
						column := 2
						if input.column == "sitedowntip" {
							column = 3
						}
						actual.Rows.Rows[index][column] = cell(input.value)
					}
				}
				homepageFullOwnedSort(&actual.Rows)
				after["class"] = actual
			}
			args := []driver.NamedValue{{Ordinal: 1, Value: input.value}, {Ordinal: 2, Value: strconv.FormatInt(input.id, 10)}, {Ordinal: 3, Value: "1000"}}
			prefix := homepageFullOwnedPrefix{NativeSQL: "UPDATE `class` SET `" + input.column + "`=? WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", ArgumentsSHA256: homepageFullReadonlyJSONHash(args), RowsAffected: &input.matched, Before: beforeHash, After: homepageFullOwnedHashes(after)}
			adminLayoutClassTipNativeWitness(t, input.name, before, after, []homepageFullOwnedPrefix{prefix}, adminLayoutClassTipHTTPExpectation{ID: input.id, SiteID: 1000, Column: input.column, Stored: input.value, Saving: true})
			if !reflect.DeepEqual(beforeHash, homepageFullOwnedHashes(before)) {
				t.Fatal("native class tip expected mutation aliases original before snapshot")
			}
		})
	}
}

func TestAdminLayoutClassTipHTTPNumericBoundaryPrecedesDAL(t *testing.T) {
	patterns := ""
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &patterns})
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []struct {
		value   string
		rejects bool
	}{{"-9223372036854775808", true}, {"9000004", false}, {"-9000004", false}} {
		t.Run(input.value, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/Admin/AddDown.aspx?classid="+input.value, strings.NewReader("Action=add&top=absent"))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h, recorder := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
			value, err := (LegacyFlow{WAPSettings: settings}).basePageRequestValue(h)(legacy.TextFromString("classid"))
			if input.rejects {
				if !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "\u53c2\u6570\u9519\u8bef classid:"+input.value) {
					t.Fatal("MININT must reject after sign stripping, before manager/DAL", err, recorder.Body.String())
				}
			} else if err != nil || h.ended || value.String() != input.value || recorder.Body.Len() != 0 {
				t.Fatal("ordinary positive/negative classid must reach Page_Load unchanged", err, value, recorder.Body.String())
			}
		})
	}
}
