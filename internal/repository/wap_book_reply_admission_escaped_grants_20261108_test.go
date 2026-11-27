package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestWAPBookReplyAdmissionEscapedGrantScope20261108(t *testing.T) {
	const workCatalog = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
	// This is the actually saved source-grants-before.txt row, not a newly
	// granted privilege or a synthetic unescaped database name.
	const workGrant = "GRANT SELECT, INSERT, UPDATE, DELETE, TRIGGER ON `kelin\\_runtime\\_work\\_a996309d38784182af838919cb9d3ae6`.* TO `kelin_actor_a996309d38784182`@`127.0.0.1`"
	for _, tc := range []struct {
		name, catalog, table, privilege string
		grants                          []string
		partial                         bool
		partialValue                    int
		allowed                         bool
	}{
		{"saved_WorkDB_post", workCatalog, "wap_bbs", "UPDATE", []string{workGrant}, true, 0, true},
		{"saved_WorkDB_reply", workCatalog, "wap_bbsre", "INSERT", []string{workGrant}, true, 0, true},
		{"saved_WorkDB_message", workCatalog, "wap_message", "INSERT", []string{workGrant}, true, 0, true},
		{"saved_WorkDB_reward", workCatalog, "user", "UPDATE", []string{workGrant}, true, 0, true},
		{"partial_revokes_on", workCatalog, "wap_bbs", "UPDATE", []string{workGrant}, true, 1, false},
		{"partial_revokes_other_value", workCatalog, "wap_bbs", "UPDATE", []string{workGrant}, true, 2, false},
		{"underscore_percent_backslash_backtick", "a_b%c\\d`e", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a\\_b\\%c\\\\d``e`.* TO `fixture`@`localhost`"}, true, 0, true},
		{"backtick_direct", "a`b", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a``b`.* TO `fixture`@`localhost`"}, false, 0, true},
		{"different_catalog", "other", "wap_bbs", "UPDATE", []string{workGrant}, false, 0, false},
		{"partial_escape_not_exact", "a_b%c", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a\\_b%c`.* TO `fixture`@`localhost`"}, false, 0, false},
		{"different_privilege", "a_b", "wap_bbs", "UPDATE", []string{"GRANT SELECT, TRIGGER ON `a\\_b`.* TO `fixture`@`localhost`"}, false, 0, false},
		{"no_cross_row_scope_privilege", "a_b", "wap_bbs", "UPDATE", []string{"GRANT SELECT ON `a\\_b`.* TO `fixture`@`localhost`", "GRANT UPDATE ON `other`.* TO `fixture`@`localhost`"}, false, 0, false},
		{"column_privilege_not_whole_table", "a_b", "wap_bbs", "UPDATE", []string{"GRANT UPDATE (`book_re`) ON `a\\_b`.* TO `fixture`@`localhost`"}, false, 0, false},
		{"escaped_table_scope_not_database", "a_b", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a\\_b`.`wap_bbs` TO `fixture`@`localhost`"}, false, 0, false},
		{"direct_table_no_partial_query", "a_b", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a_b`.`wap_bbs` TO `fixture`@`localhost`"}, false, 0, true},
		{"direct_database_no_partial_query", "a_b", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a_b`.* TO `fixture`@`localhost`"}, false, 0, true},
		{"global_no_partial_query", "a_b", "wap_bbs", "UPDATE", []string{"GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`"}, false, 0, true},
		{"direct_supersedes_escaped", "a_b", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a\\_b`.* TO `fixture`@`localhost`", "GRANT UPDATE ON `a_b`.`wap_bbs` TO `fixture`@`localhost`"}, false, 0, true},
		{"revoke_after_matching_grant", "a_b", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a\\_b`.* TO `fixture`@`localhost`", "REVOKE UPDATE ON `a_b`.`wap_bbs` FROM `fixture`@`localhost`"}, false, 0, false},
		{"revoke_after_global", "a_b", "wap_bbs", "UPDATE", []string{"GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`", "REVOKE UPDATE ON `other`.* FROM `fixture`@`localhost`"}, false, 0, false},
		{"malformed_missing_TO", "a_b", "wap_bbs", "UPDATE", []string{"GRANT UPDATE ON `a\\_b`.*"}, false, 0, false},
		{"no_grants", "a_b", "wap_bbs", "UPDATE", nil, false, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT DATABASE()")).WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow(tc.catalog))
			rows := sqlmock.NewRows([]string{"grant"})
			for _, grant := range tc.grants {
				rows.AddRow(grant)
			}
			mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(rows).RowsWillBeClosed()
			if tc.partial {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(tc.partialValue))
			}
			conn, err := c.CommandDB.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			err = checkBookReplyExistingPrivilege(context.Background(), conn, tc.table, tc.privilege)
			if tc.allowed && err != nil || !tc.allowed && !errors.Is(err, ErrWAPBookReplyWritePending) {
				t.Fatal("escaped admission scope mismatch", err)
			}
		})
	}
}

