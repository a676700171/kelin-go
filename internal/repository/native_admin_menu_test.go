package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestNativeAdminMenuReadsTypedAssignmentOnly(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	columns := []string{"id", "siteid", "name", "menu", "touserid", "style", "rank", "addtime", "HangBiaoShi"}
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminMenuQuery)).WithArgs(int64(7), "%,72,%").
		WillReturnRows(sqlmock.NewRows(columns).AddRow(2, 7, "assigned", "<script>untrusted</script>", ",72,73,", "stored style", 4, "2026-11-15 12:13:14.123", 5))
	got, err := (Users{DB: db, Timeout: time.Second}).LoadNativeAdminMenu(context.Background(), 7, 72)
	if err != nil || got == nil {
		t.Fatal("typed assignment read failed", err)
	}
	if got.ID != 2 || got.SiteID != 7 || got.Name != "assigned" || got.Content != "<script>untrusted</script>" ||
		got.UserIDs != ",72,73," || got.Style != "stored style" || got.Rank != 4 || got.Marker != 5 ||
		!got.AddedAt.Equal(time.Date(2026, 11, 15, 12, 13, 14, 0, legacy.Shanghai())) {
		t.Fatal("menu fields were rewritten or lost", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminMenuEmptyAndDependencyErrors(t *testing.T) {
	for _, test := range []struct {
		name    string
		failure error
	}{
		{"empty", nil}, {"query_error", errors.New("owned query failure")},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			query := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminMenuQuery)).WithArgs(int64(7), "%,72,%")
			if test.failure == nil {
				query.WillReturnRows(sqlmock.NewRows([]string{"id"}))
			} else {
				query.WillReturnError(test.failure)
			}
			got, err := (Users{DB: db, Timeout: time.Second}).LoadNativeAdminMenu(context.Background(), 7, 72)
			if got != nil || !errors.Is(err, test.failure) {
				t.Fatal("empty/error result became an assignment", got, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, repo := range []Users{{}, {Timeout: time.Second}} {
		if got, err := repo.LoadNativeAdminMenu(context.Background(), 7, 72); err == nil || got != nil {
			t.Fatal("missing dependency accepted")
		}
	}
}

func TestNativeAdminMenuRejectsForeignAndMalformedRows(t *testing.T) {
	for _, test := range []struct {
		name                                       string
		id, siteID, userIDs, rank, addedAt, marker string
		column                                     string
	}{
		{"foreign_site", "2", "8", ",72,", "0", "", "0", ""},
		{"substring_user", "2", "7", ",172,", "0", "", "0", ""},
		{"invalid_id", "0", "7", ",72,", "0", "", "0", ""},
		{"bad_id", "bad", "7", ",72,", "0", "", "0", "id"},
		{"overflow_rank", "2", "7", ",72,", "9223372036854775808", "", "0", "rank"},
		{"bad_date", "2", "7", ",72,", "0", "not a date", "0", "addtime"},
		{"bad_marker", "2", "7", ",72,", "0", "", "bad", "HangBiaoShi"},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery(regexp.QuoteMeta(nativeAdminMenuQuery)).WithArgs(int64(7), "%,72,%").
				WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "name", "menu", "touserid", "style", "rank", "addtime", "HangBiaoShi"}).
					AddRow(test.id, test.siteID, nil, nil, test.userIDs, nil, test.rank, test.addedAt, test.marker))
			got, err := (Users{DB: db, Timeout: time.Second}).LoadNativeAdminMenu(context.Background(), 7, 72)
			if err == nil || got != nil {
				t.Fatal("invalid assignment accepted", got)
			}
			if test.column != "" {
				var columnError *AdminAccountColumnError
				if !errors.As(err, &columnError) || columnError.Column != test.column {
					t.Fatal("invalid field lost its diagnostic", err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
