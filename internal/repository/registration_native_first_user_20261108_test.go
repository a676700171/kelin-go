package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Opt-in native MySQL evidence, not source SQL, HTTP, or whole-path admission.
// The future controller must review these writes before enabling this fixture.
const registrationNativeFirstEnable20261108 = "first-user-command-20261108"

type registrationNativeFirstCell20261108 struct {
	Null  bool
	Bytes []byte
}

type registrationNativeFirstSnapshot20261108 struct {
	DDL       string
	Allocator int64
	Columns   []string
	Rows      [][]registrationNativeFirstCell20261108
}

type registrationNativeFirstFixture20261108 struct {
	admin     *sql.DB
	observer  *sql.DB
	actor     *sql.DB
	config    *mysql.Config
	name      string
	log       *os.File
	qualified bool
	final     registrationNativeFirstSnapshot20261108
}

func registrationNativeFirstWrite20261108(t *testing.T, f *registrationNativeFirstFixture20261108, stage string, value any) {
	t.Helper()
	line, err := json.Marshal(struct {
		Stage string
		Value any
	}{stage, value})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.log.Write(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Sync(); err != nil {
		t.Fatal(err)
	}
}

func registrationNativeFirstOpen20261108(t *testing.T, config *mysql.Config) *sql.DB {
	t.Helper()
	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		t.Fatal("native driver could not open the validated configuration")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	return db
}

func registrationNativeFirstFixture20261108New(t *testing.T, label string) *registrationNativeFirstFixture20261108 {
	t.Helper()
	if os.Getenv("KELIN_REG_NATIVE_ENABLE") != registrationNativeFirstEnable20261108 {
		t.Skip("explicit reviewed native first-user fixture is disabled")
	}
	config, err := mysql.ParseDSN(os.Getenv("KELIN_REG_NATIVE_ADMIN_DSN"))
	if err != nil || config == nil || config.User != "root" || config.Net != "tcp" ||
		config.Addr != "127.0.0.1:13306" || config.DBName != "" || config.TLS != nil ||
		config.TLSConfig != "" && config.TLSConfig != "false" {
		t.Fatal("explicit local administrative DSN without a catalog or TLS is required")
	}
	root := filepath.Clean(`E:\kelin-go`)
	run := filepath.Clean(os.Getenv("KELIN_REG_NATIVE_RUN"))
	if filepath.Dir(run) != filepath.Join(root, ".tools") ||
		!regexp.MustCompile(`^registration-native-first-user-[0-9a-f]{32}$`).MatchString(filepath.Base(run)) {
		t.Fatal("new reviewed native run directory required")
	}
	for _, path := range []string{root, filepath.Join(root, ".tools"), run} {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || !strings.EqualFold(resolved, path) {
			t.Fatal("native root/tools/run must be existing non-reparse directories")
		}
	}
	if !regexp.MustCompile(`^[a-z-]+$`).MatchString(label) {
		t.Fatal("fixed native case label required")
	}
	log, err := os.OpenFile(filepath.Join(run, label+".jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal("new exclusive native case log required; never replay")
	}
	f := &registrationNativeFirstFixture20261108{log: log}
	t.Cleanup(func() {
		// Fatal snapshot/log checks must not bypass closing owned connections.
		defer func() {
			if err := f.log.Close(); err != nil {
				t.Errorf("native case log close: %v", err)
			}
		}()
		defer func() {
			if f.admin != nil {
				if err := f.admin.Close(); err != nil {
					t.Errorf("native admin close: %v", err)
				}
			}
		}()
		defer func() {
			if f.observer != nil {
				if err := f.observer.Close(); err != nil {
					t.Errorf("native observer close: %v", err)
				}
			}
		}()
		if f.actor != nil {
			if err := f.actor.Close(); err != nil {
				t.Errorf("native actor close: %v", err)
			}
		}
		if f.qualified && !t.Failed() {
			current := registrationNativeFirstSnapshot20261108Read(t, f.observer)
			if !reflect.DeepEqual(current, f.final) {
				t.Error("owned schema changed after qualification; retain it, do not DROP")
			} else {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if _, err := f.admin.ExecContext(ctx, "DROP DATABASE `"+f.name+"`"); err != nil {
					t.Error("owned schema cleanup failed; do not replay")
				} else {
					var remaining int
					if err := f.admin.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", f.name).Scan(&remaining); err != nil || remaining != 0 {
						t.Error("owned schema absence is not proven")
					} else {
						registrationNativeFirstWrite20261108(t, f, "cleanup", map[string]any{"database": f.name, "absent": true})
					}
				}
			}
		}
		// Failed/partially-created fixtures remain for exact, separately-reviewed recovery.
	})
	// Rebuild from the validated endpoint/credential only. Clone also preserves
	// private DSN compression/charset options that would evade the fixed profile.
	validated := config
	config = mysql.NewConfig()
	config.User, config.Passwd = validated.User, validated.Passwd
	config.Net, config.Addr = validated.Net, validated.Addr
	config.Timeout, config.ReadTimeout, config.WriteTimeout = 3*time.Second, 5*time.Second, 5*time.Second
	config.MultiStatements, config.InterpolateParams, config.ParseTime = false, false, false
	config.TLS, config.TLSConfig, config.Collation = nil, "", "utf8mb4_bin"
	config.Params = map[string]string{
		"time_zone": "'+08:00'", "autocommit": "1", "sql_mode": "'STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION'",
		"character_set_client": "'utf8mb4'", "character_set_connection": "'utf8mb4'", "character_set_results": "'utf8mb4'",
	}
	f.admin = registrationNativeFirstOpen20261108(t, config)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var catalog sql.NullString
	var user, uuid, version string
	var port, partial int
	if err := f.admin.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER(),@@server_uuid,VERSION(),@@port,@@global.partial_revokes").
		Scan(&catalog, &user, &uuid, &version, &port, &partial); err != nil {
		t.Fatal(err)
	}
	if catalog.Valid || user != "root@localhost" && user != "root@127.0.0.1" ||
		uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || version != "8.4.7" || port != 13306 || partial != 0 {
		t.Fatal("native instance/catalog/identity profile differs; no CREATE permitted")
	}
	registrationNativeFirstWrite20261108(t, f, "server", map[string]any{"user": user, "uuid": uuid, "version": version, "port": port, "partial_revokes": partial})
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	f.name = fmt.Sprintf("kelinregnative%x", nonce)
	var existing int
	if err := f.admin.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", f.name).Scan(&existing); err != nil || existing != 0 {
		t.Fatal("new cryptographic-nonce schema required")
	}
	registrationNativeFirstWrite20261108(t, f, "create-intent", map[string]any{"database": f.name})
	if _, err := f.admin.ExecContext(ctx, "CREATE DATABASE `"+f.name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	registrationNativeFirstWrite20261108(t, f, "create-database", map[string]any{"database": f.name})
	config.DBName = f.name
	f.config = config
	f.observer = registrationNativeFirstOpen20261108(t, config)
	ddl, err := os.ReadFile(filepath.Join(root, "internal", "repository", "testdata", "online_visit_user_20261107.sql"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(ddl)) != "97D1F1AA1E68727E07C8289C0CAC91A0CA8B5A74C4C2F3D15421024B1E48F524" {
		t.Fatal("complete original user71 fixture changed; owned schema retained")
	}
	if _, err := f.observer.ExecContext(ctx, string(ddl)); err != nil {
		t.Fatal(err)
	}
	before := registrationNativeFirstSnapshot20261108Read(t, f.observer)
	registrationNativeFirstWrite20261108(t, f, "before", before)
	if len(before.Rows) != 0 || before.Allocator != 1077 {
		t.Fatal("exact empty user71 baseline required")
	}
	return f
}

func registrationNativeFirstSnapshot20261108Read(t *testing.T, db *sql.DB) registrationNativeFirstSnapshot20261108 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out registrationNativeFirstSnapshot20261108
	var table string
	if err := db.QueryRowContext(ctx, "SHOW CREATE TABLE `user`").Scan(&table, &out.DDL); err != nil ||
		table != "user" || !registrationInsertDDLProven("user", out.DDL) {
		t.Fatal("full user71/index/NULL/default fingerprint differs")
	}
	var tables, triggers, routines, events int
	if err := db.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE()),(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE()),(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=DATABASE()),(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=DATABASE())").Scan(&tables, &triggers, &routines, &events); err != nil || tables != 1 || triggers != 0 || routines != 0 || events != 0 {
		t.Fatal("owned namespace is not exactly one untriggered user table")
	}
	if _, err := db.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='user'").Scan(&out.Allocator); err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryContext(ctx, "SELECT * FROM `user` ORDER BY userid")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out.Columns, err = rows.Columns()
	if err != nil || len(out.Columns) != 71 {
		t.Fatal("complete 71-column native projection required")
	}
	for rows.Next() {
		values := make([]any, len(out.Columns))
		dest := make([]any, len(values))
		for i := range dest {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		cells := make([]registrationNativeFirstCell20261108, len(values))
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
				t.Fatalf("unexpected native row transport %T", value)
			}
		}
		out.Rows = append(out.Rows, cells)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	return out
}

