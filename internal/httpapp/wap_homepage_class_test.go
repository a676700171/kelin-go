package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPHomepageClassLookupUsesCurrentNamedOwner(t *testing.T) {
	text := legacy.TextFromString
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	wrong, wrongMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	var instances []string
	cache := &auth.WAPCacheRuntime{
		Config: func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "InstanceName" {
				return text("cache-owner"), nil
			}
			return text("0"), nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { return time.Time{}, nil },
	}
	if err := cache.SetInstanceName(text("first-class-owner")); err != nil {
		t.Fatal(err)
	}
	bll := &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		instances = append(instances, name.String())
		if err := cache.SetInstanceName(text("second-class-owner")); err != nil {
			t.Fatal(err)
		}
		return &repository.WAPBLLConnection{Users: repository.Users{DB: db, Timeout: time.Second}, Identity: name}, nil
	}}
	p := (LegacyFlow{Users: repository.Users{DB: wrong}, WAPCache: cache, WAPBLL: bll}).bindHomepageClass(context.Background(), auth.WAPHomepageSteps{})
	if len(instances) != 0 {
		t.Fatal("class assembly eagerly constructed a DAL")
	}
	columns := make([]string, 29)
	for n := range columns {
		columns[n] = "column" + strconv.Itoa(n)
	}
	mock.ExpectQuery("SELECT ").WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows(columns).AddRow(
		int64(7), int64(0), int64(1000), "observed", nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "kind", "P", int64(0)))
	s := auth.NewWAPHomepageState()
	s.SiteID, s.ClassID, s.SID1, s.SID2 = text("1000"), text("7"), text("token"), text("-suffix")
	if err := auth.LoadWAPClass(s, p.Class); err != nil || s.Class == nil || s.Class.Name.String() != "observed" || s.SID.String() != "token-suffix" {
		t.Fatal("named class lookup lost full model or live assignment", err)
	}
	first := s.Class
	stop := errors.New("missing class tip terminated the request")
	p.Class.Request = func() (*auth.WAPLoadInputRequest, error) {
		return &auth.WAPLoadInputRequest{ServerVariables: func() (*auth.WAPLoadInputVariables, error) {
			return &auth.WAPLoadInputVariables{Get: func(legacy.Text) (legacy.Text, error) { return text("/wapindex.aspx"), nil }}, nil
		}}, nil
	}
	p.Class.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return -1, nil }
	p.Class.ShowTip = func(value, back legacy.Text) error {
		if s.Class != nil || s.ClassID.String() != "7" || len(back) != 0 {
			t.Fatal("missing query substituted root or retained old class")
		}
		return stop
	}
	mock.ExpectQuery("SELECT ").WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows(columns))
	if err := auth.LoadWAPClass(s, p.Class); !errors.Is(err, stop) || first == s.Class ||
		!reflect.DeepEqual(instances, []string{"first-class-owner", "second-class-owner"}) {
		t.Fatal("second request reused an obsolete owner/model or swallowed terminal tip", err, instances)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := wrongMock.ExpectationsWereMet(); err != nil {
		t.Fatal("page/default connection was used for class_DAL", err)
	}
}

func TestWAPHomepageClassLookupConstructorPrecedesParse(t *testing.T) {
	text := legacy.TextFromString
	cache := &auth.WAPCacheRuntime{
		Config:     func(legacy.Text) (legacy.Text, error) { return text("owner"), nil },
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { return time.Time{}, nil },
	}
	stop := errors.New("named class constructor failed")
	calls := 0
	bll := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { calls++; return nil, stop }}
	p := (LegacyFlow{WAPCache: cache, WAPBLL: bll}).bindHomepageClass(context.Background(), auth.WAPHomepageSteps{})
	if _, err := p.Class.Lookup(nil, text("bad")); !errors.Is(err, stop) || calls != 1 {
		t.Fatal("malformed IDs masked earlier constructor failure", err, calls)
	}
	root := auth.NewWAPHomepageState()
	root.ClassID, root.Site = text("0"), auth.NewWAPUserModel()
	p.Class.Site = auth.WAPUserModelAccessors()
	if err := auth.LoadWAPClass(root, p.Class); err != nil || calls != 1 || root.Class.ClassID != 0 {
		t.Fatal("root constructed an unreachable class_DAL", err, calls)
	}
}

