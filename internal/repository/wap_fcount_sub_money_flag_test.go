package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func fcountFlagSource(ip, site, user string) legacy.Text {
	return legacy.TextFromString(wapFcountFlagPrefix + ip + wapFcountFlagMiddle + site + wapFcountFlagUser + user)
}

func fcountFlagMockRows() *sqlmock.Rows {
	return sqlmock.NewRowsWithColumnDefinition(
		sqlmock.NewColumn("fip").OfType("VARCHAR", "").Nullable(true),
		sqlmock.NewColumn("SubMoneyFlag").OfType("TEXT", "").Nullable(true),
	)
}

func TestWAPFcountFlagSQLAgainstOriginal(t *testing.T) {
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_fcount_flag.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "7C3EAA2FAF68983E92B68CC8FF9F29F783AB85A5882508B2298C991FE6804EE4" {
		t.Fatal("Fcount flag SQL oracle changed", err)
	}
	type capture struct {
		IP, Site, User legacy.Text
		Error          *int
		Rows           []legacy.Text
	}
	var f struct {
		Collation  string
		Comparison []struct {
			Stored  legacy.Text
			Capture capture
		}
		Numeric []capture
	}
	if err := json.Unmarshal(raw, &f); err != nil || f.Collation != "Chinese_PRC_CI_AS" || len(f.Comparison) != 625 || len(f.Numeric) != 121 {
		t.Fatal("Fcount flag SQL scope changed", err)
	}
	admitted, pending := 0, 0
	for _, tc := range f.Comparison {
		stored, e1 := fcountFlagComparisonKey(tc.Stored)
		requested, e2 := fcountFlagComparisonKey(tc.Capture.IP)
		if e1 != nil || e2 != nil {
			if e1 != nil && !errors.Is(e1, auth.ErrWAPFcountSubMoneyFlagPending) || e2 != nil && !errors.Is(e2, auth.ErrWAPFcountSubMoneyFlagPending) {
				t.Fatal(e1, e2)
			}
			pending++
			continue
		}
		if tc.Capture.Error != nil || (stored == requested) != (len(tc.Capture.Rows) == 1) {
			t.Fatal("original fip comparison differs", tc.Stored, tc.Capture.IP)
		}
		admitted++
	}
	numeric, expressions := 0, 0
	seeds := map[int64]bool{0: true, 1: true, 2147483648: true, 9223372036854775807: true, -9223372036854775808: true}
	for _, tc := range f.Numeric {
		_, site, user, err := parseWAPFcountFlagSQL(fcountFlagSource(tc.IP.String(), tc.Site.String(), tc.User.String()))
		if err != nil {
			if !errors.Is(err, auth.ErrWAPFcountSubMoneyFlagPending) {
				t.Fatal(err)
			}
			expressions++
			continue
		}
		if tc.Error != nil || (site == user && seeds[site]) != (len(tc.Rows) == 1) {
			t.Fatal("original parsed-long SQL membership differs", site, user)
		}
		numeric++
	}
	if admitted != 484 || pending != 141 || numeric != 36 || expressions != 85 {
		t.Fatal("Fcount SQL admission boundary changed", admitted, pending, numeric, expressions)
	}
	for _, tc := range []string{"", "+1", "01", "-0", "NULL", "1+0", "1 and 1=1", "9223372036854775808", "--1", " 1"} {
		if _, err := fcountFlagInteger(tc); !errors.Is(err, auth.ErrWAPFcountSubMoneyFlagPending) {
			t.Fatal("noncanonical boxed number admitted", strconv.Quote(tc), err)
		}
	}
	t.Log("484 fip comparisons and 36 parsed-long SQL pairs match original; 141 comparison/85 expression cases explicitly pending")
}

func TestWAPFcountFlagSavedCommandDataset(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	queryDB, queryMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer queryDB.Close()
	c := &WAPBLLConnection{CommandDB: db, Users: Users{DB: queryDB, Timeout: time.Nanosecond}}
	for _, tc := range []struct {
		ip, flag any
		want     string
	}{
		{"2001:DB8::A ", "CPASS7,", "CPASS7,"}, {"2001:db8::a", nil, ""}, {"2001:db8::b", "excluded", ""}, {nil, "excluded", ""},
	} {
		mock.ExpectQuery(wapFcountFlagSQL).WithArgs(int64(1000), int64(0)).WillReturnRows(fcountFlagMockRows().AddRow(tc.ip, tc.flag)).WillDelayFor(time.Millisecond)
		got, err := replayFcountFlag(t, c, "1000", "0", "2001:db8::a")
		if err != nil || got.String() != tc.want {
			t.Fatal("saved command/nullable/collation result differs", got, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := queryMock.ExpectationsWereMet(); err != nil {
		t.Fatal("wrong query pool used", err)
	}
}

func replayFcountFlag(t *testing.T, c *WAPBLLConnection, site, user, ip string) (legacy.Text, error) {
	t.Helper()
	p := auth.WAPFcountSubMoneyFlagDatasetSteps()
	p.ParseInt64 = auth.ParseWAPFcountSubMoneyFlagInt64ZhCN
	p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	p.Connection = func() (any, error) { return c, nil }
	p.ExecuteDataset = func(_ any, command int32, source legacy.Text) (any, error) {
		return c.QueryFcountSubMoneyFlag(context.Background(), command, source)
	}
	return auth.GetWAPFcountSubMoneyFlag(legacy.TextFromString(site), legacy.TextFromString(user), legacy.TextFromString(ip), p)
}

func TestWAPFcountFlagStorageFailures(t *testing.T) {
	for _, mode := range []string{"duplicate", "unsupported-ip", "oversize-ip", "invalid-flag", "row-error", "close-error", "columns", "type", "nullability"} {
		t.Run(mode, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			rows := fcountFlagMockRows().AddRow("::1", "first")
			stop := errors.New("original SQL boundary failed")
			switch mode {
			case "duplicate":
				rows.AddRow("::1 ", "second")
			case "unsupported-ip":
				rows.AddRow("::1\t", "second")
			case "oversize-ip":
				rows.AddRow(string(make([]byte, 201)), "second")
			case "invalid-flag":
				rows = fcountFlagMockRows().AddRow("::1", string([]byte{0xff}))
			case "row-error":
				rows.RowError(0, stop)
			case "close-error":
				rows.CloseError(stop)
			case "columns":
				rows = sqlmock.NewRows([]string{"SubMoneyFlag", "fip"})
			case "type":
				rows = sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("fip").OfType("VARCHAR", "").Nullable(true), sqlmock.NewColumn("SubMoneyFlag").OfType("VARCHAR", "").Nullable(true))
			case "nullability":
				rows = sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("fip").OfType("VARCHAR", "").Nullable(false), sqlmock.NewColumn("SubMoneyFlag").OfType("TEXT", "").Nullable(true))
			}
			mock.ExpectQuery(wapFcountFlagSQL).WithArgs(int64(1), int64(2)).WillReturnRows(rows)
			_, err = (&WAPBLLConnection{CommandDB: db}).QueryFcountSubMoneyFlag(context.Background(), 1, fcountFlagSource("::1", "1", "2"))
			if mode == "row-error" || mode == "close-error" {
				if !errors.Is(err, stop) {
					t.Fatal("original failure replaced", err)
				}
			} else if !errors.Is(err, auth.ErrWAPFcountSubMoneyFlagPending) {
				t.Fatal("unsupported storage granted", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
