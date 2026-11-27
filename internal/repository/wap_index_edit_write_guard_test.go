package repository

import (
	"os"
	"strings"
	"testing"
)

func TestWapIndexEditFullStyleDDLAdmission(t *testing.T) {
	data, err := os.ReadFile("testdata/wap_index_edit_style_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSuffix(string(data), "\n")
	if !wapIndexEditStyleDDLProven(ddl) || !wapIndexEditStyleDDLProven(strings.Replace(ddl, " AUTO_INCREMENT=209", " AUTO_INCREMENT=9223372036854775808", 1)) {
		t.Fatal("complete witnessed style DDL/allocator normalization differs")
	}
	cloned := strings.ReplaceAll(ddl, " COLLATE utf8mb4_bin NOT NULL", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL")
	if !wapIndexEditStyleDDLProven(cloned) || wapIndexEditStyleDDLProven(strings.Replace(cloned, "CHARACTER SET utf8mb4", "CHARACTER SET utf8", 1)) {
		t.Fatal("witnessed clone spelling/charset boundary differs")
	}
	for _, replacement := range [][2]string{
		{"`style_type` int NOT NULL", "`style_type` bigint NOT NULL"},
		{"`siteid` bigint NOT NULL", "`siteid` bigint DEFAULT NULL"},
		{"`isSystem` bigint NOT NULL", "`isSystem` bigint unsigned NOT NULL"},
		{"`HangBiaoShi` bigint DEFAULT NULL", "`HangBiaoShi` bigint NOT NULL"},
		{"ENGINE=InnoDB", "ENGINE=MyISAM"},
		{"DEFAULT CHARSET=utf8mb4", "DEFAULT CHARSET=utf8"},
		{"CREATE TABLE `wap2_style`", "CREATE TEMPORARY TABLE `wap2_style`"},
	} {
		if wapIndexEditStyleDDLProven(strings.Replace(ddl, replacement[0], replacement[1], 1)) {
			t.Fatal("non-witnessed full DDL accepted", replacement[0])
		}
	}
}

func TestWapIndexEditFullClassDDLAdmission(t *testing.T) {
	data, err := os.ReadFile("testdata/wap_index_edit_class_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSuffix(string(data), "\n")
	cloned := strings.ReplaceAll(ddl, " COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	// The table-level collation is not a column declaration.
	cloned = strings.Replace(cloned, "DEFAULT CHARSET=utf8mb4 CHARACTER SET utf8mb4 COLLATE", "DEFAULT CHARSET=utf8mb4 COLLATE", 1)
	if !wapIndexEditClassDDLProven(ddl) || !wapIndexEditClassDDLProven(cloned) || !wapIndexEditClassDDLProven(strings.Replace(ddl, " AUTO_INCREMENT=183", " AUTO_INCREMENT=9000004", 1)) {
		t.Fatal("complete class mapped/clone DDL admission differs")
	}
	for _, change := range [][2]string{
		{"`position` varchar(50)", "`position` varchar(51)"}, {"`rank` bigint", "`rank` bigint unsigned"},
		{"`isCheck` int NOT NULL", "`isCheck` int DEFAULT NULL"}, {"`userid` bigint NOT NULL", "`userid` bigint unsigned NOT NULL"},
		{"ENGINE=InnoDB", "ENGINE=MyISAM"}, {"KEY `pk_userid` (`userid`)", "KEY `pk_userid` (`childid`)"},
	} {
		if wapIndexEditClassDDLProven(strings.Replace(ddl, change[0], change[1], 1)) {
			t.Fatal("unwitnessed class DDL accepted", change[0])
		}
	}
}
