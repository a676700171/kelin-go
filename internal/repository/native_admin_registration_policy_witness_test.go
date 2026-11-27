package repository

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

// NOTRUN. This is the complete SHOW CREATE cell, not a reconstructed schema.
// Its capture is pinned in HANDOFF.md; only line endings and allocator vary.
func TestNativeAdminRegistrationPolicyCapturedDDLFullBytesAndAllocator(t *testing.T) {
	data, err := os.ReadFile("testdata/native_admin_registration_policy_runtime_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	normalized := strings.Replace(ddl, "AUTO_INCREMENT=3 ", "AUTO_INCREMENT=0 ", 1)
	if digest := fmt.Sprintf("%X", sha256.Sum256([]byte(normalized))); digest != "6E34C80DBD803EFC0AC97339CC99ABA526BA7236BD88F5044749FFA4EB135C97" {
		t.Fatal("fixture no longer matches the complete captured DDL", digest)
	}
	for _, allocator := range []string{"", "AUTO_INCREMENT=1 ", "AUTO_INCREMENT=3 ", "AUTO_INCREMENT=201 ", "AUTO_INCREMENT=9223372036854775807 "} {
		candidate := strings.Replace(ddl, "AUTO_INCREMENT=3 ", allocator, 1)
		for _, ending := range []string{"\n", "\r\n"} {
			if !nativeDirectRegistrationPolicyDDLProven(strings.ReplaceAll(candidate, "\n", ending)) {
				t.Fatal("unchanged captured schema with legitimate allocator rejected", allocator, ending)
			}
		}
	}
	for _, change := range [][2]string{
		{"`id` bigint NOT NULL AUTO_INCREMENT", "`id` bigint unsigned NOT NULL AUTO_INCREMENT"},
		{"`siteid` bigint NOT NULL", "`siteid` bigint NOT NULL DEFAULT '0'"},
		{"`myorder` varchar(50) COLLATE utf8mb4_bin NOT NULL", "`myorder` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL"},
		{"`myorderid` bigint NOT NULL", "`myorderid` bigint unsigned NOT NULL"},
		{"`checkCode` varchar(20) COLLATE utf8mb4_bin NOT NULL", "`checkCode` varchar(20) COLLATE utf8mb4_general_ci NOT NULL"},
		{"`isClose` int NOT NULL DEFAULT '0'", "`isClose` int DEFAULT NULL"},
		{"`remark` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL", "`remark` varchar(200) COLLATE utf8mb4_bin NOT NULL DEFAULT ''"},
		{"`firstName` varchar(10) COLLATE utf8mb4_bin DEFAULT NULL", "`firstName` varchar(10) COLLATE utf8mb4_bin DEFAULT ''"},
		{"`HangBiaoShi` int DEFAULT NULL", "`HangBiaoShi` int DEFAULT '0'"},
		{"PRIMARY KEY (`id`)", "PRIMARY KEY (`id`,`siteid`)"},
		{"KEY `PK_sms_siteid` (`siteid`)", "UNIQUE KEY `PK_sms_siteid` (`siteid`)"},
		{"KEY `PK_sms_siteid` (`siteid`)", "KEY `PK_sms_siteid` (`siteid`,`id`)"},
		{"KEY `PK_sms_siteid` (`siteid`)", "KEY `different_name` (`siteid`)"},
		{"KEY `PK_sms_siteid` (`siteid`)", "KEY `PK_sms_siteid` (`siteid`) INVISIBLE"},
		{"ENGINE=InnoDB", "ENGINE=MyISAM"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"AUTO_INCREMENT=3 ", "AUTO_INCREMENT=-3 "},
		{"AUTO_INCREMENT=3 ", "AUTO_INCREMENT=3 AUTO_INCREMENT=4 "},
		{"CREATE TABLE", "CREATE TEMPORARY TABLE"},
	} {
		candidate := strings.Replace(ddl, change[0], change[1], 1)
		if candidate == ddl || nativeDirectRegistrationPolicyDDLProven(candidate) {
			t.Fatal("unwitnessed field/default/index/engine profile admitted", change[0])
		}
	}
	for _, suffix := range []string{"\n", " COMMENT='unwitnessed'", ";", " PARTITION BY HASH (`siteid`) PARTITIONS 2"} {
		if nativeDirectRegistrationPolicyDDLProven(ddl + suffix) {
			t.Fatal("unwitnessed trailing bytes admitted", suffix)
		}
	}
}
