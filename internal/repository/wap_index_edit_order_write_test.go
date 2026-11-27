package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type orderWriteProbeConnector struct {
	connect func(context.Context) (driver.Conn, error)
}

func (p *orderWriteProbeConnector) Driver() driver.Driver { return p }
func (p *orderWriteProbeConnector) Open(string) (driver.Conn, error) {
	return nil, errors.New("order unit test forbids legacy driver.Open")
}
func (p *orderWriteProbeConnector) Connect(ctx context.Context) (driver.Conn, error) {
	return p.connect(ctx)
}

type orderWriteProbeConn struct {
	t      *testing.T
	events *[]string
}

func (p *orderWriteProbeConn) Prepare(string) (driver.Stmt, error) {
	p.t.Fatal("unadmitted order statement reached Prepare")
	return nil, nil
}
func (p *orderWriteProbeConn) Begin() (driver.Tx, error) {
	p.t.Fatal("order adapter started a transaction")
	return nil, nil
}
func (p *orderWriteProbeConn) Close() error {
	*p.events = append(*p.events, "close")
	return nil
}
func (p *orderWriteProbeConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	p.t.Fatal("unadmitted order statement reached SQL metadata/guard")
	return nil, nil
}
func (p *orderWriteProbeConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	p.t.Fatal("unadmitted order statement reached Exec")
	return nil, nil
}

func orderWriteProbePool(t *testing.T, connect func(context.Context) (driver.Conn, error)) *sql.DB {
	t.Helper()
	db := sql.OpenDB(&orderWriteProbeConnector{connect: connect})
	db.SetMaxIdleConns(0)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func orderWriteValidSource() legacy.Text {
	return legacy.TextFromString("update [class] set rank=20 where userid=1000 and classid=7")
}

func TestWapIndexEditOrderWriteMissingOwnerDoesNotFallback(t *testing.T) {
	opens := 0
	fallback := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		opens++
		return nil, errors.New("forbidden Users.DB fallback")
	})
	for _, owner := range []*WAPBLLConnection{nil, {}, {Users: Users{DB: fallback}}} {
		count, err := owner.ExecuteWapIndexEditOrder(context.Background(), legacy.TextFromString("saved"), 1, orderWriteValidSource())
		if count != 0 || !errors.Is(err, ErrWapIndexEditOrderWritePending) || opens != 0 {
			t.Fatal("missing saved CommandDB became success or Users fallback", count, err, opens)
		}
	}
}

func TestWapIndexEditOrderWriteOpenBeforeTimeoutOwnerAndPlan(t *testing.T) {
	openFailure := errors.New("original Open failure probe")
	opens := 0
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, hasDeadline := ctx.Deadline(); hasDeadline {
			t.Fatal("120-second command timeout was installed before original Open")
		}
		return nil, openFailure
	})
	owner := &WAPBLLConnection{CommandDB: pool, Identity: legacy.TextFromString("saved")}
	for _, scenario := range []struct {
		connection legacy.Text
		command    int64
		source     legacy.Text
	}{{legacy.TextFromString("saved"), 1, orderWriteValidSource()}, {nil, 4, nil}, {legacy.TextFromString("wrong"), 1, legacy.Text{0xd800}}} {
		count, err := owner.ExecuteWapIndexEditOrder(context.Background(), scenario.connection, scenario.command, scenario.source)
		if count != 0 || !errors.Is(err, openFailure) {
			t.Fatal("owner/command/plan/matched admission preempted Open failure", count, err)
		}
	}
	if opens != 3 {
		t.Fatal("each original command must open independently", opens)
	}
}

func TestWapIndexEditOrderWriteWrongOwnerInvalidPlanAndUnmatchedPool(t *testing.T) {
	identity := legacy.Text{'s', 0xd800, 0, 0xdc00}
	for _, scenario := range []struct {
		name       string
		identity   legacy.Text
		connection legacy.Text
		command    int64
		source     legacy.Text
		want       error
	}{
		{"wrong raw owner", identity, legacy.Text{'s', 0xfffd, 0, 0xfffd}, 1, orderWriteValidSource(), ErrWapIndexEditOrderWritePending},
		{"missing identity", nil, nil, 1, orderWriteValidSource(), ErrWapIndexEditOrderWritePending},
		{"empty identity", legacy.Text{}, legacy.Text{}, 1, orderWriteValidSource(), ErrWapIndexEditOrderWritePending},
		{"invalid command", identity, identity, 4, orderWriteValidSource(), ErrWapIndexEditOrderPlanPending},
		{"invalid SQL", identity, identity, 1, legacy.Text{0xd800}, ErrWapIndexEditOrderPlanPending},
		{"matched proof absent", identity, identity, 1, orderWriteValidSource(), ErrWapIndexEditOrderWritePending},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var events []string
			pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
				if _, hasDeadline := ctx.Deadline(); hasDeadline {
					t.Fatal("command timeout preceded Open")
				}
				events = append(events, "open")
				return &orderWriteProbeConn{t: t, events: &events}, nil
			})
			owner := &WAPBLLConnection{CommandDB: pool, Identity: scenario.identity}
			count, err := owner.ExecuteWapIndexEditOrder(context.Background(), scenario.connection, scenario.command, scenario.source)
			if count != 0 || !errors.Is(err, scenario.want) || !reflect.DeepEqual(events, []string{"open", "close"}) {
				t.Fatal("unadmitted write succeeded, lost error kind or failed to close original connection", count, err, events)
			}
		})
	}
}

