package repository

import (
	"context"
	"slices"
	"testing"
)

func TestNativeAdminQQSuffixPredicateRetainsOriginalFieldAndPattern(t *testing.T) {
	for _, qq := range []string{"", "000123", "12%_3", `a\b`} {
		where, args, err := adminUserSearchSQL(AdminUserSearch{SiteID: 7, QQ: qq}, nil)
		want, wantArgs := "1=1 AND u.siteid=?", []any{int64(7)}
		if qq != "" {
			want += " AND u.aihao LIKE ?"
			wantArgs = append(wantArgs, "%"+qq)
		}
		if err != nil || where != want || !slices.Equal(args, wantArgs) {
			t.Fatal(qq, where, args, err)
		}
	}
}

// The schema is the existing captured 71-column fixture, not a newly queried
// database or a synthetic QQ column. This does not qualify live MySQL LIKE.
func TestNativeAdminQQDirectReaderUsesCaptured71ColumnSchema(t *testing.T) {
	r, mock := nativeDirectUsersTestRepository(t)
	ddl := nativeDirectUsersTestDDL(t, "user", true)
	columns := nativeDefaultsSchemaColumns(ddl)
	if len(columns) != 71 || !slices.Contains(columns, "aihao") || slices.Contains(columns, "QQ") {
		t.Fatal("actual user schema mapping changed", columns)
	}
	search := AdminUserSearch{SiteID: 7, QQ: "000123", Page: 1, PageSize: 15, Sort: "userid"}
	where, args, err := adminUserSearchSQL(search, nil)
	if err != nil || where != "1=1 AND u.siteid=? AND u.aihao LIKE ?" || !slices.Equal(args, []any{int64(7), "%000123"}) {
		t.Fatal(where, args, err)
	}
	nativeDirectUsersTestStart(mock, ddl)
	nativeDirectUsersTestCount(mock, where, args, 2)
	nativeDirectUsersTestList(mock, search, where, "userid", args, 1, nativeDirectUsersTestRow(72), nativeDirectUsersTestRow(71)).RowsWillBeClosed()
	nativeDirectUsersTestCount(mock, where, args, 2)
	nativeDirectUsersTestEnd(mock, ddl)
	users, total, page, err := r.AdminManagedUsers(context.Background(), search)
	if err != nil || len(users) != 2 || total != 2 || page != 1 || users[0].UserID != 72 || users[1].UserID != 71 {
		t.Fatal(users, total, page, err)
	}
}
