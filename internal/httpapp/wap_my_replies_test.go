package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type myRepliesDispatchCandidate20261107 struct {
	PendingLoginFlow
	serve func(*gin.Context) error
}

func (f myRepliesDispatchCandidate20261107) ServeWAPMyReplies(c *gin.Context) error {
	return f.serve(c)
}

// Dispatch fixture tests only transport; it is not the owned HTTP acceptance.
func TestMyRepliesOriginalRouterCandidate20261107(t *testing.T) {
	for _, path := range []string{"/bbs/book_re_my.aspx", "/BBS/BOOK_RE_MY.ASPX"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			called := 0
			flow := myRepliesDispatchCandidate20261107{serve: func(c *gin.Context) error {
				called++
				if c.Request.URL.RawQuery != "touserid=99&classid=0" {
					t.Fatal(c.Request.URL.RawQuery)
				}
				c.String(http.StatusOK, "committed prefix")
				return errors.New("later failure")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?touserid=99&classid=0", nil))
			if called != 1 || w.Code != 200 || w.Body.String() != "committed prefix" {
				t.Fatal(called, w.Code, w.Body.String())
			}
		}
	}
	w := httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_re_my.aspx", nil))
	if w.Code != 503 || !strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Real production binder -> saved BLL -> count/list planners -> dataset mapper.
// The SQL provider is explicitly mocked, not a success callback or live DB.
func TestMyRepliesDefaultSavedBLLBindingCandidate20261107(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`devid` FROM `wap_bbsre` WHERE `userid`=CAST(? AS DECIMAL(38,0))")).WithArgs("17").WillReturnRows(sqlmock.NewRows([]string{"id", "devid"}).AddRow("1", "1000").AddRow("2", "1001").AddRow("3", "1000"))
	columns := []string{"id", "devid", "userid", "nickname", "classid", "bookid", "content", "redate", "myGetMoney", "book_top", "isCheck", "HangBiaoShi", "isdown", "reply"}
	rows := sqlmock.NewRows(columns).
		AddRow("3", "1000", "17", "raw<nick>", "43", "701", "third", "2026-11-07 10:00:00", "0", "1", "1", "0", "1", "0").
		AddRow("2", "1001", "17", "other-site", "43", "701", "control", "2026-11-07 10:00:00", "0", "0", "0", "0", "0", "0").
		AddRow("1", "1000", "17", "member", "42", "702", "first", "2026-11-07 10:00:00", "0", "0", "0", "0", "0", "0")
	mock.ExpectQuery("SELECT .* FROM `wap_bbsre` WHERE `userid`=CAST\\(\\? AS DECIMAL\\(38,0\\)\\) ORDER BY `id` DESC,`HangBiaoShi` ASC").WithArgs("17").WillReturnRows(rows)
	x := legacy.TextFromString
	s := auth.NewWAPMyRepliesState(x("captured"))
	s.SiteID = x("1000")
	s.ClassID = x("0")
	s.UserID = x("17")
	s.ToUserID = x("17")
	s.Ver = x("4")
	s.Lang = x("0")
	resolves := 0
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if instance.String() != "captured" {
			t.Fatal(instance.String())
		}
		return &repository.WAPBLLConnection{Identity: instance, CommandDB: db}, nil
	}}}
	p := f.bindMyRepliesPage(context.Background(), nil, auth.WAPHomepageSteps{}, auth.WAPMyRepliesPageSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { return x(""), nil }, SiteNumber: func(any, string) (int64, error) { return 2, nil }})
	if err := auth.LoadWAPMyRepliesShowClass(s, p); err != nil {
		t.Fatal(err)
	}
	if resolves != 1 || s.Total != 2 || s.List == nil || len(s.List.Rows) != 2 || s.List.Rows[0].ID != 3 || s.List.Rows[1].ID != 1 || s.List.Rows[0].ClassID != 43 || s.List.Rows[0].Content.String() != "third" {
		t.Fatal(resolves, s.Total, s.List)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