func registrationNativeFirstPlan20261108(t *testing.T) registrationWritePlan {
	t.Helper()
	plan, err := planRegistrationUserInsert(RegistrationInput{
		SiteID: 1000, Username: "native-user", Nickname: "native", Password: "native-test-only",
		Sex: "0", Mobile: "", Email: "", InitialMoney: -43, IP: "127.0.0.1", MaxPerPage: 300, Remark: "owned-native-fixture",
	})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func registrationNativeFirstClock20261108(t *testing.T, f *registrationNativeFirstFixture20261108, session registrationInsertSession, stage string) (time.Time, int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var raw, catalog, zone, uuid, isolation string
	var id int64
	var autocommit int
	if err := session.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP(6),CONNECTION_ID(),DATABASE(),@@session.time_zone,@@server_uuid,@@session.transaction_isolation,@@session.autocommit").
		Scan(&raw, &id, &catalog, &zone, &uuid, &isolation, &autocommit); err != nil {
		t.Fatal(err)
	}
	clock, err := time.ParseInLocation("2006-01-02 15:04:05.999999", raw, time.FixedZone("+08:00", 8*60*60))
	if err != nil || catalog != f.name || zone != "+08:00" || id <= 0 || autocommit != 1 || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" {
		t.Fatal("native held session/catalog/server clock profile differs")
	}
	// This records the outside-Tx session level, NOT the command's active Tx.
	registrationNativeFirstWrite20261108(t, f, stage, map[string]any{"clock": raw, "connection_id": id, "catalog": catalog, "zone": zone, "uuid": uuid, "session_isolation_outside_tx": isolation, "autocommit": autocommit})
	return clock, id
}

