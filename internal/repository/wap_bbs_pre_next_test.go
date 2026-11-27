package repository

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func bbsPreNextSource(class, operator, order string) legacy.Text {
	space := " "
	if operator == "<" {
		space = "  "
	}
	return legacy.TextFromString("select  top 1 id,userid,book_classid,book_title from wap_bbs where ischeck=0 and" + space + "userid=1000 and book_classid=" + class + " and id" + operator + "101 order by book_top,redate " + order)
}

func TestWAPBBSPreNextOriginalSQLPlan(t *testing.T) {
	for _, tc := range []struct {
		operator, order, class string
		args                   []any
	}{
		{"<", "desc", "42", []any{"0", "1000", "42", "101"}},
		{">", "asc", "42", []any{"0", "1000", "42", "101"}},
		{"<", "desc", "42 and topic=7", []any{"0", "1000", "42", "7", "101"}},
		{">", "asc", "42AND topic=-7", []any{"0", "1000", "42", "-7", "101"}},
	} {
		source := bbsPreNextSource(tc.class, tc.operator, tc.order)
		before := slices.Clone(source)
		plan, err := planWAPBBSPreNext(source)
		if err != nil {
			t.Fatal(err)
		}
		where := "`ischeck`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0))"
		if len(tc.args) == 5 {
			where += " AND `topic`=CAST(? AS DECIMAL(38,0))"
		}
		where += " AND `id`" + tc.operator + "CAST(? AS DECIMAL(38,0))"
		want := "SELECT `id`,`userid`,`book_classid`,`book_title` FROM `wap_bbs` WHERE " + where + " ORDER BY `book_top` ASC,`redate` " + strings.ToUpper(tc.order) + " LIMIT 1"
		if plan.query != want || !reflect.DeepEqual(plan.args, tc.args) || !slices.Equal(plan.columns, strings.Split(wapBBSPreNextColumns, ",")) || plan.tie || plan.view || plan.dateClock || !slices.Equal(source, before) {
			t.Fatal("original TOP/projection/predicate/compound order changed", plan)
		}
		if strings.Contains(plan.query, "COUNT(") || strings.Contains(plan.query, "_tie") || strings.Contains(plan.query, "`id` ASC") || strings.Contains(plan.query, "`id` DESC") {
			t.Fatal("new native tie rejection or id tie-breaker", plan.query)
		}
	}
}

func TestWAPBBSPreNextOriginalRawPredicate(t *testing.T) {
	source := bbsPreNextSource("42 or (topic=7 and id is null)", "<", "desc")
	plan, err := planWAPBBSPreNext(source)
	if err != nil || !strings.Contains(plan.query, "`book_classid`=CAST(? AS DECIMAL(38,0)) OR (`topic`=CAST(? AS DECIMAL(38,0)) AND `id` IS NULL) AND `id`<CAST(? AS DECIMAL(38,0))") || !reflect.DeepEqual(plan.args, []any{"0", "1000", "42", "7", "101"}) {
		t.Fatal("raw class fragment was forced to an integer or regrouped", plan, err)
	}
}

func TestWAPBBSPreNextUnsupportedCommandRemainsPending(t *testing.T) {
	good := bbsPreNextSource("42", "<", "desc").String()
	for _, source := range []legacy.Text{
		nil, {}, legacy.TextFromString("SELECT 1"),
		legacy.TextFromString(strings.Replace(good, "top 1", "top 2", 1)),
		legacy.TextFromString(strings.Replace(good, "id,userid,book_classid,book_title", "id,book_title", 1)),
		legacy.TextFromString(strings.Replace(good, "from wap_bbs", "from user", 1)),
		legacy.TextFromString(strings.Replace(good, "book_top,redate desc", "book_top desc,redate desc", 1)),
		legacy.TextFromString(strings.Replace(good, "book_top,redate desc", "id desc", 1)),
		legacy.TextFromString(good + " LIMIT 1"),
		bbsPreNextSource("", "<", "desc"),
		bbsPreNextSource("9223372036854775808", "<", "desc"),
		bbsPreNextSource("42; DELETE FROM wap_bbs", "<", "desc"),
	} {
		before := slices.Clone(source)
		if _, err := planWAPBBSPreNext(source); !errors.Is(err, ErrWAPBBSListStoragePending) || !slices.Equal(source, before) {
			t.Fatal("unresolved original SQL became empty success or changed input", err)
		}
	}
}

