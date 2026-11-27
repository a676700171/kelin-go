package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const linkReturnNativePrefix = "kelin_link_return_accept_"

var linkReturnNativeLeaves = []string{
	"counter-id-only-null-server-datetime",
	"full-cp936-flag-case-rtrim-zero-user-found-rows",
	"independent-counter-commit-atomic-3141-flag-rollback",
	"bigint-counter-overflow-statement-rollback",
	"class-int64-dbnull-string-empty",
}

func linkReturnNativeOwned(name string) bool {
	if !strings.HasPrefix(name, linkReturnNativePrefix) || len(name) != len(linkReturnNativePrefix)+32 {
		return false
	}
	nonce := strings.TrimPrefix(name, linkReturnNativePrefix)
	_, err := hex.DecodeString(nonce)
	return err == nil && nonce == strings.ToLower(nonce)
}

func linkReturnNativeDDL(table, ddl string) bool {
	switch table {
	case "wap_link":
		return linkAddDDLProven(ddl)
	case "fcount":
		return visitCommandDDLProven(userVisitWritePlan{table: "fcount"})(ddl)
	case "class":
		return linkReturnClassDDLProven(ddl)
	}
	return false
}

func linkReturnNativeWitness(ctx context.Context, c *sql.Conn) (string, map[string]string, error) {
	if err := linkNativeIdentity(ctx, c, ""); err != nil {
		return "", nil, err
	}
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	ddls := make(map[string]string)
	parts := []string{}
	for _, table := range []string{"wap_link", "fcount", "class"} {
		var observed, ddl string
		if err := tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&observed, &ddl); err != nil || observed != table || !linkReturnNativeDDL(table, ddl) {
			return "", nil, errors.Join(fmt.Errorf("return source %s DDL differs", table), err)
		}
		ddls[table] = ddl
		parts = append(parts, table, ddl)
		for _, q := range []string{
			"SELECT * FROM `" + friendAcceptanceSource + "`.`" + table + "`",
			"SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + friendAcceptanceSource + "' AND EVENT_OBJECT_TABLE='" + table + "'",
		} {
			hash, err := friendAcceptanceRows(ctx, tx, q)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, q, hash)
		}
	}
	for _, q := range []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"} {
		hash, err := friendAcceptanceRows(ctx, tx, q)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, q, hash)
	}
	if err := tx.Rollback(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), ddls, nil
}

