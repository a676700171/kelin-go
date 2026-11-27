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

func TestWAPLoginSavedOwners(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := NewWAPBLLRuntime(Users{DB: db, Timeout: time.Second}, nil)
	b, err := r.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	ua, err := r.NewMobileUABLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved owner resolved again"); return nil, nil }
	columns := []string{"password", "lockuser", "userid", "username", "MailServerUserName"}
	mock.ExpectQuery(regexp.QuoteMeta(wapByID)).WithArgs(int64(42), int64(1000)).WillReturnRows(sqlmock.NewRows(columns).AddRow("ABCD", 0, 42, "member", ""))
	a, err := b.FindWAPByID(context.Background(), 1000, 42)
	if err != nil || a == nil || a.UserID != 42 || a.SiteID != 0 {
		t.Fatal(a, err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(wapByNameCandidates)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(columns))
	if a, err := b.FindWAPByName(context.Background(), 1000, legacy.TextFromString("member")); err != nil || a != nil {
		t.Fatal(a, err)
	}
	fail := errors.New("saved UA query failed")
	mock.ExpectQuery(regexp.QuoteMeta(mobileUAByID)).WithArgs(int64(7)).WillReturnError(fail)
	if _, err := ua.FindMobileUA(context.Background(), 7); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPLoginSIDWriteGuardAndSavedConnection(t *testing.T) {
	for _, trigger := range []int{0, 1} {
		t.Run(string(rune('0'+trigger)), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			r := NewWAPBLLRuntime(Users{DB: db, Timeout: time.Second}, nil)
			b, err := r.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("SID write resolved again"); return nil, nil }
			adminTipExpectSession(mock, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE")
			adminTipExpectDDL(mock, "user", adminTipWitnessDDL(t))
			adminTipExpectGrants(mock, "GRANT UPDATE, TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`")
			mock.ExpectQuery(regexp.QuoteMeta(adminTipTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(trigger))
			if trigger == 0 {
				mock.ExpectExec(regexp.QuoteMeta(setSID)).WithArgs("ABCDEF", int64(1000), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
			}
			err = b.SetLoginSID(context.Background(), 1000, 42, legacy.TextFromString("ABCDEF"))
			if (err == nil) != (trigger == 0) {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
