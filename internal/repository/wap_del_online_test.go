package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPDelOnlineSavedDALAndExactZeroOrder(t *testing.T) {
	text := legacy.TextFromString
	for _, receiver := range []any{nil, (*WAPUserBLL)(nil), &WAPUserBLL{}} {
		if err := DelOnlineWAPSavedBLL(context.Background(), receiver, nil, text("0")); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("exact zero bypassed original BLL saved-DAL dereference", err)
		}
	}
	b := &WAPUserBLL{dal: &wapUserDAL{}}
	if err := b.DelOnline(context.Background(), nil, text("0")); err != nil {
		t.Fatal("exact zero attempted to open a connection", err)
	}
	if err := b.DelOnline(context.Background(), nil, text("00")); !errors.Is(err, auth.ErrWAPLoadTailPending) {
		t.Fatal("non-exact zero skipped the saved command connection", err)
	}
	if err := DelOnlineWAPSavedBLL(context.Background(), new(int), nil, text("0")); !errors.Is(err, auth.ErrWAPLoadTailPending) {
		t.Fatal("wrong saved receiver bypassed its DAL", err)
	}

	query, queryMock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer query.Close()
	command, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer command.Close()
	runtime := NewWAPBLLRuntimeWithCommands(Users{DB: query, Timeout: time.Nanosecond}, command, nil)
	saved, err := runtime.NewUserBLL(text("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		site, interval legacy.Text
		filtered       bool
		minutes, id    any
	}{
		{text("1000"), text("245"), true, int64(245), int64(1000)},
		{text("0 "), text("00"), false, int64(0), nil},
		{nil, text("-1"), false, int64(-1), nil},
		{text("00"), nil, true, nil, int64(0)},
	} {
		e := mock.ExpectExec(wapDelOnlineSQL(c.filtered))
		if c.filtered {
			e.WithArgs(c.minutes, c.id)
		} else {
			e.WithArgs(c.minutes)
		}
		e.WillReturnResult(sqlmock.NewResult(0, -1)).WillDelayFor(2 * time.Millisecond)
		if err := saved.DelOnline(context.Background(), c.site, c.interval); err != nil {
			t.Fatal("saved command was preempted by unrelated query timeout", err)
		}
	}
	stop := errors.New("command execution failure")
	mock.ExpectExec(wapDelOnlineSQL(true)).WithArgs(int64(1), int64(1000)).WillReturnError(stop)
	if err := saved.DelOnline(context.Background(), text("1000"), text("1")); !errors.Is(err, stop) {
		t.Fatal("original procedure failure was swallowed", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := queryMock.ExpectationsWereMet(); err != nil {
		t.Fatal("DelOnline used the query pool instead of saved CommandDB", err)
	}
	mock.ExpectClose()
	if err := command.Close(); err != nil {
		t.Fatal(err)
	}
	if err := saved.DelOnline(context.Background(), text("bad site"), text("bad interval")); err == nil {
		t.Fatal("closed command pool did not fail Open before parameter conversion")
	} else {
		var conversion *legacy.WAPDelOnlineParameterError
		if errors.As(err, &conversion) || err.Error() != "sql: database is closed" {
			t.Fatal("parameter conversion ran before original Open", err)
		}
	}
}

type delOnlineDeadlineProbe struct {
	openDeadline bool
	opened, end  time.Time
}

func (p *delOnlineDeadlineProbe) Driver() driver.Driver { return p }
func (p *delOnlineDeadlineProbe) Open(string) (driver.Conn, error) {
	return nil, errors.New("probe must use its connector")
}
func (p *delOnlineDeadlineProbe) Connect(ctx context.Context) (driver.Conn, error) {
	_, p.openDeadline = ctx.Deadline()
	time.Sleep(5 * time.Millisecond)
	p.opened = time.Now()
	return p, nil
}
func (p *delOnlineDeadlineProbe) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("probe command must use ExecContext")
}
func (p *delOnlineDeadlineProbe) Close() error { return nil }
func (p *delOnlineDeadlineProbe) Begin() (driver.Tx, error) {
	return nil, errors.New("DelOnline must not introduce a transaction")
}
func (p *delOnlineDeadlineProbe) ExecContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Result, error) {
	p.end, _ = ctx.Deadline()
	return delOnlineVoidResult{}, nil
}

type delOnlineVoidResult struct{}

func (delOnlineVoidResult) LastInsertId() (int64, error) { panic("DelOnline read a void result") }
func (delOnlineVoidResult) RowsAffected() (int64, error) { panic("DelOnline read a void result") }

func TestWAPDelOnlineCommandDeadlineStartsAfterOpen(t *testing.T) {
	p := &delOnlineDeadlineProbe{}
	db := sql.OpenDB(p)
	defer db.Close()
	runtime := NewWAPBLLRuntimeWithCommands(Users{Timeout: time.Nanosecond}, db, nil)
	b, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.DelOnline(context.Background(), legacy.TextFromString("1000"), legacy.TextFromString("245")); err != nil {
		t.Fatal(err)
	}
	if p.openDeadline || p.end.IsZero() || p.end.Sub(p.opened) < 120*time.Second || p.end.Sub(p.opened) > 121*time.Second {
		t.Fatal("120-second command deadline did not start after successful Open", p.openDeadline, p.end.Sub(p.opened))
	}
}
