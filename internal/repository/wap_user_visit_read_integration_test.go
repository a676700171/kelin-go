package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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

func openUserVisitReplay(t *testing.T, temporary bool) *sql.DB {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || temporary && os.Getenv("KELIN_TEST_USER_VISIT_FIXTURES") != "1" {
		t.Skip("requires managed MySQL; temporary user visit fixtures need explicit opt-in")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("user visit replay restricted to managed development database")
	}
	if temporary {
		cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	}
	db, err := database.OpenLegacyCommandPool(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	t.Cleanup(func() { _ = db.Close() })
	var principal, zone string
	if err := db.QueryRow("SELECT CURRENT_USER(),@@session.time_zone").Scan(&principal, &zone); err != nil {
		t.Fatal(err)
	}
	want := "kelin@localhost"
	if temporary {
		want = "root@localhost"
	}
	if principal != want || zone != "+08:00" {
		t.Fatal("unexpected user visit principal/database clock zone", principal, zone)
	}
	return db
}

func userVisitSnapshot(t *testing.T, db *sql.DB) ([]byte, map[string]string) {
	t.Helper()
	state := make(map[string][][]sql.NullString)
	ddl := make(map[string]string)
	for _, table := range []string{"user", "fcount"} {
		key := "userid"
		if table == "fcount" {
			key = "fid"
		}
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
			v := make([]sql.NullString, len(columns))
			dest := make([]any, len(v))
			for i := range v {
				dest[i] = &v[i]
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			state[table] = append(state[table], v)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
		var name, create string
		if err := db.QueryRow("SHOW CREATE TABLE `kelin`.`"+table+"`").Scan(&name, &create); err != nil || name != table {
			t.Fatal("unexpected source DDL identity", err)
		}
		ddl[table] = create
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return raw, ddl
}

type userVisitTemporary struct {
	db      *sql.DB
	session uint64
}

func newUserVisitTemporary(t *testing.T) userVisitTemporary {
	t.Helper()
	db := openUserVisitReplay(t, true)
	return newUserVisitTemporaryWithDB(t, db)
}

func newUserVisitTemporaryWithDB(t *testing.T, db *sql.DB) userVisitTemporary {
	t.Helper()
	before, ddl := userVisitSnapshot(t, db)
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
				t.Error("temporary user visit cleanup failed", err)
			}
		}
		if _, err := conn.ExecContext(context.Background(), "SET timestamp=0"); err != nil {
			t.Error("temporary clock reset failed", err)
		}
		conn.Close()
		if after, d := userVisitSnapshot(t, db); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("original user/fcount rows or DDL changed")
		}
	})
	for _, table := range []string{"user", "fcount"} {
		if !strings.HasPrefix(ddl[table], "CREATE TABLE `"+table+"` (") {
			t.Fatal("unexpected temporary DDL target")
		}
		if _, err := conn.ExecContext(context.Background(), strings.Replace(ddl[table], "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)); err != nil {
			t.Fatal(err)
		}
		created = append(created, table)
	}
	return s
}

func (s userVisitTemporary) acquire(t *testing.T) *sql.Conn {
	t.Helper()
	conn, err := s.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var id uint64
	if err := conn.QueryRowContext(context.Background(), "SELECT CONNECTION_ID()").Scan(&id); err != nil || id != s.session {
		conn.Close()
		t.Fatal("temporary user visit session lost; refusing DML", err)
	}
	return conn
}

func (s userVisitTemporary) replace(t *testing.T, ip, date any) {
	t.Helper()
	conn := s.acquire(t)
	defer conn.Close()
	for _, query := range []string{"DELETE FROM `user`", "DELETE FROM `fcount`"} {
		if _, err := conn.ExecContext(context.Background(), query); err != nil {
			t.Fatal(err)
		}
	}
	// All fixture date columns are explicit. Omitted MySQL defaults are NOT
	// evidence of original nullable SMALLDATETIME storage/default equivalence.
	if _, err := conn.ExecContext(context.Background(), "INSERT INTO `user` (`userid`,`siteid`,`nickname`,`password`,`LastLoginTime`,`RegTime`) VALUES(8,7,'','',?,NULL)", date); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(context.Background(), "INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`ftime`) VALUES(1,7,8,?,?)", ip, date); err != nil {
		t.Fatal(err)
	}
}

