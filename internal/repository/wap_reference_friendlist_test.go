package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func friendListQuery(size, page, total int64, incoming bool) auth.WAPReferenceUserInfoListQuery {
	x := legacy.TextFromString
	where := " siteid= 1000 and  userid=1001 and friendtype=0"
	if incoming {
		where = " siteid= 1000 and frienduserid=1001"
	}
	return auth.WAPReferenceUserInfoListQuery{Size: size, Page: page, Total: total, Where: x(where), Fields: x("*"), Order: x("id"), Direction: 1}
}

func TestWAPReferenceFriendListStoragePredicates(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		raw, where string
		incoming   bool
		args       []any
	}{
		{" siteid= 01000 and  userid=+1001 and friendtype=2", "`siteid`=? AND `userid`=? AND `friendtype`=?", false, []any{int64(1000), int64(1001), int64(2)}},
		{" siteid= 1000 and  userid=1001 and friendtype=5 and  frienduserid = 23 ", "`siteid`=? AND `userid`=? AND `friendtype`=? AND `frienduserid`=?", false, []any{int64(1000), int64(1001), int64(5), int64(23)}},
		{" siteid= 1000 and frienduserid=1001 and  userid = 23 ", "`siteid`=? AND `frienduserid`=? AND `userid`=?", true, []any{int64(1000), int64(1001), int64(23)}},
	} {
		where, args, err := referenceFriendListWhere(x(tc.raw), tc.incoming)
		if err != nil || where != tc.where || !reflect.DeepEqual(args, tc.args) {
			t.Fatal(tc, where, args, err)
		}
	}
	for _, bad := range []string{" siteid= 1000 and  userid=1001 and friendtype=4", "siteid=1000", " siteid= 1000 and frienduserid=1001 OR 1=1", " siteid= 1000 and frienduserid=9223372036854775808"} {
		for _, incoming := range []bool{false, true} {
			if _, _, err := referenceFriendListWhere(x(bad), incoming); !errors.Is(err, auth.ErrWAPReferenceFriendListPending) {
				t.Fatal(bad, err)
			}
		}
	}
}

func TestWAPReferenceFriendListStorageNestedTOP(t *testing.T) {
	for _, incoming := range []bool{false, true} {
		for _, tc := range []struct{ size, page, total, inner, returned int64 }{{10, 1, 21, 10, 10}, {10, 3, 21, 30, 1}, {10, 1, 3, 10, 3}, {10, 0, 0, 0, 10}} {
			query, args, err := referenceFriendListSQL(friendListQuery(tc.size, tc.page, tc.total, incoming), incoming)
			want := []any{int64(1000), int64(1001)}
			if !incoming {
				want = append(want, int64(0))
			}
			want = append(want, tc.inner, tc.returned)
			if err != nil || !reflect.DeepEqual(args, want) || strings.Count(query, "SELECT * FROM") != 3 || strings.Contains(query, "OFFSET") || !strings.Contains(query, "ORDER BY `id` ASC,`HangBiaoShi` DESC") {
				t.Fatal(tc, query, args, err)
			}
			if strings.Contains(query, "`wap_friends_view`") != incoming {
				t.Fatal(query)
			}
		}
	}
	for _, tc := range []struct{ size, page, total int64 }{{10, 1, 2147483648}, {2147483648, 1, 0}, {10, 2147483648, 0}, {2147483647, 2, 0}, {1, 2147483647, -1}, {10, 3, 1}, {10, -1, 1}} {
		if _, _, err := referenceFriendListSQL(friendListQuery(tc.size, tc.page, tc.total, false), false); err == nil {
			t.Fatal(tc)
		}
	}
}

func friendListRow() referenceUserInfoRow {
	r := referenceUserInfoRow{}
	for k, v := range map[string]string{"id": "5", "siteid": "1000", "userid": "1001", "frienduserid": "1002", "friendusername": " remark ", "friendnickname": "<b>raw</b>", "rank": "3", "addtime": "2026-11-09 10:11:12.345", "friendtype": "2", "hangbiaoshi": "ignored invalid value"} {
		r[k] = sql.NullString{String: v, Valid: true}
	}
	return r
}

