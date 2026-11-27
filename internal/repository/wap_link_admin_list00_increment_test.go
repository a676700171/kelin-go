package repository

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkAdminList00RepositoryIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("filter-and-grammar-separation", func(t *testing.T) {
		where := x(" 1=1 and userid=1000 and book_classid=7 and book_title like '%A''B%' and ishidden=1 ")
		p, err := planLinkAdminList00Predicate(where)
		if err != nil || !reflect.DeepEqual(p.args, []any{"1000", "7", "1"}) || p.search == nil || p.search.pattern.String() != "%A'B%" {
			t.Fatalf("filter lost: %#v, %v", p, err)
		}
		if _, err := planLinkAdminListPredicate(where); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatalf("ordinary admin admitted super-admin grammar: %v", err)
		}
		for _, unsupported := range []string{"userid=1000", "1=0", "1=1 and userid=1000 and userid=2000", "1=1 and book_author like '%A%'", "1=1 and ishidden=1 and book_classid=7"} {
			if _, err := planLinkAdminList00Predicate(x(unsupported)); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Errorf("%q: got %v, want pending", unsupported, err)
			}
		}
	})
	t.Run("base-count-and-paged-view", func(t *testing.T) {
		const where = "1=1 and ishidden=1"
		count, err := planWAPLinkAdminList00Count(x("select count(*) from wap_link where " + where))
		if err != nil || count.query != "SELECT COUNT(*) FROM `wap_link` WHERE 1=1 AND `ishidden`=CAST(? AS DECIMAL(38,0))" {
			t.Fatalf("count: %#v, %v", count, err)
		}
		page, err := planWAPLinkAdminList00Page(x(auth.WAPLinkListPageCommand), linkAdminListIncrementParameters(11, 10, 2, where))
		if err != nil || !strings.Contains(page.query, "COALESCE(a.`ishidden`,1)") ||
			!strings.Contains(page.query, "WHERE 1=1 AND `ishidden`=CAST(? AS DECIMAL(38,0))") ||
			!reflect.DeepEqual(count.args, page.args) {
			t.Fatalf("page: %#v, %v", page, err)
		}
	})
	t.Run("uses-saved-count-connection", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		b := &WAPLinkBLL{connection: &WAPBLLConnection{CommandDB: db}}
		mock.ExpectQuery(regexp.QuoteMeta(linkListSessionSQL)).
			WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "db", "roles", "clock"}).
				AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE", "2026-11-13 12:00:00.000000"))
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).
			WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", linkAddDDL))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM `wap_link` WHERE 1=1")).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
		if n, err := b.GetAdminList00Count(context.Background(), x("1=1")); n != 3 || err != nil {
			t.Fatalf("count via saved connection: %d, %v", n, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestWAPLinkAdminList00ReviewIncrement(t *testing.T) {
	x := legacy.TextFromString
	const review = "UPDATE `wap_link` SET `ishidden`=CAST(? AS DECIMAL(38,0)) WHERE "
	for _, c := range []struct {
		input, predicate string
		args             []any
	}{
		{"update wap_link set ishidden=0 where id=17", "`id`=CAST(? AS DECIMAL(38,0))", []any{"0", "17"}},
		{"update wap_link set ishidden=1 where ishidden <>1", "`ishidden`<>CAST(? AS DECIMAL(38,0))", []any{"1", "1"}},
	} {
		p, err := planWAPLinkAdminList00Write(x(c.input))
		if err != nil || p.table != "wap_link" || p.query != review+c.predicate || !reflect.DeepEqual(p.args, c.args) {
			t.Errorf("%q: %#v, %v", c.input, p, err)
		}
		if _, err := planWAPLinkAdminListWrite(x(c.input)); !errors.Is(err, ErrWAPLinkAdminListWritePending) {
			t.Errorf("ordinary reviewer accepted cross-site command: %v", err)
		}
	}
	for _, command := range []string{
		"update wap_link set book_good=1 where id=17",
		"update wap_link set ishidden=32768 where id=17",
		"update wap_link set ishidden=1 where ishidden <>0",
		"update wap_link set ishidden=1 where id ishidden <>1",
		"update wap_link set ishidden=1 where userid=1000 and id=17",
		"update wap_link set ishidden=1 where id=17 and ishidden=0",
		"update wap_link set ishidden=1",
	} {
		if _, err := planWAPLinkAdminList00Write(x(command)); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Errorf("%q: %v", command, err)
		}
	}
	t.Run("saved-owner-and-schema-gated-write", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		c.userVisitWriteFoundRows = true
		b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
		expectLinkAdminDelGuard(mock)
		mock.ExpectExec(regexp.QuoteMeta(review+"\x60id\x60=CAST(? AS DECIMAL(38,0))")).
			WithArgs("0", "17").WillReturnResult(sqlmock.NewResult(0, 1))
		if n, err := b.UpdateWAPLinkAdminList00SQL(context.Background(), x("update wap_link set ishidden=0 where id=17")); n != 1 || err != nil {
			t.Fatalf("review: %d, %v", n, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
