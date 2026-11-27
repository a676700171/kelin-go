package repository

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReplyGuardReadOriginalSQL(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_reply_guard_sql_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "735570DFC90915B1D3530EDBDE192F10DF532F6842FD0EEF12997A865633953A" {
		t.Fatal("original SQL receipt changed")
	}
	var fixture struct {
		Version int
		Before  int `json:"source_count_before"`
		After   int `json:"source_count_after"`
		Cases   []struct {
			Name, Kind, Date, LockDate, Literal string
			Rows                                []struct{ Added, DD string }
			Error                               *int `json:"error_number"`
			DD                                  *string
			Included, Matched                   int
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.Before != 0 || fixture.After != 0 || len(fixture.Cases) != 71 {
		t.Fatal("source receipt count differs")
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			switch tc.Kind {
			case "add":
				n, err := strconv.ParseInt(tc.LockDate, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				added, err := replyGuardDateAdd(tc.Date, n)
				if tc.Error != nil {
					var sqlError interface{ SQLNumber() int }
					if !errors.As(err, &sqlError) || sqlError.SQLNumber() != *tc.Error {
						t.Fatal("original arithmetic exception differs", err, tc.Error)
					}
					return
				}
				if err != nil || len(tc.Rows) != 1 || added.Format("2006-01-02 15:04:05.000") != tc.Rows[0].Added {
					t.Fatal("original datetime+bigint differs", added, err, tc.Rows)
				}
				dd := replyGuardCivilDay(added) - replyGuardCivilDay(time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC))
				if strconv.FormatInt(dd, 10) != tc.Rows[0].DD {
					t.Fatal("original dd differs", dd, tc.Rows[0].DD)
				}
			case "membership":
				if tc.DD == nil {
					if tc.Included != 0 {
						t.Fatal("NULL membership")
					}
					return
				}
				d, err := replyGuardDateTime(tc.Date)
				if err != nil {
					t.Fatal(err)
				}
				dd := replyGuardCivilDay(time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)) - replyGuardCivilDay(d)
				included := 0
				if dd < 1 {
					included = 1
				}
				if strconv.FormatInt(dd, 10) != *tc.DD || included != tc.Included {
					t.Fatal("future/date boundary membership differs", dd, included)
				}
			case "integer":
				n, err := replyGuardRawInteger(legacy.TextFromString(tc.Literal))
				if err != nil {
					t.Fatal(err)
				}
				matched := 0
				if n == 23 {
					matched = 1
				}
				if matched != tc.Matched {
					t.Fatal("source raw integer comparison differs", n, tc.Matched)
				}
			default:
				t.Fatal("unknown original SQL case")
			}
		})
	}
}

func TestWAPReplyGuardReadPlansAndPending(t *testing.T) {
	for _, raw := range []string{"", "'1'", "1.0", "1e0", "1;select 2", "23\x00", "9223372036854775808", "- 1", "１"} {
		if _, err := replyGuardRawInteger(legacy.TextFromString(raw)); !errors.Is(err, auth.ErrWAPReplyGuardPending) {
			t.Fatal("unproved raw literal not pending", raw, err)
		}
	}
	for _, sql := range []string{
		replyGuardTodayPrefix + "1000' and userid=23 and bookid=101",
		replyGuardDailyPrefix + "1000' and userid= +00023 " + replyGuardDailySuffix,
		replyGuardDailyBBSPrefix + "1000 and book_pub='23'" + replyGuardDailyBBSSuffix,
		replyGuardLockPrefix + "1000 and (classid=8 or classid=0) and lockuserid=23",
	} {
		if _, err := planWAPReplyGuard(legacy.TextFromString(sql)); err != nil {
			t.Fatal("original plan rejected", sql, err)
		}
	}
	for _, sql := range []string{"", "select 1", replyGuardDailyPrefix + "1000' and userid=1.5" + replyGuardDailySuffix, replyGuardLockPrefix + "1000 and (classid=8 or classid=0) and lockuserid=23 ORDER BY id"} {
		if _, err := planWAPReplyGuard(legacy.TextFromString(sql)); !errors.Is(err, auth.ErrWAPReplyGuardPending) {
			t.Fatal("unknown shape not pending", sql, err)
		}
	}
}
