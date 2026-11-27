package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeMemberAccountRepo(t *testing.T) (NativeMemberLoginAccountsRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeMemberLoginAccountsRepository{ReadDB: db, CommandDB: db, Timeout: 10 * time.Second}, mock
}

func TestNativeMemberLoginAccountsPreserveFiveFieldsAndNameComparison(t *testing.T) {
	if _, err := wapUsernameResource(); err != nil {
		t.Fatal(err)
	}
	r, mock := nativeMemberAccountRepo(t)
	columns := []string{"password", "lockuser", "userid", "username", "MailServerUserName"}
	mock.ExpectQuery(wapByID).WithArgs(int64(1001), int64(1000)).WillReturnRows(sqlmock.NewRows(columns).AddRow("original hash", 0, 1001, "member", "7"))
	got, err := r.FindMemberLoginByID(context.Background(), 1000, 1001)
	if err != nil || got == nil || got.UserID != 1001 || got.SiteID != 0 || got.Password != "original hash" || got.MailServerUserName != "7" {
		t.Fatal("five-field account projection changed", err)
	}
	mock.ExpectQuery(wapByNameCandidates).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(columns).
		AddRow("ignored", nil, 1002, "different", nil).AddRow("kept", 0, 1001, "1000Member", ""))
	got, err = r.FindMemberLoginByName(context.Background(), 1000, legacy.TextFromString("member"))
	if err != nil || got == nil || got.UserID != 1001 || got.SiteID != 0 || got.Password != "kept" {
		t.Fatal("site-prefixed original CI_AS name comparison changed", err)
	}
}

func TestNativeMemberLoginSIDConfirmsCompletePersistedIdentity(t *testing.T) {
	for _, scenario := range []string{"saved", "already_saved", "missing", "wrong_digest", "wrong_site", "duplicate", "read_error", "write_error", "bad_rows_affected"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeMemberAccountRepo(t)
			digest := legacy.MD5("owned SID fixture")
			// QueryMatcherEqual keeps the full metadata/command SQL explicit.
			mock.ExpectQuery("SELECT @@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").
				WillReturnRows(sqlmock.NewRows([]string{"auto", "client", "connection", "results", "catalog", "roles"}).AddRow(1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
			mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", adminTipWitnessDDL(t)))
			mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT UPDATE, TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
			mock.ExpectQuery(adminTipTriggerSQL).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
			write := mock.ExpectExec(setSID).WithArgs(digest, int64(1000), int64(1001))
			failure := errors.New("owned persistence error")
			if scenario == "write_error" {
				write.WillReturnError(failure)
			} else {
				affected := int64(1)
				if scenario == "already_saved" || scenario == "missing" {
					affected = 0
				} else if scenario == "bad_rows_affected" {
					affected = 2
				}
				write.WillReturnResult(sqlmock.NewResult(0, affected))
				if scenario != "bad_rows_affected" {
					read := mock.ExpectQuery(nativeMemberLoginSIDReadSQL).WithArgs(int64(1000), int64(1001))
					if scenario == "read_error" {
						read.WillReturnError(failure)
					} else {
						rows := sqlmock.NewRows([]string{"userid", "siteid", "SidTimeOut"})
						if scenario != "missing" {
							stored, site := digest, int64(1000)
							if scenario == "wrong_digest" {
								stored = legacy.MD5("different owned SID fixture")
							}
							if scenario == "wrong_site" {
								site = 1002
							}
							rows.AddRow(1001, site, stored)
							if scenario == "duplicate" {
								rows.AddRow(1001, site, stored)
							}
						}
						read.WillReturnRows(rows)
					}
				}
			}
			confirmed, err := r.StoreMemberLoginSID(context.Background(), 1000, 1001, legacy.TextFromString(digest))
			want := scenario == "saved" || scenario == "already_saved"
			if confirmed != want || want && err != nil || !want && scenario != "missing" && err == nil {
				t.Fatal("unconfirmed persistence became authentication", confirmed, err)
			}
		})
	}
}

func TestNativeMemberLoginAccountMissingDependenciesCannotQueryOrWrite(t *testing.T) {
	r, mock := nativeMemberAccountRepo(t)
	for _, digest := range []legacy.Text{nil, legacy.TextFromString("short"), legacy.TextFromString(strings.Repeat("A", 32)), legacy.TextFromString(strings.Repeat("a", 16)), append(legacy.TextFromString(strings.Repeat("A", 15)), 0xd800)} {
		if confirmed, err := r.StoreMemberLoginSID(context.Background(), 1000, 1001, digest); confirmed || !errors.Is(err, ErrNativeMemberLoginAccountDependencies) {
			t.Fatal("invalid generated digest was written", err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := (NativeMemberLoginAccountsRepository{}).FindMemberLoginByID(context.Background(), 1000, 1); !errors.Is(err, ErrNativeMemberLoginAccountDependencies) {
		t.Fatal(err)
	}
	if _, err := (NativeMemberLoginAccountsRepository{}).FindMemberLoginByName(context.Background(), 1000, nil); !errors.Is(err, ErrNativeMemberLoginAccountDependencies) {
		t.Fatal(err)
	}
}

func TestNativeMemberLoginSIDTriggerGuardRejectsBeforeWrite(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	adminTipExpectSession(mock, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE")
	adminTipExpectDDL(mock, "user", adminTipWitnessDDL(t))
	adminTipExpectGrants(mock, "GRANT UPDATE, TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`")
	mock.ExpectQuery(regexp.QuoteMeta(adminTipTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(1))
	confirmed, err := (NativeMemberLoginAccountsRepository{CommandDB: db, Timeout: time.Second}).StoreMemberLoginSID(context.Background(), 1000, 1001, legacy.TextFromString(legacy.MD5("owned SID fixture")))
	if confirmed || err == nil {
		t.Fatal("trigger guard was bypassed")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
