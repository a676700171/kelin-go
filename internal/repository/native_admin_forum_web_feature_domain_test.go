package repository

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeAdminForumWebFeatureDomainFixture(t *testing.T) (NativeAdminForumWebFeatureDomainRepository, sqlmock.Sqlmock, string) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	data, err := os.ReadFile("testdata/native_admin_domain_runtime_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if !nativeAdminDomainDDLProven(ddl) {
		t.Fatal("complete current domain witness is not qualified")
	}
	return NativeAdminForumWebFeatureDomainRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}}, mock, ddl
}

func expectNativeAdminForumWebFeatureDomainGuard(mock sqlmock.Sqlmock, ddl string) {
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery(nativeAdminGlobalForumExact("SHOW CREATE TABLE `domainname`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("domainname", ddl))
}

func TestNativeAdminForumWebFeatureDomainActualID1FullGuardRawValue(t *testing.T) {
	r, mock, ddl := nativeAdminForumWebFeatureDomainFixture(t)
	expectNativeAdminDirectBinding(mock)
	expectNativeAdminForumWebFeatureDomainGuard(mock, ddl)
	mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminForumWebFeatureDomainSQL)).WillReturnRows(sqlmock.NewRows([]string{"domain"}).AddRow("  Actual.Test  ")).RowsWillBeClosed()
	expectNativeAdminForumWebFeatureDomainGuard(mock, ddl)
	got, err := r.NativeAdminForumWebFeatureDomain(context.Background())
	if err != nil || got.String() != "  Actual.Test  " {
		t.Fatal(got, err)
	}
}

func TestNativeAdminForumWebFeatureDomainNoRowAndNullRemainGenuineEmpty(t *testing.T) {
	for _, nullRow := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "null"}[nullRow], func(t *testing.T) {
			r, mock, ddl := nativeAdminForumWebFeatureDomainFixture(t)
			expectNativeAdminDirectBinding(mock)
			expectNativeAdminForumWebFeatureDomainGuard(mock, ddl)
			rows := sqlmock.NewRows([]string{"domain"})
			if nullRow {
				rows.AddRow(nil)
			}
			mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminForumWebFeatureDomainSQL)).WillReturnRows(rows).RowsWillBeClosed()
			expectNativeAdminForumWebFeatureDomainGuard(mock, ddl)
			got, err := r.NativeAdminForumWebFeatureDomain(context.Background())
			if err != nil || got.String() != "" {
				t.Fatal(got, err)
			}
		})
	}
}

func TestNativeAdminForumWebFeatureDomainReadFailureDoesNotFakeFallback(t *testing.T) {
	r, mock, ddl := nativeAdminForumWebFeatureDomainFixture(t)
	expectNativeAdminDirectBinding(mock)
	expectNativeAdminForumWebFeatureDomainGuard(mock, ddl)
	failure := errors.New("read failed")
	mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminForumWebFeatureDomainSQL)).WillReturnError(failure)
	got, err := r.NativeAdminForumWebFeatureDomain(context.Background())
	if !errors.Is(err, failure) || got != nil {
		t.Fatal(got, err)
	}
}
