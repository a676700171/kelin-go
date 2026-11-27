package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func cardSource(site, ids string) legacy.Text {
	return legacy.TextFromString(wapCardIDPrefix + site + wapCardIDMiddle + ids + ")")
}

func cardMockRows() *sqlmock.Rows {
	columns := make([]*sqlmock.Column, len(wapCardIDColumns))
	for i, name := range wapCardIDColumns {
		columns[i] = sqlmock.NewColumn(name).OfType(wapCardIDTypes[i], nil).Nullable(i >= 6)
	}
	return sqlmock.NewRowsWithColumnDefinition(columns...)
}

func TestWAPCardSQLAgainstOriginalServer(t *testing.T) {
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_card_names.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "56FAD9C547EF5E1BAE23B8A55D12EDDCC38EDE1F3CF5A087EDC9062948ECD1F6" {
		t.Fatal("Card SQL oracle changed", err)
	}
	type capture struct {
		Site, IDs legacy.Text
		Error     *int
		Rows      [][]*string
	}
	var f struct {
		Collation  string
		Comparison []struct {
			Key     legacy.Text
			Capture capture
		}
		Numeric []capture
		Seeds   [][]string
	}
	if err := json.Unmarshal(raw, &f); err != nil || f.Collation != "Chinese_PRC_CI_AS" || len(f.Comparison) != 136 || len(f.Numeric) != 729 {
		t.Fatal("incomplete Card SQL evidence", err)
	}
	matched, pending := 0, 0
	for _, c := range f.Comparison {
		got, err := cardTypeMatches(c.Key.String())
		if err != nil {
			if !errors.Is(err, auth.ErrWAPCardIDNamesPending) {
				t.Fatal(err)
			}
			pending++
			continue
		}
		if c.Capture.Error != nil || got != (len(c.Capture.Rows) != 0) {
			t.Fatal("Card collation mismatch", c.Key.String(), got)
		}
		matched++
	}
	numeric, unverified := 0, 0
	for _, c := range f.Numeric {
		_, args, err := parseWAPCardIDSQL(cardSource(c.Site.String(), c.IDs.String()))
		if err != nil {
			if !errors.Is(err, auth.ErrWAPCardIDNamesPending) {
				t.Fatal(err)
			}
			unverified++
			continue
		}
		if c.Error != nil {
			t.Fatal("accepted Card SQL has original error", c.Site.String(), c.IDs.String(), *c.Error)
		}
		want := map[string]bool{}
		for _, seed := range f.Seeds {
			site, _ := strconv.ParseInt(seed[1], 10, 64)
			id, _ := strconv.ParseInt(seed[0], 10, 64)
			if args[0] != site {
				continue
			}
			for _, arg := range args[1:] {
				if arg == id {
					want[seed[0]] = true
				}
			}
		}
		if len(c.Rows) != len(want) {
			t.Fatal("Card numeric membership differs", c.Site.String(), c.IDs.String())
		}
		for _, row := range c.Rows {
			if row[0] == nil || !want[*row[0]] {
				t.Fatal("Card row differs")
			}
			delete(want, *row[0])
		}
		numeric++
	}
	if matched != 132 || pending != 4 || numeric == 0 || unverified == 0 {
		t.Fatal("Card verified scope changed", matched, pending, numeric, unverified)
	}
	t.Logf("original Card SQL: %d collation comparisons; %d numeric pairs; %d comparison/%d expression boundaries remain pending", matched, numeric, pending, unverified)
}

