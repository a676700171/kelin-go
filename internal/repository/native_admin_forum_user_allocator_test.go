package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAdminForumUserDDLAllocatorOnlyRetainsComplete71ColumnWitness(t *testing.T) {
	witness := nativeAdminUserDDLWitnessFixture(t, true)
	if len(nativeDefaultsSchemaColumns(witness)) != 71 {
		t.Fatal("current witness is not complete 71-column DDL")
	}
	for _, allocator := range []string{"1", "1078", "18446744073709551615"} {
		t.Run(allocator, func(t *testing.T) {
			observed := strings.Replace(witness, "AUTO_INCREMENT=1077", "AUTO_INCREMENT="+allocator, 1)
			if observed == witness || !nativeAdminUserBulkDDLMatches(witness, observed) {
				t.Fatal("changing only allocator rejected", allocator)
			}
		})
	}
}

func TestNativeAdminForumUserDDLRejectsEveryNonAllocatorDDLByte(t *testing.T) {
	witness := nativeAdminUserDDLWitnessFixture(t, true)
	lines := strings.Split(witness, "\n")
	for index := range lines {
		mutated := slices.Clone(lines)
		mutated[index] += " "
		if nativeAdminUserBulkDDLMatches(witness, strings.Join(mutated, "\n")) {
			t.Fatal("unchecked complete DDL line", index)
		}
	}
	for _, replacement := range []struct{ old, next string }{
		{"bigint NOT NULL AUTO_INCREMENT", "bigint NOT NULL"},
		{"varchar(50)", "varchar(51)"},
		{"PRIMARY KEY (`userid`)", "PRIMARY KEY (`userid`,`siteid`)"},
		{"ENGINE=InnoDB", "ENGINE=MyISAM"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"AUTO_INCREMENT=1077", "AUTO_INCREMENT=-1"},
		{"AUTO_INCREMENT=1077", "AUTO_INCREMENT=1078x"},
	} {
		observed := strings.Replace(witness, replacement.old, replacement.next, 1)
		if observed == witness || nativeAdminUserBulkDDLMatches(witness, observed) {
			t.Fatal("non-allocator drift accepted", replacement)
		}
	}
}

func expectNativeAdminForumUserAllocatorGuard(mock sqlmock.Sqlmock, table, ddl string) {
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT @@max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(int64(1048576)))
	mock.ExpectQuery(nativeAdminGlobalForumExact("SHOW CREATE TABLE `wap_bbs`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_bbs", nativeAdminGlobalForumTestDDL))
	mock.ExpectQuery(nativeAdminGlobalForumExact("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT SELECT, INSERT, UPDATE, DELETE, TRIGGER ON `kelin`.* TO 'fixture'@'localhost'"))
	mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(nativeAdminGlobalForumExact("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, ddl))
}

func TestNativeAdminForumUserAllocatorActualGuardAllowsCounterAndRejectsDrift(t *testing.T) {
	witness := nativeAdminUserDDLWitnessFixture(t, true)
	for _, scenario := range []struct {
		name, table, ddl string
		denied           bool
	}{
		{"allocator-next", "user", strings.Replace(witness, "AUTO_INCREMENT=1077", "AUTO_INCREMENT=1078", 1), false},
		{"allocator-later-crlf", "user", strings.ReplaceAll(strings.Replace(witness, "AUTO_INCREMENT=1077", "AUTO_INCREMENT=9999", 1), "\n", "\r\n"), false},
		{"column-type", "user", strings.Replace(witness, "varchar(50)", "varchar(51)", 1), true},
		{"row-format", "user", strings.Replace(witness, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1), true},
		{"wrong-table", "other", witness, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			pool, mock := nativeAdminUserDDLWitnessMock(t)
			expectNativeAdminForumUserAllocatorGuard(mock, scenario.table, scenario.ddl)
			conn, err := pool.ReadDB.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			repository := &NativeAdminDirectForumReviewRepository{pool: pool, schema: NativeAdminForumReviewSchema{UserDDL: witness}, userColumns: nativeDefaultsSchemaColumns(witness)}
			err = repository.guard(context.Background(), conn, 8192)
			if scenario.denied {
				if !errors.Is(err, ErrNativeAdminDirectForumReview) {
					t.Fatal("non-allocator drift not rejected", err)
				}
			} else if err != nil {
				t.Fatal("allocator-only live guard rejected", err)
			}
		})
	}
}
