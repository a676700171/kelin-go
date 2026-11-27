package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeModifyAdmission() NativeAdminUserModifyAdmission {
	return NativeAdminUserModifyAdmission{ScopeSiteID: 1000, ActorSiteID: 1000, ActorID: 1000, OwnerID: 1000, TargetID: 1007, TargetSiteID: 1000, ActorRole: "01"}
}

func TestNativeAdminUserModifySQLReadOnlyMoneyAndRawAuthorityCAS(t *testing.T) {
	columns := []string{"userid", "siteid", "managerlvl", "LockUser", "nickname", "RMB", "money", "endTime"}
	target := []sql.NullString{{String: "1007", Valid: true}, {String: "1000", Valid: true}, {String: "02", Valid: true}, {String: "0", Valid: true}, {String: "old", Valid: true}, {String: "1.2500", Valid: true}, {String: "12", Valid: true}, {}}
	actor := slices.Clone(target)
	actor[0].String = "1000"
	actor[2].String = "01"
	owner := slices.Clone(actor)
	query, args, err := nativeAdminUserModifyUserSQL(columns, target, actor, owner, nativeModifyAdmission(), map[string]any{"nickname": "new"}, false)
	if err != nil || !strings.Contains(query, "SET t.`nickname`=? WHERE") || strings.Contains(query, "SET t.`money`") || args[2] != "new" {
		t.Fatal(query, args, err)
	}
	for _, alias := range []string{"t", "a", "o"} {
		for _, column := range columns {
			if !strings.Contains(query, "BINARY "+alias+".`"+column+"` <=> BINARY ?") {
				t.Fatal("full snapshot predicate missing", alias, column)
			}
		}
	}
	if args[len(args)-1] != nil || target[len(target)-1].Valid {
		t.Fatal("NULL was replaced with empty text")
	}
	for _, name := range []string{"money", "RMB", "username", "siteid", "SidTimeOut", "endTime", "unknown"} {
		if _, _, err := nativeAdminUserModifyUserSQL(columns, target, actor, owner, nativeModifyAdmission(), map[string]any{name: "x"}, false); err == nil {
			t.Fatal("unadmitted mutation accepted", name)
		}
	}
}

func TestNativeAdminUserModifyAdmissionRejectsCrossSiteAndNonOwnerRole(t *testing.T) {
	for _, change := range []func(*NativeAdminUserModifyAdmission){func(a *NativeAdminUserModifyAdmission) { a.TargetSiteID = 2000 }, func(a *NativeAdminUserModifyAdmission) { a.ActorSiteID = 2000 }, func(a *NativeAdminUserModifyAdmission) { a.ActorRole = "04" }, func(a *NativeAdminUserModifyAdmission) { a.OwnerID = 1008 }} {
		a := nativeModifyAdmission()
		change(&a)
		if a.valid() {
			t.Fatal("invalid scope accepted", a)
		}
	}
	a := nativeModifyAdmission()
	a.ActorRole = "00"
	a.TargetSiteID = 2000
	if !a.valid() {
		t.Fatal("original 00 global target rejected")
	}
}

func TestNativeAdminUserModifyExpectedDoesNotMutateBefore(t *testing.T) {
	columns := []string{"nickname", "endTime", "money"}
	before := []sql.NullString{{String: "old", Valid: true}, {}, {String: "12", Valid: true}}
	expected, err := nativeAdminUserModifyExpected(columns, before, map[string]any{"nickname": "new"})
	if err != nil || expected[0].String != "new" || before[0].String != "old" || expected[1].Valid || expected[2] != before[2] {
		t.Fatal(before, expected, err)
	}
}

