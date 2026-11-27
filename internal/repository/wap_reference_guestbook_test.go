package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceGuestbookPageSQLBoundedOriginalColumns(t *testing.T) {
	for _, tc := range []struct {
		size, page        int64
		order             int32
		limit, start, end int64
	}{{10, 1, 1, 10, 1, 10}, {20, 100, 0, 2000, 1981, 2000}, {0, 0, 1, 1, 1, 1}, {30, 101, -1, 2000, 1981, 2000}} {
		query, args := referenceGuestbookPageSQL(1000, 42, tc.size, tc.page, tc.order)
		if args[0] != int64(1000) || args[1] != int64(42) || args[2] != tc.limit || args[3] != tc.start || args[4] != tc.end || strings.Contains(query, "hangbiaoshi") || strings.Contains(query, "COUNT") {
			t.Fatal(query, args)
		}
		direction := "DESC"
		if tc.order == 0 {
			direction = "ASC"
		}
		if strings.Count(query, "ORDER BY `id` "+direction) != 2 || !strings.Contains(query, "ROW_NUMBER() OVER") {
			t.Fatal(query)
		}
	}
}

func TestWAPReferenceGuestbookMapperFallbackVersusMissingColumn(t *testing.T) {
	x := legacy.TextFromString
	date, err := referenceUserInfoDate(x("2026-11-09 12:34:56.345"))
	if err != nil {
		t.Fatal(err)
	}
	row := referenceUserInfoRow{}
	for _, name := range []string{"id", "siteid", "userid", "fromuserid", "fromnickname", "content", "addtime", "ischeck"} {
		row[name] = sql.NullString{}
	}
	row["id"] = sql.NullString{String: "9223372036854775808", Valid: true}
	row["siteid"] = sql.NullString{String: " +1000 ", Valid: true}
	row["content"] = sql.NullString{String: "<b>raw</b>", Valid: true}
	clock := 0
	item, err := mapReferenceGuestbookPage(row, func() (legacy.CLRDateTimeValue, error) { clock++; return date, nil })
	if err != nil || item.ID != 0 || item.SiteID != 1000 || item.FromNickname == nil || item.Content.String() != "<b>raw</b>" || item.AddTime != date || clock != 1 {
		t.Fatal(item, err, clock)
	}
	row["addtime"] = sql.NullString{String: "2026-11-09 12:34:56.345", Valid: true}
	item, err = mapReferenceGuestbookPage(row, nil)
	if err != nil || item.AddTime.Ticks%10000000 != 0 {
		t.Fatal(item, err)
	}
	delete(row, "content")
	if _, err = mapReferenceGuestbookPage(row, nil); err == nil {
		t.Fatal("missing column silently defaulted")
	}
}

func TestWAPReferenceGuestbookPageActualCommandAndNilEmpty(t *testing.T) {
	c, m := referenceMemberMock(t)
	query, _ := referenceGuestbookPageSQL(1000, 42, 10, 1, 1)
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(1000, 42, 10, 1, 10).WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "userid", "fromuserid", "fromnickname", "content", "addtime", "ischeck"}))
	rows, err := c.ReferenceGuestbookPage(context.Background(), 1000, 42, 10, 1, 1, nil)
	if err != nil || rows != nil {
		t.Fatal(rows, err)
	}
}

func TestWAPReferenceGuestbookCountAndPostInsertIdentity(t *testing.T) {
	for _, branch := range []string{"ok", "count-overflow", "insert-failure", "identity-overflow"} {
		t.Run(branch, func(t *testing.T) {
			c, m := referenceMemberMock(t)
			b := &WAPReferenceGuestbookBLL{connection: c}
			if strings.HasPrefix(branch, "count") {
				m.ExpectQuery(regexp.QuoteMeta(referenceGuestbookTodaySQL())).WithArgs(1000, 23).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(math.MaxInt32) + 1))
				if _, err := b.TodayCount(context.Background(), 1000, 23); !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal(err)
				}
				return
			}
			x := legacy.TextFromString
			date, err := referenceUserInfoDate(x("2026-11-09 12:34:56"))
			if err != nil {
				t.Fatal(err)
			}
			date.Ticks += 3450000
			item := &auth.WAPReferenceGuestbookItem{SiteID: 1000, UserID: 42, FromUserID: 23, FromNickname: x("actor"), Content: x("<b>content</b>"), AddTime: date, IsCheck: 1}
			exec := m.ExpectExec(regexp.QuoteMeta(referenceGuestbookInsertSQL)).WithArgs(1000, 42, 23, "actor", "<b>content</b>", "2026-11-09 12:34:56.347", 1)
			failure := errors.New("insert failed")
			if branch == "insert-failure" {
				exec.WillReturnError(failure)
			} else {
				exec.WillReturnResult(sqlmock.NewResult(42, 1))
				id := int64(42)
				if branch == "identity-overflow" {
					id = int64(math.MaxInt32) + 1
				}
				m.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(id))
			}
			id, err := b.Add(context.Background(), item)
			switch branch {
			case "ok":
				if err != nil || id != 42 {
					t.Fatal(id, err)
				}
			case "insert-failure":
				if err != failure {
					t.Fatal(err)
				}
			case "identity-overflow":
				if !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestWAPReferenceGuestbookParametersRejectUnprovenConversions(t *testing.T) {
	x := legacy.TextFromString
	date, err := referenceUserInfoDate(x("2026-11-09 12:34:56"))
	if err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"wide", "surrogate", "null", "smallint", "date"} {
		item := &auth.WAPReferenceGuestbookItem{FromNickname: x("actor"), Content: x("body"), AddTime: date}
		switch branch {
		case "wide":
			item.FromNickname = x(strings.Repeat("n", 51))
		case "surrogate":
			item.Content = legacy.Text{0xd800}
		case "null":
			item.FromNickname = nil
		case "smallint":
			item.IsCheck = 32768
		case "date":
			item.AddTime = legacy.CLRDateTimeValue{}
		}
		if _, err := referenceGuestbookParameters(item); err == nil {
			t.Fatal(branch)
		}
	}
}
