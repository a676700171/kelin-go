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
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var visiteTestColumns = []string{"startcount", "vid", "vtoday", "vyestaday", "vtotal", "vstarttime", "vdate", "vtotal1", "vip", "vmonth", "vnowmonth", "vpremonth", "vyear", "vnowyear", "vweek", "vweeknum", "vuser", "vpass", "vemail", "vtitle", "vurl", "vcontent", "vbanzhu", "vregtime", "HangBiaoShi"}

const visiteSelect = "SELECT startcount,vid,vtoday,vyestaday,vtotal,vstarttime,vdate,vtotal1,vip,vmonth,vnowmonth,vpremonth,vyear,vnowyear,vweek,vweeknum,vuser,vpass,vemail,vtitle,vurl,vcontent,vbanzhu,vregtime,HangBiaoShi FROM vcount WHERE vuser=? LIMIT 1"

func visiteRows() *sqlmock.Rows {
	return sqlmock.NewRows(visiteTestColumns).AddRow(
		"1", "207", "2", "3", "748", "2009-12-27 22:16:00", "2012-10-14 00:00:00", "81",
		"192.0.2.11", "10", "2", "13", "2012", "17", "2", "42", "wap", "kelink.com",
		"mail@example.test", "我的网站", "http://kelink.com", "简介", "超级管理员", "2011-05-01 00:00:00", nil)
}

func visiteSession(t *testing.T, store *ASPNETSessionStore, id, level string) {
	t.Helper()
	session, emit, err := store.Open(&id)
	if err != nil || emit {
		t.Fatalf("session setup emit=%t err=%v", emit, err)
	}
	for key, value := range map[string]string{"Cache:UserName": "wap", "Cache:SiteId": "1000", "Cache:ManagerLvl": level} {
		if !session.SetString(key, value) {
			t.Fatalf("failed to set %s", key)
		}
	}
}

func TestVisiteIndexGETUsesOriginalModelAndManagerGate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, legacy.Shanghai())
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: store, Now: func() time.Time { return now }}
	router := Router(flow, PendingAuthenticator{})

	anonymous := httptest.NewRecorder()
	router.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "http://admin.example.test/visiteCount/index.aspx", nil))
	if anonymous.Code != http.StatusFound || anonymous.Header().Get("Location") != "http://admin.example.test/admin/sessiontimeout.aspx" {
		t.Fatalf("anonymous status=%d location=%q", anonymous.Code, anonymous.Header().Get("Location"))
	}

	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	visiteSession(t, store, id, "00")
	mock.ExpectQuery(regexp.QuoteMeta(visiteSelect)).WithArgs("wap").WillReturnRows(visiteRows())
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(fid) FROM fcount WHERE fuserid=?")).WithArgs(int64(1000)).
		WillReturnRows(sqlmock.NewRows([]string{"COUNT(fid)"}).AddRow(3))
	request := httptest.NewRequest(http.MethodGet, "http://admin.example.test/VISITECOUNT/INDEX.ASPX", nil)
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	for _, want := range []string{`value="748" id="tb_vtotal"`, `value="我的网站" id="tb_sitename"`, `>3</span>`, `value="2011/5/1" id="vstarttime"`} {
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) {
			t.Fatalf("status=%d missing=%q", response.Code, want)
		}
	}
	if strings.Contains(response.Body.String(), `id="tb_vtotal" disabled="disabled"`) {
		t.Fatal("super administrator statistics unexpectedly disabled")
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestVisiteIndexPOSTUpdatesOriginalFieldsAndShowsMessage(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, legacy.Shanghai())
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	visiteSession(t, store, id, "00")
	mock.ExpectQuery(regexp.QuoteMeta(visiteSelect)).WithArgs("wap").WillReturnRows(visiteRows())
	update := "UPDATE vcount SET startcount=?,vtoday=?,vyestaday=?,vtotal=?,vstarttime=?,vdate=?,vtotal1=?,vip=?,vmonth=?,vnowmonth=?,vpremonth=?,vyear=?,vnowyear=?,vweek=?,vweeknum=?,vpass=?,vemail=?,vtitle=?,vurl=?,vcontent=?,vbanzhu=?,vregtime=? WHERE vuser=?"
	mock.ExpectExec(regexp.QuoteMeta(update)).WithArgs(
		int64(8), int64(5), int64(6), int64(900), time.Date(2009, 12, 27, 22, 16, 0, 0, legacy.Shanghai()),
		time.Date(2012, 10, 14, 0, 0, 0, 0, legacy.Shanghai()), int64(81), "192.0.2.11", "10", int64(4), int64(3),
		"2012", int64(20), int64(7), "42", "kelink.com", "owner@example.test", "site", "http://example.test",
		"content", "owner", time.Date(2012, 6, 2, 0, 0, 0, 0, legacy.Shanghai()), "wap").WillReturnResult(sqlmock.NewResult(0, 1))
	form := url.Values{
		"tb_vnowyear": {"20"}, "tb_vnowmonth": {"4"}, "tb_vpremonth": {"3"}, "tb_vweek": {"7"},
		"tb_vtoday": {"5"}, "tb_vyestaday": {"6"}, "tb_vtotal": {"900"}, "tb_startcount": {"8"},
		"vstarttime": {"2012/6/2"}, "tb_homeurl": {"http://example.test"}, "tb_sitename": {"site"},
		"tb_homeemail": {"owner@example.test"}, "tb_homebanzhu": {"owner"}, "tb_homecontent": {"content"},
	}
	request := httptest.NewRequest(http.MethodPost, "http://admin.example.test/visiteCount/index.aspx", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
	response := httptest.NewRecorder()
	Router(LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: store, Now: func() time.Time { return now }}, PendingAuthenticator{}).ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `alert('保存成功！')`) || !strings.Contains(response.Body.String(), `value="900" id="tb_vtotal"`) {
		t.Fatalf("status=%d body_len=%d", response.Code, response.Body.Len())
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestVisiteIndexOriginalActionRedirectsBeforeManagerCheck(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "http://admin.example.test/visiteCount/index.aspx?action=webAdmin", nil)
	Router(LegacyFlow{Sessions: mustTestSessionStore(t), Now: time.Now}, PendingAuthenticator{}).ServeHTTP(response, request)
	if response.Code != http.StatusFound || response.Header().Get("Location") != "userlist.aspx" {
		t.Fatalf("status=%d location=%q", response.Code, response.Header().Get("Location"))
	}
}

func mustTestSessionStore(t *testing.T) *ASPNETSessionStore {
	t.Helper()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	return store
}
