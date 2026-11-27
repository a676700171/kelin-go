package repository

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeGroupOrderFormalCharsetBothCompleteEvidenceHashes(t *testing.T) {
	if len(nativeGroupBuyOrderDDL) != 922 || len(nativeGroupBuyFormalOrderDDL) != 1098 ||
		fmt.Sprintf("%X", sha256.Sum256([]byte(nativeGroupBuyOrderDDL))) != nativeGroupBuyOrderCaptureSHA ||
		fmt.Sprintf("%X", sha256.Sum256([]byte(nativeGroupBuyFormalOrderDDL))) != nativeGroupBuyFormalOrderCaptureSHA {
		t.Fatal("original or formal complete raw DDL evidence changed")
	}
	derived := nativeGroupBuyOrderDDL
	for _, name := range []string{"orderID", "cardNO", "cardPwd", "FrpID", "Code", "CodeInfo", "opera_nickname", "IP"} {
		line := "  `" + name + "` varchar(50) COLLATE utf8mb4_bin"
		if strings.Count(derived, line) != 1 {
			t.Fatal("original complete field definition differs", name)
		}
		derived = strings.Replace(derived, line, "  `"+name+"` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1)
	}
	if derived != nativeGroupBuyFormalOrderDDL || strings.Count(nativeGroupBuyFormalOrderDDL, " CHARACTER SET utf8mb4 ") != 8 {
		t.Fatal("formal capture differs beyond the eight explicit redundant character sets")
	}
	for _, witness := range []string{nativeGroupBuyOrderDDL, nativeGroupBuyFormalOrderDDL} {
		if !nativeGroupBuyOrderDDLMatches(witness) || !nativeGroupBuyOrderDDLMatches(strings.ReplaceAll(witness, "\n", "\r\n")) ||
			!nativeGroupBuyOrderDDLMatches(strings.Replace(witness, "AUTO_INCREMENT=4 ", "AUTO_INCREMENT=999999 ", 1)) {
			t.Fatal("exact full witness or original CRLF/allocator rule rejected")
		}
	}
}

func TestNativeGroupOrderFormalCharsetWitnessIntegrityFailsClosedIndependently(t *testing.T) {
	original, formal := nativeGroupBuyOrderDDL, nativeGroupBuyFormalOrderDDL
	defer func() { nativeGroupBuyOrderDDL, nativeGroupBuyFormalOrderDDL = original, formal }()
	for _, which := range []string{"original", "formal"} {
		nativeGroupBuyOrderDDL, nativeGroupBuyFormalOrderDDL = original, formal
		if which == "original" {
			nativeGroupBuyOrderDDL += " "
		} else {
			nativeGroupBuyFormalOrderDDL += " "
		}
		if nativeGroupBuyOrderDDLMatches(original) || nativeGroupBuyOrderDDLMatches(formal) {
			t.Fatal("a corrupt full embedded witness bypassed its independent SHA", which)
		}
	}
}

func TestNativeGroupOrderFormalCharsetPartialVariantsAndColumnDriftRejected(t *testing.T) {
	for _, name := range []string{"orderID", "cardNO", "cardPwd", "FrpID", "Code", "CodeInfo", "opera_nickname", "IP"} {
		line := "  `" + name + "` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
		for _, replacement := range []string{
			"  `" + name + "` varchar(50) COLLATE utf8mb4_bin",
			"  `" + name + "` varchar(50) CHARACTER SET utf8 COLLATE utf8mb4_bin",
			"  `" + name + "` varchar(50) CHARACTER SET latin1 COLLATE utf8mb4_bin",
			"  `" + name + "` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci",
			"  `" + name + "` varchar(51) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin",
			line + " CHARACTER SET utf8mb4",
		} {
			bad := strings.Replace(nativeGroupBuyFormalOrderDDL, line, replacement, 1)
			if bad == nativeGroupBuyFormalOrderDDL || nativeGroupBuyOrderDDLMatches(bad) {
				t.Fatal("partial charset or complete column drift admitted", name, replacement)
			}
		}
	}
	for _, pair := range [][2]string{
		{"`Amount` decimal(19,4)", "`Amount` decimal(19,2)"},
		{"`leftmoney` decimal(19,4) DEFAULT NULL", "`leftmoney` decimal(19,4) NOT NULL"},
		{"`opera_userid` bigint DEFAULT '0'", "`opera_userid` bigint DEFAULT NULL"},
		{"`addtime` datetime(3) NOT NULL", "`addtime` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)"},
		{"`bankType` int NOT NULL DEFAULT '0'", "`bankType` int NOT NULL DEFAULT '-2'"},
		{"`HangBiaoShi` int DEFAULT NULL", "`HangBiaoShi` int NOT NULL"},
		{"PRIMARY KEY (`id`)", "PRIMARY KEY (`id`,`userid`)"},
		{"ENGINE=InnoDB", "ENGINE=MyISAM"},
		{"DEFAULT CHARSET=utf8mb4", "DEFAULT CHARSET=utf8"},
		{"COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"AUTO_INCREMENT=4", "AUTO_INCREMENT=4 AUTO_INCREMENT=5"},
	} {
		bad := strings.Replace(nativeGroupBuyFormalOrderDDL, pair[0], pair[1], 1)
		if bad == nativeGroupBuyFormalOrderDDL || nativeGroupBuyOrderDDLMatches(bad) {
			t.Fatal("noncharset schema drift admitted", pair)
		}
	}
	for _, bad := range []string{nativeGroupBuyFormalOrderDDL + "\n", nativeGroupBuyFormalOrderDDL + ";", strings.Replace(nativeGroupBuyFormalOrderDDL, "CREATE TABLE `chinabank_wap_order`", "CREATE TABLE `other_order`", 1)} {
		if nativeGroupBuyOrderDDLMatches(bad) {
			t.Fatal("extra record or wrong full table admitted")
		}
	}
}

func TestNativeGroupOrderFormalCharsetRuntimeGuardRetainsGrantAndEffectsChecks(t *testing.T) {
	for _, branch := range []string{"valid", "drift", "wrong-table", "missing-grant", "trigger-or-fk", "allocator-setting"} {
		t.Run(branch, func(t *testing.T) {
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
			name, ddl := "chinabank_wap_order", nativeGroupBuyFormalOrderDDL
			if branch == "drift" {
				ddl = strings.Replace(ddl, "`Amount` decimal(19,4)", "`Amount` decimal(19,2)", 1)
			}
			if branch == "wrong-table" {
				name = "other_order"
			}
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `chinabank_wap_order`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(name, ddl))
			if branch != "drift" && branch != "wrong-table" {
				grant := "GRANT INSERT, TRIGGER ON `db_x`.`chinabank_wap_order` TO `actor`@`%`"
				if branch == "missing-grant" {
					grant = "GRANT SELECT ON `db_x`.`chinabank_wap_order` TO `actor`@`%`"
				}
				mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant))
				if branch != "missing-grant" {
					increment := int64(1)
					if branch == "allocator-setting" {
						increment = 2
					}
					mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"packet", "increment", "offset"}).AddRow(int64(67108864), increment, int64(1)))
					if branch != "allocator-setting" {
						effects := int64(0)
						if branch == "trigger-or-fk" {
							effects = 1
						}
						mock.ExpectQuery("SELECT \\(SELECT COUNT").WithArgs("db_x", "chinabank_wap_order", "db_x", "chinabank_wap_order", "db_x", "chinabank_wap_order").WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(effects))
					}
				}
			}
			repo := NativeGroupBuyRepository{}
			repo.Pool.Binding.Schema = "db_x"
			err = repo.guardGroupBuyOrder(context.Background(), conn)
			if (err == nil) != (branch == "valid") {
				t.Fatal("formal full-DDL gate changed original guard semantics", branch, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
