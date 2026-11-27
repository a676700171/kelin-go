package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// NOTRUN here. These callbacks qualify source behavior, not live SQL evidence.
func TestNativeMemberCapturedTableDDLExactWitnessWithoutUserGuardWidening(t *testing.T) {
	names := []string{"user", "user_info", "wap2_mobile_ua", "sys_wap_all_type", "wap2_visitzone", "fcount", "wap_action", "wap_banklog", "wap_log", "wap_rizhi", "wap_rizhi_view", "wap_album", "wap_album_view", "wap2_userguessbook", "class", "wap_friends", "wap_clan_list", "wap_clan_user", "user_lock", "wap_message"}
	for _, table := range names {
		witness, err := nativeUserInfoSchema(table)
		if err != nil {
			t.Fatal(table, err)
		}
		if witness.Type == "VIEW" {
			if nativeMemberCapturedTableDDLMatches(table, "CREATE TABLE `"+table+"` (\n  `id` bigint\n) ENGINE=InnoDB") {
				t.Fatal("view metadata authorized a table witness", table)
			}
			continue
		}
		if !nativeMemberCapturedTableDDLMatches(table, witness.DDL) || !nativeMemberCapturedTableDDLMatches(table, strings.ReplaceAll(witness.DDL, "\n", "\r\n")) {
			t.Fatal("complete captured table DDL rejected", table)
		}
		changed := userVisitWriteAutoIncrement.ReplaceAllString(witness.DDL, "AUTO_INCREMENT=9999")
		if !nativeMemberCapturedTableDDLMatches(table, changed) {
			t.Fatal("existing allocator-only normalization rejected", table)
		}
	}
	ua, err := nativeUserInfoSchema("wap2_mobile_ua")
	if err != nil || ua.DDL != nativeMemberProfileViewUADDL {
		t.Fatal("independent full UA witnesses differ", err)
	}
	if nativeDefaultsSchemaColumns(ua.DDL) != nil || nativeAdminUserBulkDDLMatches(ua.DDL, ua.DDL) {
		t.Fatal("member repair widened the user-layout/admin guard")
	}
	if nativeMemberCapturedTableDDLMatches("arbitrary_table", ua.DDL) || nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", "") {
		t.Fatal("uncaptured or missing witness admitted")
	}
}

func TestNativeMemberCapturedTableDDLRejectsEveryNonAllocatorLineDrift(t *testing.T) {
	for _, table := range []string{"wap2_mobile_ua", "sys_wap_all_type", "wap2_visitzone", "fcount", "wap_clan_list", "wap_clan_user"} {
		witness, err := nativeUserInfoSchema(table)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(witness.DDL, "\n")
		for i := range lines {
			changed := append([]string(nil), lines...)
			changed[i] += " fixture unproven drift"
			if nativeMemberCapturedTableDDLMatches(table, strings.Join(changed, "\n")) {
				t.Fatal("nonallocator line drift admitted", table, i)
			}
		}
		for _, changed := range []string{
			strings.Replace(witness.DDL, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1),
			strings.Replace(witness.DDL, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
			strings.Replace(witness.DDL, "utf8mb4_bin", "utf8mb4_general_ci", 1),
			witness.DDL + "\n",
			strings.Join(lines[1:], "\n"),
		} {
			if changed == witness.DDL || nativeMemberCapturedTableDDLMatches(table, changed) {
				t.Fatal("full DDL drift was not exercised or was admitted", table)
			}
		}
	}
	ddl := nativeMemberProfileViewUADDL
	for _, changed := range []string{
		strings.Replace(ddl, "varchar(50)", "varchar(51)", 1),
		strings.Replace(ddl, "DEFAULT NULL", "DEFAULT 'changed'", 1),
		strings.Replace(ddl, "NOT NULL", "NULL", 1),
		strings.Replace(ddl, "PRIMARY KEY (`id`)", "PRIMARY KEY (`id`), KEY `unproven` (`siteid`)", 1),
		strings.Replace(ddl, "AUTO_INCREMENT=2168", "AUTO_INCREMENT=invalid", 1),
	} {
		if changed == ddl || nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", changed) {
			t.Fatal("UA column/key/default/allocator syntax drift admitted")
		}
	}
}

func TestNativeMemberCapturedTableReadGuardianKeepsActualFailureAndStopsBusinessRead(t *testing.T) {
	for _, scenario := range []string{"query", "name", "column", "options"} {
		t.Run(scenario, func(t *testing.T) {
			repo, mock := nativeUserInfoTestRepository(t)
			witness, err := nativeUserInfoSchema("wap2_visitzone")
			if err != nil {
				t.Fatal(err)
			}
			expectNativeAdminDirectBinding(mock)
			query := mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_visitzone`"))
			cause := errors.New("fixture actual SHOW failed")
			if scenario == "query" {
				query.WillReturnError(cause)
			} else {
				name, ddl := "wap2_visitzone", witness.DDL
				switch scenario {
				case "name":
					name = "unrelated_table"
				case "column":
					ddl = strings.Replace(ddl, "`id` bigint", "`id` int", 1)
				case "options":
					ddl = strings.Replace(ddl, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1)
				}
				query.WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(name, ddl))
			}
			count, err := repo.VisitZoneCount(context.Background(), 1001, 1002)
			if count != 0 || err == nil {
				t.Fatal("unqualified read reached business query", count, err)
			}
			if scenario == "query" {
				if !errors.Is(err, cause) {
					t.Fatal("actual SHOW cause was swallowed", err)
				}
			} else if !errors.Is(err, ErrNativeMemberUserInfo) {
				t.Fatal("full DDL/name rejection was bypassed", err)
			}
		})
	}
}
