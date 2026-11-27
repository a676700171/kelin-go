package repository

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"regexp"
	"strings"
	"testing"
)

func myRepliesProcedureCandidate20261107(where string, direction int32) []*auth.WAPBBSReplyParameter {
	x := legacy.TextFromString
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	values := []any{x("wap_bbsre"), x("*"), x("id"), x(""), int64(5), int64(2), int64(2), int32(0), direction, x(where)}
	result := make([]*auth.WAPBBSReplyParameter, 10)
	for i := range result {
		result[i] = &auth.WAPBBSReplyParameter{Name: x(names[i]), Type: types[i], Value: values[i]}
	}
	return result
}
func TestMyRepliesOriginalWherePlanCandidate20261107(t *testing.T) {
	x := legacy.TextFromString
	for _, direction := range []int32{0, 1} {
		parameters := myRepliesProcedureCandidate20261107(" devid='1000' and userid=17", direction)
		original := parameters[9].Value.(legacy.Text).String()
		p, err := planWAPMyRepliesList(1, x(auth.WAPBBSReplyListCommand), parameters)
		if err != nil {
			t.Fatal(err)
		}
		where := p.query[strings.Index(p.query, " WHERE ")+7:]
		if !strings.HasPrefix(where, "`userid`=") || strings.Contains(where, "bookid") || strings.Contains(where, "ischeck") || strings.Contains(where, "book_top") || strings.Contains(where, "classid") {
			t.Fatal(where)
		}
		if p.first != 4 || p.last != 2 || p.descending != (direction != 0) {
			t.Fatal(p.first, p.last, p.descending)
		}
		if parameters[9].Value.(legacy.Text).String() != original {
			t.Fatal("Original parameter was mutated by validation probe")
		}
		if strings.Contains(p.query, "OFFSET") || strings.Contains(p.query, "LIMIT") {
			t.Fatal(p.query)
		}
	}
	if _, err := planWAPMyRepliesWhere(x("devid='1000' and userid=17 and ischeck=0")); err == nil {
		t.Fatal("Must not silently adopt a new filter")
	}
}

func TestMyRepliesOriginalCountSavedProviderCandidate20261107(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	query := "SELECT `id`,`devid` FROM `wap_bbsre` WHERE `userid`=CAST(? AS DECIMAL(38,0))"
	mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs("17").WillReturnRows(sqlmock.NewRows([]string{"id", "devid"}).
		AddRow("1", "1000").AddRow("2", "1001").AddRow("3", "1000").AddRow(nil, "1000").AddRow("4", nil))
	b := &WAPBBSReplyBLL{ctx: context.Background(), dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{CommandDB: db}}}
	count, err := b.GetMyRepliesCount(legacy.TextFromString(" devid='1000' and userid=17"))
	if err != nil || count != 2 {
		t.Fatal(err, count)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
