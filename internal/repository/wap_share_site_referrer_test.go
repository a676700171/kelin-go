package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func shareSiteReferrerSource(site, user string) legacy.Text {
	return legacy.TextFromString("select userid  from wap_friends where siteid=" + site + " and  friendtype=5  and  frienduserid =" + user)
}

func shareSiteReferrerMock(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return &WAPBLLConnection{CommandDB: db}, mock
}

func shareSiteReferrerRows(values ...driver.Value) *sqlmock.Rows {
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("userid").OfType("BIGINT", int64(0)))
	for _, value := range values {
		rows.AddRow(value)
	}
	return rows
}

func TestWAPShareSiteReferrerLiteralPlan(t *testing.T) {
	for _, tc := range []struct {
		site, user         string
		wantSite, wantUser int64
	}{
		{"1000", "1001", 1000, 1001},
		{" +001000\t", "\r\n-00023 ", 1000, -23},
		{"-9223372036854775808", "+9223372036854775807", math.MinInt64, math.MaxInt64},
		{"-0", "+0", 0, 0},
	} {
		source := shareSiteReferrerSource(tc.site, tc.user)
		before := slices.Clone(source)
		site, user, err := parseWAPShareSiteReferrerSQL(source)
		if err != nil || site != tc.wantSite || user != tc.wantUser || !slices.Equal(source, before) {
			t.Fatal(tc, site, user, err)
		}
	}
	const want = "SELECT `userid` FROM `wap_friends` WHERE `siteid`=? AND `friendtype`=5 AND `frienduserid`=?"
	if wapShareSiteReferrerSQL != want {
		t.Fatal("projection/predicates or unordered complete result changed", wapShareSiteReferrerSQL)
	}
}

func TestWAPShareSiteReferrerUnverifiedInputPending(t *testing.T) {
	good := shareSiteReferrerSource("1000", "1001").String()
	inputs := []legacy.Text{nil, {}, {0xd800},
		legacy.TextFromString(strings.Replace(good, "select userid  ", "SELECT userid ", 1)),
		legacy.TextFromString(strings.Replace(good, "friendtype=5", "friendtype=0", 1)),
		legacy.TextFromString(strings.Replace(good, "frienduserid =", "userid =", 1)),
		legacy.TextFromString(good + " ORDER BY id"),
		legacy.TextFromString(good + " LIMIT 1"),
		legacy.TextFromString(good + "; select 1"),
		append(shareSiteReferrerSource("1000", "1001"), 0xd800),
	}
	for _, literal := range []string{"", "+", "--1", "1+2", "1 OR 1=1", "1.0", "1e0", "0x1", "(1)", "1/*x*/", "9223372036854775808", "-9223372036854775809", "\u00a01", "\uff11", "1\x00"} {
		inputs = append(inputs, shareSiteReferrerSource(literal, "1"), shareSiteReferrerSource("1", literal))
	}
	for _, source := range inputs {
		_, _, err := parseWAPShareSiteReferrerSQL(source)
		if !errors.Is(err, ErrWAPShareSiteReferrerPending) || errors.Is(err, auth.ErrWAPReplyGuardPending) {
			t.Fatal(source, err)
		}
		conn, _ := shareSiteReferrerMock(t)
		if data, err := conn.QueryWAPShareSiteReferrer(context.Background(), 1, source); data != nil || !errors.Is(err, ErrWAPShareSiteReferrerPending) {
			t.Fatal("unsupported source reached provider query", data, err)
		}
	}
}

func TestWAPShareSiteReferrerDatasetAndBoxes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []driver.Value
		want   []*auth.WAPCountRow
	}{
		{"empty", nil, nil},
		{"zero", []driver.Value{int64(0)}, []*auth.WAPCountRow{{Cells: map[string]any{"userid": &auth.WAPCountInt64{Value: 0}}}}},
		{"max", []driver.Value{int64(math.MaxInt64)}, []*auth.WAPCountRow{{Cells: map[string]any{"userid": &auth.WAPCountInt64{Value: math.MaxInt64}}}}},
		{"min", []driver.Value{int64(math.MinInt64)}, []*auth.WAPCountRow{{Cells: map[string]any{"userid": &auth.WAPCountInt64{Value: math.MinInt64}}}}},
		{"null-box", []driver.Value{nil}, []*auth.WAPCountRow{{Cells: map[string]any{"userid": &auth.WAPCountDBNull{}}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, mock := shareSiteReferrerMock(t)
			mock.ExpectQuery(wapShareSiteReferrerSQL).WithArgs(int64(1000), int64(1001)).WillReturnRows(shareSiteReferrerRows(tc.values...)).RowsWillBeClosed()
			data, err := conn.QueryWAPShareSiteReferrer(context.Background(), 1, shareSiteReferrerSource("1000", "1001"))
			if err != nil || !reflect.DeepEqual(data, auth.NewWAPCountDataset(tc.want)) {
				t.Fatal(data, err)
			}
		})
	}
}

