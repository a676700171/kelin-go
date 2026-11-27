package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type webTemplateFixture struct {
	adminFixture
	SiteID, ClassID int64
}

type webCSSFixture struct {
	SiteID, CS, Style *string
	Profile           int
	FailQuery         bool `json:"fail_query"`
	Result, Exception *string
	Events            []struct {
		Kind, SQL   string
		CommandType string `json:"command_type"`
		Parameters  []struct {
			Name, Type string
			Value      *string
		}
	}
}

type webDataEvidence struct {
	ModelCases  []webTemplateFixture `json:"model_cases"`
	CSSCases    []webCSSFixture      `json:"css_cases"`
	TrimUnits   []uint16             `json:"trim_units"`
	BigIntCases []struct {
		Input, Result, Exception *string
		SQLNumber                *int `json:"sql_number"`
	} `json:"bigint_cases"`
	BigIntPairs []struct {
		Site, ID, Exception *string
		Result              []string
		SQLNumber           *int    `json:"sql_number"`
		Missing             *string `json:"missing_parameter"`
	} `json:"bigint_pairs"`
}

func readWebDataEvidence(t *testing.T) webDataEvidence {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_web_data.json")
	if err != nil {
		t.Fatal(err)
	}
	var f webDataEvidence
	if err = json.Unmarshal(raw, &f); err != nil || len(f.ModelCases) != 86 || len(f.CSSCases) != 360 || len(f.BigIntCases) != 17 || len(f.BigIntPairs) != 25 || len(f.TrimUnits) != 25 {
		t.Fatal("original web data evidence incomplete", err)
	}
	return f
}

func webDataText(s *string) legacy.Text {
	if s == nil {
		return nil
	}
	return legacy.TextFromString(*s)
}

func webTemplateModelValues(m *auth.WAPWebTemplateModel) map[string]*string {
	if m == nil {
		return nil
	}
	result := make(map[string]*string)
	v, typ := reflect.ValueOf(*m), reflect.TypeOf(*m)
	for i := 0; i < v.NumField(); i++ {
		var value *string
		var s string
		switch f := v.Field(i).Interface().(type) {
		case int64:
			s = strconv.FormatInt(f, 10)
			value = &s
		case time.Time:
			s = f.Format("2006-01-02T15:04:05.0000000")
			value = &s
		case legacy.Text:
			if f != nil {
				s = f.String()
				value = &s
			}
		default:
			panic("unmapped original web model property")
		}
		result[typ.Field(i).Tag.Get("legacy")] = value
	}
	return result
}

func webDataException(t *testing.T, err, queryFailure error) *string {
	t.Helper()
	if err == nil {
		return nil
	}
	var name string
	switch {
	case queryFailure != nil && errors.Is(err, queryFailure):
		name = "System.InvalidOperationException"
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	default:
		t.Fatal("unexpected web data failure", err)
	}
	return &name
}

func translatedWebDataSQL(original string) string {
	s := normalizeUASQL(original)
	s = strings.NewReplacer("[wap2_style]", "wap2_style", "[wap3_style]", "wap3_style", "@siteid", "?", "@classid", "?", "@id", "?").Replace(s)
	return strings.Replace(s, "select top 1 ", "select ", 1) + " limit 1"
}

