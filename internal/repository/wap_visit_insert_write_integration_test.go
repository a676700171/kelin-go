package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func visitInsertPersistentSnapshot(t *testing.T, db *sql.DB) ([]byte, map[string]string) {
	t.Helper()
	state := make(map[string][][]sql.NullString)
	ddl := make(map[string]string)
	for _, target := range [][2]string{{"user", "userid"}, {"fcount", "fid"}, {"vcount", "vid"}, {"wap_log", "id"}} {
		table, key := target[0], target[1]
		rows, err := db.Query("SELECT * FROM `kelin`.`" + table + "` ORDER BY `" + key + "`")
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		for rows.Next() {
			values := make([]sql.NullString, len(columns))
			dest := make([]any, len(values))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			state[table] = append(state[table], values)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
		var name, create string
		if err := db.QueryRow("SHOW CREATE TABLE `kelin`.`"+table+"`").Scan(&name, &create); err != nil || name != table {
			t.Fatal("unexpected persistent snapshot table identity", err)
		}
		ddl[table] = create
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return raw, ddl
}

func TestMySQLWAPVisitWriteApplicationGuardPrerequisites(t *testing.T) {
	// Root observes source state only. Guards execute on the independently
	// opened real application CommandDB session; no root success substitutes it.
	root := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, root)
	t.Cleanup(func() {
		if after, d := visitInsertPersistentSnapshot(t, root); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("metadata-only application guard altered persistent complete rows or DDL")
		}
	})
	app := openUserVisitReplay(t, false)
	if !database.LegacyCommandUsesMatchedRows(app) {
		t.Fatal("real application connector lacks CLIENT_FOUND_ROWS proof")
	}
	conn, err := app.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var principal string
	if err := conn.QueryRowContext(ctx, "SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "kelin@localhost" {
		t.Fatal("guard prerequisites did not execute as application principal", err)
	}
	for _, guard := range []struct {
		name string
		run  func(context.Context, *sql.Conn) error
	}{{"user", guardUserVisitWrite}, {"fcount", guardFcountVisitWrite}, {"vcount", guardVcountVisitWrite}} {
		t.Run(guard.name, func(t *testing.T) {
			if err := guard.run(ctx, conn); err != nil {
				t.Fatal("real application metadata guard prerequisite remains unresolved", err)
			}
		})
	}
	t.Run("wap_log-current-mapping-remains-pending", func(t *testing.T) {
		if !strings.Contains(ddl["wap_log"], "PRIMARY KEY") && !strings.Contains(ddl["wap_log"], "`oper_time` datetime NOT NULL") {
			t.Skip("current incorrect-mapping negative no longer applies after an independently approved repair")
		}
		if err := guardWAPLogVisitWrite(ctx, conn); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("current persistent log mapping was admitted as corrected original schema", err)
		}
	})
	t.Logf("real application %s CommandDB: existing user/fcount/vcount full DDL, session, trigger visibility/absence and matched connector guards pass; source full four-table snapshot SHA256=%X; zero DML/DCL", principal, sha256.Sum256(before))
}

func newVisitInsertTemporary(t *testing.T) userVisitTemporary {
	t.Helper()
	db := openUserVisitWriteReplay(t)
	before, ddl := visitInsertPersistentSnapshot(t, db)
	s := userVisitTemporary{db: db}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.QueryRowContext(context.Background(), "SELECT CONNECTION_ID()").Scan(&s.session); err != nil {
		t.Fatal(err)
	}
	var created []string
	t.Cleanup(func() {
		conn := s.acquire(t)
		for _, table := range created {
			if _, err := conn.ExecContext(context.Background(), "DROP TEMPORARY TABLE `"+table+"`"); err != nil {
				t.Error("temporary INSERT cleanup failed", err)
			}
		}
		if _, err := conn.ExecContext(context.Background(), "SET timestamp=0"); err != nil {
			t.Error(err)
		}
		conn.Close()
		if after, d := visitInsertPersistentSnapshot(t, db); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("original four-table complete rows/DDL changed by temporary INSERT fixtures")
		}
	})
	for _, table := range []string{"fcount", "wap_log"} {
		create := ddl[table]
		if !strings.HasPrefix(create, "CREATE TABLE `"+table+"` (") {
			t.Fatal("unexpected source DDL identity")
		}
		if table == "wap_log" {
			// A temporary derived compatibility table only. The current persistent
			// second-precision datetime/extra PRIMARY KEY are not treated as original.
			create = strings.Replace(create, "`oper_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP", "`oper_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)", 1)
			create = strings.Replace(create, "  PRIMARY KEY (`id`),\n", "", 1)
			if !strings.Contains(create, "KEY `PK_id` (`id`)") {
				create = strings.Replace(create, "  KEY `PK_siteid` (`siteid`)\n", "  KEY `PK_siteid` (`siteid`),\n  KEY `PK_id` (`id`)\n", 1)
			}
		}
		lines := strings.Split(create, "\n")
		if !strings.HasPrefix(lines[len(lines)-1], ") ENGINE=InnoDB ") {
			t.Fatal("unexpected mapped INSERT engine")
		}
		lines[len(lines)-1] = userVisitWriteAutoIncrement.ReplaceAllString(lines[len(lines)-1], "AUTO_INCREMENT=1")
		create = strings.Replace(strings.Join(lines, "\n"), "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)
		if _, err := conn.ExecContext(context.Background(), create); err != nil {
			t.Fatal("derived temporary INSERT table creation failed", table, err)
		}
		created = append(created, table)
	}
	return s
}

