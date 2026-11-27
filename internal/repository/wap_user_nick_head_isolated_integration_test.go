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

func TestWAPUserNickHeadNormalIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_PERSONAL_NICK_HEAD_ISOLATED") != "1" {
		t.Skip("requires approved independent nickname/remark/head fixtures")
	}
	reports := []map[string]any{}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newWAPChargeMoneyIsolation(t)
			ctx := context.Background()
			conn := s.acquire(t)
			if _, err := conn.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			var catalog string
			if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil || !wapChargeMoneyIsolationName.MatchString(catalog) {
				t.Fatal(catalog, err)
			}
			if _, err := conn.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`SidTimeOut`) VALUES (101,1000,'new-personal-one','own','kept','kept-session'),(102,2000,'new-personal-two','other','decoy','decoy-session')"); err != nil {
				t.Fatal(err)
			}
			conn.Close()
			b := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}}}
			login := func(legacy.Text, legacy.Text) error { return nil }
			password := func() error { return nil }
			access := auth.WAPUserModelAccessors()
			model := personalWriteModel()
			model.Nickname = legacy.TextFromString("own")
			model.HeadImg = legacy.TextFromString("64.gif")
			for _, input := range []string{"OWN", " new-name-too-long "} {
				page, _ := auth.NewWAPModifyNickState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
				page.SiteID = legacy.TextFromString("1000")
				page.UserID = legacy.TextFromString("101")
				page.User = model
				page.BLL = b
				values := map[string]string{"action": "gomod", "tonickname": input}
				steps := auth.WAPModifyNickPageSteps{
					RequestValue: func(k legacy.Text) (legacy.Text, error) { return legacy.TextFromString(values[k.String()]), nil },
					QueryGet:     func(legacy.Text) (legacy.Text, error) { return nil, nil }, FormGet: func(legacy.Text) (legacy.Text, error) { return nil, nil },
					URLDecode: func(v legacy.Text) (legacy.Text, error) { return v, nil }, URLtoWAP: func(v legacy.Text) (legacy.Text, error) { return v, nil },
					IsLogin: login, NeedPasswordToAdmin: password, UserText: access.UserText,
					HasExistNickname: func(owner any, site, nick legacy.Text) (bool, error) {
						if owner != b {
							t.Fatal("nickname BLL replaced")
						}
						return b.HasExistPersonalNickname(ctx, site, nick)
					},
					UpdateSQL: func(owner any, q legacy.Text) error {
						if owner != b {
							t.Fatal("nickname write BLL replaced")
						}
						return b.UpdateSQLPersonalNickname(ctx, q)
					},
				}
				if err := auth.LoadWAPModifyNickPage(page, steps); err != nil {
					t.Fatal(err)
				}
				want := "HASEXIST"
				if input != "OWN" {
					want = "OK"
				}
				if page.INFO.String() != want {
					t.Fatal(page.INFO, want)
				}
				var stored string
				if err := s.db.QueryRowContext(ctx, "SELECT `nickname` FROM `user` WHERE `userid`=101").Scan(&stored); err != nil {
					t.Fatal(err)
				}
				expected := "own"
				if input != "OWN" {
					expected = legacy.TextFromString(input)[:15].String()
				}
				if stored != expected || model.Nickname.String() != "own" {
					t.Fatal("nickname raw/truncation/model", stored, expected, model.Nickname)
				}
			}
			if exists, err := b.HasExistPersonalNickname(ctx, legacy.TextFromString("1000"), legacy.TextFromString(" \uff2e\uff25\uff37\uff0d\uff2e\uff21\uff2d\uff25")); err == nil && exists {
				t.Fatal("unwitnessed fullwidth punctuation silently normalized")
			}
			if _, err := b.HasExistPersonalNickname(ctx, legacy.TextFromString("1000"), legacy.TextFromString("\u4e2d")); !errors.Is(err, ErrWAPUserPersonalWritePending) {
				t.Fatal("unknown collation silently accepted", err)
			}
			for _, tc := range []struct{ sys, img, want string }{{"63", "", "63.gif"}, {"1", "/files/longer-than-seven.gif", "/files/longer-than-seven.gif"}, {"1", " ", " "}, {"1", "/img/\u4e2d\U0001f600.gif", "/img/\u4e2d??.gif"}, {"1", "x''y.gif", "x'y.gif"}} {
				page, _ := auth.NewWAPModifyHeadState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
				page.SiteID = legacy.TextFromString("1000")
				page.UserID = legacy.TextFromString("101")
				page.User = model
				page.BLL = b
				values := map[string]string{"action": "gomod", "sysimg": tc.sys, "toheadimg": tc.img}
				steps := auth.WAPModifyHeadPageSteps{RequestValue: func(k legacy.Text) (legacy.Text, error) { return legacy.TextFromString(values[k.String()]), nil }, IsLogin: login, NeedPasswordToAdmin: password, UserText: access.UserText, UpdateSQL: func(owner any, q legacy.Text) error {
					if owner != b {
						t.Fatal("head BLL replaced")
					}
					return b.UpdateSQLPersonalHead(ctx, q)
				}}
				if err := auth.LoadWAPModifyHeadPage(page, steps); err != nil || page.INFO.String() != "OK" {
					t.Fatal(tc, page.INFO, err)
				}
				var stored string
				if err := s.db.QueryRowContext(ctx, "SELECT `headimg` FROM `user` WHERE `userid`=101").Scan(&stored); err != nil || stored != tc.want || model.HeadImg.String() != "64.gif" {
					t.Fatal(tc, stored, model.HeadImg, err)
				}
			}
			page, _ := auth.NewWAPModifyRemarkState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
			page.SiteID = legacy.TextFromString("9999")
			page.UserID = legacy.TextFromString("101")
			page.User = model
			page.BLL = b
			model.City = legacy.TextFromString("full-model-city")
			input := strings.Repeat("\u4e2d", 55)
			steps := auth.WAPModifyRemarkPageSteps{RequestValue: func(k legacy.Text) (legacy.Text, error) {
				if k.String() == "action" {
					return legacy.TextFromString("gomod"), nil
				}
				return legacy.TextFromString(input), nil
			}, IsLogin: login, NeedPasswordToAdmin: password, UserText: access.UserText, SetText: access.SetText, UpdateUserWAP: func(owner, m any) error {
				if owner != b || m != model {
					t.Fatal("remark model/BLL replaced")
				}
				return b.UpdateUserWAP(ctx, model)
			}}
			if err := auth.LoadWAPModifyRemarkPage(page, steps); err != nil || page.INFO.String() != "OK" {
				t.Fatal(page.INFO, err)
			}
			var remark, city, pwd string
			var timeout sql.NullString
			if err := s.db.QueryRowContext(ctx, "SELECT `remark`,`city`,`password`,`SidTimeOut` FROM `user` WHERE `userid`=101").Scan(&remark, &city, &pwd, &timeout); err != nil || remark != strings.Repeat("\u4e2d", 50) || city != "full-model-city" || pwd != "kept" || !timeout.Valid || timeout.String != "kept-session" {
				t.Fatal("remark full writer/session", remark, city, pwd, timeout, err)
			}
			if err := b.UpdateSQLPersonalHead(ctx, legacy.TextFromString("update [user] set headimg='zero-match' where siteid=2000 and userid=101")); err != nil {
				t.Fatal("raw zero match failed", err)
			}
			if err := b.UpdateSQLPersonalHead(ctx, legacy.TextFromString("update [user] set headimg='"+strings.Repeat("x", 101)+"' where siteid=1000 and userid=101")); !errors.Is(err, ErrWAPUserPersonalWritePending) {
				t.Fatal("overflow silently accepted", err)
			}
			var decoy string
			if err := s.db.QueryRowContext(ctx, "SELECT `password` FROM `user` WHERE `userid`=102").Scan(&decoy); err != nil || decoy != "decoy" {
				t.Fatal(decoy, err)
			}
			reports = append(reports, map[string]any{"database": catalog, "mode": mode, "saved_bll_and_raw_30s_matched_profile": true, "nickname_self_duplicate_raw_truncate15": true, "head_original_fallback_no_upload_or_seven_limit": true, "cp936_non_n_literals": true, "remark_utf16_50_complete13_id_only": true, "password_and_sidtimeout_unchanged": true, "unwitnessed_nickname_collation_pending": true, "full_http_or_original_dll": false})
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
