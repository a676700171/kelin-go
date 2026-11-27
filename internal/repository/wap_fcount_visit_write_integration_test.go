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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func fcountVisitWriteSnapshotAll(t *testing.T, db *sql.DB) []byte {
	t.Helper()
	rows, err := db.Query("SELECT * FROM `fcount` ORDER BY `fid`")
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
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestMySQLWAPFcountVisitWriteUnknownComparisonAtomicDiagnostic(t *testing.T) {
	s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
	// This is a MySQL mechanism probe, not an original-server equivalence
	// fixture. A CASE must throw before committing any partially visited rows.
	const query = "UPDATE `fcount` SET `nickname`='changed',`classname`='changed',`ftime`=CURRENT_TIMESTAMP WHERE CASE WHEN `fuserid`=7 AND `userid`=8 THEN CASE WHEN `fip` IS NULL THEN 0 WHEN LENGTH(`fip`)<>CHAR_LENGTH(`fip`) THEN JSON_EXTRACT(CONCAT(`fip`,'!'),'$') ELSE BINARY LOWER(RTRIM(`fip`))=BINARY 'abc' END ELSE 0 END"
	for _, unknownFirst := range []bool{false, true} {
		conn := s.acquire(t)
		if _, err := conn.ExecContext(context.Background(), "DELETE FROM `fcount`"); err != nil {
			t.Fatal(err)
		}
		ips := []string{"abc", "\u4e2d"}
		if unknownFirst {
			slices.Reverse(ips)
		}
		for i, ip := range ips {
			if _, err := conn.ExecContext(context.Background(), "INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`nickname`,`classname`,`ftime`,`SubMoneyFlag`) VALUES(?,7,8,?,'old','old','2000-01-01 00:00:00',73)", i+1, ip); err != nil {
				t.Fatal(err)
			}
		}
		conn.Close()
		before := fcountVisitWriteSnapshotAll(t, s.db)
		conn = s.acquire(t)
		_, err := conn.ExecContext(context.Background(), query)
		conn.Close()
		var sqlErr *mysql.MySQLError
		if !errors.As(err, &sqlErr) || sqlErr.Number != 3141 {
			t.Fatal("invalid JSON did not fail the UPDATE statement", unknownFirst, err)
		}
		if !slices.Equal(before, fcountVisitWriteSnapshotAll(t, s.db)) {
			t.Fatal("unknown comparison domain partially changed complete rows/dates", unknownFirst)
		}
		t.Logf("unknown first=%t: MySQL 3141; complete temporary rows and dates unchanged", unknownFirst)
	}
	conn := s.acquire(t)
	if _, err := conn.ExecContext(context.Background(), "UPDATE `fcount` SET `fuserid`=9 WHERE `fip`<> 'abc'"); err != nil {
		t.Fatal(err)
	}
	result, err := conn.ExecContext(context.Background(), query)
	conn.Close()
	if err != nil {
		t.Fatal("unknown row outside numeric scope evaluated invalid JSON", err)
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		t.Fatal("scope-bound CASE failed to update the known row", count, err)
	}
	t.Log("unknown comparison outside numeric scope was not evaluated; known row affected=1")
}

func fcountVisitWriteReplaceControlled(t *testing.T, s userVisitTemporary, ips []string) {
	t.Helper()
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "DELETE FROM `fcount`"); err != nil {
		t.Fatal(err)
	}
	for i, ip := range ips {
		if _, err := conn.ExecContext(context.Background(), "INSERT INTO `fcount` (`fid`,`fyear`,`fmonth`,`fweek`,`fday`,`fhour`,`fip`,`fwindows`,`fsystem`,`furl`,`ftime`,`fweeknum`,`fuserid`,`fuser`,`userid`,`nickname`,`classid`,`classname`,`SubMoneyFlag`,`HangBiaoShi`) VALUES(?,'1999','12','52','31','23',?,'window-marker','system-marker','url-marker','2000-01-01 00:00:00','5',7,'site-marker',8,'old-nickname',5,'old-class','money-marker',6)", i+1, ip); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMySQLWAPFcountVisitWritePendingDomainsPreserveAllRows(t *testing.T) {
	s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
	connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
	for _, unknown := range []string{"\u4e2d", "abc/1", "abc\t", "abc\x00"} {
		for _, unknownFirst := range []bool{false, true} {
			ips := []string{"abc::1", unknown}
			if unknownFirst {
				slices.Reverse(ips)
			}
			fcountVisitWriteReplaceControlled(t, s, ips)
			before := fcountVisitWriteSnapshotAll(t, s.db)
			count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal))
			if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unproved comparison domain became partial/successful original Visit write", unknown, unknownFirst, count, err)
			}
			if !slices.Equal(before, fcountVisitWriteSnapshotAll(t, s.db)) {
				t.Fatal("pending comparison changed rows/ftime/non-target fields", unknown, unknownFirst)
			}
		}
	}
	fcountVisitWriteReplaceControlled(t, s, []string{"abc::1"})
	before := fcountVisitWriteSnapshotAll(t, s.db)
	connection.userVisitWriteFoundRows = false
	if count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("unproved foundRows connector wrote the temporary fixture", count, err)
	}
	if !slices.Equal(before, fcountVisitWriteSnapshotAll(t, s.db)) {
		t.Fatal("foundRows guard refusal mutated temporary fixture")
	}
	t.Log("native CASE refused four unproved IP domains in both row orders without any row/date/other-field mutation; foundRows refusal also preserved all fields")
}

