package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func toGroupViewQueryDDL(t *testing.T, table string) string {
	t.Helper()
	path := "testdata/wap_index_edit_class_ddl.txt"
	if table == "systype" {
		path = "testdata/to_group_view_systype_ddl.txt"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func toGroupViewExpectReadGuard(t *testing.T, mock sqlmock.Sqlmock, joined bool) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned_mock", "NONE", 67108864))
	tables := []string{"class"}
	if joined {
		tables = append(tables, "systype")
	}
	for _, table := range tables {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, toGroupViewQueryDDL(t, table)))
	}
}

func toGroupViewQueryRow(id int64, allow any) []driver.Value {
	return []driver.Value{id, int64(-1), int64(1000), "raw <name>", int32(2), nil, "small.png", "site.png", int32(3), "row", "down", int64(99), int32(4), "admin", "intro", int64(-9), "2026-11-04 12:13:00", int16(1), int16(0), "pw", "10", "-2", allow, "topic", "face", "bbstype", "typename", "bbs/index.aspx", int16(7), "remark", int32(91), int64(456)}
}

func toGroupViewCandidateSteps(ctx context.Context) auth.WAPToGroupViewClassDALSteps {
	return auth.WAPToGroupViewClassDALSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		ExecuteScalar: func(owner any, command int32, source legacy.Text) (any, error) {
			return owner.(*WAPBLLConnection).queryToGroupViewClassCountCandidate(ctx, command, source)
		},
		ExecuteDataset: func(owner any, command int32, source legacy.Text, parameters []*auth.WAPToGroupViewClassParameter) (*auth.WAPCounterDataset, error) {
			return owner.(*WAPBLLConnection).queryToGroupViewClassListCandidate(ctx, command, source, parameters)
		},
	}
}