func TestWAPWebTemplateAgainstOriginalDAL(t *testing.T) {
	failure := errors.New("query failure")
	for _, c := range readWebDataEvidence(t).ModelCases {
		for _, bllBound := range []bool{false, true} {
			t.Run(c.Name+"/bll="+strconv.FormatBool(bllBound), func(t *testing.T) {
				if len(c.Row) != 13 || len(c.Result.Events) == 0 {
					t.Fatal("missing original model state")
				}
				q := c.Result.Events[0]
				if q.Kind != "query" || q.CommandType != "Text" || len(q.Parameters) != 2 || translatedWebDataSQL(q.SQL) != normalizeUASQL(webTemplateByID) {
					t.Fatal("original web template query differs")
				}
				for i, n := range []int64{c.SiteID, c.ClassID} {
					name := []string{"@siteid", "@classid"}[i]
					p := q.Parameters[i]
					if p.Name != name || p.Type != "BigInt" || p.Value == nil || *p.Value != strconv.FormatInt(n, 10) {
						t.Fatal("original HTML query parameters differ")
					}
				}
				r, mock := testRepo(t)
				expected := mock.ExpectQuery(webTemplateByID).WithArgs(c.SiteID, c.ClassID)
				if c.FailQuery {
					expected.WillReturnError(failure)
				} else {
					expected.WillReturnRows(adminRows(t, c.adminFixture))
				}
				lookup := func() (*auth.WAPWebTemplateModel, error) {
					return r.GetWAPWebTemplate(context.Background(), c.SiteID, c.ClassID)
				}
				if bllBound {
					b, err := NewWAPBLLRuntime(r, nil).NewTemplateBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
					if err != nil {
						t.Fatal(err)
					}
					lookup = func() (*auth.WAPWebTemplateModel, error) { return b.GetModel(c.SiteID, c.ClassID) }
				}
				m, err := lookup()
				if !reflect.DeepEqual(webDataException(t, err, failure), c.Result.Exception) || !reflect.DeepEqual(webTemplateModelValues(m), c.Result.Model) {
					t.Fatal("original HTML model/null/default/conversion result differs", err)
				}
			})
		}
	}
}

func TestWAPWebCSSOriginalPreparationAndHydration(t *testing.T) {
	failure := errors.New("query failure")
	for i, c := range readWebDataEvidence(t).CSSCases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			query, params, err := prepareWAPWebCSS(webDataText(c.SiteID), webDataText(c.CS))
			if c.CS == nil {
				if query != "" || len(params) != 0 || len(c.Events) != 0 || !reflect.DeepEqual(webDataException(t, err, failure), c.Exception) {
					t.Fatal("null CSS did not stop before query")
				}
				return
			}
			if err != nil || len(c.Events) != 1 {
				t.Fatal("CSS preparation differs", err)
			}
			q := c.Events[0]
			if q.Kind != "query" || q.CommandType != "Text" || translatedWebDataSQL(q.SQL) != normalizeUASQL(query) || len(q.Parameters) != len(params) {
				t.Fatal("original CSS query branch differs")
			}
			for i, p := range q.Parameters {
				name := []string{"@siteid", "@id"}[i]
				if p.Type != "BigInt" || p.Name != name || !reflect.DeepEqual(webDataText(p.Value), params[i]) {
					t.Fatal("original CSS pre-provider parameter differs")
				}
			}
			args, err := wapWebCSSArgs(params)
			if err != nil {
				// The DAL oracle intercepts ExecuteDataset before provider
				// conversion; actual provider errors are checked separately.
				return
			}
			r, mock := testRepo(t)
			expect := mock.ExpectQuery(query)
			if len(args) == 1 {
				expect.WithArgs(args[0])
			} else {
				expect.WithArgs(args[0], args[1])
			}
			if c.FailQuery {
				expect.WillReturnError(failure)
			} else {
				rows := sqlmock.NewRows([]string{"style"})
				if c.Profile != 2 {
					var value any
					if c.Style != nil {
						value = *c.Style
					}
					rows.AddRow(value).AddRow("second must not be used")
				}
				expect.WillReturnRows(rows)
			}
			got, err := r.GetWAPWebCSS(context.Background(), webDataText(c.SiteID), webDataText(c.CS))
			if !reflect.DeepEqual(webDataException(t, err, failure), c.Exception) || !reflect.DeepEqual(got, webDataText(c.Result)) {
				t.Fatal("original CSS hydration/error differs", err)
			}
		})
	}
}