func TestNativeAdminUserModifyExpectedMatchesAdmittedDatetime3Rounding(t *testing.T) {
	columns := []string{"endTime", "age", "money"}
	before := []sql.NullString{{}, {String: "0018", Valid: true}, {String: "9007199254740993", Valid: true}}
	date := time.Date(2026, 11, 19, 23, 59, 59, 999600000, time.FixedZone("business", 8*60*60))
	expected, err := nativeAdminUserModifyExpected(columns, before, map[string]any{"endTime": date, "age": int64(20)})
	if err != nil || expected[0].String != "2026-11-20 00:00:00.000" || expected[1].String != "20" || expected[2] != before[2] || before[0].Valid || before[1].String != "0018" {
		t.Fatal("date rounding/numeric canonicalization changed or before snapshot mutated", before, expected, err)
	}
}

func nativeModifyGuard(mock sqlmock.Sqlmock, ddl string) {
	nativeBulkRepositoryGuard(mock, ddl)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_card`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_card", nativeMemberProfileCardDDL))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?")).WithArgs("wap_card").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)")).WithArgs("wap_card", "wap_card").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeModifyRow(mock sqlmock.Sqlmock, table string, columns []string, id int64, cells []sql.NullString) {
	rows := sqlmock.NewRows(columns)
	if cells != nil {
		rows.AddRow(nativeDirectAccountValues(cells)...)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT " + nativeAdminDirectAccountProjection(columns) + " FROM `" + table + "` WHERE `userid`=? LIMIT 2")).WithArgs(id).WillReturnRows(rows)
}

func TestNativeAdminUserModifyLeaseProfileThenCardExactReadback(t *testing.T) {
	for _, exists := range []bool{false, true} {
		t.Run(map[bool]string{false: "insert-card", true: "update-card"}[exists], func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, fixture)
			ddl := nativeDirectAccountUserDDL(t, true)
			columns := nativeDefaultsSchemaColumns(ddl)
			repo := &NativeAdminUserModifyRepository{pool: fixture.Pool, columns: columns, cardDDL: nativeMemberProfileCardDDL, userGuard: &NativeMemberProfileRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns}}
			target := nativeBulkRepositoryCells(columns, 1000, 1007, "02", sql.NullString{String: "0", Valid: true})
			actor := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
			target[nativeMemberProfileColumn(columns, "SessionTimeout")] = sql.NullString{String: "0", Valid: true}
			actor[nativeMemberProfileColumn(columns, "SessionTimeout")] = sql.NullString{String: "0", Valid: true}
			a := nativeModifyAdmission()
			a.ActorPassword, a.OwnerPassword = actor[nativeMemberProfileColumn(columns, "password")].String, actor[nativeMemberProfileColumn(columns, "password")].String
			var oldCard []sql.NullString
			if exists {
				oldCard = make([]sql.NullString, len(nativeMemberProfileCardColumns))
				oldCard[0] = sql.NullString{String: "1007", Valid: true}
				oldCard[len(oldCard)-1] = sql.NullString{String: "1", Valid: true}
			}
			before := NativeAdminUserModifySnapshot{owner: repo, user: target, card: oldCard}
			user, err := before.User()
			if err != nil {
				t.Fatal(err)
			}
			changes := map[string]any{"nickname": "changed"}
			now := time.Date(2026, 11, 19, 8, 0, 0, 999600000, time.FixedZone("business", 8*60*60))
			card := map[string]string{"realname": "member", "mobile": "123", "ishidden": "0"}
			nativeModifyGuard(mock, ddl)
			nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, actor)
			nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, actor)
			nativeModifyRow(mock, "user", columns, 1007, target)
			nativeModifyGuard(mock, ddl)
			query, args, err := nativeAdminUserModifyUserSQL(columns, target, actor, actor, a, changes, false)
			if err != nil {
				t.Fatal(err)
			}
			driverArgs := make([]driver.Value, len(args))
			for i, value := range args {
				driverArgs[i] = value
			}
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(driverArgs...).WillReturnResult(sqlmock.NewResult(0, 1))
			fresh, err := nativeAdminUserModifyExpected(columns, target, changes)
			if err != nil {
				t.Fatal(err)
			}
			nativeModifyRow(mock, "user", columns, 1007, fresh)
			nativeModifyRow(mock, "wap_card", nativeMemberProfileCardColumns, 1007, oldCard)
			nativeModifyGuard(mock, ddl)
			prefix := "INSERT INTO `wap_card`"
			if exists {
				prefix = "UPDATE `wap_card` AS c JOIN `user` AS t"
			}
			mock.ExpectExec(regexp.QuoteMeta(prefix)).WillReturnResult(sqlmock.NewResult(0, 1))
			expectedCard := slices.Clone(oldCard)
			if expectedCard == nil {
				expectedCard = make([]sql.NullString, len(nativeMemberProfileCardColumns))
				expectedCard[0] = sql.NullString{String: "1007", Valid: true}
				expectedCard[len(expectedCard)-1] = sql.NullString{String: "0", Valid: true}
			}
			for _, column := range adminUserCardColumns {
				expectedCard[nativeMemberProfileColumn(nativeMemberProfileCardColumns, column)] = sql.NullString{String: card[column], Valid: true}
			}
			expectedCard[14] = sql.NullString{String: "2026-11-19 08:00:01.000", Valid: true}
			nativeModifyRow(mock, "wap_card", nativeMemberProfileCardColumns, 1007, expectedCard)
			authorizations := 0
			authorize := func(context.Context, AdminManagedUser, string) (NativeAdminUserModifyAdmission, error) {
				authorizations++
				return a, nil
			}
			receipt, err := repo.saveOnLease(context.Background(), conn, before, changes, card, nil, now, authorize, user, "02", a)
			if err != nil || !receipt.Complete || !receipt.ProfileConfirmed || !receipt.CardConfirmed || receipt.Unconfirmed || authorizations != 2 {
				t.Fatal(receipt, authorizations, err)
			}
			if receipt.Snapshot.Card()["ishidden"] != map[bool]string{false: "0", true: "1"}[exists] {
				t.Fatal("existing hidden state overwritten")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminUserModifyLeaseProfileFailureNeverSavesCardOrRetries(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t)
	conn := nativeDirectAccountLease(t, fixture)
	ddl := nativeDirectAccountUserDDL(t, true)
	columns := nativeDefaultsSchemaColumns(ddl)
	repo := &NativeAdminUserModifyRepository{pool: fixture.Pool, columns: columns, cardDDL: nativeMemberProfileCardDDL, userGuard: &NativeMemberProfileRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns}}
	target := nativeBulkRepositoryCells(columns, 1000, 1007, "02", sql.NullString{String: "0", Valid: true})
	actor := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
	target[nativeMemberProfileColumn(columns, "SessionTimeout")] = sql.NullString{String: "0", Valid: true}
	actor[nativeMemberProfileColumn(columns, "SessionTimeout")] = sql.NullString{String: "0", Valid: true}
	a := nativeModifyAdmission()
	a.ActorPassword, a.OwnerPassword = actor[nativeMemberProfileColumn(columns, "password")].String, actor[nativeMemberProfileColumn(columns, "password")].String
	before := NativeAdminUserModifySnapshot{owner: repo, user: target}
	user, err := before.User()
	if err != nil {
		t.Fatal(err)
	}
	nativeModifyGuard(mock, ddl)
	nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, actor)
	nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, actor)
	nativeModifyRow(mock, "user", columns, 1007, target)
	nativeModifyGuard(mock, ddl)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` AS t JOIN `user` AS a")).WillReturnError(errors.New("fixture attempted write failure"))
	authorize := func(context.Context, AdminManagedUser, string) (NativeAdminUserModifyAdmission, error) { return a, nil }
	receipt, err := repo.saveOnLease(context.Background(), conn, before, map[string]any{"nickname": "new"}, map[string]string{"realname": "x"}, nil, time.Now(), authorize, user, "02", a)
	if !errors.Is(err, ErrNativeAdminUserModifyUnconfirmed) || !receipt.ProfileAttempted || receipt.ProfileConfirmed || receipt.CardAttempted || receipt.Complete || !receipt.Unconfirmed {
		t.Fatal(receipt, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
