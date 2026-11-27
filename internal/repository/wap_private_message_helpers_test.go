package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type privateComposeHelperFixture struct {
	source, query, column, kind string
	args                        []any
}

func privateComposeHelperFixtures() []privateComposeHelperFixture {
	return []privateComposeHelperFixture{
		{"SELECT top 1 userid from [user] where siteid=1000 and userid=-1001", "SELECT `userid` FROM `user` WHERE `siteid`=? AND `userid`=? LIMIT 1", "userid", "exists", []any{int64(1000), int64(-1001)}},
		{"select top 1 id from wap_friends where friendtype=1 and siteid= +1000 \t and userid=-1001 and frienduserid=1002", "SELECT `id` FROM `wap_friends` WHERE `friendtype`=1 AND `siteid`=? AND `userid`=? AND `frienduserid`=? LIMIT 1", "id", "exists", []any{int64(1000), int64(-1001), int64(1002)}},
		{"select frienduserid from wap_friends where siteid=1000 and userid=1001 and friendtype=0", "SELECT `frienduserid` FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `friendtype`=0", "frienduserid", "list", []any{int64(1000), int64(1001)}},
		{"select adminusername from [class] where adminusername<>'' and adminusername is not null and userid=1001", "SELECT `adminusername` FROM `class` WHERE `adminusername` IS NOT NULL AND `userid`=?", "adminusername", "admins", []any{int64(1001)}},
		{"select count(id) as n from wap_message where (DATEDIFF(dd, addtime, GETDATE()) < 1) and siteid=1000 and userid=1001 and isnew=1", "SELECT COUNT(`id`) AS `n` FROM `wap_message` WHERE DATEDIFF(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",`addtime`)<1 AND `siteid`=? AND `userid`=? AND `isnew`=1", "n", "count", []any{int64(1000), int64(1001)}},
	}
}

func TestWAPPrivateMessageComposeHelpersFiveOriginalPlans(t *testing.T) {
	for _, tc := range privateComposeHelperFixtures() {
		p, args, err := planPrivateMessageHelper(legacy.TextFromString(tc.source))
		if err != nil || p.query != tc.query || p.column != tc.column || p.kind != tc.kind || !reflect.DeepEqual(args, tc.args) {
			t.Fatal(tc.source, p, args, err)
		}
		if strings.Contains(p.query, "ORDER BY") {
			t.Fatal("unwitnessed row order was invented", p.query)
		}
	}
	count := privateComposeHelperFixtures()[4]
	if !strings.Contains(count.query, "DATEDIFF(TIMESTAMPADD(MICROSECOND,") || strings.Contains(count.query, "DATE_SUB") || strings.Contains(count.query, "INTERVAL 1 DAY") || strings.Contains(count.query, "`addtime`<=CURRENT_TIMESTAMP") {
		t.Fatal("calendar-day boundary or future dates were replaced by elapsed-24-hour bounds", count.query)
	}
}

func TestWAPPrivateMessageComposeHelpersNarrowShapeAdmission(t *testing.T) {
	for _, source := range []legacy.Text{
		nil, {0xd800},
		legacy.TextFromString("SELECT top 1 userid from [user] where userid=1001 and siteid=1000"),
		legacy.TextFromString("SELECT top 1 userid from [user] where siteid=1000 and userid=1001;select 1"),
		legacy.TextFromString("SELECT top 1 userid from [user] where siteid=9223372036854775808 and userid=1"),
		legacy.TextFromString("select top 1 id from wap_friends where friendtype=1 and siteid=1 + 2 and userid=1 and frienduserid=2"),
		legacy.TextFromString("select frienduserid from wap_friends where siteid=1000 and userid=1001 and friendtype=0 order by id"),
		legacy.TextFromString("select adminusername from [class] where adminusername<>'' and adminusername is not null and userid=1001 and siteid=1000"),
		legacy.TextFromString("select count(id) as n from wap_message where (DATEDIFF(dd, addtime, GETDATE()) <= 1) and siteid=1000 and userid=1001 and isnew=1"),
	} {
		if _, _, err := planPrivateMessageHelper(source); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(source, err)
		}
	}
}

