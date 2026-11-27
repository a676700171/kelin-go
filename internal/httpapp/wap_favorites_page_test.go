package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func favoritesBindingHTTP(query, body string) *WAPHomepageHTTP {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/bbs/myFav.aspx?"+query, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
		// Transport fixture only; the full filter/lifecycle is not bypassed in production.
		v := values.Query.Get(name.String())
		if len(v) == 0 {
			v = values.Form.Get(name.String())
		}
		if v == nil {
			return legacy.Text{}, nil
		}
		return v, nil
	}})
}

func TestWAPFavoritesBindingRawCollectionsAndDecode(t *testing.T) {
	for _, queryBack := range []bool{true, false} {
		query := "action=godel&raw=query%2Bvalue"
		body := "action=other&raw=form%2Bvalue&backurl=form.aspx%253fx%253d1%2526y%253d2"
		want := "form.aspx?x=1&amp;y=2"
		if queryBack {
			query += "&backurl=query.aspx%253fx%253d1%2526y%253d2"
			want = "query.aspx?x=1&amp;y=2"
		}
		h := favoritesBindingHTTP(query, body)
		s := auth.NewWAPMyFavoritesState(legacy.TextFromString("saved"))
		logins := 0
		p := (LegacyFlow{}).bindMyFavoritesPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPMyFavoritesPageSteps{
			IsLogin: func(user, back legacy.Text) error {
				logins++
				if back.String() != want {
					t.Fatal(back.String(), want)
				}
				return nil
			},
		})
		q, e1 := p.QueryValue(legacy.TextFromString("raw"))
		f, e2 := p.FormValue(legacy.TextFromString("raw"))
		missing, e3 := p.QueryValue(legacy.TextFromString("absent"))
		if e1 != nil || e2 != nil || e3 != nil || q.String() != "query+value" || f.String() != "form+value" || missing != nil {
			t.Fatal(q, f, missing, e1, e2, e3)
		}
		if err := auth.LoadWAPMyFavoritesPage(s, p); err != nil || logins != 1 || s.Action.String() != "godel" || s.BackURL.String() != want {
			t.Fatal(err, logins, s.Action, s.BackURL)
		}
		if got, err := p.URLDecode(nil); err != nil || got != nil {
			t.Fatal(got, err)
		}
		if _, err := p.URLDecode(legacy.Text{0xd800}); !errors.Is(err, auth.ErrWAPLoginWapPending) || !p.IsPending(err) {
			t.Fatal("decoder pending hidden", err)
		}
	}
}

func TestWAPFavoritesBindingDeleteUsesLiveMainAndRawQuery(t *testing.T) {
	for _, subject := range []bool{false, true} {
		h := favoritesBindingHTTP("id=7&page=2&favtypeid=9", "action=godel&id=8&page=3&favtypeid=10")
		s := auth.NewWAPFavoritesDeleteState(legacy.Text{})
		s.SiteID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("42")
		s.BLL = "early-main"
		p := (LegacyFlow{}).bindFavoritesDeletePage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPFavoritesDeletePageSteps{WAPMyFavoritesPageSteps: auth.WAPMyFavoritesPageSteps{IsLogin: func(legacy.Text, legacy.Text) error { return nil }}})
		s.BLL = "live-main"
		writes := 0
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			writes++
			table := "favdetail"
			if subject {
				table = "favsubject"
			}
			if owner != "live-main" || source.String() != "delete  from "+table+" where siteid=1000 and userid=42 and id=7" {
				t.Fatal(owner, source)
			}
			return nil
		}
		load := auth.LoadWAPFavoritesDeletePage
		if subject {
			load = auth.LoadWAPFavoritesSubjectDeletePage
		}
		if err := load(s, p); err != nil || writes != 1 || s.Page.String() != "2" || s.FavoriteTypeID.String() != "9" || s.INFO.String() != "OK" {
			t.Fatal(err, writes, s.Page, s.FavoriteTypeID, s.INFO)
		}
	}
}

