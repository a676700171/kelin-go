package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const linkReturnCounterSource = "update wap_link set book_re=book_re+1,last_time=getdate() where id="
const linkReturnClassSource = "select classid,smallimg from [class] where classid =(select top 1 book_classid from wap_link where id="

func expectLinkReturnWriteProfile(mock sqlmock.Sqlmock, table string, values ...driver.Value) {
	if len(values) == 0 {
		values = []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "2026-11-13 12:34:56.123456", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(67108864)}
	}
	mock.ExpectQuery(regexp.QuoteMeta(linkReturnSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "encoding", "results", "catalog", "roles", "packet"}).AddRow(values...))
	if table == "wap_link" {
		expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 0)
	}
}

func linkReturnClassDDL(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/wap_index_edit_class_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.ReplaceAll(strings.TrimSpace(string(b)), "\r\n", "\n")
	if !wapIndexEditClassDDLProven(ddl) {
		t.Fatal("existing class DDL fixture not proven")
	}
	return ddl
}

func expectLinkReturnClassDDL(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	for _, v := range []struct{ name, ddl string }{{"wap_link", linkAddDDL}, {"class", linkReturnClassDDL(t)}} {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + v.name + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(v.name, v.ddl))
	}
}

func TestWAPLinkReturnQueryIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("counter-id-only-server-datetime", func(t *testing.T) {
		for _, raw := range []string{"7", "+0007", "-0", "9223372036854775807"} {
			plan, err := planLinkReturnWrite(x(linkReturnCounterSource + raw))
			if err != nil || plan.table != "wap_link" || len(plan.args) != 1 || strings.Contains(plan.query, "userid") || !strings.Contains(plan.query, "CAST(`book_re` AS DECIMAL(38,0))+1") || !strings.Contains(plan.query, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")) {
				t.Fatal("original counter shape changed", raw, plan, err)
			}
		}
	})
	t.Run("full-flag-cp936-and-raw-numbers", func(t *testing.T) {
		old := "\u4e2d\u6587\U0001f600'LINKBACK007,LINKBACK7,"
		raw := "update [fcount] set SubMoneyFlag='" + strings.ReplaceAll(old, "'", "''") + "' where fip='ABcd::01 ' and fuserid=+001000 and userid=-0"
		plan, err := planLinkReturnWrite(x(raw))
		want, textErr := legacy.ClassSQLText(x(old), 0)
		if err != nil || textErr != nil || plan.table != "fcount" || !reflect.DeepEqual(plan.args, []any{want, "1000", "0", "abcd::01"}) || !strings.Contains(plan.query, "JSON_EXTRACT") {
			t.Fatal("flag value/predicate changed", plan, err, textErr)
		}
		if _, err := planWAPVisitWrite(x(raw)); err == nil {
			t.Fatal("old Visit parser was widened")
		}
	})
	t.Run("unproven-expression-batch-and-verb", func(t *testing.T) {
		for _, raw := range []string{linkReturnCounterSource + "1+2", linkReturnCounterSource + "9223372036854775808", linkReturnCounterSource + "7 and userid=1000", "update wap_link set book_re=book_re+2,last_time=getdate() where id=7", "delete from wap_link", "update fcount set SubMoneyFlag='x' where fip='127.0.0.1' and fuserid=1000 and userid=1", "update fcount set SubMoneyFlag=N'x' where fip='127.0.0.1' and fuserid=1000 and userid=0"} {
			if _, err := planLinkReturnWrite(x(raw)); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal("unproven write accepted", raw, err)
			}
		}
		for _, raw := range []string{"7;select 1", "7)+1", "1e2", "'7'"} {
			if _, err := planLinkReturnClass(1, x(linkReturnClassSource+raw+")")); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal("unproven SELECT accepted", raw, err)
			}
		}
	})
	t.Run("open-before-parse-and-null-pool", func(t *testing.T) {
		c := &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t)}
		if _, err := c.ExecuteWAPLinkReturnQuery(context.Background(), x("malformed")); err != userVisitReadOpenFailure {
			t.Fatal("write parse outranked Open", err)
		}
		if _, err := c.QueryWAPLinkReturnClass(context.Background(), 99, x("malformed")); err != userVisitReadOpenFailure {
			t.Fatal("SELECT parse outranked Open", err)
		}
		if _, err := (*WAPBLLConnection)(nil).ExecuteWAPLinkReturnQuery(context.Background(), nil); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("missing write pool fabricated success", err)
		}
		if _, err := (*WAPBLLConnection)(nil).QueryWAPLinkReturnClass(context.Background(), 1, nil); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("missing read pool fabricated success", err)
		}
	})
	t.Run("independent-write-and-count-boundaries", func(t *testing.T) {
		for _, count := range []int64{0, 1, math.MaxInt32, math.MaxInt32 + 1} {
			c, mock := userVisitReadTestConnection(t)
			c.userVisitWriteFoundRows = true
			plan, _ := planLinkReturnWrite(x(linkReturnCounterSource + "7"))
			expectLinkReturnWriteProfile(mock, "wap_link")
			mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("7").WillReturnResult(sqlmock.NewResult(0, count))
			n, err := c.ExecuteWAPLinkReturnQuery(context.Background(), x(linkReturnCounterSource+"7"))
			if count <= math.MaxInt32 && (err != nil || n != count) || count > math.MaxInt32 && !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal("matched Int32 count changed", n, count, err)
			}
		}
		// No Begin/Commit/Rollback expectations: a successful first statement
		// stays successful when the next independent command fails to prepare.
		c, mock := userVisitReadTestConnection(t)
		c.userVisitWriteFoundRows = true
		plan, _ := planLinkReturnWrite(x(linkReturnCounterSource + "7"))
		expectLinkReturnWriteProfile(mock, "wap_link")
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("7").WillReturnResult(sqlmock.NewResult(0, 1))
		if n, err := c.ExecuteWAPLinkReturnQuery(context.Background(), x(linkReturnCounterSource+"7")); err != nil || n != 1 {
			t.Fatal("first independent UPDATE failed", n, err)
		}
		if _, err := c.ExecuteWAPLinkReturnQuery(context.Background(), x("unsupported second command")); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("second error swallowed", err)
		}
	})
	t.Run("write-profile-and-native-error", func(t *testing.T) {
		c, _ := userVisitReadTestConnection(t)
		if _, err := c.ExecuteWAPLinkReturnQuery(context.Background(), x(linkReturnCounterSource+"7")); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("unproven connector accepted", err)
		}
		c, mock := userVisitReadTestConnection(t)
		c.userVisitWriteFoundRows = true
		expectLinkReturnWriteProfile(mock, "", "STRICT_TRANS_TABLES", "+00:00", int64(1), "2026-11-13", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(67108864))
		if _, err := c.ExecuteWAPLinkReturnQuery(context.Background(), x(linkReturnCounterSource+"7")); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("wrong timezone accepted", err)
		}
		c, mock = userVisitReadTestConnection(t)
		c.userVisitWriteFoundRows = true
		plan, _ := planLinkReturnWrite(x(linkReturnCounterSource + "7"))
		expectLinkReturnWriteProfile(mock, "wap_link")
		failure := &mysql.MySQLError{Number: 1264, Message: "counter native overflow"}
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("7").WillReturnError(failure)
		if _, err := c.ExecuteWAPLinkReturnQuery(context.Background(), x(linkReturnCounterSource+"7")); err != failure {
			t.Fatal("native error replaced with success", err)
		}
	})
	t.Run("class-typed-empty-null-and-text", func(t *testing.T) {
		for _, text := range []any{nil, "", "a|b|c|d|e|1"} {
			c, mock := userVisitReadTestConnection(t)
			expectLinkReturnClassDDL(t, mock)
			rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("classid").OfType("BIGINT", int64(0)).Nullable(false), sqlmock.NewColumn("smallimg").OfType("TEXT", "").Nullable(true)).AddRow(int64(42), text)
			mock.ExpectQuery(regexp.QuoteMeta(linkReturnClassSQL)).WithArgs("7").WillReturnRows(rows).RowsWillBeClosed()
			data, err := c.QueryWAPLinkReturnClass(context.Background(), 1, x(linkReturnClassSource+"+0007)"))
			if err != nil || data == nil || len(data.Tables.Values[0].Rows.Values) != 1 {
				t.Fatal("class result missing", data, err)
			}
			cells := data.Tables.Values[0].Rows.Values[0].Cells
			if cells["classid"].(*auth.WAPCountInt64).Value != 42 {
				t.Fatal("class id box changed", cells)
			}
			if text == nil {
				if _, ok := cells["smallimg"].(*auth.WAPCountDBNull); !ok {
					t.Fatal("NULL became empty string", cells)
				}
			} else if cells["smallimg"].(*auth.WAPCountString).Value.String() != text {
				t.Fatal("smallimg text changed", cells)
			}
		}
		c, mock := userVisitReadTestConnection(t)
		expectLinkReturnClassDDL(t, mock)
		mock.ExpectQuery(regexp.QuoteMeta(linkReturnClassSQL)).WithArgs("0").WillReturnRows(sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("classid").OfType("BIGINT", int64(0)).Nullable(false), sqlmock.NewColumn("smallimg").OfType("TEXT", "").Nullable(true))).RowsWillBeClosed()
		data, err := c.QueryWAPLinkReturnClass(context.Background(), 1, x(linkReturnClassSource+"0)"))
		if err != nil || data == nil || len(data.Tables.Values[0].Rows.Values) != 0 {
			t.Fatal("typed empty table changed", data, err)
		}
	})
	t.Run("class-ddl-type-row-and-close-failures", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", strings.Replace(linkAddDDL, "UNIQUE KEY", "KEY", 1)))
		if _, err := c.QueryWAPLinkReturnClass(context.Background(), 1, x(linkReturnClassSource+"7)")); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("unordered duplicate schema accepted", err)
		}
		for _, mode := range []string{"wrongtype", "duplicate", "close"} {
			c, mock := userVisitReadTestConnection(t)
			expectLinkReturnClassDDL(t, mock)
			kind := "BIGINT"
			if mode == "wrongtype" {
				kind = "INT"
			}
			rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("classid").OfType(kind, int64(0)).Nullable(false), sqlmock.NewColumn("smallimg").OfType("TEXT", "").Nullable(true)).AddRow(int64(42), nil)
			if mode == "duplicate" {
				rows.AddRow(int64(43), "")
			}
			failure := fmt.Errorf("controlled result disposal error")
			if mode == "close" {
				rows.CloseError(failure).RowError(0, failure)
			}
			mock.ExpectQuery(regexp.QuoteMeta(linkReturnClassSQL)).WithArgs("7").WillReturnRows(rows).RowsWillBeClosed()
			if _, err := c.QueryWAPLinkReturnClass(context.Background(), 1, x(linkReturnClassSource+"7)")); err == nil {
				t.Fatal("unproven class result accepted", mode)
			}
		}
	})
}
