package repository

import (
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBookListHotGoodSQLPlansRetainOriginalConditionsAndOrders(t *testing.T) {
	const fields = "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney"
	for _, tc := range []struct {
		name, where, order string
		args               []any
	}{
		{"hot-root", " ischeck=0 and userid=1000", "book_click", []any{"0", "1000"}},
		{"hot-child", "  ischeck=0 and userid=1000 and   book_classid in (select classid from [class] where childid=7 union select '7') ", "book_click", []any{"0", "1000", "7", "7"}},
		{"good-root", " ischeck=0 and book_good=1 and userid=1000", "id", []any{"0", "1", "1000"}},
		{"good-child", "  ischeck=0 and book_good=1 and userid=1000 and   book_classid in (select classid from [class] where childid=7 union select '7') ", "id", []any{"0", "1", "1000", "7", "7"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where, args, err := bbsListWhere(legacy.TextFromString(tc.where))
			if err != nil || !reflect.DeepEqual(args, tc.args) {
				t.Fatal("original numeric predicate was lost", where, args, err)
			}
			count, err := planWAPBBSListCount(legacy.TextFromString("select count(id) FROM wap_bbs where" + tc.where))
			if err != nil || count.query != "SELECT COUNT(`id`) FROM `wap_bbs`"+where || !reflect.DeepEqual(count.args, args) {
				t.Fatal("count and list use different original predicates", count, err)
			}
			page, err := planWAPBBSListPage(WAPBBSPageQuery{
				Fields: legacy.TextFromString(fields), OrderField: legacy.TextFromString(tc.order), Where: legacy.TextFromString(tc.where),
				TotalCount: 9, PageSize: 7, PageIndex: 2, OrderType: 1,
			})
			// Classname CAST runs over the first TOP; the Go window then keeps
			// the original reverse TOP without skipping any intermediate row.
			wantArgs := append(append([]any{}, tc.args...), int32(14))
			if err != nil || !reflect.DeepEqual(page.args, wantArgs) || !strings.Contains(page.query, where) ||
				!strings.HasSuffix(page.query, "ORDER BY `"+tc.order+"` DESC,`hangbiaoshi` ASC LIMIT ?") ||
				strings.Count(page.query, "ORDER BY") != 1 || strings.Count(page.query, "LIMIT ?") != 1 ||
				page.classPage == nil || page.classPage.first != 14 || page.classPage.last != 2 ||
				!strings.Contains(page.query, "COUNT(*) OVER (PARTITION BY `"+tc.order+"`,`hangbiaoshi`)") ||
				strings.Contains(page.query, "OFFSET") || strings.Contains(page.query, "`book_top`=") {
				t.Fatal("original pagination/order gained a class-only rule", page, err)
			}
			rows, err := bbsListClassnamePageRows([]int{1, 2, 3, 4, 5, 6, 7, 8, 9}, page.classPage.first, page.classPage.last, nil)
			if err != nil || !reflect.DeepEqual(rows, []int{8, 9}) {
				t.Fatal("second page must retain the last two rows in original order", rows, err)
			}
		})
	}
}
