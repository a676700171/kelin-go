package repository

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestWAPWriteLiteralDatabaseGrant(t *testing.T) {
	for _, fixture := range []struct {
		name, grant string
		patternMode bool
		partial     int
		accepted    bool
	}{
		{"escaped_literal", "GRANT UPDATE, TRIGGER ON `kelin\\_runtime\\_work\\_abc`.* TO `actor`@`127.0.0.1`", true, 0, true},
		{"escaped_with_partial_revokes", "GRANT UPDATE, TRIGGER ON `kelin\\_runtime\\_work\\_abc`.* TO `actor`@`127.0.0.1`", true, 1, false},
		{"unescaped_catalog", "GRANT TRIGGER ON `kelin_runtime_work_abc`.* TO `actor`@`127.0.0.1`", false, 0, true},
		{"exact_table", "GRANT TRIGGER ON `kelin_runtime_work_abc`.`user` TO `actor`@`127.0.0.1`", false, 0, true},
		{"global", "GRANT ALL PRIVILEGES ON *.* TO `actor`@`127.0.0.1`", false, 0, true},
		{"wrong_catalog", "GRANT TRIGGER ON `kelin\\_runtime\\_work\\_other`.* TO `actor`@`127.0.0.1`", false, 0, false},
		{"no_trigger_privilege", "GRANT SELECT ON `kelin\\_runtime\\_work\\_abc`.* TO `actor`@`127.0.0.1`", false, 0, false},
		{"arbitrary_wildcard_not_inferred", "GRANT TRIGGER ON `kelin%`.* TO `actor`@`127.0.0.1`", false, 0, false},
		{"different_table", "GRANT TRIGGER ON `kelin_runtime_work_abc`.`class` TO `actor`@`127.0.0.1`", false, 0, false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			adminTipExpectDDL(mock, "user", adminTipWitnessDDL(t))
			adminTipExpectGrants(mock, fixture.grant)
			if fixture.patternMode {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"@@global.partial_revokes"}).AddRow(fixture.partial))
			}
			if fixture.accepted {
				mock.ExpectQuery(regexp.QuoteMeta(adminTipTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
			}
			err = guardWAPWriteTableMetadata(context.Background(), conn, "user", userVisitWriteDDLProven, "kelin_runtime_work_abc")
			if (err == nil) != fixture.accepted {
				t.Fatal("database literal grant visibility differs", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