func TestWAPPrivateMessageComposeHelpersTypedAndNullBoxes(t *testing.T) {
	fixtures := privateComposeHelperFixtures()
	for _, tc := range []struct {
		fixture privateComposeHelperFixture
		value   any
		want    any
	}{
		{fixtures[0], int64(math.MaxInt64), &auth.WAPCountInt64{Value: math.MaxInt64}},
		{fixtures[1], int64(-7), &auth.WAPCountInt64{Value: -7}},
		{fixtures[2], int64(1002), &auth.WAPCountInt64{Value: 1002}},
		{fixtures[0], nil, &auth.WAPCountDBNull{}},
		{fixtures[2], nil, &auth.WAPCountDBNull{}},
		{fixtures[3], "name  ", &auth.WAPCountString{Value: legacy.TextFromString("name  ")}},
		{fixtures[3], "\t", &auth.WAPCountString{Value: legacy.TextFromString("\t")}},
		{fixtures[4], int64(0), &auth.WAPCounterInt32{}},
		{fixtures[4], int64(math.MaxInt32), &auth.WAPCounterInt32{Value: math.MaxInt32}},
		{fixtures[4], nil, &auth.WAPCountDBNull{}},
	} {
		connection, mock := privateComposeMock(t)
		mock.ExpectQuery(tc.fixture.query).WithArgs(privateComposeArgs(tc.fixture.args)...).WillReturnRows(sqlmock.NewRows([]string{tc.fixture.column}).AddRow(tc.value))
		data, err := connection.QueryWAPPrivateMessageHelper(context.Background(), legacy.TextFromString(tc.fixture.source))
		want := auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{tc.fixture.column: tc.want}}})
		if err != nil || !reflect.DeepEqual(data, want) {
			t.Fatal(tc.fixture.kind, tc.value, data, err)
		}
	}
}

func TestWAPPrivateMessageComposeHelpersEmptyAndAdminPadding(t *testing.T) {
	for _, tc := range privateComposeHelperFixtures()[:4] {
		connection, mock := privateComposeMock(t)
		rows := sqlmock.NewRows([]string{tc.column})
		if tc.kind == "admins" {
			rows.AddRow(nil).AddRow("").AddRow("   ")
		}
		mock.ExpectQuery(tc.query).WithArgs(privateComposeArgs(tc.args)...).WillReturnRows(rows)
		data, err := connection.QueryWAPPrivateMessageHelper(context.Background(), legacy.TextFromString(tc.source))
		if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || len(data.Tables.Values[0].Rows.Values) != 0 {
			t.Fatal(tc.kind, data, err)
		}
	}
	admin := privateComposeHelperFixtures()[3]
	connection, mock := privateComposeMock(t)
	mock.ExpectQuery(admin.query).WithArgs(privateComposeArgs(admin.args)...).WillReturnRows(sqlmock.NewRows([]string{admin.column}).AddRow(" ").AddRow("admin").AddRow(nil).AddRow(""))
	data, err := connection.QueryWAPPrivateMessageHelper(context.Background(), legacy.TextFromString(admin.source))
	if err != nil || len(data.Tables.Values[0].Rows.Values) != 1 {
		t.Fatal("filtered rows must not create a false ordering boundary", data, err)
	}
}

