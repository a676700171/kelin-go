package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeAdminForumRepliesTestValues(t *testing.T, query, form string) legacy.RequestValues {
	t.Helper()
	values, err := legacy.ParseRequestValues(query, []byte(form), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func TestNativeAdminForumRepliesPageInputPreservesOriginalFieldsAndLatestFilter(t *testing.T) {
	values := nativeAdminForumRepliesTestValues(t, "", "DropDownList1=1&TextBox3=01000&TextBox1=7&TextBox4=9&TextBox2=%26%22%27%24&bt_DoSearch=query")
	f, c, err := nativeAdminForumRepliesInputs(values, NativeAdminForumRepliesControls{}, true, 1000, "", true)
	if err != nil || !f.SearchEvent || f.Keyword != "&amp;\u201c\u2018$" || f.DevID == nil || *f.DevID != "01000" || f.ClassID == nil || *f.ClassID != 7 || f.BookID == nil || *f.BookID != 9 || c.PageSize != 25 || c.Keyword != "&\"'$" {
		t.Fatal(f, c, err)
	}
}

func TestNativeAdminForumRepliesScopedBindAndSearchAreNotCollapsed(t *testing.T) {
	state := NativeAdminForumRepliesControls{ClassID: "77", BookID: "99", Keyword: "old", Page: 1, PageSize: 25, OrderField: "id", OrderType: 1}
	f, _, err := nativeAdminForumRepliesInputs(nativeAdminForumRepliesTestValues(t, "classid=7&bookid=9", ""), state, false, 1000, "", false)
	if err != nil || f.ClassID == nil || *f.ClassID != 7 || f.BookID == nil || *f.BookID != 9 || f.Keyword != "" {
		t.Fatal(f, err)
	}
	f, _, err = nativeAdminForumRepliesInputs(nativeAdminForumRepliesTestValues(t, "classid=7&bookid=9", "CommandType=Check"), state, false, 1000, "", true)
	if err != nil || f.ClassID != nil || f.BookID != nil || f.Keyword != "" {
		t.Fatal("scoped POST bindData incorrectly restored instance fields", f, err)
	}
	f, _, err = nativeAdminForumRepliesInputs(nativeAdminForumRepliesTestValues(t, "", "TextBox1=7&TextBox4=9&TextBox2=x&bt_DoSearch=query"), state, false, 1000, "", true)
	if err != nil || !f.SearchEvent || f.Keyword != "x" || f.ClassID == nil || *f.ClassID != 7 {
		t.Fatal(f, err)
	}
}

func TestNativeAdminForumRepliesPageGoAndSortOriginalToggle(t *testing.T) {
	state := NativeAdminForumRepliesControls{Page: 1, PageSize: 25, OrderField: "id", OrderType: 1}
	f, state, err := nativeAdminForumRepliesInputs(nativeAdminForumRepliesTestValues(t, "sort=id", ""), state, true, 1000, "", false)
	if err != nil || f.OrderType != 0 {
		t.Fatal(f, state, err)
	}
	f, state, err = nativeAdminForumRepliesInputs(nativeAdminForumRepliesTestValues(t, "sort=id", ""), state, true, 1000, "", false)
	if err != nil || f.OrderType != 1 {
		t.Fatal(f, state, err)
	}
	f, state, err = nativeAdminForumRepliesInputs(nativeAdminForumRepliesTestValues(t, "", "bt_go=Go&tb_page=2&tb_pagecount=50"), state, true, 1000, "", true)
	if err != nil || f.Page != 2 || state.PageSize != 50 {
		t.Fatal(f, state, err)
	}
}

func TestNativeAdminForumRepliesPageRejectsInjectedScopeAndInvalidEvents(t *testing.T) {
	for _, item := range []struct{ q, f string }{{"siteid=2000", ""}, {"CommandType=Check", ""}, {"sort=devid", ""}, {"", "bt_go=x&tb_page=0&tb_pagecount=25"}, {"", "bt_go=x&bt_DoSearch=x"}, {"", "DropDownList1=2"}, {"", "TextBox1=7%20OR%201=1&bt_DoSearch=x"}} {
		if _, _, err := nativeAdminForumRepliesInputs(nativeAdminForumRepliesTestValues(t, item.q, item.f), NativeAdminForumRepliesControls{}, false, 1000, "", item.f != ""); err == nil {
			t.Fatal(item)
		}
	}
}

func nativeAdminForumRepliesTestService(t *testing.T, role string) (*NativeAdminForumRepliesPageService, *ASPNETSession) {
	t.Helper()
	reads, _, _, _, session := nativeAdminReadsTestFixture(t, role)
	read, readMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	command, commandMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := readMock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		if err := commandMock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = read.Close()
		_ = command.Close()
	})
	service, err := NewNativeAdminForumRepliesPageService(reads, repository.NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second}, "unadmitted-test-ddl", func(NativeAdminForumRepliesPresentation) (string, error) { return "must not render", nil })
	if err != nil {
		t.Fatal(err)
	}
	return service, session
}