func visitInsertTemporarySnapshot(t *testing.T, db *sql.DB, table string) []byte {
	t.Helper()
	key := "fid"
	if table == "wap_log" {
		key = "id"
	} else if table != "fcount" {
		t.Fatal("temporary INSERT snapshot table outside whitelist")
	}
	rows, err := db.Query("SELECT * FROM `" + table + "` ORDER BY `" + key + "`")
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
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		state = append(state, values)
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestMySQLWAPVisitInsertIdentityMechanismDiagnostic(t *testing.T) {
	s := newVisitInsertTemporary(t)
	for _, target := range []struct{ table, query string }{
		{"fcount", "INSERT INTO `fcount` (`fuser`,`fyear`,`fmonth`,`fday`,`fweek`,`fweeknum`,`fhour`,`fsystem`,`fwindows`,`furl`,`fip`,`userid`,`nickname`,`classname`,`fuserid`,`classid`) VALUES(?,'2026','10','31','1','7','18','browser','os','ref','127.0.0.1',8,'nick','home',7,0)"},
		{"wap_log", "INSERT INTO `wap_log` (`siteid`,`oper_userid`,`oper_nickname`,`oper_type`,`log_info`,`oper_ip`) VALUES(7,8,?,1,'action','127.0.0.1')"},
	} {
		conn := s.acquire(t)
		first, err := conn.ExecContext(context.Background(), target.query, "first")
		if err != nil {
			t.Fatal(err)
		}
		id1, err := first.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
		before := visitInsertTemporarySnapshot(t, s.db, target.table)
		conn = s.acquire(t)
		_, err = conn.ExecContext(context.Background(), target.query, strings.Repeat("x", 51))
		conn.Close()
		var sqlError *mysql.MySQLError
		if !errors.As(err, &sqlError) || sqlError.Number != 1406 {
			t.Fatal("native strict length error mechanism changed", target.table, err)
		}
		if !slices.Equal(before, visitInsertTemporarySnapshot(t, s.db, target.table)) {
			t.Fatal("native failed INSERT partially changed complete temporary rows", target.table)
		}
		conn = s.acquire(t)
		next, err := conn.ExecContext(context.Background(), target.query, "next")
		if err != nil {
			t.Fatal(err)
		}
		id2, err := next.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
		// Observe allocator order without inventing the original IDENTITY result.
		t.Logf("native mechanism only: %s first identity=%d, strict 1406 preserved complete rows, next successful identity=%d", target.table, id1, id2)
	}
}

func TestMySQLWAPVisitInsertTemporaryMappedDDLDiagnostic(t *testing.T) {
	s := newVisitInsertTemporary(t)
	conn := s.acquire(t)
	defer conn.Close()
	for _, table := range []string{"fcount", "wap_log"} {
		var name, ddl string
		if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table || !strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `"+table+"`") {
			t.Fatal("derived temporary DDL identity changed", err)
		}
		canonical := strings.Replace(ddl, "CREATE TEMPORARY TABLE ", "CREATE TABLE ", 1)
		canonical = userVisitWriteAutoIncrement.ReplaceAllString(canonical, "AUTO_INCREMENT=0")
		t.Logf("derived TEMP %s canonical full DDL SHA256=%X", table, sha256.Sum256([]byte(canonical)))
		if table == "fcount" && !fcountVisitWriteDDLProven(ddl) {
			t.Fatal("original mapped fcount complete guard refuses identity-seed temporary table")
		}
		if table == "wap_log" {
			if strings.Contains(ddl, "PRIMARY KEY") || !strings.Contains(ddl, "`oper_time` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)") || !strings.Contains(ddl, "KEY `PK_id` (`id`)") {
				t.Fatal("temporary log does not preserve original nonunique keys or datetime precision")
			}
			if !wapLogVisitWriteDDLProven(ddl) {
				t.Fatal("corrected temporary log complete DDL does not match production witness")
			}
			t.Log(ddl)
		}
	}
}

