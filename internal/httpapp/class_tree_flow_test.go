package httpapp

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/repository"
)

func TestClassTreeSessionScopeAndPendingCommands(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: sessions, Now: time.Now}
	router := Router(flow, PendingAuthenticator{})
	id := "dddddddddddddddddddddddd"
	session, _, err := sessions.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, target, form string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:8080"+target, strings.NewReader(form))
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
		out := httptest.NewRecorder()
		router.ServeHTTP(out, r)
		return out
	}
	if out := request("GET", "/Admin/ClassTree.aspx", ""); out.Code != 302 || out.Header().Get("Location") != "http://127.0.0.1:8080/admin/sessiontimeout.aspx" {
		t.Fatal("anonymous class access allowed")
	}
	session.SetString("Cache:ManagerLvl", "03")
	if out := request("GET", "/Admin/ClassTree.aspx", ""); out.Code != 302 || !strings.HasSuffix(out.Header().Get("Location"), "?type=01") {
		t.Fatal("editor gained class management")
	}
	session.SetString("Cache:ManagerLvl", "00")
	session.SetString("Cache:SiteId", "1000")
	if out := request("POST", "/Admin/ClassTree.aspx", "CommandType=del&hidHangBiaoShis=159"); out.Code != 503 {
		t.Fatal("unfinished postback fabricated success")
	}
	if out := request("GET", "/Admin/ClassTree.aspx?CommandType=del&hidHangBiaoShis=159", ""); out.Code != 503 {
		t.Fatal("unfinished GET command changed data")
	}
	join := " FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid"
	columns := "c.classid,c.childid,c.classname,s.typename,c.rank,c.hits,c.creatdate,c.HangBiaoShi"
	fields := []string{"classid", "childid", "classname", "typename", "rank", "hits", "creatdate", "HangBiaoShi"}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(c.classid)"+join+" WHERE c.userid=? AND c.childid=?")).WithArgs(int64(1000), int64(15)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT "+columns+join+" WHERE c.userid=? AND c.childid=? ORDER BY c.rank ASC,c.HangBiaoShi ASC LIMIT ? OFFSET ?")).WithArgs(int64(1000), int64(15), 30, 0).WillReturnRows(sqlmock.NewRows(fields).AddRow(16, 15, "子栏目", "模板", 2, 0, nil, nil))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT " + columns + join + " WHERE c.userid=? ORDER BY c.rank ASC")).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(fields).AddRow(16, 15, "子栏目", "模板", 2, 0, nil, nil))
	out := request("GET", "/ADMIN/CLASSTREE.ASPX?classid=15&siteid=999", "")
	if out.Code != 200 || !strings.Contains(out.Body.String(), "子栏目") || !strings.Contains(out.Body.String(), "上级ID:15") {
		t.Fatal("class page missing")
	}
	if v, _ := session.GetString("reflashJump"); v != "class" {
		t.Fatal("original refresh jump session not set")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
