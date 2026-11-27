package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// Exploratory storage evidence only, never an application adapter. Every
// statement uses the existing pinned TEMP fixture and full source witnesses.
func TestMySQLWAPVisitAllocatorStatementShapesProbe(t *testing.T) {
	for _, table := range []string{"fcount", "wap_log"} {
		for _, failure := range []string{"length", "bigint", "null"} {
			if table == "fcount" && failure == "null" {
				continue // Original fcount has no non-identity NOT NULL input.
			}
			for _, shape := range []string{"select-single", "set-single", "values-two", "union-two", "union-empty-first", "derived-union-two"} {
				t.Run(table+"/"+failure+"/"+shape, func(t *testing.T) {
					s := newVisitInsertTemporary(t)
					columns, good, bad := allocatorProbeInput(table, failure)
					prefix := "INSERT INTO `" + table + "` (" + columns + ") "
					conn := s.acquire(t)
					defer conn.Close()
					ctx := context.Background()
					var version, mode string
					var lockMode, increment, offset, autocommit int
					if err := conn.QueryRowContext(ctx, "SELECT VERSION(),@@session.sql_mode,@@innodb_autoinc_lock_mode,@@auto_increment_increment,@@auto_increment_offset,@@autocommit").Scan(&version, &mode, &lockMode, &increment, &offset, &autocommit); err != nil {
						t.Fatal(err)
					}
					if increment != 1 || offset != 1 || autocommit != 1 || lockMode != 2 || !strings.Contains(mode, "STRICT_TRANS_TABLES") {
						t.Fatal("unwitnessed allocator probe session", mode, increment, offset, autocommit)
					}
					if _, err := conn.ExecContext(ctx, prefix+"VALUES ("+good+")"); err != nil {
						t.Fatal(err)
					}
					before := allocatorProbeState(t, conn, table)
					beforeRows := allocatorProbeSnapshot(t, conn, table)
					query := prefix + "SELECT " + bad
					switch shape {
					case "set-single":
						query = "INSERT INTO `" + table + "` SET " + allocatorProbeSet(columns, bad)
					case "values-two":
						query = prefix + "VALUES (" + good + "),(" + bad + ")"
					case "union-two":
						query = prefix + "SELECT " + good + " UNION ALL SELECT " + bad
					case "union-empty-first":
						query = prefix + "SELECT " + good + " WHERE FALSE UNION ALL SELECT " + bad
					case "derived-union-two":
						literals := strings.Split(good, ",")
						for i := range literals {
							literals[i] += " AS p" + strconv.Itoa(i)
						}
						query = prefix + "SELECT * FROM (SELECT " + strings.Join(literals, ",") + " UNION ALL SELECT " + bad + ") AS allocator_input"
					}
					_, err := conn.ExecContext(ctx, query)
					var native *mysql.MySQLError
					if !errors.As(err, &native) {
						t.Fatal("expected native data error", query, err)
					}
					expected := uint16(1406)
					if failure == "bigint" {
						expected = 1264
					} else if failure == "null" {
						expected = 1048
					}
					if native.Number != expected {
						t.Fatal("unwitnessed native exception", query, err)
					}
					after := allocatorProbeState(t, conn, table)
					if before.Count != after.Count || before.Max != after.Max || !slices.Equal(beforeRows, allocatorProbeSnapshot(t, conn, table)) {
						t.Fatal("failed statement left committed TEMP row", before, after)
					}
					reservation := int64(0)
					if shape == "values-two" {
						reservation = 2
					} else if shape == "union-two" || shape == "derived-union-two" {
						reservation = 1
					}
					if after.Next-before.Next != reservation {
						t.Fatal("observed native allocator shape changed", shape, before, after)
					}
					if _, err := conn.ExecContext(ctx, prefix+"VALUES ("+good+")"); err != nil {
						t.Fatal(err)
					}
					success := allocatorProbeState(t, conn, table)
					if success.Next != after.Next+1 || success.Count != before.Count+1 || !success.Max.Valid || success.Max.Int64 != after.Next {
						t.Fatal("following successful identity sequence changed", before, after, success)
					}
					t.Logf("version=%s lock_mode=%d shape=%s failure=%s native_error=%d before=%+v after_error=%+v after_success=%+v SQL=%s", version, lockMode, shape, failure, native.Number, before, after, success, query)
					// Source SQL Server's data failure burns exactly one. Do not
					// claim compatibility merely because a candidate happens to do so.
					t.Logf("observed reservation=%d; original requires=1; statement rollback is not proof against permanent-table dirty readers or concurrent allocator side effects", after.Next-before.Next)
				})
			}
		}
	}
}