func userVisitOriginalDate(t *testing.T, c counterSQLCell) any {
	t.Helper()
	if c.Kind == "System.DBNull" {
		return nil
	}
	if c.Kind != "System.DateTime" || c.DateKind != "Unspecified" {
		t.Fatal("unexpected original visit date kind")
	}
	seconds := c.Ticks/10000000 - 62135596800
	nanos := c.Ticks % 10000000 * 100
	return time.Unix(seconds, nanos).UTC().Format("2006-01-02 15:04:05.000000")
}

func userVisitWallTime(t *testing.T, text string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05.999999999", strings.ReplaceAll(text, "T", " "), legacy.Shanghai())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func userVisitClock(t *testing.T, db *sql.DB) time.Time {
	t.Helper()
	var wall string
	query := "SELECT DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s.%f')"
	if err := db.QueryRow(query).Scan(&wall); err != nil {
		t.Fatal(err)
	}
	return userVisitWallTime(t, wall)
}

func TestMySQLWAPUserVisitOriginalLoginAndCurrentDates(t *testing.T) {
	db := openUserVisitReplay(t, false)
	f := readUserVisitSQLFixture(t)
	before, ddl := userVisitSnapshot(t, db)
	t.Cleanup(func() {
		if after, d := userVisitSnapshot(t, db); !slices.Equal(before, after) || !reflect.DeepEqual(ddl, d) {
			t.Error("read-only visit queries changed original user/fcount data/schema")
		}
	})
	runtime := NewWAPBLLRuntimeWithCommands(Users{}, db, nil)
	bll, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range f.SourceLogin {
		c := tc.Capture
		if c.Dataset == nil || len(c.Dataset.Tables) != 1 {
			t.Fatal("original source login projection absent")
		}
		got, err := bll.IsLogin(context.Background(), c.Site, c.User, c.IP)
		if err != nil || got != (len(c.Dataset.Tables[0].Rows) > 0) {
			t.Fatal("original login outcome differs on current rows", tc.SourceFID.Number, got, err)
		}
	}
	exact, pending, drift := 0, 0, 0
	for i, query := range []string{"SELECT siteid,userid,NULL AS fip,LastLoginTime FROM `user` ORDER BY userid", "SELECT fuserid,userid,fip,ftime FROM `fcount` ORDER BY fid"} {
		rows, err := db.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		var current [][4]sql.NullString
		for rows.Next() {
			var v [4]sql.NullString
			if err := rows.Scan(&v[0], &v[1], &v[2], &v[3]); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			current = append(current, v)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
		unit := "n"
		originalRows := f.SourceBefore.Tables[1].Rows
		if i == 1 {
			unit, originalRows = "ss", f.SourceBefore.Tables[0].Rows
		}
		for j, v := range current {
			var ip legacy.Text
			if v[2].Valid {
				ip = legacy.TextFromString(v[2].String)
			}
			low := userVisitClock(t, db)
			got, err := bll.UserActionTime(context.Background(), legacy.TextFromString(v[0].String), legacy.TextFromString(v[1].String), ip, legacy.TextFromString(unit))
			high := userVisitClock(t, db)
			if j >= len(originalRows) || userVisitOriginalDate(t, originalRows[j][len(originalRows[j])-1]) != v[3].String+".000000" {
				drift++
			}
			if v[3].Valid && userVisitStoredDate(v[3].String) != nil {
				pending++
				if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("current non-SMALLDATETIME storage not pending", err)
				}
				continue
			}
			if !v[3].Valid {
				if !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatal("current NULL date did not reach original Parse(empty)", err)
				}
			} else {
				start := userVisitWallTime(t, v[3].String)
				lo, hi := low.Unix()-start.Unix(), high.Unix()-start.Unix()
				if unit == "n" {
					lo, hi = low.Unix()/60-start.Unix()/60, high.Unix()/60-start.Unix()/60
				}
				if err != nil || got < lo || got > hi {
					t.Fatal("native elapsed result outside independently sampled DB clock boundaries", unit, got, lo, hi, err)
				}
			}
			exact++
		}
	}
	if exact != 3 || pending != 2 || drift != 2 {
		t.Fatal("current drift accounting changed; preserve and inspect", exact, pending, drift)
	}
	t.Logf("application principal: 12 original isLogin outcomes; %d current n/ss clock envelopes, %d explicit storage pending, %d source-date/extra-row drift; full rows and DDL unchanged", exact, pending, drift)
}