func registrationNativeFirstRows20261108Check(t *testing.T, snapshot registrationNativeFirstSnapshot20261108, wantRows int, earliest, latest time.Time) {
	t.Helper()
	if len(snapshot.Rows) != wantRows || snapshot.Allocator != 1078 {
		t.Fatal("independent observer disagrees with the expected row/allocator prefix")
	}
	want := make(map[string]registrationNativeFirstCell20261108, 71)
	for _, name := range strings.Fields("shenggao tizhong xingzuo aihao fenfuo zhiye city moneyname moneyregular sitename siteimg siteuptip sitedowntip siterowremark SaveUpFilesPath UpFileType CharFilter UAFilter MailServer MailServerUserName MailServerPassWord sitemoneyname SidTimeOut lvlNumer lvlTimeImg lvlRegular myBankTime chuiNiu endTime version HangBiaoShi bbsCount bbsReCount actionTime actionState") {
		want[name] = registrationNativeFirstCell20261108{Null: true}
	}
	// Independent fixed field/default expectations, not a copy of plan.args.
	for name, value := range map[string]string{
		"userid": "1077", "siteid": "1000", "username": "native-user", "nickname": "native",
		"password": "5CB6DF7E63A19A7F", "managerlvl": "02", "sex": "0", "age": "0",
		"mobile": "", "email": "", "money": "-43", "RegTime": "", "LastLoginIP": "127.0.0.1", "LastLoginTime": "",
		"LoginTimes": "1", "LockUser": "0", "headimg": "64.gif", "remark": "owned-native-fixture",
		"siteposition": "left", "sitelistflag": "1", "sitelist": "2", "sitetype": "1",
		"MaxPerPage_Default": "5", "MaxPerPage_Content": "300", "MaxFileSize": "100", "SessionTimeout": "0",
		"sitespace": "500", "myspace": "0", "siteRight": "0", "myBankMoney": "0", "expR": "0",
		"RMB": "0.0000", "siteVIP": "0", "ZoneCount": "0", "isCheck": "0", "TJCount": "0",
	} {
		want[name] = registrationNativeFirstCell20261108{Bytes: []byte(value)}
	}
	if len(want) != 71 || len(snapshot.Columns) != 71 {
		t.Fatal("native expected projection must cover all 71 distinct columns")
	}
	seen := make(map[string]bool, 71)
	var registered, loggedIn string
	for i, name := range snapshot.Columns {
		expected, ok := want[name]
		if !ok || seen[name] {
			t.Fatalf("unexpected/duplicate native column %q", name)
		}
		seen[name] = true
		if wantRows == 0 {
			continue
		}
		if len(snapshot.Rows[0]) != 71 {
			t.Fatal("native row must retain all 71 cells")
		}
		cell := snapshot.Rows[0][i]
		if name == "RegTime" || name == "LastLoginTime" {
			if cell.Null {
				t.Fatalf("native %s unexpectedly NULL", name)
			}
			if name == "RegTime" {
				registered = string(cell.Bytes)
			} else {
				loggedIn = string(cell.Bytes)
			}
			continue
		}
		if cell.Null != expected.Null || string(cell.Bytes) != string(expected.Bytes) {
			t.Fatalf("native column %s differs: NULL=%t bytes=%q; want NULL=%t bytes=%q", name, cell.Null, cell.Bytes, expected.Null, expected.Bytes)
		}
	}
	if wantRows == 0 {
		return
	}
	clock, err := time.ParseInLocation("2006-01-02 15:04:05", registered, earliest.Location())
	round := func(value time.Time) time.Time {
		minute := value.Truncate(time.Minute)
		if value.Sub(minute) >= 29*time.Second+998500*time.Microsecond {
			minute = minute.Add(time.Minute)
		}
		return minute
	}
	// Only this live MySQL sample is bracketed; no new source-engine clock proof.
	if err != nil || registered != loggedIn || clock.Second() != 0 || clock.Nanosecond() != 0 || latest.Before(earliest) || latest.Sub(earliest) > 30*time.Second || clock.Before(round(earliest)) || clock.After(round(latest)) {
		t.Fatal("native RegTime/LastLoginTime do not share a bracketed minute clock")
	}
}

