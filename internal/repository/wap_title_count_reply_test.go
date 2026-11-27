package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestTitleCountReplyPlanPreservesSourceColumnsAndLiteralZero(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name, class, site string
		args              []any
	}{
		{"all", "0", "1000", []any{int64(1000)}},
		{"class", "876", "1000", []any{int64(1000), int64(876)}},
		{"double-zero", "00", "1000", []any{int64(1000), int64(0)}},
		{"plus-zero", "+0", "1000", []any{int64(1000), int64(0)}},
		{"minus-zero", "-0", "1000", []any{int64(1000), int64(0)}},
		{"leading-zeroes", "00874", "001000", []any{int64(1000), int64(874)}},
		{"signed", "-1", "+1000", []any{int64(1000), int64(-1)}},
		{"negative-site", "0", "-7", []any{int64(-7)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query, args, err := titleCountPlan(text("bbsre"), text(tc.class), text(tc.site))
			want := "SELECT COUNT(id) FROM `wap_bbsre` WHERE devid=? AND ischeck=0"
			if tc.class != "0" {
				want += " AND classid=?"
			}
			if err != nil || query != want || !reflect.DeepEqual(args, tc.args) {
				t.Fatal("reply count changed source columns, filter or literal-zero branch", query, args, err)
			}
		})
	}
}

func TestTitleCountReplyPlanRejectsUnverifiedSelectors(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name                string
		module, class, site legacy.Text
	}{
		{"module-case", text("BBSRE"), text("0"), text("1000")},
		{"module-expression", text("bbsre;DROP"), text("0"), text("1000")},
		{"nil-class", text("bbsre"), nil, text("1000")},
		{"nil-site", text("bbsre"), text("0"), nil},
		{"class-expression", text("bbsre"), text("0 OR 1=1"), text("1000")},
		{"site-expression", text("bbsre"), text("0"), text("1000 UNION SELECT 1")},
		{"class-decimal", text("bbsre"), text("1.5"), text("1000")},
		{"site-empty", text("bbsre"), text("0"), text("")},
		{"class-overflow", text("bbsre"), text("9223372036854775808"), text("1000")},
		{"site-overflow", text("bbsre"), text("0"), text("-9223372036854775809")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query, args, err := titleCountPlan(tc.module, tc.class, tc.site)
			if err == nil || query != "" || args != nil {
				t.Fatal("unverified selector produced an executable count query", query, args, err)
			}
		})
	}
}

func TestTitleCountReplyReadReturnsExactCountsAndErrors(t *testing.T) {
	text := legacy.TextFromString
	stop := errors.New("controlled reply count failure")
	for _, tc := range []struct {
		name, class, want string
		count             int64
		queryError        error
		noRows            bool
		wantError         error
	}{
		{name: "all-empty", class: "0", count: 0, want: "0"},
		{name: "selected-class", class: "876", count: 37, want: "37"},
		{name: "int32-max", class: "0", count: 2147483647, want: "2147483647"},
		{name: "int32-overflow", class: "0", count: 2147483648, wantError: legacy.ErrCLROverflow},
		{name: "query-failure", class: "876", queryError: stop, wantError: stop},
		{name: "missing-row", class: "0", noRows: true, wantError: sql.ErrNoRows},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			query := "SELECT COUNT(id) FROM `wap_bbsre` WHERE devid=? AND ischeck=0"
			args := []any{int64(1000)}
			if tc.class != "0" {
				query += " AND classid=?"
				args = append(args, int64(876))
			}
			expectation := mock.ExpectQuery(query)
			if tc.class == "0" {
				expectation.WithArgs(args[0])
			} else {
				expectation.WithArgs(args[0], args[1])
			}
			if tc.queryError != nil {
				expectation.WillReturnError(tc.queryError)
			} else {
				rows := sqlmock.NewRows([]string{"id"})
				if !tc.noRows {
					rows.AddRow(tc.count)
				}
				expectation.WillReturnRows(rows)
			}
			connection := WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
			got, readError := connection.QueryTitleCount(context.Background(), text("bbsre"), text(tc.class), text("1000"))
			if !errors.Is(readError, tc.wantError) || tc.wantError == nil && got.String() != tc.want || tc.wantError != nil && got != nil {
				t.Fatal("reply count returned invented data or changed the read error", got, readError)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTitleCountReplyKeepsOriginalBBSPredicate(t *testing.T) {
	text := legacy.TextFromString
	for _, class := range []string{"0", "874"} {
		t.Run(class, func(t *testing.T) {
			query, args, err := titleCountPlan(text("bbs"), text(class), text("1000"))
			want := "SELECT COUNT(id) FROM `wap_bbs` WHERE userid=?"
			wantArgs := []any{int64(1000)}
			if class != "0" {
				want += " AND book_classid=?"
				wantArgs = append(wantArgs, int64(874))
			}
			if err != nil || query != want || !reflect.DeepEqual(args, wantArgs) {
				t.Fatal("reply extension changed the retained BBS count", query, args, err)
			}
		})
	}
}

func TestTitleCountReplyRequiresConnectionAndRejectsBeforeQuery(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name       string
		connection *WAPBLLConnection
	}{
		{"nil-connection", nil},
		{"missing-db", &WAPBLLConnection{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.connection.QueryTitleCount(context.Background(), text("bbsre"), text("0"), text("1000"))
			if got != nil || !errors.Is(err, auth.ErrWAPTitlePending) {
				t.Fatal("missing count dependency was converted into a zero", got, err)
			}
		})
	}
	t.Run("invalid-before-query", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		connection := WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
		got, err := connection.QueryTitleCount(context.Background(), text("bbsre"), text("0 OR 1=1"), text("1000"))
		if got != nil || !errors.Is(err, auth.ErrWAPTitlePending) {
			t.Fatal("invalid reply selector reached count storage", got, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