func TestMySQLWAPUserVisitTemporaryASCIIComparison(t *testing.T) {
	s := newUserVisitTemporary(t)
	f := readUserVisitSQLFixture(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db}}}
	admitted, pending := 0, 0
	var last legacy.Text
	haveLast := false
	for _, tc := range f.Comparison {
		if len(tc.Stored) > 200 {
			pending++
			continue
		}
		if !haveLast || !slices.Equal(last, tc.Stored) || (last == nil) != (tc.Stored == nil) {
			var stored any
			if tc.Stored != nil {
				stored = tc.Stored.String()
			}
			s.replace(t, stored, nil)
			last, haveLast = tc.Stored, true
		}
		got, err := bll.IsLogin(context.Background(), legacy.TextFromString("7"), legacy.TextFromString("8"), tc.Requested)
		want := tc.Capture.Dataset.Tables[0].Rows[0][0].Number == "1"
		if err != nil || got != want {
			t.Fatal("real native ASCII comparison differs from original", admitted, got, want, err)
		}
		admitted++
	}
	if admitted != 9504 || pending != 297 {
		t.Fatal("real ASCII comparison admission changed", admitted, pending)
	}
	s.replace(t, "127.0.0.1", nil)
	conn := s.acquire(t)
	if _, err := conn.ExecContext(context.Background(), "INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`ftime`) VALUES(2,7,8,?,NULL)", "\u2603"); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	conn.Close()
	source, params := userVisitReadTestParams("login", legacy.TextFromString("7"), legacy.TextFromString("8"), legacy.TextFromString("127.0.0.1"))
	data, err := (&WAPBLLConnection{CommandDB: s.db}).QueryWAPUserVisit(context.Background(), 1, source, params)
	if err != nil || len(data.Tables.Values[0].Rows.Values) != 1 || data.Tables.Values[0].Rows.Values[0].Cells != nil {
		t.Fatal("known login plus unknown comparison candidate invented a TOP fid winner", err)
	}
	t.Log("9504 exact real MySQL/native BLL ASCII comparisons, 297 illegal stored lengths excluded; temporary copies removed; no original writes")
}

func userVisitDateDiffEndpoints(t *testing.T, c userVisitSQLDateDiff) (any, any) {
	t.Helper()
	if c.Dataset != nil && len(c.Dataset.Tables) == 1 && len(c.Dataset.Tables[0].Rows) == 1 && len(c.Dataset.Tables[0].Rows[0]) == 3 {
		row := c.Dataset.Tables[0].Rows[0]
		return userVisitOriginalDate(t, row[0]), userVisitOriginalDate(t, row[1])
	}
	if c.Offset != "" {
		offset, err := strconv.ParseInt(c.Offset, 10, 64)
		if err != nil || offset != math.MinInt32 && offset != math.MaxInt32 || c.Extra < -1 || c.Extra > 1 {
			t.Fatal("original boundary fixture shape changed")
		}
		base, scale := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), int64(1)
		if c.Unit == "n" {
			base, scale = time.Date(5900, 1, 1, 0, 0, 0, 0, time.UTC), 60
		}
		end := time.Unix(base.Unix()+(offset+c.Extra)*scale, 0).UTC()
		return base.Format("2006-01-02 15:04:05.000000"), end.Format("2006-01-02 15:04:05.000000")
	}
	var start, end any
	if c.Start != nil {
		start = strings.ReplaceAll(*c.Start, "T", " ")
	}
	if c.End != nil {
		end = strings.ReplaceAll(*c.End, "T", " ")
	}
	return start, end
}

