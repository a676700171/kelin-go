package repository

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestNativeGroupBuyCompleteActualOrderDDLAndAllDrift(t *testing.T) {
	if fmt.Sprintf("%X", sha256.Sum256([]byte(nativeGroupBuyOrderDDL))) != nativeGroupBuyOrderCaptureSHA {
		t.Fatal("original complete raw capture changed")
	}
	if !nativeGroupBuyOrderDDLMatches(nativeGroupBuyOrderDDL) || !nativeGroupBuyOrderDDLMatches(strings.ReplaceAll(nativeGroupBuyOrderDDL, "\n", "\r\n")) || !nativeGroupBuyOrderDDLMatches(strings.Replace(nativeGroupBuyOrderDDL, "AUTO_INCREMENT=4 ", "AUTO_INCREMENT=999999 ", 1)) {
		t.Fatal("complete capture/allocator rejected")
	}
	for _, bad := range []string{
		wapBookViewPurchaseOrderMappedDDL,
		strings.Replace(nativeGroupBuyOrderDDL, "`Amount` decimal(19,4)", "`Amount` decimal(19,2)", 1),
		strings.Replace(nativeGroupBuyOrderDDL, "`IP` varchar(50)", "`IP` varchar(200)", 1),
		strings.Replace(nativeGroupBuyOrderDDL, "`leftmoney` decimal(19,4) DEFAULT NULL", "`leftmoney` decimal(19,4) NOT NULL", 1),
		strings.Replace(nativeGroupBuyOrderDDL, "`opera_userid` bigint DEFAULT '0'", "`opera_userid` bigint DEFAULT NULL", 1),
		strings.Replace(nativeGroupBuyOrderDDL, "`addtime` datetime(3) NOT NULL", "`addtime` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)", 1),
		strings.Replace(nativeGroupBuyOrderDDL, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci", 1),
		strings.Replace(nativeGroupBuyOrderDDL, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
		strings.Replace(nativeGroupBuyOrderDDL, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
		strings.Replace(nativeGroupBuyOrderDDL, "AUTO_INCREMENT=4", "AUTO_INCREMENT=4 AUTO_INCREMENT=5", 1),
		nativeGroupBuyOrderDDL + "\n",
	} {
		if nativeGroupBuyOrderDDLMatches(bad) {
			t.Fatal("full schema drift admitted", bad)
		}
	}
}

func TestNativeGroupBuyUserPlanRetainsPriceDateAndOwnerScope(t *testing.T) {
	source := "update [user] set RMB=RMB-14,sessiontimeout=102,endtime='2027/1/18 13:14:15'   where siteid=1000 and userid=1001"
	plan, err := nativeGroupBuyUpdatePlan(legacy.TextFromString(source), 1000, 1001)
	if err != nil || plan.insert || len(plan.args) != 6 || fmt.Sprint(plan.args[2]) != "102" || fmt.Sprint(plan.args[3]) != "2027-01-18 13:14:15" {
		t.Fatal(plan, err)
	}
	for _, bad := range []string{strings.Replace(source, "siteid=1000", "siteid=1002", 1), strings.Replace(source, "userid=1001", "userid=1002", 1), strings.Replace(source, "RMB=RMB-14", "RMB=RMB--14", 1), strings.Replace(source, "RMB=RMB-14", "RMB=RMB-0", 1), source + "; delete from [user]"} {
		if _, err := nativeGroupBuyUpdatePlan(legacy.TextFromString(bad), 1000, 1001); err == nil {
			t.Fatal("unscoped/invalid command admitted", bad)
		}
	}
	if !strings.Contains(nativeGroupBuyLogInsert, "INSERT INTO `chinabank_wap_order`") || !strings.Contains(nativeGroupBuyLogInsert, "NULL,CAST(`RMB` AS DECIMAL(19,4)),?,?,? FROM `user` WHERE `userid`=? AND `siteid`=?") || strings.Contains(nativeGroupBuyLogInsert, " VALUES") {
		t.Fatal("latest post-debit INSERT SELECT was replaced", nativeGroupBuyLogInsert)
	}
}

func TestNativeGroupBuyRuntimeOrderGuardRequiresFullDDLGrantAndNoEffects(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		badDDL, missingGrant, trigger bool
	}{{"valid", false, false, false}, {"drift", true, false, false}, {"read-only", false, true, false}, {"trigger", false, false, true}} {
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
			ddl := nativeGroupBuyOrderDDL
			if tc.badDDL {
				ddl = strings.Replace(ddl, "`IP` varchar(50)", "`IP` varchar(51)", 1)
			}
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `chinabank_wap_order`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("chinabank_wap_order", ddl))
			if !tc.badDDL {
				grant := "GRANT INSERT, TRIGGER ON `db_x`.`chinabank_wap_order` TO `actor`@`%`"
				if tc.missingGrant {
					grant = "GRANT SELECT ON `db_x`.`chinabank_wap_order` TO `actor`@`%`"
				}
				mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant))
				if !tc.missingGrant {
					mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"packet", "increment", "offset"}).AddRow(67108864, 1, 1))
					count := 0
					if tc.trigger {
						count = 1
					}
					mock.ExpectQuery("SELECT \\(SELECT COUNT").WithArgs("db_x", "chinabank_wap_order", "db_x", "chinabank_wap_order", "db_x", "chinabank_wap_order").WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(count))
				}
			}
			r := NativeGroupBuyRepository{}
			r.Pool.Binding.Schema = "db_x"
			err = r.guardGroupBuyOrder(context.Background(), conn)
			if (err == nil) != (tc.name == "valid") {
				t.Fatal(tc.name, err)
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeGroupBuyReadbackRejectsDuplicateOrChangedRows(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		rows := sqlmock.NewRows([]string{"RMB", "SessionTimeout", "endTime"}).AddRow("86.0000", 102, "2027-01-18 13:14:15")
		if duplicate {
			rows.AddRow("87.0000", 104, "2027-01-19 13:14:15")
		}
		mock.ExpectQuery("SELECT `RMB`,`SessionTimeout`").WithArgs(int64(1000), int64(1001)).WillReturnRows(rows)
		got, err := nativeGroupBuyReadUser(context.Background(), conn, 1000, 1001)
		if duplicate && err == nil || !duplicate && (err != nil || got == nil || got.RMB != "86.0000") {
			t.Fatal(got, err)
		}
		if err = mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		db.Close()
	}
}