type visitInsertOriginalIdentity struct {
	IdentCurrent   string  `json:"ident_current"`
	LastValue      *string `json:"last_value"`
	SeedValue      string  `json:"seed_value"`
	IncrementValue string  `json:"increment_value"`
	RowCount       string  `json:"row_count"`
	MaxID          *string `json:"max_id"`
}

type visitInsertOriginalCase struct {
	ID, Table, Group string
	PreviousCaseID   string      `json:"previous_case_id"`
	LogicalSQL       legacy.Text `json:"logical_sql_utf16"`
	Before, After    counterSQLDataset
	Affected         *int32
	Exception        *struct {
		Type      string
		SQLNumber *int `json:"sql_number"`
	}
	IdentityBefore visitInsertOriginalIdentity `json:"identity_before"`
	IdentityAfter  visitInsertOriginalIdentity `json:"identity_after"`
	InsertedIDs    []string                    `json:"inserted_ids"`
	Input          []struct {
		Column string
		Quoted bool        `json:"quoted_non_N"`
		Raw    legacy.Text `json:"raw_sql_content"`
	}
	BeforeDates []struct {
		ID     string
		IsNull bool `json:"is_null"`
	} `json:"time_is_null_before"`
}

func readVisitInsertOriginalCases(t *testing.T) []visitInsertOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_visit_insert.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "A7CCD019F6678609D7D7CECE255B3E188D0EFC9E05C21D34BDA77FA4B237FD69" {
		t.Fatal("final original INSERT schema/outcome fixture hash changed")
	}
	var fixture struct{ Cases []visitInsertOriginalCase }
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 59 {
		t.Fatal("invalid original INSERT corpus", err, len(fixture.Cases))
	}
	return fixture.Cases
}

func visitInsertStaticColumns(t *testing.T, table string) ([]string, string, string) {
	t.Helper()
	if table == "fcount" {
		return fcountVisitWriteStaticColumns, "fid", "ftime"
	}
	if table == "wap_log" {
		return []string{"id", "siteid", "oper_userid", "oper_nickname", "oper_type", "log_info", "oper_ip", "HangBiaoShi"}, "id", "oper_time"
	}
	t.Fatal("INSERT fixture table outside whitelist", table)
	return nil, "", ""
}

func visitInsertSeedOriginalBefore(t *testing.T, s userVisitTemporary, c visitInsertOriginalCase) {
	t.Helper()
	columns, _, dateColumn := visitInsertStaticColumns(t, c.Table)
	if len(c.Before.Tables) != 1 || len(c.Before.Tables[0].Columns) < len(columns) {
		t.Fatal("original INSERT full before projection absent")
	}
	for i, name := range columns {
		if c.Before.Tables[0].Columns[i].Name != name {
			t.Fatal("original INSERT static column order changed", i, name)
		}
	}
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "DELETE FROM `"+c.Table+"`"); err != nil {
		t.Fatal(err)
	}
	for _, row := range c.Before.Tables[0].Rows {
		values := make([]any, len(columns)+1)
		for i := range columns {
			values[i] = fcountVisitWriteOriginalValue(t, row[i])
		}
		var date any = "2000-01-01 00:00:00"
		found := false
		for _, d := range c.BeforeDates {
			if d.ID == row[0].Number {
				found = true
				if d.IsNull {
					date = nil
				}
				break
			}
		}
		if !found {
			t.Fatal("original INSERT before date NULL witness absent")
		}
		values[len(columns)] = date
		query := "INSERT INTO `" + c.Table + "` (`" + strings.Join(columns, "`,`") + "`,`" + dateColumn + "`) VALUES(" + strings.TrimRight(strings.Repeat("?,", len(values)), ",") + ")"
		if _, err := conn.ExecContext(context.Background(), query, values...); err != nil {
			t.Fatal("original isolated INSERT baseline storage failed", c.ID, err)
		}
	}
	// Match the complete original-before allocator state only at the boundary
	// between independent cases, never between a pending error and its next call.
	next := int64(1)
	if c.IdentityBefore.LastValue != nil {
		value, err := strconv.ParseInt(*c.IdentityBefore.LastValue, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		next = value + 1
	}
	if _, err := conn.ExecContext(context.Background(), "ALTER TABLE `"+c.Table+"` AUTO_INCREMENT="+strconv.FormatInt(next, 10)); err != nil {
		t.Fatal("temporary isolated allocator baseline failed", err)
	}
}

