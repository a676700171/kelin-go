package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"testing"

	"kelin-go/internal/config"
)

type legacyGuardFakeConn struct {
	commands []string
	closed   bool
	execErr  error
}

func (c *legacyGuardFakeConn) Prepare(query string) (driver.Stmt, error) {
	c.commands = append(c.commands, "prepare:"+query)
	return &legacyGuardFakeStmt{conn: c}, nil
}
func (c *legacyGuardFakeConn) Close() error { c.closed = true; return nil }
func (c *legacyGuardFakeConn) Begin() (driver.Tx, error) {
	return nil, errors.New("controlled connection does not support transactions")
}
func (c *legacyGuardFakeConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	if c.execErr == driver.ErrSkip {
		return nil, c.execErr
	}
	c.commands = append(c.commands, "exec:"+query)
	if c.execErr != nil {
		return nil, c.execErr
	}
	return driver.RowsAffected(1), nil
}
func (c *legacyGuardFakeConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.commands = append(c.commands, "query:"+query)
	return legacyGuardEmptyRows{}, nil
}

type legacyGuardFakeStmt struct{ conn *legacyGuardFakeConn }

func (s *legacyGuardFakeStmt) Close() error  { return nil }
func (s *legacyGuardFakeStmt) NumInput() int { return -1 }
func (s *legacyGuardFakeStmt) Exec([]driver.Value) (driver.Result, error) {
	s.conn.commands = append(s.conn.commands, "stmt-exec")
	return driver.RowsAffected(1), nil
}
func (s *legacyGuardFakeStmt) Query([]driver.Value) (driver.Rows, error) {
	s.conn.commands = append(s.conn.commands, "stmt-query")
	return legacyGuardEmptyRows{}, nil
}

type legacyGuardEmptyRows struct{}

func (legacyGuardEmptyRows) Columns() []string         { return nil }
func (legacyGuardEmptyRows) Close() error              { return nil }
func (legacyGuardEmptyRows) Next([]driver.Value) error { return io.EOF }

