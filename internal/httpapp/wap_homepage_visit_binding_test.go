package httpapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type wapHomepageVisitBindingBody struct {
	io.Reader
	reads      int
	beforeRead func()
}

func (b *wapHomepageVisitBindingBody) Read(value []byte) (int, error) {
	b.reads++
	if b.beforeRead != nil {
		b.beforeRead()
	}
	return b.Reader.Read(value)
}

func (*wapHomepageVisitBindingBody) Close() error { return nil }

func homepageVisitBindingSavedUser(t *testing.T) (*repository.WAPBLLRuntime, *repository.WAPUserBLL, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	runtime := repository.NewWAPBLLRuntimeWithCommands(repository.Users{}, db, nil)
	user, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("bound Visit refreshed the saved MainBll provider")
		return nil, auth.ErrWAPBootstrapPending
	}
	return runtime, user, mock
}

func TestWAPHomepageVisitBindingIsLazyAndUsesCurrentPageReferences(t *testing.T) {
	text := legacy.TextFromString
	r := httptest.NewRequest(http.MethodPost, "http://localhost/WapIndex.aspx?siteid=1000", nil)
	body := &wapVisitUnreadBody{}
	r.Body = body
	r.Header.Set("Referer", "http://localhost/before")
	h, output := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
	s := auth.NewWAPHomepageState()
	s.BLL, s.Site, s.UA, s.IP = &struct{}{}, &struct{}{}, text("xNT"), text("\u4e2d")
	s.SiteID, s.UserID = text("1000"), text("7")
	reads, clocks := 0, 0
	gap := fmt.Errorf("%w: controlled current site getter", auth.ErrWAPLiveVisitPending)
	currentSite := auth.NewWAPUserModel()
	currentSite.Username = legacy.Text{0xd800, 'w'}
	p := auth.WAPHomepageSteps{}
	p.Body.Clock = func() (time.Time, error) {
		clocks++
		return time.Date(2026, 10, 31, 12, clocks, 0, 0, legacy.Shanghai()), nil
	}
	p.Body.User.UserText = func(model any, name string) (legacy.Text, error) {
		reads++
		if model != currentSite || name != "username" {
			t.Fatal("Visit copied the pre-binding site reference", model, name)
		}
		return nil, gap
	}
	f := LegacyFlow{Now: func() time.Time { t.Fatal("Visit replaced the caller clock"); return time.Time{} }}
	p = f.bindHomepageVisit(r.Context(), p, s, h)
	if p.Page.Visit == nil || reads != 0 || clocks != 0 || body.reads != 0 || h.committed || h.encoding != "" || output.Body.String() != "" {
		t.Fatal("binding eagerly read a model/request/clock or wrote output")
	}
	_, currentBLL, mock := homepageVisitBindingSavedUser(t)
	s.BLL, s.Site, s.UA, s.IP = currentBLL, currentSite, nil, text("127.0.0.1")
	s.SiteID, s.UserID = text("2000"), text("8")
	r.Header.Set("Referer", "http://localhost/after")
	getter := h.vars.Get
	transportReads := 0
	h.vars.Get = func(name legacy.Text) (legacy.Text, error) {
		transportReads++
		value, err := getter(name)
		if name.String() != "HTTP_REFERER" || value.String() != "http://localhost/after" {
			t.Fatal("Visit copied stale transport", name, value, err)
		}
		return value, err
	}
	// Controlled SELECT rows only isolate composition. No native writes or
	// replacement business outcomes are claimed by this HTTP binding test.
	for i := 0; i < 2; i++ {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT `fip`,`fid` FROM `fcount` WHERE `fuserid`=? AND `userid`=?")).
			WithArgs(int64(2000), int64(8)).WillReturnRows(sqlmock.NewRowsWithColumnDefinition(
			sqlmock.NewColumn("fip").OfType("VARCHAR", "").Nullable(true),
			sqlmock.NewColumn("fid").OfType("BIGINT", int64(0)).Nullable(false)))
		if err := p.Page.Visit(text("\u6d4f\u89c8'")); err != gap {
			t.Fatal("Visit missed current BLL/UA/site or swallowed adapter pending", err)
		}
	}
	if clocks != 2 || transportReads != 2 || reads != 2 || body.reads != 0 || h.committed || h.ended || output.Body.String() != "" {
		t.Fatal("bound calls reused evaluated values or crossed an unreached form/output boundary", clocks, transportReads, reads)
	}
}

func TestWAPHomepageVisitBindingPreservesCallerOwnership(t *testing.T) {
	stop := errors.New("caller-owned Visit error")
	calls := 0
	action := legacy.Text{0xd800, '\''}
	p := auth.WAPHomepageSteps{}
	p.Page.Visit = func(got legacy.Text) error {
		calls++
		if !slices.Equal(got, action) {
			t.Fatal("binding normalized caller-owned raw action", got)
		}
		return stop
	}
	f := LegacyFlow{Now: func() time.Time { t.Fatal("caller Visit entered composed clock"); return time.Time{} }}
	p = f.bindHomepageVisit(context.Background(), p, nil, nil)
	p = f.bindHomepageVisit(context.Background(), p, auth.NewWAPHomepageState(), nil)
	if calls != 0 {
		t.Fatal("binding ran caller Visit")
	}
	if err := p.Page.Visit(action); err != stop || calls != 1 {
		t.Fatal("binding replaced or wrapped caller-owned Visit", err, calls)
	}
}