func TestMySQLWAPFcountVisitWriteUnknownOutsideNumericScopeShortCircuits(t *testing.T) {
	s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
	connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
	for _, scope := range [][2]any{{9, 8}, {7, 9}, {nil, 8}, {7, nil}} {
		fcountVisitWriteReplaceControlled(t, s, []string{"abc::1", "\u4e2d"})
		conn := s.acquire(t)
		if _, err := conn.ExecContext(context.Background(), "UPDATE `fcount` SET `fuserid`=?,`userid`=? WHERE `fid`=2", scope[0], scope[1]); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		var before [][]sql.NullString
		if err := json.Unmarshal(fcountVisitWriteSnapshotAll(t, s.db), &before); err != nil {
			t.Fatal(err)
		}
		count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal))
		if count != 1 || err != nil {
			t.Fatal("unproved IP outside numeric scope evaluated invalid JSON", scope, count, err)
		}
		var after [][]sql.NullString
		if err := json.Unmarshal(fcountVisitWriteSnapshotAll(t, s.db), &after); err != nil {
			t.Fatal(err)
		}
		if len(before) != 2 || len(after) != 2 || len(before[0]) != 20 || !slices.Equal(before[1], after[1]) {
			t.Fatal("unknown non-target row changed complete fields/dates", scope)
		}
		for i, value := range before[0] {
			if slices.Contains([]int{10, 14, 15, 16, 17}, i) {
				continue
			}
			if value != after[0][i] {
				t.Fatal("single original shape changed another target-row column", scope, i)
			}
		}
	}
	t.Log("native original-shape CASE short-circuited unknown IP for mismatched or NULL site/user scope; complete non-target row/date and non-assigned target fields unchanged")
}

