package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// Exact captured metadata, normalized to LF only for source embedding.
const groupViewCapturedClassDDL = "CREATE TABLE `class` (\n" +
	"  `classid` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `childid` bigint DEFAULT '0',\n" +
	"  `userid` bigint NOT NULL DEFAULT '0',\n" +
	"  `classname` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `typeid` int DEFAULT '0',\n" +
	"  `position` varchar(50) COLLATE utf8mb4_bin DEFAULT 'left',\n" +
	"  `smallimg` longtext COLLATE utf8mb4_bin,\n" +
	"  `siteimg` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `sitelist` int DEFAULT '1',\n" +
	"  `siterowremark` longtext COLLATE utf8mb4_bin,\n" +
	"  `sitedowntip` longtext COLLATE utf8mb4_bin,\n" +
	"  `hits` bigint DEFAULT '0',\n" +
	"  `articlenum` int DEFAULT '0',\n" +
	"  `adminusername` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `introduce` longtext COLLATE utf8mb4_bin,\n" +
	"  `rank` bigint DEFAULT '0',\n" +
	"  `creatdate` datetime DEFAULT NULL,\n" +
	"  `ismodel` smallint DEFAULT '0',\n" +
	"  `ishidden` smallint DEFAULT '0',\n" +
	"  `password` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `needMoney` varchar(10) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `subMoney` varchar(10) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `allowUser` varchar(500) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `topicID` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `bbsFace` longtext COLLATE utf8mb4_bin,\n" +
	"  `bbsType` longtext COLLATE utf8mb4_bin,\n" +
	"  `total` bigint NOT NULL DEFAULT '0',\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  `isCheck` int NOT NULL DEFAULT '0',\n" +
	"  PRIMARY KEY (`classid`),\n" +
	"  KEY `pk_userid` (`userid`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=927 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

const groupViewCapturedSystypeDDL = "CREATE TABLE `systype` (\n" +
	"  `typeid` int NOT NULL AUTO_INCREMENT,\n" +
	"  `typename` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `typepath` varchar(1000) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `type` smallint DEFAULT '0',\n" +
	"  `remark` varchar(1000) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `createuserid` bigint DEFAULT '0',\n" +
	"  `createdate` datetime DEFAULT NULL,\n" +
	"  `rank` int DEFAULT '0',\n" +
	"  `version` smallint DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`typeid`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=145 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func TestGroupViewReadDDLAcceptsOriginalCapturedAndCharsetSynonym(t *testing.T) {
	for _, table := range []struct {
		name, captured, capturedSHA string
		proven func(string) bool
	}{
		{"class", groupViewCapturedClassDDL, "79C52065E7468A704DD42E579DD98C815A8D086D7F7A3D38305F958C1921B175", toGroupViewClassReadDDLProven},
		{"systype", groupViewCapturedSystypeDDL, "731D3EE5D82CC2774DB19A2B73370D719EF77B83E6F0D37EAAB78DBB20F30A12", toGroupViewSystypeDDLProven},
	} {
		t.Run(table.name, func(t *testing.T) {
			hash := sha256.Sum256([]byte(strings.ReplaceAll(table.captured, "\n", "\r\n")))
			if strings.ToUpper(hex.EncodeToString(hash[:])) != table.capturedSHA {
				t.Fatal("embedded exact captured metadata provenance changed")
			}
			for _, ddl := range []string{toGroupViewQueryDDL(t, table.name), table.captured,
				strings.ReplaceAll(table.captured, " COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")} {
				if !table.proven(ddl) {
					t.Fatal("qualified original/captured/charset-equivalent read DDL rejected")
				}
			}
		})
	}
}

func TestGroupViewReadDDLRejectsOtherColumnKeyDefaultAndRowFormatChanges(t *testing.T) {
	for _, table := range []struct {
		name, ddl string
		proven func(string) bool
		changes [][2]string
	}{
		{"class", groupViewCapturedClassDDL, toGroupViewClassReadDDLProven, [][2]string{
			{"`allowUser` varchar(500)", "`allowUser` varchar(499)"},
			{"`classid` bigint NOT NULL", "`classid` int NOT NULL"},
			{"`classname` varchar(50) COLLATE utf8mb4_bin NOT NULL", "`classname` varchar(50) COLLATE utf8mb4_bin"},
			{"COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci"},
			{"PRIMARY KEY (`classid`)", "KEY (`classid`)"},
			{"KEY `pk_userid` (`userid`)", "KEY `pk_userid` (`childid`)"},
			{"`total` bigint NOT NULL DEFAULT '0'", "`total` bigint NOT NULL DEFAULT '1'"},
			{"`creatdate` datetime DEFAULT NULL", "`creatdate` datetime DEFAULT '2000-01-01 00:00:00'"},
			{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPRESSED"},
		}},
		{"systype", groupViewCapturedSystypeDDL, toGroupViewSystypeDDLProven, [][2]string{
			{"`typename` varchar(50)", "`typename` varchar(49)"},
			{"`typeid` int NOT NULL", "`typeid` bigint NOT NULL"},
			{"`typename` varchar(50) COLLATE utf8mb4_bin NOT NULL", "`typename` varchar(50) COLLATE utf8mb4_bin"},
			{"COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci"},
			{"PRIMARY KEY (`typeid`)", "KEY (`typeid`)"},
			{"`createuserid` bigint DEFAULT '0'", "`createuserid` bigint DEFAULT '1'"},
			{"`createdate` datetime DEFAULT NULL", "`createdate` datetime DEFAULT '2000-01-01 00:00:00'"},
			{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPRESSED"},
		}},
	} {
		t.Run(table.name, func(t *testing.T) {
			for i, change := range table.changes {
				mutated := strings.Replace(table.ddl, change[0], change[1], 1)
				if mutated == table.ddl || table.proven(mutated) {
					t.Fatalf("unqualified semantic/physical mutation accepted: index=%d", i)
				}
			}
		})
	}
}

func TestGroupViewReadDDLDoesNotChangeGlobalClassWriteGuard(t *testing.T) {
	if !wapIndexEditClassDDLProven(toGroupViewQueryDDL(t, "class")) || wapIndexEditClassDDLProven(groupViewCapturedClassDDL) {
		t.Fatal("global write metadata policy was changed by read-only qualification")
	}
}