func TestWAPFavoritesBindingClockLazyShanghaiAndFailure(t *testing.T) {
	s := auth.NewWAPFavoritesAddState(legacy.Text{})
	h, _ := bookAdminTransportHTTP()
	base := auth.WAPHomepageSteps{}
	now := time.Date(2026, 11, 9, 4, 34, 56, 0, time.UTC)
	calls := 0
	base.Body.Clock = func() (time.Time, error) { calls++; return now, nil }
	p := (LegacyFlow{}).bindFavoritesAddPage(context.Background(), s, h, base, auth.WAPFavoritesAddPageSteps{})
	if calls != 0 {
		t.Fatal("eager clock")
	}
	value, err := p.Now()
	text, formatErr := legacy.FormatCLRVisitGeneralDateZhCN(value)
	if err != nil || formatErr != nil || calls != 1 || text.String() != "2026/11/9 12:34:56" {
		t.Fatal(value, text, err, formatErr, calls)
	}
	missing := (LegacyFlow{}).bindFavoritesAddPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPFavoritesAddPageSteps{})
	if _, err := missing.Now(); !errors.Is(err, auth.ErrWAPFavoritesPending) {
		t.Fatal(err)
	}
	failure := errors.New("clock unavailable")
	base.Body.Clock = func() (time.Time, error) { return time.Time{}, failure }
	p = (LegacyFlow{}).bindFavoritesAddPage(context.Background(), s, h, base, auth.WAPFavoritesAddPageSteps{})
	if _, err := p.Now(); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}

func TestWAPFavoritesBindingErrorFormattingAndPending(t *testing.T) {
	s := auth.NewWAPMyFavoritesState(legacy.Text{})
	h, _ := bookAdminTransportHTTP()
	for _, setting := range []string{"0", "1"} {
		settings, err := legacy.NewAppSettings(map[string]*string{"KL_ShowAllError": &setting})
		if err != nil {
			t.Fatal(err)
		}
		prior := errors.New("prior pending")
		p := (LegacyFlow{WAPSettings: settings}).bindMyFavoritesPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPMyFavoritesPageSteps{IsPending: func(err error) bool { return errors.Is(err, prior) }})
		got, err := p.ErrorToString(legacy.TextFromString("first&\r\nsecond"))
		want := "first&amp;\r<br/>"
		if setting == "1" {
			want = "first&amp;<br/>second"
		}
		if err != nil || got.String() != want {
			t.Fatal(got, err)
		}
		failure := errors.New("unrecorded CLR exception")
		if _, err := p.ExceptionText(failure); !errors.Is(err, auth.ErrWAPFavoritesPending) || !errors.Is(err, failure) {
			t.Fatal(err)
		}
		for _, pending := range []error{auth.ErrWAPFavoritesPending, repository.ErrWAPFavoritesStoragePending, auth.ErrWAPLoginWapPending, auth.ErrWAPRequestValuePending, repository.ErrWAPUserPersonalWritePending, ErrWAPHomepageResponseEnded, prior} {
			if !p.IsPending(pending) {
				t.Fatal("pending lost", pending)
			}
		}
		if p.IsPending(failure) {
			t.Fatal("ordinary error wrongly promoted")
		}
	}
}

func TestWAPFavoritesBindingSavedBLLAdapters(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{}}
	resolves := 0
	f.WAPBLL.Resolve = func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if instance.String() != "saved" {
			t.Fatal(instance)
		}
		return &repository.WAPBLLConnection{CommandDB: db}, nil
	}
	h, _ := bookAdminTransportHTTP()
	s := auth.NewWAPFavoritesListState(legacy.TextFromString("saved"))
	p := f.bindFavoritesListPage(ctx, s, h, auth.WAPHomepageSteps{}, auth.WAPFavoritesListPageSteps{})
	if resolves != 0 {
		t.Fatal("binding constructed BLL")
	}
	detail, err := p.NewDetails(s.InstanceName)
	if err != nil {
		t.Fatal(err)
	}
	subject, err := p.NewSubjects(s.InstanceName)
	if err != nil {
		t.Fatal(err)
	}
	f.WAPBLL.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("saved owner resolved again")
		return nil, nil
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000", "42").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4)).RowsWillBeClosed()
	count, err := p.Count(detail, legacy.TextFromString(" siteid = 1000 and userid=42"))
	if err != nil || count != 4 {
		t.Fatal(count, err)
	}
	mock.ExpectQuery("SELECT `id`,`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi` FROM `favsubject` WHERE `id`=? LIMIT 1").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "userid", "subjectname", "subjectlognum", "ordernum", "HangBiaoShi"}).AddRow(7, 1000, 42, "raw", 5, 6, 99)).RowsWillBeClosed()
	model, err := p.Subject(subject, 7)
	if err != nil || model == nil || model.ID != 7 || model.SubjectName.String() != "raw" || model.HangBiaoShi != 99 || resolves != 2 {
		t.Fatal(model, err, resolves)
	}
	change := f.bindFavoritesChangePage(ctx, auth.NewWAPFavoritesChangeState(legacy.Text{}), h, auth.WAPHomepageSteps{}, auth.WAPFavoritesChangePageSteps{})
	mock.ExpectQuery("SELECT `id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi` FROM `favdetail` WHERE `id`=? LIMIT 1").WithArgs(int64(8)).WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "userid", "favtypeid", "title", "url", "adddate", "HangBiaoShi"}).AddRow(8, 1000, 42, 7, "raw-title", "url", sql.NullString{}, 88)).RowsWillBeClosed()
	row, err := change.Detail(detail, 8)
	if err != nil || row == nil || row.ID != 8 || row.FavoriteTypeID != 7 || row.Title.String() != "raw-title" || row.HangBiaoShi != 88 {
		t.Fatal(row, err)
	}
	for _, call := range []func() error{
		func() error { _, e := p.Count(subject, legacy.Text{}); return e },
		func() error { _, e := p.Subject(detail, 7); return e },
		func() error { _, e := p.DetailList(subject, auth.WAPFavoritesListQuery{}); return e },
		func() error { _, e := p.SubjectList(detail, auth.WAPFavoritesListQuery{}); return e },
		func() error { _, e := change.Detail(subject, 8); return e },
		func() error { return change.Update(subject, row) },
	} {
		if err := call(); !errors.Is(err, repository.ErrWAPFavoritesStoragePending) {
			t.Fatal("wrong BLL type accepted", err)
		}
	}
}

