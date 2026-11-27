package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// Source-only tests: NOTRUN. No command pool, SQL server or DML is started.
func TestNativeRelationsFullDDLAndAllocatorOnly(t *testing.T) {
	schema := NativeMemberRelationsWitnessSchema()
	for _, tc := range []struct{ table, ddl string }{{"wap_action", schema.ActionDDL}, {"user_lock", schema.LockDDL}, {"favdetail", favoriteDetailWriteDDL}, {"favsubject", favoriteSubjectWriteDDL}} {
		if !nativeRelationsDDL(tc.table, tc.ddl, schema) || !nativeRelationsDDL(tc.table, strings.ReplaceAll(tc.ddl, "\n", "\r\n"), schema) {
			t.Fatal(tc.table, "exact witness rejected")
		}
		final := strings.LastIndexByte(tc.ddl, '\n')
		options := nativeRelationsAllocator.ReplaceAllString(tc.ddl[final+1:], "")
		drift := tc.ddl[:final+1] + strings.Replace(options, "ENGINE=InnoDB", "ENGINE=InnoDB AUTO_INCREMENT=999999", 1)
		if !nativeRelationsDDL(tc.table, drift, schema) {
			t.Fatal(tc.table, "allocator-only drift rejected")
		}
		for _, bad := range []string{strings.Replace(tc.ddl, "bigint", "int", 1), strings.Replace(tc.ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1), strings.Replace(tc.ddl, "ENGINE=InnoDB", "ENGINE=MyISAM", 1)} {
			if nativeRelationsDDL(tc.table, bad, schema) {
				t.Fatal(tc.table, "semantic DDL drift admitted")
			}
		}
	}
	forged := schema
	forged.ActionDDL = strings.Replace(forged.ActionDDL, "bigint", "int", 1)
	if nativeRelationsDDL("wap_action", forged.ActionDDL, forged) {
		t.Fatal("caller-chosen DDL enabled command")
	}
}

func TestNativeRelationsGrantScopeAndEscapedSchema(t *testing.T) {
	for _, tc := range []struct {
		name              string
		grants            []string
		partial           int
		readPartial, want bool
	}{
		{"table-exact", []string{"GRANT INSERT, TRIGGER ON `db_x`.`wap_friends` TO `actor`@`%`"}, 0, false, true},
		{"wrong-table", []string{"GRANT INSERT, TRIGGER ON `db_x`.`user` TO `actor`@`%`"}, 0, false, false},
		{"read-only", []string{"GRANT SELECT ON `db_x`.* TO `actor`@`%`"}, 0, false, false},
		{"missing-trigger-visibility", []string{"GRANT INSERT ON `db_x`.* TO `actor`@`%`"}, 0, false, false},
		{"revoke", []string{"GRANT ALL PRIVILEGES ON *.* TO `actor`@`%`", "REVOKE INSERT ON `db_x`.* FROM `actor`@`%`"}, 0, false, false},
		{"escaped-enabled", []string{"GRANT INSERT, TRIGGER ON `db\\_x`.* TO `actor`@`%`"}, 0, true, true},
		{"escaped-partial-revoke-literal", []string{"GRANT INSERT, TRIGGER ON `db\\_x`.* TO `actor`@`%`"}, 1, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			rows := sqlmock.NewRows([]string{"Grants"})
			for _, g := range tc.grants {
				rows.AddRow(g)
			}
			mock.ExpectQuery("SHOW GRANTS").WillReturnRows(rows)
			if tc.readPartial {
				mock.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(tc.partial))
			}
			err = nativeRelationsPrivilege(context.Background(), conn, "db_x", "wap_friends", "INSERT")
			if (err == nil) != tc.want {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeRelationsIncomingJoinRetainsLatestOriginal(t *testing.T) {
	if !strings.Contains(nativeRelationsIncoming, "ON a.`frienduserid`=b.`userid`") || strings.Contains(nativeRelationsIncoming, "a.`siteid`=b.`siteid`") || !strings.Contains(nativeRelationsIncoming, "WHERE a.`friendtype`=2") {
		t.Fatal("source view JOIN silently changed")
	}
}
