package repository

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWapIndexEditExistingClassUpdateDDLQualifiedOnly(t *testing.T) {
	for _, ddl := range []string{toGroupViewQueryDDL(t, "class"), groupViewCapturedClassDDL,
		strings.ReplaceAll(groupViewCapturedClassDDL, " COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")} {
		if !wapIndexEditExistingClassUpdateDDLProven(ddl) {
			t.Fatal("known existing-row update metadata rejected")
		}
	}
	if wapIndexEditClassDDLProven(groupViewCapturedClassDDL) {
		t.Fatal("global unrelated/insert-capable class metadata policy broadened")
	}
	for i, mutation := range [][2]string{
		{"`position` varchar(50)", "`position` varchar(49)"},
		{"`rank` bigint", "`rank` int"},
		{"PRIMARY KEY (`classid`)", "KEY (`classid`)"},
		{"KEY `pk_userid` (`userid`)", "KEY `pk_userid` (`childid`)"},
		{"COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci"},
		{"`classname` varchar(50) COLLATE utf8mb4_bin NOT NULL", "`classname` varchar(50) COLLATE utf8mb4_bin"},
		{"`total` bigint NOT NULL DEFAULT '0'", "`total` bigint NOT NULL DEFAULT '1'"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPRESSED"},
	} {
		mutated := strings.Replace(groupViewCapturedClassDDL, mutation[0], mutation[1], 1)
		if mutated == groupViewCapturedClassDDL || wapIndexEditExistingClassUpdateDDLProven(mutated) {
			t.Fatalf("unqualified existing-row update schema mutation accepted: index=%d", i)
		}
	}
}

func TestWapIndexEditExistingClassUpdatePlansAreExactNonInsertAssignments(t *testing.T) {
	order, err := ParseWapIndexEditOrderPlan(legacy.TextFromString("saved"), 1,
		legacy.TextFromString("update [class] set rank=20 where userid=1000 and classid=7"))
	if err != nil || order.Query != "UPDATE `class` SET `rank`=? WHERE `userid`=? AND `classid`=?" ||
		order.Rank != 20 || order.SiteID != 1000 || order.ClassID != 7 {
		t.Fatal("order changed from its exact existing-row assignment")
	}
	command := auth.BuildWapIndexEditPositionCommand(legacy.TextFromString("saved"), 1000, 7, legacy.TextFromString("left"))
	position, err := ParseWapIndexEditPositionPlan(command)
	if err != nil || position.Table != "class" || !position.HasClassID || position.ClassID != 7 ||
		position.Query != "UPDATE `class` SET `position`=? WHERE `userid`=? AND `classid`=?" {
		t.Fatal("class position changed from its exact existing-row assignment")
	}
	for _, foreign := range []string{"insert into [class] (rank) values (20)", "update [class] set creatdate=20 where userid=1000 and classid=7"} {
		if _, err := ParseWapIndexEditOrderPlan(legacy.TextFromString("saved"), 1, legacy.TextFromString(foreign)); err == nil {
			t.Fatal("order update admitted an INSERT or different SET column")
		}
		changed := command
		changed.SQL = legacy.TextFromString(foreign)
		if _, err := ParseWapIndexEditPositionPlan(changed); err == nil {
			t.Fatal("position update admitted an INSERT or different SET column")
		}
	}
	root, err := ParseWapIndexEditPositionPlan(auth.BuildWapIndexEditPositionCommand(legacy.TextFromString("saved"), 1000, 0, legacy.TextFromString("left")))
	if err != nil || root.Table != "user" || root.Query != "UPDATE `user` SET `siteposition`=? WHERE `userid`=?" {
		t.Fatal("root position branch changed into a class update")
	}
}

func TestWapIndexEditExistingClassUpdateGuardRetainsTriggerAbsence(t *testing.T) {
	for _, triggers := range []int{0, 1} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal("fixture DB unavailable")
		}
		ctx := context.Background()
		conn, err := db.Conn(ctx)
		if err != nil {
			db.Close()
			t.Fatal("fixture connection unavailable")
		}
		mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()")).
			WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).
				AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned_mock", "NONE"))
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `class`")).
			WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("class", groupViewCapturedClassDDL))
		mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).
			WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT TRIGGER ON `owned_mock`.* TO 'fixture'@'localhost'"))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='class'")).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(triggers))
		err = guardWapIndexEditWrite(ctx, conn, "class", wapIndexEditExistingClassUpdateDDLProven)
		if (err == nil) != (triggers == 0) {
			conn.Close()
			db.Close()
			t.Fatal("existing-row metadata qualification bypassed trigger guard")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			conn.Close()
			db.Close()
			t.Fatal("fixture guard sequence changed")
		}
		conn.Close()
		db.Close()
	}
}
