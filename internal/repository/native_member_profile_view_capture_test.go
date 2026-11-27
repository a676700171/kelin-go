package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeMemberProfileViewCaptureActualReadLease(t *testing.T) {
	for _, ddl := range []string{nativeMemberProfileViewUADDL,
		strings.Replace(nativeMemberProfileViewUADDL, "AUTO_INCREMENT=2168", "AUTO_INCREMENT=9876", 1)} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		pool := NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
		expectNativeAdminDirectBinding(mock)
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_mobile_ua`")).WillReturnRows(
			sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap2_mobile_ua", ddl))
		got, err := CaptureNativeMemberProfileViewSchema(context.Background(), pool)
		if err != nil || got.UADDL != ddl {
			t.Fatalf("actual schema capture: %v", err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeMemberProfileViewCaptureRejectsIncompleteSchema(t *testing.T) {
	for _, scenario := range []string{"query", "missing", "duplicate", "columns", "name", "shape", "row_error"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			pool := NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
			expectNativeAdminDirectBinding(mock)
			query := mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_mobile_ua`"))
			columns := []string{"Table", "Create Table"}
			if scenario == "columns" {
				columns = []string{"wrong", "Create Table"}
			}
			rows := sqlmock.NewRows(columns)
			name, ddl := "wap2_mobile_ua", nativeMemberProfileViewUADDL
			if scenario == "name" {
				name = "unrelated"
			}
			if scenario == "shape" {
				ddl = strings.Replace(ddl, "varchar(50)", "varchar(51)", 1)
			}
			if scenario != "missing" {
				rows.AddRow(name, ddl)
			}
			if scenario == "duplicate" {
				rows.AddRow(name, ddl)
			}
			if scenario == "row_error" {
				rows.RowError(0, errors.New("metadata row failed"))
			}
			if scenario == "query" {
				query.WillReturnError(errors.New("metadata read failed"))
			} else {
				query.WillReturnRows(rows)
			}
			got, err := CaptureNativeMemberProfileViewSchema(context.Background(), pool)
			if err == nil || got.UADDL != "" {
				t.Fatalf("invalid metadata retained a usable witness: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
