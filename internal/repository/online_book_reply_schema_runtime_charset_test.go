package repository

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func onlineReplyRuntimeCharsetDDL(t *testing.T) string {
	t.Helper()
	ddl := onlineReplySchema20261108(t, "wap_bbsre")
	for _, column := range []struct{ name, typ string }{
		{"devid", "varchar(255)"}, {"nickname", "varchar(100)"}, {"content", "longtext"},
	} {
		prefix := "\n  `" + column.name + "` " + column.typ
		from := prefix + " COLLATE utf8mb4_bin"
		if strings.Count(ddl, from) != 1 {
			t.Fatal("saved reply column prefix differs", column.name)
		}
		ddl = strings.Replace(ddl, from, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1)
	}
	ddl = userVisitWriteAutoIncrement.ReplaceAllString(ddl, "AUTO_INCREMENT=58")
	if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != "D4081E6B8E855D85AA820B82EB7CF1DE8ACB184B98F558FDE3BEA8D125ADA97E" {
		t.Fatal("reconstructed complete runtime reply DDL differs from captured UTF-8 evidence")
	}
	return ddl
}

func TestOnlineBookReplyRuntimeCharsetSpelling(t *testing.T) {
	actual := onlineReplyRuntimeCharsetDDL(t)
	if !onlineBookReplyInsertDDLProven("wap_bbsre", actual) || !bookReplyAddDDLProven(actual) || replyAddDDLProven(actual) {
		t.Fatal("captured online reply spelling rejected or legacy writer widened")
	}
	for mask := 0; mask < 8; mask++ {
		ddl := onlineReplySchema20261108(t, "wap_bbsre")
		for i, column := range []struct{ name, typ string }{
			{"devid", "varchar(255)"}, {"nickname", "varchar(100)"}, {"content", "longtext"},
		} {
			if mask&(1<<i) != 0 {
				prefix := "\n  `" + column.name + "` " + column.typ
				ddl = strings.Replace(ddl, prefix+" COLLATE utf8mb4_bin", prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1)
			}
		}
		if !bookReplyAddDDLProven(ddl) {
			t.Fatal("exact optional charset spelling rejected", mask)
		}
	}
	for _, allocator := range []string{"1", "777", "9223372036854775807"} {
		if !bookReplyAddDDLProven(userVisitWriteAutoIncrement.ReplaceAllString(actual, "AUTO_INCREMENT="+allocator)) {
			t.Fatal("existing identity-only normalization lost", allocator)
		}
	}
	without := userVisitWriteAutoIncrement.ReplaceAllString(actual, "")
	without = strings.Replace(without, "ENGINE=InnoDB  DEFAULT", "ENGINE=InnoDB DEFAULT", 1)
	if !bookReplyAddDDLProven(without) || !bookReplyAddDDLProven(replyAddMappedDDL) {
		t.Fatal("untouched allocator or old complete witness rejected")
	}
	if onlineBookReplyInsertDDLProven("wap_message", actual) || onlineBookReplyInsertDDLProven("", actual) {
		t.Fatal("reply table scope widened")
	}
	message := onlineReplySchema20261108(t, "wap_message")
	changed := strings.Replace(message, " COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1)
	if changed == message || onlineBookReplyInsertDDLProven("wap_message", changed) {
		t.Fatal("unrelated message charset normalization widened")
	}
}

func TestOnlineBookReplyRuntimeCharsetSemanticDriftRejected(t *testing.T) {
	actual := onlineReplyRuntimeCharsetDDL(t)
	mutations := []struct{ name, from, to string }{
		{"type", "`devid` varchar(255)", "`devid` varchar(256)"},
		{"integer", "`userid` bigint", "`userid` bigint unsigned"},
		{"default", "`userid` bigint DEFAULT '0'", "`userid` bigint DEFAULT '1'"},
		{"nullability", "`devid` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL", "`devid` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL"},
		{"charset", "`devid` varchar(255) CHARACTER SET utf8mb4", "`devid` varchar(255) CHARACTER SET utf8mb3"},
		{"collation", "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci"},
		{"clock", "`redate` datetime DEFAULT NULL", "`redate` datetime DEFAULT CURRENT_TIMESTAMP"},
		{"column_comment", "`content` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,", "`content` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'drift',"},
		{"unique_index", "UNIQUE KEY `PK_id`", "KEY `PK_id`"},
		{"index_order", "KEY `PK_wap_bbsre` (`devid`,`bookid`)", "KEY `PK_wap_bbsre` (`bookid`,`devid`)"},
		{"missing_index", "  KEY `PK_userid` (`userid`),\n", ""},
		{"column_order", "  `isCheck` bigint DEFAULT NULL,\n  `HangBiaoShi` int DEFAULT NULL,", "  `HangBiaoShi` int DEFAULT NULL,\n  `isCheck` bigint DEFAULT NULL,"},
		{"extra_column", "CREATE TABLE `wap_bbsre` (\n", "CREATE TABLE `wap_bbsre` (\n  `unexpected` bigint DEFAULT NULL,\n"},
		{"duplicate_prefix", "  `content` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,", "  `content` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,\n  `content` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,"},
		{"table", "CREATE TABLE `wap_bbsre`", "CREATE TABLE `wap_message`"},
		{"engine", "ENGINE=InnoDB", "ENGINE=MyISAM"},
		{"row_format", "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			changed := strings.Replace(actual, mutation.from, mutation.to, 1)
			if changed == actual || bookReplyAddDDLProven(changed) || onlineBookReplyInsertDDLProven("wap_bbsre", changed) {
				t.Fatal("full semantic/structural drift admitted", mutation.name)
			}
		})
	}
	for _, changed := range []string{actual + "\n", actual + "\n-- trailer", strings.ReplaceAll(actual, "\n", "\r\n")} {
		if bookReplyAddDDLProven(changed) {
			t.Fatal("exact complete DDL boundary widened")
		}
	}
}