func TestWAPShareSiteReferrerMultipleRowsPendingAfterCompleteFill(t *testing.T) {
	failure := errors.New("later Fill failure")
	for _, tc := range []struct {
		name string
		rows *sqlmock.Rows
		want error
	}{
		{"different", shareSiteReferrerRows(int64(7), int64(8)), ErrWAPShareSiteReferrerPending},
		{"same", shareSiteReferrerRows(int64(7), int64(7)), ErrWAPShareSiteReferrerPending},
		{"nulls", shareSiteReferrerRows(nil, nil), ErrWAPShareSiteReferrerPending},
		{"later-row-failure", shareSiteReferrerRows(int64(7), int64(8), int64(9)).RowError(2, failure), failure},
		{"close-failure", shareSiteReferrerRows(int64(7), int64(8)).CloseError(failure), failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, mock := shareSiteReferrerMock(t)
			mock.ExpectQuery(wapShareSiteReferrerSQL).WithArgs(int64(1000), int64(1001)).WillReturnRows(tc.rows).RowsWillBeClosed()
			data, err := conn.QueryWAPShareSiteReferrer(context.Background(), 1, shareSiteReferrerSource("1000", "1001"))
			if data != nil || !errors.Is(err, tc.want) {
				t.Fatal(data, err)
			}
		})
	}
}

func TestWAPShareSiteReferrerProjectionAndProviderErrors(t *testing.T) {
	failure := errors.New("provider failure")
	for _, scenario := range []string{"query", "wrong-name", "extra-column", "unknown-type", "unsigned", "int", "text", "scan", "row", "close"} {
		t.Run(scenario, func(t *testing.T) {
			conn, mock := shareSiteReferrerMock(t)
			expect := mock.ExpectQuery(wapShareSiteReferrerSQL).WithArgs(int64(1000), int64(1001))
			var rows *sqlmock.Rows
			var want error = ErrWAPShareSiteReferrerPending
			switch scenario {
			case "query":
				expect.WillReturnError(failure)
				want = failure
			case "wrong-name":
				rows = sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("UserID").OfType("BIGINT", int64(0)))
			case "extra-column":
				rows = sqlmock.NewRows([]string{"userid", "id"})
			case "unknown-type":
				rows = sqlmock.NewRows([]string{"userid"})
			case "unsigned", "int", "text":
				kind := map[string]string{"unsigned": "UNSIGNED BIGINT", "int": "INT", "text": "VARCHAR"}[scenario]
				rows = sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("userid").OfType(kind, int64(0)))
			case "scan":
				rows = shareSiteReferrerRows("not an Int64")
				want = nil
			case "row":
				rows = shareSiteReferrerRows(int64(1)).RowError(0, failure)
				want = failure
			case "close":
				rows = shareSiteReferrerRows().CloseError(failure)
				want = failure
			}
			if rows != nil {
				expect.WillReturnRows(rows).RowsWillBeClosed()
			}
			data, err := conn.QueryWAPShareSiteReferrer(context.Background(), 1, shareSiteReferrerSource("1000", "1001"))
			if data != nil || err == nil || want != nil && !errors.Is(err, want) {
				t.Fatal(data, err)
			}
		})
	}
}