// These are the actual commands emitted by the frozen complete CLR method.
// This tests adaptation shape, not execution by SQL Server or MySQL.
func TestWAPBBSPreNextFrozenCLRCommands(t *testing.T) {
	f, err := os.Open("../auth/testdata/csharp_wap_bbs_pre_next_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	raw, err := io.ReadAll(z)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "7AED96EBD87F588BEA8688697FC475A07C127754829CABAA31346B4FDFE01B25" {
		t.Fatal("complete original pre-next receipt differs", err)
	}
	var receipt struct {
		Cases []struct {
			Name   string
			Events []auth.WAPBBSPreNextEvent
		}
	}
	if err := json.Unmarshal(raw, &receipt); err != nil || len(receipt.Cases) != 63 {
		t.Fatal("original pre-next command corpus differs", err)
	}
	queries := 0
	for _, c := range receipt.Cases {
		for _, e := range c.Events {
			if e.Stage != "query" {
				continue
			}
			queries++
			before := slices.Clone(e.Text)
			plan, err := planWAPBBSPreNext(e.Text)
			if c.Name == "null-class-fragment" || c.Name == "raw-class-fragment" {
				if !errors.Is(err, ErrWAPBBSListStoragePending) {
					t.Fatal("unverified malformed/comment SQL was silently rewritten", c.Name, err)
				}
				continue
			}
			if err != nil || !slices.Equal(e.Text, before) || plan.tie || !strings.HasSuffix(plan.query, " LIMIT 1") {
				t.Fatal("original emitted command adaptation differs", c.Name, plan, err)
			}
		}
	}
	if queries == 0 {
		t.Fatal("no original ExecuteDataset command exercised")
	}
}

func TestWAPBBSPreNextSavedCommandTypedDataset(t *testing.T) {
	users, usersMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer users.Close()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	owner := &WAPBLLConnection{Users: Users{DB: users, Timeout: time.Nanosecond}, CommandDB: db}
	source := bbsPreNextSource("42", "<", "desc")
	plan, err := planWAPBBSPreNext(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		rows *sqlmock.Rows
		want []*auth.WAPCounterRow
	}{
		{"empty", sqlmock.NewRows(plan.columns), nil},
		{"raw-and-null", sqlmock.NewRows(plan.columns).AddRow("-9223372036854775808", "1000", nil, "raw<&\x00title"), []*auth.WAPCounterRow{{Cells: map[string]any{"id": &auth.WAPCountInt64{Value: math.MinInt64}, "userid": &auth.WAPCountInt64{Value: 1000}, "book_classid": &auth.WAPCountDBNull{}, "book_title": &auth.WAPCountString{Value: legacy.TextFromString("raw<&\x00title")}}}}},
		{"dbnull", sqlmock.NewRows(plan.columns).AddRow(nil, nil, nil, nil), []*auth.WAPCounterRow{{Cells: map[string]any{"id": &auth.WAPCountDBNull{}, "userid": &auth.WAPCountDBNull{}, "book_classid": &auth.WAPCountDBNull{}, "book_title": &auth.WAPCountDBNull{}}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock.ExpectQuery(plan.query).WithArgs("0", "1000", "42", "101").WillReturnRows(tc.rows).RowsWillBeClosed().WillDelayFor(2 * time.Millisecond)
			before := slices.Clone(source)
			data, err := owner.QueryWAPBBSPreNext(context.Background(), 1, source, []*auth.WAPCounterParameter{})
			if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0] == nil || data.Tables.Values[0].Rows == nil || !reflect.DeepEqual(data.Tables.Values[0].Rows.Values, tc.want) || !slices.Equal(source, before) {
				t.Fatal("original first table/typed cells/empty result changed", data, err)
			}
		})
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := usersMock.ExpectationsWereMet(); err != nil {
		t.Fatal("pre-next escaped saved CommandDB into Users", err)
	}
}

func TestWAPBBSPreNextErrorAndOpenPrecedence(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	owner := &WAPBLLConnection{CommandDB: db}
	source := bbsPreNextSource("42", "<", "desc")
	plan, err := planWAPBBSPreNext(source)
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("query failed")
	mock.ExpectQuery(plan.query).WithArgs("0", "1000", "42", "101").WillReturnError(stop)
	if data, err := owner.QueryWAPBBSPreNext(context.Background(), 1, source, []*auth.WAPCounterParameter{}); data != nil || !errors.Is(err, stop) {
		t.Fatal("query error became empty success", data, err)
	}
	mock.ExpectQuery(plan.query).WithArgs("0", "1000", "42", "101").WillReturnError(&mysql.MySQLError{Number: 1054})
	if data, err := owner.QueryWAPBBSPreNext(context.Background(), 1, source, []*auth.WAPCounterParameter{}); data != nil {
		t.Fatal("unknown column produced data")
	} else {
		var native *WAPBBSListSQLError
		if !errors.As(err, &native) || native.Number != 207 {
			t.Fatal("existing native column error mapping changed", err)
		}
	}
	rowStop := errors.New("row read failed")
	mock.ExpectQuery(plan.query).WithArgs("0", "1000", "42", "101").WillReturnRows(sqlmock.NewRows(plan.columns).AddRow("1", "1000", "42", "title").RowError(0, rowStop))
	if data, err := owner.QueryWAPBBSPreNext(context.Background(), 1, source, []*auth.WAPCounterParameter{}); data != nil || !errors.Is(err, rowStop) {
		t.Fatal("reader error became a title", data, err)
	}
	for _, parameters := range [][]*auth.WAPCounterParameter{nil, {{Name: legacy.TextFromString("unexpected")}}} {
		if data, err := owner.QueryWAPBBSPreNext(context.Background(), 1, source, parameters); data != nil || !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("unverified original parameter shape adapted", data, err)
		}
	}
	if data, err := owner.QueryWAPBBSPreNext(context.Background(), 4, nil, []*auth.WAPCounterParameter{}); data != nil || !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("unexpected command accepted", data, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if data, err := owner.QueryWAPBBSPreNext(context.Background(), 4, nil, nil); data != nil || err == nil || err.Error() != "sql: database is closed" {
		t.Fatal("validation preceded original Open", data, err)
	}
	if data, err := (*WAPBLLConnection)(nil).QueryWAPBBSPreNext(context.Background(), 1, source, []*auth.WAPCounterParameter{}); data != nil || !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("missing saved owner became empty", data, err)
	}
}

