package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type wapSumSourceCell struct {
	Type      string
	DBNull    bool
	Invariant string
	Strings   []struct{ Culture, Text string }
}

type wapSumSourceCase struct {
	Name, SQL string
	Tables    []struct {
		Columns []struct{ Name, Type string }
		Rows    [][]wapSumSourceCell
	}
	Exception *struct {
		Type                    string
		Number, State, Severity int
	}
}

func loadWAPSumSource(t *testing.T) []wapSumSourceCase {
	t.Helper()
	path := os.Getenv("KELIN_TEST_WAP_SUM_SOURCE")
	if path == "" {
		t.Skip("requires private independently replayed original SUM provider evidence")
	}
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "D3F911B28C8DEF57E3B2E5DF59E027F37D18A87D7279EBD8AEBBC8E0F4746B98" {
		t.Fatal("original SUM evidence changed", err)
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		Original bool   `json:"original_provider"`
		ReadOnly bool   `json:"read_only"`
		Version  string `json:"product_version"`
		Cases    []wapSumSourceCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || !fixture.Original || !fixture.ReadOnly || fixture.Version != "10.50.4000.0" || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Cases) != 24 {
		t.Fatal("incomplete original provider evidence", err)
	}
	return fixture.Cases
}

func openWAPSumMySQL(t *testing.T) (*sql.DB, config.Config) {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires explicit managed development MySQL configuration")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed MySQL copy", err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, cfg
}

func wapSumMySQLSQL(source string) string {
	query := strings.ReplaceAll(strings.ReplaceAll(source, " as bigint)", " as signed)"), "count_big(", "count(")
	return strings.ReplaceAll(query, " as rows,", " as `rows`,")
}

func readWAPSumRaw(t *testing.T, db *sql.DB, query string) ([]any, []*sql.ColumnType) {
	t.Helper()
	r, err := db.QueryContext(context.Background(), query)
	if err != nil {
		t.Fatal("read-only SUM query failed", err)
	}
	defer r.Close()
	types, err := r.ColumnTypes()
	if err != nil || !r.Next() {
		t.Fatal("SUM did not return its one row", err, r.Err())
	}
	values := make([]any, len(types))
	dest := make([]any, len(types))
	for i := range dest {
		dest[i] = &values[i]
	}
	if err := r.Scan(dest...); err != nil {
		t.Fatal(err)
	}
	if r.Next() || r.Err() != nil {
		t.Fatal("unexpected additional aggregate rows", r.Err())
	}
	return values, types
}

func wapSumRawText(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case []byte:
		return string(v), true
	default:
		return fmt.Sprint(value), true
	}
}

// Probe the actual driver/provider, not a mocked or coerced Int64 scan. MySQL
// widening is deliberately asserted as a difference, never called equivalence.
func TestMySQLWAPSumProviderBoundaries(t *testing.T) {
	cases := loadWAPSumSource(t)
	db, _ := openWAPSumMySQL(t)
	var before, after int64
	if err := db.QueryRow("select count(*) from vcount").Scan(&before); err != nil {
		t.Fatal(err)
	}
	matched, widened := 0, 0
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			values, types := readWAPSumRaw(t, db, wapSumMySQLSQL(c.SQL))
			if c.Name != "current-shape" {
				if len(types) != 1 || types[0].DatabaseTypeName() != "DECIMAL" || types[0].Name() != "mm" {
					t.Fatal("unexpected actual MySQL SUM column mapping", types)
				}
				if values[0] != nil {
					if _, ok := values[0].([]byte); !ok {
						t.Fatalf("DECIMAL driver box changed: %T", values[0])
					}
				}
			}
			if c.Exception != nil {
				if c.Exception.Type != "System.Data.SqlClient.SqlException" || c.Exception.Number != 8115 || c.Exception.State != 2 || c.Exception.Severity != 16 || len(values) != 1 || values[0] == nil {
					t.Fatal("unexpected original overflow/provider difference")
				}
				widened++
				return
			}
			if len(c.Tables) != 1 || len(c.Tables[0].Rows) != 1 || len(values) != len(c.Tables[0].Rows[0]) {
				t.Fatal("source aggregate shape changed")
			}
			for i, cell := range c.Tables[0].Rows[0] {
				text, present := wapSumRawText(values[i])
				if present == cell.DBNull || text != cell.Invariant {
					t.Fatalf("actual provider scalar/null differs at column %d", i)
				}
				if c.Name != "current-shape" && c.Tables[0].Columns[i].Type != "System.Int64" {
					t.Fatal("original SUM schema is not Int64")
				}
			}
			matched++
		})
	}
	if err := db.QueryRow("select count(*) from vcount").Scan(&after); err != nil || before != after || matched != 19 || widened != 5 {
		t.Fatal("read-only shape or provider audit scope differs", err, before, after, matched, widened)
	}
	t.Log("24 read-only actual driver/provider queries: 19 scalar/null matches, 5 original 8115 vs MySQL DECIMAL widening differences; no general SUM or HTTP equivalence claim")
}

