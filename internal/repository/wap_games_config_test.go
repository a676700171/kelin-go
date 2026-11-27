package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPGamesConfigPlan20261111(t *testing.T) {
	x := legacy.TextFromString
	for _, mode := range []string{"normal", "stale", "overflow", "foreign"} {
		t.Run(mode, func(t *testing.T) {
			total := int64(100)
			page := int64(1)
			where := x(" siteid=1000")
			if mode == "stale" {
				total, page = 101, 2
			}
			if mode == "overflow" {
				total = 1 << 31
			}
			if mode == "foreign" {
				where = x(" siteid=1000 OR 1=1")
			}
			q, args, err := gamesConfigPlan(100, page, where, x("*"), x("id"), total, 1)
			if mode == "overflow" || mode == "foreign" {
				if err == nil {
					t.Fatal(q, args)
				}
				return
			}
			last := int32(100)
			first := int32(100)
			if mode == "stale" {
				first, last = 200, 1
			}
			if err != nil || !reflect.DeepEqual(args, []any{int64(1000), first, last}) || strings.Count(q, "`id` DESC,`HangBiaoShi` ASC") != 2 || strings.Count(q, "`id` ASC,`HangBiaoShi` DESC") != 1 || strings.Contains(q, "OFFSET") || strings.Count(q, "LIMIT ?") != 2 {
				t.Fatal(q, args, err)
			}
		})
	}
}

func TestWAPGamesConfigSavedProvider20261111(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return &WAPBLLConnection{CommandDB: db}, nil }}
	x := legacy.TextFromString
	b, err := r.NewGamesConfigBLL(x("instance"))
	if err != nil || resolves != 1 || r.gamesConfigLast.Load().String() != "instance" {
		t.Fatal(b, err, resolves)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("provider reparsed"); return nil, nil }
	q, args, err := gamesConfigPlan(100, 1, x(" siteid=1000"), x("*"), x("id"), 100, 1)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(q).WithArgs(args[0], args[1], args[2]).WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "gameEn", "gameCn", "config", "todayTimes", "todayMoney", "updateTime", "addtime", "HangBiaoShi", "unused"}).AddRow("17", "1000", "stone", "name", nil, "7", "-9", "2026-11-11 13:14:15.123", "2026-11-10 12:13:14.456", nil, "not-a-date")).RowsWillBeClosed()
	list, err := b.GetList(context.Background(), 100, 1, x(" siteid=1000"), x("*"), x("id"), 100, 1)
	if err != nil || len(list) != 1 || list[0].ID != 17 || list[0].TodayTimes != 7 || list[0].TodayMoney != -9 || list[0].Config.String() != "" || list[0].HangBiaoShi != 0 || list[0].UpdateTime.Year() != 2026 || resolves != 1 {
		t.Fatal(list, err, resolves)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := gamesConfigCell("gameen", sql.NullString{Valid: true, String: string([]byte{0xff})}); !errors.Is(err, auth.ErrWAPGamesIndexPending) {
		t.Fatal(err)
	}
}
