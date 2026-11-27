package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func passwordFlagOriginalValue(t *testing.T, cell counterSQLCell) any {
	t.Helper()
	if cell.Kind == "System.DateTime" {
		return userVisitOriginalDate(t, cell)
	}
	if cell.Kind == "System.Int32" {
		return cell.Number
	}
	return fcountVisitWriteOriginalValue(t, cell)
}

func passwordFlagSeedOriginal(t *testing.T, s userVisitTemporary, data counterSQLDataset) {
	t.Helper()
	if len(data.Tables) != 1 || len(data.Tables[0].Columns) != 21 {
		t.Fatal("original full fcount/wire projection absent")
	}
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "DELETE FROM `fcount`"); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range data.Tables[0].Columns[:20] {
		names = append(names, "`"+c.Name+"`")
	}
	query := "INSERT INTO `fcount` (" + strings.Join(names, ",") + ") VALUES(" + strings.TrimSuffix(strings.Repeat("?,", 20), ",") + ")"
	for _, row := range data.Tables[0].Rows {
		values := make([]any, 20)
		for i := range values {
			values[i] = passwordFlagOriginalValue(t, row[i])
		}
		if _, err := conn.ExecContext(context.Background(), query, values...); err != nil {
			t.Fatal(err)
		}
	}
}

func passwordFlagVerifyOriginal(t *testing.T, db *sql.DB, expected counterSQLDataset) {
	t.Helper()
	rows, err := db.Query("SELECT * FROM `fcount` ORDER BY `fid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || len(columns) != 20 {
		t.Fatal("native full fcount projection changed", columns, err)
	}
	for i, name := range columns {
		if name != expected.Tables[0].Columns[i].Name {
			t.Fatal("native/original column order differs", i, name)
		}
	}
	for _, original := range expected.Tables[0].Rows {
		if !rows.Next() {
			t.Fatal("missing complete native row")
		}
		actual := make([]sql.NullString, len(columns))
		dest := make([]any, len(actual))
		for i := range actual {
			dest[i] = &actual[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		for i, got := range actual {
			cell := original[i]
			want := sql.NullString{Valid: cell.Kind != "System.DBNull"}
			if want.Valid {
				switch cell.Kind {
				case "System.String":
					want.String = cell.Text.String()
				case "System.Int32", "System.Int64":
					want.String = cell.Number
				case "System.DateTime":
					want.String = strings.TrimSuffix(passwordFlagOriginalValue(t, cell).(string), ".000000")
				default:
					t.Fatal("unsupported original full row cell", columns[i], cell.Kind)
				}
			}
			if got != want {
				t.Fatal("complete native/original field differs", columns[i], got, want)
			}
		}
		wireCell := original[20]
		if !actual[18].Valid {
			if wireCell.Kind != "System.DBNull" {
				t.Fatal("original NULL flag wire changed")
			}
		} else {
			units := legacy.TextFromString(actual[18].String)
			wire := make([]byte, len(units)*2)
			for i, unit := range units {
				binary.LittleEndian.PutUint16(wire[i*2:], unit)
			}
			if wireCell.Kind != "System.Byte[]" || strings.ToUpper(hex.EncodeToString(wire)) != wireCell.Hex {
				t.Fatal("native flag UTF16 wire differs from original SQLServer bytes")
			}
		}
	}
	if rows.Next() {
		t.Fatal("additional native row absent from original result")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestMySQLWAPFcountPasswordFlagOriginalTemporaryReplay(t *testing.T) {
	observer := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, observer)
	t.Cleanup(func() {
		if after, d := visitInsertPersistentSnapshot(t, observer); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("password flag TEMP replay altered persistent four-table full rows/DDL")
		}
	})
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
			func() {
				conn := s.acquire(t)
				defer conn.Close()
				if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
					t.Fatal(err)
				}
			}()
			connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
			bll, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				t.Fatal("native flag write refreshed saved provider")
				return nil, nil
			}
			admitted, pending := 0, 0
			for _, c := range passwordFlagOriginalCases(t) {
				t.Run(c.ID, func(t *testing.T) {
					passwordFlagSeedOriginal(t, s, c.Before)
					passwordFlagVerifyOriginal(t, s.db, c.Before)
					allBefore := fcountVisitWriteSnapshotAll(t, s.db)
					count, err := bll.UpdateSQL(context.Background(), passwordFlagSource(c))
					if passwordFlagOriginalPending(c) {
						pending++
						if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) || !slices.Equal(allBefore, fcountVisitWriteSnapshotAll(t, s.db)) {
							t.Fatal("unproved flag write did not remain atomic pending", count, err)
						}
						return
					}
					admitted++
					if c.Exception != nil || c.Affected == nil || count != int64(*c.Affected) || err != nil {
						t.Fatal("native/original ExecuteQuery matched count differs", count, c.Affected, err)
					}
					passwordFlagVerifyOriginal(t, s.db, c.After)
				})
			}
			if admitted != 25 || pending != 3 {
				t.Fatal("bounded original password flag admission changed", admitted, pending)
			}
			// Native rollback guard coverage, separate from original fixture replay.
			for _, unknownFID := range []int{1, 2} {
				for _, outside := range []bool{false, true} {
					passwordFlagSeedOriginal(t, s, passwordFlagOriginalCases(t)[4].Before)
					func() {
						conn := s.acquire(t)
						defer conn.Close()
						user := 7
						if outside {
							user = 4444
						}
						if _, err := conn.ExecContext(context.Background(), "UPDATE `fcount` SET `fip`=?,`userid`=? WHERE `fid`=?", "\uff11\uff12\uff17.0.0.1", user, unknownFID); err != nil {
							t.Fatal(err)
						}
					}()
					allBefore := fcountVisitWriteSnapshotAll(t, s.db)
					count, err := bll.UpdateSQL(context.Background(), legacy.TextFromString("update fcount set SubMoneyFlag='CPASS12,' where fip='::1' and fuserid=1000 and userid=7"))
					if !outside {
						if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) || !slices.Equal(allBefore, fcountVisitWriteSnapshotAll(t, s.db)) {
							t.Fatal("known/unknown flag row ordering broke atomic pending", unknownFID, count, err)
						}
					} else {
						if count != 1 || err != nil {
							t.Fatal("unknown IP outside numeric scope blocked flag assignment", count, err)
						}
						var flag string
						if err := s.db.QueryRow("SELECT `SubMoneyFlag` FROM `fcount` WHERE `fid`=?", unknownFID).Scan(&flag); err != nil || flag != "old" {
							t.Fatal("outside-scope unknown row changed", flag, err)
						}
					}
				}
			}
			t.Logf("original independent SQLServer TEMP password flag corpus: %d admitted, %d explicit pending; same saved BLL/DAL native path, all20 columns/ftime/full rows/UTF16 wire exact; no persistent DML/DCL", admitted, pending)
		})
	}
	t.Logf("persistent four-table full-row witness SHA256=%X; full DDL retained", sha256.Sum256(before))
}