func TestWAPBBSPreNextPureLeafRereadsSavedOwner(t *testing.T) {
	first, firstMock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, secondMock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	before, err := planWAPBBSPreNext(bbsPreNextSource("42 and topic=7", "<", "desc"))
	if err != nil {
		t.Fatal(err)
	}
	after, err := planWAPBBSPreNext(bbsPreNextSource("42 and topic=7", ">", "asc"))
	if err != nil {
		t.Fatal(err)
	}
	firstMock.ExpectQuery(before.query).WithArgs("0", "1000", "42", "7", "101").WillReturnRows(sqlmock.NewRows(before.columns).AddRow("100", "1000", "42", "before<&"))
	secondMock.ExpectQuery(after.query).WithArgs("0", "1000", "42", "7", "101").WillReturnRows(sqlmock.NewRows(after.columns).AddRow("102", "1000", "42", "after&"))
	owners := []*WAPBLLConnection{{CommandDB: first}, {CommandDB: second}}
	calls := 0
	text := legacy.TextFromString
	result, err := auth.WAPBBSGetPreNextTitle(text("2"), text("zh"), text("/fixture"), text("1000"), text("42 and topic=7"), text("101"), text("desc"), auth.WAPBBSPreNextSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		Connection: func() (any, error) { saved := owners[calls]; calls++; return saved, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPCounterParameter) (*auth.WAPCounterDataset, error) {
			return saved.(*WAPBLLConnection).QueryWAPBBSPreNext(context.Background(), command, source, parameters)
		},
	})
	want := "<div class=\"nexttitle\"><a href=\"/fixture&amp;id=100\">&gt;&gt;before<&</a><br/><a href=\"/fixture&amp;id=102\">&lt;&lt;after&</a></div>"
	if err != nil || result.String() != want || calls != 2 {
		t.Fatal("native two saved owner reads/queries/render order changed", result, err, calls)
	}
	for _, mock := range []sqlmock.Sqlmock{firstMock, secondMock} {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