func wapSumTestFormatter(culture string) auth.WAPAllCountInt64Formatter {
	return func(value int64) (legacy.Text, error) {
		text := strconv.FormatInt(value, 10)
		if culture == "custom-negative" && value < 0 {
			text = "NEG" + text[1:]
		}
		return legacy.TextFromString(text), nil
	}
}

func TestMySQLWAPAllCountTypedAggregate(t *testing.T) {
	cases := loadWAPSumSource(t)
	db, cfg := openWAPSumMySQL(t)
	exact, overflow, pending := 0, 0, 0
	for _, c := range cases {
		if c.Name == "current-shape" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			projection := "sum(vtotal) as mm, sum(case when vtotal>0 then vtotal else 0 end) as positive, sum(case when vtotal<0 then vtotal else 0 end) as negative"
			query := strings.Replace(wapSumMySQLSQL(c.SQL), "sum(vtotal) as mm", projection, 1)
			values, types := readWAPSumRaw(t, db, query)
			if len(values) != 3 || len(types) != 3 {
				t.Fatal("aggregate safety projection differs")
			}
			var witness [3]sql.NullString
			for i, v := range values {
				if types[i].DatabaseTypeName() != "DECIMAL" {
					t.Fatal("actual signed aggregate did not widen to DECIMAL")
				}
				witness[i].String, witness[i].Valid = wapSumRawText(v)
			}
			data, err := TranslateWAPAllCountAggregate(witness[0], witness[1], witness[2])
			if errors.Is(err, auth.ErrWAPAllCountPending) {
				if !strings.Contains(err.Error(), "mixed-sign") || data != nil || !strings.HasPrefix(c.Name, "derived-") {
					t.Fatal("unrelated failure counted as an unresolved order boundary", err)
				}
				pending++
				return
			}
			if c.Exception != nil {
				var original *WAPAllCountSQLError
				if data != nil || !errors.As(err, &original) || original.Number != c.Exception.Number || int(original.State) != c.Exception.State || int(original.Severity) != c.Exception.Severity {
					t.Fatal("single-sign original overflow structure differs", err)
				}
				overflow++
				return
			}
			if err != nil || data == nil || len(c.Tables) != 1 || len(c.Tables[0].Rows) != 1 {
				t.Fatal("actual typed SUM hydration failed", err)
			}
			cell := data.Tables.Values[0].Rows.Values[0].MM
			want := c.Tables[0].Rows[0][0]
			if want.DBNull {
				if _, ok := cell.(*auth.WAPAllCountDBNull); !ok {
					t.Fatalf("DBNull prematurely formatted or became zero: %T", cell)
				}
			} else if boxed, ok := cell.(*auth.WAPAllCountInt64); !ok || strconv.FormatInt(boxed.Value, 10) != want.Invariant {
				t.Fatalf("actual Int64 box differs: %T", cell)
			}
			for _, format := range want.Strings {
				p := auth.WAPAllCountDatasetSteps(wapSumTestFormatter(format.Culture))
				p.Connection = func() (any, error) { return "saved-owner", nil }
				p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { return data, nil }
				result, err := auth.GetWAPAllCount(p)
				if err != nil || result == nil || result.String() != format.Text {
					t.Fatal("delayed boxed ToString differs from actual original provider cell", format.Culture, err)
				}
			}
			exact++
		})
	}
	if exact != 15 || overflow != 2 || pending != 6 {
		t.Fatal("typed provider audit narrowed its unresolved scope", exact, overflow, pending)
	}
	connection := &WAPBLLConnection{Users: Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}}
	providerReads := 0
	runtime := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "InstanceName" {
				return legacy.TextFromString("kelinkWAP_Check"), nil
			}
			return legacy.TextFromString("0"), nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { providerReads++; return connection, nil },
		Clock:      func() (time.Time, error) { return time.Date(2000, 1, 2, 3, 4, 5, 0, legacy.Shanghai()), nil },
	}
	for _, instance := range []string{"before", "changed-css-without-provider"} {
		if err := runtime.SetInstanceName(legacy.TextFromString(instance)); err != nil {
			t.Fatal(err)
		}
		result, err := runtime.GetAllCount(context.Background(), wapSumTestFormatter("zh-CN"))
		if err != nil || result.String() != cases[0].Tables[0].Rows[0][0].Invariant || providerReads != 1 {
			t.Fatal("real QueryAllCount did not use the saved connection owner", err, providerReads)
		}
	}
	t.Log("actual typed MySQL adapter: 15 scalar/DBNull cases with 3 explicit ToString cultures, 2 original overflow structures, 6 mixed-order cases explicitly pending; saved connection owner checked; no general culture or HTTP-error-text proof")
}
