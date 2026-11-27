package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

// Declarations only; these fixtures never connect to a real DB or change grants.
func nativeBankScopeGrant(privilege, scope string) string {
	return "GRANT " + privilege + " ON " + scope + " TO " + "`fixture`@`localhost`"
}

func nativeBankScopeFixture(t *testing.T) (*sql.Conn, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(context.Background())
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(); _ = db.Close() })
	return conn, mock
}

func TestMyBankCandidatePrivilegeScopesMatchOnlyExactLiteralOrEscapedScope(t *testing.T) {
	cases := []struct {
		name, catalog, scope, permission string
		direct, escaped                  bool
	}{
		{"literal-db", "a_b", "`a_b`.*", "INSERT", true, false},
		{"escaped-db", "a_b", "`a\\_b`.*", "INSERT", false, true},
		{"escaped-percent", "a%b", "`a\\%b`.*", "INSERT", false, true},
		{"literal-table", "a_b", "`a_b`.`wap_banklog`", "INSERT", true, false},
		{"global", "a_b", "*.*", "INSERT", true, false},
		{"all-privileges", "a_b", "`a\\_b`.*", "ALL PRIVILEGES", false, true},
		{"simple-db", "kelin", "`kelin`.*", "INSERT", true, true},
		{"raw-backslash-db", "a\\b", "`a\\b`.*", "INSERT", false, false},
		{"escaped-backslash-db", "a\\b", "`a\\\\b`.*", "INSERT", false, true},
		{"literal-backslash-table", "a\\b", "`a\\b`.`wap_banklog`", "INSERT", true, false},
		{"escaped-specials", "a_b%c\\d`e", "`a\\_b\\%c\\\\d``e`.*", "INSERT", false, true},
		{"literal-backtick-table", "a`b", "`a``b`.`wap_banklog`", "INSERT", true, false},
		{"escaped-table-is-other-catalog", "a_b", "`a\\_b`.`wap_banklog`", "INSERT", false, false},
		{"other-table", "a_b", "`a_b`.`wap_message`", "INSERT", false, false},
		{"other-catalog", "a_b", "`other`.*", "INSERT", false, false},
		{"wildcard-not-exact", "a_b", "`a%`.*", "INSERT", false, false},
		{"case-not-exact", "a_b", "`A_B`.*", "INSERT", false, false},
		{"token-not-exact", "a_b", "`a\\_b`.*", "INSERT_OTHER", false, false},
		{"trigger-not-insert", "a_b", "`a\\_b`.*", "SELECT, TRIGGER", false, false},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			grants := []string{nativeBankScopeGrant(item.permission, item.scope)}
			direct, escaped, err := myBankCandidatePrivilegeScopes(item.catalog, "wap_banklog", "INSERT", grants)
			if err != nil || direct != item.direct || escaped != item.escaped {
				t.Fatal("scope admitted outside exact original catalog", direct, escaped, err)
			}
			legacy, err := myBankCandidateHasPrivilege(item.catalog, "wap_banklog", "INSERT", grants)
			if err != nil || legacy != direct {
				t.Fatal("legacy helper guessed a server partial_revokes value", legacy, err)
			}
		})
	}
}

func TestMyBankCandidatePrivilegeScopeRejectsRevokeAndInvalidRequests(t *testing.T) {
	grants := []string{nativeBankScopeGrant("INSERT", "`a_b`.*"), "REVOKE INSERT ON `a_b`.`wap_banklog` FROM `fixture`@`localhost`"}
	if direct, escaped, err := myBankCandidatePrivilegeScopes("a_b", "wap_banklog", "INSERT", grants); !errors.Is(err, auth.ErrWAPMyBankPending) || direct || escaped {
		t.Fatal("partial revoke admitted", direct, escaped, err)
	}
	for _, item := range []struct{ catalog, table, privilege string }{{"", "wap_banklog", "INSERT"}, {"a_b", "other", "INSERT"}, {"a_b", "wap_banklog", "TRIGGER"}, {"a_b", "wap_banklog", "insert"}} {
		if _, _, err := myBankCandidatePrivilegeScopes(item.catalog, item.table, item.privilege, nil); !errors.Is(err, auth.ErrWAPMyBankPending) {
			t.Fatal("invalid request scope admitted", err)
		}
	}
	for _, grant := range []string{"INSERT ON `a_b`.* TO fixture", "GRANT INSERT ON `a_b`.*", "GRANT INSERT_OTHER ON `a_b`.* TO fixture"} {
		direct, escaped, err := myBankCandidatePrivilegeScopes("a_b", "wap_banklog", "INSERT", []string{grant})
		if err != nil || direct || escaped {
			t.Fatal("malformed grant broadened scope", direct, escaped, err)
		}
	}
}

