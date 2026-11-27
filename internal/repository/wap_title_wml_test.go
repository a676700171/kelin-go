package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPTitleWMLLiteralProjectionAndDBNull(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	for _, literal := range []string{"305", " +00305\t", "-1", "9223372036854775807", "\v305\f"} {
		statement := "select book_content,book_content2 from `wap_wml` where id=" + literal
		mock.ExpectQuery(statement).WillReturnRows(sqlmock.NewRows([]string{"book_content", "book_content2"}).
			AddRow(nil, "BODY=\r\n[sid]<&  ").AddRow("ignored first-column body", nil))
		got, err := c.QueryTitleWML(context.Background(), legacy.TextFromString(titleWMLSQLPrefix+literal))
		if err != nil || got == nil || len(got.Tables) != 1 || len(got.Tables[0]) != 2 {
			t.Fatal("full original projection/Fill differs", got, err)
		}
		row := got.Tables[0][0]
		if len(row) != 2 || row["book_content"] == nil || len(row["book_content"]) != 0 || row["book_content2"].String() != "BODY=\r\n[sid]<&  " || got.Tables[0][1]["book_content2"] == nil {
			t.Fatal("DBNull, whitespace or original content changed", got)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPTitleWMLStreamAndNativeFailures(t *testing.T) {
	for _, at := range []string{"stream", "close", "utf8", "missing-table", "missing-column", "native", "empty"} {
		t.Run(at, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			c := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
			stop := errors.New("Fill failed")
			want := error(stop)
			query := mock.ExpectQuery("select book_content,book_content2 from `wap_wml` where id=305")
			rows := sqlmock.NewRows([]string{"book_content", "book_content2"})
			switch at {
			case "stream":
				query.WillReturnRows(rows.AddRow("", "first is not success yet").AddRow("", "second").RowError(1, stop))
			case "close":
				query.WillReturnRows(rows.CloseError(stop))
			case "utf8":
				query.WillReturnRows(rows.AddRow("", string([]byte{0xff})))
				want = auth.ErrWAPTitlePending
			case "missing-table":
				query.WillReturnError(&mysql.MySQLError{Number: 1146})
				want = auth.ErrWAPTitlePending
			case "missing-column":
				query.WillReturnError(&mysql.MySQLError{Number: 1054})
				want = auth.ErrWAPTitlePending
			case "native":
				query.WillReturnError(stop)
			case "empty":
				query.WillReturnRows(rows)
				want = nil
			}
			got, err := c.QueryTitleWML(context.Background(), legacy.TextFromString(titleWMLSQLPrefix+"305"))
			if !errors.Is(err, want) || (want != nil && got != nil) || (want == nil && (got == nil || len(got.Tables) != 1 || len(got.Tables[0]) != 0)) {
				t.Fatal("incomplete Fill or migration fault became successful content", got, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPTitleWMLSQLGrammarAndOpenOrder(t *testing.T) {
	text := legacy.TextFromString
	for _, input := range []legacy.Text{nil, text("SELECT 1"), text(titleWMLSQLPrefix), text(titleWMLSQLPrefix + "305 OR 1=1"), text(titleWMLSQLPrefix + "1; DELETE FROM user"), text(titleWMLSQLPrefix + "1.0"), text(titleWMLSQLPrefix + "9223372036854775808")} {
		if _, err := prepareTitleWMLSQL(input); !errors.Is(err, auth.ErrWAPTitlePending) {
			t.Fatal("unverified SQL bypassed the fixed a3 grammar", input, err)
		}
	}
	got, err := prepareTitleWMLSQL(text(titleWMLSQLPrefix + "305\x00"))
	if err != nil || got != "select book_content,book_content2 from `wap_wml` where id=305 " {
		t.Fatal("source SQL NUL whitespace was normalized as integer or truncated", got, err)
	}
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	c := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	_, openErr := db.Conn(context.Background())
	_, err = c.QueryTitleWML(context.Background(), text("malformed"))
	if openErr == nil || err == nil || openErr.Error() != err.Error() {
		t.Fatal("SQL translation preceded the original connection open", openErr, err)
	}
}
