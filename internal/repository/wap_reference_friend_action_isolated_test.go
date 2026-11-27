package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func friendActionWitness(ctx context.Context, conn *sql.Conn) (string, error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var parts []string
	for _, table := range []string{"user", "wap_action", "wap_banklog", "wap_friends", "wap_message"} {
		h, err := friendAcceptanceRows(ctx, tx, "SELECT * FROM `"+friendAcceptanceSource+"`.`"+table+"`")
		if err != nil {
			return "", err
		}
		var name, ddl string
		if err = tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&name, &ddl); err != nil {
			return "", err
		}
		parts = append(parts, table+":"+h+":"+ddl)
	}
	for _, query := range []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"} {
		h, err := friendAcceptanceRows(ctx, tx, query)
		if err != nil {
			return "", err
		}
		parts = append(parts, h)
	}
	if err = tx.Rollback(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), nil
}

func TestWAPReferenceFriendActionIsolated(t *testing.T) {
	if os.Getenv("KELIN_FRIEND_ACTION_ISOLATED") != "1" {
		t.Skip("explicit independent Action6 acceptance")
	}
	if os.Getenv("KELIN_FRIEND_ACCEPT_ROOT_PASSWORD") == "" {
		t.Fatal("missing isolated credential")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	control := friendAcceptanceDB(t, "", "STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION")
	defer control.Close()
	conn, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = friendAcceptanceIdentity(ctx, conn, ""); err != nil {
		t.Fatal(err)
	}
	before, err := friendActionWitness(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("source-before", before)
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := "kelin_friend_action_" + hex.EncodeToString(random[:])
	if len(name) != 52 || name == friendAcceptanceSource {
		t.Fatal("unsafe owned name")
	}
	var n int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&n); err != nil || n != 0 {
		t.Fatal("not absent", err)
	}
	if _, err = conn.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci"); err != nil {
		t.Fatal(err)
	}
	t.Log("CREATED", name)
	defer func() {
		cctx, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		if err := friendAcceptanceIdentity(cctx, conn, ""); err != nil {
			t.Error("cleanup refused", err)
			return
		}
		if _, err := conn.ExecContext(cctx, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error("cleanup failed", err)
			return
		}
		if err := conn.QueryRowContext(cctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&n); err != nil || n != 0 {
			t.Error("absence not verified", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := friendActionWitness(cctx, conn)
		if err != nil || after != before {
			t.Error("protected source differs", before, after, err)
			return
		}
		t.Log("source-after-unchanged", after)
	}()
	for _, table := range []string{"user", "wap_action", "wap_banklog"} {
		if _, err = conn.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION", "NO_ENGINE_SUBSTITUTION"} {
		t.Run(mode, func(t *testing.T) {
			db := friendAcceptanceDB(t, name, mode)
			defer db.Close()
			c, err := db.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err = friendAcceptanceIdentity(ctx, c, name); err != nil {
				c.Close()
				t.Fatal(err)
			}
			c.Close()
			storage := &WAPBLLConnection{CommandDB: db}
			for _, branch := range []string{"reward", "already", "previous-day", "guest", "zero-target", "padded-target", "progress-only", "zero-user", "bank-failure"} {
				t.Run(branch, func(t *testing.T) {
					exec := func(q string, args ...any) {
						t.Helper()
						if _, err := db.ExecContext(ctx, q, args...); err != nil {
							t.Fatal(err)
						}
					}
					for _, table := range []string{"wap_action", "wap_banklog", "user"} {
						exec("DELETE FROM `" + table + "`")
					}
					exec("INSERT INTO `user` (`userid`,`siteid`,`nickname`,`password`,`money`,`expR`,`actionstate`) VALUES (23,1000,'fixture','not-a-password',10,20,0)")
					for _, row := range [][4]int64{{1000, 23, 6, 0}, {1000, 23, 4, 1}, {1000, 99, 6, 0}, {999, 23, 6, 0}} {
						exec("INSERT INTO `wap_action` (`siteid`,`userid`,`issystem`,`actionID`,`actionName`,`actionPath`,`num`,`numFinish`,`state`,`per`,`addtime`) VALUES (?,?,0,?,'fixture','fixture',1,?,?,0,'2026-11-09 12:00:00')", row[0], row[1], row[2], row[3], row[3])
					}
					x := legacy.TextFromString
					now := time.Date(2026, 11, 9, 12, 34, 56, 0, legacy.Shanghai())
					s, _ := auth.NewWAPReferenceUserInfoState(func(legacy.Text) (legacy.Text, error) { return x("fixture"), nil })
					s.SiteID = x("1000")
					s.UserID = x("23")
					s.Nickname = x("fixture")
					s.IP = x("127.0.0.1")
					site := auth.NewWAPUserModel()
					site.SiteMoneyName = x("coin")
					parts := make([]string, 39)
					parts[36], parts[37], parts[38] = "2", "5", "6"
					s.Site = site
					viewer := auth.NewWAPReferenceUserInfoUser()
					viewer.ActionTime = now
					viewer.ActionState = x("0")
					switch branch {
					case "already":
						viewer.ActionState = x("1")
					case "previous-day":
						viewer.ActionTime = now.AddDate(0, 0, -1)
					case "guest":
						s.UserID = x("0")
					case "zero-target":
						parts[36] = "0"
					case "padded-target":
						parts[36] = "02"
					case "progress-only":
						parts[36] = "3"
					case "zero-user":
						exec("DELETE FROM `user`")
					case "bank-failure":
						exec("RENAME TABLE `wap_banklog` TO `bank_temporarily_unavailable`")
					}
					site.Version = x(strings.Join(parts, "|"))
					tips := 0
					err := auth.RunWAPReferenceUserInfoAction(s, viewer, 6, auth.WAPReferenceUserInfoActionSteps{
						Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRBusinessDateTime(now, 2) },
						Progress: func(a int32) error {
							if a != 6 {
								t.Fatal(a)
							}
							return storage.UpdateReferenceUserInfoAction(ctx, 1000, 23, a)
						},
						Count: func() (int64, error) { return storage.ReferenceUserInfoActionCount(ctx, 1000, 23) },
						Reward: func(m, e legacy.Text) error {
							money, err := legacy.ParseCLRInt64ZhCN(m)
							if err != nil {
								return err
							}
							expr, err := legacy.ParseCLRInt64ZhCN(e)
							if err != nil {
								return err
							}
							return storage.RewardReferenceUserInfoActions(ctx, 1000, 23, money, expr)
						},
						BankLog: func(a, m, r legacy.Text) error {
							return storage.SaveReferenceUserInfoBankLog(ctx, 1000, 23, a, m, s.Nickname, r, s.IP)
						},
						ShowTip: func(message, back legacy.Text) error {
							tips++
							if !strings.Contains(message.String(), "coin:5") || len(back) != 0 {
								t.Fatal(message, back)
							}
							return nil
						},
					})
					if branch == "bank-failure" {
						exec("RENAME TABLE `bank_temporarily_unavailable` TO `wap_banklog`")
						if err == nil {
							t.Fatal("missing bank failure")
						}
					} else if err != nil {
						t.Fatal(err)
					}
					var finished, other int
					if err = db.QueryRowContext(ctx, "SELECT `numFinish` FROM `wap_action` WHERE `siteid`=1000 AND `userid`=23 AND `actionID`=6").Scan(&finished); err != nil {
						t.Fatal(err)
					}
					if err = db.QueryRowContext(ctx, "SELECT SUM(`numFinish`) FROM `wap_action` WHERE `userid`=99 OR `siteid`=999").Scan(&other); err != nil || other != 0 {
						t.Fatal("scope changed", other, err)
					}
					skipped := branch == "guest" || branch == "previous-day"
					if (finished == 0) != skipped {
						t.Fatal(branch, finished)
					}
					rewarded := branch == "reward" || branch == "bank-failure" || branch == "zero-user"
					if branch != "zero-user" {
						var money, expr, state int64
						if err = db.QueryRowContext(ctx, "SELECT `money`,`expR`,`actionstate` FROM `user` WHERE `userid`=23").Scan(&money, &expr, &state); err != nil {
							t.Fatal(err)
						}
						wantM, wantE, wantS := int64(10), int64(20), int64(0)
						if rewarded {
							wantM, wantE, wantS = 15, 26, 1
						}
						if money != wantM || expr != wantE || state != wantS {
							t.Fatal(branch, money, expr, state)
						}
					}
					var logs int
					if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_banklog`").Scan(&logs); err != nil {
						t.Fatal(err)
					}
					wantLogs := 0
					if branch == "reward" {
						wantLogs = 1
					}
					if logs != wantLogs {
						t.Fatal(branch, logs)
					}
					if branch == "reward" {
						var money, left, remark string
						if err = db.QueryRowContext(ctx, "SELECT `money`,`leftMoney`,`remark` FROM `wap_banklog`").Scan(&money, &left, &remark); err != nil || money != "5" || left != "15" || !strings.Contains(remark, "2026/11/9 12:34:56") {
							t.Fatal(money, left, remark, err)
						}
					}
					wantTips := 0
					if branch == "reward" || branch == "zero-user" {
						wantTips = 1
					}
					if tips != wantTips || viewer.ActionState.String() != "0" && branch != "already" {
						t.Fatal(branch, tips, viewer.ActionState)
					}
				})
			}
		})
	}
}
