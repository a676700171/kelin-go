package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

type bbsSearchFalseSQLTrace struct {
	mu      sync.Mutex
	queries []string
}

func (t *bbsSearchFalseSQLTrace) record(query string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.queries = append(t.queries, query)
}

func (t *bbsSearchFalseSQLTrace) Snapshot() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.queries)
}

type bbsSearchFalseTraceConnector struct {
	pinned *userVisitWritePinnedConnector
	trace  *bbsSearchFalseSQLTrace
}

func (c *bbsSearchFalseTraceConnector) Driver() driver.Driver { return c.pinned.Driver() }
func (c *bbsSearchFalseTraceConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.pinned.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &bbsSearchFalseTraceConn{Conn: conn, trace: c.trace}, nil
}

type bbsSearchFalseTraceConn struct {
	driver.Conn
	trace *bbsSearchFalseSQLTrace
}

func (c *bbsSearchFalseTraceConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.trace.record(query)
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

func (c *bbsSearchFalseTraceConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.trace.record(query)
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, query, args)
}

// The recorder changes no connection, rows or parameters. The existing pinned
// connector still refuses reconnection before fixtures can reach source tables.
func openBBSSearchFalseReplay(t *testing.T) (*sql.DB, *bbsSearchFalseSQLTrace, *sql.DB) {
	t.Helper()
	if os.Getenv("KELIN_TEST_BBS_SEARCH_FALSE_ISOLATED") != "1" {
		t.Skip("requires explicitly authorized managed MySQL isolated forum fixtures")
	}
	return openBBSSearchTraceReplay(t, "KELIN_TEST_BBS_SEARCH_FALSE_FIXTURES")
}

func openBBSSearchDaysReplay(t *testing.T) (*sql.DB, *bbsSearchFalseSQLTrace, *sql.DB) {
	t.Helper()
	return openBBSSearchTraceReplay(t, "KELIN_TEST_BBS_SEARCH_DAYS_FIXTURES")
}

func openBBSSearchTraceReplay(t *testing.T, fixtureFlag string) (*sql.DB, *bbsSearchFalseSQLTrace, *sql.DB) {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || os.Getenv("KELIN_TEST_USER_VISIT_FIXTURES") != "1" || os.Getenv(fixtureFlag) != "1" {
		t.Skip("requires explicitly authorized managed MySQL forum replay fixtures")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("forum fixture scope changed")
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("managed fixture credential missing")
	}
	cfg.MySQL.Username = "root"
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	driverConfig.ClientFoundRows = true
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	trace := &bbsSearchFalseSQLTrace{}
	db := sql.OpenDB(&bbsSearchFalseTraceConnector{pinned: &userVisitWritePinnedConnector{inner: inner}, trace: trace})
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { _ = db.Close() })
	var principal string
	if err := db.QueryRow("SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "root@localhost" {
		t.Fatal("managed fixture principal changed", err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Raw(func(actual any) error {
		wrapped, ok := actual.(*bbsSearchFalseTraceConn)
		if !ok {
			return errors.New("forum fixture driver recording boundary missing")
		}
		if _, ok := wrapped.Conn.(*userVisitWritePinnedConn); !ok {
			return errors.New("forum fixture driver is not pinned")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	witness := sql.OpenDB(inner)
	witness.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = witness.Close() })
	return db, trace, witness
}
