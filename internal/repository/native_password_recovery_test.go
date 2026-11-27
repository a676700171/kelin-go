package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeRecoverySQLFixture(t *testing.T) (NativePasswordRecoveryRepository, *sql.Conn, sqlmock.Sqlmock, string, []string) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = conn.Close()
		_ = db.Close()
	})
	ddl := nativeDirectAccountUserDDL(t, false)
	columns := nativeDefaultsSchemaColumns(ddl)
	if len(columns) == 0 {
		t.Fatal("existing complete DDL fixture unavailable")
	}
	repo := NativePasswordRecoveryRepository{Pool: NativeAdminDirectPool{Binding: NativeMemberCommonEffectsBinding{ServerUUID: "account-server", Schema: "kelin", Actor: "fixture@localhost"}}, Nonce: func() (int, error) { return 5000, nil }}
	return repo, conn, mock, ddl, columns
}
func nativeRecoverySQLGuard(mock sqlmock.Sqlmock, ddl string, binding bool) {
	if binding {
		nativeDirectAccountBinding(mock, false)
	}
	nativeDirectAccountUserGuard(mock, ddl)
	nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 0)
}
func nativeRecoverySQLRow(columns []string, id, site string) []sql.NullString {
	row := nativeDirectAccountFixture(columns)
	for i, name := range columns {
		switch strings.ToLower(name) {
		case "userid":
			row[i] = sql.NullString{String: id, Valid: true}
		case "siteid":
			row[i] = sql.NullString{String: site, Valid: true}
		case "username":
			row[i] = sql.NullString{String: "duplicate", Valid: true}
		case "email":
			row[i] = sql.NullString{String: "Member@Example.test", Valid: true}
		case "sidtimeout":
			row[i] = sql.NullString{String: "prior-sid", Valid: true}
		}
	}
	return row
}
func nativeRecoverySQLSnapshot(mock sqlmock.Sqlmock, columns []string, scope string, args []any, cells [][]sql.NullString) {
	rows := sqlmock.NewRows(columns)
	for _, row := range cells {
		rows.AddRow(nativeDirectAccountValues(row)...)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT " + nativeAdminDirectAccountProjection(columns) + " FROM `user` WHERE " + scope + " ORDER BY `userid`")).WithArgs(nativeDirectAccountArgs(args)...).WillReturnRows(rows)
}
func nativeRecoverySQLAfter(columns []string, before [][]sql.NullString, column, value string) [][]sql.NullString {
	after := make([][]sql.NullString, len(before))
	index := slices.IndexFunc(columns, func(name string) bool { return strings.EqualFold(name, column) })
	for i := range before {
		after[i] = slices.Clone(before[i])
		after[i][index] = sql.NullString{String: value, Valid: true}
	}
	return after
}

func TestNativePasswordRecoveryDirectScopesPreserveLatestPredicateMismatch(t *testing.T) {
	match, args, scope, writeArgs, err := nativeRecoveryRequestScope(1000, "1", " duplicate ", " Member@Example.test ")
	if err != nil || match != "`siteid`=? AND `email`=? AND `username`=?" || scope != "`username`=?" || len(args) != 3 || len(writeArgs) != 1 || args[1] != " Member@Example.test " || writeArgs[0] != " duplicate " {
		t.Fatal("name request predicate/normalization changed", match, args, scope, writeArgs, err)
	}
	match, args, scope, writeArgs, err = nativeRecoveryRequestScope(1000, "0", "+001001", "Member@Example.test")
	if err != nil || match != "`siteid`=? AND `email`=? AND `userid`=?" || scope != "`userid`=?" || writeArgs[0] != int64(1001) || args[2] != int64(1001) {
		t.Fatal("ID request predicate changed", err, args, writeArgs)
	}
	match, args, scope, writeArgs, err = nativeRecoveryResetScope(1000, "abcdefghijklmnop", "Member@Example.test")
	if err != nil || match != "`siteid`=? AND `SidTimeOut`=? AND `email`=?" || scope != "`siteid`=? AND `SidTimeOut`=?" || len(args) != 3 || len(writeArgs) != 2 {
		t.Fatal("reset silently added email/user/consumption/expiry", match, scope, err)
	}
}

func TestNativePasswordRecoveryDirectRequestWritesAllOriginalUsernameTargets(t *testing.T) {
	repo, conn, mock, ddl, columns := nativeRecoverySQLFixture(t)
	match, args, scope, writeArgs, err := nativeRecoveryRequestScope(1000, "1", "duplicate", "Member@Example.test")
	if err != nil {
		t.Fatal(err)
	}
	nativeRecoverySQLGuard(mock, ddl, false)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `userid` FROM `user` WHERE " + match + " LIMIT 1")).WithArgs(nativeDirectAccountArgs(args)...).WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(1001))
	before := [][]sql.NullString{nativeRecoverySQLRow(columns, "1001", "1000"), nativeRecoverySQLRow(columns, "2001", "2000")}
	nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, before)
	nativeRecoverySQLGuard(mock, ddl, true)
	token := legacy.MD5("duplicate5000")
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `SidTimeOut`=? WHERE "+scope)).WithArgs(token, "duplicate").WillReturnResult(sqlmock.NewResult(0, 2))
	nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, nativeRecoverySQLAfter(columns, before, "SidTimeOut", token))
	out, err := repo.executeOnLease(context.Background(), conn, match, args, scope, writeArgs, "SidTimeOut", "duplicate")
	if err != nil || !out.Matched || !out.Attempted || !out.Confirmed || out.Affected != 2 || out.Token != token {
		t.Fatal("original cross-site username targets not confirmed", out, err)
	}
	public, _ := json.Marshal(out)
	if strings.Contains(string(public), token) {
		t.Fatal("token appears in serializable mutation receipt")
	}
}

