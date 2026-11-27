package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPUserPersonalNormalIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_PERSONAL_ISOLATED") != "1" {
		t.Skip("requires approved local independent personal fixtures")
	}
	// Reuse the owned single-user-table creator/driver/DROP safeguards only;
	// no old money acceptance cases or money operations are executed.
	reports := []map[string]any{}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newWAPChargeMoneyIsolation(t)
			ctx := context.Background()
			c := s.acquire(t)
			if _, err := c.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			var catalog string
			if err := c.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil {
				t.Fatal(err)
			}
			if !wapChargeMoneyIsolationName.MatchString(catalog) {
				t.Fatal("unowned personal fixture")
			}
			if _, err := c.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`SidTimeOut`,`sex`,`age`) VALUES (101,1000,'personal-one','one','old','session',0,18),(102,2000,'personal-two','two','decoy','decoysession',2,19)"); err != nil {
				t.Fatal(err)
			}
			c.Close()
			b := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}}}
			for i, stored := range []string{"old", legacy.MD5("old")} {
				if _, err := s.db.ExecContext(ctx, "UPDATE `user` SET `password`=?,`SidTimeOut`='session' WHERE `userid`=101", stored); err != nil {
					t.Fatal(err)
				}
				page, _ := auth.NewWAPModifyPWState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
				page.SiteID = legacy.TextFromString("1000")
				page.UserID = legacy.TextFromString("101")
				page.BLL = b
				page.User = &auth.WAPUserModel{Password: legacy.TextFromString(stored)}
				form := map[string]string{"action": "gomod", "txtoldPW": "old", "txtnewPW": " new\u4e2d ", "txtrePW": " new\u4e2d "}
				steps := auth.WAPModifyPWPageSteps{RequestValue: func(k legacy.Text) (legacy.Text, error) { return legacy.TextFromString(form[k.String()]), nil }, IsLogin: func(legacy.Text, legacy.Text) error { return nil }, NeedPasswordToAdmin: func() error { return nil }, UserText: auth.WAPUserModelAccessors().UserText, Lower: legacy.CLRLowerZhCN, MD5: legacy.MD5Text, UpdateSQL: func(saved any, q legacy.Text) error {
					if saved != b {
						t.Fatal("saved BLL replaced")
					}
					return b.UpdateSQLPersonalPassword(ctx, q)
				}}
				if err := auth.LoadWAPModifyPWPage(page, steps); err != nil || page.INFO.String() != "OK" {
					t.Fatal(i, page.INFO, err)
				}
				var password string
				var timeout sql.NullString
				if err := s.db.QueryRowContext(ctx, "SELECT `password`,`SidTimeOut` FROM `user` WHERE `userid`=101").Scan(&password, &timeout); err != nil || password != legacy.MD5(form["txtnewPW"]) || timeout.Valid {
					t.Fatal("raw new password/hash/null mismatch", password, timeout, err)
				}
				if page.User.(*auth.WAPUserModel).Password.String() != stored {
					t.Fatal("model unexpectedly refreshed")
				}
			}
			model := personalWriteModel()
			if err := b.UpdateUserWAP(ctx, model); err != nil {
				t.Fatal(err)
			}
			var sex, age int64
			var city, remark, aihao string
			if err := s.db.QueryRowContext(ctx, "SELECT `sex`,`age`,`city`,`remark`,`aihao` FROM `user` WHERE `userid`=101").Scan(&sex, &age, &city, &remark, &aihao); err != nil || sex != model.Sex || age != model.Age || city != model.City.String() || remark != model.Remark.String() || aihao != model.AiHao.String() {
				t.Fatal("typed Unicode/punctuation storage mismatch", err)
			}
			model.Remark = nil
			model.City = legacy.TextFromString(strings.Repeat("\U0001f600", 25))
			if err := b.UpdateUserWAP(ctx, model); err != nil {
				t.Fatal(err)
			}
			var nullRemark sql.NullString
			if err := s.db.QueryRowContext(ctx, "SELECT `remark`,`city` FROM `user` WHERE `userid`=101").Scan(&nullRemark, &city); err != nil || nullRemark.Valid || city != model.City.String() {
				t.Fatal(nullRemark, city, err)
			}
			// userid-only semantics remain observable even with a different live site.
			model.SiteID = 9999
			model.UserID = 102
			model.Age = 45
			if err := b.UpdateUserWAP(ctx, model); err != nil {
				t.Fatal(err)
			}
			var site int64
			var pwd, timeout string
			if err := s.db.QueryRowContext(ctx, "SELECT `siteid`,`age`,`password`,`SidTimeOut` FROM `user` WHERE `userid`=102").Scan(&site, &age, &pwd, &timeout); err != nil || site != 2000 || age != 45 || pwd != "decoy" || timeout != "decoysession" {
				t.Fatal("id-only UPDATE changed unrelated columns", err)
			}
			model.UserID = 999999
			if err := b.UpdateUserWAP(ctx, model); err != nil {
				t.Fatal("void empty match must succeed", err)
			}
			model.Remark = legacy.Text{0xd800}
			if err := b.UpdateUserWAP(ctx, model); !errors.Is(err, ErrWAPUserPersonalWritePending) {
				t.Fatal("unsupported error silently stored", err)
			}
			reports = append(reports, map[string]any{"database": catalog, "mode": mode, "plaintext_and_md5_old_password": true, "raw_new_md5_and_null_sidtimeout": true, "saved_bll": true, "nvarchar_null_utf16": true, "userid_only": true, "empty_match_void": true, "native_exception_domains_pending": true, "full_http_or_original_dll": false})
		})
	}
	if out := os.Getenv("KELIN_TEST_PERSONAL_OUTPUT"); out != "" {
		raw, err := json.MarshalIndent(reports, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out+"/normal-report.json", raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// Fresh delta acceptance for ExecuteQuery's result boundary, not a replay of
// the completed two-mode model/hash vectors above.
func TestWAPUserPersonalPasswordCommandProfileIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_PERSONAL_ISOLATED") != "1" {
		t.Skip("requires approved local independent personal fixtures")
	}
	s := newWAPChargeMoneyIsolation(t)
	ctx := context.Background()
	var catalog string
	if err := s.db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`) VALUES (101,1000,'command-one','one','4444444444444444')"); err != nil {
		t.Fatal(err)
	}
	c := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
	b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
	source := legacy.TextFromString("update [user] set password='4444444444444444',sidtimeout=null where siteid=1000 and userid=101")
	// This no-op UPDATE still reports one matched row under the real connector.
	if err := b.UpdateSQLPersonalPassword(ctx, source); err != nil {
		t.Fatal(err)
	}
	result, err := s.db.ExecContext(ctx, "UPDATE `user` SET `password`='4444444444444444' WHERE `userid`=101")
	if err != nil {
		t.Fatal(err)
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		t.Fatal("actual CLIENT_FOUND_ROWS handshake differs", n, err)
	}
	if err := b.UpdateSQLPersonalPassword(ctx, legacy.TextFromString("update [user] set password='4444444444444444',sidtimeout=null where siteid=2000 and userid=101")); err != nil {
		t.Fatal("zero match ExecuteQuery failed", err)
	}
	c.userVisitWriteFoundRows = false
	if err := b.UpdateSQLPersonalPassword(ctx, source); !errors.Is(err, ErrWAPUserPersonalWritePending) {
		t.Fatal("unproven changed-row connector accepted", err)
	}
	var password string
	if err := s.db.QueryRowContext(ctx, "SELECT `password` FROM `user` WHERE `userid`=101").Scan(&password); err != nil || password != "4444444444444444" {
		t.Fatal(password, err)
	}
	report := []map[string]any{{"database": catalog, "mode": "command-profile-delta", "matched_noop_and_zero_match": true, "connector_rejection": true, "original_executequery_int32_boundary": true, "native_exception_domains_pending": true, "full_http_or_original_dll": false}}
	if out := os.Getenv("KELIN_TEST_PERSONAL_OUTPUT"); out != "" {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out+"/normal-report.json", raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