func TestWAPReferenceFriendListStorageStrictMapper(t *testing.T) {
	v, err := mapReferenceFriendListItem(friendListRow())
	if err != nil || v.ID != 5 || v.SiteID != 1000 || v.UserID != 1001 || v.FriendUserID != 1002 || v.Rank != 3 || v.FriendType != 2 || v.HangBiaoShi != 0 || v.FriendUsername.String() != " remark " || v.FriendNickname.String() != "<b>raw</b>" || v.AddTime.Ticks == 0 {
		t.Fatal(v, err)
	}
	for _, field := range []string{"id", "siteid", "userid", "frienduserid", "friendusername", "friendnickname", "rank", "addtime", "friendtype"} {
		t.Run(field, func(t *testing.T) {
			r := friendListRow()
			delete(r, field)
			if _, err := mapReferenceFriendListItem(r); err == nil {
				t.Fatal("missing column accepted")
			}
			r = friendListRow()
			r[field] = sql.NullString{}
			v, err := mapReferenceFriendListItem(r)
			if field == "friendusername" || field == "friendnickname" {
				if err != nil || v == nil {
					t.Fatal(v, err)
				}
			} else if err == nil {
				t.Fatal("strict parse of DBNull silently skipped")
			}
		})
	}
	r := friendListRow()
	r["id"] = sql.NullString{String: "bad", Valid: true}
	delete(r, "rank")
	var col *UserInfoColumnError
	if _, err := mapReferenceFriendListItem(r); !errors.As(err, &col) || col.Column != "id" {
		t.Fatal(err)
	}
}

func TestWAPReferenceFriendListStorageCountAndNull(t *testing.T) {
	for _, incoming := range []bool{false, true} {
		c, m := referenceMemberMock(t)
		b := &WAPReferenceFriendListBLL{summary: &WAPReferenceUserInfoBLL{connection: c, kind: "wap_friends"}}
		q := friendListQuery(10, 0, 0, incoming)
		where, args, _ := referenceFriendListWhere(q.Where, incoming)
		values := make([]driver.Value, len(args))
		for i, v := range args {
			values[i] = v
		}
		table, field, condition := "wap_friends", "*", q.Where
		if incoming {
			table, field = "wap_friends_view", "`id`"
			condition = legacy.TextFromString("select count(id) as n from wap_friends_VIEW where " + q.Where.String())
		}
		m.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(" + field + ") FROM `" + table + "` WHERE " + where)).WithArgs(values...).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
		if n, err := b.Count(context.Background(), condition, incoming); err != nil || n != 0 {
			t.Fatal(n, err)
		}
		query, args, _ := referenceFriendListSQL(q, incoming)
		values = make([]driver.Value, len(args))
		for i, v := range args {
			values[i] = v
		}
		m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(values...).WillReturnRows(sqlmock.NewRows([]string{"id"}))
		if rows, err := b.List(context.Background(), q, incoming); err != nil || rows != nil {
			t.Fatal(rows, err)
		}
	}
}

func TestWAPReferenceFriendListStorageNoPartialMapping(t *testing.T) {
	c, m := referenceMemberMock(t)
	b := &WAPReferenceFriendListBLL{summary: &WAPReferenceUserInfoBLL{connection: c}}
	q := friendListQuery(10, 1, 2, false)
	query, args, _ := referenceFriendListSQL(q, false)
	values := make([]driver.Value, len(args))
	for i, v := range args {
		values[i] = v
	}
	rows := sqlmock.NewRows([]string{"id", "siteid", "userid", "frienduserid", "friendusername", "friendnickname", "rank", "addtime", "friendtype", "HangBiaoShi"})
	rows.AddRow(2, 1000, 1001, 1002, "", "raw", 0, "2026-11-09 10:11:12", 0, 1).AddRow(1, 1000, 1001, 1003, "", "raw", 0, nil, 0, 2)
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(values...).WillReturnRows(rows)
	if got, err := b.List(context.Background(), q, false); err == nil || got != nil {
		t.Fatal(got, err)
	}
}

func TestWAPReferenceFriendListStorageNickname(t *testing.T) {
	x := legacy.TextFromString
	c, m := referenceMemberMock(t)
	for _, raw := range []string{"name", "-1", "-0", "", "9223372036854775808"} {
		got, err := c.ReferenceFriendNickname(context.Background(), x("badsite"), x(raw))
		if err != nil || got.String() != raw {
			t.Fatal(raw, got, err)
		}
	}
	for _, kind := range []string{"first", "null", "empty"} {
		rows := sqlmock.NewRows([]string{"nickname"})
		if kind == "first" {
			rows.AddRow("<raw>").AddRow("second")
		}
		if kind == "null" {
			rows.AddRow(nil)
		}
		m.ExpectQuery(regexp.QuoteMeta("SELECT `nickname` FROM `user` WHERE `siteid`=? AND `userid`=?")).WithArgs(int64(1000), int64(1001)).WillReturnRows(rows)
		got, err := c.ReferenceFriendNickname(context.Background(), x("1000"), x("1001"))
		want := ""
		if kind == "first" {
			want = "<raw>"
		}
		if err != nil || got.String() != want || got == nil {
			t.Fatal(kind, got, err)
		}
	}
}