func TestLegacyCommandGuardChecksEveryTextAndPreparedExecutionControlled(t *testing.T) {
	ctx := context.Background()
	raw := &legacyGuardFakeConn{}
	denied := false
	stop := errors.New("session changed")
	var checked []string
	guard := func(_ context.Context, actual driver.Conn, query string) error {
		if actual != raw {
			t.Fatal("guard received a replacement connection instead of actual driver session")
		}
		checked = append(checked, query)
		if denied {
			return stop
		}
		return nil
	}
	conn := &guardedLegacyConn{Conn: raw, guard: guard}
	if _, err := conn.ExecContext(ctx, "UPDATE original", nil); err != nil {
		t.Fatal(err)
	}
	rows, err := conn.QueryContext(ctx, "SELECT original", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = rows.Close()
	prepared, err := conn.PrepareContext(ctx, "INSERT original")
	if err != nil {
		t.Fatal(err)
	}
	stmt := prepared.(*guardedLegacyStmt)
	defer stmt.Close()
	if _, err := stmt.Exec(nil); err != nil {
		t.Fatal(err)
	}
	rows, err = stmt.QueryContext(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = rows.Close()
	if !reflect.DeepEqual(checked, []string{"UPDATE original", "SELECT original", "INSERT original", "INSERT original", "INSERT original"}) {
		t.Fatal("prepare/execution guard lost original SQL", checked)
	}
	before := len(raw.commands)
	denied = true
	for _, call := range []func() error{
		func() error { _, err := conn.ExecContext(ctx, "UPDATE rejected", nil); return err },
		func() error { _, err := conn.QueryContext(ctx, "SELECT rejected", nil); return err },
		func() error { _, err := conn.Prepare("PREPARE rejected"); return err },
		func() error { _, err := stmt.Exec(nil); return err },
		func() error { _, err := stmt.Query(nil); return err },
		func() error { _, err := stmt.ExecContext(ctx, nil); return err },
		func() error { _, err := stmt.QueryContext(ctx, nil); return err },
		func() error { return conn.Ping(ctx) },
		func() error { return conn.ResetSession(ctx) },
		func() error { _, err := conn.Begin(); return err },
		func() error { _, err := conn.BeginTx(ctx, driver.TxOptions{}); return err },
	} {
		if err := call(); !errors.Is(err, stop) {
			t.Fatal("guard failure was hidden", err)
		}
	}
	if len(raw.commands) != before {
		t.Fatal("a rejected command reached driver execution", raw.commands)
	}
}

type legacyGuardTransactionConn struct {
	legacyGuardFakeConn
	ctx     context.Context
	options driver.TxOptions
	begins  int
	tx      legacyGuardTransaction
}

func (c *legacyGuardTransactionConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	c.ctx, c.options = ctx, options
	c.begins++
	return &c.tx, nil
}

type legacyGuardTransaction struct{}

func (*legacyGuardTransaction) Commit() error   { return nil }
func (*legacyGuardTransaction) Rollback() error { return nil }

func TestLegacyCommandGuardTransactionOptionsForwardingControlled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	raw := &legacyGuardTransactionConn{}
	var queries []string
	conn := &guardedLegacyConn{Conn: raw, guard: func(actualCtx context.Context, actual driver.Conn, query string) error {
		if actualCtx != ctx || actual != raw {
			t.Fatal("transaction guard lost actual context or session")
		}
		queries = append(queries, query)
		return nil
	}}
	options := driver.TxOptions{Isolation: 4, ReadOnly: true}
	tx, err := conn.BeginTx(ctx, options)
	if err != nil || tx != &raw.tx || raw.ctx != ctx || raw.options != options || raw.begins != 1 || !reflect.DeepEqual(queries, []string{"BEGIN"}) {
		t.Fatal("transaction forwarding changed original options/context or result", tx, err)
	}
	_ = tx.Rollback()
	stop := errors.New("transactions refused")
	conn.guard = func(context.Context, driver.Conn, string) error { return stop }
	if tx, err := conn.BeginTx(ctx, options); tx != nil || !errors.Is(err, stop) || raw.begins != 1 {
		t.Fatal("transaction guard denial reached the raw driver", tx, err)
	}
}

func TestGuardedLegacyPoolRequiresGuardAndRetainsConstructedMatchedProofControlled(t *testing.T) {
	cfg := config.MySQL{Host: "127.0.0.1", Port: 13306, Database: "controlled", Username: "controlled",
		PasswordEnv: "KELIN_GUARDED_COMMAND_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	if db, err := OpenGuardedLegacyCommandPool(cfg, nil); err == nil || db != nil {
		t.Fatal("missing guard became a silently unguarded pool")
	}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	guardCalls := 0
	db, err := OpenGuardedLegacyCommandPool(cfg, func(context.Context, driver.Conn, string) error {
		guardCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if !LegacyCommandUsesMatchedRows(db) || guardCalls != 0 {
		t.Fatal("constructed CLIENT_FOUND_ROWS proof lost or lazy pool accessed a database")
	}
	query, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer query.Close()
	if LegacyCommandUsesMatchedRows(query) {
		t.Fatal("ordinary query pool enlarged the legacy command admission domain")
	}
}

func TestLegacyCommandObserverRetainsActualResultErrorAndSkipsPrepareFallbackControlled(t *testing.T) {
	ctx := context.Background()
	raw := &legacyGuardFakeConn{}
	guard := func(context.Context, driver.Conn, string) error { return nil }
	args := []driver.NamedValue{{Ordinal: 1, Value: []byte("original")}}
	observed := 0
	observer := func(actualCtx context.Context, actual driver.Conn, query string, values []driver.NamedValue, result driver.Result, err error) {
		observed++
		if actualCtx != ctx || actual != raw || query != "INSERT original" || len(raw.commands) == 0 || !reflect.DeepEqual(values, args) {
			t.Fatal("observer lost actual context/session/SQL/arguments or ran before execution")
		}
		if err != raw.execErr {
			t.Fatal("observer error differs from actual execution", err)
		}
		if err == nil {
			count, e := result.RowsAffected()
			if e != nil || count != 1 {
				t.Fatal("observer replaced actual affected count", count, e)
			}
		} else if result != nil {
			t.Fatal("failed driver execution acquired fabricated result")
		}
		values[0].Value.([]byte)[0] = 'X'
		values[0].Ordinal = 99
	}
	conn := &guardedLegacyConn{Conn: raw, guard: guard, observer: observer}
	result, err := conn.ExecContext(ctx, "INSERT original", args)
	if err != nil || result == nil || observed != 1 || string(args[0].Value.([]byte)) != "original" || args[0].Ordinal != 1 {
		t.Fatal("observer changed caller result or input arguments", result, err, args)
	}
	boom := errors.New("actual execution failed")
	raw.execErr = boom
	if result, err := conn.ExecContext(ctx, "INSERT original", args); result != nil || !errors.Is(err, boom) || observed != 2 {
		t.Fatal("observer hid native failure", result, err, observed)
	}
	raw.execErr = driver.ErrSkip
	if _, err := conn.ExecContext(ctx, "INSERT original", args); err != driver.ErrSkip || observed != 2 {
		t.Fatal("non-executed fallback produced a false completed-command observation", err, observed)
	}
	raw.execErr = nil
	prepared, err := conn.PrepareContext(ctx, "INSERT original")
	if err != nil {
		t.Fatal(err)
	}
	defer prepared.Close()
	if _, err := prepared.(driver.StmtExecContext).ExecContext(ctx, args); err != nil || observed != 3 {
		t.Fatal("actual prepared execution was not observed once", err, observed)
	}
}
