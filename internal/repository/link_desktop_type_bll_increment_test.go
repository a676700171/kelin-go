package repository

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func desktopTypesSource(user string) legacy.Text {
	return legacy.TextFromString(linkDesktopTypesPrefix + user + linkDesktopTypesSuffix)
}

func desktopTypeFixtureDDL(t *testing.T, name string) string {
	t.Helper()
	bytes, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(strings.TrimSpace(string(bytes)), "\r\n", "\n")
}

func desktopTypeMock(t *testing.T) (*LinkDesktopTypeBLL, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if db.Stats().InUse != 0 {
			t.Error("saved type DAL lease not released")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return &LinkDesktopTypeBLL{connection: &WAPBLLConnection{CommandDB: db}}, mock
}

func expectDesktopTypeGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectQuery(linkDesktopTypesSessionSQL).WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE"))
	for _, value := range []struct{ table, file string }{{"class", "wap_link_return_current_class_ddl.txt"}, {"systype", "wap_link_configall_current_systype_ddl.txt"}} {
		mock.ExpectQuery("SHOW CREATE TABLE `" + value.table + "`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(value.table, desktopTypeFixtureDDL(t, value.file)))
	}
}

func TestLinkDesktopTypesIncrementRawJoinedQuery(t *testing.T) {
	for _, value := range []struct{ raw, want string }{{"1000", "1000"}, {"+001000", "1000"}, {"-0001", "-1"}, {"9223372036854775807", "9223372036854775807"}} {
		got, err := planLinkDesktopTypes(desktopTypesSource(value.raw))
		if err != nil || got != value.want {
			t.Fatalf("quoted SQL integer %q -> %q, %v", value.raw, got, err)
		}
	}
	for _, source := range []legacy.Text{
		nil, desktopTypesSource(""), desktopTypesSource(" "), desktopTypesSource("1000' OR '1'='1"), desktopTypesSource("9223372036854775808"), desktopTypesSource("1e3"), desktopTypesSource("\uff11\uff10\uff10\uff10"),
		legacy.TextFromString(strings.Replace(desktopTypesSource("1000").String(), "order by b.rank asc", "order by b.rank,b.classid", 1)),
		legacy.TextFromString(strings.Replace(desktopTypesSource("1000").String(), "link/index.asp' or ", "link/other.asp' or ", 1)),
	} {
		if _, err := planLinkDesktopTypes(source); !errors.Is(err, ErrLinkDesktopTypeStoragePending) {
			t.Fatal("unwitnessed query domain was silently translated", source, err)
		}
	}
	if !strings.HasSuffix(linkDesktopTypesSQL, " ORDER BY b.`rank` ASC") || strings.Contains(linkDesktopTypesSQL, "b.`rank`,") || !strings.Contains(linkDesktopTypesSQL, "CAST('link/index.asp' AS BINARY)") || !strings.Contains(linkDesktopTypesSQL, "CAST('link/index.aspx' AS BINARY)") || strings.Contains(linkDesktopTypesSQL, "COALESCE(b.") {
		t.Fatal("original both-path/rank-only/NULL-concatenation semantics changed")
	}
}

func TestLinkDesktopTypesIncrementSavedOwner(t *testing.T) {
	first, _ := desktopTypeMock(t)
	second, _ := desktopTypeMock(t)
	stop := errors.New("named constructor stopped")
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		switch name.String() {
		case "first":
			return first.connection, nil
		case "second":
			return second.connection, nil
		default:
			return nil, stop
		}
	}}
	a, err := runtime.NewLinkDesktopTypeBLL(legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := runtime.NewLinkDesktopTypeBLL(legacy.TextFromString("second"))
	if err != nil || a.connection != first.connection || b.connection != second.connection || runtime.LastLinkDesktopTypeInstance().String() != "second" {
		t.Fatal("later BLL construction replaced earlier saved DAL", err)
	}
	if got, err := runtime.NewLinkDesktopTypeBLL(nil); got != nil || !errors.Is(err, stop) || runtime.LastLinkDesktopTypeInstance() != nil {
		t.Fatal("null assignment/failed constructor ordering changed", got, err)
	}
}

func TestLinkDesktopTypesIncrementEmptyKeepsColumns(t *testing.T) {
	bll, mock := desktopTypeMock(t)
	expectDesktopTypeGuard(t, mock)
	mock.ExpectQuery(linkDesktopTypesSQL).WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "link"})).RowsWillBeClosed()
	data, err := bll.GetListBySQL(context.Background(), desktopTypesSource("1000"))
	if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 {
		t.Fatal("empty ExecuteDataset lost Tables[0]", data, err)
	}
	table := data.Tables.Values[0]
	if table.Rows == nil || len(table.Rows.Values) != 0 || table.Columns == nil || len(table.Columns.Values) != 3 {
		t.Fatal("empty table lost row collection or schema")
	}
	for i, name := range []string{"classid", "classname", "link"} {
		if table.Columns.Values[i].Name.String() != name {
			t.Fatal("column order changed")
		}
	}
}

func TestLinkDesktopTypesIncrementUnicodeAndDBNull(t *testing.T) {
	bll, mock := desktopTypeMock(t)
	expectDesktopTypeGuard(t, mock)
	name := "\u4e2d\u6587\U0001f642"
	mock.ExpectQuery(linkDesktopTypesSQL).WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "link"}).AddRow(int64(12), name, "12_"+name).AddRow(int64(13), nil, nil)).RowsWillBeClosed()
	data, err := bll.GetListBySQL(context.Background(), desktopTypesSource("+001000"))
	if err != nil {
		t.Fatal(err)
	}
	rows := data.Tables.Values[0].Rows.Values
	if len(rows) != 2 || rows[0].Cells["classid"].(*auth.WAPCountInt64).Value != 12 || rows[0].Cells["classname"].(*auth.WAPCountString).Value.String() != name || rows[0].Cells["link"].(*auth.WAPCountString).Value.String() != "12_"+name {
		t.Fatal("Unicode three-column dataset changed")
	}
	if _, ok := rows[1].Cells["link"].(*auth.WAPCountDBNull); !ok {
		t.Fatal("NULL concatenation was converted to an empty/string label")
	}
}

func TestLinkDesktopTypesIncrementStopsAndDisposes(t *testing.T) {
	stop := errors.New("reader stopped")
	bll, mock := desktopTypeMock(t)
	expectDesktopTypeGuard(t, mock)
	mock.ExpectQuery(linkDesktopTypesSQL).WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "link"}).AddRow(1, "name", "1_name").RowError(0, stop)).RowsWillBeClosed()
	if data, err := bll.GetListBySQL(context.Background(), desktopTypesSource("1000")); data != nil || !errors.Is(err, stop) {
		t.Fatal("row error became a partial/empty dataset", data, err)
	}
	invalid, invalidMock := desktopTypeMock(t)
	if data, err := invalid.GetListBySQL(context.Background(), desktopTypesSource("1' OR 1=1--")); data != nil || !errors.Is(err, ErrLinkDesktopTypeStoragePending) {
		t.Fatal("invalid SQL reached metadata/query", data, err)
	}
	if err := invalidMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