func TestWAPCardSavedCommandAndResultOrder(t *testing.T) {
	queryDB, queryMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer queryDB.Close()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := &WAPBLLConnection{CommandDB: db, Users: Users{DB: queryDB, Timeout: time.Nanosecond}}
	query, args, err := parseWAPCardIDSQL(cardSource(" +001000\t", "101,100,101,0"))
	if err != nil || len(args) != 5 {
		t.Fatal(err)
	}
	rows := cardMockRows().AddRow(101, 1000, "second", 0, 0, "CARD ", nil, nil).AddRow(100, 1000, "first", 0, 0, "card", nil, nil).AddRow(102, 1000, "excluded", 0, 0, "group", nil, nil)
	mock.ExpectQuery(query).WithArgs(int64(1000), int64(101), int64(100), int64(101), int64(0)).WillReturnRows(rows).WillDelayFor(2 * time.Millisecond)
	data, err := c.QueryCardIDNames(context.Background(), 1, cardSource(" +001000\t", "101,100,101,0"))
	if err != nil {
		t.Fatal(err)
	}
	p := auth.WAPCardIDDatasetSteps()
	p.Trim = auth.TrimWAPVersionAuto
	p.Numeric = auth.WAPRequestNumeric
	p.Connection = func() (any, error) { return c, nil }
	p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { return data, nil }
	p.MyID = func(name, lang legacy.Text) (legacy.Text, error) { return name, nil }
	name, err := auth.GetWAPCardIDNames(legacy.TextFromString("1000"), legacy.TextFromString("100|101"), nil, p)
	if err != nil || name.String() != "second ; first ; " {
		t.Fatal("database result order/card comparison replaced", name.String(), err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := queryMock.ExpectationsWereMet(); err != nil {
		t.Fatal("used short-query pool", err)
	}
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.QueryCardIDNames(context.Background(), 1, cardSource("bad", "bad,0")); err == nil || err.Error() != "sql: database is closed" {
		t.Fatal("SQL adaptation preceded Open", err)
	}
}

func TestWAPCardUnknownStorageRemainsPending(t *testing.T) {
	for _, s := range []legacy.Text{nil, legacy.TextFromString("SELECT 1"), cardSource("", "1,0"), cardSource("1000", "1"), cardSource("1000", "1\x00,0"), cardSource("1000", "1e0,0"), cardSource("9223372036854775808", "1,0")} {
		if _, _, err := parseWAPCardIDSQL(s); !errors.Is(err, auth.ErrWAPCardIDNamesPending) {
			t.Fatal("unknown expression became allowed", err)
		}
	}
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q, _, err := parseWAPCardIDSQL(cardSource("1000", "100,0"))
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(q).WithArgs(int64(1000), int64(100), int64(0)).WillReturnRows(cardMockRows().AddRow(100, 1000, "name", 0, 0, "\uff43\uff41\uff52\uff44", nil, nil))
	if _, err := (&WAPBLLConnection{CommandDB: db}).QueryCardIDNames(context.Background(), 1, cardSource("1000", "100,0")); !errors.Is(err, auth.ErrWAPCardIDNamesPending) {
		t.Fatal("unknown collation became excluded", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPCardOriginalNVarcharStorageRanges(t *testing.T) {
	if got, err := cardTypeMatches("card" + strings.Repeat(" ", 46)); err != nil || !got {
		t.Fatal("original 50-unit systype boundary differs", got, err)
	}
	if _, err := cardTypeMatches(strings.Repeat("a", 51)); !errors.Is(err, auth.ErrWAPCardIDNamesPending) {
		t.Fatal("wider MySQL systype silently admitted", err)
	}
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	query, _, err := parseWAPCardIDSQL(cardSource("1000", "100,0"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		pending bool
	}{{strings.Repeat("a", 200), false}, {strings.Repeat("a", 201), true}, {strings.Repeat("\U0001F600", 100), false}, {strings.Repeat("\U0001F600", 101), true}} {
		mock.ExpectQuery(query).WithArgs(int64(1000), int64(100), int64(0)).WillReturnRows(cardMockRows().AddRow(100, 1000, tc.name, 0, 0, "card", nil, nil))
		data, err := (&WAPBLLConnection{CommandDB: db}).QueryCardIDNames(context.Background(), 1, cardSource("1000", "100,0"))
		if tc.pending {
			if !errors.Is(err, auth.ErrWAPCardIDNamesPending) {
				t.Fatal("wider MySQL UTF16 name admitted", err)
			}
		} else if err != nil || data == nil {
			t.Fatal("original UTF16 boundary rejected", err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPCardSchemaDriftDoesNotCoercePermissions(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	query, _, err := parseWAPCardIDSQL(cardSource("1000", "100,0"))
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"text-id", "unsigned-id", "nullable-name", "blob-name", "unknown-metadata"} {
		columns := make([]*sqlmock.Column, len(wapCardIDColumns))
		for i, name := range wapCardIDColumns {
			typ, nullable := wapCardIDTypes[i], i >= 6
			if i == 0 && state == "text-id" {
				typ = "VARCHAR"
			}
			if i == 0 && state == "unsigned-id" {
				typ = "UNSIGNED BIGINT"
			}
			if i == 2 && state == "nullable-name" {
				nullable = true
			}
			if i == 2 && state == "blob-name" {
				typ = "BLOB"
			}
			columns[i] = sqlmock.NewColumn(name).OfType(typ, nil).Nullable(nullable)
		}
		rows := sqlmock.NewRowsWithColumnDefinition(columns...)
		if state == "unknown-metadata" {
			rows = sqlmock.NewRows(wapCardIDColumns)
		}
		mock.ExpectQuery(query).WithArgs(int64(1000), int64(100), int64(0)).WillReturnRows(rows)
		if _, err := (&WAPBLLConnection{CommandDB: db}).QueryCardIDNames(context.Background(), 1, cardSource("1000", "100,0")); !errors.Is(err, auth.ErrWAPCardIDNamesPending) {
			t.Fatal("unknown schema silently became empty result", state, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

type cardDeadlineProbe struct{ rolePassDeadlineProbe }

func (p *cardDeadlineProbe) Driver() driver.Driver { return p }
func (p *cardDeadlineProbe) Connect(ctx context.Context) (driver.Conn, error) {
	_, p.openDeadline = ctx.Deadline()
	time.Sleep(5 * time.Millisecond)
	p.opened = time.Now()
	return p, nil
}
func (p *cardDeadlineProbe) QueryContext(ctx context.Context, q string, _ []driver.NamedValue) (driver.Rows, error) {
	p.end, _ = ctx.Deadline()
	want, _, _ := parseWAPCardIDSQL(cardSource("1000", "100,0"))
	if q != want {
		return nil, errors.New("Card SQL changed")
	}
	return cardProbeRows{}, nil
}

type cardProbeRows struct{}

func (cardProbeRows) Columns() []string                       { return wapCardIDColumns }
func (cardProbeRows) Close() error                            { return nil }
func (cardProbeRows) Next([]driver.Value) error               { return io.EOF }
func (cardProbeRows) ColumnTypeDatabaseTypeName(i int) string { return wapCardIDTypes[i] }
func (cardProbeRows) ColumnTypeNullable(i int) (bool, bool)   { return i >= 6, true }
func TestWAPCardDeadlineStartsAfterOpen(t *testing.T) {
	p := &cardDeadlineProbe{}
	db := sql.OpenDB(p)
	defer db.Close()
	_, err := (&WAPBLLConnection{CommandDB: db, Users: Users{Timeout: time.Nanosecond}}).QueryCardIDNames(context.Background(), 1, cardSource("1000", "100,0"))
	if err != nil || p.openDeadline || p.end.Sub(p.opened) < 120*time.Second || p.end.Sub(p.opened) > 121*time.Second {
		t.Fatal("Card Open/deadline changed", err, p.end.Sub(p.opened))
	}
}