func TestMySQLWAPVisitAllocatorUnionSequenceProbe(t *testing.T) {
	for _, table := range []string{"fcount", "wap_log"} {
		t.Run(table, func(t *testing.T) {
			s := newVisitInsertTemporary(t)
			conn := s.acquire(t)
			defer conn.Close()
			columns, good, _ := allocatorProbeInput(table, "length")
			prefix := "INSERT INTO `" + table + "` (" + columns + ") "
			ctx := context.Background()
			if _, err := conn.ExecContext(ctx, prefix+"VALUES ("+good+")"); err != nil {
				t.Fatal(err)
			}
			failures := []string{"length", "bigint"}
			if table == "wap_log" {
				failures = append(failures, "null")
			}
			for _, failure := range failures {
				before, beforeRows := allocatorProbeState(t, conn, table), allocatorProbeSnapshot(t, conn, table)
				_, _, bad := allocatorProbeInput(table, failure)
				query := prefix + "SELECT " + good + " UNION ALL SELECT " + bad
				_, err := conn.ExecContext(ctx, query)
				var native *mysql.MySQLError
				if !errors.As(err, &native) {
					t.Fatal("sequence did not reach native failing statement", err)
				}
				after := allocatorProbeState(t, conn, table)
				if after.Next != before.Next+1 || !slices.Equal(beforeRows, allocatorProbeSnapshot(t, conn, table)) {
					t.Fatal("UNION error did not consume exactly one without row mutation", before, after)
				}
				if _, err := conn.ExecContext(ctx, prefix+"VALUES ("+good+")"); err != nil {
					t.Fatal(err)
				}
				success := allocatorProbeState(t, conn, table)
				if !success.Max.Valid || success.Max.Int64 != after.Next || success.Next != after.Next+1 || success.Count != before.Count+1 {
					t.Fatal("complete error-success sequence differs", before, after, success)
				}
				t.Logf("no reset/reseed/explicit transaction: %s error=%s/%d before=%+v after_error=%+v success=%+v", table, failure, native.Number, before, after, success)
			}
			before, beforeRows := allocatorProbeState(t, conn, table), allocatorProbeSnapshot(t, conn, table)
			if _, err := conn.ExecContext(ctx, prefix+"SELECT 'unterminated"); err == nil {
				t.Fatal("expected syntax failure")
			}
			if after := allocatorProbeState(t, conn, table); after != before || !slices.Equal(beforeRows, allocatorProbeSnapshot(t, conn, table)) {
				t.Fatal("syntax error consumed allocator or changed rows", before, after)
			}
			if _, err := conn.ExecContext(ctx, prefix+"VALUES ("+good+")"); err != nil {
				t.Fatal(err)
			}
			success := allocatorProbeState(t, conn, table)
			if !success.Max.Valid || success.Max.Int64 != before.Next {
				t.Fatal("syntax-following successful ID changed", success, before)
			}
			t.Logf("complete candidate error/success identity sequence observed, including syntax/no-burn; %s final=%+v. NOT admitted: first UNION row is synthetic and cross-session dirty-read/failure/concurrency equivalence is unproved", table, success)
		})
	}
}

