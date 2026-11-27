package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const nativeLinkModifyChainReadSQL = "SELECT `id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`last_time`,`smalltype`,`MakerID` AS `makerid`,`HangBiaoShi`,`book_img`,`book_file`,`redirectURL` FROM `wap_link` WHERE `id`=? LIMIT 1"
const nativeLinkModifyChainWriteSQL = "UPDATE `wap_link` SET `userid`=?,`book_classid`=?,`book_title`=?,`book_author`=?,`book_pub`=?,`book_content`=?,`book_re`=?,`book_click`=?,`book_date`=?,`book_good`=?,`book_top`=?,`ishidden`=?,`smalltype`=?,`makerid`=?,`HangBiaoShi`=?,`redirectURL`=?,`book_img`=?,`book_file`=? WHERE `id`=?"

var nativeLinkModifyChainColumns = []string{"id", "userid", "book_classid", "book_title", "book_author", "book_pub", "book_content", "book_re", "book_click", "book_date", "book_good", "book_top", "ishidden", "last_time", "smalltype", "makerid", "HangBiaoShi", "book_img", "book_file", "redirectURL"}

type nativeLinkModifyChain struct {
	flow    LegacyFlow
	session *ASPNETSession
	mock    sqlmock.Sqlmock
	db      *sql.DB
}

func newNativeLinkModifyChain(t *testing.T) *nativeLinkModifyChain {
	t.Helper()
	// This is the real culture engine used by the native manager and input
	// filter. Its existing engineering resource prerequisite remains visible.
	culture := bookReNLSHTTP(t)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	empty := ""
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &empty, "KL_Filter_All": &empty})
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, legacy.Shanghai()) }
	users := repository.Users{DB: db, Timeout: 5 * time.Second}
	flow := LegacyFlow{Users: users, Culture: culture, WAPSettings: settings, Sessions: store, Now: now}
	flow.WAPBLL = repository.NewWAPBLLRuntimeWithCommands(users, db, now)
	return &nativeLinkModifyChain{flow: flow, session: session, mock: mock, db: db}
}

// This is an already-resolved lifecycle frame, not a fake GetModel callback or
// a replacement permission decision. The production manager still checks the
// real column-admin rule and the production BLL executes every expected query.
func nativeLinkModifyChainState() *auth.WAPLinkModifyState {
	x := legacy.TextFromString
	s := nativeLinkModifyPageFixture("42", "04", "|42|")
	s.InstanceName = x("kelinkWAP_Check")
	s.ID, s.Page = legacy.Text{}, legacy.Text{}
	s.SID, s.SID1 = x("canonical-member"), x("sealed-member")
	s.Ver, s.Lang, s.R = x("2"), x("0"), x("123")
	s.LinkPaths.AdminModifyImage = nativeWAPLinkImageEditorPath
	return s
}

func (chain *nativeLinkModifyChain) run(t *testing.T, method, query string, form url.Values) (*auth.WAPLinkModifyState, *WAPHomepageHTTP, error) {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	target := nativeWAPLinkModifyPath
	if query != "" {
		target += "?" + query
	}
	c.Request = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	if method == http.MethodPost {
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{PageURLValues: nativeWAPLinkAdminPageURLValues})
	h.referenceSession = chain.session
	s := nativeLinkModifyChainState()
	base := auth.WAPHomepageSteps{}
	base.Body.ShowTip = func(_, _ legacy.Text) error { return errors.New("unexpected native chain tip") }
	// Use the actual input-filter binding rather than an identity RequestValue.
	base = chain.flow.bindHomepageRequestValue(h, s.WAPLoadBodyState, base)
	values, err := h.Values()
	if err != nil {
		return s, h, err
	}
	if _, err := nativeWAPLinkModifyRequest(method, values); err != nil {
		return s, h, err
	}
	unlock := chain.session.LockRequest()
	defer unlock()
	err = auth.LoadWAPLinkModifyLatestPage(s, chain.flow.bindLinkModifyNativePage(context.Background(), s, h, base))
	return s, h, err
}

func nativeLinkModifyChainReadGuard(mock sqlmock.Sqlmock) {
	const session = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),CURRENT_TIMESTAMP(6)"
	mock.ExpectQuery(regexp.QuoteMeta(session)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "clock"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", "2026-11-25 12:00:00.000000"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", desktopSaveMockDDL))
}

