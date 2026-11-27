package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"

	"github.com/go-sql-driver/mysql"
)

// A new opt-in fixture for the real admitted entry, not a replay of the old
// first-user cases. Only four tables in a new nonce schema may be written.
const registrationAdmittedNativeEnable20261108 = "admitted-continuations-20261108"

type registrationAdmittedNativeFixture20261108 struct {
	admin, observer, actor *sql.DB
	name                   string
	log                    *os.File
	before, after          map[string]registrationNativeFirstSnapshot20261108
	earliest, latest       time.Time
	qualified              bool
}

var registrationAdmittedNativeTables20261108 = []struct {
	name, key string
	columns   int
}{
	{"user", "userid", 71}, {"wap_message", "id", 12},
	{"wap_friends", "id", 10}, {"user_regcode", "id", 5},
}

func (f *registrationAdmittedNativeFixture20261108) write(t *testing.T, stage string, value any) {
	t.Helper()
	registrationNativeFirstWrite20261108(t, &registrationNativeFirstFixture20261108{log: f.log}, stage, value)
}

func newRegistrationAdmittedNativeFixture20261108(t *testing.T, label string, overflow bool) *registrationAdmittedNativeFixture20261108 {
	t.Helper()
	if os.Getenv("KELIN_REG_ADMITTED_NATIVE_ENABLE") != registrationAdmittedNativeEnable20261108 {
		t.Skip("explicit reviewed admitted-continuation fixture is disabled")
	}
	validated, err := mysql.ParseDSN(os.Getenv("KELIN_REG_ADMITTED_NATIVE_ADMIN_DSN"))
	if err != nil || validated == nil || validated.User != "root" || validated.Net != "tcp" ||
		validated.Addr != "127.0.0.1:13306" || validated.DBName != "" || validated.TLS != nil ||
		validated.TLSConfig != "" && validated.TLSConfig != "false" {
		t.Fatal("explicit local root DSN without a catalog or TLS is required")
	}
	root := filepath.Clean(`E:\kelin-go`)
	run := filepath.Clean(os.Getenv("KELIN_REG_ADMITTED_NATIVE_RUN"))
	if filepath.Dir(run) != filepath.Join(root, ".tools") ||
		!regexp.MustCompile(`^registration-admitted-native-[0-9a-f]{32}$`).MatchString(filepath.Base(run)) ||
		!regexp.MustCompile(`^[a-z-]+$`).MatchString(label) {
		t.Fatal("new reviewed native run and fixed case label required")
	}
	for _, path := range []string{root, filepath.Join(root, ".tools"), run} {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || resolved != path {
			t.Fatal("native root/tools/run must be existing non-reparse directories")
		}
	}
	log, err := os.OpenFile(filepath.Join(run, label+".jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal("new exclusive case log required; never replay")
	}
	f := &registrationAdmittedNativeFixture20261108{log: log}
	t.Cleanup(func() {
		// Even a Fatal snapshot/cleanup assertion must close the owned pools/log.
		defer func() {
			if err := f.log.Close(); err != nil {
				t.Error(err)
			}
		}()
		defer func() {
			if f.admin != nil {
				if err := f.admin.Close(); err != nil {
					t.Error(err)
				}
			}
		}()
		defer func() {
			if f.observer != nil {
				if err := f.observer.Close(); err != nil {
					t.Error(err)
				}
			}
		}()
		if f.actor != nil {
			if err := f.actor.Close(); err != nil {
				t.Error(err)
			}
		}
		if !f.qualified || t.Failed() {
			return
		}
		if !reflect.DeepEqual(f.snapshot(t), f.after) {
			t.Error("qualified owned schema drifted; retain it, do not DROP")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := f.admin.ExecContext(ctx, "DROP DATABASE `"+f.name+"`"); err != nil {
			t.Error("owned schema cleanup failed; do not replay")
			return
		}
		var remaining int
		if err := f.admin.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", f.name).Scan(&remaining); err != nil || remaining != 0 {
			t.Error("owned schema absence is not proven")
			return
		}
		f.write(t, "cleanup", map[string]any{"database": f.name, "absent": true})
	})

	// Rebuild from credentials/endpoint only; hidden DSN options are not inherited.
	d := mysql.NewConfig()
	d.User, d.Passwd, d.Net, d.Addr = validated.User, validated.Passwd, validated.Net, validated.Addr
	d.Timeout, d.ReadTimeout, d.WriteTimeout = 3*time.Second, 5*time.Second, 5*time.Second
	d.Collation = "utf8mb4_bin"
	d.Params = map[string]string{
		"time_zone": "'+08:00'", "autocommit": "1", "sql_mode": "'STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION'",
		"character_set_client": "'utf8mb4'", "character_set_connection": "'utf8mb4'", "character_set_results": "'utf8mb4'",
	}
	f.admin = registrationNativeFirstOpen20261108(t, d)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var catalog sql.NullString
	var actor, uuid, version string
	var port, partial, readonly, super int
	if err := f.admin.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER(),@@server_uuid,VERSION(),@@port,@@global.partial_revokes,@@global.read_only,@@global.super_read_only").
		Scan(&catalog, &actor, &uuid, &version, &port, &partial, &readonly, &super); err != nil || catalog.Valid ||
		actor != "root@localhost" && actor != "root@127.0.0.1" || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || version != "8.4.7" || port != 13306 || partial != 0 || readonly != 0 || super != 0 {
		t.Fatal("native instance/catalog/identity/writable profile differs; no CREATE")
	}
	f.write(t, "server", map[string]any{"actor": actor, "uuid": uuid, "version": version, "port": port, "partial_revokes": partial})
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	f.name = fmt.Sprintf("kelinregadmitted%x", nonce)
	var existing int
	if err := f.admin.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", f.name).Scan(&existing); err != nil || existing != 0 {
		t.Fatal("new cryptographic-nonce schema required")
	}
	f.write(t, "create-intent", map[string]any{"database": f.name})
	if _, err := f.admin.ExecContext(ctx, "CREATE DATABASE `"+f.name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	f.write(t, "create-database", map[string]any{"database": f.name})
	d.DBName = f.name
	f.observer = registrationNativeFirstOpen20261108(t, d)
	fixtures := map[string]struct{ path, hash string }{
		"user":         {"online_visit_user_20261107.sql", "97D1F1AA1E68727E07C8289C0CAC91A0CA8B5A74C4C2F3D15421024B1E48F524"},
		"wap_message":  {"online_reply_wap_message_20261108.sql", "E9F7712D482075783D7D79E6DDEFB97AE568A05294312A441D76457B3384B553"},
		"user_regcode": {"registration_invite_show_create_20261108.sql", "E015AB9E2FD8162328F092487ADD14F1E701930E69A2D9DBAA2D28E3F59796AB"},
	}
	for _, table := range registrationAdmittedNativeTables20261108 {
		ddl := registrationProfileFriendsDDL20261108
		if fixture, ok := fixtures[table.name]; ok {
			raw, err := os.ReadFile(filepath.Join(root, "internal", "repository", "testdata", fixture.path))
			if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != fixture.hash {
				t.Fatal("full original table fixture changed; owned schema retained")
			}
			ddl = string(raw)
		}
		if _, err := f.observer.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	money := int64(75)
	if overflow {
		money = 9223372036854775807
	}
	if _, err := f.observer.ExecContext(ctx, "INSERT INTO `user` (userid,siteid,username,nickname,password,money,expR) VALUES (42,1000,'fixture-referrer','referrer','fixture-only',?,4)", money); err != nil {
		t.Fatal(err)
	}
	if _, err := f.observer.ExecContext(ctx, "INSERT INTO user_regcode (id,siteid,regcode,userid) VALUES (1,1000,'abc',11),(2,2000,'ABC',22),(3,1000,'AbC ',33),(4,1000,'other',44)"); err != nil {
		t.Fatal(err)
	}
	f.before = f.snapshot(t)
	f.write(t, "before", f.before)
	if len(f.before["user"].Rows) != 1 || f.before["user"].Allocator != 1077 || len(f.before["wap_message"].Rows) != 0 || f.before["wap_message"].Allocator != 103 ||
		len(f.before["wap_friends"].Rows) != 0 || f.before["wap_friends"].Allocator != 1 || len(f.before["user_regcode"].Rows) != 4 || f.before["user_regcode"].Allocator != 5 {
		t.Fatal("exact owned four-table seeded baseline required")
	}
	c := config.MySQL{Host: "127.0.0.1", Port: 13306, Database: f.name, Username: validated.User,
		PasswordEnv: "KELIN_REG_ADMITTED_NATIVE_POOL_PASSWORD", Charset: "utf8mb4", Collation: "utf8mb4_bin", TLS: "false",
		ConnectTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxOpenConnections: 1, MaxIdleConnections: 1}
	t.Setenv(c.PasswordEnv, validated.Passwd)
	f.actor, err = database.Open(c)
	if err != nil || !database.RegistrationUsesBoundedIO(f.actor) {
		t.Fatal("actual bounded ordinary connector required")
	}
	for _, query := range []string{"SET SESSION time_zone='+08:00'", "SET SESSION sql_mode='STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION'", "SET SESSION autocommit=1"} {
		if _, err := f.actor.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *registrationAdmittedNativeFixture20261108) input() (RegistrationInput, *auth.SiteInfo) {
	money, referrer := "-43", "42"
	return RegistrationInput{SiteID: 1000, Username: "native-user", Nickname: "native", Password: "native-test-only",
			Sex: "0", InitialMoneyLiteral: &money, ReferrerLiteral: &referrer, IP: "127.0.0.1", MaxPerPage: 300,
			Remark: "owned-native-fixture", InviteMode: true, RegCode: "AbC"}, &auth.SiteInfo{
			Nickname: "owner", SiteName: "site", MailServer: "welcome body", SiteMoneyName: "coins",
			MoneyRegular: "0|0|0|0|12", LvlRegular: "0|0|0|0|3",
		}
}

func (f *registrationAdmittedNativeFixture20261108) clock(t *testing.T, db *sql.DB) (time.Time, int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var raw, catalog, uuid, zone string
	var id int64
	if err := db.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP(6),CONNECTION_ID(),DATABASE(),@@server_uuid,@@session.time_zone").Scan(&raw, &id, &catalog, &uuid, &zone); err != nil || catalog != f.name || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || zone != "+08:00" || id <= 0 {
		t.Fatal("native clock/owned session identity differs")
	}
	clock, err := time.ParseInLocation("2006-01-02 15:04:05.999999", raw, time.FixedZone("+08:00", 8*60*60))
	if err != nil {
		t.Fatal(err)
	}
	return clock, id
}

func (f *registrationAdmittedNativeFixture20261108) run(t *testing.T, in RegistrationInput, site *auth.SiteInfo) (int64, error) {
	t.Helper()
	var actorID, observerID int64
	f.earliest, actorID = f.clock(t, f.actor)
	_, observerID = f.clock(t, f.observer)
	if actorID == observerID {
		t.Fatal("independent native observer required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	started := time.Now()
	id, err := (Users{DB: f.actor}).RegisterManualAdmitted(ctx, in, site)
	f.latest, _ = f.clock(t, f.observer)
	f.write(t, "command", map[string]any{
		"identity": id, "error": fmt.Sprint(err), "elapsed_ns": time.Since(started).Nanoseconds(),
		"actor_connection": actorID, "observer_connection": observerID, "server_zone": "+08:00",
		"earliest_server_clock": f.earliest.Format("2006-01-02 15:04:05.000000"),
		"latest_server_clock":   f.latest.Format("2006-01-02 15:04:05.000000"),
	})
	_, actorAfter := f.clock(t, f.actor)
	if actorAfter != actorID {
		t.Fatal("admitted actor session changed; retain owned failure evidence")
	}
	f.after = f.snapshot(t)
	f.write(t, "after", f.after)
	return id, err
}

func (f *registrationAdmittedNativeFixture20261108) snapshot(t *testing.T) map[string]registrationNativeFirstSnapshot20261108 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var catalog string
	var tables, triggers, routines, events int
	if err := f.observer.QueryRowContext(ctx, "SELECT DATABASE(),(SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE()),(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE()),(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=DATABASE()),(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=DATABASE())").Scan(&catalog, &tables, &triggers, &routines, &events); err != nil || catalog != f.name || tables != 4 || triggers != 0 || routines != 0 || events != 0 {
		t.Fatal("owned namespace must contain exactly four untriggered original tables")
	}
	if _, err := f.observer.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		t.Fatal(err)
	}
	out := make(map[string]registrationNativeFirstSnapshot20261108, 4)
	for _, table := range registrationAdmittedNativeTables20261108 {
		var snapshot registrationNativeFirstSnapshot20261108
		var observed string
		if err := f.observer.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table.name+"`").Scan(&observed, &snapshot.DDL); err != nil || observed != table.name {
			t.Fatal("complete original table DDL required")
		}
		proven := registrationInviteDDLProven(snapshot.DDL)
		if table.name != "user_regcode" {
			proven = registrationInsertDDLProven(table.name, snapshot.DDL)
		}
		if !proven {
			f.write(t, "profile-failure", map[string]any{"table": table.name, "ddl": snapshot.DDL})
			t.Fatal("full restored table fingerprint differs; retain owned schema")
		}
		if err := f.observer.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", table.name).Scan(&snapshot.Allocator); err != nil || snapshot.Allocator <= 0 {
			t.Fatal("positive owned table allocator required")
		}
		rows, err := f.observer.QueryContext(ctx, "SELECT * FROM `"+table.name+"` ORDER BY `"+table.key+"`")
		if err != nil {
			t.Fatal(err)
		}
		snapshot.Columns, err = rows.Columns()
		if err != nil || len(snapshot.Columns) != table.columns {
			_ = rows.Close()
			t.Fatal("full original column projection required")
		}
		for rows.Next() {
			values := make([]any, table.columns)
			dest := make([]any, table.columns)
			for i := range dest {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				_ = rows.Close()
				t.Fatal(err)
			}
			cells := make([]registrationNativeFirstCell20261108, table.columns)
			for i, value := range values {
				switch value := value.(type) {
				case nil:
					cells[i].Null = true
				case []byte:
					cells[i].Bytes = append([]byte(nil), value...)
				case string:
					cells[i].Bytes = []byte(value)
				case int64:
					cells[i].Bytes = []byte(fmt.Sprint(value))
				default:
					_ = rows.Close()
					t.Fatalf("unexpected native transport %T", value)
				}
			}
			snapshot.Rows = append(snapshot.Rows, cells)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
		out[table.name] = snapshot
	}
	return out
}

func (f *registrationAdmittedNativeFixture20261108) qualify(t *testing.T) {
	t.Helper()
	if f.after == nil || t.Failed() || !reflect.DeepEqual(f.snapshot(t), f.after) {
		t.Fatal("all independent native prefix assertions must finish before qualification")
	}
	f.write(t, "qualified", map[string]any{"database": f.name, "whole_http_qualified": false})
	f.qualified = true
}