func TestWAPPrivateMessageComposeHelpersUnorderedListsAndCountBounds(t *testing.T) {
	fixtures := privateComposeHelperFixtures()
	for _, tc := range []struct {
		fixture privateComposeHelperFixture
		values  []any
	}{
		{fixtures[2], []any{int64(1003), int64(1002)}},
		{fixtures[3], []any{"second", "first"}},
		{fixtures[4], nil},
		{fixtures[4], []any{int64(0), int64(0)}},
		{fixtures[4], []any{int64(-1)}},
		{fixtures[4], []any{int64(math.MaxInt32) + 1}},
	} {
		connection, mock := privateComposeMock(t)
		rows := sqlmock.NewRows([]string{tc.fixture.column})
		for _, value := range tc.values {
			rows.AddRow(value)
		}
		mock.ExpectQuery(tc.fixture.query).WithArgs(privateComposeArgs(tc.fixture.args)...).WillReturnRows(rows)
		data, err := connection.QueryWAPPrivateMessageHelper(context.Background(), legacy.TextFromString(tc.fixture.source))
		if data != nil || !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(tc.fixture.kind, tc.values, data, err)
		}
	}
}

func TestWAPPrivateMessageComposeHelpersSavedConnectionAndOpenBeforePlan(t *testing.T) {
	tc := privateComposeHelperFixtures()[0]
	connection, mock := privateComposeMock(t)
	decoy, _ := privateComposeMock(t)
	connection.Users.DB = decoy.CommandDB
	mock.ExpectQuery(tc.query).WithArgs(privateComposeArgs(tc.args)...).WillReturnRows(sqlmock.NewRows([]string{tc.column}).AddRow(int64(1001)))
	if data, err := connection.QueryWAPPrivateMessageHelper(context.Background(), legacy.TextFromString(tc.source)); err != nil || data == nil {
		t.Fatal("helper must use saved CommandDB, not Users.DB", data, err)
	}
	mock.ExpectClose()
	if err := connection.CommandDB.Close(); err != nil {
		t.Fatal(err)
	}
	_, openErr := connection.CommandDB.Conn(context.Background())
	if openErr == nil {
		t.Fatal("closed mock pool")
	}
	if _, err := connection.QueryWAPPrivateMessageHelper(context.Background(), legacy.Text{0xd800}); err == nil || err.Error() != openErr.Error() {
		t.Fatal("helper planning must follow Open", err, openErr)
	}
	for _, c := range []*WAPBLLConnection{nil, {}} {
		if _, err := c.QueryWAPPrivateMessageHelper(context.Background(), nil); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal("missing saved helper connection", err)
		}
	}
	cancelled, _ := privateComposeMock(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cancelled.QueryWAPPrivateMessageHelper(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled saved Open must precede source parsing", err)
	}
}

func TestWAPPrivateMessageComposeHelpersProjectionAndProviderErrors(t *testing.T) {
	tc := privateComposeHelperFixtures()[0]
	failure := errors.New("helper provider error")
	for _, scenario := range []string{"query", "wrong-column", "two-columns", "scan", "row", "close"} {
		t.Run(scenario, func(t *testing.T) {
			connection, mock := privateComposeMock(t)
			expected := mock.ExpectQuery(tc.query).WithArgs(privateComposeArgs(tc.args)...)
			var want error
			switch scenario {
			case "query":
				expected.WillReturnError(failure)
				want = failure
			case "wrong-column":
				expected.WillReturnRows(sqlmock.NewRows([]string{"UserID"}).AddRow(int64(1001)))
				want = ErrWAPPrivateMessageStoragePending
			case "two-columns":
				expected.WillReturnRows(sqlmock.NewRows([]string{"userid", "nickname"}).AddRow(int64(1001), "name"))
				want = ErrWAPPrivateMessageStoragePending
			case "scan":
				expected.WillReturnRows(sqlmock.NewRows([]string{tc.column}).AddRow("not integer"))
			case "row":
				expected.WillReturnRows(sqlmock.NewRows([]string{tc.column}).AddRow(int64(1001)).RowError(0, failure))
				want = failure
			case "close":
				expected.WillReturnRows(sqlmock.NewRows([]string{tc.column}).CloseError(failure))
				want = failure
			}
			data, err := connection.QueryWAPPrivateMessageHelper(context.Background(), legacy.TextFromString(tc.source))
			if data != nil || err == nil || want != nil && !errors.Is(err, want) {
				t.Fatal(scenario, data, err)
			}
		})
	}
}