func TestWapIndexEditOrderWriteSnapshotsSavedPoolAndIdentity(t *testing.T) {
	identity := legacy.Text{'s', 0xd800, 0, 0xdc00}
	argument := append(legacy.Text{}, identity...)
	var events []string
	owner := &WAPBLLConnection{Identity: identity}
	other := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		t.Fatal("saved order command switched to a later pool")
		return nil, nil
	})
	saved := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		events = append(events, "open")
		identity[0] = 'X'
		owner.CommandDB, owner.Identity = other, legacy.TextFromString("later")
		return &orderWriteProbeConn{t: t, events: &events}, nil
	})
	owner.CommandDB = saved
	// Correct original owner reaches the invalid-command boundary after Open;
	// reading a changed container would instead reject the saved owner.
	count, err := owner.ExecuteWapIndexEditOrder(context.Background(), argument, 4, nil)
	if count != 0 || !errors.Is(err, ErrWapIndexEditOrderPlanPending) || !reflect.DeepEqual(events, []string{"open", "close"}) {
		t.Fatal("saved pool/immutable raw Identity was refreshed during Open", count, err, events)
	}
}

func TestWapIndexEditOrderWriteClosedMatchedAndUnmatchedPools(t *testing.T) {
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "order_unit_no_connection", Username: "unit", PasswordEnv: "KELIN_ORDER_WRITE_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	for _, matched := range []bool{false, true} {
		var pool *sql.DB
		var err error
		if matched {
			pool, err = database.OpenLegacyCommandPool(cfg)
		} else {
			pool, err = database.Open(cfg)
		}
		if err != nil || database.LegacyCommandUsesMatchedRows(pool) != matched {
			t.Fatal("lazy native pool provenance changed", matched, err)
		}
		// Closing before Conn/Ping makes this a zero-network test; no marker
		// injection or synthetic claim about native UPDATE execution is used.
		if err := pool.Close(); err != nil {
			t.Fatal(err)
		}
		owner := &WAPBLLConnection{CommandDB: pool, Identity: legacy.TextFromString("saved")}
		for _, connection := range []legacy.Text{nil, legacy.TextFromString("wrong"), legacy.TextFromString("saved")} {
			count, err := owner.ExecuteWapIndexEditOrder(context.Background(), connection, 4, nil)
			if count != 0 || err == nil || err.Error() != "sql: database is closed" {
				t.Fatal("closed Open failure was replaced by owner/plan/guard admission", matched, count, err)
			}
		}
	}
}

type orderWriteResult struct {
	count int64
	err   error
}

func (r orderWriteResult) LastInsertId() (int64, error) {
	return 0, errors.New("UPDATE must not read LastInsertId")
}
func (r orderWriteResult) RowsAffected() (int64, error) { return r.count, r.err }

func TestWapIndexEditOrderWriteOriginalInt32ResultDomain(t *testing.T) {
	for _, want := range []int64{math.MinInt32, -1, 0, 1, math.MaxInt32} {
		count, err := wapIndexEditOrderRowsAffected(orderWriteResult{count: want})
		if err != nil || count != want {
			t.Fatal("original signed Int32 result was interpreted or truncated", count, want, err)
		}
	}
	for _, value := range []int64{math.MinInt64, math.MinInt32 - 1, math.MaxInt32 + 1, math.MaxInt64} {
		count, err := wapIndexEditOrderRowsAffected(orderWriteResult{count: value})
		if count != 0 || !errors.Is(err, ErrWapIndexEditOrderWritePending) {
			t.Fatal("unrepresentable original Int32 result became success", value, count, err)
		}
	}
	probe := errors.New("native RowsAffected failure")
	if count, err := wapIndexEditOrderRowsAffected(orderWriteResult{count: 1, err: probe}); count != 0 || !errors.Is(err, probe) {
		t.Fatal("RowsAffected failure was swallowed", count, err)
	}
}
