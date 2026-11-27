package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func adminMemberDraftRow(id, site int64, username string) *sqlmock.Rows {
	values := make([]driver.Value, len(adminUserProfileColumns))
	for i := range values {
		values[i] = ""
	}
	values[0] = id
	values[1] = site
	values[2] = username
	values[3] = "nickname"
	values[4] = "02"
	return sqlmock.NewRows(adminUserProfileColumns).AddRow(values...)
}

func TestAdminMemberRegistrationReusesWriterHashAndReadback(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	money := ""
	in := RegistrationInput{SiteID: 7, Username: "member", Nickname: "nickname", Password: "secret", Mobile: "13", Sex: "0", Email: "member@example.test", IP: "127.0.0.1", Remark: "remark", InitialMoneyLiteral: &money, MaxPerPage: 30}
	mock.ExpectQuery(regexp.QuoteMeta(registrationUsernameCandidates)).WithArgs().WillReturnRows(sqlmock.NewRows([]string{"username"}))
	mock.ExpectQuery(regexp.QuoteMeta(registrationNicknameCandidates)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"nickname"}))
	mock.ExpectExec("INSERT INTO `user`").WithArgs(int64(7), "member", "nickname", legacy.MD5("secret"), "02", "0", "13", "member@example.test", int64(0), "127.0.0.1", int64(30), "remark").WillReturnResult(sqlmock.NewResult(72, 1))
	mock.ExpectQuery("SELECT .* FROM `user` WHERE userid").WithArgs(int64(72)).WillReturnRows(adminMemberDraftRow(72, 7, "member"))
	// This verifies storage arguments/readback, not a one-second latency bound.
	result, err := (Users{DB: db, Timeout: 10 * time.Second}).RegisterAdminMember(context.Background(), in, &auth.SiteInfo{})
	if err != nil || result.UserID != 72 || result.User == nil || result.User.SiteID != 7 {
		t.Fatal(result, err)
	}
	if in.InitialMoneyLiteral != &money || money != "" {
		t.Fatal("normalization changed caller")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminMemberRegistrationGlobalUsernameAndSiteNicknameStopInsert(t *testing.T) {
	for _, nickname := range []bool{false, true} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		userRows := sqlmock.NewRows([]string{"username"})
		if !nickname {
			userRows.AddRow("MEMBER")
		}
		mock.ExpectQuery(regexp.QuoteMeta(registrationUsernameCandidates)).WithArgs().WillReturnRows(userRows)
		want := ErrAdminMemberUsernameExists
		if nickname {
			mock.ExpectQuery(regexp.QuoteMeta(registrationNicknameCandidates)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"nickname"}).AddRow("nickname"))
			want = ErrAdminMemberNicknameExists
		}
		result, err := (Users{DB: db, Timeout: time.Second}).RegisterAdminMember(context.Background(), RegistrationInput{SiteID: 7, Username: "member", Nickname: "nickname", Sex: "0"}, &auth.SiteInfo{})
		if !errors.Is(err, want) || result.UserID != 0 || result.User != nil {
			t.Fatal(result, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}

func TestAdminMemberRegistrationWelcomeFailureKeepsConfirmedUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta(registrationUsernameCandidates)).WillReturnRows(sqlmock.NewRows([]string{"username"}))
	mock.ExpectQuery(regexp.QuoteMeta(registrationNicknameCandidates)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"nickname"}))
	mock.ExpectExec("INSERT INTO `user`").WillReturnResult(sqlmock.NewResult(72, 1))
	failure := errors.New("welcome failure")
	mock.ExpectExec("INSERT INTO wap_message").WillReturnError(failure)
	mock.ExpectQuery("SELECT .* FROM `user` WHERE userid").WithArgs(int64(72)).WillReturnRows(adminMemberDraftRow(72, 7, "member"))
	result, err := (Users{DB: db, Timeout: time.Second}).RegisterAdminMember(context.Background(), RegistrationInput{SiteID: 7, Username: "member", Nickname: "nickname", Sex: "0"}, &auth.SiteInfo{MailServer: "welcome"})
	if !errors.Is(err, failure) || result.User == nil || result.UserID != 72 {
		t.Fatal(result, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminMemberRegistrationUnsupportedModesDoNotQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, in := range []RegistrationInput{{SiteID: 0, Sex: "0"}, {SiteID: 7, Sex: "2"}, {SiteID: 7, Sex: "0", InviteMode: true}, {SiteID: 7, Sex: "0", RegCode: "fake"}} {
		if result, err := (Users{DB: db, Timeout: time.Second}).RegisterAdminMember(context.Background(), in, &auth.SiteInfo{}); !errors.Is(err, ErrAdminUserManagementPending) || result.UserID != 0 {
			t.Fatal(result, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
