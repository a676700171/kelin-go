package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPLinkAdminListScopedReviewCandidate(t *testing.T) {
	ctx := context.Background()
	x := legacy.TextFromString
	const prefix = "UPDATE `wap_link` SET `ishidden`=CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND "
	const single = "update wap_link set ishidden=0 where userid=+01000 and id=7"
	const bulk = "update wap_link set ishidden=0 where userid=1000 and ishidden <>0"
	for _, tt := range []struct {
		name, command, where string
		site, class          int64
		args                 []driver.Value
		matched              int64
	}{
		{"class-single", single, "`id`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=?", 1000, 8, []driver.Value{"0", "1000", "7", int64(8)}, 1},
		{"class-bulk", bulk, "`ishidden`<>CAST(? AS DECIMAL(38,0)) AND `book_classid`=?", 1000, 8, []driver.Value{"0", "1000", "0", int64(8)}, 2},
		{"site-bulk", bulk, "`ishidden`<>CAST(? AS DECIMAL(38,0))", 1000, 0, []driver.Value{"0", "1000", "0"}, 3},
		{"cross-site", single, "", 2000, 8, nil, 0},
		{"missing-site", single, "", 0, 8, nil, 0},
		{"invalid-class", single, "", 1000, -1, nil, 0},
		{"input-class-predicate", single + " and book_classid=9", "", 1000, 8, nil, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			saved, mock := userVisitReadTestConnection(t)
			saved.userVisitWriteFoundRows = true
			resolves := 0
			r := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
				resolves++
				if name.String() != "saved-main" || resolves != 1 {
					t.Fatalf("unexpected review owner lookup: %q (%d)", name.String(), resolves)
				}
				return saved, nil
			}}
			b, err := r.NewUserBLL(x("saved-main"))
			if err != nil {
				t.Fatal(err)
			}
			if tt.where != "" {
				expectLinkAdminDelGuard(mock)
				mock.ExpectExec(regexp.QuoteMeta(prefix + tt.where)).WithArgs(tt.args...).WillReturnResult(sqlmock.NewResult(0, tt.matched))
			}
			got, err := b.UpdateWAPLinkAdminListSQLForScopeCandidate(ctx, x(tt.command), tt.site, tt.class)
			if tt.where == "" {
				if got != 0 || !errors.Is(err, ErrWAPLinkAdminListWritePending) {
					t.Fatalf("scope failure: got %d, %v", got, err)
				}
			} else if err != nil || got != tt.matched {
				t.Fatalf("review: got %d, %v, want %d matched rows", got, err, tt.matched)
			}
			if resolves != 1 {
				t.Fatalf("review re-resolved saved MainBLL: %d", resolves)
			}
		})
	}
}