func TestNativePasswordRecoveryDirectIDWriteOmitsSiteEmail(t *testing.T) {
	repo, conn, mock, ddl, columns := nativeRecoverySQLFixture(t)
	match, args, scope, writeArgs, err := nativeRecoveryRequestScope(1000, "0", "1001", "Member@Example.test")
	if err != nil {
		t.Fatal(err)
	}
	nativeRecoverySQLGuard(mock, ddl, false)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `userid` FROM `user` WHERE " + match + " LIMIT 1")).WithArgs(nativeDirectAccountArgs(args)...).WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(1001))
	before := [][]sql.NullString{nativeRecoverySQLRow(columns, "1001", "1000")}
	nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, before)
	nativeRecoverySQLGuard(mock, ddl, true)
	token := legacy.MD5("10015000")
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `SidTimeOut`=? WHERE `userid`=?")).WithArgs(token, int64(1001)).WillReturnResult(sqlmock.NewResult(0, 1))
	nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, nativeRecoverySQLAfter(columns, before, "SidTimeOut", token))
	out, err := repo.executeOnLease(context.Background(), conn, match, args, scope, writeArgs, "SidTimeOut", "1001")
	if err != nil || !out.Confirmed {
		t.Fatal(out, err)
	}
}

func TestNativePasswordRecoveryDirectResetRetainsRankAndOtherFieldsAcrossAllTargets(t *testing.T) {
	repo, conn, mock, ddl, columns := nativeRecoverySQLFixture(t)
	rank := "abcdefghijklmnop"
	match, args, scope, writeArgs, err := nativeRecoveryResetScope(1000, rank, "Member@Example.test")
	if err != nil {
		t.Fatal(err)
	}
	nativeRecoverySQLGuard(mock, ddl, false)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `userid` FROM `user` WHERE " + match + " LIMIT 1")).WithArgs(nativeDirectAccountArgs(args)...).WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(1001))
	before := [][]sql.NullString{nativeRecoverySQLRow(columns, "1001", "1000"), nativeRecoverySQLRow(columns, "1002", "1000")}
	sid := slices.IndexFunc(columns, func(name string) bool { return strings.EqualFold(name, "SidTimeOut") })
	for i := range before {
		before[i][sid] = sql.NullString{String: rank, Valid: true}
	}
	nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, before)
	nativeRecoverySQLGuard(mock, ddl, true)
	password := legacy.MD5("12345")
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `password`=? WHERE `siteid`=? AND `SidTimeOut`=?")).WithArgs(password, int64(1000), rank).WillReturnResult(sqlmock.NewResult(0, 2))
	after := nativeRecoverySQLAfter(columns, before, "password", password)
	nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, after)
	out, err := repo.executeOnLease(context.Background(), conn, match, args, scope, writeArgs, "password", password)
	if err != nil || !out.Confirmed || out.Affected != 2 || out.Token != "" || after[0][sid].String != rank {
		t.Fatal("reset consumed rank or imposed unique userid", out, err)
	}
}

