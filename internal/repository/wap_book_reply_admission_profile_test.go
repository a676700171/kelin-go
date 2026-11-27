package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func expectReplyAdmissionPrivilege(mock sqlmock.Sqlmock, catalog string, grants ...string) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow(catalog))
	rows := sqlmock.NewRows([]string{"grant"})
	for _, grant := range grants {
		rows.AddRow(grant)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(rows)
}

func TestWAPBookReplyAdmissionSavedMainProfilesNoDML(t *testing.T) {
	for _, notify := range []bool{false, true} {
		t.Run(map[bool]string{false: "no-message", true: "message"}[notify], func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			decoy, decoyMock := userVisitReadTestConnection(t)
			c.Users.DB = decoy.CommandDB
			c.CommandDB.SetMaxOpenConns(1)
			b := &WAPUserBLL{dal: &wapUserDAL{connection: c}, runtime: &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
				t.Fatal("admission re-resolved captured MainBLL")
				return nil, nil
			}}}
			mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(sqlmock.NewResult(0, 0))
			expectBookReplyPostGuard(t, mock)
			expectReplyAdmissionPrivilege(mock, "kelin", "GRANT UPDATE ON `kelin`.`wap_bbs` TO `fixture`@`localhost`")
			if notify {
				expectBookReplyMessageGuard(t, mock)
				expectReplyAdmissionPrivilege(mock, "kelin", "GRANT INSERT ON `kelin`.`wap_message` TO `fixture`@`localhost`")
				mock.ExpectQuery("SELECT AUTO_INCREMENT FROM information_schema.TABLES").WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(1))
			}
			expectUserVisitWriteGuard(t, mock)
			expectReplyAdmissionPrivilege(mock, "kelin", "GRANT UPDATE ON `kelin`.`user` TO `fixture`@`localhost`")
			if err := b.CheckBookReplyWriteProfile(context.Background(), notify); err != nil {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			if err := decoyMock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPBookReplyAdmissionEarlyRefusal(t *testing.T) {
	for _, b := range []*WAPUserBLL{nil, {}} {
		if err := b.CheckBookReplyWriteProfile(context.Background(), true); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	for _, c := range []*WAPBLLConnection{nil, {}, {userVisitWriteFoundRows: true}} {
		if err := (&WAPUserBLL{dal: &wapUserDAL{connection: c}}).CheckBookReplyWriteProfile(context.Background(), false); !errors.Is(err, ErrWAPBookReplyWritePending) {
			t.Fatal(err)
		}
	}
	c, mock := userVisitWriteTestConnection(t)
	c.userVisitWriteFoundRows = false
	if err := (&WAPUserBLL{dal: &wapUserDAL{connection: c}}).CheckBookReplyWriteProfile(context.Background(), true); !errors.Is(err, ErrWAPBookReplyWritePending) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBookReplyAdmissionExactExistingPrivilege(t *testing.T) {
	for _, tc := range []struct {
		grant   string
		allowed bool
	}{
		{"GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`", true},
		{"GRANT SELECT, UPDATE ON `kelin`.* TO `fixture`@`localhost`", true},
		{"GRANT UPDATE ON `kelin`.`wap_bbs` TO `fixture`@`localhost`", true},
		{"GRANT SELECT, TRIGGER ON `kelin`.`wap_bbs` TO `fixture`@`localhost`", false},
		{"GRANT UPDATE ON `other`.`wap_bbs` TO `fixture`@`localhost`", false},
		{"GRANT UPDATE ON `kelin`.`user` TO `fixture`@`localhost`", false},
		{"GRANT UPDATE (`book_re`) ON `kelin`.`wap_bbs` TO `fixture`@`localhost`", false},
		{"REVOKE UPDATE ON `kelin`.`wap_bbs` FROM `fixture`@`localhost`", false},
	} {
		t.Run(tc.grant, func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			expectReplyAdmissionPrivilege(mock, "kelin", tc.grant)
			conn, err := c.CommandDB.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			err = checkBookReplyExistingPrivilege(context.Background(), conn, "wap_bbs", "UPDATE")
			if tc.allowed && err != nil || !tc.allowed && !errors.Is(err, ErrWAPBookReplyWritePending) {
				t.Fatal(tc, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPBookReplyAdmissionCapturedReplyContainersUntouched(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		model := replyTypedModel()
		model.DevID, model.Nickname, model.Content = nil, legacy.Text{}, nil
		captured := replyTypedParameters(t, model)
		before := make([]auth.WAPBBSReplyParameter, len(captured))
		for i, parameter := range captured {
			before[i] = *parameter
		}
		if !allowed {
			captured[7].Value = int64(math.MaxInt32) + 1
			before[7] = *captured[7]
		}
		c, mock := userVisitWriteTestConnection(t)
		if allowed {
			replyTypedMockGuard(mock)
			expectReplyAdmissionPrivilege(mock, "fixture", "GRANT INSERT ON `fixture`.`wap_bbsre` TO `fixture`@`localhost`")
		}
		err := c.CheckBBSReplyAddProfile(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), captured)
		if allowed && err != nil || !allowed && !errors.Is(err, auth.ErrWAPBBSReplyAddPending) {
			t.Fatal(err)
		}
		for i, parameter := range captured {
			if !reflect.DeepEqual(*parameter, before[i]) {
				t.Fatal("admission prepared/mutated actual captured parameter", i)
			}
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
