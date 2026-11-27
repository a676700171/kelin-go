package repository

import (
	"context"
	"database/sql/driver"
	"errors"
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

const linkClassConfigAllWriteFixtureValue = "1|2|3|0|title|0|before|after"
const linkClassConfigAllWriteFixtureSingle = "update [class] set smallimg='" + linkClassConfigAllWriteFixtureValue + "' where userid=1000 and classid=7"
const linkClassConfigAllWriteFixtureAll = "update [class] set smallimg='" + linkClassConfigAllWriteFixtureValue + "' where userid=1000 and typeid =(select top 1 typeid from [systype] where typepath='link/index.aspx')"

func linkClassConfigAllFixtureDDL(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(strings.TrimSpace(string(b)), "\r\n", "\n")
}

func expectLinkClassConfigAllSession(mock sqlmock.Sqlmock, values ...driver.Value) {
	if len(values) == 0 {
		values = []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(1 << 24)}
	}
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(values...))
}

func expectLinkClassConfigAllClassDDL(mock sqlmock.Sqlmock, ddl string) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `class`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("class", ddl))
}

func expectLinkClassConfigAllGrants(mock sqlmock.Sqlmock, grants string) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grants)).RowsWillBeClosed()
}

func expectLinkClassConfigAllTriggers(mock sqlmock.Sqlmock, count int) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='class'")).WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(count))
}

func expectLinkClassConfigAllProfile(t *testing.T, mock sqlmock.Sqlmock, all bool) {
	t.Helper()
	expectLinkClassConfigAllSession(mock)
	expectLinkClassConfigAllClassDDL(mock, linkClassConfigAllFixtureDDL(t, "testdata/wap_link_return_current_class_ddl.txt"))
	expectLinkClassConfigAllGrants(mock, "GRANT TRIGGER ON `kelin`.`class` TO `fixture`@`localhost`")
	expectLinkClassConfigAllTriggers(mock, 0)
	if all {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `systype`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("systype", linkClassConfigAllFixtureDDL(t, "testdata/to_group_view_systype_ddl.txt")))
	}
}

func linkClassConfigAllFixtureConnection(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	c, mock := userVisitReadTestConnection(t)
	c.userVisitWriteFoundRows = true
	return c, mock
}