func TestMySQLWAPVisitAllocatorZeroRowReservationProbe(t *testing.T) {
	for _, table := range []string{"fcount", "wap_log"} {
		for _, shape := range []string{"limit-zero", "bound-limit-zero", "dynamic-where-false", "bulk128-filter-false", "having-eliminates", "iterator-error-first"} {
			t.Run(table+"/"+shape, func(t *testing.T) {
				s := newVisitInsertTemporary(t)
				conn := s.acquire(t)
				defer conn.Close()
				ctx := context.Background()
				columns, good, _ := allocatorProbeInput(table, "length")
				prefix := "INSERT INTO `" + table + "` (" + columns + ") "
				if _, err := conn.ExecContext(ctx, prefix+"VALUES ("+good+")"); err != nil {
					t.Fatal(err)
				}
				if _, err := conn.ExecContext(ctx, "SET @allocator_seen=0"); err != nil {
					t.Fatal(err)
				}
				before, beforeRows := allocatorProbeState(t, conn, table), allocatorProbeSnapshot(t, conn, table)
				count := 8
				if shape == "bulk128-filter-false" {
					count = 128
				}
				rows := make([]string, count)
				for i := range rows {
					rows[i] = "SELECT " + strconv.Itoa(i+1)
					if i == 0 {
						rows[i] += " AS n"
					}
				}
				query := prefix + "SELECT " + good + " FROM (" + strings.Join(rows, " UNION ALL ") + ") AS allocator_input "
				args := []any(nil)
				wantSeen := int64(0)
				switch shape {
				case "limit-zero":
					query += "LIMIT 0"
				case "bound-limit-zero":
					query += "LIMIT ?"
					args = []any{0}
				case "dynamic-where-false", "bulk128-filter-false":
					query += "WHERE IF((@allocator_seen:=@allocator_seen+1)>0,SLEEP(0.0001),0)=1 LIMIT 1"
					wantSeen = int64(count)
				case "having-eliminates":
					query += "HAVING IF((@allocator_seen:=@allocator_seen+1)>0,SLEEP(0.0001),0)=1"
					wantSeen = int64(count)
				case "iterator-error-first":
					query += "WHERE JSON_EXTRACT('{}',CONCAT('$[',(@allocator_seen:=@allocator_seen+1)))"
					wantSeen = 1
				}
				var plan string
				if err := conn.QueryRowContext(ctx, "EXPLAIN FORMAT=JSON "+query, args...).Scan(&plan); err != nil {
					t.Logf("plan unavailable for %s: %v", shape, err)
				} else {
					t.Logf("optimizer row estimates: %s", allocatorProbePlanRows(t, plan))
				}
				if _, err := conn.ExecContext(ctx, "SET @allocator_seen=0"); err != nil {
					t.Fatal(err)
				}
				result, err := conn.ExecContext(ctx, query, args...)
				if shape == "iterator-error-first" {
					var native *mysql.MySQLError
					if !errors.As(err, &native) || native.Number != 3143 {
						t.Fatal("expected first iterator JSON path failure", err)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					if affected, err := result.RowsAffected(); err != nil || affected != 0 {
						t.Fatal("zero-row reservation shape unexpectedly wrote", affected, err)
					}
				}
				var seen int64
				if err := conn.QueryRowContext(ctx, "SELECT @allocator_seen").Scan(&seen); err != nil || seen != wantSeen {
					t.Fatal("runtime iterator/condition evaluation not witnessed", seen, wantSeen, err)
				}
				after := allocatorProbeState(t, conn, table)
				if after != before || !slices.Equal(beforeRows, allocatorProbeSnapshot(t, conn, table)) {
					t.Fatal("zero-row shape changed allocator or rows", before, after)
				}
				t.Logf("no hypothetical first row: %s/%s declared derived rows=%d runtime evaluations=%d before=%+v after=%+v; reservation=0; SQL=%s", table, shape, count, seen, before, after, query)
			})
		}
	}
}

func allocatorProbePlanRows(t *testing.T, plan string) string {
	t.Helper()
	var root any
	if err := json.Unmarshal([]byte(plan), &root); err != nil {
		t.Fatal(err)
	}
	var values []map[string]any
	var walk func(any)
	walk = func(value any) {
		switch item := value.(type) {
		case map[string]any:
			if _, exists := item["rows_examined_per_scan"]; exists {
				values = append(values, map[string]any{"table": item["table_name"], "examined": item["rows_examined_per_scan"], "produced": item["rows_produced_per_join"]})
			}
			for _, child := range item {
				walk(child)
			}
		case []any:
			for _, child := range item {
				walk(child)
			}
		}
	}
	walk(root)
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func allocatorProbeInput(table, failure string) (columns, good, bad string) {
	columns, good = "`nickname`,`userid`", "'ok',0"
	if table == "wap_log" {
		columns, good = "`oper_nickname`,`oper_userid`,`siteid`", "'ok',0,0"
	}
	bad = "'" + strings.Repeat("x", 51) + "',0"
	if failure == "bigint" {
		bad = "'ok','9223372036854775808'"
	}
	if table == "wap_log" {
		bad += ",0"
		if failure == "null" {
			bad = "'ok',NULL,0"
		}
	}
	return
}

func allocatorProbeSet(columns, values string) string {
	fields, literals := strings.Split(columns, ","), strings.Split(values, ",")
	for i := range fields {
		fields[i] += "=" + literals[i]
	}
	return strings.Join(fields, ",")
}

func allocatorProbeState(t *testing.T, conn *sql.Conn, table string) visitInsertNativeIdentity {
	t.Helper()
	key := "fid"
	if table == "wap_log" {
		key = "id"
	}
	var state visitInsertNativeIdentity
	if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*),MAX(`"+key+"`) FROM `"+table+"`").Scan(&state.Count, &state.Max); err != nil {
		t.Fatal(err)
	}
	var name, ddl string
	if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table {
		t.Fatal("TEMP allocator table identity failed", err)
	}
	last := strings.Split(ddl, "\n")
	match := userVisitWriteAutoIncrement.FindString(last[len(last)-1])
	state.Next = 1
	if match != "" {
		var err error
		state.Next, err = strconv.ParseInt(strings.TrimPrefix(match, "AUTO_INCREMENT="), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
	}
	return state
}

func allocatorProbeSnapshot(t *testing.T, conn *sql.Conn, table string) []byte {
	t.Helper()
	key := "fid"
	if table == "wap_log" {
		key = "id"
	}
	rows, err := conn.QueryContext(context.Background(), "SELECT * FROM `"+table+"` ORDER BY `"+key+"`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var state [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		state = append(state, cells)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