func TestWAPWebCSSWholeUTF16Trim(t *testing.T) {
	trim := readWebDataEvidence(t).TrimUnits
	for c := 0; c < 65536; c++ {
		got := legacy.Text{uint16(c), '7', uint16(c)}.Trim()
		if slices.Equal(got, legacy.Text{'7'}) != slices.Contains(trim, uint16(c)) {
			t.Fatalf("web CSS Trim differs at UTF-16 unit %04X", c)
		}
	}
}

func TestPublicWAPStyleOptionsUsesOriginalSeparateTablesAndProjection(t *testing.T) {
	for _, tc := range []struct {
		web   bool
		table string
	}{{false, "wap2_style"}, {true, "wap3_style"}} {
		r, mock := testRepo(t)
		query := "SELECT `ID`,`siteid`,`style`,`style_type`,`style_name`,`create_user`,`create_time`,`rank`,`style_color`,`isSystem` FROM `" + tc.table + "` WHERE `siteid`=? AND `isSystem`<>1 ORDER BY `rank` ASC"
		mock.ExpectQuery(query).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(sitePreviewTestColumns).
			AddRow(73, 1000, "body{color:red;}", 1, "skin", 1000, "2026-11-01 12:34:56", -7, "red,#fff", 0))
		list, err := r.GetPublicWAPStyleOptions(context.Background(), 1000, tc.web)
		if err != nil || len(list) != 1 || list[0].ID != 73 || list[0].SiteID != 1000 || list[0].Rank != -7 || list[0].StyleName.String() != "skin" || list[0].StyleColor.String() != "red,#fff" {
			t.Fatal("public style DAL changed its table, projection or order", tc.table, list, err)
		}
	}
}

func TestWAPWebCSSAttachmentVersusHistoricalBareSqlClient(t *testing.T) {
	f := readWebDataEvidence(t)
	for i, c := range f.BigIntCases {
		args, err := wapWebCSSArgs([]legacy.Text{webDataText(c.Input)})
		if c.Input == nil {
			// This older oracle sent null directly to SqlClient, without the
			// original DAL attachment. Preserve it as evidence of that boundary.
			if err != nil || len(args) != 1 || args[0].(*int64) != nil || c.Exception == nil || *c.Exception != "System.Data.SqlClient.SqlException" || c.SQLNumber == nil || *c.SQLNumber != 8178 {
				t.Fatal("DAL DBNull mapping or historical bare-provider evidence differs", err)
			}
			continue
		}
		if !reflect.DeepEqual(webDataException(t, err, nil), c.Exception) {
			t.Fatalf("SqlClient parameter %d differs: %v", i, err)
		}
		if err == nil && (len(args) != 1 || c.Result == nil || strconv.FormatInt(*args[0].(*int64), 10) != *c.Result) {
			t.Fatal("actual BigInt parameter value differs")
		}
	}
	for i, c := range f.BigIntPairs {
		args, err := wapWebCSSArgs([]legacy.Text{webDataText(c.Site), webDataText(c.ID)})
		if c.Missing != nil {
			if err != nil || len(args) != 2 || c.SQLNumber == nil || *c.SQLNumber != 8178 || c.Exception == nil || *c.Exception != "System.Data.SqlClient.SqlException" {
				t.Fatal("historical raw provider missing parameter is not a DAL failure", err)
			}
			for j, input := range []*string{c.Site, c.ID} {
				n := args[j].(*int64)
				if input == nil {
					if n != nil {
						t.Fatal("null DAL parameter did not remain SQL NULL")
					}
				} else if n == nil || strconv.FormatInt(*n, 10) != *input {
					t.Fatal("valid parameter alongside SQL NULL changed")
				}
			}
			continue
		}
		if !reflect.DeepEqual(webDataException(t, err, nil), c.Exception) {
			t.Fatalf("SqlClient parameter pair %d ordering differs: %v", i, err)
		}
		if err == nil && (len(args) != 2 || len(c.Result) != 2 || strconv.FormatInt(*args[0].(*int64), 10) != c.Result[0] || strconv.FormatInt(*args[1].(*int64), 10) != c.Result[1]) {
			t.Fatal("actual paired BigInt parameter values differ")
		}
	}
}