// Creation can fail between CREATE LIKE commands. Cleanup admits only a subset
// of the three proven tables, never an unexpected object or dedicated grant.
func linkReturnNativeObjects(ctx context.Context, c *sql.Conn, name string, requireAll bool) error {
	if !linkReturnNativeOwned(name) {
		return errors.New("unsafe return native owned schema")
	}
	if err := linkNativeIdentity(ctx, c, ""); err != nil {
		return err
	}
	var charset, collation string
	if err := c.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&charset, &collation); err != nil || charset != "utf8mb4" || collation != "utf8mb4_bin" {
		return errors.Join(errors.New("owned return schema differs"), err)
	}
	rows, err := c.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", name)
	if err != nil {
		return err
	}
	tables := []string{}
	seen := map[string]bool{}
	for rows.Next() {
		var table, kind string
		if err := rows.Scan(&table, &kind); err != nil || kind != "BASE TABLE" || seen[table] || table != "wap_link" && table != "fcount" && table != "class" {
			rows.Close()
			return errors.Join(errors.New("unexpected return owned table"), err)
		}
		seen[table] = true
		tables = append(tables, table)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || requireAll && len(tables) != 3 {
		return errors.Join(errors.New("return owned table count differs"), err)
	}
	for _, table := range tables {
		var observed, ddl string
		if err := c.QueryRowContext(ctx, "SHOW CREATE TABLE `"+name+"`.`"+table+"`").Scan(&observed, &ddl); err != nil || observed != table || !linkReturnNativeDDL(table, ddl) {
			return errors.Join(fmt.Errorf("owned return %s DDL changed", table), err)
		}
	}
	for _, object := range []struct{ table, column string }{
		{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"}, {"information_schema.EVENTS", "EVENT_SCHEMA"},
		{"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"},
	} {
		query := "SELECT COUNT(*) FROM " + object.table + " WHERE " + object.column + "=?"
		args := []any{name}
		if object.table == "mysql.db" {
			query += " OR " + object.column + "=?"
			args = append(args, strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(name))
		}
		var count int
		if err := c.QueryRowContext(ctx, query, args...).Scan(&count); err != nil || count != 0 {
			return errors.Join(fmt.Errorf("unexpected owned return metadata %s", object.table), err)
		}
	}
	return nil
}

type linkReturnNativeExec struct {
	SQL         string
	Args        []any
	Rows        int64
	ErrorNumber uint16
	Error       string
}

type linkReturnNativePolicy struct {
	mu          sync.Mutex
	name        string
	session     int64
	counterSQL  string
	flagSQL     string
	guardChecks []string
	executions  []linkReturnNativeExec
}

func (p *linkReturnNativePolicy) check(ctx context.Context, c driver.Conn, query string) error {
	allowed := query == "" || query == linkReturnSessionSQL || query == p.counterSQL || query == p.flagSQL || query == linkReturnClassSQL || query == "SHOW GRANTS" || query == "SELECT @@global.partial_revokes"
	for _, table := range []string{"wap_link", "fcount", "class"} {
		allowed = allowed || query == "SHOW CREATE TABLE `"+table+"`"
		if table != "class" {
			allowed = allowed || query == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='"+table+"'"
		}
	}
	if !linkReturnNativeOwned(p.name) || !allowed {
		return errors.New("return native adapter SQL outside finite owned scope")
	}
	if query == "" {
		executor, ok := c.(driver.ExecerContext)
		if !ok {
			return errors.New("return native session executor absent")
		}
		if _, err := executor.ExecContext(ctx, "SET SESSION time_zone='+08:00',sql_mode='STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION',autocommit=1", nil); err != nil {
			return err
		}
	}
	reader, ok := c.(driver.QueryerContext)
	if !ok {
		return errors.New("return native identity reader absent")
	}
	rows, err := reader.QueryContext(ctx, linkNativeIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 7)
	if err := rows.Next(values); err != nil {
		return err
	}
	text := func(value driver.Value) string {
		if raw, ok := value.([]byte); ok {
			return string(raw)
		}
		return fmt.Sprint(value)
	}
	id, err := strconv.ParseInt(text(values[6]), 10, 64)
	if err != nil || id <= 0 || text(values[0]) != p.name || text(values[1]) != friendAcceptanceUUID || text(values[2]) != "root@localhost" || text(values[3]) != "13306" || text(values[4]) != "+08:00" || text(values[5]) != "1" {
		return errors.New("return native guarded session identity differs")
	}
	if err := rows.Next(make([]driver.Value, 7)); err != io.EOF {
		return errors.New("return native identity ambiguous")
	}
	if err := rows.Close(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.session != 0 && p.session != id {
		return errors.New("return native command pool lease changed")
	}
	p.session = id
	p.guardChecks = append(p.guardChecks, query)
	return nil
}

func (p *linkReturnNativePolicy) observe(_ context.Context, _ driver.Conn, query string, args []driver.NamedValue, result driver.Result, err error) {
	if query != p.counterSQL && query != p.flagSQL {
		return
	}
	event := linkReturnNativeExec{SQL: query, Rows: -1}
	for _, arg := range args {
		event.Args = append(event.Args, arg.Value)
	}
	if err != nil {
		event.Error = err.Error()
		var native *mysql.MySQLError
		if errors.As(err, &native) {
			event.ErrorNumber = native.Number
		}
	} else if result != nil {
		event.Rows, err = result.RowsAffected()
		if err != nil {
			event.Error = err.Error()
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.executions = append(p.executions, event)
}

func (p *linkReturnNativePolicy) snapshot() (int64, []string, []linkReturnNativeExec) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.session, append([]string(nil), p.guardChecks...), append([]linkReturnNativeExec(nil), p.executions...)
}

type linkReturnNativeEvidence struct {
	Name, EvidenceNonce, SelectedLeaf string
	SourceBefore, SourceAfter         string
	SourceDDL                         map[string]string
	SourceUnchanged, DroppedAbsent    bool
	Complete                          bool
	Leaves                            []string
	Session                           int64
	GuardChecks                       []string
	CompletedExecutions               []linkReturnNativeExec
	Observations                      map[string]any
}

func TestWAPLinkReturnNative(t *testing.T) {
	if os.Getenv("KELIN_LINK_RETURN_NATIVE") != "1" {
		t.Skip("explicit owned Link Return native acceptance")
	}
	if os.Getenv(linkNativePassword) == "" {
		t.Fatal("owned return credential absent")
	}
	selected := os.Getenv("KELIN_LINK_RETURN_NATIVE_LEAF")
	known := selected == ""
	for _, leaf := range linkReturnNativeLeaves {
		known = known || selected == leaf
	}
	if !known {
		t.Fatal("unknown return native leaf; no database work")
	}
	run := os.Getenv("KELIN_LINK_RETURN_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-return-native-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !linkReturnNativeOwned(linkReturnNativePrefix+nonce) {
		t.Fatal("owned return evidence directory differs")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("owned return evidence directory absent", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	t.Cleanup(cancel)
	controlDB, control, err := linkNativeControl(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { control.Close(); controlDB.Close() })
	before, ddls, err := linkReturnNativeWitness(ctx, control)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("return-source-before", before)
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := linkReturnNativePrefix + hex.EncodeToString(random[:])
	var present int
	if err := control.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("return owned schema not absent", err)
	}
	policy := &linkReturnNativePolicy{name: name}
	evidence := &linkReturnNativeEvidence{Name: name, EvidenceNonce: nonce, SelectedLeaf: selected, SourceBefore: before, SourceDDL: ddls, Observations: make(map[string]any)}
	intent := false
	t.Cleanup(func() {
		defer func() {
			evidence.Session, evidence.GuardChecks, evidence.CompletedExecutions = policy.snapshot()
			evidence.Complete = !t.Failed() && evidence.SourceUnchanged && evidence.DroppedAbsent
			data, err := json.MarshalIndent(evidence, "", "  ")
			if err != nil {
				t.Error(err)
				return
			}
			if err := os.WriteFile(filepath.Join(run, "native-observed.json"), data, 0600); err != nil {
				t.Error(err)
			}
		}()
		clean, done := context.WithTimeout(context.Background(), 90*time.Second)
		defer done()
		db, c, err := linkNativeControl(clean)
		if err != nil {
			t.Error(err)
			return
		}
		defer db.Close()
		defer c.Close()
		after, afterDDL, err := linkReturnNativeWitness(clean, c)
		evidence.SourceAfter = after
		if err != nil || after != before || !reflect.DeepEqual(afterDDL, ddls) {
			t.Error("return source witness changed; cleanup withheld", err)
			return
		}
		evidence.SourceUnchanged = true
		t.Log("return-source-after-unchanged", after)
		if !intent {
			return
		}
		var count int
		if err := c.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil {
			t.Error(err)
			return
		}
		if count == 1 {
			if err := linkReturnNativeObjects(clean, c, name, false); err != nil {
				t.Error("unsafe return cleanup withheld", err)
				return
			}
			if _, err := c.ExecContext(clean, "DROP DATABASE `"+name+"`"); err != nil {
				t.Error(err)
				return
			}
		} else if count != 0 {
			t.Error("return owned schema ambiguous")
			return
		}
		if err := c.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&count); err != nil || count != 0 {
			t.Error("return owned drop absence failed", err)
			return
		}
		evidence.DroppedAbsent = true
		t.Log("RETURN_DROPPED_ABSENT", name)
	})
	if err := linkNativeIdentity(ctx, control, ""); err != nil {
		t.Fatal(err)
	}
	t.Log("RETURN_CREATE_INTENT", name)
	intent = true
	if _, err := control.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"wap_link", "fcount", "class"} {
		if err := linkReturnNativeObjects(ctx, control, name, false); err != nil {
			t.Fatal(err)
		}
		if _, err := control.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	if err := linkReturnNativeObjects(ctx, control, name, true); err != nil {
		t.Fatal(err)
	}
	counterPlan, err := planLinkReturnWrite(legacy.TextFromString(linkReturnCounterSource + "1"))
	if err != nil {
		t.Fatal(err)
	}
	flagPlan, err := planLinkReturnWrite(legacy.TextFromString("update [fcount] set SubMoneyFlag='' where fip='' and fuserid=0 and userid=0"))
	if err != nil {
		t.Fatal(err)
	}
	policy.counterSQL, policy.flagSQL = counterPlan.query, flagPlan.query
	db, err := database.OpenGuardedLegacyCommandPool(linkNativeConfig(name), policy.check, policy.observe)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if !database.LegacyCommandUsesMatchedRows(db) {
		t.Fatal("return native CLIENT_FOUND_ROWS connector absent")
	}
	owner := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: database.LegacyCommandUsesMatchedRows(db)}
	x := legacy.TextFromString
	fixture := func(t *testing.T, table, suffix string, args ...any) {
		t.Helper()
		if table != "wap_link" && table != "fcount" && table != "class" {
			t.Fatal("unsafe return fixture table")
		}
		if err := linkReturnNativeObjects(ctx, control, name, true); err != nil {
			t.Fatal(err)
		}
		if _, err := control.ExecContext(ctx, "INSERT INTO `"+name+"`.`"+table+"` "+suffix, args...); err != nil {
			t.Fatal(err)
		}
	}
	tableHash := func(t *testing.T, table string) string {
		t.Helper()
		if table != "wap_link" && table != "fcount" && table != "class" {
			t.Fatal("unsafe return witness table")
		}
		tx, err := control.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		hash, err := friendAcceptanceRows(ctx, tx, "SELECT * FROM `"+name+"`.`"+table+"`")
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		return hash
	}
	linkRow := func(t *testing.T, id int64) (sql.NullInt64, sql.NullString, sql.NullInt64) {
		t.Helper()
		var counter, site sql.NullInt64
		var date sql.NullString
		if err := control.QueryRowContext(ctx, "SELECT book_re,last_time,userid FROM `"+name+"`.`wap_link` WHERE id=?", id).Scan(&counter, &date, &site); err != nil {
			t.Fatal(err)
		}
		return counter, date, site
	}
	flagSQL := func(flag, ip, site string) legacy.Text {
		return x("update [fcount] set SubMoneyFlag='" + strings.ReplaceAll(flag, "'", "''") + "' where fip='" + strings.ReplaceAll(ip, "'", "''") + "' and fuserid=" + site + " and userid=0")
	}
	serverClock := func(t *testing.T) time.Time {
		t.Helper()
		var raw string
		if err := control.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP(6)").Scan(&raw); err != nil {
			t.Fatal(err)
		}
		value, err := time.ParseInLocation("2006-01-02 15:04:05.999999", raw, legacy.Shanghai())
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	runLeaf := func(leaf string, fn func(*testing.T)) bool {
		if selected != "" && selected != leaf {
			return true
		}
		reached := false
		if !t.Run(leaf, func(t *testing.T) {
			reached = true
			fn(t)
		}) {
			return false
		}
		if reached {
			evidence.Leaves = append(evidence.Leaves, leaf)
		}
		return true
	}
	if !runLeaf(linkReturnNativeLeaves[0], func(t *testing.T) {
		fixture(t, "wap_link", "(id,userid,book_classid,book_re,last_time) VALUES (1101,2000,42,10,'2000-01-01 00:00:00'),(1102,3000,42,NULL,'2000-01-01 00:00:00'),(1103,1000,42,99,'2000-01-01 00:00:00')")
		clockBefore := serverClock(t)
		if affected, err := owner.ExecuteWAPLinkReturnQuery(ctx, x(linkReturnCounterSource+"+001101")); err != nil || affected != 1 {
			t.Fatal("cross-site id-only counter", affected, err)
		}
		if affected, err := owner.ExecuteWAPLinkReturnQuery(ctx, x(linkReturnCounterSource+"1102")); err != nil || affected != 1 {
			t.Fatal("NULL counter and clock", affected, err)
		}
		if affected, err := owner.ExecuteWAPLinkReturnQuery(ctx, x(linkReturnCounterSource+"1104")); err != nil || affected != 0 {
			t.Fatal("missing id inserted or miscounted", affected, err)
		}
		clockAfter := serverClock(t)
		for _, id := range []int64{1101, 1102} {
			counter, date, site := linkRow(t, id)
			if id == 1101 && (!counter.Valid || counter.Int64 != 11 || site.Int64 != 2000) || id == 1102 && (counter.Valid || site.Int64 != 3000) || !date.Valid {
				t.Fatal("counter NULL/id-only site semantics", id, counter, site, date)
			}
			stored, err := time.ParseInLocation("2006-01-02 15:04:05.999999", date.String, legacy.Shanghai())
			millisecond := stored.Nanosecond() / int(time.Millisecond)
			if err != nil || stored.Before(clockBefore.Add(-4*time.Millisecond)) || stored.After(clockAfter.Add(4*time.Millisecond)) || millisecond%10 != 0 && millisecond%10 != 3 && millisecond%10 != 7 {
				t.Fatal("native server DATETIME quantization/bounds", date, clockBefore, clockAfter, err)
			}
			evidence.Observations[fmt.Sprintf("counter-%d", id)] = []any{counter, date, site}
		}
		counter, date, site := linkRow(t, 1103)
		if !counter.Valid || counter.Int64 != 99 || strings.TrimSuffix(date.String, ".000") != "2000-01-01 00:00:00" || site.Int64 != 1000 {
			t.Fatal("unselected counter sentinel changed", counter, date, site)
		}
		evidence.Observations["counter-clock-window"] = []time.Time{clockBefore, clockAfter}
	}) {
		return
	}
	if !runLeaf(linkReturnNativeLeaves[1], func(t *testing.T) {
		fixture(t, "fcount", "(fid,fip,fuserid,userid,SubMoneyFlag) VALUES (2101,'ABcd::01 ',2100,0,'old-A'),(2102,'abcd::01',2100,0,NULL),(2103,'abcd::01',2101,0,'other-site'),(2104,'abcd::01',2100,1,'other-user'),(2105,NULL,2100,0,'null-ip'),(2106,'abcd::01',NULL,0,'null-site'),(2107,'abcd::01',2100,NULL,'null-user'),(2108,?,2101,0,'invalid-ip-other-site')", "\u4e2d")
		fullFlag := strings.Repeat("\u4e2d\u6587", 2500) + "\U0001f600'LINKBACK007,LINKBACK007,LINKBACK7,"
		want, err := legacy.ClassSQLText(x(fullFlag), 0)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if affected, err := owner.ExecuteWAPLinkReturnQuery(ctx, flagSQL(fullFlag, "aBcD::01  ", "+002100")); err != nil || affected != 2 {
				t.Fatal("full non-N flag assignment or identical matched-row count", affected, err)
			}
		}
		rows, err := control.QueryContext(ctx, "SELECT fid,SubMoneyFlag FROM `"+name+"`.`fcount` WHERE fid BETWEEN 2101 AND 2108 ORDER BY fid")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		values := map[int64]sql.NullString{}
		for rows.Next() {
			var id int64
			var value sql.NullString
			if err := rows.Scan(&id, &value); err != nil {
				t.Fatal(err)
			}
			values[id] = value
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
		for _, id := range []int64{2101, 2102} {
			if !values[id].Valid || values[id].String != want || values[id].String == fullFlag {
				t.Fatal("non-N CP936 full assignment/duplicate flags differ", id)
			}
		}
		for id, expected := range map[int64]string{2103: "other-site", 2104: "other-user", 2105: "null-ip", 2106: "null-site", 2107: "null-user", 2108: "invalid-ip-other-site"} {
			if !values[id].Valid || values[id].String != expected {
				t.Fatal("flag site/user/NULL sentinel changed", id, values[id])
			}
		}
		evidence.Observations["flag-full-cp936-sha256"] = fmt.Sprintf("%x", sha256.Sum256([]byte(want)))
		evidence.Observations["flag-full-cp936-bytes"] = len(want)
	}) {
		return
	}
	if !runLeaf(linkReturnNativeLeaves[2], func(t *testing.T) {
		fixture(t, "wap_link", "(id,userid,book_re,last_time) VALUES (1301,2300,10,'2000-01-01 00:00:00')")
		fixture(t, "fcount", "(fid,fip,fuserid,userid,SubMoneyFlag) VALUES (2301,'rollback::01',2300,0,'old-first'),(2302,?,2300,0,'old-invalid')", "\u4e2d")
		flagsBefore := tableHash(t, "fcount")
		_, _, eventsBefore := policy.snapshot()
		if affected, err := owner.ExecuteWAPLinkReturnQuery(ctx, x(linkReturnCounterSource+"1301")); err != nil || affected != 1 {
			t.Fatal("independent first counter commit", affected, err)
		}
		if affected, err := owner.ExecuteWAPLinkReturnQuery(ctx, flagSQL("newLINKBACK1301,", "rollback::01", "2300")); !errors.Is(err, auth.ErrWAPLinkPending) || affected != 0 {
			t.Fatal("unsupported stored IP did not abort the second statement", affected, err)
		}
		_, _, eventsAfter := policy.snapshot()
		if len(eventsAfter) != len(eventsBefore)+2 || eventsAfter[len(eventsAfter)-1].ErrorNumber != 3141 || eventsAfter[len(eventsAfter)-2].Rows != 1 {
			t.Fatal("guard admission was mistaken for actual completed 3141 Exec", eventsAfter)
		}
		counter, date, _ := linkRow(t, 1301)
		flagsAfter := tableHash(t, "fcount")
		if !counter.Valid || counter.Int64 != 11 || !date.Valid || strings.TrimSuffix(date.String, ".000") == "2000-01-01 00:00:00" || flagsAfter != flagsBefore {
			t.Fatal("second statement rolled back counter or committed partial flags", counter, date, flagsBefore, flagsAfter)
		}
		evidence.Observations["independent-counter"] = []any{counter, date}
		evidence.Observations["atomic-3141-fcount-before-after"] = []string{flagsBefore, flagsAfter}
	}) {
		return
	}
	if !runLeaf(linkReturnNativeLeaves[3], func(t *testing.T) {
		fixture(t, "wap_link", "(id,userid,book_re,last_time) VALUES (1401,2400,?,'2000-01-01 00:00:00'),(1402,2400,10,'2000-01-01 00:00:00')", int64(math.MaxInt64))
		before := tableHash(t, "wap_link")
		_, _, eventsBefore := policy.snapshot()
		_, err := owner.ExecuteWAPLinkReturnQuery(ctx, x(linkReturnCounterSource+"1401"))
		var native *mysql.MySQLError
		if !errors.As(err, &native) || native.Number != 1264 {
			t.Fatal("native signed BIGINT assignment overflow changed", err)
		}
		_, _, eventsAfter := policy.snapshot()
		after := tableHash(t, "wap_link")
		if before != after || len(eventsAfter) != len(eventsBefore)+1 || eventsAfter[len(eventsAfter)-1].ErrorNumber != 1264 {
			t.Fatal("InnoDB overflow left a partial counter/clock write or no native Exec", before, after, eventsAfter)
		}
		evidence.Observations["overflow-before-after"] = []string{before, after}
	}) {
		return
	}
	if !runLeaf(linkReturnNativeLeaves[4], func(t *testing.T) {
		raw := "0|1|2|3|4|1|\u4e2d\u6587\U0001f600"
		fixture(t, "class", "(classid,userid,classname,smallimg) VALUES (?,2500,'null-class',NULL),(5002,2500,'string-class',?),(5003,2500,'empty-class','')", int64(math.MaxInt64), raw)
		fixture(t, "wap_link", "(id,userid,book_classid) VALUES (1501,2500,?),(1502,2501,5002),(1503,2502,5003),(1505,2503,NULL)", int64(math.MaxInt64))
		for _, test := range []struct {
			id, class  int64
			kind, text string
		}{
			{1501, math.MaxInt64, "DBNull", ""}, {1502, 5002, "String", raw}, {1503, 5003, "String", ""}, {1504, 0, "Empty", ""}, {1505, 0, "Empty", ""},
		} {
			data, err := owner.QueryWAPLinkReturnClass(ctx, 1, x(linkReturnClassSource+fmt.Sprint(test.id)+")"))
			if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0] == nil || data.Tables.Values[0].Rows == nil {
				t.Fatal("native class dataset shape", test.id, data, err)
			}
			rows := data.Tables.Values[0].Rows.Values
			if test.kind == "Empty" {
				if len(rows) != 0 {
					t.Fatal("missing link/NULL class fabricated a row", test.id)
				}
				continue
			}
			if len(rows) != 1 || rows[0] == nil || len(rows[0].Cells) != 2 {
				t.Fatal("native class unique projection", test.id, rows)
			}
			class, ok := rows[0].Cells["classid"].(*auth.WAPCountInt64)
			if !ok || class == nil || class.Value != test.class {
				t.Fatal("native class Int64 field", test.id, rows[0].Cells["classid"])
			}
			if test.kind == "DBNull" {
				value, ok := rows[0].Cells["smallimg"].(*auth.WAPCountDBNull)
				if !ok || value == nil {
					t.Fatal("native NTEXT NULL lost DBNull", test.id)
				}
			} else {
				value, ok := rows[0].Cells["smallimg"].(*auth.WAPCountString)
				if !ok || value == nil || value.Value == nil || value.Value.String() != test.text {
					t.Fatal("native NTEXT string/empty/UTF16 changed", test.id, rows[0].Cells["smallimg"])
				}
			}
			evidence.Observations[fmt.Sprintf("class-%d", test.id)] = []any{test.class, test.kind, test.text}
		}
	}) {
		return
	}
	if err := linkReturnNativeObjects(ctx, control, name, true); err != nil {
		t.Fatal(err)
	}
	wantLeaves := len(linkReturnNativeLeaves)
	if selected != "" {
		wantLeaves = 1
	}
	if len(evidence.Leaves) != wantLeaves {
		t.Fatal("return native leaf filtering skipped required execution", len(evidence.Leaves), wantLeaves)
	}
	session, _, executions := policy.snapshot()
	t.Logf("RETURN_NATIVE_LEAVES_COMPLETE leaves=%d executions=%d session=%d selected=%q", len(evidence.Leaves), len(executions), session, selected)
}