func TestMySQLWAPFcountVisitWriteChangedTemporaryDDLRefusesDML(t *testing.T) {
	s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
	fcountVisitWriteReplaceControlled(t, s, []string{"abc::1"})
	conn := s.acquire(t)
	var table, ddl string
	if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `fcount`").Scan(&table, &ddl); err != nil || table != "fcount" || !strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `fcount`") || !fcountVisitWriteDDLProven(ddl) {
		t.Fatal("pinned complete temporary fcount DDL not proven", err)
	}
	if _, err := conn.ExecContext(context.Background(), "ALTER TABLE `fcount` MODIFY `nickname` varchar(51) COLLATE utf8mb4_bin DEFAULT NULL"); err != nil {
		t.Fatal("guard fixture temporary-only DDL mutation failed", err)
	}
	conn.Close()
	before := fcountVisitWriteSnapshotAll(t, s.db)
	connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
	if count, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("non-equivalent complete DDL allowed original write", count, err)
	}
	if !slices.Equal(before, fcountVisitWriteSnapshotAll(t, s.db)) {
		t.Fatal("changed DDL guard refusal mutated temporary fixture")
	}
	t.Log("complete temp SHOW CREATE canonicalized into fixed witness; modified width was refused before DML and original source DDL/rows are checked at cleanup")
}

var fcountVisitWriteStaticColumns = []string{"fid", "fyear", "fmonth", "fweek", "fday", "fhour", "fip", "fwindows", "fsystem", "furl", "fweeknum", "fuserid", "fuser", "userid", "nickname", "classid", "classname", "SubMoneyFlag", "HangBiaoShi"}

type fcountVisitWriteOriginalCase struct {
	ID, Group     string
	LogicalSQL    legacy.Text `json:"logical_sql_utf16"`
	Before, After counterSQLDataset
	Affected      *int32
	Exception     *struct {
		Type      string
		SQLNumber *int `json:"sql_number"`
	}
	MatchingFIDs []int64 `json:"matching_fids"`
	Input        struct {
		ClassIDSQL  string      `json:"classid_sql"`
		UserIDSQL   string      `json:"userid_sql"`
		SiteIDSQL   string      `json:"siteid_sql"`
		StoredIP    legacy.Text `json:"stored_ip"`
		RequestedIP legacy.Text `json:"requested_ip"`
		LiveSeed    bool        `json:"live_seed"`
	}
	BeforeDates []struct {
		FID    string
		IsNull bool `json:"is_null"`
	} `json:"ftime_is_null_before"`
}

func readFcountVisitWriteOriginalCases(t *testing.T) []fcountVisitWriteOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_fcount_update.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "3399563A22FF04E622801E4EE1A2982B6DA378FBF7C7D1F3CAB5EA9FCBFA2E7D" {
		t.Fatal("original full-index fcount UPDATE fixture signature changed")
	}
	var fixture struct {
		Cases []fcountVisitWriteOriginalCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 51 {
		t.Fatal("invalid final full-index original fcount UPDATE corpus", err, len(fixture.Cases))
	}
	return fixture.Cases
}

