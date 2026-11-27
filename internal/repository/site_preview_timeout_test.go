package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
)

type sitePreviewDeadlineConnector struct {
	openDeadline, queryDeadline bool
	queryRemaining              time.Duration
	events                      []string
}

func (c *sitePreviewDeadlineConnector) Connect(ctx context.Context) (driver.Conn, error) {
	_, c.openDeadline = ctx.Deadline()
	c.events = append(c.events, "open")
	return &sitePreviewDeadlineConn{connector: c}, nil
}
func (c *sitePreviewDeadlineConnector) Driver() driver.Driver { return sitePreviewDeadlineDriver{} }

type sitePreviewDeadlineDriver struct{}

func (sitePreviewDeadlineDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("only context-aware connector is supported")
}

type sitePreviewDeadlineConn struct{ connector *sitePreviewDeadlineConnector }

func (c *sitePreviewDeadlineConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c *sitePreviewDeadlineConn) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}
func (c *sitePreviewDeadlineConn) Close() error { return nil }
func (c *sitePreviewDeadlineConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	deadline, exists := ctx.Deadline()
	c.connector.queryDeadline = exists
	c.connector.queryRemaining = time.Until(deadline)
	c.connector.events = append(c.connector.events, "query")
	return &sitePreviewDeadlineRows{connector: c.connector}, nil
}

type sitePreviewDeadlineRows struct{ connector *sitePreviewDeadlineConnector }

func (r *sitePreviewDeadlineRows) Columns() []string { return sitePreviewTestColumns }
func (r *sitePreviewDeadlineRows) Next([]driver.Value) error {
	r.connector.events = append(r.connector.events, "fill")
	return io.EOF
}
func (r *sitePreviewDeadlineRows) Close() error {
	r.connector.events = append(r.connector.events, "rows-close")
	return nil
}

func TestSitePreviewStyleOpenBeforeCommandTimeout(t *testing.T) {
	connector := &sitePreviewDeadlineConnector{}
	db := sql.OpenDB(connector)
	defer db.Close()
	list, err := (&SitePreviewStyleConnection{DB: db}).GetStyleList(context.Background(), &auth.WAP2StyleModel{})
	if err != nil || list != nil || connector.openDeadline || !connector.queryDeadline || connector.queryRemaining < 119*time.Second || connector.queryRemaining > 120*time.Second || !reflect.DeepEqual(connector.events, []string{"open", "query", "fill", "rows-close"}) {
		t.Fatal("original connection Open/120-second command/complete Fill order differs", err, connector.events, connector.openDeadline, connector.queryRemaining)
	}
	parent, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	connector = &sitePreviewDeadlineConnector{}
	other := sql.OpenDB(connector)
	defer other.Close()
	_, err = (&SitePreviewStyleConnection{DB: other}).GetStyleList(parent, &auth.WAP2StyleModel{})
	if err != nil || !connector.openDeadline || !connector.queryDeadline || connector.queryRemaining <= 0 || connector.queryRemaining > 10*time.Second {
		t.Fatal("style command ignored existing request deadline", err, connector.queryRemaining)
	}
}
