package httpapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/repository"
)

func TestAddClassSessionFormAndOriginalActionOrder(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	id := "eeeeeeeeeeeeeeeeeeeeeeee"
	session, _, err := sessions.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	router := Router(LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: sessions}, PendingAuthenticator{})
	request := func(method, target, body, charset string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:8080"+target, strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
		if charset != "" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset="+charset)
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, r)
		return out
	}
	if out := request("GET", "/Admin/AddClass.aspx?classid=0", "", ""); out.Code != 302 {
		t.Fatal("anonymous add access")
	}
	session.SetString("Cache:ManagerLvl", "03")
	if out := request("POST", "/Admin/AddClass.aspx", "Action=add", ""); out.Code != 302 || !strings.HasSuffix(out.Header().Get("Location"), "?type=01") {
		t.Fatal("editor gained add access")
	}
	session.SetString("Cache:ManagerLvl", "00")
	session.SetString("Cache:SiteId", "1000")
	options := func() {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT typeid,typename FROM sys_wap_all_type WHERE systype='function' ORDER BY `rank` ASC")).WillReturnRows(sqlmock.NewRows([]string{"typeid", "typename"}).AddRow(2, "常用功能模块"))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT a.typeid,a.type,a.typename FROM systype a INNER JOIN `user` b ON a.createuserid=b.userid WHERE b.managerlvl='00' ORDER BY a.rank ASC")).WillReturnRows(sqlmock.NewRows([]string{"typeid", "type", "typename"}).AddRow(4, 2, "文章列表"))
	}
	options()
	if out := request("GET", "/ADMIN/ADDCLASS.ASPX?classid=0&Action=ADD&siteid=999", "", ""); out.Code != 200 || !strings.Contains(out.Body.String(), "栏目首页") || !strings.Contains(out.Body.String(), "文章列表") {
		t.Fatal("GET template/action case mismatch")
	}
	options()
	if out := request("POST", "/Admin/AddClass.aspx", "Action=add&classid=0&classname=&typeid=2", ""); out.Code != 200 || !strings.Contains(out.Body.String(), "新增失败!") || !strings.Contains(out.Body.String(), "window.history.back();") {
		t.Fatal("empty name fabricated success")
	}
	for _, c := range []struct{ method, name, encoded, charset string }{{"POST", "栏目&lt;&amp;", url.QueryEscape("栏目<&"), "utf-8"}, {"POST", "栏目", "%C0%B8%C4%BF", "gb2312"}, {"GET", "GET-add", "GET-add", ""}} {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT CURRENT_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"time"}).AddRow("2026-10-29 12:00:00.000000"))
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `class` (childid,userid,classname,typeid,siteimg,adminusername,ismodel,ishidden,password,siterowremark,needmoney,submoney,allowuser,creatdate) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)")).WithArgs(int64(0), int64(1000), c.name, int64(4), "NetImages/no.gif", "", int64(10), int64(0), "", "", "", "", "", "2026-10-29 12:00:00").WillReturnResult(sqlmock.NewResult(159, 1))
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `class` SET `rank`=? WHERE classid=?")).WithArgs(int64(159), int64(159)).WillReturnResult(sqlmock.NewResult(0, 1))
		body := "Action=add&classid=0&classname=" + c.encoded + "&typeid=4&ismodel=10&ishidden=0&backurl=ClassTree.aspx&siteid=999"
		target := "/Admin/AddClass.aspx"
		if c.method == "GET" {
			target += "?" + body
			body = ""
		}
		out := request(c.method, target, body, c.charset)
		if out.Code != 302 || out.Header().Get("Location") != "ClassTree.aspx?classid=0" {
			t.Fatal("insert/redirect/session scope or GET Action changed", out.Code, out.Body.String())
		}
	}
	if out := request("POST", "/Admin/AddClass.aspx", "Action=add&classid=0&classname=x&typeid=4&ismodel=1%2B2&ishidden=0", ""); out.Code != 503 {
		t.Fatal("untranslated T-SQL expression fabricated success")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
