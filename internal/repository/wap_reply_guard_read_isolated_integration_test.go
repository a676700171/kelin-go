package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type replyGuardReadIsolatedReceipt struct {
	Name, Mode, Database string
	Session              uint64
	Result               int64
	Pending              bool
}

func replyGuardReadCache(connection *WAPBLLConnection) *auth.WAPCacheRuntime {
	return &auth.WAPCacheRuntime{Config: func(key legacy.Text) (legacy.Text, error) {
		if key.String() == "InstanceName" {
			return legacy.TextFromString("saved-test-instance"), nil
		}
		return legacy.TextFromString(""), nil
	}, Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return connection, nil }, Clock: func() (time.Time, error) { return time.Date(2000, 1, 1, 0, 0, 0, 0, legacy.Shanghai()), nil }}
}

// The approved owner creates/drops the random database. These fixtures are
// never inserted into kelin or the original read-only SQL Server derivative.
func TestWAPReplyGuardReadIsolatedGuards(t *testing.T) {
	var report []replyGuardReadIsolatedReceipt
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newWAPBBSReplyAddIsolation(t)
			ctx := context.Background()
			conn := s.acquire(t)
			defer conn.Close()
			if _, err := conn.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			clock := time.Date(2024, 2, 29, 0, 0, 2, 0, legacy.Shanghai())
			if _, err := conn.ExecContext(ctx, fmt.Sprintf("SET timestamp=%d.000000", clock.Unix())); err != nil {
				t.Fatal(err)
			}
			var catalog string
			if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil {
				t.Fatal(err)
			}
			conn.Close()
			connection := &WAPBLLConnection{CommandDB: s.db}
			cache := replyGuardReadCache(connection)
			steps := cache.ReplyGuardSteps(ctx)
			text := legacy.TextFromString
			fixtureExec := func(sql string, args ...any) {
				t.Helper()
				c := s.acquire(t)
				defer c.Close()
				if _, err := c.ExecContext(ctx, sql, args...); err != nil {
					t.Fatal(sql, err)
				}
			}
			record := func(name string, result int64, pending bool) {
				report = append(report, replyGuardReadIsolatedReceipt{Name: name, Mode: mode, Database: catalog, Session: s.session, Result: result, Pending: pending})
			}
			for _, tc := range []struct {
				name string
				date any
				site string
				want bool
			}{
				{"empty", nil, "1000", false},
				{"yesterday", "2024-02-28 23:59:00", "1000", false},
				{"today", "2024-02-29 00:00:00", "1000", true},
				{"future", "2024-03-01 00:00:00", "1000", true},
				{"sql-null", nil, "1000", false},
				{"trailing-space", "2024-02-29 00:00:00", "１０００ ", true},
				{"other-site", "2024-02-29 00:00:00", "1001", false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					fixtureExec("DELETE FROM `wap_bbsre`")
					if tc.name != "empty" {
						fixtureExec("INSERT INTO `wap_bbsre`(`id`,`devid`,`userid`,`bookid`,`redate`,`book_top`) VALUES(1,?,23,101,?,0)", tc.site, tc.date)
					}
					got, err := auth.IsWAPHasReplyToday(text("1000"), text(" +00023 "), text("101"), steps)
					if err != nil || got != tc.want {
						t.Fatal("actual saved today read differs", got, tc.want, err)
					}
					daily, err := auth.CheckWAPUserBBSCount(text("1000"), text(" +00023 "), text("1"), text("bbsre"), steps)
					if err != nil || daily == tc.want {
						t.Fatal("actual saved daily limit differs", daily, tc.want, err)
					}
					result := int64(0)
					if got {
						result = 1
					}
					record("today-"+tc.name, result, false)
				})
			}
			fixtureExec("DELETE FROM `wap_bbsre`")
			fixtureExec("INSERT INTO `wap_bbsre`(`id`,`devid`,`userid`,`bookid`,`redate`,`book_top`) VALUES(1,'1000',23,101,'2024-02-29',0),(2,'1000',23,102,'2024-03-01',0),(3,'1000',23,101,'2024-02-28',0),(4,'1001',23,101,'2024-02-29',0),(5,NULL,23,101,'2024-02-29',0)")
			for _, limit := range []string{"2", "3"} {
				got, err := auth.CheckWAPUserBBSCount(text("1000"), text("23"), text(limit), text("bbsre"), steps)
				if err != nil || got != (limit == "3") {
					t.Fatal("count membership including future differs", limit, got, err)
				}
			}
			fixtureExec("INSERT INTO `wap_bbs`(`id`,`userid`,`book_pub`,`book_date`) VALUES(1,1000,'２３ ','2024-02-29'),(2,1000,'23','2024-03-01'),(3,1000,'23','2024-02-28'),(4,1000,'24','2024-02-29')")
			got, err := auth.CheckWAPUserBBSCount(text("1000"), text("23"), text("3"), text("bbs"), steps)
			if err != nil || !got {
				t.Fatal("bbs daily branch storage differs", got, err)
			}
			fixtureExec("INSERT INTO `fcount`(`fid`,`fip`,`fuserid`,`userid`,`ftime`) VALUES(1,'127.0.0.1',1000,23,'2024-02-29 00:00:00')")
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
			bll, err := runtime.NewUserBLL(text("saved-test-instance"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				return nil, errors.New("must not re-resolve saved MainBLL")
			}
			ipSteps := auth.WAPCheckIPTimeSteps{MainBLL: func() (any, error) { return bll, nil }, Text: func(name string) (legacy.Text, error) {
				switch name {
				case "siteid":
					return text("1000"), nil
				case "userid":
					return text("23"), nil
				case "IP":
					return text("127.0.0.1"), nil
				}
				return nil, errors.New("unexpected Page field")
			}, UserActionTime: func(saved any, site, user, ip, unit legacy.Text) (int64, error) {
				if saved != bll {
					t.Fatal("saved MainBLL changed")
				}
				return saved.(*WAPUserBLL).UserActionTime(ctx, site, user, ip, unit)
			}}
			for _, limit := range []int64{0, 1, 2, 3, -1} {
				waiting, err := auth.IsWAPCheckIPTime(limit, ipSteps)
				if err != nil || waiting != (limit == 3) {
					t.Fatal("IPTime saved ss boundary differs", limit, waiting, err)
				}
				result := int64(0)
				if waiting {
					result = 1
				}
				record(fmt.Sprintf("iptime-%d", limit), result, false)
			}
			for _, tc := range []struct {
				name, date string
				lock, want int64
				pending    bool
				sqlError   bool
			}{
				{"none", "", 0, -1, false, false},
				{"permanent", "2024-02-28 12:00:00.003", 0, 0, false, false},
				{"today-end", "2024-02-28 23:59:59.997", 1, -1, false, false},
				{"future-end", "2024-02-29 23:59:59.997", 1, 1, false, false},
				{"expired", "2024-02-26 23:59:59.997", 1, -2, false, false},
				{"negative-lock", "2024-03-03 12:00:00.007", -1, 2, false, false},
				{"min-plus-zero", "1753-01-01 00:00:00.000", 0, 0, false, false},
				{"min-minus-one", "1753-01-01 00:00:00.000", -1, 0, false, true},
				{"max-plus-one", "9999-12-31 23:59:59.997", 1, 0, false, true},
				{"intermediate-minus", "9999-12-31 00:00:00.000", -60000, 0, false, true},
				{"intermediate-plus", "1753-01-01 00:00:00.000", 3000000, 0, false, true},
				{"unmapped-millisecond", "2024-02-29 00:00:00.001", 1, 0, true, false},
				{"unordered-multiple", "2024-02-29 00:00:00.000", 1, 0, true, false},
			} {
				t.Run("lock-"+tc.name, func(t *testing.T) {
					fixtureExec("DELETE FROM `user_lock`")
					if tc.date != "" {
						fixtureExec("INSERT INTO `user_lock`(`id`,`siteid`,`lockuserid`,`lockdate`,`operdate`,`operuserid`,`classid`) VALUES(1,1000,23,?,?,1,8)", tc.lock, tc.date)
					}
					if tc.name == "unordered-multiple" {
						fixtureExec("INSERT INTO `user_lock`(`id`,`siteid`,`lockuserid`,`lockdate`,`operdate`,`operuserid`,`classid`) VALUES(2,1000,23,2,'2024-02-29',1,0)")
					}
					result, err := auth.IsWAPLockUser(text("1000"), text("23"), text("8"), steps)
					if tc.pending {
						if !errors.Is(err, auth.ErrWAPReplyGuardPending) {
							t.Fatal("unproved lock domain not pending", err)
						}
					} else if tc.sqlError {
						var se interface{ SQLNumber() int }
						if !errors.As(err, &se) || se.SQLNumber() != 8115 {
							t.Fatal("source8115 differs", err)
						}
					} else if err != nil || result != tc.want {
						t.Fatal("actual original lock dd semantics differ", result, tc.want, err)
					}
					record("lock-"+tc.name, result, tc.pending)
				})
			}
		})
	}
	if path := os.Getenv("KELIN_TEST_BBS_REPLY_GUARDS_ISOLATED_REPORT"); path != "" {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