func TestMySQLWAPUserVisitFixedDateDiffExpressions(t *testing.T) {
	db := openUserVisitReplay(t, false)
	f := readUserVisitSQLFixture(t)
	success, overflow, nulls, nativeDomain := 0, 0, 0, 0
	for i, c := range f.Datediff {
		start, end := userVisitDateDiffEndpoints(t, c)
		date := visitDateTimeClockSQL("start_time")
		if c.StartType == "smalldatetime" {
			date = visitSmallClockSQL("start_time")
			nativeDomain++
		}
		startBucket, endBucket, unit := "DATE_FORMAT("+date+",'%Y-%m-%d %H:%i:00')", visitMinuteClockSQL("end_time"), "MINUTE"
		if c.Unit == "ss" {
			startBucket, endBucket, unit = "DATE_FORMAT("+date+",'%Y-%m-%d %H:%i:%s')", "DATE_FORMAT("+visitDateTimeClockSQL("end_time")+",'%Y-%m-%d %H:%i:%s')", "SECOND"
		}
		query := "SELECT TIMESTAMPDIFF(" + unit + "," + startBucket + "," + endBucket + ") FROM (SELECT CAST(? AS DATETIME(6)) AS start_time,CAST(? AS DATETIME(6)) AS end_time) c"
		var got sql.NullInt64
		if err := db.QueryRow(query, start, end).Scan(&got); err != nil {
			t.Fatal("fixed endpoint query failed", i, err)
		}
		if string(c.Exception) != "null" && len(c.Exception) > 0 {
			var e struct {
				SQLNumber int `json:"sql_number"`
			}
			if err := json.Unmarshal(c.Exception, &e); err != nil || e.SQLNumber != 535 || !got.Valid || got.Int64 >= math.MinInt32 && got.Int64 <= math.MaxInt32 {
				t.Fatal("original SQL535 boundary differs", i, got)
			}
			overflow++
			continue
		}
		row := c.Dataset.Tables[0].Rows[0]
		want := row[len(row)-1]
		if want.Kind == "System.DBNull" {
			if got.Valid || !strings.Contains(string(c.ParseException), "System.FormatException") {
				t.Fatal("original NULL/Format boundary differs", i)
			}
			nulls++
		} else if want.Kind != "System.Int32" || !got.Valid || strconv.FormatInt(got.Int64, 10) != want.Number {
			t.Fatal("original fixed signed DATEDIFF differs", i, got, want.Number)
		}
		success++
	}
	if success != 551 || overflow != 55 || nulls != 92 || nativeDomain != 288 {
		t.Fatal("fixed endpoint evidence accounting changed", success, overflow, nulls, nativeDomain)
	}
	t.Log("606 real MySQL fixed endpoint expressions: 551 exact (92 NULL/Format), 55 original SQL535-range results; 288 source SMALLDATETIME-domain cases; other datetime diagnostics are not native storage admission")
}