func TestWAPHomepageVisitBindingUsesOriginalCatchAndPendingClassifier(t *testing.T) {
	for _, c := range []struct {
		name    string
		fault   error
		pending bool
	}{
		{"CLR-format-caught", legacy.ErrCLRFormat, false},
		{"CLR-null-caught", legacy.ErrCLRNullString, false},
		{"live-adapter-pending", auth.ErrWAPLiveVisitPending, true},
		{"saved-user-bll-pending", auth.ErrWAPUserVisitBLLPending, true},
		{"saved-user-adapter-pending", auth.ErrWAPUserVisitDALPending, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			clocks := 0
			p := auth.WAPHomepageSteps{}
			p.Body.Clock = func() (time.Time, error) { clocks++; return time.Time{}, c.fault }
			p = (LegacyFlow{}).bindHomepageVisit(context.Background(), p, nil, nil)
			if clocks != 0 {
				t.Fatal("binding entered the original method")
			}
			err := p.Page.Visit(legacy.TextFromString("action"))
			if clocks != 1 || c.pending && err != c.fault || !c.pending && err != nil {
				t.Fatal("Page.Visit bypassed original catch/pending identity", clocks, err)
			}
			if err := p.Page.Visit(nil); err != nil || clocks != 1 {
				t.Fatal("original null action was not caught before DateTime.Now", err, clocks)
			}
		})
	}
}

func TestWAPHomepageVisitRequestCheckViewReachesSavedDependencies(t *testing.T) {
	for _, pending := range []bool{false, true} {
		t.Run(fmt.Sprintf("SELECT-pending-%t", pending), func(t *testing.T) {
			f, p, s, h, output := homepageNeedPasswordTestFrame(t, "2")
			text := legacy.TextFromString
			r := httptest.NewRequest(http.MethodPost, "http://site.test/WapIndex.aspx?siteid=1000&classid=12", nil)
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			body := &wapHomepageVisitBindingBody{Reader: strings.NewReader("needpassword=wrong")}
			r.Body = body
			h.context.Request = r
			s.User, s.UserID, s.ClassID, s.IP, s.UA = auth.NewWAPUserModel(), text("7"), text("12"), text("127.0.0.1"), nil
			s.User.(*auth.WAPUserModel).ManagerLevel = text("02")
			s.Class.AllowUser, s.Class.NeedMoney, s.Class.Password, s.Class.Admin = text(""), text(""), text("correct"), text("")
			runtime, user, mock := homepageVisitBindingSavedUser(t)
			f.WAPBLL, s.BLL = runtime, user
			clocks, flags := 0, 0
			p.Body.Clock = func() (time.Time, error) {
				clocks++
				return time.Date(2026, 10, 31, 12, 0, 0, 0, legacy.Shanghai()), nil
			}
			fault := error(legacy.ErrCLRFormat)
			if pending {
				fault = auth.ErrWAPUserVisitDALPending
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT `fip`,`fid` FROM `fcount` WHERE `fuserid`=? AND `userid`=?")).
				WithArgs(int64(1000), int64(7)).WillReturnError(fault)
			body.beforeRead = func() {
				if clocks != 1 || pending {
					t.Fatal("password form preceded Visit or bypassed a reached adapter gap")
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal("password form preceded the saved MainBll SELECT", err)
				}
			}
			owner := &homepageFcountFlagOwner{query: func(ctx context.Context, command int32, source legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error) {
				flags++
				if ctx != r.Context() || command != 1 || source.String() != "select SubMoneyFlag from fcount where fip='127.0.0.1' and fuserid=1000 and userid=7" || clocks != 1 || body.reads == 0 {
					t.Fatal("saved flag boundary lost original Visit/form/flag order", source, clocks, body.reads)
				}
				return nil, auth.ErrWAPFcountSubMoneyFlagPending
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			p = f.bindHomepageRequest(p, s, h, nil)
			if p.Page.Visit == nil || p.Completion.Tail.CheckView == nil || clocks != 0 || flags != 0 || body.reads != 0 || h.encoding != "" || h.committed || output() != "" {
				t.Fatal("request binding executed a lazy Visit/form/flag/output boundary")
			}
			err := p.Completion.Tail.CheckView()
			want := auth.ErrWAPFcountSubMoneyFlagPending
			if pending {
				want = auth.ErrWAPUserVisitDALPending
			}
			if !errors.Is(err, want) || errors.Is(err, auth.ErrWAPCheckUserViewPending) || clocks != 1 || h.committed || h.ended || output() != "" {
				t.Fatal("CheckView still lacks VisiteCount or bypassed the reached saved boundary", err, clocks)
			}
			if pending && (body.reads != 0 || flags != 0) || !pending && (body.reads == 0 || flags != 1) {
				t.Fatal("original caught exception and migration pending follow the same continuation", body.reads, flags)
			}
		})
	}
}
