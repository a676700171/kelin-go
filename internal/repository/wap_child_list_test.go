package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapChildEvent struct {
	Kind, Command, SQL, Field string
	Value                     legacy.Text
}

type wapChildCase struct {
	Name, Exception *string
	Site, Column    int64
	DatasetState    int `json:"dataset_state"`
	Fail            bool
	Rows            [][9]legacy.Text
	Models          []map[string]json.RawMessage
	Events          []wapChildEvent
}

func wapChildFixtures(t *testing.T) []wapChildCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_child_list.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		AssemblySHA256 string `json:"assembly_sha256"`
		Columns        []string
		Cases          []wapChildCase
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 79 || evidence.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || strings.Join(evidence.Columns, ",") != "classid,classname,typeid,siterowremark,ishidden,smallimg,rank,typename,typepath" {
		t.Fatal("original child mapper evidence incomplete or assembly changed", err)
	}
	return evidence.Cases
}

func assertWAPChildModel(t *testing.T, model *auth.WAPClassModel, want map[string]json.RawMessage) {
	t.Helper()
	v, typ := reflect.ValueOf(*model), reflect.TypeOf(*model)
	if len(want) != v.NumField() {
		t.Fatal("original full class model shape changed", len(want), v.NumField())
	}
	for i := 0; i < v.NumField(); i++ {
		field := typ.Field(i).Tag.Get("legacy")
		raw, ok := want[field]
		if !ok {
			t.Fatal("unobserved original class property", field)
		}
		switch got := v.Field(i).Interface().(type) {
		case legacy.Text:
			var expected legacy.Text
			if err := json.Unmarshal(raw, &expected); err != nil || !reflect.DeepEqual(got, expected) {
				t.Fatal("original child model text/default differs", field, got, expected, err)
			}
		case int64:
			var expected string
			if err := json.Unmarshal(raw, &expected); err != nil || strconv.FormatInt(got, 10) != expected {
				t.Fatal("original child model integer/default differs", field, got, expected, err)
			}
		case time.Time:
			var expected string
			if err := json.Unmarshal(raw, &expected); err != nil || got.Format("2006-01-02T15:04:05.0000000") != expected {
				t.Fatal("original child model date/default differs", field, got, expected, err)
			}
		default:
			t.Fatal("unhandled original class property", field)
		}
	}
}

func TestWAPChildListOriginalMapping(t *testing.T) {
	for i, c := range wapChildFixtures(t) {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if len(c.Events) == 0 || c.Events[0].Kind != "query" || c.Events[0].Command != "Text" {
				t.Fatal("original child query boundary changed")
			}
			query := normalizeUASQL(c.Events[0].SQL)
			query = strings.Replace(query, "a.rank ,a.typename", "a.rank,a.typename", 1)
			query = strings.Replace(query, "classsystypeview a", "("+normalizeUASQL(strings.ReplaceAll(classInfoView, "`", ""))+") as a", 1)
			query = strings.Replace(query, "a.userid="+strconv.FormatInt(c.Site, 10)+" and a.childid="+strconv.FormatInt(c.Column, 10), "a.userid=? and a.childid=?", 1)
			if query != normalizeUASQL(strings.ReplaceAll(wapChildListQuery, "`", "")) {
				t.Fatal("child query translation changed beyond view expansion/parameters/quoting", query)
			}
			events := []wapChildEvent{c.Events[0]}
			observe := func(field string, value legacy.Text) {
				events = append(events, wapChildEvent{Kind: "set", Field: field, Value: value})
			}
			var models []*auth.WAPClassModel
			var err error
			probeError := errors.New("original query failure")
			if c.Fail {
				err = probeError
			} else if c.DatasetState == 0 {
				for _, row := range c.Rows {
					var model *auth.WAPClassModel
					model, err = decodeWAPChildRow(row, observe)
					if err != nil {
						models = nil
						break
					}
					models = append(models, model)
				}
			}
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, probeError):
					name = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRFormat):
					name = "System.FormatException"
				case errors.Is(err, legacy.ErrCLROverflow):
					name = "System.OverflowException"
				default:
					t.Fatal("unexpected child mapper error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || (models == nil) != (c.Models == nil) || len(models) != len(c.Models) {
				t.Fatal("original child mapping sequence/result differs", err, events, c.Exception, c.Events)
			}
			for i, model := range models {
				assertWAPChildModel(t, model, c.Models[i])
			}
		})
	}
}

func TestWAPChildListSQLNullAndOrderGuard(t *testing.T) {
	columns := []string{"classid", "classname", "typeid", "siterowremark", "ishidden", "smallimg", "rank", "typename", "typepath"}
	for i, ranks := range [][]any{{}, {nil}, {nil, int64(0)}, {int64(1), int64(2)}, {nil, nil}, {int64(1), int64(1)}} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			repo, mock := testRepo(t)
			rows := sqlmock.NewRows(columns)
			for i, rank := range ranks {
				rows.AddRow(int64(51+i), "child", int64(4), nil, nil, nil, rank, "forum", "bbs/index.aspx")
			}
			mock.ExpectQuery(wapChildListQuery).WithArgs(int64(1000), int64(7)).WillReturnRows(rows)
			models, err := repo.GetWAPChildList(context.Background(), 1000, 7)
			tied := len(ranks) == 2 && reflect.DeepEqual(ranks[0], ranks[1])
			if tied {
				if !errors.Is(err, ErrWAPChildRankTie) || models != nil {
					t.Fatal("unverified rank tie returned a partial or reordered list", models, err)
				}
			} else if err != nil || len(models) != len(ranks) || (len(ranks) == 0 && models != nil) {
				t.Fatal("original null list/rank order differs", models, err)
			}
			for _, model := range models {
				if model.Position != nil || model.SiteImg != nil || model.NeedMoney != nil || model.Name == nil || model.RowRemark == nil || model.SmallImg == nil {
					t.Fatal("GetChildList was hydrated as GetModel or projected SQL null became constructor-null", model)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPChildListLoadsDatasetBeforeMapping(t *testing.T) {
	failure := errors.New("late dataset query failure")
	for _, badID := range []any{int64(51), "bad"} {
		repo, mock := testRepo(t)
		rows := sqlmock.NewRows([]string{"classid", "classname", "typeid", "siterowremark", "ishidden", "smallimg", "rank", "typename", "typepath"}).
			AddRow(badID, "child", int64(4), "row", int64(0), "small.gif", int64(1), "forum", "bbs/index.aspx").
			AddRow(int64(52), "child", int64(4), "row", int64(0), "small.gif", int64(1), "forum", "bbs/index.aspx").
			RowError(1, failure)
		mock.ExpectQuery(wapChildListQuery).WithArgs(int64(1000), int64(7)).WillReturnRows(rows).RowsWillBeClosed()
		models, err := repo.GetWAPChildList(context.Background(), 1000, 7)
		if models != nil || !errors.Is(err, failure) {
			t.Fatal("cell conversion or rank guard ran before ExecuteDataset completed", models, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