func TestRegistrationNativeFirstUserSerial20261108(t *testing.T) {
	f := registrationNativeFirstFixture20261108New(t, "serial")
	f.actor = registrationNativeFirstOpen20261108(t, f.config)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := f.actor.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			t.Errorf("native held actor close: %v", err)
		}
	}()
	plan := registrationNativeFirstPlan20261108(t)
	firstClock, actorID := registrationNativeFirstClock20261108(t, f, conn, "actor-before")
	_, observerID := registrationNativeFirstClock20261108(t, f, f.observer, "observer-before")
	if actorID == observerID {
		t.Fatal("native observer must be a separate server connection")
	}
	started := time.Now()
	out, err := executeRegistrationUserCommand(ctx, conn, plan)
	registrationNativeFirstWrite20261108(t, f, "command", map[string]any{"result": out, "error": fmt.Sprint(err), "elapsed_ns": time.Since(started).Nanoseconds(), "plan": plan.args})
	if err != nil || out.Commit != registrationUserCommitConfirmed || out.Identity != 1077 {
		t.Fatal("native first-user command did not commit the expected first identity")
	}
	lastClock, _ := registrationNativeFirstClock20261108(t, f, f.observer, "observer-after")
	after := registrationNativeFirstSnapshot20261108Read(t, f.observer)
	registrationNativeFirstWrite20261108(t, f, "after", after)
	registrationNativeFirstRows20261108Check(t, after, 1, firstClock, lastClock)
	f.final, f.qualified = after, true
}