func visitInsertVerifyOriginalStatic(t *testing.T, db *sql.DB, table string, expected counterSQLDataset) {
	t.Helper()
	columns, key, _ := visitInsertStaticColumns(t, table)
	rows, err := db.Query("SELECT `" + strings.Join(columns, "`,`") + "` FROM `" + table + "` ORDER BY `" + key + "`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if len(expected.Tables) != 1 {
		t.Fatal("original INSERT result projection absent")
	}
	for _, want := range expected.Tables[0].Rows {
		if !rows.Next() {
			t.Fatal("native INSERT lost original baseline/result row", rows.Err())
		}
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		for i, got := range values {
			cell := want[i]
			if got.Valid != (cell.Kind != "System.DBNull") || got.Valid && (cell.Kind == "System.String" && !slices.Equal(legacy.TextFromString(got.String), cell.Text) || (cell.Kind == "System.Int64" || cell.Kind == "System.Int32") && got.String != cell.Number) {
				t.Fatal("native INSERT full static column differs from original", table, columns[i], got, cell)
			}
		}
		for i, column := range expected.Tables[0].Columns {
			if !strings.HasSuffix(column.Name, "_wire") {
				continue
			}
			index := slices.Index(columns, strings.TrimSuffix(column.Name, "_wire"))
			if index < 0 {
				t.Fatal("original INSERT wire has no static column", column.Name)
			}
			got, cell := values[index], want[i]
			if !got.Valid {
				if cell.Kind != "System.DBNull" {
					t.Fatal("original INSERT NULL wire changed")
				}
				continue
			}
			units := legacy.TextFromString(got.String)
			wire := make([]byte, len(units)*2)
			for j, unit := range units {
				binary.LittleEndian.PutUint16(wire[j*2:], unit)
			}
			if cell.Kind != "System.Byte[]" || strings.ToUpper(hex.EncodeToString(wire)) != cell.Hex {
				t.Fatal("native INSERT independent UTF16 wire differs from original", column.Name)
			}
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("native INSERT produced unexpected rows", rows.Err())
	}
}

type visitInsertNativeIdentity struct {
	Next, Count int64
	Max         sql.NullInt64
}

func visitInsertReadNativeIdentity(t *testing.T, s userVisitTemporary, table string) visitInsertNativeIdentity {
	t.Helper()
	_, key, _ := visitInsertStaticColumns(t, table)
	conn := s.acquire(t)
	defer conn.Close()
	state := visitInsertNativeIdentity{Next: 1}
	if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*),MAX(`"+key+"`) FROM `"+table+"`").Scan(&state.Count, &state.Max); err != nil {
		t.Fatal(err)
	}
	var name, ddl string
	if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table {
		t.Fatal("temporary allocator DDL identity changed", err)
	}
	line := strings.Split(ddl, "\n")
	last := line[len(line)-1]
	match := regexp.MustCompile(`AUTO_INCREMENT=([0-9]+)`).FindStringSubmatch(last)
	if len(match) == 2 {
		next, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		state.Next = next
	} else if last != ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin" {
		t.Fatal("unwitnessed implicit identity DDL rendering", last)
	}
	return state
}

