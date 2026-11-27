package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkAdminListWriteIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("three-single-site-id-and-one-site-wide", func(t *testing.T) {
		for _, column := range []string{"ishidden", "book_top", "book_good"} {
			p, err := planWAPLinkAdminListWrite(x("update wap_link set " + column + "=-2 where userid=1000 and id=+007"))
			want := "UPDATE `wap_link` SET `" + column + "`=CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))"
			if err != nil || p.table != "wap_link" || p.query != want || !reflect.DeepEqual(p.args, []any{"-2", "1000", "7"}) || p.insert || strings.Contains(p.query, "classid") {
				t.Fatalf("%s: %#v, %v", column, p, err)
			}
		}
		p, err := planWAPLinkAdminListWrite(x("update wap_link set ishidden=2 where userid=1000 and ishidden <>2"))
		if err != nil || !strings.HasSuffix(p.query, "AND `ishidden`<>CAST(? AS DECIMAL(38,0))") || !reflect.DeepEqual(p.args, []any{"2", "1000", "2"}) || strings.Contains(p.query, "`id`") || strings.Contains(p.query, "COALESCE") {
			t.Fatalf("all-site hidden (NULL remains Unknown): %#v, %v", p, err)
		}
	})
	t.Run("no-other-action-or-strengthened-predicate", func(t *testing.T) {
		for _, source := range []string{"delete from wap_link where id=7", "update wap_link set book_click=1 where userid=1000 and id=7", "update wap_link set book_top=1 where id=7", "update wap_link set book_good=1 where userid=1000 and book_good <>1", "update wap_link set ishidden=1 where userid=1000 and ishidden <>0", "update wap_link set book_top=1 where userid=1000 and id=7 and book_classid=8", "update wap_link set book_top=1 where userid=1000 and id=7 limit 1"} {
			if _, err := planWAPLinkAdminListWrite(x(source)); !errors.Is(err, ErrWAPLinkAdminListWritePending) || !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatalf("%q: %v", source, err)
			}
		}
	})
	t.Run("unmapped-destination-exceptions-pending", func(t *testing.T) {
		for _, assignment := range []string{"ishidden=32768", "ishidden=-32769", "book_top=2147483648", "book_good=-2147483649"} {
			if _, err := planWAPLinkAdminListWrite(x("update wap_link set " + assignment + " where userid=1000 and id=7")); !errors.Is(err, ErrWAPLinkAdminListWritePending) {
				t.Fatalf("%s: %v", assignment, err)
			}
		}
	})
	t.Run("normal-saved-main-remains-unaccepted", func(t *testing.T) {
		resolves := 0
		r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return &WAPBLLConnection{}, nil }}
		b, err := r.NewUserBLL(x("saved-main"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.UpdateWAPLinkAdminListSQL(context.Background(), x("update wap_link set book_top=1 where userid=1000 and id=7")); !errors.Is(err, ErrWAPLinkAdminListWritePending) || resolves != 1 {
			t.Fatalf("normal candidate activation or second Resolve: %v, %d", err, resolves)
		}
		var null *WAPUserBLL
		if _, err := null.UpdateWAPLinkAdminListSQL(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("null MainBLL: %v", err)
		}
	})
	t.Run("candidate-open-precedes-command-domain", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		c := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
		if _, err := c.executeWAPLinkAdminListQuery(context.Background(), x("unsupported")); err == nil || errors.Is(err, ErrWAPLinkAdminListWritePending) {
			t.Fatalf("plan preceded closed pool Open: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
