package repository

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func siteInfoIsolatedRows(t *testing.T, db *sql.DB) [][]sql.NullString {
	t.Helper()
	columns := make([]string, len(wapChargeMoneyUserColumns))
	for i, name := range wapChargeMoneyUserColumns {
		columns[i] = "HEX(CAST(`" + name + "` AS BINARY))"
	}
	rows, err := db.Query("SELECT " + strings.Join(columns, ",") + " FROM `user` ORDER BY `userid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result [][]sql.NullString
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		result = append(result, values)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestWAPBaseSiteInfoNormalIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_SITE_INFO_ISOLATED") != "1" {
		t.Skip("requires approved local independent site-information fixtures")
	}
	ctx := context.Background()
	// Categories are read through the real development account; synthetic user
	// rows below remain confined to the separately owned databases.
	dev := openUserVisitReplay(t, false)
	saved := &WAPBLLConnection{CommandDB: dev}
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if instance.String() != "saved-category" {
			t.Fatal("category used fresh update configuration", instance)
		}
		return saved, nil
	}}
	category, err := runtime.NewSiteTypeBLL(ctx, legacy.TextFromString("saved-category"))
	if err != nil {
		t.Fatal(err)
	}
	list, err := category.GetListVoALL()
	if err != nil || list == nil || len(list.Values) != 18 {
		t.Fatal("actual development category BLL", list, err)
	}
	wantIDs := []int64{19, 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18}
	rows, err := dev.QueryContext(ctx, "SELECT `ID`,`classname`,`rank` FROM `sitetype` ORDER BY `rank` ASC")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	index := 0
	for rows.Next() {
		var id int64
		var name sql.NullString
		var rank sql.NullInt64
		if err := rows.Scan(&id, &name, &rank); err != nil {
			t.Fatal(err)
		}
		if index >= len(list.Values) {
			t.Fatal("extra category")
		}
		model := list.Values[index]
		if id != wantIDs[index] || model.ID != id || model.Rank != rank.Int64 || model.HangBiaoShi != 0 || !slices.Equal(model.ClassName, legacy.TextFromString(name.String)) {
			t.Fatal("original rank-only order/four-column mapper", index, model)
		}
		index++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil || index != 18 {
		t.Fatal("category reader", index, err)
	}
	// Only reuse the owned user-table creator, pinned connector and DROP guards.
	// No completed personal or money acceptance cases are replayed.
	reports := []map[string]any{}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newWAPChargeMoneyIsolation(t)
			if _, err := s.db.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			var catalog string
			if err := s.db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil || !wapChargeMoneyIsolationName.MatchString(catalog) {
				t.Fatal("unowned site-info fixture", catalog, err)
			}
			if _, err := s.db.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`managerlvl`,`money`,`remark`,`SidTimeOut`,`siteRight`,`sitetype`) VALUES (1000,2000,'target','target-name','password','01',21,'keep-target','keep-session',42,1),(1001,1000,'decoy','decoy-name','decoy-pass','00',22,'keep-decoy','decoy-session',43,2)"); err != nil {
				t.Fatal(err)
			}
			before := siteInfoIsolatedRows(t, s.db)
			owner := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
			parameters := baseSiteInfoStorageParameters()
			parameters[0].Value = legacy.TextFromString(" title'\\\u4e2d\r\n ")
			parameters[4].Value = legacy.TextFromString("zip|'\\\u4e2d")
			parameters[5].Value = legacy.TextFromString("filter'\\\u4e2d\r\n")
			source := legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL)
			for _, expected := range []int64{1, 1} {
				if n, err := owner.ExecuteWAPBaseSiteModifyWMLInfo(ctx, 1, source, parameters); err != nil || n != expected {
					t.Fatal("matched and no-op ExecuteNonQuery", n, err)
				}
			}
			after := siteInfoIsolatedRows(t, s.db)
			if len(before) != 2 || len(after) != 2 || !reflect.DeepEqual(before[1], after[1]) {
				t.Fatal("same-site different-user decoy changed")
			}
			converted := map[string]string{"sitename": parameters[0].Value.String(), "MaxPerPage_Default": "40", "MaxPerPage_Content": "30000", "MaxFileSize": "-100", "UpFileType": parameters[4].Value.String(), "CharFilter": parameters[5].Value.String(), "UAFilter": "UA_IP_more", "MailServer": " welcome&<b> ", "MailServerPassWord": "00100", "sitemoneyname": " coin ", "sitetype": "7"}
			for i, column := range wapChargeMoneyUserColumns {
				if value, changed := converted[column]; changed {
					want := strings.ToUpper(hex.EncodeToString([]byte(value)))
					if !after[0][i].Valid || after[0][i].String != want {
						t.Fatal("eleven-column exact storage", column, after[0][i], want)
					}
				} else if before[0][i] != after[0][i] {
					t.Fatal("unrelated original user column changed", column)
				}
			}
			parameters[11].Value = legacy.TextFromString("999999")
			if n, err := owner.ExecuteWAPBaseSiteModifyWMLInfo(ctx, 1, source, parameters); err != nil || n != 0 || !reflect.DeepEqual(after, siteInfoIsolatedRows(t, s.db)) {
				t.Fatal("zero-match behavior", n, err)
			}
			oldSite := auth.NewWAPUserModel()
			oldSite.SiteName, oldSite.SiteMoneyName, oldSite.CharFilter = legacy.TextFromString("old-title"), legacy.TextFromString("old-coin"), legacy.TextFromString("old-char")
			oldSite.UpFileType, oldSite.UAFilter, oldSite.MailServer, oldSite.MailServerPassWord = legacy.TextFromString("old-type"), legacy.TextFromString("oldUA_oldIP_extra"), legacy.TextFromString("old-mail"), legacy.TextFromString("old-gift")
			oldSite.SiteType = 1
			user := auth.NewWAPUserModel()
			user.ManagerLevel = legacy.TextFromString("01")
			form := map[string]string{"action": "gomod", "sitename": " new'\\\u4e2d ", "sitemoneyname": "coin", "MaxPerPage_Default": " +0040 ", "MaxPerPage_Content": "300", "MaxFileSize": "100", "UpFileType": "zip|any", "IPFilter": "newIP", "charfilter": "new-char", "UAFilter": "newUA", "MailServer": "new-mail", "MailServerPassWord": "00100", "sitetype": "7"}
			writes, categoryReads := 0, 0
			pageSteps := auth.WAPBaseSiteModifyWMLInfoPageSteps{
				RequestValue: func(k legacy.Text) (legacy.Text, error) { return legacy.TextFromString(form[k.String()]), nil },
				IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
					if id.String() != "1001" || level.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid=1000" {
						t.Fatal("owner-menu admission inputs", id, level, admin, back)
					}
					return nil
				},
				GetLang: func(v legacy.Text) (legacy.Text, error) {
					return legacy.TextFromString(strings.Split(v.String(), "|")[2]), nil
				},
				IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
				Config:  func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("fresh-update"), nil },
				GetConnectionString: func(instance legacy.Text) (any, error) {
					if instance.String() != "fresh-update" {
						t.Fatal("saved UPDATE provider", instance)
					}
					return owner, nil
				},
				ExecuteNonQuery: func(actual any, command int32, query legacy.Text, p []*auth.WAPBaseSiteModifyWMLInfoParameter) (int64, error) {
					if actual != owner {
						t.Fatal("fresh owner replaced")
					}
					writes++
					return owner.ExecuteWAPBaseSiteModifyWMLInfo(ctx, command, query, p)
				},
				NewSiteTypeBLL: func(instance legacy.Text) (any, error) { return runtime.NewSiteTypeBLL(ctx, instance) },
				GetSiteTypes: func(actual any) (*auth.WAPSiteTypeList, error) {
					categoryReads++
					return actual.(*WAPSiteTypeBLL).GetListVoALL()
				},
			}
			newPage := func() *auth.WAPBaseSiteModifyWMLInfoState {
				page, err := auth.NewWAPBaseSiteModifyWMLInfoState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-category"), nil })
				if err != nil {
					t.Fatal(err)
				}
				page.SiteID, page.UserID = legacy.TextFromString("1000"), legacy.TextFromString("1001")
				page.Site, page.User = oldSite, user
				return page
			}
			page := newPage()
			if err := auth.LoadWAPBaseSiteModifyWMLInfoPage(page, pageSteps); err != nil || page.INFO.String() != "OK" || page.SiteName.String() != "old-title" || page.Site != oldSite || page.UAFilter.String() != "oldUA" || page.IPFilter.String() != "oldIP" || len(page.ListVo.Values) != 18 || writes != 1 || categoryReads != 1 {
				t.Fatal("real write/stale site display/saved category flow", page.INFO, writes, categoryReads, err)
			}
			var title, ua string
			if err := s.db.QueryRowContext(ctx, "SELECT `sitename`,`UAFilter` FROM `user` WHERE `userid`=1000").Scan(&title, &ua); err != nil || title != form["sitename"] || ua != "newUA_newIP" {
				t.Fatal("page parameter write", title, ua, err)
			}
			beforeEmpty := siteInfoIsolatedRows(t, s.db)
			form["sitename"] = " \t\r\n "
			page = newPage()
			if err := auth.LoadWAPBaseSiteModifyWMLInfoPage(page, pageSteps); err != nil || page.INFO.String() != "NULL" || writes != 1 || categoryReads != 2 || !reflect.DeepEqual(beforeEmpty, siteInfoIsolatedRows(t, s.db)) {
				t.Fatal("required-empty must read categories without UPDATE", page.INFO, writes, categoryReads, err)
			}
			reports = append(reports, map[string]any{"database": catalog, "mode": mode, "matched_noop_one_and_zero_match": true, "eleven_columns_and_full_66_column_witness": true, "userid_only_not_siteid_or_logged_user": true, "raw_unicode_quote_backslash_newline": true, "real_page_write_stale_site_model": true, "required_empty_no_update": true, "fresh_update_and_saved_category_providers": true, "development_category_read_only_18_rows": true, "full_http_or_original_dll": false, "native_exception_domains_pending": true})
		})
	}
	if out := os.Getenv("KELIN_TEST_SITE_INFO_OUTPUT"); out != "" {
		raw, err := json.MarshalIndent(reports, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "normal-report.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