func nativeAdminForumRepliesTestRequest(session *ASPNETSession, method, path string, form url.Values, cookie bool) *http.Request {
	request := nativeAdminSiteTestRequest(method, path, session.ID(), form)
	if cookie {
		request.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
	}
	return request
}

func TestNativeAdminForumRepliesWEBLoginAdmits03WithoutWAPCookieOrClassAdmin(t *testing.T) {
	service, session := nativeAdminForumRepliesTestService(t, "03")
	request := nativeAdminForumRepliesTestRequest(session, http.MethodGet, NativeAdminScopedForumRepliesPath, nil, false)
	page, err := openNativeAdminGlobalForumPage(service.reads.dependencies.Sessions, request)
	if err != nil {
		t.Fatal(err)
	}
	a, gate, err := service.authorize(context.Background(), page, false)
	if err != nil || gate.Outcome != auth.NativeAdminOperationGranted || a.Role != "03" || !a.ReadAllowed() || len(gate.SetCookies) != 0 {
		t.Fatal(a, gate, err)
	}
	a.Command = "check"
	if !errors.Is(a.CommandAllowed(), auth.ErrNativeAdminForumRepliesDenied) {
		t.Fatal("03 check incorrectly granted", a)
	}
}

func TestNativeAdminForumRepliesWEBRequiresProofAndFreshPassword(t *testing.T) {
	service, session := nativeAdminForumRepliesTestService(t, "01")
	request := nativeAdminForumRepliesTestRequest(session, http.MethodPost, NativeAdminScopedForumRepliesPath, url.Values{"CommandType": {"check"}}, false)
	page, err := openNativeAdminGlobalForumPage(service.reads.dependencies.Sessions, request)
	if err != nil {
		t.Fatal(err)
	}
	a, gate, err := service.authorize(context.Background(), page, false)
	if err != nil || gate.Outcome != auth.NativeAdminOperationGranted {
		t.Fatal(a, gate, err)
	}
	proof, _ := session.GetString(nativeAdminLoginProofKey)
	a.Command = "check"
	adapter := &nativeAdminForumRepliesRequestAdapter{service: service, page: page, request: request, base: a.NativeAdminForumRepliesAdmission, proof: proof, password: a.password}
	if err := adapter.fresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	accounts := service.reads.dependencies.Accounts.(*nativeAdminSiteAccountsFixture)
	accounts.account.Profile.Password += "changed"
	if err := adapter.fresh(context.Background()); !errors.Is(err, auth.ErrNativeAdminForumRepliesDenied) {
		t.Fatal("changed password admitted", err)
	}
	accounts.account.Profile.Password = a.password
	nativeAdminClearLoginProof(session)
	if err := adapter.fresh(context.Background()); !errors.Is(err, auth.ErrNativeAdminForumRepliesDenied) {
		t.Fatal("cleared proof admitted", err)
	}
}

func TestNativeAdminForumRepliesGlobal01ForbiddenBeforeSQL(t *testing.T) {
	service, session := nativeAdminForumRepliesTestService(t, "01")
	response, err := service.Handle(context.Background(), nativeAdminForumRepliesTestRequest(session, http.MethodGet, NativeAdminGlobalForumRepliesPath, nil, true))
	if err != nil || response.Status != http.StatusForbidden || strings.Contains(string(response.Body), "must not render") {
		t.Fatal(response, err)
	}
}

func TestNativeAdminForumRepliesBadCSRFAndNewProofDoNotWrite(t *testing.T) {
	service, session := nativeAdminForumRepliesTestService(t, "03")
	prefix := nativeAdminForumRepliesPrefix(false)
	if !session.SetString(prefix+"ReviewCSRF", "old-token") || !session.SetString(prefix+"Proof", "old-proof") {
		t.Fatal("session write")
	}
	request := nativeAdminForumRepliesTestRequest(session, http.MethodPost, NativeAdminScopedForumRepliesPath, url.Values{"CommandType": {"Check"}, "hidHangBiaoShis": {"9"}, "csrf": {"old-token"}}, true)
	response, err := service.Handle(context.Background(), request)
	current, _ := session.GetString(prefix + "ReviewCSRF")
	if err != nil || response.Status != http.StatusForbidden || current == "old-token" {
		t.Fatal(response, current, err)
	}
}

func TestNativeAdminForumRepliesRegistrationRequiresDedicatedTwoRoutes(t *testing.T) {
	service, _ := nativeAdminForumRepliesTestService(t, "00")
	gin.SetMode(gin.TestMode)
	router := gin.New()
	if err := service.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	global, scoped := false, false
	for _, route := range router.Routes() {
		global = global || route.Path == NativeAdminGlobalForumRepliesPath
		scoped = scoped || route.Path == NativeAdminScopedForumRepliesPath
	}
	if !global || !scoped || service.RegisterNativeRoutes(router) == nil {
		t.Fatal("routes missing or duplicate accepted")
	}
}
