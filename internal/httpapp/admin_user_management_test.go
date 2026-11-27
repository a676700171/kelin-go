package httpapp

import (
	"context"
	"database/sql/driver"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestAdminUserManagementLatestPrimaryDeputyRights(t *testing.T) {
	for _, c := range []struct {
		level                           string
		site, actor, target, targetSite int64
		targetLevel, proposed, want     string
	}{
		{"01", 7, 7, 72, 7, "02", "02", ""}, {"01", 7, 7, 73, 7, "03", "03", ""}, {"01", 7, 7, 72, 8, "02", "02", "06"},
		{"01", 7, 7, 7, 7, "01", "00", "07"}, {"01", 7, 7, 72, 7, "02", "04", ""},
		{"01", 7, 71, 73, 7, "03", "04", "06"}, {"01", 7, 71, 71, 7, "01", "02", "07"}, {"01", 7, 71, 1000, 7, "00", "00", "06"},
		{"00", 1000, 1000, 2000, 2000, "01", "01", ""}, {"00", 1000, 1000, 1001, 1000, "00", "00", ""},
		{"00", 1000, 1000, 1000, 1000, "00", "01", "07"}, {"00", 1000, 1001, 1002, 1002, "00", "00", "06"},
		{"01", 7, 71, 72, 7, "02", "02", ""}, {"01", 7, 71, 72, 7, "02", "03", "07"},
		{"01", 7, 7, 73, 7, "04", "01", ""}, {"01", 7, 7, 73, 7, "04", "00", "07"},
		{"00", 1000, 1001, 1002, 1002, "04", "01", ""}, {"00", 1000, 1001, 1001, 1000, "00", "01", "07"},
		{"00", 1000, 1000, 2000, 2000, "02", "00", ""}, {"00", 1000, 1001, 2000, 2000, "02", "00", "07"},
	} {
		u := &repository.AdminManagedUser{UserID: c.target, SiteID: c.targetSite, Values: map[string]string{"managerlvl": c.targetLevel}}
		if got := adminUserRightCode(c.level, c.site, c.actor, u, c.proposed); got != c.want {
			t.Fatalf("%+v got %q", c, got)
		}
	}
}

func TestAdminUserManagementProfileKeepsUsernameMoneyAndBlankPassword(t *testing.T) {
	values, err := legacy.ParseRequestValues("", []byte(url.Values{"tb_nickname": {"<n>"}, "tb_username": {"tampered"}, "tb_password": {"  "}, "tb_money": {"42"}, "tb_aihao": {" music "}, "tb_qq": {" 123 "}, "tb_rmb": {"999"}}.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	changes, msg, err := adminUserProfileChanges(values, &repository.AdminManagedUser{}, legacy.InputFilter{})
	if err != nil || msg != "" || changes["nickname"] != "&lt;n&gt;" || changes["aihao"] != "music_123" {
		t.Fatalf("changes=%v msg=%s err=%v", changes, msg, err)
	}
	for _, key := range []string{"password", "username", "money", "RMB"} {
		if _, ok := changes[key]; ok {
			t.Fatalf("rewrote %s", key)
		}
	}
}

func TestAdminUserManagementProfileOriginalPasswordHashAndValidation(t *testing.T) {
	values, _ := legacy.ParseRequestValues("", []byte("tb_nickname=n&tb_password=secret&tb_repw=secret"), "utf-8")
	changes, msg, err := adminUserProfileChanges(values, &repository.AdminManagedUser{}, legacy.InputFilter{})
	if err != nil || msg != "" || changes["password"] != legacy.MD5("secret") {
		t.Fatal("original password digest differs")
	}
	values.Form = append(values.Form, legacy.Parameter{Name: legacy.TextFromString("tb_repw"), Value: legacy.TextFromString("different")})
	if _, msg, err = adminUserProfileChanges(values, &repository.AdminManagedUser{}, legacy.InputFilter{}); err != nil || msg == "" {
		t.Fatal("mismatched confirmation accepted")
	}
	if _, _, err = adminUserExpiryChange(legacy.TextFromString("20261115"), &repository.AdminManagedUser{UserID: 72, SiteID: 7}); !errors.Is(err, ErrCompatibilityPending) {
		t.Fatal("unqualified date silently saved", err)
	}
}

func TestAdminUserManagementExpiryCalendarMonthsAndOwnerSkip(t *testing.T) {
	for _, text := range []string{"2026-11-15", "2024-02-29", "1753-01-01", "9999-12-31"} {
		date, err := parseAdminUserExpiryCalendar(legacy.TextFromString(text))
		if err != nil || date.Format("2006-01-02") != text {
			t.Fatalf("calendar %s err=%v", text, err)
		}
	}
	for _, text := range []string{"2026-02-29", "2026-04-31", "2026-00-01", "2026-13-01", "1752-12-31"} {
		if _, err := parseAdminUserExpiryCalendar(legacy.TextFromString(text)); !errors.Is(err, legacy.ErrCLRFormat) {
			t.Fatalf("invalid calendar %s err=%v", text, err)
		}
	}
	if date, notice, err := adminUserExpiryChange(legacy.TextFromString("not a date"), &repository.AdminManagedUser{UserID: 7, SiteID: 7}); date != nil || notice == "" || err != nil {
		t.Fatal("site owner date was parsed or changed")
	}
	if date, notice, err := adminUserExpiryChange(legacy.TextFromString("2026-04-31"), &repository.AdminManagedUser{UserID: 72, SiteID: 7}); date != nil || notice == "" || err != nil {
		t.Fatal("invalid date lost original catch boundary")
	}
}

func TestAdminUserManagementGuestAndNonManagerNeverQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: store}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, _, err := store.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	session.SetString("Cache:ManagerLvl", "02")
	for _, method := range []func(context.Context, *http.Request) (Response, error){flow.ServeAdminUserManage, flow.ServeAdminUserModify} {
		r := httptest.NewRequest(http.MethodGet, "http://example.test/Admin/UserManage.html", nil)
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
		response, e := method(context.Background(), r)
		if e != nil || response.Status != http.StatusFound || !strings.Contains(response.Header.Get("Location"), "sessiontimeout.html?type=01") {
			t.Fatalf("response=%+v err=%v", response, e)
		}
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminUserManagementPagingUsesSessionDefaultAndLegacyFields(t *testing.T) {
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, _, err := store.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	session.SetString("Cache:PageSize", "15")
	values, err := legacy.ParseRequestValues("DropDownList1=1&TextBox1=72&tb_pagecount=30&__EVENTTARGET=AspNetPager1&__EVENTARGUMENT=2", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := adminUserSearchInput(&adminPageContext{values: values, session: session}, 7, "01", legacy.InputFilter{})
	if err != nil || s.Page != 2 || s.PageSize != 30 || s.State != "1" || s.UserID == nil || *s.UserID != 72 || s.Super {
		t.Fatalf("search=%+v err=%v", s, err)
	}
}

func TestAdminUserManagementProfileDirectSubmitAndFreshReadback(t *testing.T) {
	for _, tc := range []struct {
		name, date, endTime, message                    string
		skipExpiry, failExpiry                          bool
		failProfile, submitCard, failCard, failCardRead bool
	}{
		{name: "valid calendar", date: "2030-02-28", endTime: "2030-02-28 00:00:00", message: "保存成功!"},
		{name: "invalid calendar continues profile", date: "2030-02-29", endTime: "2026-12-01 00:00:00", message: "资料保存成功! 有效期日期无效，未修改有效期。", skipExpiry: true},
		{name: "expiry SQL failure continues profile", date: "2030-02-28", endTime: "2026-12-01 00:00:00", message: "资料保存成功! 有效期修改失败，未确认有效期变更。", failExpiry: true},
		{name: "profile failure after expiry", date: "2030-02-28", endTime: "2030-02-28 00:00:00", message: "资料保存失败，未确认全部变更；可能已有部分写入，请核对。", failProfile: true},
		{name: "card failure after profile", date: "2030-02-28", endTime: "2030-02-28 00:00:00", message: "资料已保存，但名片保存失败；可能已有部分写入，请核对。", submitCard: true, failCard: true},
		{name: "card readback before success", date: "2030-02-28", endTime: "2030-02-28 00:00:00", message: "保存成功!", submitCard: true},
		{name: "card readback failure is not success", date: "2030-02-28", endTime: "2030-02-28 00:00:00", message: "保存后读取失败，页面资料未全部确认，请重新查询。", submitCard: true, failCardRead: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
			if err != nil {
				t.Fatal(err)
			}
			id := "bbbbbbbbbbbbbbbbbbbbbbbb"
			session, _, err := store.Open(&id)
			if err != nil {
				t.Fatal(err)
			}
			for key, value := range map[string]string{"Cache:ManagerLvl": "01", "Cache:UserID": "7", "Cache:SiteId": "7", "AdminUserManagement:CSRF": "test-csrf"} {
				session.SetString(key, value)
			}
			columns := strings.Split("userid,siteid,username,nickname,managerlvl,LockUser,sex,age,shenggao,tizhong,xingzuo,aihao,fenfuo,zhiye,city,mobile,email,money,moneyname,myBankMoney,expr,LoginTimes,remark,MailServerUserName,SessionTimeout,endTime,RMB", ",")
			row := func(nickname, expiry string) *sqlmock.Rows {
				values := make([]driver.Value, len(columns))
				for i := range values {
					values[i] = ""
				}
				values[0] = int64(72)
				values[1] = int64(7)
				values[2] = "kept"
				values[3] = nickname
				values[4] = "02"
				values[17] = int64(1234)
				values[25] = expiry
				return sqlmock.NewRows(columns).AddRow(values...)
			}
			query := "SELECT " + strings.Join(columns, ",") + " FROM `user` WHERE userid=? LIMIT 1"
			mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(72)).WillReturnRows(row("old", "2026-12-01 00:00:00"))
			mock.ExpectQuery("SELECT .* FROM wap_card WHERE userid").WithArgs(int64(72)).WillReturnRows(sqlmock.NewRows(strings.Split("ltd,realname,nameID,zhiye,tel,mobile,email,website,address,post,sale,bank,cardnum,ishidden", ",")))
			if !tc.skipExpiry {
				expect := mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET endTime=? WHERE userid=? AND siteid=?")).WithArgs(time.Date(2030, 2, 28, 0, 0, 0, 0, legacy.Shanghai()), int64(72), int64(7))
				if tc.failExpiry {
					expect.WillReturnError(errors.New("expiry write failed"))
				} else {
					expect.WillReturnResult(sqlmock.NewResult(0, 1))
				}
			}
			profileExpect := mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `nickname`=? WHERE userid=?")).WithArgs("new", int64(72))
			if tc.failProfile {
				profileExpect.WillReturnError(errors.New("profile write failed"))
			} else {
				profileExpect.WillReturnResult(sqlmock.NewResult(0, 1))
			}
			if tc.submitCard && !tc.failProfile {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM wap_card WHERE userid=?")).WithArgs(int64(72)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
				cardExpect := mock.ExpectExec("UPDATE wap_card SET")
				if tc.failCard {
					cardExpect.WillReturnError(errors.New("card write failed"))
				} else {
					cardExpect.WillReturnResult(sqlmock.NewResult(0, 1))
				}
			}
			nickname := "new"
			if tc.failProfile {
				nickname = "confirmed-old"
			}
			mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(72)).WillReturnRows(row(nickname, tc.endTime))
			cardColumns := strings.Split("ltd,realname,nameID,zhiye,tel,mobile,email,website,address,post,sale,bank,cardnum,ishidden", ",")
			cardValues := make([]driver.Value, len(cardColumns))
			for i := range cardValues {
				cardValues[i] = ""
			}
			cardValues[1] = "confirmed-card"
			cardReadExpect := mock.ExpectQuery("SELECT .* FROM wap_card WHERE userid").WithArgs(int64(72))
			if tc.failCardRead {
				cardReadExpect.WillReturnError(errors.New("card read failed"))
			} else {
				cardReadExpect.WillReturnRows(sqlmock.NewRows(cardColumns).AddRow(cardValues...))
			}
			mock.ExpectQuery("SELECT id,subclassname FROM wap2_smallType").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "subclassname"}))
			patterns := ""
			settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &patterns})
			if err != nil {
				t.Fatal(err)
			}
			flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: store, WAPSettings: settings, Now: func() time.Time {
				return time.Date(2026, 11, 15, 11, 0, 0, 0, legacy.Shanghai())
			}}
			body := "csrf=test-csrf&bt_ok=save&tb_nickname=new&tb_username=tampered&tb_password=&tb_money=999999999&tb_changDate=" + tc.date
			if tc.submitCard {
				body += "&tb_realname=submitted-card"
			}
			r := httptest.NewRequest(http.MethodPost, "http://example.test/Admin/UserModify.html?UserID=72", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
			response, err := flow.ServeAdminUserModify(context.Background(), r)
			if err != nil || response.Status != http.StatusOK || !strings.Contains(string(response.Body), tc.message) || !strings.Contains(string(response.Body), `value="`+nickname+`"`) || !strings.Contains(string(response.Body), tc.endTime) || strings.Contains(string(response.Body), "tampered") || strings.Contains(string(response.Body), "submitted-card") {
				t.Fatalf("status=%d err=%v", response.Status, err)
			}
			if (tc.failProfile || tc.failCard || tc.failCardRead) && strings.Contains(string(response.Body), "保存成功!") {
				t.Fatal("partial failure claimed success")
			}
			if !strings.Contains(string(response.Body), "1234") || strings.Contains(string(response.Body), "999999999") || strings.Contains(string(response.Body), `name="tb_money"`) {
				t.Fatal("profile submission changed or reflected injected money")
			}
			if !tc.failCardRead && !strings.Contains(string(response.Body), `value="confirmed-card"`) {
				t.Fatal("card was not read back from database")
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAdminUserManagementUsesConfiguredAdminFilterNotWAPRules(t *testing.T) {
	if _, err := (LegacyFlow{}).adminUserInputFilter(); !errors.Is(err, ErrCompatibilityPending) {
		t.Fatal("missing config was bypassed", err)
	}
	patterns := "bad"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &patterns})
	if err != nil {
		t.Fatal(err)
	}
	filter, err := (LegacyFlow{WAPSettings: settings}).adminUserInputFilter()
	if err != nil || filter.KLIn != "bad" {
		t.Fatal(filter, err)
	}
	values, _ := legacy.ParseRequestValues("TextBox3=%3Cbad%3E", []byte("tb_nickname=%3Cbad%3E&tb_password=bad&tb_repw=bad"), "utf-8")
	text, err := adminUserRead(values, "TextBox3", true, filter)
	if err != nil || text != "&lt;*&gt;" {
		t.Fatalf("filter search=%s err=%v", text, err)
	}
	changes, msg, err := adminUserProfileChanges(values, &repository.AdminManagedUser{}, filter)
	if err != nil || msg != "" || changes["nickname"] != "&lt;*&gt;" || changes["password"] != legacy.MD5("bad") {
		t.Fatal("configured filter or password boundary differs")
	}
	filter.KLFilterAll = "good"
	out, err := filter.Admin(legacy.TextFromString("good"))
	if err != nil || out.String() != "good" {
		t.Fatal("WAP-only filter leaked into admin")
	}
}