func fcountVisitWriteOriginalValue(t *testing.T, c counterSQLCell) any {
	t.Helper()
	switch c.Kind {
	case "System.DBNull":
		return nil
	case "System.String":
		return c.Text.String()
	case "System.Int64", "System.Int32":
		v, err := strconv.ParseInt(c.Number, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	default:
		t.Fatal("unsupported original fcount storage cell", c.Kind)
		return nil
	}
}

func fcountVisitWriteSeedOriginal(t *testing.T, s userVisitTemporary, c fcountVisitWriteOriginalCase) {
	t.Helper()
	if len(c.Before.Tables) != 1 || len(c.Before.Tables[0].Columns) != 22 {
		t.Fatal("original full static fcount projection absent")
	}
	for i, name := range fcountVisitWriteStaticColumns {
		if c.Before.Tables[0].Columns[i].Name != name {
			t.Fatal("original fcount static projection column order changed", i, name)
		}
	}
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "DELETE FROM `fcount`"); err != nil {
		t.Fatal(err)
	}
	for _, row := range c.Before.Tables[0].Rows {
		if len(row) != 22 {
			t.Fatal("original fcount static row width")
		}
		values := make([]any, 20)
		for i := range fcountVisitWriteStaticColumns {
			values[i] = fcountVisitWriteOriginalValue(t, row[i])
		}
		date := any("2000-01-01 00:00:00")
		id, err := strconv.ParseInt(row[0].Number, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, null := range c.BeforeDates {
			if null.FID == strconv.FormatInt(id, 10) {
				found = true
				if null.IsNull {
					date = nil
				}
				break
			}
		}
		if !found {
			t.Fatal("original date NULL witness missing", id)
		}
		if c.Input.LiveSeed && date != nil {
			var current string
			if err := conn.QueryRowContext(context.Background(), "SELECT "+visitSmallClockSQL("CURRENT_TIMESTAMP(6)")).Scan(&current); err != nil {
				t.Fatal(err)
			}
			date = current
		}
		values[19] = date
		quoted := "`" + strings.Join(fcountVisitWriteStaticColumns, "`,`") + "`,`ftime`"
		if _, err := conn.ExecContext(context.Background(), "INSERT INTO `fcount` ("+quoted+") VALUES("+strings.TrimRight(strings.Repeat("?,", 20), ",")+")", values...); err != nil {
			t.Fatal("original fcount baseline insert failed", c.ID, err)
		}
	}
}

func fcountVisitWriteVerifyOriginalStatic(t *testing.T, db *sql.DB, expected counterSQLDataset) {
	t.Helper()
	if len(expected.Tables) != 1 || len(expected.Tables[0].Columns) != 22 {
		t.Fatal("original full fcount static projection absent")
	}
	quoted := "`" + strings.Join(fcountVisitWriteStaticColumns, "`,`") + "`"
	rows, err := db.Query("SELECT " + quoted + " FROM `fcount` ORDER BY `fid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, want := range expected.Tables[0].Rows {
		if !rows.Next() {
			t.Fatal("native fcount writer lost original row", rows.Err())
		}
		var values [19]sql.NullString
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
				t.Fatalf("native fcount column %s differs from original: got %+v want %+v", fcountVisitWriteStaticColumns[i], got, cell)
			}
		}
		for i, column := range []int{14, 16, 6} {
			cell := want[19+i]
			got := values[column]
			if !got.Valid {
				if cell.Kind != "System.DBNull" {
					t.Fatal("original UTF16 NULL wire changed")
				}
				continue
			}
			units := legacy.TextFromString(got.String)
			wire := make([]byte, len(units)*2)
			for j, unit := range units {
				binary.LittleEndian.PutUint16(wire[j*2:], unit)
			}
			if cell.Kind != "System.Byte[]" || strings.ToUpper(hex.EncodeToString(wire)) != cell.Hex {
				t.Fatal("native stored UTF16 wire differs from original SQL Server bytes", fcountVisitWriteStaticColumns[column], cell.Hex, strings.ToUpper(hex.EncodeToString(wire)))
			}
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("native fcount writer produced extra rows", rows.Err())
	}
}

func fcountVisitWriteDates(t *testing.T, db *sql.DB) map[int64]sql.NullString {
	t.Helper()
	rows, err := db.Query("SELECT `fid`,`ftime` FROM `fcount` ORDER BY `fid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	values := make(map[int64]sql.NullString)
	for rows.Next() {
		var id int64
		var date sql.NullString
		if err := rows.Scan(&id, &date); err != nil {
			t.Fatal(err)
		}
		values[id] = date
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	return values
}

func fcountVisitWriteOriginalPending(c fcountVisitWriteOriginalCase) bool {
	if c.Input.UserIDSQL == "NULL" || c.Input.SiteIDSQL == "NULL" {
		return true
	}
	if c.Group == "raw-syntax-diagnostic" {
		return true
	}
	if c.Group == "classid-assignment" && (c.Input.ClassIDSQL == "9223372036854775808" || c.Input.ClassIDSQL == "-9223372036854775809" || c.Input.ClassIDSQL == "NULL") {
		return true
	}
	if c.Group == "fip-comparison" {
		// This admission policy is fixed independently of the production parser:
		// non-ASCII/fullwidth and tab comparisons are not proved by its ASCII key.
		for _, text := range []legacy.Text{c.Input.StoredIP, c.Input.RequestedIP} {
			for _, unit := range text {
				if unit > 127 || unit == '\t' {
					return true
				}
			}
		}
	}
	return false
}

func TestMySQLWAPFcountVisitWriteFinalOriginalShapes(t *testing.T) {
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) { runFcountVisitWriteFinalOriginalShapes(t, mode) })
	}
}

