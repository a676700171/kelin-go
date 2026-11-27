package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type smallTypeConnector struct {
	t          *testing.T
	query      string
	args       []driver.NamedValue
	values     []driver.Value
	openError  error
	columns    []string
	columnType string
	calls      int
}

func (p *smallTypeConnector) Connect(context.Context) (driver.Conn, error) {
	if p.openError != nil {
		return nil, p.openError
	}
	return &smallTypeProbeConn{p}, nil
}
func (p *smallTypeConnector) Driver() driver.Driver { return smallTypeProbeDriver{} }

type smallTypeProbeDriver struct{}

func (smallTypeProbeDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("Connector required")
}

type smallTypeProbeConn struct{ p *smallTypeConnector }

func (c *smallTypeProbeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected Prepare")
}
func (c *smallTypeProbeConn) Close() error              { return nil }
func (c *smallTypeProbeConn) Begin() (driver.Tx, error) { return nil, errors.New("unexpected Begin") }
func (c *smallTypeProbeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.p.calls++
	c.p.query = query
	c.p.args = append([]driver.NamedValue{}, args...)
	if _, ok := ctx.Deadline(); !ok {
		c.p.t.Fatal("original command lost deadline")
	}
	return &smallTypeProbeRows{p: c.p}, nil
}

type smallTypeProbeRows struct {
	p     *smallTypeConnector
	index int
}

func (r *smallTypeProbeRows) Columns() []string {
	if r.p.columns != nil {
		return r.p.columns
	}
	return []string{"subclassname"}
}
func (r *smallTypeProbeRows) Close() error { return nil }
func (r *smallTypeProbeRows) Next(dest []driver.Value) error {
	if r.index >= len(r.p.values) {
		return io.EOF
	}
	dest[0] = r.p.values[r.index]
	r.index++
	return nil
}
func (r *smallTypeProbeRows) ColumnTypeDatabaseTypeName(int) string {
	if r.p.columnType != "" {
		return r.p.columnType
	}
	return "VARCHAR"
}

func TestWAPSmallTypeNameSavedProviderAndResultMapping(t *testing.T) {
	for _, values := range [][]driver.Value{nil, {nil}, {""}, {"\u5c0f\u5206\u7c7b<&"}} {
		probe := &smallTypeConnector{t: t, values: values}
		db := sql.OpenDB(probe)
		defer db.Close()
		wrong := sql.OpenDB(&smallTypeConnector{t: t, openError: errors.New("wrong mutable Users provider")})
		defer wrong.Close()
		conn := &WAPBLLConnection{Users: Users{DB: wrong}, CommandDB: db}
		data, err := conn.QueryWAPSmallTypeName(context.Background(), 1, legacy.TextFromString("select subclassname from wap2_smalltype where siteid=-9223372036854775808 and id=7"))
		if err != nil || data == nil || probe.calls != 1 || probe.query != wapSmallTypeNameSQL || !reflect.DeepEqual(probe.args, []driver.NamedValue{{Ordinal: 1, Value: int64(-9223372036854775808)}, {Ordinal: 2, Value: int64(7)}}) {
			t.Fatal("saved owner/query mapping", err, probe.query, probe.args)
		}
		if len(data.Tables.Values[0].Rows.Values) != len(values) {
			t.Fatal("NULL/empty row shape changed")
		}
		if len(values) != 0 {
			cell := data.Tables.Values[0].Rows.Values[0].Cells["subclassname"]
			if values[0] == nil {
				if _, ok := cell.(*auth.WAPCountDBNull); !ok {
					t.Fatal("DBNull became empty string")
				}
			} else {
				if value, ok := cell.(*auth.WAPCountString); !ok || value.Value.String() != values[0].(string) {
					t.Fatal("raw string changed", cell)
				}
			}
		}
	}
}

func TestWAPSmallTypeNameMissingProviderAndUnknownDomainsRemainPending(t *testing.T) {
	for _, conn := range []*WAPBLLConnection{nil, {}} {
		if _, err := conn.QueryWAPSmallTypeName(context.Background(), 1, nil); !errors.Is(err, auth.ErrWAPSmallTypeNamePending) {
			t.Fatal("absent provider fabricated", err)
		}
	}
	for _, probe := range []*smallTypeConnector{{values: []driver.Value{"first", "second"}}, {values: []driver.Value{"\xff"}}, {columns: []string{"wrong"}}, {columnType: "BIGINT"}} {
		probe.t = t
		db := sql.OpenDB(probe)
		defer db.Close()
		if _, err := (&WAPBLLConnection{CommandDB: db}).QueryWAPSmallTypeName(context.Background(), 1, legacy.TextFromString("select subclassname from wap2_smalltype where siteid=1000 and id=7")); !errors.Is(err, auth.ErrWAPSmallTypeNamePending) {
			t.Fatal("unverified type/encoding/ordering fabricated", err)
		}
	}
	for _, raw := range []string{"", "select subclassname from wap2_smalltype where siteid=01 and id=7", "select subclassname from wap2_smalltype where siteid=1 and id=7;select 1", "select subclassname from wap2_smalltype where siteid=9223372036854775808 and id=7"} {
		if _, _, err := parseWAPSmallTypeNameSQL(legacy.TextFromString(raw)); !errors.Is(err, auth.ErrWAPSmallTypeNamePending) {
			t.Fatal("noncanonical command accepted", raw, err)
		}
	}
}
