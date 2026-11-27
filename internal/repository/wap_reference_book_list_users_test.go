package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookListUsersSourceLiteralPlan(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"siteid=1000 and userid in(0)", "0"},
		{"siteid=1000 and userid in(1000,1000,1058,0)", "1000,1000,1058,0"},
		{"siteid= +01000 and userid in( +001000 ,\t-2\r\n,0,0)", "1000,-2,0,0"},
		{"siteid=1000 and userid in(-9223372036854775808,9223372036854775807,0)", "-9223372036854775808,9223372036854775807,0"},
	} {
		query, args, err := referenceBookListUsersPlan(legacy.TextFromString(tc.source))
		want := "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(" + tc.want + ")"
		if err != nil || query != want || !reflect.DeepEqual(args, []any{int64(1000)}) {
			t.Fatalf("source=%q query=%q args=%v err=%v", tc.source, query, args, err)
		}
	}
	values := strings.Repeat("1000,", 65536) + "0"
	query, _, err := referenceBookListUsersPlan(legacy.TextFromString("siteid=1000 and userid in(" + values + ")"))
	if err != nil || strings.Count(query, "?") != 1 || !strings.Contains(query, values) {
		t.Fatal("source batch was truncated, deduplicated or limited by ID placeholders", err)
	}
}

func TestWAPReferenceBookListUsersUnknownConditionsStayPending(t *testing.T) {
	for _, raw := range []string{
		"siteid=1000 and userid in(,0)", "siteid=1000 and userid in(1000)",
		"siteid=1000 and userid in(1.5,0)", "siteid=1000 and userid in(1e3,0)",
		"siteid=1000 and userid in(1+2,0)", "siteid=1000 and userid in(9223372036854775808,0)",
		"siteid=1000 and userid in(1,0); SELECT 1", "siteid=1000 OR 1=1 and userid in(0)",
		"siteid=1000 and userid in(\u30001000,0)",
	} {
		query, args, err := referenceBookListUsersPlan(legacy.TextFromString(raw))
		if query != "" || args != nil || !errors.Is(err, auth.ErrWAPBootstrapPending) {
			t.Fatalf("unqualified source condition escaped: %q %q %v %v", raw, query, args, err)
		}
	}
	if _, _, err := referenceBookListUsersPlan(nil); !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatal("nil source condition", err)
	}
}

func TestWAPReferenceBookListUsersSavedBatchAndFullMapper(t *testing.T) {
	b, _, mock := referenceReplyUsersBLL(t)
	query := "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(1000,1000,0)"
	mock.ExpectQuery(query).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows(nil,
		map[string]driver.Value{"userid": "0", "nickname": "sentinel-row"},
		map[string]driver.Value{"userid": "1000", "nickname": "first"},
		map[string]driver.Value{"userid": "1000", "nickname": "duplicate"},
	)).RowsWillBeClosed()
	users, err := b.GetReferenceBookListUsers(context.Background(), legacy.TextFromString("siteid=1000 and userid in(1000,1000,0)"))
	if err != nil || len(users) != 3 || users[0].UserID != 0 || users[1].Nickname.String() != "first" || users[2].Nickname.String() != "duplicate" || users[1] == users[2] {
		t.Fatalf("source result order/duplicates changed: %+v %v", users, err)
	}
	if users[1].Money != 101 || users[1].IDName.String() != "i.png#abc" || users[1].MaxPerPageContent != 100 {
		t.Fatal("complete source mapper was replaced with display-only columns")
	}
}

func TestWAPReferenceBookListUsersEmptySourceListStillQueries(t *testing.T) {
	b, _, mock := referenceReplyUsersBLL(t)
	query := "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(0)"
	mock.ExpectQuery(query).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows(nil)).RowsWillBeClosed()
	users, err := b.GetReferenceBookListUsers(context.Background(), legacy.TextFromString("siteid=1000 and userid in(0)"))
	if err != nil || len(users) != 0 {
		t.Fatalf("empty source list: %v %v", users, err)
	}
}
