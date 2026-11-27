package repository

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceFriendWriteGetModelNullableVersusList(t *testing.T) {
	c, m := referenceMemberMock(t)
	b := &WAPReferenceFriendListBLL{summary: &WAPReferenceUserInfoBLL{connection: c, kind: "wap_friends"}}
	m.ExpectQuery(regexp.QuoteMeta(referenceFriendGetSQL)).WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "userid", "frienduserid", "friendusername", "friendnickname", "rank", "addtime", "friendtype", "HangBiaoShi"}).AddRow(7, 1000, 23, nil, nil, nil, nil, nil, nil, nil))
	v, err := b.GetModel(context.Background(), 7)
	if err != nil || v.ID != 7 || v.FriendUserID != 0 || v.FriendUsername == nil || v.FriendNickname == nil || v.AddTime.Ticks != 0 || v.HangBiaoShi != 0 {
		t.Fatal(v, err)
	}
}

func TestWAPReferenceFriendWriteUpdateAllFieldsAndZeroRows(t *testing.T) {
	c, m := referenceMemberMock(t)
	b := &WAPReferenceFriendListBLL{summary: &WAPReferenceUserInfoBLL{connection: c, kind: "wap_friends"}}
	x := legacy.TextFromString
	date, err := referenceUserInfoDate(x("2026-11-09 10:11:12.345"))
	if err != nil {
		t.Fatal(err)
	}
	v := &auth.WAPReferenceFriendListItem{ID: 7, SiteID: 1000, UserID: 23, FriendUserID: 24, FriendUsername: x("remark"), FriendNickname: x("nickname"), Rank: 5, AddTime: date, FriendType: 2, HangBiaoShi: 8}
	// GetModel performs DateTime.ToString() then Parse, dropping fractions.
	if date.Ticks%10000000 != 0 {
		t.Fatal("DAL general date unexpectedly retained fractions", date)
	}
	m.ExpectExec(regexp.QuoteMeta(referenceFriendUpdateSQL)).WithArgs(1000, 23, 24, "remark", "nickname", 5, "2026-11-09 10:11:12.000", 2, 8, 7).WillReturnResult(sqlmock.NewResult(0, 0))
	if err := b.Update(context.Background(), v); err != nil {
		t.Fatal(err)
	}
	// A directly assigned DateTime still uses the original 300 Hz parameter.
	v.AddTime.Ticks += 3450000
	m.ExpectExec(regexp.QuoteMeta(referenceFriendUpdateSQL)).WithArgs(1000, 23, 24, "remark", "nickname", 5, "2026-11-09 10:11:12.347", 2, 8, 7).WillReturnResult(sqlmock.NewResult(0, 0))
	if err := b.Update(context.Background(), v); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(referenceFriendUpdateSQL, "WHERE `siteid`") {
		t.Fatal("invented DAL ownership predicate")
	}
}

func TestWAPReferenceFriendWriteUpdateProviderBoundaries(t *testing.T) {
	for _, field := range []string{"rank", "type", "hang", "date", "surrogate", "width"} {
		t.Run(field, func(t *testing.T) {
			c, _ := referenceMemberMock(t)
			b := &WAPReferenceFriendListBLL{summary: &WAPReferenceUserInfoBLL{connection: c}}
			date, _ := referenceUserInfoDate(legacy.TextFromString("2026-11-09 12:00:00"))
			v := &auth.WAPReferenceFriendListItem{AddTime: date}
			switch field {
			case "rank":
				v.Rank = math.MaxInt32 + 1
			case "type":
				v.FriendType = math.MinInt32 - 1
			case "hang":
				v.HangBiaoShi = math.MaxInt32 + 1
			case "date":
				v.AddTime = legacy.CLRDateTimeValue{}
			case "surrogate":
				v.FriendUsername = legacy.Text{0xd800}
			case "width":
				v.FriendNickname = legacy.TextFromString(strings.Repeat("\U0001f600", 26))
			}
			if err := b.Update(context.Background(), v); err == nil {
				t.Fatal(field)
			}
		})
	}
}

func TestWAPReferenceFriendWriteDeleteScopedQueries(t *testing.T) {
	c, m := referenceMemberMock(t)
	for _, all := range []bool{false, true} {
		q := referenceFriendDeleteSQL
		if all {
			q = referenceFriendClearSQL
		}
		m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(1000, 23, 5).WillReturnResult(sqlmock.NewResult(0, 0))
		if err := c.DeleteReferenceFriend(context.Background(), 1000, 23, 5, all); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPReferenceFriendWriteInsertAutocommitAndFailure(t *testing.T) {
	for _, kind := range []string{"insert", "duplicate", "read-error", "write-error"} {
		t.Run(kind, func(t *testing.T) {
			c, m := referenceMemberMock(t)
			boom := errors.New(kind)
			r := sqlmock.NewRows([]string{"present"})
			if kind == "duplicate" {
				r.AddRow(1)
			}
			e := m.ExpectQuery(regexp.QuoteMeta(referenceFriendExistsSQL)).WithArgs(1000, 23, 24, 0)
			if kind == "read-error" {
				e.WillReturnError(boom)
			} else {
				e.WillReturnRows(r)
			}
			if kind == "insert" || kind == "write-error" {
				e := m.ExpectExec(regexp.QuoteMeta(referenceFriendInsertSQL())).WithArgs(1000, 23, 24, strings.Repeat("x", 30), 0)
				if kind == "write-error" {
					e.WillReturnError(boom)
				} else {
					e.WillReturnResult(sqlmock.NewResult(7, 1))
				}
			}
			ok, err := c.InsertReferenceFriend(context.Background(), 1000, 23, 24, legacy.TextFromString(strings.Repeat("x", 31)), 0)
			if ok != (kind == "insert") || strings.HasSuffix(kind, "error") != (err == boom) {
				t.Fatal(ok, err)
			}
		})
	}
}

func TestWAPReferenceFriendWriteMessageBoundedParameters(t *testing.T) {
	c, m := referenceMemberMock(t)
	m.ExpectExec(regexp.QuoteMeta(referenceFriendMessageSQL())).WithArgs(1000, 23, strings.Repeat("n", 30), strings.Repeat("t", 200), "full-content", 24).WillReturnResult(sqlmock.NewResult(7, 1))
	if err := c.InsertReferenceFriendMessage(context.Background(), 1000, 23, legacy.TextFromString(strings.Repeat("n", 40)), legacy.TextFromString(strings.Repeat("t", 210)), legacy.TextFromString("full-content"), 24); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceFriendWriteTodayCountSourcePredicate(t *testing.T) {
	c, m := referenceMemberMock(t)
	q := referenceFriendTodaySQL()
	if !strings.Contains(q, "`friendtype`=0") || strings.Contains(q, "<=") || !strings.Contains(q, "DATE(TIMESTAMPADD(") {
		t.Fatal(q)
	}
	for _, value := range []any{nil, "invalid", "7"} {
		m.ExpectQuery(regexp.QuoteMeta(q)).WithArgs(1000, 23).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(value))
		n, err := c.ReferenceFriendTodayCount(context.Background(), 1000, 23)
		want := int64(0)
		if value == "7" {
			want = 7
		}
		if err != nil || n != want {
			t.Fatal(value, n, err)
		}
	}
}