func TestNativePasswordRecoveryDirectNoMatchNeverGeneratesTokenOrWrites(t *testing.T) {
	repo, conn, mock, ddl, _ := nativeRecoverySQLFixture(t)
	nonces := 0
	repo.Nonce = func() (int, error) { nonces++; return 5000, nil }
	match, args, scope, writeArgs, _ := nativeRecoveryRequestScope(1000, "1", "missing", "Member@Example.test")
	nativeRecoverySQLGuard(mock, ddl, false)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `userid` FROM `user` WHERE " + match + " LIMIT 1")).WithArgs(nativeDirectAccountArgs(args)...).WillReturnRows(sqlmock.NewRows([]string{"userid"}))
	out, err := repo.executeOnLease(context.Background(), conn, match, args, scope, writeArgs, "SidTimeOut", "missing")
	if err != nil || out.Matched || out.Attempted || out.Confirmed || nonces != 0 {
		t.Fatal("missing account has write/nonce side effect", out, nonces, err)
	}
}

func TestNativePasswordRecoveryDirectFailureAfterAttemptNeverConfirms(t *testing.T) {
	for _, scenario := range []string{"exec", "rows-error", "rows-zero", "rows-extra", "readback-drift"} {
		t.Run(scenario, func(t *testing.T) {
			repo, conn, mock, ddl, columns := nativeRecoverySQLFixture(t)
			match, args, scope, writeArgs, _ := nativeRecoveryRequestScope(1000, "1", "duplicate", "Member@Example.test")
			nativeRecoverySQLGuard(mock, ddl, false)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT `userid` FROM `user` WHERE " + match + " LIMIT 1")).WithArgs(nativeDirectAccountArgs(args)...).WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(1001))
			before := [][]sql.NullString{nativeRecoverySQLRow(columns, "1001", "1000")}
			nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, before)
			nativeRecoverySQLGuard(mock, ddl, true)
			token := legacy.MD5("duplicate5000")
			exec := mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `SidTimeOut`=? WHERE "+scope)).WithArgs(token, "duplicate")
			switch scenario {
			case "exec":
				exec.WillReturnError(errors.New("controlled connection loss"))
			case "rows-error":
				exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("controlled RowsAffected loss")))
			case "rows-zero":
				exec.WillReturnResult(sqlmock.NewResult(0, 0))
			case "rows-extra":
				exec.WillReturnResult(sqlmock.NewResult(0, 2))
			case "readback-drift":
				exec.WillReturnResult(sqlmock.NewResult(0, 1))
				nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, before)
			}
			out, err := repo.executeOnLease(context.Background(), conn, match, args, scope, writeArgs, "SidTimeOut", "duplicate")
			if !out.Matched || !out.Attempted || out.Confirmed || !errors.Is(err, ErrNativePasswordRecoveryUnconfirmed) {
				t.Fatal("attempted mutation falsely confirmed or safe retry", out, err)
			}
		})
	}
}

func TestNativePasswordRecoveryDirectBindingChangeRejectsBeforeWrite(t *testing.T) {
	repo, conn, mock, ddl, columns := nativeRecoverySQLFixture(t)
	match, args, scope, writeArgs, _ := nativeRecoveryRequestScope(1000, "1", "duplicate", "Member@Example.test")
	nativeRecoverySQLGuard(mock, ddl, false)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `userid` FROM `user` WHERE " + match + " LIMIT 1")).WithArgs(nativeDirectAccountArgs(args)...).WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(1001))
	nativeRecoverySQLSnapshot(mock, columns, scope, writeArgs, [][]sql.NullString{nativeRecoverySQLRow(columns, "1001", "1000")})
	nativeDirectAccountBinding(mock, true)
	out, err := repo.executeOnLease(context.Background(), conn, match, args, scope, writeArgs, "SidTimeOut", "duplicate")
	if err == nil || out.Attempted || out.Confirmed {
		t.Fatal("changed actor/server reached DML", out, err)
	}
}

func TestNativePasswordRecoveryDirectRequiresQualifiedPoolAndInput(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pool := NativeAdminDirectPool{CommandDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
	if _, err := NewNativePasswordRecoveryRepository(pool, func() (int, error) { return 5000, nil }); err == nil {
		t.Fatal("unqualified command pool admitted")
	}
	if _, _, _, _, err := nativeRecoveryRequestScope(0, "1", "x", "x@example.test"); err == nil {
		t.Fatal("zero site accepted")
	}
	if _, _, _, _, err := nativeRecoveryRequestScope(1000, "0", "1.1", "x@example.test"); err == nil {
		t.Fatal("invalid original Int64 domain accepted")
	}
	if _, _, _, _, err := nativeRecoveryResetScope(1000, "short", "x@example.test"); err == nil {
		t.Fatal("short rank accepted")
	}
	if nativeRecoveryDigest("abcdefghijklmnop") {
		t.Fatal("generated digest domain weakened")
	}
}
