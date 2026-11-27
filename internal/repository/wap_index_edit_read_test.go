package repository

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWapIndexEditReadIndependentConstructorsAndSavedPools(t *testing.T) {
	first, mock := testRepo(t)
	second, _ := testRepo(t)
	owner := &WAPBLLConnection{Users: first, Identity: legacy.TextFromString("first")}
	resolveCount, clocks := 0, 0
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) { resolveCount++; return owner, nil }, Now: func() time.Time { clocks++; return time.Date(2024, 2, 29, 12, 0, 0, 0, legacy.Shanghai()) }}
	old := legacy.TextFromString("unchanged-user-bll-static")
	runtime.last.Store(&old)
	instance := legacy.TextFromString("named-waptool")
	user, err := runtime.NewWapIndexEditUserDAL(instance)
	if err != nil {
		t.Fatal(err)
	}
	class, err := runtime.NewNavigationDAL(instance)
	if err != nil {
		t.Fatal(err)
	}
	if clocks != 0 || resolveCount != 2 || !reflect.DeepEqual(runtime.LastInstance(), old) {
		t.Fatal("direct DAL constructors acquired GETDATE or changed user_BLL static")
	}
	instance[0] = 'X'
	owner.Identity[0] = 'X'
	owner.Users = second
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved DAL refreshed provider"); return nil, nil }
	mock.ExpectQuery(siteInfoByID).WithArgs("2024-02-29", int64(1000)).WillReturnRows(adminRows(t, siteFixtures(t).Cases[0].adminFixture))
	site, err := user.GetSiteInfo(context.Background(), legacy.TextFromString("1000"))
	if err != nil || site == nil || clocks != 1 || user.instance.String() != "named-waptool" || user.connection.Identity.String() != "first" {
		t.Fatal("direct user_DAL changed saved owner", err)
	}
	columns := []string{"classid", "classname", "typeid", "siterowremark", "ishidden", "smallimg", "rank", "typename", "typepath"}
	mock.ExpectQuery(wapChildListQuery).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows(columns).AddRow(int64(51), "child", int64(4), nil, nil, nil, int64(1), "forum", "bbs/index.aspx"))
	list, err := class.GetWapIndexEditChildList(context.Background(), 1000, 7)
	if err != nil || list == nil || len(list.Rows) != 1 || list.Rows[0].Name.String() != "child" || list.Rows[0].Position != nil || list.Rows[0].SiteImg != nil || list.Rows[0].Password != nil || resolveCount != 2 || clocks != 1 {
		t.Fatal("child helper used GetModel/defaults/refreshed owner", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWapIndexEditReadCtorOpenCoerceClockErrorOrder(t *testing.T) {
	stopped := errors.New("resolver stopped")
	events := []string{}
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { events = append(events, "resolve"); return nil, stopped }, Now: func() time.Time { t.Fatal("constructor error evaluated clock"); return time.Time{} }}
	_, err := runtime.WapIndexEditSiteInfo(context.Background(), func() (legacy.Text, error) {
		events = append(events, "instance")
		return legacy.TextFromString("owner"), nil
	}, legacy.TextFromString("bad"))
	if !errors.Is(err, stopped) || !reflect.DeepEqual(events, []string{"instance", "resolve"}) {
		t.Fatal("constructor did not precede malformed parameter", err, events)
	}
	repo, mock := testRepo(t)
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{Users: repo}, nil }
	for _, site := range []legacy.Text{legacy.TextFromString("bad"), legacy.TextFromString("9223372036854775808")} {
		_, err := runtime.WapIndexEditSiteInfo(context.Background(), func() (legacy.Text, error) { return legacy.TextFromString("owner"), nil }, site)
		var parameter *WAPBLLParameterError
		if !errors.As(err, &parameter) || parameter.Parameter != "@siteid" {
			t.Fatal("site helper replaced BigInt SQL parameter with CLR parse", err)
		}
	}
	conn, err := repo.DB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	repo.DB.SetMaxOpenConns(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = runtime.WapIndexEditSiteInfo(ctx, func() (legacy.Text, error) { return legacy.TextFromString("owner"), nil }, legacy.TextFromString("bad"))
	if !errors.Is(err, context.Canceled) {
		t.Fatal("coercion masked saved pool open error", err)
	}
	_ = conn.Close()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWapIndexEditReadFreshDALAndNullSQLSiteParameter(t *testing.T) {
	repo, mock := testRepo(t)
	events := []string{}
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		events = append(events, "resolve:"+name.String())
		return &WAPBLLConnection{Users: repo}, nil
	}, Now: func() time.Time {
		events = append(events, "clock")
		return time.Date(2024, 2, 29, 12, 0, 0, 0, legacy.Shanghai())
	}}
	name := legacy.TextFromString("first")
	instance := func() (legacy.Text, error) { events = append(events, "instance"); return name, nil }
	mock.ExpectQuery(siteInfoByID).WithArgs("2024-02-29", nil).WillReturnRows(sqlmock.NewRows(make([]string, 40)))
	model, err := runtime.WapIndexEditSiteInfo(context.Background(), instance, nil)
	if err != nil || model != nil {
		t.Fatal("null site was CLR parsed or a default model was invented", err)
	}
	name = legacy.TextFromString("second")
	mock.ExpectQuery(wapChildListQuery).WithArgs(int64(1000), int64(0)).WillReturnRows(sqlmock.NewRows(make([]string, 9)))
	list, err := runtime.WapIndexEditChildList(context.Background(), instance, 1000, 0)
	if err != nil || list != nil {
		t.Fatal("missing children must remain original null list", err)
	}
	if !reflect.DeepEqual(events, []string{"instance", "resolve:first", "clock", "instance", "resolve:second"}) {
		t.Fatal("helper cached DAL or used a page/user BLL owner", events)
	}
	if runtime.LastInstance().String() != "" {
		t.Fatal("helper changed user_BLL.InstanceName")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// Existing fixed original DAL vectors are reused; this is not a claim that
// the retired WapTool static initializer or original HTTP server was run.
func TestWapIndexEditReadSiteUsesOriginalFullDALVectors(t *testing.T) {
	queryFailure := errors.New("original query failure")
	for _, c := range siteFixtures(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			repo, mock := testRepo(t)
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return &WAPBLLConnection{Users: repo}, nil }, Now: func() time.Time { return time.Date(2024, 2, 29, 12, 0, 0, 0, legacy.Shanghai()) }}
			id, err := legacy.ParseInt64(c.SiteID)
			if err != nil {
				t.Fatal(err)
			}
			expected := mock.ExpectQuery(siteInfoByID).WithArgs("2024-02-29", id)
			if c.FailQuery {
				expected.WillReturnError(queryFailure)
			} else {
				expected.WillReturnRows(adminRows(t, c.adminFixture))
			}
			model, err := runtime.WapIndexEditSiteInfo(context.Background(), func() (legacy.Text, error) { return legacy.TextFromString("saved-waptool"), nil }, legacy.TextFromString(c.SiteID))
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, queryFailure):
					name = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRFormat):
					name = "System.FormatException"
				case errors.Is(err, legacy.ErrCLROverflow):
					name = "System.OverflowException"
				default:
					t.Fatal(err)
				}
				exception = &name
			}
			var values map[string]*string
			if model != nil {
				values = siteModelValues(siteInfoProjection(model))
				if model.Password != nil || model.Lang != nil || model.RegTime.Year() != 1 || model.MyBankTime.Year() != 1 {
					t.Fatal("unassigned constructor properties were flattened")
				}
			}
			if !reflect.DeepEqual(exception, c.Result.Exception) || !reflect.DeepEqual(values, c.Result.Model) || resolves != 1 {
				t.Fatal("original full getSiteInfo result differs", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWapIndexEditReadChildrenPreserveOriginalProjection(t *testing.T) {
	columns := []string{"classid", "classname", "typeid", "siterowremark", "ishidden", "smallimg", "rank", "typename", "typepath"}
	failure := errors.New("dataset failed")
	for i, c := range wapChildFixtures(t) {
		if c.DatasetState != 0 {
			continue
		}
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			for _, row := range c.Rows {
				for _, value := range row {
					for j := 0; j < len(value); j++ {
						if value[j] >= 0xd800 && value[j] <= 0xdbff {
							if j+1 >= len(value) || value[j+1] < 0xdc00 || value[j+1] > 0xdfff {
								t.Skip("unpaired UTF-16 fixture is covered by the direct mapper gate, not representable by a native MySQL UTF-8 row")
							}
							j++
						} else if value[j] >= 0xdc00 && value[j] <= 0xdfff {
							t.Skip("unpaired UTF-16 fixture is covered by the direct mapper gate, not representable by a native MySQL UTF-8 row")
						}
					}
				}
			}
			repo, mock := testRepo(t)
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{Users: repo}, nil }}
			expected := mock.ExpectQuery(wapChildListQuery).WithArgs(c.Site, c.Column)
			rows := sqlmock.NewRows(columns)
			for _, row := range c.Rows {
				v := make([]any, 9)
				for i, value := range row {
					v[i] = value.String()
				}
				rows.AddRow(v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8])
			}
			if c.Fail {
				expected.WillReturnError(failure)
			} else {
				expected.WillReturnRows(rows)
			}
			list, err := runtime.WapIndexEditChildList(context.Background(), func() (legacy.Text, error) { return legacy.TextFromString("class-owner"), nil }, c.Site, c.Column)
			var models []*auth.WAPClassModel
			if list != nil {
				models = list.Rows
			}
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, failure):
					name = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRFormat):
					name = "System.FormatException"
				case errors.Is(err, legacy.ErrCLROverflow):
					name = "System.OverflowException"
				default:
					t.Fatal(err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || (models == nil) != (c.Models == nil) || len(models) != len(c.Models) {
				t.Fatal("original child result differs", err)
			}
			for i, m := range models {
				assertWAPChildModel(t, m, c.Models[i])
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
