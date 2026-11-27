package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

const registrationUserCommandClock20261108 = "TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00'))"
const registrationUserCommandInsertSQL20261108 = "INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark,RegTime,LastLoginTime) VALUES (?,?,?,?,?,?,?,?,?,?,?,?," + registrationUserCommandClock20261108 + "," + registrationUserCommandClock20261108 + ")"
const registrationUserCommandLockSQL20261108 = "SELECT userid,username FROM `user` FORCE INDEX (PRIMARY) ORDER BY userid FOR UPDATE"
const registrationUserCommandSessionSQL20261108 = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"
const registrationUserCommandAllocatorSQL20261108 = "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='user' AND TABLE_TYPE='BASE TABLE'"

// This driver delegates to sqlmock but observes the real database/sql Conn/Tx
// lifecycle. It is not evidence of native lock, allocator, or COMMIT semantics.
type registrationUserCommandTrace20261108 struct {
	mu       sync.Mutex
	events   []string
	active   bool
	options  []driver.TxOptions
	beginCtx context.Context
}

func (tr *registrationUserCommandTrace20261108) add(name string, requireTx bool) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if requireTx && !tr.active {
		name = "outside-tx:" + name
	}
	tr.events = append(tr.events, name)
}

func (tr *registrationUserCommandTrace20261108) snapshot() ([]string, []driver.TxOptions, context.Context) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]string(nil), tr.events...), append([]driver.TxOptions(nil), tr.options...), tr.beginCtx
}

func registrationUserCommandSQLStep20261108(query string) string {
	switch query {
	case registrationUserCommandLockSQL20261108:
		return "lock"
	case registrationUserCommandSessionSQL20261108:
		return "session"
	case "SHOW CREATE TABLE `user`":
		return "ddl"
	case "SHOW GRANTS":
		return "grants"
	case "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'":
		return "triggers"
	case "SELECT @@session.auto_increment_increment,@@session.auto_increment_offset":
		return "identity-session"
	case "SET SESSION information_schema_stats_expiry=0":
		return "stats"
	case registrationUserCommandAllocatorSQL20261108:
		return "allocator"
	case "SELECT @@session.max_allowed_packet":
		return "packet"
	case registrationUserCommandInsertSQL20261108:
		return "insert"
	default:
		return "unexpected-sql:" + query
	}
}

type registrationUserCommandConnector20261108 struct {
	base  driver.Driver
	dsn   string
	trace *registrationUserCommandTrace20261108
}

func (c registrationUserCommandConnector20261108) Driver() driver.Driver { return c.base }

func (c registrationUserCommandConnector20261108) Connect(context.Context) (driver.Conn, error) {
	conn, err := c.base.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return &registrationUserCommandDriverConn20261108{Conn: conn, trace: c.trace}, nil
}

type registrationUserCommandDriverConn20261108 struct {
	driver.Conn
	trace *registrationUserCommandTrace20261108
}

func (c *registrationUserCommandDriverConn20261108) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	c.trace.mu.Lock()
	c.trace.events = append(c.trace.events, "begin")
	c.trace.options = append(c.trace.options, opts)
	c.trace.beginCtx = ctx
	c.trace.mu.Unlock()
	tx, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	c.trace.mu.Lock()
	c.trace.active = true
	c.trace.mu.Unlock()
	return &registrationUserCommandDriverTx20261108{Tx: tx, trace: c.trace}, nil
}

func (c *registrationUserCommandDriverConn20261108) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.trace.add(registrationUserCommandSQLStep20261108(query), true)
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

func (c *registrationUserCommandDriverConn20261108) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.trace.add(registrationUserCommandSQLStep20261108(query), true)
	result, err := c.Conn.(driver.ExecerContext).ExecContext(ctx, query, args)
	if err != nil || result == nil || query != registrationUserCommandInsertSQL20261108 {
		return result, err
	}
	return registrationUserCommandObservedResult20261108{Result: result, trace: c.trace}, nil
}

type registrationUserCommandDriverTx20261108 struct {
	driver.Tx
	trace *registrationUserCommandTrace20261108
}

func (tx *registrationUserCommandDriverTx20261108) finish(name string, action func() error) error {
	tx.trace.add(name, true)
	err := action()
	tx.trace.mu.Lock()
	tx.trace.active = false
	tx.trace.mu.Unlock()
	return err
}

func (tx *registrationUserCommandDriverTx20261108) Commit() error {
	return tx.finish("commit", tx.Tx.Commit)
}

