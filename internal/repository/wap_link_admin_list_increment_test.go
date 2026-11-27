package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkAdminListIncrementParameters(total, size, page int64, where string) []*auth.WAPLinkListParameter {
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	x := legacy.TextFromString
	values := []any{x("wap_link_view"), x("*"), x("id"), x(""), &auth.WAPCountInt64{Value: total}, &auth.WAPCountInt64{Value: size}, &auth.WAPCountInt64{Value: page}, &auth.WAPCounterInt32{Value: 0}, &auth.WAPCounterInt32{Value: 1}, x(where)}
	p := make([]*auth.WAPLinkListParameter, 10)
	for i := range p {
		p[i] = &auth.WAPLinkListParameter{Name: x(names[i]), Type: types[i], Value: values[i]}
	}
	return p
}

func TestWAPLinkAdminListRepositoryIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("generated-no-default-hidden", func(t *testing.T) {
		cases := []struct {
			where, clause string
			args          []any
		}{
			{" userid=1000 ", "`userid`=CAST(? AS DECIMAL(38,0))", []any{"1000"}},
			{"userid=+001000 and book_classid=-007", "`userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "-7"}},
			{"userid=1000 and ishidden=0", "`userid`=CAST(? AS DECIMAL(38,0)) AND `ishidden`=CAST(? AS DECIMAL(38,0))", []any{"1000", "0"}},
			{"userid=1000 and ishidden=1", "`userid`=CAST(? AS DECIMAL(38,0)) AND `ishidden`=CAST(? AS DECIMAL(38,0))", []any{"1000", "1"}},
			{"userid=1000 and book_classid=7 and ishidden=+0002", "`userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0)) AND `ishidden`=CAST(? AS DECIMAL(38,0))", []any{"1000", "7", "2"}},
		}
		for _, c := range cases {
			p, err := planLinkAdminListPredicate(x(c.where))
			if err != nil || p.clause != c.clause || !reflect.DeepEqual(p.args, c.args) || p.readClass || p.search != nil {
				t.Fatalf("%q: %#v, %v", c.where, p, err)
			}
		}
	})
	t.Run("raw-title-followed-by-status", func(t *testing.T) {
		for _, prefix := range []string{"userid=1000", "userid=1000 and book_classid=7"} {
			p, err := planLinkAdminListPredicate(x(prefix + " and book_title like '%  A''B_[x]%  %' and ishidden=-2"))
			if err != nil || p.search == nil || p.search.column != "book_title" || p.search.pattern.String() != "%  A'B_[x]%  %" || !strings.HasSuffix(p.clause, " AND `ishidden`=CAST(? AS DECIMAL(38,0))") || p.args[len(p.args)-1] != "-2" {
				t.Fatalf("raw combined predicate: %#v, %v", p, err)
			}
		}
	})
	t.Run("unsupported-grammar-stays-pending", func(t *testing.T) {
		for _, where := range []string{"ishidden=0 and userid=1000", "userid=1000 or 1=1", "userid=1000 and book_classid in (select classid from class)", "userid=1000 and book_author like '%a%'", "userid=1000 and ishidden=1 and book_title like '%a%'", "userid=1000 and book_title like N'%a%'", "userid=1000 and ishidden=1.0", "userid=1000 and book_title like '%a%' garbage", "userid=1000 and", "userid=1000 and ishidden=1+1"} {
			if _, err := planLinkAdminListPredicate(x(where)); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatalf("%q: %v", where, err)
			}
		}
	})
	t.Run("base-count-versus-coalesced-view", func(t *testing.T) {
		where := "userid=1000 and ishidden=1"
		count, err := planWAPLinkAdminListCount(x("select count(*) FROM wap_link where " + where))
		if err != nil || count.query != "SELECT COUNT(*) FROM `wap_link` WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `ishidden`=CAST(? AS DECIMAL(38,0))" {
			t.Fatalf("base Count: %#v, %v", count, err)
		}
		page, err := planWAPLinkAdminListPage(x(auth.WAPLinkListPageCommand), linkAdminListIncrementParameters(1, 10, 1, where))
		if err != nil || !strings.Contains(page.query, "COALESCE(a.`ishidden`,1) AS `ishidden`") || !strings.Contains(page.query, "a.`ishidden` AS `Expr1`") || strings.Contains(page.query, "DISTINCT") || !strings.Contains(page.query, "LEFT JOIN `class` b ON a.`book_classid`=b.`classid`") {
			t.Fatalf("joined Page: %#v, %v", page, err)
		}
		if !reflect.DeepEqual(count.args, page.args) || strings.Contains(count.query, "COALESCE") || strings.Contains(count.query, "JOIN") {
			t.Fatal("base Count/view predicate distinction lost")
		}
		cell, err := linkListCell("Expr1", sql.NullString{})
		if _, ok := cell.(*auth.WAPCountDBNull); !ok || err != nil {
			t.Fatalf("Expr1 NULL: %T, %v", cell, err)
		}
	})
	t.Run("supplied-total-original-top-windows", func(t *testing.T) {
		p, err := planWAPLinkAdminListPage(x(auth.WAPLinkListPageCommand), linkAdminListIncrementParameters(1, 10, 1, "userid=1000"))
		if err != nil || p.first != 10 || p.last != 1 || !strings.Contains(p.query, "ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT 10") || !strings.Contains(p.query, "ORDER BY `id` ASC,`HangBiaoShi` DESC LIMIT 1") || !strings.HasSuffix(p.query, "ORDER BY `id` DESC,`HangBiaoShi` ASC") || strings.Contains(p.query, "OFFSET") {
			t.Fatalf("supplied total: %#v, %v", p, err)
		}
		p, err = planWAPLinkAdminListPage(x(auth.WAPLinkListPageCommand), linkAdminListIncrementParameters(0, 10, 0, "userid=1000"))
		if err != nil || p.first != 0 || p.last != 10 || !strings.Contains(p.query, "LIMIT 0") {
			t.Fatalf("original zero page: %#v, %v", p, err)
		}
	})
	t.Run("provider-order-before-where", func(t *testing.T) {
		for i, name := range []string{"@TotalCount", "@PageSize", "@PageIndex"} {
			params := linkAdminListIncrementParameters(1, 10, 1, strings.Repeat("x", 1001))
			params[4+i].Value = &auth.WAPCountInt64{Value: math.MaxInt32 + 1}
			_, err := planWAPLinkAdminListPage(x(auth.WAPLinkListPageCommand), params)
			var provider *WAPLinkListParameterError
			if !errors.As(err, &provider) || provider.Parameter != name || !errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatalf("slot%d: %v", i+4, err)
			}
		}
		params := linkAdminListIncrementParameters(1, 10, 1, strings.Repeat("x", 1001))
		if _, err := planWAPLinkAdminListPage(x(auth.WAPLinkListPageCommand), params); !errors.Is(err, auth.ErrWAPLinkPending) || !strings.Contains(err.Error(), "varchar(1000)") {
			t.Fatalf("where boundary: %v", err)
		}
		params = linkAdminListIncrementParameters(1, 10, 1, "userid=1000")
		params[2].Value = x("book_click")
		if _, err := planWAPLinkAdminListPage(x(auth.WAPLinkListPageCommand), params); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatalf("non-Admin order admitted: %v", err)
		}
	})
	t.Run("saved-bll-count-no-second-resolve", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		saved := &WAPBLLConnection{CommandDB: db}
		resolves := 0
		runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
			resolves++
			if !slices.Equal(name, x("saved-admin")) {
				t.Fatal("constructor instance changed")
			}
			return saved, nil
		}}
		b, err := runtime.NewLinkBLL(x("saved-admin"))
		if err != nil {
			t.Fatal(err)
		}
		runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("second Resolve"); return nil, nil }
		mock.ExpectQuery(regexp.QuoteMeta(linkListSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "db", "roles", "clock"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned-admin", "NONE", "2026-11-13 12:00:00.000000"))
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", linkAddDDL))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM `wap_link` WHERE `userid`=CAST(? AS DECIMAL(38,0))")).WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
		count, err := b.GetAdminListCount(context.Background(), x(" userid=1000 "))
		if err != nil || count != 3 || resolves != 1 || b.connection != saved {
			t.Fatalf("saved BLL: count%d resolves%d, %v", count, resolves, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("saved-page-open-before-provider", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		c := &wapLinkAdminListConnection{saved: &WAPBLLConnection{CommandDB: db}}
		p := linkAdminListIncrementParameters(math.MaxInt32+1, 10, 1, "unsupported")
		_, err = c.QueryWAPLinkList(context.Background(), 1, x(auth.WAPLinkListPageCommand), p)
		if err == nil || errors.Is(err, legacy.ErrCLROverflow) || errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatalf("provider ran before closed-pool Open: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