func TestMySQLWAPFcountPasswordFlagLongLiteralOriginalTemporaryReplay(t *testing.T) {
	observer := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, observer)
	t.Cleanup(func() {
		if after, d := visitInsertPersistentSnapshot(t, observer); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("long password flag TEMP replay altered persistent complete four-table rows/DDL")
		}
	})
	cases := passwordFlagLongOriginalCases(t)
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
			func() {
				conn := s.acquire(t)
				defer conn.Close()
				if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
					t.Fatal(err)
				}
			}()
			connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
			bll, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				t.Fatal("long flag native write refreshed saved provider")
				return nil, nil
			}
			for _, c := range cases {
				t.Run(c.ID, func(t *testing.T) {
					passwordFlagSeedOriginal(t, s, c.Before)
					passwordFlagVerifyOriginal(t, s.db, c.Before)
					beforeUser := userVisitWriteSnapshotAll(t, s.db)
					count, err := bll.UpdateSQL(context.Background(), passwordFlagSource(c.passwordFlagOriginalCase))
					if c.Exception != nil || c.Affected == nil || count != int64(*c.Affected) || err != nil {
						t.Fatal("long non-N flag native/original matched outcome differs", c.ID, count, c.Affected, err)
					}
					passwordFlagVerifyOriginal(t, s.db, c.After)
					if !slices.Equal(beforeUser, userVisitWriteSnapshotAll(t, s.db)) {
						t.Fatal("long flag assignment changed complete temporary user rows")
					}
				})
			}
			t.Logf("independent original SQLServer long non-N flag corpus: %d admitted; all rows/all20 columns/unchanged ftime/flag UTF16 wire/Int32 matched counts exact through saved UserBLL/DAL", len(cases))
		})
	}
	t.Logf("long flag persistent four-table full-row witness SHA256=%X; complete DDL retained", sha256.Sum256(before))
}
