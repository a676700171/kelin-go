package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type siteFixture struct {
	adminFixture
	SiteID string
}

type siteFixturesFile struct {
	Cases []siteFixture
	Days  []struct{ Input, Day string }
}

func siteFixtures(t *testing.T) siteFixturesFile {
	t.Helper()
	data, err := os.ReadFile("testdata/csharp_site_info.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture siteFixturesFile
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 269 || len(fixture.Days) != 24 {
		t.Fatal("incomplete original site evidence")
	}
	return fixture
}

func siteModelValues(model *auth.SiteInfo) map[string]*string {
	if model == nil {
		return nil
	}
	return legacyModelValues(*model)
}

func legacyModelValues(model any) map[string]*string {
	result := make(map[string]*string)
	typ, v := reflect.TypeOf(model), reflect.ValueOf(model)
	for i := 0; i < v.NumField(); i++ {
		var value string
		switch f := v.Field(i).Interface().(type) {
		case string:
			value = f
		case int64:
			value = strconv.FormatInt(f, 10)
		case time.Time:
			value = f.Format("2006-01-02T15:04:05.0000000")
		case legacy.Decimal:
			value = f.String()
		default:
			panic("unmapped original site field")
		}
		result[typ.Field(i).Tag.Get("legacy")] = &value
	}
	return result
}

func TestSiteInfoAgainstOriginalDAL(t *testing.T) {
	queryFailure := errors.New("test site query failure")
	normalize := func(s string) string {
		return strings.ReplaceAll(normalizeUASQL(s), "[user]", "user")
	}
	for _, c := range siteFixtures(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Row) != 40 || len(c.Result.Events) == 0 {
				t.Fatal("missing original evidence")
			}
			query := c.Result.Events[0]
			if query.Kind != "query" || query.CommandType != "Text" || len(query.Parameters) != 1 ||
				query.Parameters[0].Name != "@siteid" || query.Parameters[0].Type != "BigInt" || query.Parameters[0].Value == nil || *query.Parameters[0].Value != c.SiteID {
				t.Fatal("original query boundary changed")
			}
			translated := strings.Replace(normalize(query.SQL), "select top 1 ", "select ", 1)
			translated = strings.Replace(translated, "datediff(d,getdate(),endtime)", "datediff(endtime,?)", 1)
			translated = strings.Replace(translated, "@siteid", "?", 1) + " limit 1"
			if translated != normalize(siteInfoByID) {
				t.Fatal("site query differs beyond documented boundaries", translated)
			}
			id, err := legacy.ParseInt64(c.SiteID)
			if err != nil {
				t.Fatal(err)
			}
			repo, mock := testRepo(t)
			expectation := mock.ExpectQuery(siteInfoByID).WithArgs("2024-02-29", id)
			if c.FailQuery {
				expectation.WillReturnError(queryFailure)
			} else {
				expectation.WillReturnRows(adminRows(t, c.adminFixture))
			}
			model, err := repo.GetSiteInfo(context.Background(), id, time.Date(2024, 2, 29, 12, 0, 0, 0, legacy.Shanghai()))
			var exception *string
			name := ""
			switch {
			case err == nil:
			case errors.Is(err, queryFailure):
				name = "System.InvalidOperationException"
			case errors.Is(err, legacy.ErrCLRFormat):
				name = "System.FormatException"
			case errors.Is(err, legacy.ErrCLROverflow):
				name = "System.OverflowException"
			default:
				t.Fatalf("unexpected error %v", err)
			}
			if name != "" {
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Result.Exception) {
				t.Fatalf("exception %v; original %v", exception, c.Result.Exception)
			}
			got := siteModelValues(model)
			if !reflect.DeepEqual(got, c.Result.Model) {
				for key, want := range c.Result.Model {
					if !reflect.DeepEqual(got[key], want) {
						t.Errorf("model field %s differs", key)
					}
				}
				t.Fatal("full original site projection differs")
			}
			if strings.HasPrefix(c.Name, "error order ") {
				var column *SiteInfoColumnError
				if !errors.As(err, &column) || !strings.EqualFold(column.Column, strings.TrimPrefix(c.Name, "error order ")) {
					t.Fatal("original parse order differs", err)
				}
			}
			if err != nil && model != nil {
				t.Fatal("partial site model escaped after failure")
			}
		})
	}
}

func TestSiteLookupDayAgainstSqlDateTime(t *testing.T) {
	for _, c := range siteFixtures(t).Days {
		at, err := time.ParseInLocation("2006-01-02T15:04:05.9999999", c.Input, legacy.Shanghai())
		if err != nil {
			t.Fatal(err)
		}
		for _, input := range []time.Time{at, at.UTC(), at.In(time.FixedZone("other host", -7*3600))} {
			if got := siteLookupDay(input); got != c.Day {
				t.Errorf("%s: got %s, original %s", c.Input, got, c.Day)
			}
		}
	}
}

func TestSiteInfoDoesNotReuseAdminDefaults(t *testing.T) {
	repo, mock := testRepo(t)
	site := siteFixtures(t).Cases[0]
	admin := adminFixtures(t)[0]
	value := "1"
	site.Row[19].Value, admin.Row[37].Value = &value, &value
	mock.ExpectQuery(siteInfoByID).WithArgs("2024-02-29", int64(1000)).WillReturnRows(adminRows(t, site.adminFixture))
	mock.ExpectQuery(adminByName).WithArgs("wap").WillReturnRows(adminRows(t, admin))
	s, err := repo.GetSiteInfo(context.Background(), 1000, time.Date(2024, 2, 29, 0, 0, 0, 0, legacy.Shanghai()))
	if err != nil {
		t.Fatal(err)
	}
	a, err := repo.FindAdminByName(context.Background(), "wap")
	if err != nil {
		t.Fatal(err)
	}
	if s.MaxPerPageContent != 100 || a.Profile.MaxPerPageContent != 1 {
		t.Fatal("distinct original DAL defaults were merged")
	}
}