func TestWAPShareSiteReferrerSavedConnectionAndOpenBeforePlan(t *testing.T) {
	conn, mock := shareSiteReferrerMock(t)
	decoy, _ := shareSiteReferrerMock(t)
	conn.Users.DB = decoy.CommandDB
	mock.ExpectQuery(wapShareSiteReferrerSQL).WithArgs(int64(1000), int64(1001)).WillReturnRows(shareSiteReferrerRows(int64(7))).RowsWillBeClosed()
	if data, err := conn.QueryWAPShareSiteReferrer(context.Background(), 1, shareSiteReferrerSource("1000", "1001")); err != nil || data == nil {
		t.Fatal("reader used Users.DB rather than saved CommandDB", data, err)
	}
	for _, command := range []int32{0, 2, 4, -1} {
		if data, err := conn.QueryWAPShareSiteReferrer(context.Background(), command, shareSiteReferrerSource("1000", "1001")); data != nil || !errors.Is(err, ErrWAPShareSiteReferrerPending) {
			t.Fatal("unsupported CommandType reached query", data, err)
		}
	}
	mock.ExpectClose()
	if err := conn.CommandDB.Close(); err != nil {
		t.Fatal(err)
	}
	_, openErr := conn.CommandDB.Conn(context.Background())
	if openErr == nil {
		t.Fatal("closed mock pool")
	}
	for _, command := range []int32{1, 4} {
		if data, err := conn.QueryWAPShareSiteReferrer(context.Background(), command, legacy.Text{0xd800}); data != nil || err == nil || err.Error() != openErr.Error() {
			t.Fatal("Open must precede command/source validation", data, err, openErr)
		}
	}
	for _, missing := range []*WAPBLLConnection{nil, {}, {Users: Users{DB: decoy.CommandDB}}} {
		if data, err := missing.QueryWAPShareSiteReferrer(context.Background(), 1, nil); data != nil || !errors.Is(err, ErrWAPShareSiteReferrerPending) {
			t.Fatal("missing saved owner", data, err)
		}
	}
	canceled, _ := shareSiteReferrerMock(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if data, err := canceled.QueryWAPShareSiteReferrer(ctx, 1, nil); data != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled Open must precede source validation", data, err)
	}
}

type shareSiteReferrerProbe struct {
	openDeadline, queryDeadline time.Time
	query                       string
	args                        []driver.NamedValue
}

func (p *shareSiteReferrerProbe) Connect(ctx context.Context) (driver.Conn, error) {
	p.openDeadline, _ = ctx.Deadline()
	return &shareSiteReferrerProbeConn{probe: p}, nil
}

func (p *shareSiteReferrerProbe) Driver() driver.Driver { return shareSiteReferrerProbeDriver{} }

type shareSiteReferrerProbeDriver struct{}

func (shareSiteReferrerProbeDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("connector required")
}

type shareSiteReferrerProbeConn struct{ probe *shareSiteReferrerProbe }

func (*shareSiteReferrerProbeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("QueryContext required")
}
func (*shareSiteReferrerProbeConn) Close() error { return nil }
func (*shareSiteReferrerProbeConn) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}
func (c *shareSiteReferrerProbeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.probe.queryDeadline, _ = ctx.Deadline()
	c.probe.query = query
	c.probe.args = slices.Clone(args)
	return shareSiteReferrerProbeRows{}, nil
}

type shareSiteReferrerProbeRows struct{}

func (shareSiteReferrerProbeRows) Columns() []string {
	return []string{"userid"}
}
func (shareSiteReferrerProbeRows) Close() error {
	return nil
}
func (shareSiteReferrerProbeRows) Next([]driver.Value) error {
	return io.EOF
}
func (shareSiteReferrerProbeRows) ColumnTypeDatabaseTypeName(int) string {
	return "BIGINT"
}

func TestWAPShareSiteReferrerOpenBefore120SecondCommandDeadline(t *testing.T) {
	for _, limit := range []time.Duration{0, 30 * time.Second, 5 * time.Minute} {
		t.Run(limit.String(), func(t *testing.T) {
			ctx := context.Background()
			var callerDeadline time.Time
			if limit != 0 {
				callerDeadline = time.Now().Add(limit)
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, callerDeadline)
				defer cancel()
			}
			probe := &shareSiteReferrerProbe{}
			db := sql.OpenDB(probe)
			defer db.Close()
			before := time.Now()
			data, err := (&WAPBLLConnection{CommandDB: db}).QueryWAPShareSiteReferrer(ctx, 1, shareSiteReferrerSource("1000", "1001"))
			after := time.Now()
			if err != nil || data == nil || !probe.openDeadline.Equal(callerDeadline) {
				t.Fatal("Open acquired a command timeout instead of the caller context", data, err, probe.openDeadline, callerDeadline)
			}
			if limit == 30*time.Second {
				if !probe.queryDeadline.Equal(callerDeadline) {
					t.Fatal("earlier caller deadline was extended", probe.queryDeadline, callerDeadline)
				}
			} else if probe.queryDeadline.Before(before.Add(120*time.Second)) || probe.queryDeadline.After(after.Add(120*time.Second)) {
				t.Fatal("command timeout is not post-Open 120 seconds", probe.queryDeadline, before, after)
			}
			wantArgs := []driver.NamedValue{{Ordinal: 1, Value: int64(1000)}, {Ordinal: 2, Value: int64(1001)}}
			if probe.query != wapShareSiteReferrerSQL || !reflect.DeepEqual(probe.args, wantArgs) {
				t.Fatal("saved connector was not used", probe.query, probe.args)
			}
		})
	}
}