func TestWAPHomepageClassCountBindingIsLiveAndDoesNotInventWrites(t *testing.T) {
	s := auth.NewWAPHomepageState()
	p := (LegacyFlow{}).bindHomepageClassCount(context.Background(), auth.WAPHomepageSteps{}, s)
	if err := p.Completion.Tail.ClassCount(); err != nil {
		t.Fatal("root required unreachable Request/culture/SQL", err)
	}
	s.Class = &auth.WAPClassModel{ClassID: 7}
	if err := p.Completion.Tail.ClassCount(); !errors.Is(err, auth.ErrWAPLoadTailPending) {
		t.Fatal("late non-root class was ignored", err)
	}
	s.Class = nil
	if err := p.Completion.Tail.ClassCount(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null class became root", err)
	}
	stop := errors.New("explicit ClassCount observer")
	p.Completion.Tail.ClassCount = func() error { return stop }
	p = (LegacyFlow{}).bindHomepageClassCount(context.Background(), p, s)
	if err := p.Completion.Tail.ClassCount(); !errors.Is(err, stop) {
		t.Fatal("assembly replaced an explicit count observer", err)
	}
}

func TestWAPHomepageClassCountUsesHTTPPath(t *testing.T) {
	f := runtimeWAPRender(t)
	for _, path := range []string{"/wapindex.aspx", "/WapIndex.aspx", "/other.aspx"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "http://site.test"+path, nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		s := auth.NewWAPHomepageState()
		s.SiteID, s.Class = legacy.TextFromString("1000"), &auth.WAPClassModel{ClassID: 7}
		s.BLL = new(int)
		p := f.bindHomepageClassCount(c.Request.Context(), h.Bind(auth.WAPHomepageSteps{}, s), s)
		err := p.Completion.Tail.ClassCount()
		if path == "/wapindex.aspx" {
			if !errors.Is(err, auth.ErrWAPBootstrapPending) {
				t.Fatal("wrong saved BLL receiver became a successful write", err)
			}
		} else if err != nil {
			t.Fatal("case-sensitive original ClassCount reached an update", path, err)
		}
	}
}

func TestWAPHomepageClassCountHTTPUsesSavedPageBLL(t *testing.T) {
	f := runtimeWAPRender(t)
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	wrong, wrongMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	owner := repository.Users{DB: db, Timeout: time.Second}
	bll := &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		return &repository.WAPBLLConnection{Users: owner, Identity: name}, nil
	}}
	saved, err := bll.NewUserBLL(legacy.TextFromString("page-owner"))
	if err != nil {
		t.Fatal(err)
	}
	owner = repository.Users{DB: wrong, Timeout: time.Second}
	if _, err := bll.NewUserBLL(legacy.TextFromString("later-owner")); err != nil {
		t.Fatal(err)
	}
	f.Users, f.WAPBLL = owner, bll
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "http://site.test/wapindex.aspx?siteid=1000", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPHomepageState()
	s.SiteID, s.Class, s.BLL = legacy.TextFromString("1000"), &auth.WAPClassModel{ClassID: 7}, saved
	p := f.bindHomepageRequest(auth.WAPHomepageSteps{}, s, h, nil)
	mock.ExpectExec("UPDATE `class` SET `hits`=`hits`+1 WHERE `userid`=? AND `classid`=?").WithArgs(int64(1000), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := p.Completion.Tail.ClassCount(); err != nil {
		t.Fatal("HTTP count did not use saved page DAL", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := wrongMock.ExpectationsWereMet(); err != nil {
		t.Fatal("HTTP count used flow/later DAL", err)
	}
}