// These new finite fixtures are SOURCE/sqlmock preparation, not a claim that
// MySQL has executed the predicate or a native CLR/SQL Server comparison.
func TestWAPLinkClassConfigAllStorageWriteIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("single-eight-slots-saved-text-and-original-predicates", func(t *testing.T) {
		plan, err := planWAPLinkClassConfigAllWrite(x(linkClassConfigAllWriteFixtureSingle))
		want := "UPDATE `class` SET `smallimg`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `classid`=CAST(? AS DECIMAL(38,0))"
		if err != nil || plan.query != want || plan.all || !reflect.DeepEqual(plan.args, []any{linkClassConfigAllWriteFixtureValue, "1000", "7"}) {
			t.Fatal(plan, err)
		}
	})
	t.Run("all-site-scalar-no-limit-or-preceding-candidate-query", func(t *testing.T) {
		plan, err := planWAPLinkClassConfigAllWrite(x(linkClassConfigAllWriteFixtureAll))
		if err != nil || !plan.all || !reflect.DeepEqual(plan.args, []any{linkClassConfigAllWriteFixtureValue, "1000"}) || strings.Contains(plan.query, "LIMIT") || strings.Contains(plan.query, "ORDER BY") || strings.Contains(plan.query, "`classid`") || !strings.HasPrefix(plan.query, "UPDATE `class` SET `smallimg`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `typeid`=(SELECT `typeid` FROM `systype` WHERE CASE WHEN ") {
			t.Fatal(plan, err)
		}
		for _, expected := range []string{"CHAR_LENGTH(`typepath`)<=1000", "NOT REGEXP_LIKE(", "CAST(LOWER(RTRIM(", "AS BINARY)=CAST('link/index.aspx' AS BINARY)", linkClassConfigAllPathMarker} {
			if !strings.Contains(plan.query, expected) {
				t.Fatal("missing finite CI_AS qualification", expected)
			}
		}
	})
	t.Run("signed-padded-SQL-integers-no-new-positive-id-rule", func(t *testing.T) {
		for _, tc := range []struct{ raw, want string }{{"+0007", "7"}, {"-0", "0"}, {"-9223372036854775808", "-9223372036854775808"}, {"9223372036854775807", "9223372036854775807"}} {
			raw := "update [class] set smallimg='1|1|1|0||0||' where userid=" + tc.raw + " and classid=" + tc.raw
			plan, err := planWAPLinkClassConfigAllWrite(x(raw))
			if err != nil || !reflect.DeepEqual(plan.args, []any{"1|1|1|0||0||", tc.want, tc.want}) {
				t.Fatal(tc, plan, err)
			}
		}
	})
	t.Run("ntext-CP936-without-sixteen-or-four-thousand-cap", func(t *testing.T) {
		text := legacy.TextFromString("\u4e2d\u6587\U0001f600|" + strings.Repeat("x", 4097) + "|1|0||0||")
		plan, err := planWAPLinkClassConfigAllWrite(x("update [class] set smallimg='" + text.String() + "' where userid=1000 and classid=7"))
		want, conversion := legacy.ClassSQLText(text, 0)
		if err != nil || conversion != nil || plan.args[0] != want || len(plan.value) <= 4097 {
			t.Fatal(plan, err, conversion)
		}
	})
	t.Run("submitted-slots-not-revalidated-or-trimmed", func(t *testing.T) {
		for _, text := range []string{"", "bad|bad|bad|bad|unknown|bad||  ", "1|1|1|0|embedded|extra|0||"} {
			plan, err := planWAPLinkClassConfigAllWrite(x("update [class] set smallimg='" + text + "' where userid=1000 and classid=7"))
			if err != nil || plan.args[0] != text {
				t.Fatal(text, plan, err)
			}
		}
	})
	t.Run("no-generic-SQL-extra-predicates-or-other-paths", func(t *testing.T) {
		for _, raw := range []string{
			"delete from [class] where userid=1000 and classid=7",
			"update [class] set classname='x' where userid=1000 and classid=7",
			"update [class] set smallimg='x' where classid=7",
			linkClassConfigAllWriteFixtureSingle + " and ishidden=0",
			linkClassConfigAllWriteFixtureSingle + ";select 1",
			strings.Replace(linkClassConfigAllWriteFixtureAll, "link/index.aspx", "bbs/index.aspx", 1),
			strings.Replace(linkClassConfigAllWriteFixtureAll, "top 1", "top 2", 1),
			strings.Replace(linkClassConfigAllWriteFixtureAll, "where typepath=", "where userid=1000 and typepath=", 1),
		} {
			if _, err := planWAPLinkClassConfigAllWrite(x(raw)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) || !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(raw, err)
			}
		}
	})
	t.Run("quote-null-N-literal-and-expression-domain-pending", func(t *testing.T) {
		for _, raw := range []string{
			"update [class] set smallimg=NULL where userid=1000 and classid=7",
			"update [class] set smallimg=N'x' where userid=1000 and classid=7",
			"update [class] set smallimg='a''b' where userid=1000 and classid=7",
			"update [class] set smallimg='a'+ 'b' where userid=1000 and classid=7",
			"update [class] set smallimg='a\x00b' where userid=1000 and classid=7",
			"update [class] set smallimg='x' where userid=1000 and classid=1+2",
			"update [class] set smallimg='x' where userid=1000 and classid=9223372036854775808",
		} {
			if _, err := planWAPLinkClassConfigAllWrite(x(raw)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) {
				t.Fatal(raw, err)
			}
		}
	})
	t.Run("existing-complete-DDL-witnesses-not-new-derived-schema", func(t *testing.T) {
		for _, name := range []string{"testdata/wap_index_edit_class_ddl.txt", "testdata/wap_link_return_current_class_ddl.txt"} {
			ddl := linkClassConfigAllFixtureDDL(t, name)
			if !linkReturnClassDDLProven(ddl) || linkReturnClassDDLProven(strings.Replace(ddl, "`smallimg` longtext", "`smallimg` varchar(16)", 1)) {
				t.Fatal("class witness", name)
			}
		}
		ddl := linkClassConfigAllFixtureDDL(t, "testdata/to_group_view_systype_ddl.txt")
		if !toGroupViewSystypeDDLProven(ddl) || toGroupViewSystypeDDLProven(strings.Replace(ddl, "PRIMARY KEY (`typeid`)", "KEY (`typeid`)", 1)) {
			t.Fatal("systype witness")
		}
	})
	t.Run("saved-MainBLL-DAL-connection-without-second-Resolve", func(t *testing.T) {
		c, mock := linkClassConfigAllFixtureConnection(t)
		resolves := 0
		r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return c, nil }}
		b, err := r.NewUserBLL(x("saved original"))
		if err != nil {
			t.Fatal(err)
		}
		r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
			t.Fatal("second Resolve replaced saved DAL")
			return nil, nil
		}
		expectLinkClassConfigAllProfile(t, mock, false)
		mock.ExpectExec(regexp.QuoteMeta(linkClassConfigAllSingleSQL)).WithArgs(linkClassConfigAllWriteFixtureValue, "1000", "7").WillReturnResult(sqlmock.NewResult(0, 1))
		count, err := b.UpdateWAPLinkClassConfigAllSQL(context.Background(), x(linkClassConfigAllWriteFixtureSingle))
		if err != nil || count != 1 || resolves != 1 || c.CommandDB.Stats().InUse != 0 {
			t.Fatal(count, err, resolves)
		}
	})
	t.Run("null-MainBLL-DAL-and-missing-command-pool-distinct", func(t *testing.T) {
		for _, b := range []*WAPUserBLL{nil, {}} {
			if _, err := b.UpdateWAPLinkClassConfigAllSQL(context.Background(), x(linkClassConfigAllWriteFixtureSingle)); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
		}
		for _, c := range []*WAPBLLConnection{nil, {}} {
			if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), nil); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) {
				t.Fatal(err)
			}
		}
	})
	t.Run("Open-failure-precedes-malformed-command-planning", func(t *testing.T) {
		c := &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t), userVisitWriteFoundRows: true}
		if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x("unsupported")); err != userVisitReadOpenFailure {
			t.Fatal(err)
		}
	})
	t.Run("empty-command-retains-native-empty-command-boundary", func(t *testing.T) {
		c, _ := linkClassConfigAllFixtureConnection(t)
		c.userVisitWriteFoundRows = false
		_, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), nil)
		var empty *WAPUserVisitEmptyCommand
		if !errors.As(err, &empty) || c.CommandDB.Stats().InUse != 0 {
			t.Fatal(err)
		}
	})
	t.Run("CLIENT-FOUND-ROWS-required-before-metadata", func(t *testing.T) {
		c, _ := linkClassConfigAllFixtureConnection(t)
		c.userVisitWriteFoundRows = false
		if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureSingle)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) || c.CommandDB.Stats().InUse != 0 {
			t.Fatal(err)
		}
	})
	t.Run("unsupported-plan-never-admitted-to-metadata-or-write", func(t *testing.T) {
		c, _ := linkClassConfigAllFixtureConnection(t)
		if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x("update [class] set smallimg=NULL")); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) || c.CommandDB.Stats().InUse != 0 {
			t.Fatal(err)
		}
	})
	t.Run("private-session-profile-before-DDL-and-mutations", func(t *testing.T) {
		for _, change := range []struct {
			index int
			value driver.Value
		}{{0, ""}, {2, int64(0)}, {3, "latin1"}, {4, "latin1"}, {5, "latin1"}, {6, ""}, {7, "role1"}, {8, int64(1)}} {
			c, mock := linkClassConfigAllFixtureConnection(t)
			values := []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(1 << 24)}
			values[change.index] = change.value
			expectLinkClassConfigAllSession(mock, values...)
			if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureSingle)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) || c.CommandDB.Stats().InUse != 0 {
				t.Fatal(change, err)
			}
		}
	})
	t.Run("class-DDL-drift-rejected-before-grants-and-write", func(t *testing.T) {
		c, mock := linkClassConfigAllFixtureConnection(t)
		expectLinkClassConfigAllSession(mock)
		ddl := linkClassConfigAllFixtureDDL(t, "testdata/wap_link_return_current_class_ddl.txt")
		expectLinkClassConfigAllClassDDL(mock, strings.Replace(ddl, "`smallimg` longtext", "`smallimg` varchar(16)", 1))
		if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureSingle)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) {
			t.Fatal(err)
		}
	})
	t.Run("no-existing-trigger-visibility-no-write-or-new-grants", func(t *testing.T) {
		c, mock := linkClassConfigAllFixtureConnection(t)
		expectLinkClassConfigAllSession(mock)
		expectLinkClassConfigAllClassDDL(mock, linkClassConfigAllFixtureDDL(t, "testdata/wap_link_return_current_class_ddl.txt"))
		expectLinkClassConfigAllGrants(mock, "GRANT UPDATE ON `kelin`.`class` TO `fixture`@`localhost`")
		if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureSingle)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) {
			t.Fatal(err)
		}
	})
	t.Run("class-trigger-rejected-without-execution", func(t *testing.T) {
		c, mock := linkClassConfigAllFixtureConnection(t)
		expectLinkClassConfigAllSession(mock)
		expectLinkClassConfigAllClassDDL(mock, linkClassConfigAllFixtureDDL(t, "testdata/wap_link_return_current_class_ddl.txt"))
		expectLinkClassConfigAllGrants(mock, "GRANT TRIGGER ON `kelin`.`class` TO `fixture`@`localhost`")
		expectLinkClassConfigAllTriggers(mock, 1)
		if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureSingle)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) {
			t.Fatal(err)
		}
	})
	t.Run("all-site-pins-systype-DDL-before-scalar-UPDATE", func(t *testing.T) {
		c, mock := linkClassConfigAllFixtureConnection(t)
		expectLinkClassConfigAllProfile(t, mock, false)
		ddl := linkClassConfigAllFixtureDDL(t, "testdata/to_group_view_systype_ddl.txt")
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `systype`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("systype", strings.Replace(ddl, "varchar(1000)", "varchar(999)", 1)))
		if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureAll)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) {
			t.Fatal(err)
		}
	})
	t.Run("single-zero-rows-valid-without-identity-upsert-or-transaction", func(t *testing.T) {
		c, mock := linkClassConfigAllFixtureConnection(t)
		expectLinkClassConfigAllProfile(t, mock, false)
		mock.ExpectExec(regexp.QuoteMeta(linkClassConfigAllSingleSQL)).WithArgs(linkClassConfigAllWriteFixtureValue, "1000", "7").WillReturnResult(sqlmock.NewResult(0, 0))
		if count, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureSingle)); err != nil || count != 0 || c.CommandDB.Stats().InUse != 0 {
			t.Fatal(count, err)
		}
	})
	t.Run("all-site-single-UPDATE-no-pre-read-lock-or-transaction", func(t *testing.T) {
		c, mock := linkClassConfigAllFixtureConnection(t)
		expectLinkClassConfigAllProfile(t, mock, true)
		mock.ExpectExec(regexp.QuoteMeta(linkClassConfigAllAllSQL)).WithArgs(linkClassConfigAllWriteFixtureValue, "1000").WillReturnResult(sqlmock.NewResult(0, 2))
		if count, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureAll)); err != nil || count != 2 || c.CommandDB.Stats().InUse != 0 {
			t.Fatal(count, err)
		}
	})
	t.Run("matched-Int32-count-widening-and-unproved-counts-pending", func(t *testing.T) {
		for _, count := range []int64{0, 1, math.MaxInt32, math.MaxInt32 + 1, -1} {
			c, mock := linkClassConfigAllFixtureConnection(t)
			expectLinkClassConfigAllProfile(t, mock, false)
			mock.ExpectExec(regexp.QuoteMeta(linkClassConfigAllSingleSQL)).WithArgs(linkClassConfigAllWriteFixtureValue, "1000", "7").WillReturnResult(sqlmock.NewResult(0, count))
			b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
			got, err := b.UpdateWAPLinkClassConfigAllSQL(context.Background(), x(linkClassConfigAllWriteFixtureSingle))
			if count >= 0 && count <= math.MaxInt32 && (err != nil || got != count) || (count < 0 || count > math.MaxInt32) && !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) || c.CommandDB.Stats().InUse != 0 {
				t.Fatal(count, got, err)
			}
		}
	})
	t.Run("ambiguous-TOP1-and-unproved-CI-AS-error-typed-pending", func(t *testing.T) {
		for _, number := range []uint16{1242, 3141} {
			c, mock := linkClassConfigAllFixtureConnection(t)
			expectLinkClassConfigAllProfile(t, mock, true)
			mock.ExpectExec(regexp.QuoteMeta(linkClassConfigAllAllSQL)).WithArgs(linkClassConfigAllWriteFixtureValue, "1000").WillReturnError(&mysql.MySQLError{Number: number, Message: "finite scalar domain"})
			if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureAll)); !errors.Is(err, ErrWAPLinkClassConfigAllWritePending) || c.CommandDB.Stats().InUse != 0 {
				t.Fatal(number, err)
			}
		}
	})
	t.Run("other-native-SQL-errors-preserved-with-returned-lease", func(t *testing.T) {
		for _, all := range []bool{false, true} {
			c, mock := linkClassConfigAllFixtureConnection(t)
			expectLinkClassConfigAllProfile(t, mock, all)
			raw, query := linkClassConfigAllWriteFixtureSingle, linkClassConfigAllSingleSQL
			args := []driver.Value{linkClassConfigAllWriteFixtureValue, "1000", "7"}
			if all {
				raw, query, args = linkClassConfigAllWriteFixtureAll, linkClassConfigAllAllSQL, args[:2]
			}
			failure := &mysql.MySQLError{Number: 1142, Message: "UPDATE rejected"}
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args...).WillReturnError(failure)
			if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(raw)); err != failure || c.CommandDB.Stats().InUse != 0 {
				t.Fatal(err)
			}
		}
	})
	t.Run("RowsAffected-error-not-false-zero-success", func(t *testing.T) {
		c, mock := linkClassConfigAllFixtureConnection(t)
		expectLinkClassConfigAllProfile(t, mock, false)
		failure := errors.New("controlled RowsAffected failure")
		mock.ExpectExec(regexp.QuoteMeta(linkClassConfigAllSingleSQL)).WithArgs(linkClassConfigAllWriteFixtureValue, "1000", "7").WillReturnResult(sqlmock.NewErrorResult(failure))
		if _, err := c.ExecuteWAPLinkClassConfigAllQuery(context.Background(), x(linkClassConfigAllWriteFixtureSingle)); err != failure || c.CommandDB.Stats().InUse != 0 {
			t.Fatal(err)
		}
	})
}
