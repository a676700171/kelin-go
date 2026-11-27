package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestLicenseDomainUsesOriginalSingletonWithoutSchemaChanges(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Users{DB: db, Timeout: time.Second}
	mock.ExpectQuery(regexp.QuoteMeta(licenseDomainQuery)).WillReturnRows(sqlmock.NewRows([]string{"domain"}).AddRow("example.test"))
	if domain, err := r.LicenseDomain(context.Background()); err != nil || domain != "example.test" {
		t.Fatal("domain lookup failed", err)
	}
	mock.ExpectExec(regexp.QuoteMeta(licenseDomainUpdate)).WithArgs("new.test").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := r.SetLicenseDomain(context.Background(), "new.test"); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
