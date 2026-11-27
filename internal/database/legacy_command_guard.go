package database

import (
	"context"
	"database/sql/driver"
	"errors"
)

// The connection is the underlying MySQL session, so guard metadata queries
// do not recurse through this wrapper. Empty query denotes a session check.
type LegacyCommandGuard func(context.Context, driver.Conn, string) error

// Observer reads an actual completed driver execution. It cannot replace the
// result or error, and must not mutate the session or issue business writes.
type LegacyCommandObserver func(context.Context, driver.Conn, string, []driver.NamedValue, driver.Result, error)

type guardedLegacyConnector struct {
	inner    driver.Connector
	guard    LegacyCommandGuard
	observer LegacyCommandObserver
}

func (c *guardedLegacyConnector) Driver() driver.Driver { return c.inner.Driver() }

func (c *guardedLegacyConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.guard(ctx, conn, ""); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &guardedLegacyConn{Conn: conn, guard: c.guard, observer: c.observer}, nil
}

type guardedLegacyConn struct {
	driver.Conn
	guard    LegacyCommandGuard
	observer LegacyCommandObserver
}

func (c *guardedLegacyConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *guardedLegacyConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	if err := c.guard(ctx, c.Conn, "BEGIN"); err != nil {
		return nil, err
	}
	if beginner, ok := c.Conn.(driver.ConnBeginTx); ok {
		return beginner.BeginTx(ctx, options)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if options.Isolation != 0 {
		return nil, errors.New("sql: driver does not support non-default isolation level")
	}
	if options.ReadOnly {
		return nil, errors.New("sql: driver does not support read-only transactions")
	}
	return c.Conn.Begin()
}

func (c *guardedLegacyConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := c.guard(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	if executor, ok := c.Conn.(driver.ExecerContext); ok {
		result, err := executor.ExecContext(ctx, query, args)
		observeLegacyCommand(c.observer, ctx, c.Conn, query, args, result, err)
		return result, err
	}
	return nil, driver.ErrSkip
}

func (c *guardedLegacyConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := c.guard(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	if reader, ok := c.Conn.(driver.QueryerContext); ok {
		return reader.QueryContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (c *guardedLegacyConn) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

func (c *guardedLegacyConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if err := c.guard(ctx, c.Conn, query); err != nil {
		return nil, err
	}
	var stmt driver.Stmt
	var err error
	if preparer, ok := c.Conn.(driver.ConnPrepareContext); ok {
		stmt, err = preparer.PrepareContext(ctx, query)
	} else {
		stmt, err = c.Conn.Prepare(query)
	}
	if err != nil {
		return nil, err
	}
	return &guardedLegacyStmt{Stmt: stmt, conn: c.Conn, guard: c.guard, query: query, observer: c.observer}, nil
}

func (c *guardedLegacyConn) CheckNamedValue(value *driver.NamedValue) error {
	if checker, ok := c.Conn.(driver.NamedValueChecker); ok {
		return checker.CheckNamedValue(value)
	}
	return driver.ErrSkip
}

func (c *guardedLegacyConn) Ping(ctx context.Context) error {
	if err := c.guard(ctx, c.Conn, ""); err != nil {
		return err
	}
	if pinger, ok := c.Conn.(driver.Pinger); ok {
		return pinger.Ping(ctx)
	}
	return nil
}

func (c *guardedLegacyConn) ResetSession(ctx context.Context) error {
	if resetter, ok := c.Conn.(driver.SessionResetter); ok {
		if err := resetter.ResetSession(ctx); err != nil {
			return err
		}
	}
	return c.guard(ctx, c.Conn, "")
}

func (c *guardedLegacyConn) IsValid() bool {
	if validator, ok := c.Conn.(driver.Validator); ok {
		return validator.IsValid()
	}
	return true
}

type guardedLegacyStmt struct {
	driver.Stmt
	conn     driver.Conn
	guard    LegacyCommandGuard
	query    string
	observer LegacyCommandObserver
}

func (s *guardedLegacyStmt) Exec(args []driver.Value) (driver.Result, error) {
	if err := s.guard(context.Background(), s.conn, s.query); err != nil {
		return nil, err
	}
	result, err := s.Stmt.Exec(args)
	observeLegacyCommand(s.observer, context.Background(), s.conn, s.query, legacyCommandNamedValues(args), result, err)
	return result, err
}

func (s *guardedLegacyStmt) Query(args []driver.Value) (driver.Rows, error) {
	if err := s.guard(context.Background(), s.conn, s.query); err != nil {
		return nil, err
	}
	return s.Stmt.Query(args)
}

func (s *guardedLegacyStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	if err := s.guard(ctx, s.conn, s.query); err != nil {
		return nil, err
	}
	if executor, ok := s.Stmt.(driver.StmtExecContext); ok {
		result, err := executor.ExecContext(ctx, args)
		observeLegacyCommand(s.observer, ctx, s.conn, s.query, args, result, err)
		return result, err
	}
	values, err := guardedLegacyValues(ctx, args)
	if err != nil {
		return nil, err
	}
	result, err := s.Stmt.Exec(values)
	observeLegacyCommand(s.observer, ctx, s.conn, s.query, args, result, err)
	return result, err
}

func (s *guardedLegacyStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if err := s.guard(ctx, s.conn, s.query); err != nil {
		return nil, err
	}
	if reader, ok := s.Stmt.(driver.StmtQueryContext); ok {
		return reader.QueryContext(ctx, args)
	}
	values, err := guardedLegacyValues(ctx, args)
	if err != nil {
		return nil, err
	}
	return s.Stmt.Query(values)
}

func (s *guardedLegacyStmt) CheckNamedValue(value *driver.NamedValue) error {
	if checker, ok := s.Stmt.(driver.NamedValueChecker); ok {
		return checker.CheckNamedValue(value)
	}
	return driver.ErrSkip
}

func (s *guardedLegacyStmt) ColumnConverter(index int) driver.ValueConverter {
	if converter, ok := s.Stmt.(driver.ColumnConverter); ok {
		return converter.ColumnConverter(index)
	}
	return driver.DefaultParameterConverter
}

func guardedLegacyValues(ctx context.Context, args []driver.NamedValue) ([]driver.Value, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	values := make([]driver.Value, len(args))
	for i, arg := range args {
		values[i] = arg.Value
	}
	return values, nil
}

func legacyCommandNamedValues(args []driver.Value) []driver.NamedValue {
	values := make([]driver.NamedValue, len(args))
	for i, value := range args {
		values[i] = driver.NamedValue{Ordinal: i + 1, Value: value}
	}
	return values
}

func observeLegacyCommand(observer LegacyCommandObserver, ctx context.Context, conn driver.Conn, query string, args []driver.NamedValue, result driver.Result, err error) {
	// ErrSkip means no command executed; database/sql will use Prepare instead.
	if observer == nil || err == driver.ErrSkip {
		return
	}
	copyArgs := append([]driver.NamedValue(nil), args...)
	for i := range copyArgs {
		if value, ok := copyArgs[i].Value.([]byte); ok {
			copyArgs[i].Value = append([]byte(nil), value...)
		}
	}
	observer(ctx, conn, query, copyArgs, result, err)
}