func TestWAPToGroupViewClassCandidateSeparateCountAndJoinedWindows(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	b := &WAPClassBLL{connection: c, ctx: context.Background()}
	p := toGroupViewCandidateSteps(context.Background())
	where := legacy.TextFromString(" userid=1000 and allowuser is not null and allowuser<>''  and '|'+allowuser+'|' like '%|7|%'")
	toGroupViewExpectReadGuard(t, mock, false)
	rows := sqlmock.NewRows([]string{"classid", "allowUser"})
	for _, id := range []int64{50, 40, 30, 20, 10} {
		rows.AddRow(id, "7")
	}
	mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassCountCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(rows)
	count, err := b.ToGroupViewGetListCountControlled(where, p)
	if err != nil || count != 5 {
		t.Fatal(count, err)
	}
	for page, want := range [][]int64{{30, 20}, {20, 10}, {10}} {
		toGroupViewExpectReadGuard(t, mock, true)
		rows := sqlmock.NewRows(toGroupViewClassColumns)
		for _, id := range []int64{30, 20, 10} {
			rows.AddRow(toGroupViewQueryRow(id, "7")...)
		}
		mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassListCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(rows)
		list, err := b.ToGroupViewGetListVoControlled(2, int64(page+1), where, legacy.TextFromString("*"), legacy.TextFromString("classid"), int64(count), 1, p)
		if err != nil || list == nil || len(list.Rows) != len(want) {
			t.Fatal(page, list, err)
		}
		for i, id := range want {
			m := list.Rows[i]
			if m.ClassID != id || m.Position == nil || len(m.Position) != 0 || m.ParentID != -1 || m.TypeID != 2 || m.SiteList != 3 || m.Name.String() != "raw <name>" || m.Created.Format("2006-01-02 15:04:05") != "2026-11-04 12:13:00" || m.Total != 456 || m.HangBiaoShi != 0 || m.TypePath.String() != "bbs/index.aspx" {
				t.Fatal("full original model/null/unchecked mapper changed", m)
			}
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPToGroupViewClassCandidateNullEmptyAndFilterBeforeTOP(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	b := &WAPClassBLL{connection: c, ctx: context.Background()}
	p := toGroupViewCandidateSteps(context.Background())
	where := legacy.TextFromString(" userid=1000 and allowuser is not null and allowuser<>''  and '|'+allowuser+'|' like '%|7|%'")
	toGroupViewExpectReadGuard(t, mock, true)
	rows := sqlmock.NewRows(toGroupViewClassColumns)
	for i, allow := range []any{nil, "", "   ", "17", "07", "7", "8|7"} {
		row := toGroupViewQueryRow(int64(20-i), allow)
		if i < 5 {
			row[4] = "invalid-unselected-number"
		}
		rows.AddRow(row...)
	}
	mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassListCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(rows)
	list, err := b.ToGroupViewGetListVoControlled(2, 1, where, legacy.TextFromString("*"), legacy.TextFromString("classid"), 2, 1, p)
	if err != nil || list == nil || len(list.Rows) != 2 || list.Rows[0].ClassID != 15 || list.Rows[1].ClassID != 14 {
		t.Fatal(list, err)
	}
	for _, page := range []int64{0, 1} {
		toGroupViewExpectReadGuard(t, mock, true)
		mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassListCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(toGroupViewClassColumns))
		list, err = b.ToGroupViewGetListVoControlled(10, page, where, legacy.TextFromString("*"), legacy.TextFromString("classid"), 0, 1, p)
		if err != nil || list != nil {
			t.Fatal("empty original mapper must return null", page, list, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPToGroupViewClassCandidateUnknownTargetAndOrderingStayPending(t *testing.T) {
	for _, value := range []string{"\uff17", "7\t", strings.Repeat("7", 501)} {
		c, mock := userVisitReadTestConnection(t)
		toGroupViewExpectReadGuard(t, mock, false)
		mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassCountCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "allowUser"}).AddRow(10, value))
		_, err := c.queryToGroupViewClassCountCandidate(context.Background(), 1, legacy.TextFromString(auth.WAPToGroupViewClassCountSQL+" where  userid=1000 and allowuser is not null and allowuser<>'' "))
		if !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
			t.Fatal(value, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
	for _, ids := range [][]int64{{10, 10}, {10, 20}} {
		c, mock := userVisitReadTestConnection(t)
		toGroupViewExpectReadGuard(t, mock, true)
		rows := sqlmock.NewRows(toGroupViewClassColumns)
		for _, id := range ids {
			rows.AddRow(toGroupViewQueryRow(id, "7")...)
		}
		mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassListCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(rows)
		_, err := c.queryToGroupViewClassListCandidate(context.Background(), 1, legacy.TextFromString(auth.WAPToGroupViewClassListSQL), toGroupViewClassTestParameters(t, 2, 1, 2))
		if !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
			t.Fatal(ids, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPToGroupViewClassCandidateBoxingRangesAndDBNull(t *testing.T) {
	for _, column := range toGroupViewClassColumns {
		cell, err := toGroupViewClassBox(column, sql.NullString{})
		if _, ok := cell.(*auth.WAPCountDBNull); err != nil || !ok {
			t.Fatal(column, cell, err)
		}
	}
	for _, tc := range []struct{ column, value string }{{"typeid", "2147483648"}, {"ismodel", "32768"}, {"classid", "01"}, {"classid", "9223372036854775808"}, {"position", strings.Repeat("x", 51)}, {"creatdate", "1753-01-01 00:00:00"}, {"creatdate", "9999-12-31 23:59:59"}, {"creatdate", "1899-12-31 23:59:00"}, {"creatdate", "2079-06-07 00:00:00"}, {"creatdate", "2079-06-06 23:59:01"}, {"creatdate", "2024-02-29 12:34:01"}, {"creatdate", "2026-11-04 12:13:14.997"}, {"creatdate", "2024-02-29 12:34:00.000"}, {"creatdate", "2024-02-30 12:34:00"}} {
		if _, err := toGroupViewClassBox(tc.column, sql.NullString{String: tc.value, Valid: true}); !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
			t.Fatal(tc, err)
		}
	}
	dateTicks := map[string]int64{"1900-01-01 00:00:00": 599266080000000000, "2079-06-06 23:59:00": 655889183400000000, "2024-02-29 12:34:00": 638448068400000000}
	for _, tc := range []struct{ column, value string }{{"classid", "-9223372036854775808"}, {"typeid", "-2147483648"}, {"ismodel", "-32768"}, {"allowUser", strings.Repeat("7", 500)}, {"creatdate", "1900-01-01 00:00:00"}, {"creatdate", "2079-06-06 23:59:00"}, {"creatdate", "2024-02-29 12:34:00"}} {
		boxed, err := toGroupViewClassBox(tc.column, sql.NullString{String: tc.value, Valid: true})
		if err != nil {
			t.Fatal(tc, err)
		}
		if tc.column == "creatdate" {
			date, ok := boxed.(*auth.WAPCounterDateTime)
			if !ok || date.Value.Kind != 0 || date.Value.Ticks != dateTicks[tc.value] {
				t.Fatal("SMALLDATETIME civil ticks/unspecified Kind changed", tc, boxed)
			}
		}
	}
	if !slices.Equal(toGroupViewClassWindow([]int64{math.MinInt64}, 1, 1), []int64{math.MinInt64}) {
		t.Fatal("signed id was treated as sentinel")
	}
}

func TestWAPToGroupViewClassCandidateMetadataGuardsAreReadOnly(t *testing.T) {
	ddl := toGroupViewQueryDDL(t, "systype")
	clone := strings.ReplaceAll(ddl, " COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	clone = strings.Replace(clone, "DEFAULT CHARSET=utf8mb4 CHARACTER SET utf8mb4 COLLATE", "DEFAULT CHARSET=utf8mb4 COLLATE", 1)
	if !toGroupViewSystypeDDLProven(ddl) || !toGroupViewSystypeDDLProven(clone) {
		t.Fatal("full witnessed systype DDL rejected")
	}
	for _, change := range [][2]string{{"PRIMARY KEY (`typeid`)", "KEY (`typeid`)"}, {"varchar(1000)", "varchar(999)"}, {"smallint", "int"}, {"DEFAULT '0'", "DEFAULT '1'"}} {
		if toGroupViewSystypeDDLProven(strings.Replace(ddl, change[0], change[1], 1)) {
			t.Fatal("changed systype DDL admitted", change)
		}
	}
	c, mock := userVisitReadTestConnection(t)
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned_mock", "NONE", 67108864))
	_, err := c.queryToGroupViewClassCountCandidate(context.Background(), 1, legacy.TextFromString(auth.WAPToGroupViewClassCountSQL+" where  userid=1000 and allowuser is not null and allowuser<>'' "))
	if !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("guard performed business query/write", err)
	}
}

func TestWAPToGroupViewClassCandidateOpenShapeAndQueryErrorOrder(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	source := legacy.TextFromString(auth.WAPToGroupViewClassCountSQL + " where  userid=1000 and allowuser is not null and allowuser<>'' ")
	if _, err := c.queryToGroupViewClassCountCandidate(context.Background(), 4, source); !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
		t.Fatal(err)
	}
	toGroupViewExpectReadGuard(t, mock, false)
	fault := errors.New("actual mysql read error")
	mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassCountCandidatesSQL)).WithArgs(int64(1000)).WillReturnError(fault)
	if _, err := c.queryToGroupViewClassCountCandidate(context.Background(), 1, source); err != fault {
		t.Fatal("raw query error replaced", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	db, closed, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	closed.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	c = &WAPBLLConnection{CommandDB: db}
	if _, err := c.queryToGroupViewClassListCandidate(context.Background(), 4, nil, nil); err == nil || errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
		t.Fatal("shape validation preceded original Open failure", err)
	}
	if err := closed.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
