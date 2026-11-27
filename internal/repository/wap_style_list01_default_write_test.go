package repository

import (
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const styleList01OnlineDDLNew = "CREATE TABLE `wap2_style` (\n" +
	"  `ID` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `style_name` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `style` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `style_type` int NOT NULL DEFAULT '0',\n" +
	"  `style_color` varchar(7) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `rank` bigint NOT NULL DEFAULT '0',\n" +
	"  `create_user` bigint NOT NULL,\n" +
	"  `create_time` datetime(3) NOT NULL,\n" +
	"  `isSystem` bigint NOT NULL DEFAULT '0',\n" +
	"  `HangBiaoShi` bigint DEFAULT NULL,\n" +
	"  PRIMARY KEY (`ID`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=470 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func TestWAPCSSOnlineDefaultNewFullProfileAndAllocator(t *testing.T) {
	if !styleList01DefaultDDLProven(styleList01OnlineDDLNew) ||
		!styleList01DefaultDDLProven(strings.Replace(styleList01OnlineDDLNew, "AUTO_INCREMENT=470", "AUTO_INCREMENT=999", 1)) {
		t.Fatal("exact readonly online DDL or the legitimate allocator was rejected")
	}
	if wapIndexEditStyleDDLProven(styleList01OnlineDDLNew) {
		t.Fatal("shared layout/insert profile was widened")
	}
}

func TestWAPCSSOnlineDefaultNewRejectsUnprovedDDL(t *testing.T) {
	for _, change := range [][2]string{
		{"varchar(20)", "varchar(21)"},
		{"`style_type` int", "`style_type` bigint"},
		{"DEFAULT '0'", "DEFAULT '1'"},
		{"`create_time` datetime(3) NOT NULL", "`create_time` datetime(3) NULL"},
		{"PRIMARY KEY (`ID`)", "PRIMARY KEY (`ID`),\n  KEY `extra` (`siteid`)"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"CREATE TABLE `wap2_style`", "CREATE TABLE `user`"},
	} {
		if styleList01DefaultDDLProven(strings.Replace(styleList01OnlineDDLNew, change[0], change[1], 1)) {
			t.Fatalf("unproved full schema change accepted: %s", change[0])
		}
	}
}

func TestWAPCSSOnlineDefaultNewOnlyOriginalSiteCommands(t *testing.T) {
	calls := 0
	if err := auth.RunWapIndexEditStyle(legacy.TextFromString("saved"), 0, 1000, auth.WapIndexEditStyleSteps{
		Execute: func(command auth.WapIndexEditStyleCommand) (int, error) {
			plan, err := styleList01DefaultPlan(command)
			if err != nil || plan.ID != 0 || plan.SiteID != 1000 || !plan.HasSiteID || plan.Clear != (calls == 1) {
				t.Fatalf("site-scoped default command changed: %+v / %v", plan, err)
			}
			calls++
			return 0, nil
		},
	}); err != nil || calls != 2 {
		t.Fatalf("two independent calls changed: %d / %v", calls, err)
	}
	if err := auth.RunWapIndexEditStyle(legacy.TextFromString("saved"), 0, 0, auth.WapIndexEditStyleSteps{
		Execute: func(command auth.WapIndexEditStyleCommand) (int, error) {
			_, err := styleList01DefaultPlan(command)
			return 0, err
		},
	}); err == nil {
		t.Fatal("site CSS page admitted a system-wide command")
	}
}