func TestRegistrationNativeFirstUserCommitFaults20261108(t *testing.T) {
	for _, mode := range []registrationNativeCommitProxyMode20261108{registrationNativeCommitBeforeForward20261108, registrationNativeCommitAfterServerOK20261108} {
		t.Run(mode.String(), func(t *testing.T) {
			f := registrationNativeFirstFixture20261108New(t, mode.String())
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			proxy, err := startRegistrationNativeCommitProxy20261108(ctx, "127.0.0.1:13306", mode, true)
			if err != nil {
				t.Fatal(err)
			}
			proxyClosed := false
			defer func() {
				if !proxyClosed {
					closeErr := proxy.Close()
					ledger := proxy.Ledger()
					if closeErr != nil || !ledger.OwnedGoroutinesStopped {
						t.Errorf("native failed-path proxy shutdown was not clean: %v", closeErr)
					}
					registrationNativeFirstWrite20261108(t, f, "failed-path-protocol", ledger)
				}
			}()
			config := f.config.Clone()
			config.Addr = proxy.Address()
			f.actor = registrationNativeFirstOpen20261108(t, config)
			conn, err := f.actor.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := conn.Close(); err != nil {
					t.Errorf("native held actor close: %v", err)
				}
			}()
			firstClock, actorID := registrationNativeFirstClock20261108(t, f, conn, "actor-before")
			_, observerID := registrationNativeFirstClock20261108(t, f, f.observer, "observer-before")
			if actorID == observerID {
				t.Fatal("native observer must be a separate server connection")
			}
			commandStarted := time.Now()
			out, commandErr := executeRegistrationUserCommand(ctx, conn, registrationNativeFirstPlan20261108(t))
			commandElapsed := time.Since(commandStarted)
			beforeClose := proxy.Ledger()
			closeErr := proxy.Close()
			proxyClosed = true
			ledger := proxy.Ledger()
			registrationNativeFirstWrite20261108(t, f, "command", map[string]any{"result": out, "error": fmt.Sprint(commandErr), "close_error": fmt.Sprint(closeErr), "elapsed_ns": commandElapsed.Nanoseconds(), "read_timeout_ns": config.ReadTimeout.Nanoseconds(), "write_timeout_ns": config.WriteTimeout.Nanoseconds(), "context_error": fmt.Sprint(ctx.Err())})
			registrationNativeFirstWrite20261108(t, f, "protocol-before-close", beforeClose)
			registrationNativeFirstWrite20261108(t, f, "protocol", ledger)
			if !errors.Is(commandErr, errRegistrationUserCommitUnknown) || out.Commit != registrationUserCommitUnknown || out.Identity != 1077 || closeErr != nil || !ledger.Observed || !ledger.Dropped || !ledger.OwnedGoroutinesStopped {
				t.Fatal("native COMMIT response loss was not classified as unknown without retry")
			}
			if !reflect.DeepEqual(ledger.CommitPacketWire, []byte{7, 0, 0, 0, 3, 'C', 'O', 'M', 'M', 'I', 'T'}) ||
				ledger.CommitPacketLength != len(ledger.CommitPacketWire) || ledger.CommitPacketSHA256 != fmt.Sprintf("%x", sha256.Sum256(ledger.CommitPacketWire)) ||
				!ledger.Completed || !ledger.OwnedWorkersJoined || !ledger.ClientClosed || !ledger.ServerClosed {
				t.Fatal("exact COMMIT wire bytes/hash or owned shutdown proof differs")
			}
			if mode == registrationNativeCommitBeforeForward20261108 {
				if ledger.Forwarded || ledger.ServerOK || !ledger.CommitDropped || ledger.ReplyDropped || len(ledger.ReplyPacketWire) != 0 || ledger.ReplyPacketLength != 0 || ledger.ReplyPacketSHA256 != "" {
					t.Fatal("before-forward fault was confused with a server-confirmed COMMIT")
				}
			} else if !ledger.Forwarded || !ledger.ServerOK || ledger.CommitDropped || !ledger.ReplyDropped {
				t.Fatal("after-server-OK fault lacks the actual retained server reply")
			} else {
				if ctx.Err() != nil || errors.Is(commandErr, context.Canceled) || errors.Is(commandErr, context.DeadlineExceeded) ||
					commandElapsed < config.ReadTimeout || commandElapsed > config.ReadTimeout+8*time.Second ||
					!beforeClose.ServerOK || !beforeClose.ReplyDropped || beforeClose.ClientClosed || beforeClose.ServerClosed || beforeClose.Completed || beforeClose.OwnedGoroutinesStopped || beforeClose.Error != "" {
					t.Fatal("withheld server OK did not end through bounded actor read I/O before proxy shutdown")
				}
				wire := ledger.ReplyPacketWire
				if len(wire) < 11 || len(wire) > registrationNativeCommitMaxPayload20261108+4 || wire[3] != 1 || wire[4] != 0 ||
					int(wire[0])|int(wire[1])<<8|int(wire[2])<<16 != len(wire)-4 ||
					ledger.ReplyPacketLength != len(wire) || ledger.ReplyPacketSHA256 != fmt.Sprintf("%x", sha256.Sum256(wire)) {
					t.Fatal("retained sequence1 server OK wire length/header/hash differs")
				}
			}
			lastClock, _ := registrationNativeFirstClock20261108(t, f, f.observer, "observer-after")
			after := registrationNativeFirstSnapshot20261108Read(t, f.observer)
			registrationNativeFirstWrite20261108(t, f, "after", after)
			wantRows := 0
			if mode == registrationNativeCommitAfterServerOK20261108 {
				wantRows = 1
			}
			registrationNativeFirstRows20261108Check(t, after, wantRows, firstClock, lastClock)
			f.final, f.qualified = after, true
		})
	}
}
