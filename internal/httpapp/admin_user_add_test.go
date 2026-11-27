package httpapp

import (
	"context"
	"database/sql/driver"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type adminUserAddExactArgument struct {
	t     *testing.T
	want  driver.Value
	index int
}

func (a adminUserAddExactArgument) Match(value driver.Value) bool {
	if value != a.want {
		a.t.Logf("fixture INSERT argument %d differs: got %v, want %v", a.index, value, a.want)
		return false
	}
	return true
}

func TestAdminUserAddDraftTargetSitePreservesManagerBoundary(t *testing.T) {
	for _, tc := range []struct {
		level, value string
		want         int64
		fail         bool
	}{{"01", "8", 7, false}, {"00", "8", 8, false}, {"00", "", 7, false}, {"00", "0", 0, true}, {"00", "bad", 0, true}, {"02", "8", 0, true}} {
		got, err := adminUserAddTargetSite(7, tc.level, tc.value)
		if got != tc.want || (err != nil) != tc.fail {
			t.Fatal(tc, got, err)
		}
	}
}

func TestAdminUserAddDraftCaptchaUsesConfiguredBranch(t *testing.T) {
	fields := map[string]string{"tousername": "member", "tonickname": "nickname", "topassword": "secret", "toemail": "mail@example.test", "codecheck": "1234", "codechecks": "12345"}
	if got := adminUserAddRequiredAndCaptcha(fields, false, "", false); got != "" {
		t.Fatal(got)
	}
	if got := adminUserAddRequiredAndCaptcha(fields, true, "9999", true); got != "CHECKERR" {
		t.Fatal(got)
	}
	if got := adminUserAddRequiredAndCaptcha(fields, true, "1234", true); got != "" {
		t.Fatal(got)
	}
	fields["codechecks"] = "123"
	if got := adminUserAddRequiredAndCaptcha(fields, false, "", false); got != "CHECKERR" {
		t.Fatal(got)
	}
	fields["toemail"] = " "
	if got := adminUserAddRequiredAndCaptcha(fields, true, "1234", true); got != "NULL" {
		t.Fatal(got)
	}
}

func TestAdminUserAddDraftOriginalNamePolicyWithoutPublicCloseGate(t *testing.T) {
	policy := repository.RegistrationConfig{IsClose: 1, MinimumUsernameSize: 4, UsernameFilter: "admin|root"}
	for _, tc := range [][2]string{{"new1", ""}, {"abc", "MAXLEN"}, {"admin", "HASEXISTUSERNAME"}, {"new_user", "NOTENORNUM"}} {
		if got := adminUserAddNameValidation(tc[0], policy); got != tc[1] {
			t.Fatal(tc, got)
		}
	}
}

func TestAdminUserAddDraftNonManagersAndNonPositiveSessionStopBeforeDB(t *testing.T) {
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
	flow := LegacyFlow{Sessions: store, Users: repository.Users{DB: db, Timeout: time.Second}}
	for _, level := range []string{"", "02", "03", "04", "01"} {
		session.SetString("Cache:ManagerLvl", level)
		session.SetString("Cache:SiteId", "0")
		session.SetString("Cache:UserID", "0")
		for _, method := range []func(context.Context, *http.Request) (Response, error){flow.ServeAdminWapReg, flow.ServeAdminWapRegSite} {
			r := httptest.NewRequest(http.MethodGet, "http://example.test/Admin/admin_wapreg.html", nil)
			r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
			response, err := method(context.Background(), r)
			if err != nil || response.Status != http.StatusFound {
				t.Fatal(level, response, err)
			}
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminUserAddDraftActualPostInsertThenConfirmedReadbackWithPublicRegistrationClosed(t *testing.T) {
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
	for key, value := range map[string]string{"Cache:ManagerLvl": "01", "Cache:SiteId": "7", "Cache:UserID": "7", "AdminUserAdd:CSRF": "test-csrf"} {
		session.SetString(key, value)
	}
	profileColumns := strings.Split("userid,siteid,username,nickname,managerlvl,LockUser,sex,age,shenggao,tizhong,xingzuo,aihao,fenfuo,zhiye,city,mobile,email,money,moneyname,myBankMoney,expr,LoginTimes,remark,MailServerUserName,SessionTimeout,endTime,RMB", ",")
	profileRow := func(id int64, name, level string) *sqlmock.Rows {
		cells := make([]driver.Value, len(profileColumns))
		for i := range cells {
			cells[i] = ""
		}
		cells[0] = id
		cells[1] = int64(7)
		cells[2] = name
		cells[3] = "nickname"
		cells[4] = level
		return sqlmock.NewRows(profileColumns).AddRow(cells...)
	}
	mock.ExpectQuery("SELECT .* FROM `user` WHERE userid").WithArgs(int64(7)).WillReturnRows(profileRow(7, "owner", "01"))
	siteColumns := strings.Split("userid,siteid,username,nickname,managerlvl,mobile,email,moneyregular,lockuser,sitename,siteimg,siteuptip,sitedowntip,siteposition,siterowremark,SiteListFlag,sitelist,sitetype,MaxPerpage_default,MaxPerpage_content,MaxFileSize,UpFileType,CharFilter,UAFilter,MailServer,MailServerPassWord,sitemoneyname,siteright,isValid,endTime,lvlNumer,lvlTimeImg,lvlRegular,SaveupfilesPath,SidTimeOut,version,sitespace,myspace,sitevip,isCheck", ",")
	siteCells := make([]driver.Value, len(siteColumns))
	for i := range siteCells {
		siteCells[i] = "0"
	}
	siteCells[0] = int64(7)
	siteCells[1] = int64(7)
	siteCells[2] = "owner"
	siteCells[3] = "owner"
	siteCells[4] = "01"
	siteCells[19] = "30"
	siteCells[22] = ""
	siteCells[24] = ""
	siteCells[25] = "0"
	siteCells[29] = ""
	siteCells[35] = ""
	mock.ExpectQuery("SELECT .* FROM `user` WHERE userid=siteid").WithArgs("2026-11-15", int64(7)).WillReturnRows(sqlmock.NewRows(siteColumns).AddRow(siteCells...))
	mock.ExpectQuery("SELECT isClose,myorder,myorderid,checkCode,remark,firstName FROM wap_sms_reg").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"isClose", "myorder", "myorderid", "checkCode", "remark", "firstName"}).AddRow(1, "", 0, "", "", "new"))
	mock.ExpectQuery("SELECT length,filter FROM domainname").WillReturnRows(sqlmock.NewRows([]string{"length", "filter"}).AddRow(4, "admin"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT username FROM `user`")).WithArgs().WillReturnRows(sqlmock.NewRows([]string{"username"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT nickname FROM `user` WHERE siteid=?")).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"nickname"}))
	// GetSiteInfo preserves the original minimum-content-page-size of 100.
	args := []driver.Value{int64(7), "new1", "nickname", legacy.MD5("secret"), "02", "0", "13", "mail@example.test", int64(0), "127.0.0.1", int64(100), "这家伙很懒，什么都没留下！"}
	for i, value := range args {
		args[i] = adminUserAddExactArgument{t: t, want: value, index: i}
	}
	mock.ExpectExec("INSERT INTO `user`").WithArgs(args...).WillReturnResult(sqlmock.NewResult(72, 1))
	mock.ExpectQuery("SELECT .* FROM `user` WHERE userid").WithArgs(int64(72)).WillReturnRows(profileRow(72, "new1", "02"))
	empty := ""
	check := "0"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &empty, "KL_Filter_All": &empty, "KL_RegUser_CheckCode": &check})
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Sessions: store, Users: repository.Users{DB: db, Timeout: time.Second}, WAPSettings: settings, Now: func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai()) }, TickCount: func() (int32, error) { return 1234, nil }, CheckIPTime: 99999}
	form := url.Values{"csrf": {"test-csrf"}, "action": {"goadd"}, "siteid": {"7"}, "tositeid": {"8"}, "tousername": {"new1"}, "tonickname": {"nickname"}, "topassword": {"secret"}, "tomobile": {"13"}, "tosex": {"0"}, "toemail": {"mail@example.test"}, "codecheck": {"1234"}, "codechecks": {"12345"}}
	r := httptest.NewRequest(http.MethodPost, "http://example.test/Admin/admin_wapreg.html", strings.NewReader(form.Encode()))
	r.RemoteAddr = "127.0.0.1:1000"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
	response, err := flow.ServeAdminWapReg(context.Background(), r)
	if err != nil || response.Status != http.StatusOK || !strings.Contains(string(response.Body), "新增会员成功") || !strings.Contains(string(response.Body), "UserModify.html?UserID=72") || strings.Contains(string(response.Body), "secret") {
		t.Fatalf("status=%d err=%v body=%s expectations=%v", response.Status, err, response.Body, mock.ExpectationsWereMet())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