func runFcountVisitWriteFinalOriginalShapes(t *testing.T, mode string) {
	t.Helper()
	s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
	conn := s.acquire(t)
	if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2026, 10, 31, 12, 0, 0, 0, legacy.Shanghai()).Unix()
	if _, err := conn.ExecContext(context.Background(), "SET timestamp=?", stamp); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}}}
	admitted, pending := 0, 0
	for _, c := range readFcountVisitWriteOriginalCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			fcountVisitWriteSeedOriginal(t, s, c)
			beforeAll := fcountVisitWriteSnapshotAll(t, s.db)
			datesBefore := fcountVisitWriteDates(t, s.db)
			before := userVisitClock(t, s.db)
			count, err := bll.UpdateSQL(context.Background(), c.LogicalSQL.Replace("{table}", "fcount"))
			after := userVisitClock(t, s.db)
			expected := c.After
			pendingCase := fcountVisitWriteOriginalPending(c)
			if pendingCase {
				pending++
				if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("explicit unproved original domain became success/business error", count, err, c.Exception)
				}
				expected = c.Before
			} else {
				admitted++
				if c.Exception != nil {
					var truncation *WAPFcountVisitWriteTruncation
					if c.Exception.Type != "System.Data.SqlClient.SqlException" || c.Exception.SQLNumber == nil || *c.Exception.SQLNumber != 8152 || count != 0 || !errors.As(err, &truncation) || truncation.SQLNumber() != 8152 || truncation.CLRType() != c.Exception.Type {
						t.Fatal("native fcount assignment exception differs from original", count, err, c.Exception)
					}
				} else if err != nil || c.Affected == nil || count != int64(*c.Affected) {
					t.Fatal("native fcount matched count differs from original", count, err, c.Affected)
				}
			}
			if pendingCase || c.Exception != nil {
				if !slices.Equal(beforeAll, fcountVisitWriteSnapshotAll(t, s.db)) {
					t.Fatal("failed/pending original fcount UPDATE changed full rows/dates")
				}
			}
			fcountVisitWriteVerifyOriginalStatic(t, s.db, expected)
			for id, date := range fcountVisitWriteDates(t, s.db) {
				changed := !pendingCase && c.Exception == nil && slices.Contains(c.MatchingFIDs, id)
				if !changed {
					if date != datesBefore[id] {
						t.Fatal("unmatched fcount row date changed", id, date, datesBefore[id])
					}
					continue
				}
				if !date.Valid {
					t.Fatal("matched fcount GETDATE became NULL", id)
				}
				if err := userVisitStoredDate(date.String); err != nil {
					t.Fatal(err)
				}
				low, e := legacy.ClassCreatedTime(before)
				if e != nil {
					t.Fatal(e)
				}
				high, e := legacy.ClassCreatedTime(after)
				if e != nil {
					t.Fatal(e)
				}
				wall := userVisitWallTime(t, date.String)
				if wall.Before(low) || wall.After(high) {
					t.Fatal("native fcount GETDATE outside command clock envelope", id, date, low, high)
				}
			}
		})
	}
	if admitted != 42 || pending != 9 {
		t.Fatal("final original fcount UPDATE corpus/admission accounting changed", admitted, pending)
	}
	t.Logf("final full-index original fcount UPDATE corpus: 51 cases, %d admitted, %d explicit pending; complete static fields + independent UTF16 wires + ftime per-row envelope; persistent original rows/DDL checked at cleanup", admitted, pending)
}
