package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeRankReadFixture(t *testing.T) (NativeBookRankRepository, sqlmock.Sqlmock, *sql.DB) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NativeBookRankRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{ServerUUID: "rank-server", Schema: "rank-db", Actor: "rank-actor"}}}, mock, db
}

func expectNativeRankBinding(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(nativeMemberOnlineBindingSQL).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow("rank-server", "rank-db", "rank-actor", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}

func TestNativeBookRankDirectCountKeepsOriginalIntegerBoundary(t *testing.T) {
	for _, value := range []string{"17", "2147483648", "bad"} {
		t.Run(value, func(t *testing.T) {
			r, mock, _ := nativeRankReadFixture(t)
			expectNativeRankBinding(mock)
			mock.ExpectQuery("SELECT COUNT(`userid`) FROM `user` WHERE `siteid`=?").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(value))
			n, err := r.Count(context.Background(), 1000)
			if value == "17" && (err != nil || n != 17) || value != "17" && (err == nil || n != 0) {
				t.Fatal(n, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeBookRankDirectWindowRetainsSixOriginalSortsAndStaleTotal(t *testing.T) {
	for i, field := range []string{"bbsCount", "bbsreCount", "money", "expr", "zoneCount", "TJCount"} {
		t.Run(field, func(t *testing.T) {
			r, mock, _ := nativeRankReadFixture(t)
			expectNativeRankBinding(mock)
			x := legacy.TextFromString
			q, args, err := bookRankPlan(10, 2, x(" siteid=1000"), x("*"), x(field), 11, 1)
			if err != nil || strings.Contains(q, "OFFSET") || strings.Contains(q, "`userid`") {
				t.Fatal(q, err)
			}
			mock.ExpectQuery(q).WithArgs(args[0], args[1], args[2]).WillReturnRows(sqlmock.NewRows([]string{"userid"}))
			result, err := r.List(context.Background(), 1000, 10, 2, 11, string(rune('0'+i)))
			if err != nil || result != nil {
				t.Fatal(result, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeBookRankDirectMapperKeepsOriginalProjection(t *testing.T) {
	r, mock, _ := nativeRankReadFixture(t)
	expectNativeRankBinding(mock)
	x := legacy.TextFromString
	q, args, _ := bookRankPlan(10, 1, x(" siteid=1000"), x("*"), x("money"), 1, 1)
	rows := sqlmock.NewRows([]string{"userid", "username", "nickname", "managerlvl", "sex", "money", "expr", "city", "mobile", "isonline", "headimg", "remark", "idname", "bbsCount", "bbsReCount", "zoneCount", "TJCount", "RegTime", "password"}).AddRow("1001", "user", "[rank]", "0", "", "-5", "17", "[city]", "", "0", "", "[remark]", "", "2", "3", "4", "5", "2026-01-01 00:00:00", "ignored")
	mock.ExpectQuery(q).WithArgs(args[0], args[1], args[2]).WillReturnRows(rows)
	result, err := r.List(context.Background(), 1000, 10, 1, 1, "2")
	if err != nil || len(result) != 1 || result[0].UserID != 1001 || result[0].Money != -5 || result[0].Nickname.String() != "\uff3brank\uff3d" || result[0].Remark.String() != "\uff3bremark\uff3d" || result[0].LastLoginTime.Year() != 1 {
		t.Fatal(result, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeBookRankDirectSpellingAndBindingFailuresNeverQuery(t *testing.T) {
	r := NativeBookRankRepository{}
	result, err := r.List(context.Background(), 1000, 10, 1, 20, "00")
	if err != nil || result != nil {
		t.Fatal(result, err)
	}
	if _, err := r.Count(context.Background(), 0); !errors.Is(err, auth.ErrWAPBookListRankPending) {
		t.Fatal(err)
	}
	if _, err := r.List(context.Background(), 1000, 10, 1, 20, "0"); !errors.Is(err, ErrNativeAdminDirectPool) {
		t.Fatal(err)
	}
}
