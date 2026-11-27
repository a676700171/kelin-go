package repository

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPLinkReturnLatestClassUsesCapturedClassNotLinkSubquery(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	// Reuse independently witnessed class DDL, not an invented latest shape.
	ddl := linkReturnClassDDL(t)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `class`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("class", ddl))
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("classid").OfType("BIGINT", int64(0)).Nullable(false), sqlmock.NewColumn("smallimg").OfType("TEXT", "").Nullable(true))
	mock.ExpectQuery(regexp.QuoteMeta(wapLinkReturnLatestClassSQL)).WithArgs(int64(8)).WillReturnRows(rows.AddRow(int64(8), "a|b|c|d|e|1"))
	row, err := c.ReadWAPLinkReturnLatestClass(context.Background(), 8)
	if err != nil || row == nil || row.ID != 8 || row.SmallImage.String() != "a|b|c|d|e|1" || strings.Contains(wapLinkReturnLatestClassSQL, "wap_link") {
		t.Fatal("captured class SELECT/mapping differs", err)
	}
}

func TestWAPLinkReturnLatestClassRejectsMismatchedRowAndDuplicates(t *testing.T) {
	for _, kind := range []string{"identity", "duplicate", "null"} {
		t.Run(kind, func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			ddl := linkReturnClassDDL(t)
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `class`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("class", ddl))
			rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("classid").OfType("BIGINT", int64(0)).Nullable(false), sqlmock.NewColumn("smallimg").OfType("TEXT", "").Nullable(true))
			switch kind {
			case "identity":
				rows.AddRow(int64(9), "")
			case "duplicate":
				rows.AddRow(int64(8), "").AddRow(int64(8), "")
			case "null":
				rows.AddRow(nil, "")
			}
			mock.ExpectQuery(regexp.QuoteMeta(wapLinkReturnLatestClassSQL)).WithArgs(int64(8)).WillReturnRows(rows)
			if _, err := c.ReadWAPLinkReturnLatestClass(context.Background(), 8); err == nil {
				t.Fatal("unproven captured class accepted")
			}
		})
	}
}

func TestWAPLinkReturnLatestCounterEveryGETRetainsAutocommitPrefix(t *testing.T) {
	c, mock := userVisitWriteTestConnection(t)
	source := legacy.TextFromString("update wap_link set book_re=book_re+1,last_time=getdate() where id=73")
	plan, err := planLinkReturnWrite(source)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		expectLinkReturnWriteProfile(mock, "wap_link")
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("73").WillReturnResult(sqlmock.NewResult(0, 1))
		if got, err := c.ExecuteWAPLinkReturnQuery(context.Background(), source); err != nil || got != 1 {
			t.Fatal("unconditional per-GET counter changed", err)
		}
	}
	// There is no LINKBACK/session flag read and no transaction. This proves
	// real repository SQL wiring twice, not durable MySQL request acceptance.
}