func (tx *registrationUserCommandDriverTx20261108) Rollback() error {
	return tx.finish("rollback", tx.Tx.Rollback)
}

type registrationUserCommandObservedResult20261108 struct {
	driver.Result
	trace *registrationUserCommandTrace20261108
}

func (r registrationUserCommandObservedResult20261108) LastInsertId() (int64, error) {
	r.trace.add("identity", true)
	return r.Result.LastInsertId()
}

func (r registrationUserCommandObservedResult20261108) RowsAffected() (int64, error) {
	r.trace.add("unexpected-rows-affected", true)
	return r.Result.RowsAffected()
}

type registrationUserCommandResult20261108 struct {
	id     int64
	err    error
	cancel context.CancelFunc
	trace  *registrationUserCommandTrace20261108
}

func (r registrationUserCommandResult20261108) LastInsertId() (int64, error) {
	if r.cancel != nil {
		r.cancel()
		r.trace.add("cancel-original-context", true)
	}
	return r.id, r.err
}

func (r registrationUserCommandResult20261108) RowsAffected() (int64, error) { return 1, nil }

var registrationUserCommandDSN20261108 atomic.Uint64

func registrationUserCommandFixture20261108(t *testing.T) (*sql.Conn, sqlmock.Sqlmock, *registrationUserCommandTrace20261108) {
	t.Helper()
	dsn := fmt.Sprintf("registration-user-command-20261108-%d", registrationUserCommandDSN20261108.Add(1))
	base, mock, err := sqlmock.NewWithDSN(dsn, sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	trace := &registrationUserCommandTrace20261108{}
	db := sql.OpenDB(registrationUserCommandConnector20261108{base: base.Driver(), dsn: dsn, trace: trace})
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(context.Background())
	if err != nil {
		_ = db.Close()
		_ = base.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		// NewWithDSN's Ping and the connector each opened one mock connection.
		mock.ExpectClose()
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
		if err := base.Close(); err != nil {
			t.Error(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return conn, mock, trace
}

func registrationUserCommandPlan20261108() registrationWritePlan {
	return registrationWritePlan{table: "user", query: registrationUserCommandInsertSQL20261108, args: []any{
		int64(7), "member", "newbie", "ECD0E0F08EAB7690", "02", int64(0),
		"13", "member@example.test", int64(8), "127.0.0.1", int64(100), "remark",
	}}
}

func registrationUserCommandDDL20261108(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/online_visit_user_20261107.sql")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "97D1F1AA1E68727E07C8289C0CAC91A0CA8B5A74C4C2F3D15421024B1E48F524" {
		t.Fatal("frozen complete user DDL fixture changed")
	}
	return strings.TrimSuffix(string(raw), "\n")
}

func registrationUserCommandExpectLock20261108(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(registrationUserCommandLockSQL20261108).WithoutArgs().WillReturnRows(rows).RowsWillBeClosed()
}

func registrationUserCommandExpectProfile20261108(t *testing.T, mock sqlmock.Sqlmock, fail string, failure error) []string {
	t.Helper()
	steps := []struct {
		name, sql string
		rows      *sqlmock.Rows
		exec      bool
	}{
		{"session", registrationUserCommandSessionSQL20261108, sqlmock.NewRows([]string{"mode", "zone", "autocommit", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "2026-11-08 12:00:00.000000", "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE"), false},
		{"ddl", "SHOW CREATE TABLE `user`", sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", registrationUserCommandDDL20261108(t)), false},
		{"grants", "SHOW GRANTS", sqlmock.NewRows([]string{"grant"}).AddRow("GRANT INSERT, TRIGGER ON `fixture`.`user` TO 'actor'@'localhost'"), false},
		{"triggers", "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'", sqlmock.NewRows([]string{"count"}).AddRow(0), false},
		{"identity-session", "SELECT @@session.auto_increment_increment,@@session.auto_increment_offset", sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1), false},
		{"stats", "SET SESSION information_schema_stats_expiry=0", nil, true},
		{"allocator", registrationUserCommandAllocatorSQL20261108, sqlmock.NewRows([]string{"allocator"}).AddRow(int64(1077)), false},
		{"packet", "SELECT @@session.max_allowed_packet", sqlmock.NewRows([]string{"packet"}).AddRow(uint64(1 << 20)), false},
	}
	var names []string
	for _, step := range steps {
		names = append(names, step.name)
		if step.exec {
			expect := mock.ExpectExec(step.sql).WithoutArgs()
			if step.name == fail {
				expect.WillReturnError(failure)
				return names
			}
			expect.WillReturnResult(sqlmock.NewResult(0, 0))
		} else {
			expect := mock.ExpectQuery(step.sql).WithoutArgs()
			if step.name == fail {
				expect.WillReturnError(failure)
				return names
			}
			expect.WillReturnRows(step.rows).RowsWillBeClosed()
		}
	}
	return names
}

func registrationUserCommandExpectInsert20261108(mock sqlmock.Sqlmock, plan registrationWritePlan) *sqlmock.ExpectedExec {
	args := make([]driver.Value, len(plan.args))
	for i, arg := range plan.args {
		args[i] = arg
	}
	return mock.ExpectExec(registrationUserCommandInsertSQL20261108).WithArgs(args...)
}

func registrationUserCommandWantTrace20261108(t *testing.T, trace *registrationUserCommandTrace20261108, want []string) {
	t.Helper()
	events, options, beginCtx := trace.snapshot()
	if strings.Join(events, ",") != strings.Join(want, ",") {
		t.Fatalf("command SQL/lifecycle order=%v want=%v", events, want)
	}
	if len(want) == 0 {
		if len(options) != 0 || beginCtx != nil {
			t.Fatal("invalid preflight began a transaction")
		}
		return
	}
	if !reflect.DeepEqual(options, []driver.TxOptions{{Isolation: driver.IsolationLevel(sql.LevelSerializable)}}) ||
		beginCtx == nil || beginCtx.Done() != nil || beginCtx.Err() != nil {
		t.Fatalf("begin was not one writable SERIALIZABLE detached context: options=%v context=%v", options, beginCtx)
	}
	if _, deadline := beginCtx.Deadline(); deadline {
		t.Fatal("BeginTx retained a caller cancellation deadline")
	}
}

func TestRegistrationUserCommandConfirmedIdentity20261108(t *testing.T) {
	identityFailure := errors.New("identity extraction failed")
	for _, tc := range []struct {
		name string
		id   int64
		err  error
	}{
		{"success", 501, nil},
		{"success-max-ID", math.MaxInt64, nil},
		{"ID-error-zero", 0, identityFailure},
		{"ID-error-known", 501, identityFailure},
		{"zero-ID-still-commit", 0, nil},
		{"negative-ID-still-commit", -1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, mock, trace := registrationUserCommandFixture20261108(t)
			plan := registrationUserCommandPlan20261108()
			mock.ExpectBegin()
			registrationUserCommandExpectLock20261108(mock, sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(-1), nil).AddRow(int64(0), "other"))
			profile := registrationUserCommandExpectProfile20261108(t, mock, "", nil)
			registrationUserCommandExpectInsert20261108(mock, plan).WillReturnResult(registrationUserCommandResult20261108{id: tc.id, err: tc.err})
			mock.ExpectCommit()
			out, err := executeRegistrationUserCommand(context.Background(), conn, plan)
			if out.Identity != tc.id || out.Commit != registrationUserCommitConfirmed {
				t.Fatalf("confirmed result=%+v err=%v", out, err)
			}
			switch {
			case tc.err != nil:
				if !errors.Is(err, tc.err) {
					t.Fatal("identity error lost after COMMIT", err)
				}
			case tc.id <= 0:
				if !errors.Is(err, ErrRegistrationWritePending) {
					t.Fatal("unsupported identity reported valid", err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
			}
			want := append([]string{"begin", "lock"}, profile...)
			registrationUserCommandWantTrace20261108(t, trace, append(want, "insert", "identity", "commit"))
		})
	}
}

func TestRegistrationUserCommandCommitUnknown20261108(t *testing.T) {
	commitFailure, identityFailure := errors.New("COMMIT reply lost"), errors.New("identity unavailable")
	for _, identityErr := range []error{nil, identityFailure} {
		t.Run(fmt.Sprintf("identity-error-%v", identityErr != nil), func(t *testing.T) {
			conn, mock, trace := registrationUserCommandFixture20261108(t)
			plan := registrationUserCommandPlan20261108()
			mock.ExpectBegin()
			registrationUserCommandExpectLock20261108(mock, sqlmock.NewRows([]string{"userid", "username"}))
			profile := registrationUserCommandExpectProfile20261108(t, mock, "", nil)
			registrationUserCommandExpectInsert20261108(mock, plan).WillReturnResult(registrationUserCommandResult20261108{id: 501, err: identityErr})
			mock.ExpectCommit().WillReturnError(commitFailure)
			out, err := executeRegistrationUserCommand(context.Background(), conn, plan)
			if out.Identity != 501 || out.Commit != registrationUserCommitUnknown ||
				!errors.Is(err, errRegistrationUserCommitUnknown) || !errors.Is(err, commitFailure) ||
				(identityErr != nil && !errors.Is(err, identityErr)) {
				t.Fatalf("unknown COMMIT lost state/error: out=%+v err=%v", out, err)
			}
			want := append([]string{"begin", "lock"}, profile...)
			registrationUserCommandWantTrace20261108(t, trace, append(want, "insert", "identity", "commit"))
		})
	}
}

func TestRegistrationUserCommandCanceledDuringIdentityStillCommits20261108(t *testing.T) {
	identityFailure := errors.New("identity failed after cancellation")
	for _, identityErr := range []error{nil, identityFailure} {
		t.Run(fmt.Sprintf("identity-error-%v", identityErr != nil), func(t *testing.T) {
			conn, mock, trace := registrationUserCommandFixture20261108(t)
			plan := registrationUserCommandPlan20261108()
			type key struct{}
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), key{}, "retained"))
			defer cancel()
			mock.ExpectBegin()
			registrationUserCommandExpectLock20261108(mock, sqlmock.NewRows([]string{"userid", "username"}))
			profile := registrationUserCommandExpectProfile20261108(t, mock, "", nil)
			registrationUserCommandExpectInsert20261108(mock, plan).WillReturnResult(registrationUserCommandResult20261108{id: 501, err: identityErr, cancel: cancel, trace: trace})
			mock.ExpectCommit()
			out, err := executeRegistrationUserCommand(ctx, conn, plan)
			if ctx.Err() != context.Canceled || out.Identity != 501 || out.Commit != registrationUserCommitConfirmed ||
				(identityErr == nil && err != nil) || (identityErr != nil && !errors.Is(err, identityErr)) {
				t.Fatalf("INSERT success canceled into automatic rollback: out=%+v err=%v ctx=%v", out, err, ctx.Err())
			}
			want := append([]string{"begin", "lock"}, profile...)
			registrationUserCommandWantTrace20261108(t, trace, append(want, "insert", "identity", "cancel-original-context", "commit"))
			_, _, beginCtx := trace.snapshot()
			if beginCtx.Value(key{}) != "retained" {
				t.Fatal("detached transaction lost caller context values")
			}
		})
	}
}

func TestRegistrationUserCommandLockFailureRollback20261108(t *testing.T) {
	failure := errors.New("locking range error")
	for _, tc := range []struct {
		name string
		rows *sqlmock.Rows
		want error
	}{
		{"conflict", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "MEMBER "), ErrRegistrationWritePending},
		{"late-row-error", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "member").AddRow(int64(2), "other").RowError(1, failure), failure},
		{"late-order-error", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "member").AddRow(int64(1), nil), ErrRegistrationWritePending},
		{"late-transport-error", sqlmock.NewRows([]string{"userid", "username"}).AddRow(int64(1), "member").AddRow(int64(2), string([]byte{0xff})), ErrRegistrationWritePending},
		{"close-error", sqlmock.NewRows([]string{"userid", "username"}).CloseError(failure), failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, mock, trace := registrationUserCommandFixture20261108(t)
			mock.ExpectBegin()
			registrationUserCommandExpectLock20261108(mock, tc.rows)
			mock.ExpectRollback()
			out, err := executeRegistrationUserCommand(context.Background(), conn, registrationUserCommandPlan20261108())
			if out.Identity != 0 || out.Commit != registrationUserCommitNotAttempted || !errors.Is(err, tc.want) {
				t.Fatalf("failed lock advanced: out=%+v err=%v want=%v", out, err, tc.want)
			}
			registrationUserCommandWantTrace20261108(t, trace, []string{"begin", "lock", "rollback"})
		})
	}
	t.Run("query-error", func(t *testing.T) {
		conn, mock, trace := registrationUserCommandFixture20261108(t)
		mock.ExpectBegin()
		mock.ExpectQuery(registrationUserCommandLockSQL20261108).WithoutArgs().WillReturnError(failure)
		mock.ExpectRollback()
		out, err := executeRegistrationUserCommand(context.Background(), conn, registrationUserCommandPlan20261108())
		if out.Identity != 0 || out.Commit != registrationUserCommitNotAttempted || !errors.Is(err, failure) {
			t.Fatalf("lock query failure advanced: out=%+v err=%v", out, err)
		}
		registrationUserCommandWantTrace20261108(t, trace, []string{"begin", "lock", "rollback"})
	})
}