func TestWAPBookReplyAdmissionEscapedGrantErrors20261108(t *testing.T) {
	failure := errors.New("admission metadata test failure")
	for _, tc := range []struct {
		name  string
		setup func(sqlmock.Sqlmock)
		want  error
	}{
		{"database_query", func(m sqlmock.Sqlmock) { m.ExpectQuery("SELECT DATABASE").WillReturnError(failure) }, failure},
		{"empty_database", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SELECT DATABASE").WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow(""))
		}, ErrWAPBookReplyWritePending},
		{"grants_query", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SELECT DATABASE").WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery("SHOW GRANTS").WillReturnError(failure)
		}, failure},
		{"stream_error_after_grant", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SELECT DATABASE").WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).
				AddRow("GRANT UPDATE ON `a\\_b`.* TO `fixture`@`localhost`").AddRow("ignored").RowError(1, failure)).RowsWillBeClosed()
		}, failure},
		{"close_error", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SELECT DATABASE").WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("a_b"))
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).CloseError(failure)).RowsWillBeClosed()
		}, failure},
		{"partial_query_error", func(m sqlmock.Sqlmock) {
			expectReplyAdmissionPrivilege(m, "a_b", "GRANT UPDATE ON `a\\_b`.* TO `fixture`@`localhost`")
			m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnError(failure)
		}, failure},
		{"partial_no_row", func(m sqlmock.Sqlmock) {
			expectReplyAdmissionPrivilege(m, "a_b", "GRANT UPDATE ON `a\\_b`.* TO `fixture`@`localhost`")
			m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"value"}))
		}, sql.ErrNoRows},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			tc.setup(mock)
			conn, err := c.CommandDB.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := checkBookReplyExistingPrivilege(context.Background(), conn, "wap_bbs", "UPDATE"); !errors.Is(err, tc.want) {
				t.Fatal("metadata failure became admission success", err)
			}
		})
	}
	for _, value := range []any{nil, "not-an-integer"} {
		t.Run("partial_scan_"+map[bool]string{true: "NULL", false: "invalid"}[value == nil], func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			expectReplyAdmissionPrivilege(mock, "a_b", "GRANT UPDATE ON `a\\_b`.* TO `fixture`@`localhost`")
			mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(value))
			conn, err := c.CommandDB.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := checkBookReplyExistingPrivilege(context.Background(), conn, "wap_bbs", "UPDATE"); err == nil {
				t.Fatal("unreadable partial_revokes accepted")
			}
		})
	}
}

type replyAdmissionOrderConnector20261108 struct{ grantsClosed bool }
type replyAdmissionOrderConn20261108 struct {
	state *replyAdmissionOrderConnector20261108
}
type replyAdmissionOrderRows20261108 struct {
	value   driver.Value
	done    bool
	onClose func()
}

func (s *replyAdmissionOrderConnector20261108) Connect(context.Context) (driver.Conn, error) {
	return &replyAdmissionOrderConn20261108{s}, nil
}
func (s *replyAdmissionOrderConnector20261108) Driver() driver.Driver { return s }
func (s *replyAdmissionOrderConnector20261108) Open(string) (driver.Conn, error) {
	return s.Connect(context.Background())
}
func (*replyAdmissionOrderConn20261108) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*replyAdmissionOrderConn20261108) Close() error { return nil }
func (*replyAdmissionOrderConn20261108) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}
func (c *replyAdmissionOrderConn20261108) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) != 0 {
		return nil, errors.New("unexpected metadata arguments")
	}
	switch query {
	case "SELECT DATABASE()":
		return &replyAdmissionOrderRows20261108{value: "a_b"}, nil
	case "SHOW GRANTS":
		return &replyAdmissionOrderRows20261108{value: "GRANT UPDATE ON `a\\_b`.* TO `fixture`@`localhost`", onClose: func() { c.state.grantsClosed = true }}, nil
	case "SELECT @@global.partial_revokes":
		if !c.state.grantsClosed {
			return nil, errors.New("partial_revokes read with SHOW GRANTS still open")
		}
		return &replyAdmissionOrderRows20261108{value: int64(0)}, nil
	default:
		return nil, errors.New("unexpected SQL: " + query)
	}
}
func (*replyAdmissionOrderRows20261108) Columns() []string { return []string{"value"} }
func (r *replyAdmissionOrderRows20261108) Close() error {
	if r.onClose != nil {
		r.onClose()
	}
	return nil
}
func (r *replyAdmissionOrderRows20261108) Next(values []driver.Value) error {
	if r.done {
		return io.EOF
	}
	values[0], r.done = r.value, true
	return nil
}

func TestWAPBookReplyAdmissionEscapedGrantStreamClosed20261108(t *testing.T) {
	state := &replyAdmissionOrderConnector20261108{}
	db := sql.OpenDB(state)
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := checkBookReplyExistingPrivilege(context.Background(), conn, "wap_bbs", "UPDATE"); err != nil || !state.grantsClosed {
		t.Fatal("SHOW GRANTS lifetime/order changed", err)
	}
}
