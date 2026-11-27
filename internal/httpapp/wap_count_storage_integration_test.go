package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const wapCountSourceHash = "97FA5A96903148BFDC7810664508F9BDF455D2E4067ADE294B7ADBD2C1D0EE08"

type wapCountEvidenceCell struct {
	Kind   string      `json:"kind"`
	Scalar *string     `json:"scalar"`
	Text   legacy.Text `json:"text"`
}

func wapCountEvidenceCells(t *testing.T, data *auth.WAPCountDataset) [][]wapCountEvidenceCell {
	t.Helper()
	if data == nil || data.Tables == nil || len(data.Tables.Values) != 1 {
		t.Fatal("GetCount provider must return one actual table")
	}
	rows := make([][]wapCountEvidenceCell, 0)
	for _, row := range data.Tables.Values[0].Rows.Values {
		cells := []wapCountEvidenceCell{}
		for _, name := range []string{"vtoday", "vyestaday", "vtotal", "vmonth", "vweek"} {
			switch v := row.Cells[name].(type) {
			case *auth.WAPCountInt64:
				value := strconv.FormatInt(v.Value, 10)
				cells = append(cells, wapCountEvidenceCell{Kind: "System.Int64", Scalar: &value})
			case *auth.WAPCountString:
				cells = append(cells, wapCountEvidenceCell{Kind: "System.String", Text: v.Value})
			case *auth.WAPCountDBNull:
				cells = append(cells, wapCountEvidenceCell{Kind: "System.DBNull"})
			default:
				t.Fatal("unexpected original boxed Count cell", name, v)
			}
		}
		rows = append(rows, cells)
	}
	return rows
}

func TestMySQLWAPCountAgainstOriginalProvider(t *testing.T) {
	path, evidence := os.Getenv("KELIN_TEST_MYSQL_CONFIG"), os.Getenv("KELIN_TEST_COUNT_SOURCE")
	if path == "" || evidence == "" {
		t.Skip("requires actual MySQL configuration and independently captured original SqlClient evidence")
	}
	f := runtimeWAPRender(t)
	raw, err := os.ReadFile(evidence)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapCountSourceHash {
		t.Fatal("original GetCount source evidence changed", err)
	}
	var fixture struct {
		Assembly     string `json:"assembly_sha256"`
		Instructions int
		Source       bool `json:"source_provider"`
		Audit        struct {
			Database, Version string
			ProductVersion    string `json:"product_version"`
			Options           int
		}
		Cases []struct {
			Name               string
			Kind, Site, Result legacy.Text
			Exception          json.RawMessage
			After              struct {
				Dataset struct {
					Tables []struct {
						Columns, Types []string
						Rows           []struct{ Cells []wapCountEvidenceCell }
					}
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || !fixture.Source || fixture.Instructions != 218 || len(fixture.Cases) != 54 || fixture.Audit.Database != "kelin_legacy_source" || fixture.Audit.ProductVersion != "10.50.4000.0" || fixture.Audit.Options != 5432 || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("original GetCount source provenance is incomplete", err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	connection := &repository.WAPBLLConnection{Users: repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}}
	checks := 0
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if string(c.Exception) != "null" || len(c.After.Dataset.Tables) != 1 {
				t.Fatal("unexpected original GetCount source state")
			}
			wantTable := c.After.Dataset.Tables[0]
			if !reflect.DeepEqual(wantTable.Columns, []string{"vtoday", "vyestaday", "vtotal", "vmonth", "vweek"}) || !reflect.DeepEqual(wantTable.Types, []string{"System.Int64", "System.Int64", "System.Int64", "System.String", "System.Int64"}) {
				t.Fatal("original source projection changed")
			}
			wantRows := make([][]wapCountEvidenceCell, 0)
			for _, row := range wantTable.Rows {
				wantRows = append(wantRows, row.Cells)
			}
			queries := 0
			owner := &wapCountRenderConnection{query: func(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
				queries++
				want := append(append(legacy.TextFromString("select top 1 vtoday,vyestaday,vtotal,vmonth,vweek from vcount where vuser='"), c.Site...), '\'')
				if command != 1 || !reflect.DeepEqual(source, want) {
					t.Fatal("original query/command changed before real MySQL")
				}
				data, err := connection.QueryCount(ctx, command, source)
				if err != nil {
					return nil, err
				}
				if !reflect.DeepEqual(wapCountEvidenceCells(t, data), wantRows) {
					t.Fatal("actual MySQL boxes/NULL/text/row baseline differs from original source")
				}
				return data, nil
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			got, err := f.WAPCache.GetCount(context.Background(), c.Kind, c.Site, func(value int64) (legacy.Text, error) {
				return legacy.TextFromString(strconv.FormatInt(value, 10)), nil
			})
			if err != nil || !reflect.DeepEqual(got, c.Result) || queries != 1 {
				t.Fatal("original leaf/real MySQL result differs", got, c.Result, err, queries)
			}
			if c.Kind != nil {
				got, err = f.wapRendering(context.Background()).Extend.Count(c.Kind.String(), c.Site)
				if err != nil || !reflect.DeepEqual(got, c.Result) || queries != 2 {
					t.Fatal("production Count callback differs", got, c.Result, err, queries)
				}
			}
			checks++
		})
	}
	if checks != 54 {
		t.Fatal("original provider Count coverage changed", checks)
	}
	t.Log("54 real original SqlClient/MySQL result and typed dataset states, including uppercase and trailing spaces; no HTTP/visit/payment claim")
}