func TestMySQLWAPUserVisitTemporaryNativeDatesAndTOP(t *testing.T) {
	s := newUserVisitTemporary(t)
	f := readUserVisitSQLFixture(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db}}}
	count, overflow, nulls := 0, 0, 0
	for i, c := range f.Datediff {
		if c.StartType != "smalldatetime" || c.End == nil {
			continue
		}
		clock := userVisitWallTime(t, *c.End)
		if clock.Year() < 1971 || clock.Year() >= 2038 {
			continue
		}
		start, _ := userVisitDateDiffEndpoints(t, c)
		if start != nil {
			// SQL535 captures have no cast cells. Use the same witnessed storage
			// cast expression for their input, then enforce the native domain.
			var cast string
			query := "SELECT DATE_FORMAT(" + visitSmallClockSQL("wall") + ",'%Y-%m-%d %H:%i:%s') FROM (SELECT CAST(? AS DATETIME(6)) wall) c"
			if err := s.db.QueryRow(query, start).Scan(&cast); err != nil || userVisitStoredDate(cast) != nil {
				t.Fatal("fixture SMALLDATETIME cast failed", i, err)
			}
			start = cast
		}
		s.replace(t, "127.0.0.1", start)
		conn := s.acquire(t)
		timestamp := fmt.Sprintf("%d.%06d", clock.Unix(), clock.Nanosecond()/1000)
		if _, err := conn.ExecContext(context.Background(), "SET timestamp=CAST(? AS DECIMAL(20,6))", timestamp); err != nil {
			conn.Close()
			t.Fatal(err)
		}
		var wall string
		if err := conn.QueryRowContext(context.Background(), "SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')").Scan(&wall); err != nil || wall != clock.Format("2006-01-02 15:04:05.000000") {
			conn.Close()
			t.Fatal("fixed session clock not exact", wall, timestamp, err)
		}
		conn.Close()
		got, err := bll.UserActionTime(context.Background(), legacy.TextFromString("7\x00"), legacy.TextFromString("+008"), legacy.TextFromString("127.0.0.1 "), legacy.TextFromString(c.Unit))
		if string(c.Exception) != "null" && len(c.Exception) > 0 {
			var e *WAPUserVisitDateDiffOverflow
			if !errors.As(err, &e) || e.SQLNumber() != 535 {
				t.Fatal("native DATEDIFF did not fail original SQL535", i, err)
			}
			overflow++
		} else {
			row := c.Dataset.Tables[0].Rows[0]
			want := row[len(row)-1]
			if want.Kind == "System.DBNull" {
				if !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatal("native NULL did not reach Format", i, err)
				}
				nulls++
			} else if err != nil || strconv.FormatInt(got, 10) != want.Number {
				t.Fatal("native fixed SMALLDATETIME result differs", i, got, want.Number, err)
			}
		}
		count++
	}
	if count != 216 || nulls != 18 || overflow != 9 {
		t.Fatal("native storage fixture accounting changed", count, nulls, overflow)
	}
	for _, dates := range [][2]any{{nil, "2020-01-01 00:00:00"}, {"1900-01-01 00:00:00", "2020-01-01 00:00:00"}, {"2020-01-01 00:00:00", "1900-01-01 00:00:00"}, {"2020-01-01 00:00:00", "2020-01-01 00:00:00"}} {
		s.replace(t, "127.0.0.1", dates[0])
		conn := s.acquire(t)
		if _, err := conn.ExecContext(context.Background(), "INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`ftime`) VALUES(2,7,8,'127.0.0.1 ',?)", dates[1]); err != nil {
			conn.Close()
			t.Fatal(err)
		}
		conn.Close()
		if got, err := bll.IsLogin(context.Background(), legacy.TextFromString("7"), legacy.TextFromString("8"), legacy.TextFromString("127.0.0.1")); !got || err != nil {
			t.Fatal("TOP count did not prove true without a fid winner", err)
		}
		if _, err := bll.UserActionTime(context.Background(), legacy.TextFromString("7"), legacy.TextFromString("8"), legacy.TextFromString("127.0.0.1"), legacy.TextFromString("ss")); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproven TOP chose normal/NULL/overflow row", err)
		}
	}
	t.Log("216 native BLL/saved DAL/typed MySQL fixed-date calls: 18 original NULL/Format, 9 SQL535; duplicate TOP normal/NULL/overflow stays pending; temporary tables/clock removed, full original rows/DDL unchanged")
}
