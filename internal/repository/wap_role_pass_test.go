package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func rolePassSource(user, class string) legacy.Text {
	return legacy.TextFromString(wapRolePassPrefix + user + wapRolePassMiddle + class)
}

func TestWAPRolePassSavedCommandConnection(t *testing.T) {
	queryDB, queryMock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer queryDB.Close()
	commandDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer commandDB.Close()
	c := &WAPBLLConnection{Users: Users{DB: queryDB, Timeout: time.Nanosecond}, CommandDB: commandDB}
	for _, count := range []int{0, 1} {
		rows := sqlmock.NewRows([]string{"role_id", "classid", "siteid", "HangBiaoShi"})
		if count == 1 {
			rows.AddRow(int64(8), int64(99), int64(2000), nil)
		}
		mock.ExpectQuery(wapRolePassSQL).WithArgs(int64(7), int64(99)).WillReturnRows(rows).WillDelayFor(2 * time.Millisecond)
		data, err := c.QueryRolePass(context.Background(), 1, rolePassSource(" +0007\t", "99"))
		if err != nil || data == nil || len(data.Tables.Values[0].Rows.Values) != count {
			t.Fatal("saved command/count projection failed", data, err)
		}
	}
	stop := errors.New("original ExecuteDataset failure")
	mock.ExpectQuery(wapRolePassSQL).WithArgs(nil, int64(-1)).WillReturnError(stop)
	if _, err := c.QueryRolePass(context.Background(), 1, rolePassSource("NULL", "-1")); !errors.Is(err, stop) {
		t.Fatal("SQL NULL/error swallowed", err)
	}
	if _, err := c.QueryRolePass(context.Background(), 1, rolePassSource("1+1", "99")); !errors.Is(err, auth.ErrWAPRolePassPending) {
		t.Fatal("unverified SQL expression became a permission", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := queryMock.ExpectationsWereMet(); err != nil {
		t.Fatal("RolePass used query pool", err)
	}
	mock.ExpectClose()
	if err := commandDB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.QueryRolePass(context.Background(), 1, rolePassSource("bad", "bad")); err == nil || err.Error() != "sql: database is closed" {
		t.Fatal("SQL adaptation preceded Open", err)
	}
}

func TestWAPRolePassUnverifiedShapeNeverDefaultsFalse(t *testing.T) {
	for _, source := range []legacy.Text{nil, legacy.TextFromString("SELECT 1"), rolePassSource("", "1"), rolePassSource("1", ""), rolePassSource("1\x00", "2"), rolePassSource("1", "1 OR 1=1"), rolePassSource("9223372036854775808", "1")} {
		if _, _, err := parseWAPRolePassSQL(source); !errors.Is(err, auth.ErrWAPRolePassPending) {
			t.Fatal("unverified query accepted", source, err)
		}
	}
}

type rolePassDeadlineProbe struct {
	openDeadline bool
	opened, end  time.Time
}

func (p *rolePassDeadlineProbe) Driver() driver.Driver { return p }
func (p *rolePassDeadlineProbe) Open(string) (driver.Conn, error) {
	return nil, errors.New("use connector")
}
func (p *rolePassDeadlineProbe) Connect(ctx context.Context) (driver.Conn, error) {
	_, p.openDeadline = ctx.Deadline()
	time.Sleep(5 * time.Millisecond)
	p.opened = time.Now()
	return p, nil
}
func (p *rolePassDeadlineProbe) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("use QueryContext")
}
func (p *rolePassDeadlineProbe) Close() error { return nil }
func (p *rolePassDeadlineProbe) Begin() (driver.Tx, error) {
	return nil, errors.New("RolePass must not add transaction")
}
func (p *rolePassDeadlineProbe) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	p.end, _ = ctx.Deadline()
	if query != wapRolePassSQL {
		return nil, errors.New("SQL changed")
	}
	return rolePassProbeRows{}, nil
}

type rolePassProbeRows struct{}

func (rolePassProbeRows) Columns() []string {
	return []string{"role_id", "classid", "siteid", "HangBiaoShi"}
}
func (rolePassProbeRows) Close() error              { return nil }
func (rolePassProbeRows) Next([]driver.Value) error { return io.EOF }
func TestWAPRolePassDeadlineStartsAfterOpen(t *testing.T) {
	p := &rolePassDeadlineProbe{}
	db := sql.OpenDB(p)
	defer db.Close()
	c := &WAPBLLConnection{CommandDB: db, Users: Users{Timeout: time.Nanosecond}}
	if _, err := c.QueryRolePass(context.Background(), 1, rolePassSource("7", "99")); err != nil {
		t.Fatal(err)
	}
	if p.openDeadline || p.end.IsZero() || p.end.Sub(p.opened) < 120*time.Second || p.end.Sub(p.opened) > 121*time.Second {
		t.Fatal("command deadline did not start after Open", p.openDeadline, p.end.Sub(p.opened))
	}
}
