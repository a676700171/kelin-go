package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func activityQuery(size, page, total int64) auth.WAPReferenceUserInfoListQuery {
	t := legacy.TextFromString
	return auth.WAPReferenceUserInfoListQuery{Size: size, Page: page, Total: total, Where: t(" siteid=1000 and oper_type=1 and oper_userid=1001"), Fields: t("*"), Order: t("id"), Direction: 1}
}

func TestWAPReferenceActivityThreeLevelTOPAndNoRecount(t *testing.T) {
	for _, tc := range []struct{ size, page, total, inner, returned int64 }{{10, 1, 21, 10, 10}, {10, 2, 21, 20, 10}, {10, 3, 21, 30, 1}, {10, 1, 3, 10, 3}, {10, 0, 0, 0, 10}, {0, 1, 0, 0, 0}} {
		q, args, err := referenceActivityListSQL(activityQuery(tc.size, tc.page, tc.total))
		if err != nil || !reflect.DeepEqual(args, []any{int64(1000), int64(1001), tc.inner, tc.returned}) {
			t.Fatal(tc, args, err)
		}
		if strings.Count(q, "SELECT * FROM") != 3 || strings.Count(q, "LIMIT ?") != 2 || strings.Contains(q, "OFFSET") || !strings.Contains(q, "ORDER BY `id` ASC,`HangBiaoShi` DESC") {
			t.Fatal(q)
		}
	}
}

func TestWAPReferenceActivityFriendsConditionAndNumericSpelling(t *testing.T) {
	x := legacy.TextFromString
	where, args, err := referenceActivityWhere(x("siteid=01000 and oper_type=1 and oper_userid in(select frienduserid from wap_friends where siteid=1000 and friendtype=0 and userid=+1001) "))
	if err != nil || !reflect.DeepEqual(args, []any{int64(1000), int64(1000), int64(1001)}) || !strings.Contains(where, "IN (SELECT `frienduserid`") {
		t.Fatal(where, args, err)
	}
	for _, bad := range []string{" siteid=1000 and oper_type=2 and oper_userid=1001", " siteid=1000 and oper_type=1 and oper_userid=1 OR 1=1", " siteid=1000 and oper_type=1 and oper_userid=9223372036854775808"} {
		if _, _, err := referenceActivityWhere(x(bad)); !errors.Is(err, auth.ErrWAPReferenceActivityPending) {
			t.Fatal(bad, err)
		}
	}
}

func TestWAPReferenceActivitySQLInt32Boundaries(t *testing.T) {
	for _, tc := range []struct{ size, page, total int64 }{{10, 1, 2147483648}, {2147483648, 1, 0}, {10, 2147483648, 0}, {2147483647, 2, 0}, {1, 2147483647, -1}, {10, 3, 1}, {10, -1, 1}} {
		if _, _, err := referenceActivityListSQL(activityQuery(tc.size, tc.page, tc.total)); err == nil {
			t.Fatal(tc)
		}
	}
}

func activityRow() referenceUserInfoRow {
	r := referenceUserInfoRow{}
	for k, v := range map[string]string{"id": "9", "siteid": "1000", "oper_userid": "1001", "oper_nickname": "<b>raw</b>", "oper_type": "1", "log_info": "<a>[sid]</a>", "oper_ip": "127.0.0.1", "oper_time": "2026-11-09 11:00:01.123", "hangbiaoshi": "bad ignored column"} {
		r[k] = sql.NullString{String: v, Valid: true}
	}
	return r
}

func TestWAPReferenceActivityCompleteMapperAndFailureOrder(t *testing.T) {
	r := activityRow()
	v, err := mapReferenceActivityItem(r)
	if err != nil || v.ID != 9 || v.SiteID != 1000 || v.OperUserID != 1001 || v.OperType != 1 || v.HangBiaoShi != 0 || v.OperNickname.String() != "<b>raw</b>" || v.LogInfo.String() != "<a>[sid]</a>" {
		t.Fatal(v, err)
	}
	for _, field := range []string{"id", "siteid", "oper_userid", "oper_nickname", "oper_type", "log_info", "oper_ip", "oper_time"} {
		t.Run(field, func(t *testing.T) {
			r := activityRow()
			delete(r, field)
			if _, err := mapReferenceActivityItem(r); err == nil {
				t.Fatal("absent column silently accepted")
			}
			r = activityRow()
			r[field] = sql.NullString{}
			v, err := mapReferenceActivityItem(r)
			optional := field == "oper_type" || field == "oper_nickname" || field == "log_info" || field == "oper_ip"
			if optional && (err != nil || v == nil) || !optional && err == nil {
				t.Fatal(v, err)
			}
		})
	}
	r = activityRow()
	r["id"] = sql.NullString{String: "bad", Valid: true}
	delete(r, "oper_time")
	var column *UserInfoColumnError
	if _, err := mapReferenceActivityItem(r); !errors.As(err, &column) || column.Column != "id" {
		t.Fatal(err)
	}
}

func TestWAPReferenceActivitySavedConnectionCountAndNullList(t *testing.T) {
	c, m := referenceMemberMock(t)
	b := &WAPReferenceActivityBLL{summary: &WAPReferenceUserInfoBLL{connection: c, kind: "wap_log"}}
	condition := activityQuery(10, 0, 0).Where
	m.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM `wap_log` WHERE `siteid`=? AND `oper_type`=1 AND `oper_userid`=?")).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	if n, err := b.Count(context.Background(), condition); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	q, args, err := referenceActivityListSQL(activityQuery(10, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	m.ExpectQuery(regexp.QuoteMeta(q)).WithArgs(args[0], args[1], args[2], args[3]).WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "oper_userid", "oper_nickname", "oper_type", "log_info", "oper_ip", "oper_time", "HangBiaoShi"}))
	rows, err := b.List(context.Background(), activityQuery(10, 0, 0))
	if err != nil || rows != nil {
		t.Fatal(rows, err)
	}
}

func TestWAPReferenceActivityMappingFailureDoesNotReturnPartialRows(t *testing.T) {
	c, m := referenceMemberMock(t)
	b := &WAPReferenceActivityBLL{summary: &WAPReferenceUserInfoBLL{connection: c, kind: "wap_log"}}
	q, args, _ := referenceActivityListSQL(activityQuery(10, 1, 2))
	rows := sqlmock.NewRows([]string{"id", "siteid", "oper_userid", "oper_nickname", "oper_type", "log_info", "oper_ip", "oper_time", "HangBiaoShi"})
	rows.AddRow(2, 1000, 1001, "raw", 1, "one", "ip", "2026-11-09 11:00:00", 4).AddRow(1, 1000, 1001, "raw", 1, "two", "ip", nil, 5)
	m.ExpectQuery(regexp.QuoteMeta(q)).WithArgs(args[0], args[1], args[2], args[3]).WillReturnRows(rows)
	got, err := b.List(context.Background(), activityQuery(10, 1, 2))
	if err == nil || got != nil {
		t.Fatal(got, err)
	}
}
