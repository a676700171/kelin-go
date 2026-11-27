package repository

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var sitePreviewTestColumns = []string{"ID", "siteid", "style", "style_type", "style_name", "create_user", "create_time", "rank", "style_color", "isSystem"}

func TestSitePreviewStyleNativeSQLAndCompleteModel(t *testing.T) {
	for _, site := range []int64{0, 1000, -7, -9223372036854775808, 9223372036854775807} {
		for _, system := range []int64{0, 1, 2} {
			model := &auth.WAP2StyleModel{SiteID: site, IsSystem: system}
			query, args, err := sitePreviewStyleNativeSQL(model)
			if err != nil {
				t.Fatal(err)
			}
			want := "SELECT `ID`,`siteid`,`style`,`style_type`,`style_name`,`create_user`,`create_time`,`rank`,`style_color`,`isSystem` FROM `wap2_style` WHERE 1=1"
			expectedArgs := []any{}
			if site != 0 {
				want += " AND `siteid`=?"
				expectedArgs = append(expectedArgs, site)
			}
			if system == 1 {
				want += " AND `isSystem`=1"
			} else {
				want += " AND `isSystem`<>1"
			}
			want += " ORDER BY `rank` ASC"
			if query != want || !reflect.DeepEqual(args, expectedArgs) {
				t.Fatal("original full style query differs", query, args)
			}
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			expect := mock.ExpectQuery(regexp.QuoteMeta(want))
			if site != 0 {
				expect.WithArgs(site)
			} else {
				expect.WithArgs()
			}
			expect.WillReturnRows(sqlmock.NewRows(sitePreviewTestColumns).AddRow(73, 1000, "body{color:red;}", 1, "\u6837\u5f0f", 1000, "2026-11-01 12:34:56.789", -7, "red,#fff", 0).AddRow(74, 1000, nil, 0, nil, 1001, "2026-11-01 12:34:57.000", -7, nil, 0)).RowsWillBeClosed()
			list, err := (&SitePreviewStyleConnection{DB: db}).GetStyleList(context.Background(), model)
			if err != nil || len(list) != 2 {
				t.Fatal("style full DAL failed", err)
			}
			civil, _ := time.Parse("2006-01-02 15:04:05", "2026-11-01 12:34:56")
			date := legacy.CLRDateTimeValue{Ticks: (civil.Unix() + 62135596800) * 10000000}
			wantModel := &auth.WAP2StyleModel{ID: 73, SiteID: 1000, Style: legacy.TextFromString("body{color:red;}"), StyleType: 1, StyleName: legacy.TextFromString("\u6837\u5f0f"), CreateUser: 1000, CreateTime: date, Rank: -7, StyleColor: legacy.TextFromString("red,#fff"), IsSystem: 0}
			if !reflect.DeepEqual(list[0], wantModel) || list[1].ID != 74 || list[1].Style == nil || len(list[1].Style) != 0 || list[1].StyleName == nil || list[1].StyleColor == nil || list[1].CreateTime.Ticks != date.Ticks+10000000 {
				t.Fatal("complete style model or DBNull/fraction semantics differs", list)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			db.Close()
		}
	}
}

func TestSitePreviewStyleOwnerFrozenAndNoFallback(t *testing.T) {
	dbA, mockA, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer dbA.Close()
	dbB, mockB, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer dbB.Close()
	ownerA := &SitePreviewStyleConnection{DB: dbA, Identity: legacy.TextFromString("provider-a")}
	ownerB := &SitePreviewStyleConnection{DB: dbB, Identity: legacy.TextFromString("provider-b")}
	runtime := NewSitePreviewStyleBLLRuntime(func(name legacy.Text) (*SitePreviewStyleConnection, error) {
		if name.String() == "a" {
			return ownerA, nil
		}
		return ownerB, nil
	})
	a, err := runtime.New(legacy.TextFromString("a"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := runtime.New(legacy.TextFromString("b"))
	if err != nil {
		t.Fatal(err)
	}
	query, _, _ := sitePreviewStyleNativeSQL(&auth.WAP2StyleModel{})
	mockA.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(sqlmock.NewRows(sitePreviewTestColumns)).RowsWillBeClosed()
	list, err := a.GetStyleList(context.Background(), &auth.WAP2StyleModel{})
	if err != nil || list != nil || a != ownerA || b != ownerB {
		t.Fatal("later BLL retargeted saved style owner", err)
	}
	if err := mockA.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := mockB.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := (&SitePreviewStyleConnection{}).GetStyleList(context.Background(), &auth.WAP2StyleModel{}); !errors.Is(err, auth.ErrSitePreviewPending) {
		t.Fatal("missing owned provider became fallback")
	}
	if _, err := (*SitePreviewStyleConnection)(nil).GetStyleList(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null receiver order changed")
	}
	if _, err := (&SitePreviewStyleConnection{}).GetStyleList(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null model was replaced by empty query")
	}
}

func TestSitePreviewStyleDBNullNumericFailureAndAllRowsFilled(t *testing.T) {
	for index, column := range sitePreviewTestColumns {
		if column == "style" || column == "style_name" || column == "style_color" {
			continue
		}
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		query, _, _ := sitePreviewStyleNativeSQL(&auth.WAP2StyleModel{})
		values := []any{int64(73), int64(1000), "style", int64(1), "name", int64(1000), "2026-11-01 12:34:56", int64(-7), "color", int64(0)}
		rows := sqlmock.NewRows(sitePreviewTestColumns)
		// sqlmock accepts driver.Values; retain an earlier valid row before failure.
		rows.AddRow(73, 1000, "style", 1, "name", 1000, "2026-11-01 12:34:56", -7, "color", 0)
		values[index] = nil
		rows.AddRow(values[0], values[1], values[2], values[3], values[4], values[5], values[6], values[7], values[8], values[9])
		mock.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(rows).RowsWillBeClosed()
		list, err := (&SitePreviewStyleConnection{DB: db}).GetStyleList(context.Background(), &auth.WAP2StyleModel{})
		var field *auth.SitePreviewStyleColumnError
		if list != nil || !errors.As(err, &field) || field.Column != column || !errors.Is(err, legacy.ErrCLRFormat) {
			t.Fatal("unconditional original numeric/date DBNull parsing differs", column, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	query, _, _ := sitePreviewStyleNativeSQL(&auth.WAP2StyleModel{})
	scanErr := errors.New("fill-failed-before-hydration")
	mock.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(sqlmock.NewRows(sitePreviewTestColumns).AddRow(nil, 1000, "style", 1, "name", 1000, "2026-11-01 12:34:56", -7, "color", 0).AddRow(74, 1000, "style", 1, "name", 1000, "2026-11-01 12:34:56", -7, "color", 0).RowError(1, scanErr)).RowsWillBeClosed()
	list, err := (&SitePreviewStyleConnection{DB: db}).GetStyleList(context.Background(), &auth.WAP2StyleModel{})
	if list != nil || !errors.Is(err, scanErr) {
		t.Fatal("model hydration ran before complete dataset Fill", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSitePreviewStyleNativeDateCell(t *testing.T) {
	date := time.Date(2026, 11, 1, 12, 34, 56, 789000000, time.FixedZone("offset", 8*3600))
	for _, value := range []any{date, "2026-11-01 12:34:56.789", []byte("2026-11-01 12:34:56.789")} {
		cell, err := sitePreviewStyleNativeCell("create_time", value)
		if err != nil || cell.Text.String() != "2026/11/1 12:34:56" {
			t.Fatal("native typed datetime wall time/fraction loss differs", err)
		}
	}
	for _, value := range []any{"0000-00-00 00:00:00", "bad", int64(0)} {
		if _, err := sitePreviewStyleNativeCell("create_time", value); err == nil {
			t.Fatal("unverified native datetime accepted")
		}
	}
}
