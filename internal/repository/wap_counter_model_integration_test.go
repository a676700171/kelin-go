package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func openCounterReplay(t *testing.T, temporary bool) *sql.DB {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || temporary && os.Getenv("KELIN_TEST_COUNTER_FIXTURES") != "1" {
		t.Skip("requires managed MySQL; temporary counter fixtures need explicit opt-in")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("counter replay restricted to managed development database")
	}
	if temporary {
		cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_COUNTER_PASSWORD"
	}
	db, err := database.OpenLegacyCommandPool(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	t.Cleanup(func() { db.Close() })
	return db
}

func counterSnapshot(t *testing.T, db *sql.DB) ([]byte, string) {
	t.Helper()
	rows, err := db.Query("SELECT " + wapCounterProjection + " FROM `kelin`.`vcount` ORDER BY `vid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var state [][]sql.NullString
	for rows.Next() {
		v := make([]sql.NullString, 25)
		dest := make([]any, 25)
		for i := range v {
			dest[i] = &v[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		state = append(state, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	var table, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `kelin`.`vcount`").Scan(&table, &ddl); err != nil || table != "vcount" {
		t.Fatal("unexpected counter table identity", err)
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return encoded, ddl
}

func counterOriginalStorage(t *testing.T, row []counterSQLCell) []sql.NullString {
	t.Helper()
	if len(row) != 25 {
		t.Fatal("original counter row width changed")
	}
	v := make([]sql.NullString, 25)
	for i, cell := range row {
		switch cell.Kind {
		case "System.DBNull":
		case "System.String":
			v[i] = sql.NullString{String: cell.Text.String(), Valid: true}
		case "System.Int64", "System.Int32":
			v[i] = sql.NullString{String: cell.Number, Valid: true}
		case "System.DateTime":
			if cell.DateKind != "Unspecified" || cell.Ticks != cell.ParsedTicks {
				t.Fatal("original counter date behavior changed")
			}
			d := time.Unix(cell.Ticks/10000000-62135596800, 0).UTC()
			v[i] = sql.NullString{String: d.Format("2006-01-02 15:04:05"), Valid: true}
		default:
			t.Fatal("unsupported original counter storage kind", cell.Kind)
		}
	}
	return v
}

func assertCounterOriginalModel(t *testing.T, got *auth.WAPCounterModel, row []counterSQLCell) {
	t.Helper()
	if got == nil || len(row) != 25 {
		t.Fatal("original counter model absent")
	}
	for i, name := range wapCounterStorageColumns {
		kind, _ := counterColumnKind(i)
		cell := row[i]
		switch kind {
		case "VARCHAR":
			want := cell.Text
			if cell.Kind == "System.DBNull" {
				want = legacy.Text{}
			}
			value, err := auth.WAPCounterModelText(got, name)
			if err != nil || !slices.Equal(value, want) || (value == nil) != (want == nil) {
				t.Fatal("original counter model text differs", name)
			}
		case "DATETIME":
			value, err := auth.WAPCounterModelDate(got, name)
			want := cell.ParsedTicks
			if err != nil || value.Ticks != want || value.Kind != 0 {
				t.Fatal("original counter parsed DateTime differs", name)
			}
		default:
			var want int64
			if cell.Kind != "System.DBNull" {
				var err error
				want, err = strconv.ParseInt(cell.Number, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
			}
			value, err := auth.WAPCounterModelNumber(got, name)
			if err != nil || value != want {
				t.Fatal("original counter model number differs", name)
			}
		}
	}
}

func TestMySQLWAPCounterOriginalRows(t *testing.T) {
	db := openCounterReplay(t, false)
	f := readCounterSQLFixture(t, false)
	before, ddl := counterSnapshot(t, db)
	if len(f.SourceBefore.Tables) != 1 || len(f.SourceBefore.Tables[0].Rows) != 1 {
		t.Fatal("original counter baseline count changed")
	}
	wantRow := f.SourceBefore.Tables[0].Rows[0]
	columns := f.SourceBefore.Tables[0].Columns
	if len(columns) != 26 || columns[25].Name != "original_vuser_bytes" || len(wantRow) != 26 {
		t.Fatal("original source audit projection changed")
	}
	for i, name := range wapCounterStorageColumns {
		if columns[i].Name != name {
			t.Fatal("original source column order changed")
		}
	}
	wantRow = wantRow[:25]
	var current [][]sql.NullString
	if err := json.Unmarshal(before, &current); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(current, [][]sql.NullString{counterOriginalStorage(t, wantRow)}) {
		t.Fatal("counter source backup data differs from current MySQL; no data repair or expectation change")
	}
	var principal string
	if err := db.QueryRow("SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "kelin@localhost" {
		t.Fatal("unexpected application principal", err)
	}
	r := NewWAPBLLRuntimeWithCommands(Users{}, db, nil)
	b, err := r.NewCounterBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	admitted, pending := 0, 0
	for _, ascii := range []bool{false, true} {
		fixture := readCounterSQLFixture(t, ascii)
		for _, tc := range fixture.Source {
			value, err := counterUserParameter(counterTestParameter(tc.Input))
			if err != nil {
				t.Fatal(err)
			}
			_, domainErr := counterComparisonKey(value)
			got, err := b.GetModel2(tc.Input, auth.WAPCounterFormattingZhCN())
			if domainErr != nil {
				pending++
				if got != nil || !errors.Is(err, auth.ErrWAPCounterMapperPending) {
					t.Fatal("unknown collation accepted", err)
				}
				continue
			}
			admitted++
			if err != nil {
				t.Fatal(err)
			}
			if len(tc.Top.Tables) != 1 {
				t.Fatal("original TOP projection missing")
			}
			if len(tc.Top.Tables[0].Rows) == 0 {
				if got != nil {
					t.Fatal("absent original row became model")
				}
			} else {
				assertCounterOriginalModel(t, got, tc.Top.Tables[0].Rows[0])
			}
		}
	}
	if admitted != 115 || pending != 15 {
		t.Fatal("original source comparison admission changed", admitted, pending)
	}
	if after, d := counterSnapshot(t, db); !slices.Equal(before, after) || ddl != d {
		t.Fatal("original counter data/schema changed")
	}
	t.Logf("real application principal, full native BLL/saved DAL/25-column mapper: %d exact original source outcomes, %d explicit pending; original MySQL snapshot unchanged", admitted, pending)
}

func TestMySQLWAPCounterTemporaryComparison(t *testing.T) {
	db := openCounterReplay(t, true)
	before, ddl := counterSnapshot(t, db)
	if !strings.HasPrefix(ddl, "CREATE TABLE `vcount` (") {
		t.Fatal("unexpected temporary copy DDL target")
	}
	setup, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Close()
	var session uint64
	if err := setup.QueryRowContext(context.Background(), "SELECT CONNECTION_ID()").Scan(&session); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.ExecContext(context.Background(), strings.Replace(ddl, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		setup.Close()
		if _, err := db.Exec("DROP TEMPORARY TABLE `vcount`"); err != nil {
			t.Error("temporary counter cleanup failed", err)
		}
		if after, d := counterSnapshot(t, db); !slices.Equal(before, after) || ddl != d {
			t.Error("original counter data/schema changed")
		}
	}()
	setup.Close()
	// Acquire and verify the saved session before each DML. A replaced connection
	// must never turn a temporary-fixture insert into a persistent-table write.
	replaceRow := func(value any) {
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		var id uint64
		if err := conn.QueryRowContext(context.Background(), "SELECT CONNECTION_ID()").Scan(&id); err != nil || id != session {
			t.Fatal("temporary counter session lost; refusing DML", err)
		}
		if _, err := conn.ExecContext(context.Background(), "DELETE FROM `vcount`"); err != nil {
			t.Fatal(err)
		}
		// Omitted MySQL DATETIME defaults are not proven SMALLDATETIME defaults.
		// This comparison fixture explicitly supplies original nullable values.
		if _, err := conn.ExecContext(context.Background(), "INSERT INTO `vcount` (`vid`,`vuser`,`HangBiaoShi`,`vstarttime`,`vdate`,`vregtime`) VALUES(1,?,-2147483648,NULL,NULL,NULL)", value); err != nil {
			t.Fatal(err)
		}
	}
	f := readCounterSQLFixture(t, true)
	owner := &WAPBLLConnection{CommandDB: db}
	admit, pending := 0, 0
	var last legacy.Text
	haveLast := false
	for _, tc := range f.Comparison {
		if tc.StoredType != "nvarchar(max)" {
			continue
		}
		if len(tc.Stored) > 50 {
			pending++
			continue
		}
		requested, err := counterUserParameter(counterTestParameter(tc.Requested))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := counterComparisonKey(tc.Stored); err != nil {
			t.Fatal(err)
		}
		if _, err := counterComparisonKey(requested); err != nil {
			t.Fatal(err)
		}
		if !haveLast || !slices.Equal(last, tc.Stored) || (last == nil) != (tc.Stored == nil) {
			var value any
			if tc.Stored != nil {
				value = tc.Stored.String()
			}
			replaceRow(value)
			last = tc.Stored
			haveLast = true
		}
		data, err := owner.QueryWAPCounterModel2(context.Background(), 1, legacy.TextFromString(auth.WAPCounterModel2SQL), counterTestParameter(tc.Requested))
		if err != nil {
			t.Fatal("real temporary comparison failed", err)
		}
		matched := len(data.Tables.Values[0].Rows.Values) == 1
		if matched != tc.Matched {
			t.Fatal("real MySQL adapter disagrees with original parameter/collation pair")
		}
		admit++
	}
	if admit != 8370 || pending != 279 {
		t.Fatal("real comparison accounting changed", admit, pending)
	}
	replaceRow("wap")
	b, err := NewWAPBLLRuntimeWithCommands(Users{}, db, nil).NewCounterBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	model, err := b.GetModel2(legacy.TextFromString("WAP "), auth.WAPCounterFormattingZhCN())
	if err != nil {
		t.Fatal(err)
	}
	n, err := auth.WAPCounterModelNumber(model, "HangBiaoShi")
	if err != nil || n != -2147483648 {
		t.Fatal("real INT32 boxed boundary differs")
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var id uint64
	if err := conn.QueryRowContext(context.Background(), "SELECT CONNECTION_ID()").Scan(&id); err != nil || id != session {
		conn.Close()
		t.Fatal("counter session lost before duplicate fixture")
	}
	_, err = conn.ExecContext(context.Background(), "INSERT INTO `vcount` (`vid`,`vuser`,`vstarttime`,`vdate`,`vregtime`) VALUES(2,'WAP ',NULL,NULL,NULL)")
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	if model, err := b.GetModel2(legacy.TextFromString("wap"), auth.WAPCounterFormattingZhCN()); model != nil || !errors.Is(err, auth.ErrWAPCounterMapperPending) {
		t.Fatal("duplicate original TOP winner invented", err)
	}
	t.Log("8370 actual adapter SELECTs match original parameterized nvarchar grid; 279 illegal original stored lengths pending; native INT32 boundary and duplicate guard verified; session-local copied DDL, DROP and original snapshot guard")
}
