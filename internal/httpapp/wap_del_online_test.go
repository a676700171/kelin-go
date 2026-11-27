package httpapp

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPHomepageDelOnlineUsesSavedCommandOwner(t *testing.T) {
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
	owner := &repository.WAPBLLConnection{Users: repository.Users{DB: wrong, Timeout: time.Nanosecond}, CommandDB: db}
	runtime := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { return owner, nil }}
	saved, err := runtime.NewUserBLL(legacy.TextFromString("page-owner"))
	if err != nil {
		t.Fatal(err)
	}
	owner = &repository.WAPBLLConnection{Users: repository.Users{DB: wrong, Timeout: time.Nanosecond}, CommandDB: wrong}
	if _, err := runtime.NewUserBLL(legacy.TextFromString("later-owner")); err != nil {
		t.Fatal(err)
	}
	p := (LegacyFlow{Users: owner.Users, WAPBLL: runtime}).bindHomepageClassCount(context.Background(), auth.WAPHomepageSteps{}, nil)
	// A typed-nil BLL fails before the exact-zero DAL shortcut; a valid saved
	// DAL with exact zero must not open either owner's pool.
	if err := p.Completion.Tail.DelOnline((*repository.WAPUserBLL)(nil), nil, legacy.TextFromString("0")); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("HTTP binding skipped original saved-DAL dereference", err)
	}
	if err := p.Completion.Tail.DelOnline(saved, nil, legacy.TextFromString("0")); err != nil {
		t.Fatal(err)
	}
	query := "DELETE FROM `fcount` WHERE TIMESTAMPDIFF(MINUTE,DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:00')," +
		"TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=59999)," +
		"DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00')))>? AND `fuserid`=?"
	mock.ExpectExec(query).WithArgs(int64(245), int64(1000)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := p.Completion.Tail.DelOnline(saved, legacy.TextFromString("1000"), legacy.TextFromString("245")); err != nil {
		t.Fatal("HTTP DelOnline used flow/later/query owner", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := wrongMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("existing DelOnline observer")
	p.Completion.Tail.DelOnline = func(any, legacy.Text, legacy.Text) error { return stop }
	p = (LegacyFlow{}).bindHomepageClassCount(context.Background(), p, nil)
	if err := p.Completion.Tail.DelOnline(saved, nil, nil); !errors.Is(err, stop) {
		t.Fatal("existing explicit DelOnline step was overwritten", err)
	}
}

func TestWAPHomepageDelOnlineRetainsLiveTailMinuteGate(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		column string
		minute int
		delete bool
	}{
		{"0", 0, true}, {"0", 14, false}, {"0", 15, true},
		{"0", 30, true}, {"0", 45, true}, {"0", 59, false},
		{"00", 15, false}, {"1", 15, false},
	} {
		t.Run(c.column+"/"+strconv.Itoa(c.minute), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			runtime := repository.NewWAPBLLRuntimeWithCommands(repository.Users{}, db, nil)
			bll, err := runtime.NewUserBLL(text("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			s := auth.NewWAPHomepageState()
			s.Site, s.BLL = &auth.WAPUserModel{SiteVIP: text("1")}, bll
			s.SiteID, s.ClassID, s.DeleteOnlineInterval = text("1000"), text(c.column), text("245")
			s.GlobalTop, s.GlobalDown, s.InOpen = text(""), text(""), text("1")
			s.VersionValues = make([]legacy.Text, 12)
			for i := range s.VersionValues {
				s.VersionValues[i] = text("")
			}
			u := auth.WAPUserModelAccessors()
			count, clocks := 0, 0
			view := errors.New("reached the real tail CheckView boundary")
			p := auth.WAPHomepageSteps{}
			p.Completion.Tail = auth.WAPLoadTailSteps{
				UserText: u.UserText, UserNumber: u.UserNumber,
				ClassParent: func(model any) (int64, error) { return model.(*auth.WAPClassModel).ParentID, nil },
				URL:         func() (legacy.Text, error) { return text(""), nil },
				Request: func() (*auth.WAPLoadTailRequest, error) {
					return &auth.WAPLoadTailRequest{Cookies: func() (*auth.WAPLoadTailCookies, error) {
						return &auth.WAPLoadTailCookies{Get: func(legacy.Text) (*auth.WAPLoadTailCookie, error) { return nil, nil }}, nil
					}}, nil
				},
				KillNone:   func() (legacy.Text, error) { return text("0"), nil },
				ClassCount: func() error { count++; return nil },
				Now: func() (time.Time, error) {
					clocks++
					if count != 1 {
						t.Fatal("DelOnline minute gate ran before ClassCount")
					}
					return time.Date(2026, 10, 31, 6, c.minute, 0, 0, time.UTC), nil
				},
				CheckView: func() error { return view },
			}
			p = (LegacyFlow{}).bindHomepageClassCount(context.Background(), p, s)
			if c.delete {
				mock.ExpectExec("DELETE FROM `fcount`").WithArgs(int64(245), int64(1000)).WillReturnResult(sqlmock.NewResult(0, 0))
			}
			if err := auth.LoadWAPLiveTail(s, p.Completion.Tail); !errors.Is(err, view) {
				t.Fatal("live tail did not retain its count/delete/view order", err)
			}
			wantClocks := 0
			if c.column == "0" {
				wantClocks = 1
			}
			if count != 1 || clocks != wantClocks {
				t.Fatal("nonroot/minute gate evaluated unreachable work", count, clocks)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