func nativeLinkModifyChainExpectRead(mock sqlmock.Sqlmock, site int64, title, author, pub, content, redirect string, maker int64) {
	nativeLinkModifyChainReadGuard(mock)
	mock.ExpectQuery(regexp.QuoteMeta(nativeLinkModifyChainReadSQL)).WithArgs(int64(73)).WillReturnRows(sqlmock.NewRows(nativeLinkModifyChainColumns).AddRow(int64(73), site, int64(8), title, author, pub, content, int64(2), int64(3), "2026-11-13 12:34:00", int64(4), int64(5), int64(0), "2026-10-31 01:23:45.123", int64(6), maker, int64(8), "images/original-logo.png", "images/a.png|images/b.png", redirect)).RowsWillBeClosed()
}

func nativeLinkModifyChainExpectWrite(mock sqlmock.Sqlmock) {
	const session = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"
	mock.ExpectQuery(regexp.QuoteMeta(session)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 67108864))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", desktopSaveMockDDL))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`")).RowsWillBeClosed()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_link'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec(regexp.QuoteMeta(nativeLinkModifyChainWriteSQL)).WithArgs(int64(1000), int64(8), "changed title", "changed author", "https://changed.test", "changed body", int64(2), int64(3), "2026-11-13 12:34:00", int64(4), int64(5), int64(0), int64(6), int64(42), int64(8), "/link/book_list.html?siteid=1000&amp;classid=8", "images/original-logo.png", "images/a.png|images/b.png", int64(73)).WillReturnResult(sqlmock.NewResult(0, 1))
}

func (chain *nativeLinkModifyChain) renderForm(t *testing.T, s *auth.WAPLinkModifyState) url.Values {
	t.Helper()
	x := legacy.TextFromString
	unlock := chain.session.LockRequest()
	token, err := nativeWAPLinkModifyToken(chain.session, s.WAPLoadBodyState, s.Book.ID, true)
	unlock()
	if err != nil {
		t.Fatal(err)
	}
	response := &linkAdminList00PasswordResponse{}
	_, err = render.RenderWAPLinkModify(s, render.WAPLinkModifyRenderSteps{
		Latest:   &auth.WAPLinkModifyLatestDisplay{CSRF: x(token), ImageEditorPath: nativeWAPLinkImageEditorPath},
		Top:      func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return &auth.WAPTextBuffer{}, nil },
		Down:     func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return &auth.WAPTextBuffer{}, nil },
		Response: func() (auth.WAPMessageResponse, error) { return response, nil },
		GetLang:  func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, x("0")) },
		Host:     func() (legacy.Text, error) { return x("site.test"), nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(strings.NewReader(response.body))
	if err != nil {
		t.Fatal(err)
	}
	attr := func(n *html.Node, key string) string {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val
			}
		}
		return ""
	}
	form := url.Values{}
	forms := 0
	var walk func(*html.Node, bool)
	walk = func(n *html.Node, inForm bool) {
		if n.Type == html.ElementNode && n.Data == "form" {
			forms++
			if attr(n, "action") != nativeWAPLinkModifyPath || attr(n, "method") != "post" {
				t.Fatal("wrong renderer form target")
			}
			inForm = true
		}
		if inForm && n.Type == html.ElementNode && n.Data == "input" {
			form.Add(attr(n, "name"), attr(n, "value"))
		}
		if inForm && n.Type == html.ElementNode && n.Data == "textarea" {
			var v strings.Builder
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.TextNode {
					v.WriteString(c.Data)
				}
			}
			form.Add(attr(n, "name"), v.String())
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inForm)
		}
	}
	walk(doc, false)
	if forms != 1 || form.Get("csrf") != token || form.Get("book_img") != "images/original-logo.png" || form.Get("book_file") != "images/a.png|images/b.png" || form.Get("toshare123") != "http://site.test/link/gourl.html?id=1000_73" {
		t.Fatal("actual rendered record/form inventory changed")
	}
	return form
}