func visitInsertReadDates(t *testing.T, db *sql.DB, table string) map[string]sql.NullString {
	t.Helper()
	_, key, dateColumn := visitInsertStaticColumns(t, table)
	rows, err := db.Query("SELECT `" + key + "`,`" + dateColumn + "` FROM `" + table + "` ORDER BY `" + key + "`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	state := make(map[string]sql.NullString)
	for rows.Next() {
		var id string
		var date sql.NullString
		if err := rows.Scan(&id, &date); err != nil {
			t.Fatal(err)
		}
		state[id] = date
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	return state
}

func TestMySQLWAPVisitInsertOriginalIsolatedBaselines(t *testing.T) {
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newVisitInsertTemporary(t)
			conn := s.acquire(t)
			defer conn.Close()
			if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			stamp := strconv.FormatInt(time.Date(2026, 10, 31, 12, 0, 0, 0, legacy.Shanghai()).Unix(), 10) + ".006667"
			if _, err := conn.ExecContext(context.Background(), "SET timestamp="+stamp); err != nil {
				t.Fatal(err)
			}
			conn.Close()
			bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}}}
			admitted, pending := 0, 0
			for _, c := range readVisitInsertOriginalCases(t) {
				t.Run(c.ID, func(t *testing.T) {
					visitInsertSeedOriginalBefore(t, s, c)
					beforeAll := visitInsertTemporarySnapshot(t, s.db, c.Table)
					beforeIdentity := visitInsertReadNativeIdentity(t, s, c.Table)
					datesBefore := visitInsertReadDates(t, s.db, c.Table)
					before := userVisitClock(t, s.db)
					count, err := bll.UpdateSQL(context.Background(), c.LogicalSQL.Replace("{table}", c.Table))
					after := userVisitClock(t, s.db)
					expected := c.After
					if c.Exception != nil {
						pending++
						if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
							t.Fatal("original error/IDENTITY domain falsely claimed as compatible SQL error or success", c.ID, count, err, c.Exception)
						}
						if !slices.Equal(beforeAll, visitInsertTemporarySnapshot(t, s.db, c.Table)) || beforeIdentity != visitInsertReadNativeIdentity(t, s, c.Table) {
							t.Fatal("pending INSERT mutated complete rows or consumed native identity", c.ID)
						}
						expected = c.Before
					} else {
						admitted++
						if err != nil || c.Affected == nil || count != int64(*c.Affected) {
							t.Fatal("native successful INSERT count differs from original matching baseline", c.ID, count, err, c.Affected)
						}
						state := visitInsertReadNativeIdentity(t, s, c.Table)
						last, e1 := strconv.ParseInt(*c.IdentityAfter.LastValue, 10, 64)
						total, e2 := strconv.ParseInt(c.IdentityAfter.RowCount, 10, 64)
						if e1 != nil || e2 != nil || state.Next != last+1 || state.Count != total || !state.Max.Valid || strconv.FormatInt(state.Max.Int64, 10) != *c.IdentityAfter.MaxID {
							t.Fatal("native successful INSERT allocator differs from original matching baseline", c.ID, state, c.IdentityAfter)
						}
					}
					visitInsertVerifyOriginalStatic(t, s.db, c.Table, expected)
					for id, date := range visitInsertReadDates(t, s.db, c.Table) {
						if c.Exception != nil || !slices.Contains(c.InsertedIDs, id) {
							if date != datesBefore[id] {
								t.Fatal("INSERT changed baseline row date", c.ID, id)
							}
							continue
						}
						if !date.Valid {
							t.Fatal("original default date became NULL", c.ID)
						}
						wall := userVisitWallTime(t, date.String)
						low, high := before, after
						if c.Table == "fcount" {
							var e error
							low, e = legacy.ClassCreatedTime(before)
							if e != nil {
								t.Fatal(e)
							}
							high, e = legacy.ClassCreatedTime(after)
							if e != nil {
								t.Fatal(e)
							}
							if e = userVisitStoredDate(date.String); e != nil {
								t.Fatal(e)
							}
						} else if wall.Nanosecond()%10000000 != 0 && wall.Nanosecond()%10000000 != 3000000 && wall.Nanosecond()%10000000 != 7000000 {
							t.Fatal("log DATETIME is not on original 0/3/7ms storage grid", date)
						}
						if wall.Before(low) || wall.After(high) {
							t.Fatal("native INSERT default date outside database clock envelope", c.ID, date, low, high)
						}
					}
				})
			}
			if admitted != 43 || pending != 16 {
				t.Fatal("original INSERT independent admission accounting changed", admitted, pending)
			}
			t.Logf("isolated matching original-before baselines: 59 cases, %d successful INSERT comparisons, %d explicit pending original error/allocator domains; complete static rows/wires/defaults/date envelopes/identity checked; NOT full 59-case allocator-sequence equivalence", admitted, pending)
		})
	}
}