func favoritesPreservedCallbacks[P any](t *testing.T, bind func(P) P) {
	t.Helper()
	var p P
	v := reflect.ValueOf(&p).Elem()
	var fill func(reflect.Value)
	fill = func(v reflect.Value) {
		for i := 0; i < v.NumField(); i++ {
			field := v.Field(i)
			if field.Kind() == reflect.Struct {
				fill(field)
			} else if field.Kind() == reflect.Func {
				field.Set(reflect.MakeFunc(field.Type(), func([]reflect.Value) []reflect.Value { t.Fatal("eager supplied callback"); return nil }))
			}
		}
	}
	fill(v)
	got := reflect.ValueOf(bind(p))
	var check func(reflect.Value, reflect.Value)
	check = func(want, got reflect.Value) {
		for i := 0; i < want.NumField(); i++ {
			if want.Field(i).Kind() == reflect.Struct {
				check(want.Field(i), got.Field(i))
			} else if want.Field(i).Kind() == reflect.Func && want.Type().Field(i).Name != "IsPending" && want.Field(i).Pointer() != got.Field(i).Pointer() {
				t.Fatal("supplied callback replaced", want.Type(), want.Type().Field(i).Name)
			}
		}
	}
	check(v, got)
}

func TestWAPFavoritesBindingPreservesSuppliedCallbacks(t *testing.T) {
	f, ctx, base := LegacyFlow{}, context.Background(), auth.WAPHomepageSteps{}
	h, _ := bookAdminTransportHTTP()
	i := legacy.Text{}
	favoritesPreservedCallbacks(t, func(p auth.WAPMyFavoritesPageSteps) auth.WAPMyFavoritesPageSteps {
		return f.bindMyFavoritesPage(ctx, auth.NewWAPMyFavoritesState(i), h, base, p)
	})
	favoritesPreservedCallbacks(t, func(p auth.WAPFavoritesListPageSteps) auth.WAPFavoritesListPageSteps {
		return f.bindFavoritesListPage(ctx, auth.NewWAPFavoritesListState(i), h, base, p)
	})
	favoritesPreservedCallbacks(t, func(p auth.WAPFavoritesAddPageSteps) auth.WAPFavoritesAddPageSteps {
		return f.bindFavoritesAddPage(ctx, auth.NewWAPFavoritesAddState(i), h, base, p)
	})
	favoritesPreservedCallbacks(t, func(p auth.WAPFavoritesChangePageSteps) auth.WAPFavoritesChangePageSteps {
		return f.bindFavoritesChangePage(ctx, auth.NewWAPFavoritesChangeState(i), h, base, p)
	})
	favoritesPreservedCallbacks(t, func(p auth.WAPFavoritesDeletePageSteps) auth.WAPFavoritesDeletePageSteps {
		return f.bindFavoritesDeletePage(ctx, auth.NewWAPFavoritesDeleteState(i), h, base, p)
	})
	favoritesPreservedCallbacks(t, func(p auth.WAPFavoritesAdminPageSteps) auth.WAPFavoritesAdminPageSteps {
		return f.bindFavoritesAdminPage(ctx, auth.NewWAPFavoritesAdminState(i), h, base, p)
	})
	favoritesPreservedCallbacks(t, func(p auth.WAPFavoritesAdminModPageSteps) auth.WAPFavoritesAdminModPageSteps {
		return f.bindFavoritesAdminModPage(ctx, auth.NewWAPFavoritesAdminModState(i), h, base, p)
	})
}
