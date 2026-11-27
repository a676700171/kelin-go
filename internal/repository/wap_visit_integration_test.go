package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func openVisitReplay(t *testing.T, writes bool) Users {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || writes && os.Getenv("KELIN_TEST_VISIT_WRITES") != "1" {
		t.Skip("requires development MySQL and explicit visit replay opt-in")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	// Register closing first so exact fixture cleanup can still use the DB.
	t.Cleanup(func() { db.Close() })
	return Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
}

func TestMySQLVisitClockAgainstOriginal(t *testing.T) {
	r := openVisitReplay(t, false)
	raw, err := os.ReadFile("testdata/csharp_visit_clock.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Input, DateTime, Small string
			Minutes, Seconds       int64
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil || len(oracle.Cases) != 1016 {
		t.Fatal("original SQL clock evidence incomplete", err)
	}
	clock := visitDateTimeClockSQL("wall")
	query := "SELECT DATE_FORMAT(" + clock + ",'%Y-%m-%d %H:%i:%s.%f'),DATE_FORMAT(" + visitSmallClockSQL("wall") + ",'%Y-%m-%d %H:%i:%s'),TIMESTAMPDIFF(MINUTE,'2021-01-01 00:01:00'," + visitMinuteClockSQL("wall") + "),TIMESTAMPDIFF(SECOND,'2021-01-01 00:01:00',DATE_FORMAT(" + clock + ",'%Y-%m-%d %H:%i:%s')) FROM (SELECT CAST(? AS DATETIME(6)) AS wall) AS c"
	for i, c := range oracle.Cases {
		var date, small string
		var minutes, seconds int64
		err = r.DB.QueryRow(query, strings.ReplaceAll(c.Input, "T", " ")).Scan(&date, &small, &minutes, &seconds)
		if err != nil || len(date) < 23 || date[:23] != c.DateTime || small != c.Small || minutes != c.Minutes || seconds != c.Seconds {
			t.Fatalf("clock state %d differs: datetime=%s small=%s n=%d ss=%d err=%v", i, date, small, minutes, seconds, err)
		}
	}
	t.Log("1016 original SQL Server clock/DATEDIFF states matched real MySQL SELECTs; no business writes.")
}

func TestMySQLWAPVisitSequence(t *testing.T) {
	r := openVisitReplay(t, true)
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	cfg, err := config.Load(path)
	if err != nil || os.Getenv("KELIN_TEST_VISIT_FIXTURE_PASSWORD") == "" {
		t.Fatal("requires fixture-only cleanup credential", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_VISIT_FIXTURE_PASSWORD"
	fixtureDB, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fixtureDB.Close() })
	ctx := context.Background()
	const id int64 = -922334410000000001
	const vid int64 = -922334410000000002
	const name = "__codex_visit__"
	const ip = "__cv_ip__"
	var collision int
	queries := []struct {
		query string
		args  []any
	}{
		{"SELECT COUNT(*) FROM `user` WHERE userid=? OR BINARY username=?", []any{id, name}},
		{"SELECT COUNT(*) FROM vcount WHERE vid=? OR BINARY vuser=?", []any{vid, name}},
		{"SELECT COUNT(*) FROM fcount WHERE userid=? OR BINARY fip LIKE ?", []any{id, ip + "%"}},
		{"SELECT COUNT(*) FROM wap_log WHERE oper_userid=? OR BINARY oper_nickname=?", []any{id, name}},
	}
	for _, q := range queries {
		if err := r.DB.QueryRow(q.query, q.args...).Scan(&collision); err != nil || collision != 0 {
			t.Fatal("reserved replay collision; no fixture writes", collision, err)
		}
	}
	// The session-only frozen clock keeps time boundaries reproducible. It does
	// not change the host clock, Air's connection, or other browser requests.
	now := time.Date(2026, 10, 30, 12, 34, 29, 999000000, legacy.Shanghai())
	if _, err := r.DB.Exec("SET timestamp=?", float64(now.Unix())+float64(now.Nanosecond())/1e9); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.DB.Exec("SET timestamp=0") })
	t.Cleanup(func() {
		clean := true
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{"DELETE FROM wap_log WHERE oper_userid=? AND BINARY oper_nickname=?", []any{id, name}},
			{"DELETE FROM fcount WHERE userid=? AND fuserid=1000 AND BINARY fip IN (?,?,?)", []any{id, ip, ip + "_missing", ip + "_overflow"}},
			{"DELETE FROM vcount WHERE vid=? AND BINARY vuser=?", []any{vid, name}},
			{"DELETE FROM `user` WHERE userid=? AND siteid=1000 AND BINARY username=? AND password='' AND managerlvl='02'", []any{id, name}},
		} {
			if _, err := fixtureDB.Exec(q.sql, q.args...); err != nil {
				clean = false
				t.Error("exact visit fixture cleanup failed", err)
			}
		}
		for _, q := range queries {
			if err := r.DB.QueryRow(q.query, q.args...).Scan(&collision); err != nil || collision != 0 {
				clean = false
				t.Error("visit fixture remains", collision, err)
			}
		}
		if clean {
			t.Log("Exact user/counter/fcount/log fixture cleanup verified; no original row or identity was reset.")
		}
	})
	// This temporary data row has an empty password, no SID and no admin role; it
	// is never exposed as a replacement/login account and is precisely removed.
	if _, err := fixtureDB.Exec("INSERT INTO `user`(userid,siteid,username,nickname,password,managerlvl,LastLoginTime,LoginTimes,expr) VALUES (?,1000,?,?,'','02','2026-10-30 12:29:00',10,20)", id, name, name); err != nil {
		t.Fatal(err)
	}
	if _, err := fixtureDB.Exec("INSERT INTO vcount(vid,vuser,vtoday,vyestaday,vtotal,vdate,vmonth,vnowmonth,vpremonth,vyear,vnowyear,vweek,vweeknum,vip) VALUES (?,?,9,8,100,'2026-10-29 00:00:00','old',13,2,'old',17,2,'old','old')", vid, name); err != nil {
		t.Fatal(err)
	}
	input := legacy.WAPVisitInput{Action: "进入后台管理!", UA: "agent", SiteID: "1000", UserID: strconv.FormatInt(id, 10), ClassID: "7", Owner: name, Nickname: name, IP: ip, LevelRegular: "0|1|2|3|4|5|6|7|8|9|3"}
	if err := r.RecordWAPVisit(ctx, input, now, "referer"); err != nil {
		t.Fatal("new real visit failed", err)
	}
	var today, total, month, year, week, totalIP int64
	var previousMonth int64
	if err := r.DB.QueryRow("SELECT vtoday,vtotal,vnowmonth,vnowyear,vweek,vtotal1,vpremonth FROM vcount WHERE vid=?", vid).Scan(&today, &total, &month, &year, &week, &totalIP, &previousMonth); err != nil || today != 1 || total != 101 || month != 1 || year != 1 || week != 1 || totalIP != 1 || previousMonth != 13 {
		t.Fatal("new visit counter differs", today, total, month, year, week, totalIP, previousMonth, err)
	}
	var logins, exp int64
	var last string
	if err := r.DB.QueryRow("SELECT LoginTimes,expr,LastLoginTime FROM `user` WHERE userid=?", id).Scan(&logins, &exp, &last); err != nil || logins != 110 || exp != 20 || last != "2026-10-30 12:35:00" {
		t.Fatal("new visit member update differs", logins, exp, last, err)
	}
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM wap_log WHERE oper_userid=?", id).Scan(&collision); err != nil || collision != 0 {
		t.Fatal("new visit wrongly wrote a log", collision, err)
	}
	if _, err := r.DB.Exec("UPDATE `user` SET LastLoginTime='2026-10-30 12:29:00' WHERE userid=?", id); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DB.Exec("UPDATE fcount SET SubMoneyFlag='CPASS7,ADMPASS,' WHERE userid=? AND BINARY fip=?", id, ip); err != nil {
		t.Fatal(err)
	}
	input.Action = "保存'栏目"
	if err := r.RecordWAPVisit(ctx, input, now, ""); err != nil {
		t.Fatal("existing real visit failed", err)
	}
	if err := r.DB.QueryRow("SELECT LoginTimes,expr FROM `user` WHERE userid=?", id).Scan(&logins, &exp); err != nil || logins != 410 || exp != 35 {
		t.Fatal("original 5-minute/rate update differs", logins, exp, err)
	}
	var action, flag, at string
	if err := r.DB.QueryRow("SELECT classname,SubMoneyFlag,ftime FROM fcount WHERE userid=? AND BINARY fip=?", id, ip).Scan(&action, &flag, &at); err != nil || action != "保存’栏目" || flag != "CPASS7,ADMPASS," || at != "2026-10-30 12:35:00" {
		t.Fatal("existing visit/flag differs", action, flag, at, err)
	}
	if err := r.DB.QueryRow("SELECT log_info,oper_time FROM wap_log WHERE oper_userid=?", id).Scan(&action, &at); err != nil || action != "保存’栏目" || at != "2026-10-30 12:34:30" {
		t.Fatal("original conditional log/datetime differs", action, at, err)
	}
	if err := r.DB.QueryRow("SELECT vtotal FROM vcount WHERE vid=?", vid).Scan(&total); err != nil || total != 101 {
		t.Fatal("existing visit wrongly changed vcount", total, err)
	}
	input.IP, input.Owner = ip+"_missing", name+"_missing"
	if err := r.RecordWAPVisit(ctx, input, now, ""); !errors.Is(err, legacy.ErrWAPVisitNullCounter) {
		t.Fatal("missing vcount fabricated success", err)
	}
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM fcount WHERE userid=? AND BINARY fip=?", id, input.IP).Scan(&collision); err != nil || collision != 1 {
		t.Fatal("missing counter rolled back prior insert", collision, err)
	}
	if _, err := r.DB.Exec("UPDATE vcount SET vtotal=9223372036854775807 WHERE vid=?", vid); err != nil {
		t.Fatal(err)
	}
	input.IP, input.Owner = ip+"_overflow", name
	if err := r.RecordWAPVisit(ctx, input, now, ""); err == nil {
		t.Fatal("counter overflow fabricated success")
	}
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM fcount WHERE userid=? AND BINARY fip=?", id, input.IP).Scan(&collision); err != nil || collision != 1 {
		t.Fatal("later overflow rolled back committed insert", collision, err)
	}
	if err := r.DB.QueryRow("SELECT vtotal,vtoday FROM vcount WHERE vid=?", vid).Scan(&total, &today); err != nil || total != 9223372036854775807 || today != 1 {
		t.Fatal("failed statement partially changed counter", total, today, err)
	}
	t.Log("Real MySQL new/existing visits, original clock rounding, minutes/experience, flags, conditional log, missing counter and late overflow passed; exact fixture cleanup registered, no identity reset.")
}