// This joins real production callbacks and a mocked SQL driver without a TCP
// listener. Mocked readback proves command/mapping wiring, not MySQL durability,
// the inherited lifecycle's authentication, deployed routes, or browser parity.
func TestNativeWAPLinkModifyBoundRenderSQLChain(t *testing.T) {
	chain := newNativeLinkModifyChain(t)
	nativeLinkModifyChainExpectRead(chain.mock, 1000, "old title", "old author", "old pub", "old body", "", 7)
	s, _, err := chain.run(t, http.MethodGet, "siteid=1000&classid=8&id=73&page=2", nil)
	if err != nil || s.Book == nil || s.Book.ID != 73 || s.ID.String() != "73" || s.Page.String() != "2" {
		t.Fatal("bound GET did not read the real SQL model", err)
	}
	form := chain.renderForm(t, s)
	form.Set("book_title", "changed title")
	form.Set("book_author", "changed author")
	form.Set("book_pub", "https://changed.test")
	form.Set("book_content", "changed body")
	form.Set("redirectURL", "/link/book_list.html?siteid=1000&classid=8")
	// These existing hidden controls are deliberately forged. Only the real
	// record's image/file fields may reach the 19-parameter command.
	form.Set("book_img", "forged-logo.png")
	form.Set("book_file", "forged-files.png")
	nativeLinkModifyChainExpectRead(chain.mock, 1000, "old title", "old author", "old pub", "old body", "", 7)
	nativeLinkModifyChainExpectWrite(chain.mock)
	post, _, err := chain.run(t, http.MethodPost, "", form)
	if err != nil || post.INFO.String() != "OK" || post.Book.MakerID != 42 || post.Book.Image.String() != "images/original-logo.png" || post.Book.File.String() != "images/a.png|images/b.png" {
		t.Fatal("bound POST failed or consumed forged image controls", err)
	}
	nativeLinkModifyChainExpectRead(chain.mock, 1000, "changed title", "changed author", "https://changed.test", "changed body", "/link/book_list.html?siteid=1000&amp;classid=8", 42)
	after, _, err := chain.run(t, http.MethodGet, "siteid=1000&classid=8&id=73&page=2", nil)
	if err != nil || after.Book.Title.String() != "changed title" || after.Book.RedirectURL.String() != "/link/book_list.html?siteid=1000&amp;classid=8" || after.Book.Image.String() != "images/original-logo.png" || after.Book.File.String() != "images/a.png|images/b.png" || after.Book.Re != 2 || after.Book.Click != 3 {
		t.Fatal("mocked SQL readback mapping differs", err)
	}
}

func TestNativeWAPLinkModifyBoundChainRejectsTokenAndForeignRecord(t *testing.T) {
	for _, kind := range []string{"wrong-token", "cross-record", "foreign-record"} {
		t.Run(kind, func(t *testing.T) {
			chain := newNativeLinkModifyChain(t)
			nativeLinkModifyChainExpectRead(chain.mock, 1000, "old title", "old author", "old pub", "old body", "", 7)
			s, _, err := chain.run(t, http.MethodGet, "siteid=1000&classid=8&id=73&page=2", nil)
			if err != nil {
				t.Fatal(err)
			}
			form := chain.renderForm(t, s)
			switch kind {
			case "wrong-token":
				issued := form.Get("csrf")
				form.Set("csrf", strings.Repeat("f", 64))
				if form.Get("csrf") == issued {
					t.Fatal("wrong-token fixture unexpectedly retained the issued token")
				}
			case "cross-record":
				form.Set("id", "74")
			case "foreign-record":
				nativeLinkModifyChainExpectRead(chain.mock, 2000, "foreign", "old author", "old pub", "old body", "", 7)
			}
			post, h, err := chain.run(t, http.MethodPost, "", form)
			if err == nil || post.INFO.String() == "OK" {
				t.Fatal("invalid request reached successful write")
			}
			if kind == "foreign-record" && !errors.Is(err, ErrWAPHomepageResponseEnded) {
				t.Fatal("foreign loaded model did not terminate before mutation", err)
			}
			if kind != "foreign-record" && h.ended {
				t.Fatal("bad token unexpectedly produced a completed page")
			}
			// No UPDATE expectations exist. Any storage access beyond the exact
			// foreign-row read is rejected by sqlmock and cannot satisfy this test.
			if err := chain.mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