func TestMySQLWAPVisitInsertPendingIdentityDifferenceIsExplicit(t *testing.T) {
	s := newVisitInsertTemporary(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}}}
	cases := readVisitInsertOriginalCases(t)
	for _, failureID := range []string{"fcount-fuser-overflow", "wap_log-oper_nickname-overflow"} {
		var failure, next *visitInsertOriginalCase
		for i := range cases {
			if cases[i].ID == failureID {
				failure = &cases[i]
			}
			if cases[i].PreviousCaseID == failureID && cases[i].Exception == nil {
				next = &cases[i]
			}
		}
		if failure == nil || next == nil {
			t.Fatal("original data error then next success sequence witness absent")
		}
		visitInsertSeedOriginalBefore(t, s, *failure)
		beforeAll := visitInsertTemporarySnapshot(t, s.db, failure.Table)
		beforeIdentity := visitInsertReadNativeIdentity(t, s, failure.Table)
		if count, err := bll.UpdateSQL(context.Background(), failure.LogicalSQL.Replace("{table}", failure.Table)); count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unsupported original allocator error was not clearly pending", count, err)
		}
		if !slices.Equal(beforeAll, visitInsertTemporarySnapshot(t, s.db, failure.Table)) || beforeIdentity != visitInsertReadNativeIdentity(t, s, failure.Table) {
			t.Fatal("pending error unexpectedly reserved identity or changed rows")
		}
		// Deliberately do not DELETE/ALTER/reseed between the two calls: the
		// missing original error reservation must remain visible in the next ID.
		if count, err := bll.UpdateSQL(context.Background(), next.LogicalSQL.Replace("{table}", next.Table)); count != 1 || err != nil {
			t.Fatal("next successful INSERT failed", count, err)
		}
		state := visitInsertReadNativeIdentity(t, s, failure.Table)
		original, e := strconv.ParseInt(next.InsertedIDs[0], 10, 64)
		if e != nil {
			t.Fatal(e)
		}
		if !state.Max.Valid || state.Max.Int64 != beforeIdentity.Next || original != state.Max.Int64+1 {
			t.Fatal("pending allocator discrepancy was hidden or changed", state, beforeIdentity, next.InsertedIDs)
		}
		t.Logf("explicit unresolved allocator domain: %s original failed INSERT consumes identity=%s, next original=%d; native pending refuses before DML and next=%d (difference 1); no allocator reset between calls", failure.Table, *failure.IdentityAfter.LastValue, original, state.Max.Int64)
	}
}

func TestMySQLWAPVisitInsertIdentityProfileRefusesDML(t *testing.T) {
	s := newVisitInsertTemporary(t)
	connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
	for _, target := range []struct{ table, source string }{{"fcount", visitInsertFcountOriginal}, {"wap_log", visitInsertLogOriginal}} {
		for _, profile := range [][2]int64{{2, 1}, {1, 2}} {
			before := visitInsertTemporarySnapshot(t, s.db, target.table)
			identity := visitInsertReadNativeIdentity(t, s, target.table)
			conn := s.acquire(t)
			if _, err := conn.ExecContext(context.Background(), "SET SESSION auto_increment_increment=?,auto_increment_offset=?", profile[0], profile[1]); err != nil {
				conn.Close()
				t.Fatal(err)
			}
			conn.Close()
			count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(target.source))
			if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unproved native allocator profile permitted INSERT", target.table, profile, count, err)
			}
			if !slices.Equal(before, visitInsertTemporarySnapshot(t, s.db, target.table)) || identity != visitInsertReadNativeIdentity(t, s, target.table) {
				t.Fatal("allocator profile refusal changed complete rows or consumed ID", target.table, profile)
			}
			conn = s.acquire(t)
			if _, err := conn.ExecContext(context.Background(), "SET SESSION auto_increment_increment=1,auto_increment_offset=1"); err != nil {
				conn.Close()
				t.Fatal(err)
			}
			conn.Close()
		}
	}
	t.Log("actual native fcount/log identity increment or offset other than 1 refused before INSERT; complete rows and next identity unchanged")
}