func TestMyBankCandidatePrivilegeEscapedDatabaseUsesHeldPartialRevokes(t *testing.T) {
	for _, item := range []struct {
		name, catalog, scope string
		partial              int
		allowed              bool
	}{
		{"underscore-zero", "a_b", "`a\\_b`.*", 0, true},
		{"underscore-one", "a_b", "`a\\_b`.*", 1, false},
		{"underscore-unknown", "a_b", "`a\\_b`.*", 2, false},
		{"percent-zero", "a%b", "`a\\%b`.*", 0, true},
		{"percent-one", "a%b", "`a\\%b`.*", 1, false},
		{"backslash-zero", "a\\b", "`a\\\\b`.*", 0, true},
		{"backslash-one", "a\\b", "`a\\\\b`.*", 1, false},
		{"specials-zero", "a_b%c\\d`e", "`a\\_b\\%c\\\\d``e`.*", 0, true},
	} {
		t.Run(item.name, func(t *testing.T) {
			conn, mock := nativeBankScopeFixture(t)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow(item.catalog))
			mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(nativeBankScopeGrant("INSERT", item.scope))).RowsWillBeClosed()
			mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(item.partial)).RowsWillBeClosed()
			err := checkMyBankCandidatePrivilege(context.Background(), conn, "wap_banklog", "INSERT")
			if item.allowed && err != nil || !item.allowed && !errors.Is(err, auth.ErrWAPMyBankPending) {
				t.Fatal("escaped grant admission ignored actual server mode", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMyBankCandidatePrivilegeDirectScopesSkipPartialRevokesQuery(t *testing.T) {
	for _, item := range []struct{ name, catalog, table, privilege, scope string }{
		{"global", "a_b", "wap_banklog", "INSERT", "*.*"},
		{"literal-db", "a_b", "wap_banklog", "INSERT", "`a_b`.*"},
		{"literal-table", "a_b", "wap_banklog", "INSERT", "`a_b`.`wap_banklog`"},
		{"simple-db", "kelin", "wap_banklog", "INSERT", "`kelin`.*"},
		{"user-update", "a_b", "user", "UPDATE", "`a_b`.`user`"},
		{"message-insert", "a_b", "wap_message", "INSERT", "`a_b`.`wap_message`"},
		{"literal-backslash-table", "a\\b", "wap_banklog", "INSERT", "`a\\b`.`wap_banklog`"},
	} {
		t.Run(item.name, func(t *testing.T) {
			conn, mock := nativeBankScopeFixture(t)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow(item.catalog))
			mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(nativeBankScopeGrant(item.privilege, item.scope))).RowsWillBeClosed()
			if err := checkMyBankCandidatePrivilege(context.Background(), conn, item.table, item.privilege); err != nil {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal("unexpected partial_revokes query", err)
			}
		})
	}
}

func TestMyBankCandidatePrivilegeScopeSQLReadErrorsDoNotAdmit(t *testing.T) {
	marker := errors.New("fixture scope read failure")
	matching := nativeBankScopeGrant("INSERT", "`a\\_b`.*")
	cases := []struct {
		name  string
		setup func(sqlmock.Sqlmock)
		want  error
	}{
		{"catalog-query", func(m sqlmock.Sqlmock) { m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnError(marker) }, marker},
		{"catalog-no-row", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}))
		}, sql.ErrNoRows},
		{"grants-query", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnError(marker)
		}, marker},
		{"grants-next", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching).AddRow("ignored").RowError(1, marker)).RowsWillBeClosed()
		}, marker},
		{"grants-close", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).CloseError(marker)).RowsWillBeClosed()
		}, marker},
		{"grants-scan", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(nil)).RowsWillBeClosed()
		}, nil},
		{"partial-query", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching)).RowsWillBeClosed()
			m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnError(marker)
		}, marker},
		{"partial-no-row", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching)).RowsWillBeClosed()
			m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"})).RowsWillBeClosed()
		}, sql.ErrNoRows},
		{"partial-null", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching)).RowsWillBeClosed()
			m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(nil)).RowsWillBeClosed()
		}, nil},
		{"partial-malformed", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching)).RowsWillBeClosed()
			m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow("bad")).RowsWillBeClosed()
		}, nil},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			conn, mock := nativeBankScopeFixture(t)
			item.setup(mock)
			err := checkMyBankCandidatePrivilege(context.Background(), conn, "wap_banklog", "INSERT")
			if err == nil || item.want != nil && !errors.Is(err, item.want) {
				t.Fatal("failed scope read admitted a write capability", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMyBankCandidatePrivilegeScopeRevokeAndMismatchNeverQueryPartialRevokes(t *testing.T) {
	for _, item := range []struct {
		name   string
		grants []string
	}{
		{"revoke-after-direct", []string{nativeBankScopeGrant("INSERT", "`a_b`.*"), "REVOKE INSERT ON `a_b`.* FROM `fixture`@`localhost`"}},
		{"revoke-after-escaped", []string{nativeBankScopeGrant("INSERT", "`a\\_b`.*"), "REVOKE INSERT ON `other`.* FROM `fixture`@`localhost`"}},
		{"no-insert", []string{nativeBankScopeGrant("TRIGGER", "`a\\_b`.*")}},
		{"different-scope", []string{nativeBankScopeGrant("INSERT", "`a%`.*")}},
		{"escaped-table", []string{nativeBankScopeGrant("INSERT", "`a\\_b`.`wap_banklog`")}},
	} {
		t.Run(item.name, func(t *testing.T) {
			conn, mock := nativeBankScopeFixture(t)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			rows := sqlmock.NewRows([]string{"grant"})
			for _, grant := range item.grants {
				rows.AddRow(grant)
			}
			mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(rows).RowsWillBeClosed()
			if err := checkMyBankCandidatePrivilege(context.Background(), conn, "wap_banklog", "INSERT"); !errors.Is(err, auth.ErrWAPMyBankPending) {
				t.Fatal("mismatched/revoked capability admitted", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal("unexpected partial_revokes query", err)
			}
		})
	}
}