func TestAdminUserManagementStoredEntitiesSurviveSecondSave(t *testing.T) {
	posted := url.Values{
		"tb_nickname": {`<n>& "quoted" 'single' &lt;literal&gt;`},
		"tb_shenggao": {"<180>&"}, "tb_tizhong": {"<80>&"}, "tb_xingzuo": {"<star>&"},
		"tb_aihao": {"<music>&"}, "tb_qq": {"<123>&"},
		"tb_zhiye": {"<job>&"}, "tb_city": {"<city>&"}, "tb_mobile": {"<phone>&"},
		"tb_email": {"<mail>&"}, "tb_remark": {"<remark>&"}, "tb_MailServerUserName": {"<server>&"},
		"tb_moneyname": {"&lt;raw medal&gt;"},
	}
	values, err := legacy.ParseRequestValues("", []byte(posted.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	user := repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{}}
	first, message, err := adminUserProfileChanges(values, &user, legacy.InputFilter{})
	if err != nil || message != "" {
		t.Fatal(message, err)
	}
	for column, value := range first {
		user.Values[column] = value.(string)
	}
	body := render.AdminUserModify(render.AdminUserModifyPage{User: user})
	readback := url.Values{}
	for name := range posted {
		match := regexp.MustCompile(`name="` + regexp.QuoteMeta(name) + `" value="([^"]*)"`).FindStringSubmatch(body)
		if len(match) != 2 {
			t.Fatalf("missing readback %s", name)
		}
		// A browser decodes attribute entities once before submitting the value.
		readback.Set(name, html.UnescapeString(match[1]))
	}
	values, err = legacy.ParseRequestValues("", []byte(readback.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	second, message, err := adminUserProfileChanges(values, &user, legacy.InputFilter{})
	if err != nil || message != "" {
		t.Fatal(message, err)
	}
	for column, want := range first {
		if got := second[column]; got != want {
			t.Fatalf("second save changed %s: got %q want %q", column, got, want)
		}
	}
	if strings.Contains(body, `<n>`) || strings.Contains(body, `<music>`) {
		t.Fatal("decoding stored text created raw HTML")
	}
}

func TestAdminUserManagementOriginalNumericFallbacks(t *testing.T) {
	for _, tc := range []struct {
		input, height, weight string
		age                   int64
	}{
		{"invalid", "180", "120", 20}, {"", "180", "120", 20},
		{"2147483648", "180", "120", 20}, {"-2147483649", "180", "120", 20},
		{" +00181 ", "+00181", "+00181", 181}, {"-5", "-5", "-5", -5}, {"40000", "40000", "40000", 40000},
	} {
		values, _ := legacy.ParseRequestValues("", []byte(url.Values{"tb_nickname": {"n"}, "tb_shenggao": {tc.input}, "tb_tizhong": {tc.input}, "tb_age": {tc.input}}.Encode()), "utf-8")
		changes, message, err := adminUserProfileChanges(values, &repository.AdminManagedUser{}, legacy.InputFilter{})
		if err != nil || message != "" || changes["shenggao"] != tc.height || changes["tizhong"] != tc.weight || changes["age"] != tc.age {
			t.Fatalf("input %q changes=%v message=%s err=%v", tc.input, changes, message, err)
		}
	}
}

func TestAdminUserManagementNonPositiveSessionIDsNeverQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, _, err := store.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	session.SetString("Cache:ManagerLvl", "01")
	flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: store}
	for _, pair := range [][2]string{{"0", "7"}, {"7", "0"}, {"-1", "7"}, {"7", "-1"}} {
		session.SetString("Cache:SiteId", pair[0])
		session.SetString("Cache:UserID", pair[1])
		for _, method := range []func(context.Context, *http.Request) (Response, error){flow.ServeAdminUserManage, flow.ServeAdminUserModify} {
			r := httptest.NewRequest(http.MethodGet, "http://example.test/Admin/UserModify.html?UserID=72", nil)
			r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
			response, err := method(context.Background(), r)
			if err != nil || response.Status != http.StatusFound || !strings.Contains(response.Header.Get("Location"), "sessiontimeout.html") {
				t.Fatalf("ids=%v response=%+v err=%v", pair, response, err)
			}
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminUserManagementContactInputsAndRepeatedSelectionAreFormSafe(t *testing.T) {
	values, err := legacy.ParseRequestValues("hidHangBiaoShis=999&TextBox5=%20mail%40test%20&TextBox7=%2013800138000%20&TextBox8=%20%3C123%3E%20", []byte("hidHangBiaoShis=72&hidHangBiaoShis=73%2C74"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	selected, err := adminUserSelectedIDs(values, legacy.InputFilter{})
	if err != nil || selected != "72,73,74" {
		t.Fatalf("selected=%q err=%v", selected, err)
	}
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, _, err := store.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := adminUserSearchInput(&adminPageContext{values: values, session: session}, 7, "01", legacy.InputFilter{})
	if err != nil || s.Email != "mail@test" || s.Mobile != "13800138000" || s.QQ != "&lt;123&gt;" || s.Super {
		t.Fatalf("search=%+v err=%v", s, err)
	}
	for _, money := range []string{"42", "not a number", "9223372036854775808", "-100"} {
		values, _ := legacy.ParseRequestValues("", []byte(url.Values{"tb_nickname": {"new"}, "tb_money": {money}, "money": {money}}.Encode()), "utf-8")
		changes, message, err := adminUserProfileChanges(values, &repository.AdminManagedUser{Values: map[string]string{"money": "1234"}}, legacy.InputFilter{})
		if err != nil || message != "" || changes["nickname"] != "new" {
			t.Fatalf("money injection affected profile validation: %v %s %v", changes, message, err)
		}
		if _, exists := changes["money"]; exists {
			t.Fatal("injected money reached writable profile")
		}
	}
}

func TestAdminUserManagementBatchMessagesDoNotClaimAtomicOrUnconfirmedSuccess(t *testing.T) {
	result := repository.AdminUserLockBatchResult{Entries: []repository.AdminUserLockResult{{UserID: 72, Matched: true}, {UserID: 82}}, FailedIndex: 2}
	message := adminUserLockMessage(true, result, repository.ErrAdminUserLockInput)
	if !strings.Contains(message, "第 3 项用户编号无效") || !strings.Contains(message, "此前变更不回滚") || !strings.Contains(message, "已确认 1 项") || strings.Contains(message, "处理完成") {
		t.Fatal(message)
	}
	result.Unconfirmed = true
	message = adminUserLockMessage(false, result, repository.ErrAdminUserLockUnconfirmed)
	if !strings.Contains(message, "可能已有部分写入") || !strings.Contains(message, "未继续后续用户") || strings.Contains(message, "处理完成") {
		t.Fatal(message)
	}
}

func TestAdminUserManagementNewBatchControllerRefreshesPartialResults(t *testing.T) {
	for _, tc := range []struct {
		name, command, selection, message string
		state                             int64
		super, failList, badSecond        bool
	}{
		{"lock repeated form", "Lock", "hidHangBiaoShis=72&hidHangBiaoShis=73", "锁定处理完成。已确认 2 项", 1, false, false, false},
		{"unlock super", "UnLock", "hidHangBiaoShis=72%2C73", "解锁处理完成。已确认 2 项", 0, true, false, false},
		{"malformed after first", "Lock", "hidHangBiaoShis=72%2Cbad%2C74", "第 2 项用户编号无效", 1, false, false, true},
		{"read refresh failed", "UnLock", "hidHangBiaoShis=72%2C73", "解锁处理完成。已确认 2 项", 0, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
			if err != nil {
				t.Fatal(err)
			}
			id := "bbbbbbbbbbbbbbbbbbbbbbbb"
			session, _, err := store.Open(&id)
			if err != nil {
				t.Fatal(err)
			}
			level := "01"
			if tc.super {
				level = "00"
			}
			for key, value := range map[string]string{"Cache:ManagerLvl": level, "Cache:UserID": "7", "Cache:SiteId": "7", "AdminUserManagement:CSRF": "test-csrf"} {
				session.SetString(key, value)
			}
			ids := []int64{72, 73}
			if tc.badSecond {
				ids = ids[:1]
			}
			predicate := "userid=?"
			if !tc.super {
				predicate += " AND siteid=?"
			}
			for _, target := range ids {
				update := mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET LockUser=? WHERE "+predicate) + "$")
				read := mock.ExpectQuery(regexp.QuoteMeta("SELECT LockUser FROM `user` WHERE "+predicate) + "$")
				if tc.super {
					update.WithArgs(tc.state, target)
					read.WithArgs(target)
				} else {
					update.WithArgs(tc.state, target, int64(7))
					read.WithArgs(target, int64(7))
				}
				update.WillReturnResult(sqlmock.NewResult(0, 1))
				read.WillReturnRows(sqlmock.NewRows([]string{"LockUser"}).AddRow(tc.state))
			}
			where := "1=1"
			if !tc.super {
				where += " AND u.siteid=?"
			}
			count := mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM `user` u WHERE "+where) + "$")
			if !tc.super {
				count.WithArgs(int64(7))
			}
			if tc.failList {
				count.WillReturnError(errors.New("list unavailable"))
			} else {
				count.WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				query := "SELECT userid,siteid,username,nickname,managerlvl,LockUser,sex,RMB,money,expr,mobile,LastLoginTime,LoginTimes,SessionTimeout,endTime FROM `user` u WHERE " + where + " ORDER BY `userid` DESC LIMIT ? OFFSET ?"
				list := mock.ExpectQuery(regexp.QuoteMeta(query))
				if tc.super {
					list.WithArgs(15, int64(0))
				} else {
					list.WithArgs(int64(7), 15, int64(0))
				}
				list.WillReturnRows(sqlmock.NewRows(strings.Split("userid,siteid,username,nickname,managerlvl,LockUser,sex,RMB,money,expr,mobile,LastLoginTime,LoginTimes,SessionTimeout,endTime", ",")))
				mock.ExpectQuery("SELECT id,subclassname FROM wap2_smallType").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "subclassname"}))
			}
			patterns := ""
			settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &patterns})
			if err != nil {
				t.Fatal(err)
			}
			flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: store, WAPSettings: settings}
			body := "csrf=test-csrf&CommandType=" + tc.command + "&" + tc.selection
			r := httptest.NewRequest(http.MethodPost, "http://example.test/Admin/UserManage.html?hidHangBiaoShis=999", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
			response, err := flow.ServeAdminUserManage(context.Background(), r)
			wantStatus := http.StatusOK
			if tc.failList {
				wantStatus = http.StatusServiceUnavailable
			}
			if err != nil || response.Status != wantStatus || !strings.Contains(string(response.Body), tc.message) {
				t.Fatalf("status=%d err=%v body=%s", response.Status, err, response.Body)
			}
			if tc.failList && (!strings.Contains(string(response.Body), "刷新用户列表失败") || strings.Contains(string(response.Body), `value="Lock"`)) {
				t.Fatal("failed refresh exposed writable or fictitious list")
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAdminUserManagementNewBatchRejectsInvalidOrQueryOnlyCSRF(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, _, err := store.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"Cache:ManagerLvl": "01", "Cache:UserID": "7", "Cache:SiteId": "7", "AdminUserManagement:CSRF": "test-csrf"} {
		session.SetString(key, value)
	}
	for _, body := range []string{"csrf=wrong&CommandType=Lock&hidHangBiaoShis=72%2C73", "CommandType=UnLock&hidHangBiaoShis=72%2C73"} {
		r := httptest.NewRequest(http.MethodPost, "http://example.test/Admin/UserManage.html?csrf=test-csrf", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
		response, err := (LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: store}).ServeAdminUserManage(context.Background(), r)
		if err != nil || response.Status != http.StatusForbidden {
			t.Fatalf("status=%d err=%v", response.Status, err)
		}
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
