package repository

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

var runtimeBBS37CharsetColumns = [][2]string{
	{"book_title", "varchar(200)"}, {"book_author", "varchar(50)"}, {"book_pub", "varchar(50)"},
	{"book_content", "longtext"}, {"whylock", "longtext"}, {"freeRule", "longtext"}, {"book_img", "varchar(200)"},
}

func runtimeBBS37CharsetDDL(t *testing.T) string {
	t.Helper()
	ddl := onlineBBSViewSchema(t)
	for _, column := range runtimeBBS37CharsetColumns {
		prefix := "\n  `" + column[0] + "` " + column[1]
		before := prefix + " COLLATE utf8mb4_bin"
		if strings.Count(ddl, before) != 1 {
			t.Fatal("original witnessed text declaration changed", column[0])
		}
		ddl = strings.Replace(ddl, before, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1)
	}
	// The private 2026-11-18 UTF-8 SHOW CREATE differs only by these seven
	// spellings. Reconstruct it from the existing fixture and pin its REAL hash.
	if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != "C0A18EE255C1E8D99FE2EC6B485C1338F5119AE075CF4D93DE16DE5996A6AF46" {
		t.Fatal("runtime reconstruction differs from the actual private DDL capture")
	}
	return ddl
}

func TestOnlineBBSViewRuntimeCharsetSpelling(t *testing.T) {
	ddl := runtimeBBS37CharsetDDL(t)
	if !onlineBBSViewDDLProven(ddl) {
		t.Fatal("actual semantically identical runtime spelling rejected")
	}
	for _, column := range runtimeBBS37CharsetColumns {
		prefix := "\n  `" + column[0] + "` " + column[1]
		mixed := strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
		if mixed == ddl || !onlineBBSViewDDLProven(mixed) {
			t.Fatal("one witnessed redundant charset spelling rejected", column[0])
		}
	}
	for _, next := range []string{"1", "575", "9223372036854775807"} {
		if !onlineBBSViewDDLProven(strings.Replace(ddl, "AUTO_INCREMENT=574", "AUTO_INCREMENT="+next, 1)) {
			t.Fatal("legitimate runtime next-identity change rejected", next)
		}
	}
	if !onlineBBSViewDDLProven(strings.Replace(ddl, " AUTO_INCREMENT=574", "", 1)) {
		t.Fatal("initial runtime identity omission rejected")
	}
}

func TestNativeForumDetailRuntimeCharsetConstructorProfile(t *testing.T) {
	ddl := runtimeBBS37CharsetDDL(t)
	columns, err := nativeForumDetailDDL(ddl)
	want := append(slices.Clone(nativeForumDetailColumns), nativeForumDetailExtendedColumns...)
	if err != nil || len(columns) != 37 || !slices.Equal(columns, want) {
		t.Fatalf("actual reply startup detail profile unavailable: columns=%v err=%v", columns, err)
	}
	if wapBBSXiNuHanDDLProven(ddl) {
		t.Fatal("old shared 33-column writer was widened")
	}
	for _, command := range []wapBBSXiNuHanCommand{
		{Column: "book_click", Operator: "-"}, {Column: "book_good", Operator: "+"}, {Column: "book_top", Operator: "+"},
	} {
		if wapBBSXiNuHanCommandDDLProven(command)(ddl) {
			t.Fatal("unrelated legacy writer command was widened", command.Column, command.Operator)
		}
	}
	if !wapBBSXiNuHanCommandDDLProven(wapBBSXiNuHanCommand{Column: "book_click", Operator: "+"})(ddl) {
		t.Fatal("original admitted signed view increment rejected")
	}
}

func TestOnlineBBSViewRuntimeCharsetSemanticDriftRejected(t *testing.T) {
	ddl := runtimeBBS37CharsetDDL(t)
	mutations := [][2]string{
		{"CREATE TABLE `wap_bbs`", "CREATE TABLE `other`"},
		{"`book_img` varchar(200)", "`book_img` varchar(201)"},
		{"`book_title` varchar(200) CHARACTER SET utf8mb4", "`book_title` varchar(200) CHARACTER SET latin1"},
		{"`freeRule` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", "`freeRule` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci"},
		{"`book_click` bigint DEFAULT '0'", "`book_click` bigint unsigned DEFAULT '0'"},
		{"`book_click` bigint DEFAULT '0'", "`book_click` bigint NOT NULL DEFAULT '0'"},
		{"`book_click` bigint DEFAULT '0'", "`book_click` bigint DEFAULT '1'"},
		{"`myGetMoney` bigint NOT NULL DEFAULT '0'", "`myGetMoney` bigint NOT NULL DEFAULT '1'"},
		{"UNIQUE KEY `PK_id`", "KEY `PK_id`"},
		{"(`userid`,`book_classid`)", "(`book_classid`,`userid`)"},
		{"  `MarkSixWin` int DEFAULT NULL,\n", ""},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", "CHARACTER SET utf8mb4 CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"},
	}
	for _, mutation := range mutations {
		changed := strings.Replace(ddl, mutation[0], mutation[1], 1)
		if changed == ddl {
			t.Fatal("negative runtime fixture did not mutate", mutation[0])
		}
		if onlineBBSViewDDLProven(changed) {
			t.Fatal("non-formatting runtime schema drift accepted", mutation[0])
		}
		if _, err := nativeForumDetailDDL(changed); !errors.Is(err, ErrNativeForumDetail) {
			t.Fatal("runtime constructor metadata gate ignored semantic drift", mutation[0], err)
		}
	}
	if onlineBBSViewDDLProven(ddl+"\n") || onlineBBSViewDDLProven("") {
		t.Fatal("non-witnessed runtime DDL accepted")
	}
}
