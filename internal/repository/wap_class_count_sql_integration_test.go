package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type classCountSQLCase struct {
	Before, After *string
	Site, Column  int64
	Rows          *int64
	ErrorNumber   *int `json:"error_number"`
}

const classCountSQLHash = "D3485728BABED1F6E28E1CBA611507BD9C2975B98D0564B66261AD327CC10DC6"

func classCountSQLCases(t *testing.T) []classCountSQLCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_class_count_sql.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct{ Cases []classCountSQLCase }
	if err := json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 12 {
		t.Fatal("incomplete original bigint SQL evidence", err)
	}
	// The full hash is checked in the offline test below and replay wrapper.
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != classCountSQLHash {
		t.Fatal("original SQL evidence changed")
	}
	return evidence.Cases
}

func TestOriginalClassCountSQLEvidenceIsComplete(t *testing.T) {
	cases := classCountSQLCases(t)
	if cases[1].Before != nil || cases[1].Rows == nil || *cases[1].Rows != 1 || cases[11].ErrorNumber == nil || *cases[11].ErrorNumber != 8115 {
		t.Fatal("missing original NULL-row count or bigint-overflow boundary")
	}
}

// Replay on the actual imported class schema, with one explicitly negative ID.
// A single-connection transaction encloses fixture setup and adapter calls; no
// original row, identity or schema is changed, and no writable gate is implicit.
func TestMySQLWAPClassCountSQLRollback(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || os.Getenv("KELIN_TEST_CLASS_COUNT_WRITES") != "1" {
		t.Skip("requires explicit managed-development ClassCount write replay")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development database", err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	ctx := context.Background()
	var engine string
	if err := db.QueryRowContext(ctx, "SELECT ENGINE FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='class'").Scan(&engine); err != nil || engine != "InnoDB" {
		t.Fatal("class replay requires a transactional actual table", engine, err)
	}
	var columns, triggers int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='class' AND DATA_TYPE='bigint' AND COLUMN_TYPE NOT LIKE '%unsigned%' AND ((column_name IN ('classid','userid') AND is_nullable='NO') OR (column_name='hits' AND is_nullable='YES'))").Scan(&columns); err != nil || columns != 3 {
		t.Fatal("actual class bigint/nullability differs from recovered schema", columns, err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.triggers WHERE event_object_schema=DATABASE() AND event_object_table='class'").Scan(&triggers); err != nil || triggers != 0 {
		t.Fatal("unverified class triggers; no writes attempted", triggers, err)
	}
	const id int64 = -922334410000000031
	const marker = "__codex_class_count_20261031__"
	count := func() int64 {
		var n int64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `class`").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	identity := func() int64 {
		if _, err := db.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
			t.Fatal(err)
		}
		var n int64
		if err := db.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='class'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var collision int64
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `class` WHERE classid=? OR BINARY classname=?", id, marker).Scan(&collision); err != nil || collision != 0 {
		t.Fatal("reserved ClassCount fixture collision; no writes attempted", collision, err)
	}
	baseline, beforeIdentity := count(), identity()
	var connectionID int64
	if err := db.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&connectionID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "START TRANSACTION"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.ExecContext(ctx, "ROLLBACK"); err != nil {
			t.Error("fixture rollback failed", err)
			return
		}
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `class` WHERE classid=? OR BINARY classname=?", id, marker).Scan(&collision); err != nil || collision != 0 {
			t.Error("rollback did not remove the isolated fixture", collision, err)
		}
		if count() != baseline || identity() != beforeIdentity {
			t.Error("actual class cardinality or identity changed; neither was repaired")
		} else {
			t.Log("actual class fixture rolled back; cardinality and AUTO_INCREMENT unchanged")
		}
	}()
	if _, err := db.ExecContext(ctx, "INSERT INTO `class` (classid,userid,classname,hits) VALUES (?,1000,?,NULL)", id, marker); err != nil {
		t.Fatal(err)
	}
	bll, err := NewWAPBLLRuntime(Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}, nil).NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	for n, c := range classCountSQLCases(t) {
		if _, err := db.ExecContext(ctx, "UPDATE `class` SET hits=? WHERE classid=? AND userid=1000 AND BINARY classname=?", c.Before, id, marker); err != nil {
			t.Fatal(err)
		}
		source := "update [class] set hits=hits+1 where userid=" + strconv.FormatInt(c.Site, 10) + " and classid=" + strconv.FormatInt(id, 10)
		rows, err := bll.UpdateClassCountSQL(ctx, legacy.TextFromString(source))
		if c.ErrorNumber != nil {
			failure, ok := err.(*mysql.MySQLError)
			if !ok || failure.Number != 1690 {
				t.Fatalf("state %d: expected SQL bigint overflow, got %v", n, err)
			}
		} else if err != nil || c.Rows == nil || rows != *c.Rows {
			t.Fatalf("state %d: original affected rows differ: %d, %v", n, rows, err)
		}
		var after sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT hits FROM `class` WHERE classid=? AND userid=1000 AND BINARY classname=?", id, marker).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after.Valid != (c.After != nil) || c.After != nil && after.String != *c.After {
			t.Fatalf("state %d: original NULL/overflow/arithmetic result differs: %v", n, after)
		}
		var current int64
		if err := db.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&current); err != nil || current != connectionID {
			t.Fatal("fixture lost its enclosing single-connection transaction", current, err)
		}
	}
	t.Log("12 original SQL states match actual MySQL class writes; native SQL exception serialization is not claimed")
}
