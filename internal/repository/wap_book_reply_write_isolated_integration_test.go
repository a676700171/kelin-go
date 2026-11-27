package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookReplyAfterReceipt struct {
	Name, Mode, Database                        string
	Session                                     uint64
	Commands, Order                             []string
	ReplyRows, MessageRows, PostCount, UserExpr int64
	PostLeft, UserMoney                         sql.NullInt64
	PostDate, ReplyDate, MessageDate            sql.NullString
	INFO, ERROR                                 string
	MemoryReplyCount                            int64
	SessionContent                              string
}

// This crosses original add -> real saved BLL/DAL -> owned MySQL writes.
// Guards, Exception.ToString, Visit and showclass are controlled test edges;
// consequently it is not full HTTP or nonempty original SQL Server evidence.
func TestWAPBookReplyAfterIsolatedChain(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_REPLY_ADD_ISOLATED") != "1" {
		t.Skip("requires separately approved reply acceptance databases")
	}
	var receipts []bookReplyAfterReceipt
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		for _, name := range []string{"whole", "post-date-updated", "first-forces-notice", "ordinary-no-notice", "reward-no-new-cap", "repeated-floor-reward", "post-zero-match", "user-zero-match", "nullable-money", "post-overflow", "user-money-overflow", "user-experience-overflow", "failure-after-message"} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				s := newWAPBBSReplyAddIsolation(t)
				ctx := context.Background()
				conn := s.acquire(t)
				defer conn.Close()
				if _, err := conn.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
					t.Fatal(err)
				}
				clock := time.Date(2026, 11, 1, 12, 34, 29, 998500000, legacy.Shanghai())
				// MySQL SET timestamp rejects a prepared string parameter. The
				// literal consists solely of integers from this fixed test clock.
				if _, err := conn.ExecContext(ctx, fmt.Sprintf("SET timestamp=%d.%06d", clock.Unix(), clock.Nanosecond()/1000)); err != nil {
					t.Fatal(err)
				}
				postCount := int64(1)
				if name == "first-forces-notice" {
					postCount = 0
				}
				if name == "post-overflow" {
					postCount = math.MaxInt64
				}
				postID := int64(101)
				if name == "post-zero-match" {
					postID = 102
				}
				money := any(int64(5))
				expr := int64(3)
				if name == "nullable-money" {
					money = nil
				}
				if name == "user-money-overflow" {
					money = int64(math.MaxInt64)
				}
				if name == "user-experience-overflow" {
					expr = math.MaxInt64
				}
				if _, err := conn.ExecContext(ctx, "INSERT INTO `wap_bbs` (`id`,`userid`,`book_classid`,`book_re`,`freeleftMoney`,`reDate`) VALUES(?,1000,42,?,2,'2020-01-02 03:04:05')", postID, postCount); err != nil {
					t.Fatal(err)
				}
				if _, err := conn.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`nickname`,`password`,`money`,`expR`) VALUES(23,1000,'member','',?,?)", money, expr); err != nil {
					t.Fatal(err)
				}
				var catalog string
				if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil {
					t.Fatal(err)
				}
				conn.Close()
				text := legacy.TextFromString
				frame, err := auth.NewWAPBookReplyState(func(key legacy.Text) (legacy.Text, error) {
					if key.String() == "InstanceName" {
						return text("isolated"), nil
					}
					return text("0"), nil
				})
				if err != nil {
					t.Fatal(err)
				}
				frame.SiteID, frame.UserID, frame.ClassID, frame.ID = text("1000"), text("23"), text("42"), text("101")
				frame.Nickname, frame.HTTPStart, frame.SendMsg = text("member\\literal"), text("/"), text("1")
				if name == "first-forces-notice" || name == "ordinary-no-notice" {
					frame.SendMsg = text("0")
				}
				frame.Class = &auth.WAPClassModel{SmallImg: text(strings.Repeat("0|", 27))}
				site, user := auth.NewWAPUserModel(), auth.NewWAPUserModel()
				site.MoneyRegular, site.LvlRegular = text("0|7"), text("0|2")
				user.UserID = 23
				if name == "user-zero-match" {
					user.UserID = 999
				}
				frame.Site, frame.User = site, user
				frame.Book = &auth.WAPBBSModel{ID: 101, BookClassID: 42, BookRe: postCount, IsDown: 2, BookTitle: text("post"), BookPub: text("99")}
				if name == "post-date-updated" {
					frame.Book.IsDown = 0
				}
				if name == "reward-no-new-cap" {
					frame.Book.ReShow = 3
					frame.Book.FreeMoney = 1
					frame.Book.FreeLeftMoney = 2
					frame.Book.FreeRule = text("1_7")
				}
				if name == "repeated-floor-reward" {
					frame.Book.FreeMoney = 1
					frame.Book.FreeLeftMoney = 2
					frame.Book.FreeRule = text("2|2_3|4")
				}
				bll := wapChargeMoneySavedUserBLL(t, s.db)
				frame.BLL = bll
				runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
					return &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}, nil
				}}
				var session legacy.Text
				var commands, order []string
				writes := 0
				p := auth.WAPBookReplyAddSteps{
					RequestValue: func(key legacy.Text) (legacy.Text, error) {
						if key.String() == "content" {
							return text("reply"), nil
						}
						return text(""), nil
					},
					IndexOf: func(legacy.Text, legacy.Text) (int, error) { return -1, nil },
					Now: func() (legacy.CLRDateTimeValue, error) {
						return legacy.CLRBusinessDateTime(time.Date(2026, 11, 1, 12, 34, 29, 997000000, legacy.Shanghai()), 0)
					},
					Session:    func() (any, error) { return &session, nil },
					SessionGet: func(any, legacy.Text) (any, error) { return session, nil },
					SessionSet: func(owner any, key, value legacy.Text) error {
						if owner != &session || key.String() != "content" {
							t.Fatal("saved session changed")
						}
						session = append(legacy.Text{}, value...)
						return nil
					},
					IsLogin:       func(legacy.Text, legacy.Text) error { return nil },
					IPTime:        func(int64) (bool, error) { return false, nil },
					LockUser:      func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return -1, nil },
					HasReplyToday: func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, nil },
					NewReplyBLL:   func(instance legacy.Text) (any, error) { return runtime.NewBBSReplyBLL(ctx, instance) },
					Add: func(owner any, model *auth.WAPBBSReplyModel) (int64, error) {
						order = append(order, "reply")
						return owner.(*WAPBBSReplyBLL).Add(model)
					},
					UpdateSQL: func(owner any, source legacy.Text) (int64, error) {
						if owner != bll {
							t.Fatal("saved MainBLL changed")
						}
						commands = append(commands, source.String())
						writes++
						kind := "user"
						if strings.HasPrefix(source.String(), "update [wap_bbs]") {
							kind = "post"
						} else if strings.HasPrefix(source.String(), "insert into wap_message") {
							kind = "message"
						}
						order = append(order, kind)
						return bll.UpdateWAPBookReplySQL(ctx, source)
					},
					ClearCache:      func(legacy.Text) error { order = append(order, "cache"); return nil },
					GetShowImg:      func(title, _, _ legacy.Text) (legacy.Text, error) { return title, nil },
					Visit:           func(legacy.Text) error { order = append(order, "visit"); return nil },
					ShowClass:       func(*auth.WAPBookReplyState) error { order = append(order, "showclass"); return nil },
					ExceptionString: func(e error) (legacy.Text, error) { order = append(order, "catch"); return text(e.Error()), nil },
					ErrorToString:   func(value legacy.Text) (legacy.Text, error) { return value, nil },
					IsPending:       func(e error) bool { return errors.Is(e, ErrWAPBookReplyWritePending) },
				}
				if name == "failure-after-message" {
					p.Observe = func(e *auth.WAPBookReplyEvent) error {
						if e.Stage == "write-sql-completed" && writes == 2 {
							return errors.New("controlled failure after committed message")
						}
						return nil
					}
				}
				if err := auth.LoadWAPBookReplyAdd(frame, p); err != nil {
					t.Fatal("production chain failed before native assertions", err)
				}
				r := bookReplyAfterReceipt{Name: name, Mode: mode, Database: catalog, Session: s.session, Commands: commands, Order: order, INFO: frame.INFO.String(), ERROR: frame.ERROR.String(), MemoryReplyCount: frame.Book.BookRe, SessionContent: session.String()}
				conn = s.acquire(t)
				defer conn.Close()
				if err := conn.QueryRowContext(ctx, "SELECT COUNT(*),MIN(redate) FROM `wap_bbsre`").Scan(&r.ReplyRows, &r.ReplyDate); err != nil {
					t.Fatal(err)
				}
				if err := conn.QueryRowContext(ctx, "SELECT COUNT(*),MIN(addtime) FROM `wap_message`").Scan(&r.MessageRows, &r.MessageDate); err != nil {
					t.Fatal(err)
				}
				if err := conn.QueryRowContext(ctx, "SELECT book_re,freeleftMoney,reDate FROM `wap_bbs` WHERE id=?", postID).Scan(&r.PostCount, &r.PostLeft, &r.PostDate); err != nil {
					t.Fatal(err)
				}
				if err := conn.QueryRowContext(ctx, "SELECT money,expR FROM `user` WHERE userid=23").Scan(&r.UserMoney, &r.UserExpr); err != nil {
					t.Fatal(err)
				}
				conn.Close()
				failed := strings.Contains(name, "overflow") || name == "failure-after-message"
				wantPost := postCount + 1
				if name == "post-overflow" || name == "post-zero-match" {
					wantPost = postCount
				}
				wantMoney := int64(12)
				wantExpr := int64(5)
				wantLeft := int64(2)
				if name == "reward-no-new-cap" {
					wantMoney = 17
					wantLeft = -3
				}
				if name == "repeated-floor-reward" {
					wantMoney = 19
					wantLeft = -5
				}
				if failed || name == "user-zero-match" {
					wantMoney = 5
					wantExpr = expr
				}
				if name == "user-money-overflow" {
					wantMoney = math.MaxInt64
				}
				wantMsg := int64(1)
				if name == "ordinary-no-notice" || name == "post-overflow" {
					wantMsg = 0
				}
				if r.ReplyRows != 1 || r.MessageRows != wantMsg || r.PostCount != wantPost || !r.PostLeft.Valid || r.PostLeft.Int64 != wantLeft || r.UserExpr != wantExpr || r.UserMoney.Valid != (name != "nullable-money") || r.UserMoney.Valid && r.UserMoney.Int64 != wantMoney || r.SessionContent != "reply" {
					t.Fatalf("native committed state differs: %+v", r)
				}
				if !r.ReplyDate.Valid || r.ReplyDate.String != "2026-11-01 12:34:00" || wantMsg == 1 && (!r.MessageDate.Valid || r.MessageDate.String != "2026-11-01 12:35:00") {
					t.Fatalf("separate parameter/default SQL clocks merged or not quantized: %+v", r)
				}
				wantDate := "2020-01-02 03:04:05.000"
				if name == "post-date-updated" {
					wantDate = "2026-11-01 12:34:29.000"
				}
				if !r.PostDate.Valid || r.PostDate.String != wantDate {
					t.Fatal("isdown=2 retained date / separate whole-second literal changed", r.PostDate, wantDate)
				}
				if failed {
					if r.ERROR == "" || r.INFO != "" || r.MemoryReplyCount != postCount || order[len(order)-1] != "catch" {
						t.Fatal("original catch lost committed state", r)
					}
				} else {
					if r.ERROR != "" || r.INFO != "OK" || r.MemoryReplyCount != postCount+1 || !reflect.DeepEqual(order[len(order)-3:], []string{"cache", "visit", "showclass"}) {
						t.Fatal("original success continuation changed", r)
					}
				}
				if name == "first-forces-notice" && !strings.Contains(commands[1], "\u7b2c\u4e00\u4e2a\u56de\u590d") {
					t.Fatal("first notice wrongly followed sendmsg", commands)
				}
				for _, q := range commands {
					if strings.HasPrefix(q, "update ") && strings.Contains(q, "where siteid=") {
						t.Fatal("inserted site predicate", q)
					}
				}
				receipts = append(receipts, r)
				t.Logf("native reply continuation %s session=%d replies=%d messages=%d post=%d userExpr=%d money=%+v order=%v", name, s.session, r.ReplyRows, r.MessageRows, r.PostCount, r.UserExpr, r.UserMoney, order)
			})
		}
	}
	if len(receipts) != 26 {
		t.Fatal("acceptance case count changed", len(receipts))
	}
	if path := os.Getenv("KELIN_TEST_BBS_REPLY_AFTER_ISOLATED_REPORT"); path != "" {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("refuse existing after-chain receipt", err)
		}
		raw, err := json.MarshalIndent(map[string]any{"case_count": len(receipts), "source_select_evidence_sha256": "6B23F8A00D6286F23D909BD2CF1FC03DBBD55ED3203F630C48F6A180661E46BB", "controlled_guard_formatter_visit_showclass": true, "http_completed": false, "original_sql_server_business_writes": 0, "cases": receipts}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
