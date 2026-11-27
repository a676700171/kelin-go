package database

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"sync"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestLegacyClientConnectionIDMixedEndianV4AndOnce(t *testing.T) {
	reader := &legacyIdentityCountingReader{inner: bytes.NewReader([]byte{
		0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0xf7,
		0xc8, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
	})}
	identity := &legacyConnectionIdentity{source: reader}
	const want = "03020100-0504-4706-8809-0a0b0c0d0e0f"
	for i := 0; i < 3; i++ {
		id, err := identity.LegacyClientConnectionID()
		if err != nil || id != want {
			t.Fatalf("call %d: id=%q err=%v, want %q", i, id, err, want)
		}
	}
	if reader.reads != 1 || reader.bytes != 16 {
		t.Fatalf("entropy reads=%d bytes=%d, want one 16-byte generation", reader.reads, reader.bytes)
	}
	var nilIdentity *legacyConnectionIdentity
	if id, err := nilIdentity.LegacyClientConnectionID(); id != "" || err != ErrLegacyClientConnectionID {
		t.Fatalf("nil identity: id=%q err=%v", id, err)
	}
}

func TestLegacyClientConnectionIDPoolReuseResetAndReconnect(t *testing.T) {
	for _, guarded := range []bool{false, true} {
		name := "ordinary"
		if guarded {
			name = "guarded"
		}
		t.Run(name, func(t *testing.T) {
			inner := &legacyIdentityFakeConnector{}
			var owner driver.Connector = inner
			var guardCalls int
			if guarded {
				owner = &guardedLegacyConnector{inner: inner, guard: func(_ context.Context, raw driver.Conn, query string) error {
					if _, ok := raw.(*legacyIdentityFakeConn); !ok || query != "" {
						t.Errorf("unexpected guard raw=%T query=%q", raw, query)
					}
					guardCalls++
					return nil
				}}
			}
			reader := &legacyIdentityCountingReader{inner: bytes.NewReader(append(bytes.Repeat([]byte{0x11}, 16), bytes.Repeat([]byte{0x22}, 16)...))}
			db := sql.OpenDB(&legacyIdentityConnector{inner: owner, source: reader})
			db.SetMaxOpenConns(1)
			db.SetMaxIdleConns(1)
			t.Cleanup(func() { _ = db.Close() })
			ctx := context.Background()
			first := legacyIdentityLease(t, db, ctx)
			if reader.reads != 0 {
				t.Fatal("Connect eagerly generated an identity")
			}
			id1 := legacyIdentityID(t, first)
			if id1 != "11111111-1111-4111-9111-111111111111" {
				t.Fatalf("first id=%q", id1)
			}
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			second := legacyIdentityLease(t, db, ctx)
			if id2 := legacyIdentityID(t, second); id2 != id1 {
				t.Fatalf("pool reset changed id: %q -> %q", id1, id2)
			}
			connections := inner.snapshot()
			if len(connections) != 1 || connections[0].resets != 1 || reader.reads != 1 {
				t.Fatalf("reuse: connects=%d resets=%d entropyReads=%d", len(connections), connections[0].resets, reader.reads)
			}
			if err := second.Raw(func(any) error { return driver.ErrBadConn }); err != driver.ErrBadConn {
				t.Fatalf("discard err=%v", err)
			}
			_ = second.Close()
			third := legacyIdentityLease(t, db, ctx)
			if id3 := legacyIdentityID(t, third); id3 != "22222222-2222-4222-a222-222222222222" || id3 == id1 {
				t.Fatalf("reconnect id=%q, previous=%q", id3, id1)
			}
			connections = inner.snapshot()
			if len(connections) != 2 || connections[0].closes != 1 || reader.reads != 2 {
				t.Fatalf("reconnect: connects=%d oldCloses=%d entropyReads=%d", len(connections), connections[0].closes, reader.reads)
			}
			for _, physical := range connections {
				if len(physical.commands) != 0 {
					t.Fatalf("identity issued SQL: %v", physical.commands)
				}
			}
			if guarded && guardCalls != 3 {
				t.Fatalf("guard calls=%d, want connect/reset/reconnect only", guardCalls)
			}
			if err := third.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLegacyClientConnectionIDEntropyFailuresStayOnPhysicalConnection(t *testing.T) {
	controlledErr := errors.New("controlled entropy failure")
	wrappedBadConn := errors.Join(controlledErr, driver.ErrBadConn)
	cases := []struct {
		name   string
		reader io.Reader
		want   error
	}{
		{"empty", bytes.NewReader(nil), io.EOF},
		{"short", bytes.NewReader([]byte{1, 2, 3}), io.ErrUnexpectedEOF},
		{"error", legacyIdentityErrorReader{err: controlledErr}, controlledErr},
		{"short-with-error", legacyIdentityErrorReader{prefix: []byte{1, 2, 3}, err: controlledErr}, controlledErr},
		{"bad-conn-error", legacyIdentityErrorReader{err: driver.ErrBadConn}, driver.ErrBadConn},
		{"wrapped-bad-conn-error", legacyIdentityErrorReader{err: wrappedBadConn}, wrappedBadConn},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &legacyIdentityCountingReader{inner: tc.reader}
			inner := &legacyIdentityFakeConnector{}
			db := sql.OpenDB(&legacyIdentityConnector{inner: inner, source: reader})
			db.SetMaxOpenConns(1)
			db.SetMaxIdleConns(1)
			t.Cleanup(func() { _ = db.Close() })
			lease := legacyIdentityLease(t, db, context.Background())
			if reader.reads != 0 {
				t.Fatal("entropy failure reached Connect")
			}
			id, err := LegacyClientConnectionID(lease)
			if id != "" || err != tc.want {
				t.Fatalf("first diagnostic: id=%q err=%v, want %v", id, err, tc.want)
			}
			reads := reader.reads
			if reads == 0 {
				t.Fatal("entropy source was not read")
			}
			for i := 0; i < 2; i++ {
				if id, err := LegacyClientConnectionID(lease); id != "" || err != tc.want {
					t.Fatalf("cached diagnostic: id=%q err=%v", id, err)
				}
			}
			if err := lease.Raw(func(raw any) error {
				if _, ok := raw.(*legacyFullIdentityConn); !ok {
					t.Errorf("raw=%T", raw)
				}
				return nil
			}); err != nil {
				t.Fatalf("diagnostic discarded held lease: %v", err)
			}
			if err := lease.Close(); err != nil {
				t.Fatal(err)
			}
			lease = legacyIdentityLease(t, db, context.Background())
			if id, err := LegacyClientConnectionID(lease); id != "" || err != tc.want {
				t.Fatalf("reset lost cached failure: id=%q err=%v", id, err)
			}
			connections := inner.snapshot()
			if len(connections) != 1 || connections[0].closes != 0 || connections[0].resets != 1 || reader.reads != reads {
				t.Fatalf("failure changed physical connection or retried entropy: connects=%d closes=%d resets=%d reads=%d/%d", len(connections), connections[0].closes, connections[0].resets, reader.reads, reads)
			}
			if len(connections[0].commands) != 0 {
				t.Fatalf("diagnostic issued SQL: %v", connections[0].commands)
			}
			_ = lease.Close()
		})
	}
}

func TestLegacyClientConnectionIDMissingAndClosedLeases(t *testing.T) {
	if id, err := LegacyClientConnectionID(nil); id != "" || err != ErrLegacyClientConnectionID {
		t.Fatalf("nil lease: id=%q err=%v", id, err)
	}
	inner := &legacyIdentityFakeConnector{}
	db := sql.OpenDB(inner)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { _ = db.Close() })
	lease := legacyIdentityLease(t, db, context.Background())
	for i := 0; i < 2; i++ {
		if id, err := LegacyClientConnectionID(lease); id != "" || err != ErrLegacyClientConnectionID {
			t.Fatalf("missing metadata: id=%q err=%v", id, err)
		}
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if id, err := LegacyClientConnectionID(lease); id != "" || err != sql.ErrConnDone {
		t.Fatalf("closed lease: id=%q err=%v", id, err)
	}
	lease = legacyIdentityLease(t, db, context.Background())
	connections := inner.snapshot()
	if len(connections) != 1 || connections[0].closes != 0 || len(connections[0].commands) != 0 {
		t.Fatalf("missing diagnostic changed physical connection or issued SQL: %+v", connections)
	}
	_ = lease.Close()
}

func TestLegacyIdentityConnectorErrorsCloseAndLazyAllocation(t *testing.T) {
	ctx := context.WithValue(context.Background(), legacyIdentityContextKey{}, "connect")
	connectErr := errors.New("controlled connect failure")
	inner := &legacyIdentityFakeConnector{connectErr: connectErr}
	reader := &legacyIdentityCountingReader{inner: bytes.NewReader(make([]byte, 16))}
	connector := &legacyIdentityConnector{inner: inner, source: reader}
	if connector.Driver() != inner.Driver() {
		t.Fatal("connector changed Driver identity")
	}
	if conn, err := connector.Connect(ctx); conn != nil || err != connectErr || inner.lastContext != ctx {
		t.Fatalf("connect forwarding: conn=%T err=%v ctx=%v", conn, err, inner.lastContext)
	}
	inner = &legacyIdentityFakeConnector{nilConnection: true}
	connector.inner = inner
	if conn, err := connector.Connect(ctx); conn != nil || err != ErrLegacyClientConnectionID || inner.lastContext != ctx {
		t.Fatalf("nil connection: conn=%T err=%v ctx=%v", conn, err, inner.lastContext)
	}
	if reader.reads != 0 || len(inner.snapshot()) != 0 {
		t.Fatalf("nil connection generated entropy or a physical connection: entropyReads=%d connects=%d", reader.reads, len(inner.snapshot()))
	}
	closeErr := errors.New("controlled close failure")
	unsupported := &legacyIdentityMinimalConn{closeErr: closeErr}
	inner = &legacyIdentityFakeConnector{fixed: unsupported}
	connector.inner = inner
	if conn, err := connector.Connect(ctx); conn != nil || !errors.Is(err, ErrLegacyClientConnectionID) || !errors.Is(err, closeErr) {
		t.Fatalf("unsupported connection: conn=%T err=%v", conn, err)
	}
	if unsupported.closes != 1 || reader.reads != 0 {
		t.Fatalf("unsupported connection closes=%d entropyReads=%d", unsupported.closes, reader.reads)
	}
}

func TestLegacyIdentityConnectorOrdinaryFullInterfacesAndPassthrough(t *testing.T) {
	inner := &legacyIdentityFakeConnector{}
	reader := &legacyIdentityCountingReader{inner: bytes.NewReader(make([]byte, 16))}
	ctx := context.WithValue(context.Background(), legacyIdentityContextKey{}, "forward")
	conn, err := (&legacyIdentityConnector{inner: inner, source: reader}).Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw := inner.snapshot()[0]
	full, ok := conn.(legacyFullConnection)
	if !ok {
		t.Fatalf("ordinary wrapper lost full10 interfaces: %T", conn)
	}
	if wrapper, ok := conn.(*legacyFullIdentityConn); !ok || wrapper.legacyFullConnection != raw {
		t.Fatalf("ordinary wrapper changed physical owner: %T", conn)
	}
	args := []driver.NamedValue{{Name: "p", Ordinal: 1, Value: int64(7)}}
	values := []driver.Value{int64(7)}
	result, err := full.ExecContext(ctx, "exec-context", args)
	if err != nil || result != raw.result || raw.last.ctx != ctx || raw.last.query != "exec-context" || &raw.last.args[0] != &args[0] {
		t.Fatalf("ExecContext did not forward input/result: %+v err=%v", raw.last, err)
	}
	if result, err := full.Exec("exec", values); err != nil || result != raw.result || &raw.last.values[0] != &values[0] {
		t.Fatalf("Exec forwarding: result=%T err=%v", result, err)
	}
	if rows, err := full.QueryContext(ctx, "query-context", args); err != nil || rows != raw.rows || raw.last.ctx != ctx || &raw.last.args[0] != &args[0] {
		t.Fatalf("QueryContext forwarding: rows=%T err=%v", rows, err)
	}
	if rows, err := full.Query("query", values); err != nil || rows != raw.rows || &raw.last.values[0] != &values[0] {
		t.Fatalf("Query forwarding: rows=%T err=%v", rows, err)
	}
	stmt, err := full.PrepareContext(ctx, "prepare-context")
	if err != nil || stmt != raw.stmt || raw.last.ctx != ctx || raw.last.query != "prepare-context" {
		t.Fatalf("PrepareContext forwarding: stmt=%T err=%v", stmt, err)
	}
	if stmt, err := conn.Prepare("prepare"); err != nil || stmt != raw.stmt || raw.last.query != "prepare" {
		t.Fatalf("Prepare forwarding: stmt=%T err=%v", stmt, err)
	}
	options := driver.TxOptions{Isolation: driver.IsolationLevel(sql.LevelSerializable), ReadOnly: true}
	if tx, err := full.BeginTx(ctx, options); err != nil || tx != raw.tx || raw.last.ctx != ctx || raw.last.options != options {
		t.Fatalf("BeginTx forwarding: tx=%T err=%v", tx, err)
	}
	if tx, err := conn.Begin(); err != nil || tx != raw.tx || raw.last.kind != "begin" {
		t.Fatalf("Begin forwarding: tx=%T err=%v", tx, err)
	}
	value := &args[0]
	if err := full.CheckNamedValue(value); err != nil || raw.last.named != value {
		t.Fatalf("NamedValueChecker forwarding: err=%v", err)
	}
	if err := full.Ping(ctx); err != nil || raw.last.ctx != ctx || raw.last.kind != "ping" {
		t.Fatalf("Ping forwarding: err=%v", err)
	}
	if err := full.ResetSession(ctx); err != nil || raw.last.ctx != ctx || raw.resets != 1 {
		t.Fatalf("ResetSession forwarding: err=%v", err)
	}
	raw.valid = false
	if full.IsValid() {
		t.Fatal("Validator result was replaced")
	}
	legacyIdentityCheckReturnedCapabilities(t, raw.stmt, raw.rows, raw.result)
	for _, sentinel := range []error{driver.ErrSkip, driver.ErrBadConn, errors.New("controlled command failure")} {
		raw.opErr = sentinel
		if result, err := full.ExecContext(ctx, "failure", args); result != raw.result || err != sentinel {
			t.Fatalf("ExecContext changed sentinel/result: result=%T err=%v", result, err)
		}
		if rows, err := full.QueryContext(ctx, "failure", args); rows != raw.rows || err != sentinel {
			t.Fatalf("QueryContext changed sentinel/rows: rows=%T err=%v", rows, err)
		}
		if stmt, err := full.PrepareContext(ctx, "failure"); stmt != raw.stmt || err != sentinel {
			t.Fatalf("PrepareContext changed sentinel/stmt: stmt=%T err=%v", stmt, err)
		}
	}
	if reader.reads != 0 {
		t.Fatal("ordinary calls generated diagnostic identity eagerly")
	}
	if err := conn.Close(); err != nil || raw.closes != 1 {
		t.Fatalf("Close forwarding: closes=%d err=%v", raw.closes, err)
	}
}

func TestLegacyIdentityConnectorGuardedInterfacesAndRawCallbacks(t *testing.T) {
	inner := &legacyIdentityFakeConnector{}
	ctx := context.WithValue(context.Background(), legacyIdentityContextKey{}, "guarded")
	var guardedQueries, observedQueries []string
	var expectedRaw *legacyIdentityFakeConn
	guard := func(actualCtx context.Context, actual driver.Conn, query string) error {
		physical, ok := actual.(*legacyIdentityFakeConn)
		if !ok {
			t.Fatalf("guard received identity wrapper instead of raw connection: %T", actual)
		}
		if expectedRaw == nil {
			expectedRaw = physical
		}
		if physical != expectedRaw || actualCtx != ctx {
			t.Fatalf("guard changed raw/context: raw=%p ctx=%v", physical, actualCtx)
		}
		guardedQueries = append(guardedQueries, query)
		return nil
	}
	observer := func(actualCtx context.Context, actual driver.Conn, query string, args []driver.NamedValue, result driver.Result, err error) {
		if actual != expectedRaw || actualCtx != ctx || result != expectedRaw.result || err != nil || len(args) != 1 || args[0].Value != int64(7) {
			t.Fatalf("observer changed raw/context/result/error/args: raw=%T query=%q result=%T err=%v args=%v", actual, query, result, err, args)
		}
		observedQueries = append(observedQueries, query)
	}
	reader := &legacyIdentityCountingReader{inner: bytes.NewReader(make([]byte, 16))}
	connector := &legacyIdentityConnector{inner: &guardedLegacyConnector{inner: inner, guard: guard, observer: observer}, source: reader}
	conn, err := connector.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	contextConn, ok := conn.(legacyContextConnection)
	if !ok {
		t.Fatalf("guarded wrapper lost context8 interfaces: %T", conn)
	}
	if _, ok := conn.(driver.Execer); ok {
		t.Fatal("guarded identity wrapper exposed old Exec bypass")
	}
	if _, ok := conn.(driver.Queryer); ok {
		t.Fatal("guarded identity wrapper exposed old Query bypass")
	}
	wrapper, ok := conn.(*legacyContextIdentityConn)
	if !ok || wrapper.legacyContextConnection.(*guardedLegacyConn).Conn != expectedRaw {
		t.Fatalf("guarded wrapper changed raw owner: %T", conn)
	}
	if _, err := wrapper.LegacyClientConnectionID(); err != nil || len(guardedQueries) != 1 || len(expectedRaw.commands) != 0 {
		t.Fatalf("identity added guard/SQL work: guard=%v commands=%v err=%v", guardedQueries, expectedRaw.commands, err)
	}
	args := []driver.NamedValue{{Ordinal: 1, Value: int64(7)}}
	if result, err := contextConn.ExecContext(ctx, "exec", args); err != nil || result != expectedRaw.result {
		t.Fatalf("guarded result forwarding: result=%T err=%v", result, err)
	}
	if rows, err := contextConn.QueryContext(ctx, "query", args); err != nil || rows != expectedRaw.rows {
		t.Fatalf("guarded rows forwarding: rows=%T err=%v", rows, err)
	}
	stmt, err := contextConn.PrepareContext(ctx, "prepared")
	guardedStmt, ok := stmt.(*guardedLegacyStmt)
	if err != nil || !ok || guardedStmt.Stmt != expectedRaw.stmt || guardedStmt.conn != expectedRaw {
		t.Fatalf("identity replaced original guarded statement: stmt=%T err=%v", stmt, err)
	}
	if result, err := guardedStmt.ExecContext(ctx, args); err != nil || result != expectedRaw.result {
		t.Fatalf("guarded statement result forwarding: result=%T err=%v", result, err)
	}
	if rows, err := guardedStmt.QueryContext(ctx, args); err != nil || rows != expectedRaw.rows {
		t.Fatalf("guarded statement rows forwarding: rows=%T err=%v", rows, err)
	}
	options := driver.TxOptions{ReadOnly: true}
	if tx, err := contextConn.BeginTx(ctx, options); err != nil || tx != expectedRaw.tx || expectedRaw.last.options != options {
		t.Fatalf("guarded tx forwarding: tx=%T err=%v", tx, err)
	}
	if err := contextConn.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if err := contextConn.ResetSession(ctx); err != nil {
		t.Fatal(err)
	}
	if err := contextConn.CheckNamedValue(&args[0]); err != nil || expectedRaw.last.named != &args[0] {
		t.Fatalf("guarded named value forwarding: err=%v", err)
	}
	if !contextConn.IsValid() {
		t.Fatal("guarded validator lost raw result")
	}
	if got, want := guardedQueries, []string{"", "exec", "query", "prepared", "prepared", "prepared", "BEGIN", "", ""}; !reflect.DeepEqual(got, want) {
		t.Fatalf("guard queries=%v, want %v", got, want)
	}
	if got, want := observedQueries, []string{"exec", "prepared"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("observer queries=%v, want %v", got, want)
	}
	if got, want := expectedRaw.commands, []string{"exec-context:exec", "query-context:query", "prepare-context:prepared", "stmt-exec-context", "stmt-query-context", "begin-context"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("raw SQL=%v, want exactly requested commands %v", got, want)
	}
	legacyIdentityCheckReturnedCapabilities(t, guardedStmt, expectedRaw.rows, expectedRaw.result)
	if err := conn.Close(); err != nil || expectedRaw.closes != 1 {
		t.Fatalf("guarded Close forwarding: closes=%d err=%v", expectedRaw.closes, err)
	}
}

func legacyIdentityLease(t *testing.T, db *sql.DB, ctx context.Context) *sql.Conn {
	t.Helper()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func legacyIdentityID(t *testing.T, conn *sql.Conn) string {
	t.Helper()
	id, err := LegacyClientConnectionID(conn)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func legacyIdentityCheckReturnedCapabilities(t *testing.T, stmt driver.Stmt, rows driver.Rows, result driver.Result) {
	t.Helper()
	if _, ok := stmt.(driver.StmtExecContext); !ok {
		t.Fatalf("statement lost StmtExecContext: %T", stmt)
	}
	if _, ok := stmt.(driver.StmtQueryContext); !ok {
		t.Fatalf("statement lost StmtQueryContext: %T", stmt)
	}
	if _, ok := stmt.(driver.NamedValueChecker); !ok {
		t.Fatalf("statement lost NamedValueChecker: %T", stmt)
	}
	if converter, ok := stmt.(driver.ColumnConverter); !ok || converter.ColumnConverter(0) != driver.DefaultParameterConverter {
		t.Fatalf("statement lost ColumnConverter: %T", stmt)
	}
	if _, ok := rows.(driver.RowsNextResultSet); !ok {
		t.Fatalf("rows lost RowsNextResultSet: %T", rows)
	}
	if _, ok := rows.(driver.RowsColumnTypeScanType); !ok {
		t.Fatalf("rows lost RowsColumnTypeScanType: %T", rows)
	}
	if _, ok := rows.(driver.RowsColumnTypeDatabaseTypeName); !ok {
		t.Fatalf("rows lost RowsColumnTypeDatabaseTypeName: %T", rows)
	}
	if _, ok := rows.(driver.RowsColumnTypeNullable); !ok {
		t.Fatalf("rows lost RowsColumnTypeNullable: %T", rows)
	}
	if _, ok := rows.(driver.RowsColumnTypePrecisionScale); !ok {
		t.Fatalf("rows lost RowsColumnTypePrecisionScale: %T", rows)
	}
	if _, ok := rows.(driver.RowsColumnTypeLength); ok {
		t.Fatal("rows invented ColumnTypeLength absent from the MySQL driver")
	}
	if _, ok := result.(mysql.Result); !ok {
		t.Fatalf("result lost MySQL multi-statement metadata: %T", result)
	}
}

type legacyIdentityContextKey struct{}

type legacyIdentityCountingReader struct {
	inner io.Reader
	reads int
	bytes int
}

func (r *legacyIdentityCountingReader) Read(p []byte) (int, error) {
	r.reads++
	n, err := r.inner.Read(p)
	r.bytes += n
	return n, err
}

type legacyIdentityErrorReader struct {
	prefix []byte
	err    error
}

func (r legacyIdentityErrorReader) Read(p []byte) (int, error) { return copy(p, r.prefix), r.err }

type legacyIdentityFakeConnector struct {
	mu            sync.Mutex
	connections   []*legacyIdentityFakeConn
	lastContext   context.Context
	connectErr    error
	nilConnection bool
	fixed         driver.Conn
}

func (c *legacyIdentityFakeConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastContext = ctx
	if c.connectErr != nil {
		return nil, c.connectErr
	}
	if c.nilConnection {
		return nil, nil
	}
	if c.fixed != nil {
		return c.fixed, nil
	}
	conn := &legacyIdentityFakeConn{valid: true, rows: &legacyIdentityFakeRows{}, tx: &legacyIdentityFakeTx{}, result: &legacyIdentityFakeResult{}}
	conn.stmt = &legacyIdentityFakeStmt{conn: conn}
	c.connections = append(c.connections, conn)
	return conn, nil
}

func (c *legacyIdentityFakeConnector) Driver() driver.Driver { return legacyIdentityFakeDriver{} }

func (c *legacyIdentityFakeConnector) snapshot() []*legacyIdentityFakeConn {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*legacyIdentityFakeConn(nil), c.connections...)
}

type legacyIdentityFakeDriver struct{}

func (legacyIdentityFakeDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("fake driver must be opened through Connector")
}

type legacyIdentityMinimalConn struct {
	closes   int
	closeErr error
}

func (*legacyIdentityMinimalConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (*legacyIdentityMinimalConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }
func (c *legacyIdentityMinimalConn) Close() error                      { c.closes++; return c.closeErr }

type legacyIdentityCall struct {
	kind    string
	ctx     context.Context
	query   string
	args    []driver.NamedValue
	values  []driver.Value
	options driver.TxOptions
	named   *driver.NamedValue
}

type legacyIdentityFakeConn struct {
	commands []string
	last     legacyIdentityCall
	closes   int
	resets   int
	valid    bool
	opErr    error
	stmt     *legacyIdentityFakeStmt
	rows     *legacyIdentityFakeRows
	tx       *legacyIdentityFakeTx
	result   *legacyIdentityFakeResult
}

var _ legacyFullConnection = (*legacyIdentityFakeConn)(nil)

func (c *legacyIdentityFakeConn) command(call legacyIdentityCall) {
	c.last = call
	name := call.kind
	if call.query != "" {
		name += ":" + call.query
	}
	c.commands = append(c.commands, name)
}

func (c *legacyIdentityFakeConn) Prepare(query string) (driver.Stmt, error) {
	c.command(legacyIdentityCall{kind: "prepare", query: query})
	return c.stmt, c.opErr
}
func (c *legacyIdentityFakeConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	c.command(legacyIdentityCall{kind: "prepare-context", ctx: ctx, query: query})
	return c.stmt, c.opErr
}
func (c *legacyIdentityFakeConn) Close() error { c.closes++; return nil }
func (c *legacyIdentityFakeConn) Begin() (driver.Tx, error) {
	c.command(legacyIdentityCall{kind: "begin"})
	return c.tx, c.opErr
}
func (c *legacyIdentityFakeConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	c.command(legacyIdentityCall{kind: "begin-context", ctx: ctx, options: options})
	return c.tx, c.opErr
}
func (c *legacyIdentityFakeConn) Exec(query string, args []driver.Value) (driver.Result, error) {
	c.command(legacyIdentityCall{kind: "exec", query: query, values: args})
	return c.result, c.opErr
}
func (c *legacyIdentityFakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.command(legacyIdentityCall{kind: "exec-context", ctx: ctx, query: query, args: args})
	return c.result, c.opErr
}
func (c *legacyIdentityFakeConn) Query(query string, args []driver.Value) (driver.Rows, error) {
	c.command(legacyIdentityCall{kind: "query", query: query, values: args})
	return c.rows, c.opErr
}
func (c *legacyIdentityFakeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.command(legacyIdentityCall{kind: "query-context", ctx: ctx, query: query, args: args})
	return c.rows, c.opErr
}
func (c *legacyIdentityFakeConn) CheckNamedValue(value *driver.NamedValue) error {
	c.last = legacyIdentityCall{kind: "check-named-value", named: value}
	return c.opErr
}
func (c *legacyIdentityFakeConn) Ping(ctx context.Context) error {
	c.last = legacyIdentityCall{kind: "ping", ctx: ctx}
	return c.opErr
}
func (c *legacyIdentityFakeConn) ResetSession(ctx context.Context) error {
	c.resets++
	c.last = legacyIdentityCall{kind: "reset", ctx: ctx}
	return c.opErr
}
func (c *legacyIdentityFakeConn) IsValid() bool { return c.valid }

type legacyIdentityFakeStmt struct{ conn *legacyIdentityFakeConn }

func (*legacyIdentityFakeStmt) Close() error  { return nil }
func (*legacyIdentityFakeStmt) NumInput() int { return -1 }
func (s *legacyIdentityFakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	s.conn.command(legacyIdentityCall{kind: "stmt-exec", values: args})
	return s.conn.result, s.conn.opErr
}
func (s *legacyIdentityFakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	s.conn.command(legacyIdentityCall{kind: "stmt-query", values: args})
	return s.conn.rows, s.conn.opErr
}
func (s *legacyIdentityFakeStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	s.conn.command(legacyIdentityCall{kind: "stmt-exec-context", ctx: ctx, args: args})
	return s.conn.result, s.conn.opErr
}
func (s *legacyIdentityFakeStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	s.conn.command(legacyIdentityCall{kind: "stmt-query-context", ctx: ctx, args: args})
	return s.conn.rows, s.conn.opErr
}
func (s *legacyIdentityFakeStmt) CheckNamedValue(value *driver.NamedValue) error {
	return s.conn.CheckNamedValue(value)
}
func (*legacyIdentityFakeStmt) ColumnConverter(int) driver.ValueConverter {
	return driver.DefaultParameterConverter
}

type legacyIdentityFakeRows struct{}

func (*legacyIdentityFakeRows) Columns() []string                                 { return []string{"value"} }
func (*legacyIdentityFakeRows) Close() error                                      { return nil }
func (*legacyIdentityFakeRows) Next([]driver.Value) error                         { return io.EOF }
func (*legacyIdentityFakeRows) HasNextResultSet() bool                            { return false }
func (*legacyIdentityFakeRows) NextResultSet() error                              { return io.EOF }
func (*legacyIdentityFakeRows) ColumnTypeScanType(int) reflect.Type               { return reflect.TypeOf(int64(0)) }
func (*legacyIdentityFakeRows) ColumnTypeDatabaseTypeName(int) string             { return "BIGINT" }
func (*legacyIdentityFakeRows) ColumnTypeNullable(int) (bool, bool)               { return true, true }
func (*legacyIdentityFakeRows) ColumnTypePrecisionScale(int) (int64, int64, bool) { return 19, 0, true }

type legacyIdentityFakeTx struct{}

func (*legacyIdentityFakeTx) Commit() error   { return nil }
func (*legacyIdentityFakeTx) Rollback() error { return nil }

type legacyIdentityFakeResult struct{}

func (*legacyIdentityFakeResult) LastInsertId() (int64, error) { return 7, nil }
func (*legacyIdentityFakeResult) RowsAffected() (int64, error) { return 1, nil }
func (*legacyIdentityFakeResult) AllLastInsertIds() []int64    { return []int64{7} }
func (*legacyIdentityFakeResult) AllRowsAffected() []int64     { return []int64{1} }
