package repository

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkReturnCurrentClassFixture(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/wap_link_return_current_class_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.ReplaceAll(strings.TrimSpace(string(b)), "\r\n", "\n")
	if wapIndexEditDDLHash(ddl) != "67737880AB60C2ABFC36FF806C5B21FB4AA42AE7B3FC9C9C9DB774978BBED261" {
		t.Fatal("current class fixture differs from live SHOW CREATE")
	}
	return ddl
}

func TestWAPLinkReturnCurrentClassDDLIncrement(t *testing.T) {
	ddl := linkReturnCurrentClassFixture(t)
	clone := ddl
	for _, column := range []string{"classname", "position", "smallimg", "siteimg", "siterowremark", "sitedowntip", "adminusername", "introduce", "password", "needMoney", "subMoney", "allowUser", "topicID", "bbsFace", "bbsType"} {
		line := regexp.MustCompile("(\n  `" + column + "` [^\n]*?) COLLATE utf8mb4_bin")
		clone = line.ReplaceAllString(clone, "${1} CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	}
	for _, value := range []string{ddl, clone, strings.Replace(clone, " AUTO_INCREMENT=927", " AUTO_INCREMENT=1", 1), strings.Replace(clone, " AUTO_INCREMENT=927", "", 1)} {
		if !linkReturnClassDDLProven(value) || !linkReturnNativeDDL("class", value) {
			t.Fatal("new current class witness was not bound to Return/native", value)
		}
	}
}

func TestWAPLinkReturnCurrentClassDDLRejectsUnprovenIncrement(t *testing.T) {
	ddl := linkReturnCurrentClassFixture(t)
	for _, delta := range [][2]string{
		{"`creatdate` datetime DEFAULT NULL", "`creatdate` datetime DEFAULT '2000-01-01'"},
		{"`classid` bigint NOT NULL", "`classid` int NOT NULL"},
		{"`classid` bigint NOT NULL", "`classid` bigint"},
		{"PRIMARY KEY (`classid`)", "UNIQUE KEY (`classid`)"},
		{"`smallimg` longtext", "`smallimg` text"},
		{"`smallimg` longtext COLLATE utf8mb4_bin", "`smallimg` longtext CHARACTER SET latin1 COLLATE latin1_bin"},
		{"`smallimg` longtext COLLATE utf8mb4_bin", "`smallimg` longtext COLLATE utf8mb4_0900_ai_ci"},
		{"KEY `pk_userid` (`userid`)", "KEY `pk_userid` (`userid`),\n  KEY `extra` (`classid`)"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"  `childid` bigint DEFAULT '0',\n", ""},
		{"  `childid` bigint DEFAULT '0',\n  `userid` bigint NOT NULL DEFAULT '0',", "  `userid` bigint NOT NULL DEFAULT '0',\n  `childid` bigint DEFAULT '0',"},
		{"`HangBiaoShi` int DEFAULT NULL", "`HangBiaoShi` int CHARACTER SET utf8mb4 DEFAULT NULL"},
	} {
		changed := strings.Replace(ddl, delta[0], delta[1], 1)
		if changed == ddl || linkReturnClassDDLProven(changed) || linkReturnNativeDDL("class", changed) {
			t.Fatal("unwitnessed current class delta accepted", delta)
		}
	}
}

func TestWAPLinkReturnCurrentClassSelectBindingIncrement(t *testing.T) {
	ddl := linkReturnCurrentClassFixture(t)
	for _, accepted := range []bool{true, false} {
		c, mock := userVisitReadTestConnection(t)
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", linkAddDDL))
		current := ddl
		if !accepted {
			current = strings.Replace(ddl, "`smallimg` longtext", "`smallimg` text", 1)
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `class`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("class", current))
		if accepted {
			rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("classid").OfType("BIGINT", int64(0)).Nullable(false), sqlmock.NewColumn("smallimg").OfType("TEXT", "").Nullable(true)).AddRow(int64(927), "0|1|2|3|4|1")
			mock.ExpectQuery(regexp.QuoteMeta(linkReturnClassSQL)).WithArgs("17").WillReturnRows(rows).RowsWillBeClosed()
		}
		data, err := c.QueryWAPLinkReturnClass(context.Background(), 1, legacy.TextFromString(linkReturnClassSource+"17)"))
		if !accepted {
			if data != nil || !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal("current class metadata refusal reached SELECT", data, err)
			}
			continue
		}
		if err != nil || data == nil || len(data.Tables.Values[0].Rows.Values) != 1 {
			t.Fatal("current class SELECT binding failed", data, err)
		}
		cells := data.Tables.Values[0].Rows.Values[0].Cells
		id, idOK := cells["classid"].(*auth.WAPCountInt64)
		text, textOK := cells["smallimg"].(*auth.WAPCountString)
		if !idOK || !textOK || id.Value != 927 || text.Value.String() != "0|1|2|3|4|1" {
			t.Fatal("current class projection changed", cells)
		}
	}
}