func TestRegistrationUserCommandProfileAndExecFailures20261108(t *testing.T) {
	failure := errors.New("first command guard/INSERT error")
	for _, fail := range []string{"session", "ddl", "grants", "triggers", "identity-session", "stats", "allocator", "packet", "insert"} {
		t.Run(fail, func(t *testing.T) {
			conn, mock, trace := registrationUserCommandFixture20261108(t)
			plan := registrationUserCommandPlan20261108()
			mock.ExpectBegin()
			registrationUserCommandExpectLock20261108(mock, sqlmock.NewRows([]string{"userid", "username"}))
			profile := registrationUserCommandExpectProfile20261108(t, mock, fail, failure)
			want := append([]string{"begin", "lock"}, profile...)
			if fail == "insert" {
				registrationUserCommandExpectInsert20261108(mock, plan).WillReturnError(failure)
				want = append(want, "insert")
			}
			mock.ExpectRollback()
			out, err := executeRegistrationUserCommand(context.Background(), conn, plan)
			if out.Identity != 0 || out.Commit != registrationUserCommitNotAttempted || !errors.Is(err, failure) {
				t.Fatalf("guard/INSERT failure advanced: out=%+v err=%v", out, err)
			}
			if fail == "insert" && !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatal("failed INSERT lost compatibility pending", err)
			}
			registrationUserCommandWantTrace20261108(t, trace, append(want, "rollback"))
		})
	}
	t.Run("strict-profile-rejected", func(t *testing.T) {
		conn, mock, trace := registrationUserCommandFixture20261108(t)
		mock.ExpectBegin()
		registrationUserCommandExpectLock20261108(mock, sqlmock.NewRows([]string{"userid", "username"}))
		mock.ExpectQuery(registrationUserCommandSessionSQL20261108).WithoutArgs().WillReturnRows(
			sqlmock.NewRows([]string{"mode", "zone", "autocommit", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("", "+08:00", 1, "2026-11-08 12:00:00", "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE")).RowsWillBeClosed()
		mock.ExpectRollback()
		out, err := executeRegistrationUserCommand(context.Background(), conn, registrationUserCommandPlan20261108())
		if out.Identity != 0 || out.Commit != registrationUserCommitNotAttempted || !errors.Is(err, ErrRegistrationWritePending) {
			t.Fatalf("bad profile advanced: out=%+v err=%v", out, err)
		}
		registrationUserCommandWantTrace20261108(t, trace, []string{"begin", "lock", "session", "rollback"})
	})
}

func TestRegistrationUserCommandRollbackErrorJoined20261108(t *testing.T) {
	primary, rollback := errors.New("primary command failure"), errors.New("rollback failed")
	for _, at := range []string{"lock", "session", "insert"} {
		t.Run(at, func(t *testing.T) {
			conn, mock, trace := registrationUserCommandFixture20261108(t)
			plan := registrationUserCommandPlan20261108()
			mock.ExpectBegin()
			want := []string{"begin", "lock"}
			if at == "lock" {
				mock.ExpectQuery(registrationUserCommandLockSQL20261108).WithoutArgs().WillReturnError(primary)
			} else {
				registrationUserCommandExpectLock20261108(mock, sqlmock.NewRows([]string{"userid", "username"}))
				want = append(want, registrationUserCommandExpectProfile20261108(t, mock, at, primary)...)
				if at == "insert" {
					registrationUserCommandExpectInsert20261108(mock, plan).WillReturnError(primary)
					want = append(want, "insert")
				}
			}
			mock.ExpectRollback().WillReturnError(rollback)
			out, err := executeRegistrationUserCommand(context.Background(), conn, plan)
			if out.Identity != 0 || out.Commit != registrationUserCommitNotAttempted || !errors.Is(err, primary) || !errors.Is(err, rollback) {
				t.Fatalf("rollback overwrote primary error: out=%+v err=%v", out, err)
			}
			registrationUserCommandWantTrace20261108(t, trace, append(want, "rollback"))
		})
	}
}

func TestRegistrationUserCommandInvalidPlanNoSQL20261108(t *testing.T) {
	type change struct {
		name   string
		mutate func(*registrationWritePlan)
	}
	changes := []change{
		{"wrong-table", func(p *registrationWritePlan) { p.table = "wap_message" }},
		{"wrong-query", func(p *registrationWritePlan) { p.query += ";" }},
		{"nil-args", func(p *registrationWritePlan) { p.args = nil }},
		{"eleven-args", func(p *registrationWritePlan) { p.args = p.args[:11] }},
		{"thirteen-args", func(p *registrationWritePlan) { p.args = append(p.args, int64(1)) }},
		{"sex-underflow", func(p *registrationWritePlan) { p.args[5] = int64(math.MinInt16) - 1 }},
		{"sex-overflow", func(p *registrationWritePlan) { p.args[5] = int64(math.MaxInt16) + 1 }},
		{"page-underflow", func(p *registrationWritePlan) { p.args[10] = int64(math.MinInt32) - 1 }},
		{"page-overflow", func(p *registrationWritePlan) { p.args[10] = int64(math.MaxInt32) + 1 }},
		{"manager-not-02", func(p *registrationWritePlan) { p.args[4] = "03" }},
		{"manager-no-leading-zero", func(p *registrationWritePlan) { p.args[4] = "2" }},
	}
	for _, index := range []int{0, 5, 8, 10} {
		for _, wrong := range []any{nil, int(1), int32(1), uint64(1), float64(1), "1"} {
			changes = append(changes, change{fmt.Sprintf("integer-%d-type-%T", index, wrong), func(p *registrationWritePlan) { p.args[index] = wrong }})
		}
	}
	for _, field := range []struct{ index, width int }{{1, 50}, {2, 16}, {3, 20}, {4, 2}, {6, 15}, {7, 50}, {9, 20}, {11, 50}} {
		changes = append(changes,
			change{fmt.Sprintf("text-%d-type", field.index), func(p *registrationWritePlan) { p.args[field.index] = []byte("x") }},
			change{fmt.Sprintf("text-%d-UTF8", field.index), func(p *registrationWritePlan) { p.args[field.index] = string([]byte{0xff}) }},
			change{fmt.Sprintf("text-%d-width", field.index), func(p *registrationWritePlan) { p.args[field.index] = strings.Repeat("x", field.width+1) }},
			change{fmt.Sprintf("text-%d-UTF16-width", field.index), func(p *registrationWritePlan) { p.args[field.index] = strings.Repeat("\U0001f600", field.width/2+1) }})
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			conn, _, trace := registrationUserCommandFixture20261108(t)
			plan := registrationUserCommandPlan20261108()
			tc.mutate(&plan)
			out, err := executeRegistrationUserCommand(context.Background(), conn, plan)
			if out.Identity != 0 || out.Commit != registrationUserCommitNotAttempted || !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatalf("invalid plan reached SQL: out=%+v err=%v", out, err)
			}
			registrationUserCommandWantTrace20261108(t, trace, nil)
		})
	}
	t.Run("nil-connection", func(t *testing.T) {
		out, err := executeRegistrationUserCommand(context.Background(), nil, registrationUserCommandPlan20261108())
		if out.Identity != 0 || out.Commit != registrationUserCommitNotAttempted || !errors.Is(err, ErrRegistrationWritePending) {
			t.Fatalf("missing held connection accepted: out=%+v err=%v", out, err)
		}
	})
}

func TestRegistrationUserCommandEarlyContextAndBeginErrors20261108(t *testing.T) {
	for _, name := range []string{"canceled", "expired", "begin-error"} {
		t.Run(name, func(t *testing.T) {
			conn, mock, trace := registrationUserCommandFixture20261108(t)
			ctx := context.Background()
			wantErr := errors.New("begin failed")
			var wantTrace []string
			switch name {
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				wantErr = context.Canceled
			case "expired":
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, time.Unix(0, 0))
				defer cancel()
				wantErr = context.DeadlineExceeded
			case "begin-error":
				mock.ExpectBegin().WillReturnError(wantErr)
				wantTrace = []string{"begin"}
			}
			out, err := executeRegistrationUserCommand(ctx, conn, registrationUserCommandPlan20261108())
			if out.Identity != 0 || out.Commit != registrationUserCommitNotAttempted || !errors.Is(err, wantErr) {
				t.Fatalf("early failure changed: out=%+v err=%v want=%v", out, err, wantErr)
			}
			registrationUserCommandWantTrace20261108(t, trace, wantTrace)
		})
	}
}
