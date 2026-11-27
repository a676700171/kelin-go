package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapInfoModelValues(m *auth.WAPUserModel) map[string]*string {
	if m == nil {
		return nil
	}
	values := map[string]*string{}
	v := reflect.ValueOf(m).Elem()
	for i := range v.NumField() {
		name := v.Type().Field(i).Tag.Get("legacy")
		var value string
		switch field := v.Field(i).Interface().(type) {
		case legacy.Text:
			if field == nil {
				values[name] = nil
				continue
			}
			value = field.String()
		case int64:
			value = strconv.FormatInt(field, 10)
		case legacy.Decimal:
			value = field.String()
		case time.Time:
			value = field.Format("2006-01-02T15:04:05.0000000")
		default:
			panic("unmapped original complete user_Model property")
		}
		values[name] = &value
	}
	return values
}

func TestWAPInfoFullModelsAgainstOriginalDAL(t *testing.T) {
	for _, source := range []struct {
		file, hash string
		count      int
		user       bool
	}{
		{"csharp_wap_user_info_full.json", "343D483187D5FFA260B09294F81D492A91F3D949B23242A9EEB0F03441544733", 299, true},
		{"csharp_wap_site_info_full.json", "4F7355ED9A8E6238ADED240710076A3776584A06A404131FF52D7C98E789C170", 274, false},
	} {
		raw, err := os.ReadFile("testdata/" + source.file)
		if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != source.hash {
			t.Fatal("full original DAL evidence missing or changed", err)
		}
		var e struct{ Cases []userInfoFixture }
		if err := json.Unmarshal(raw, &e); err != nil || len(e.Cases) != source.count {
			t.Fatal("incomplete full original DAL evidence", err)
		}
		for _, c := range e.Cases {
			t.Run(source.file+"/"+c.Name, func(t *testing.T) {
				if c.Result.Model != nil && len(c.Result.Model) != 73 {
					t.Fatal("full model evidence omits properties")
				}
				sid, err := legacy.ParseInt64(c.SiteID)
				if err != nil {
					t.Fatal(err)
				}
				repo, mock := testRepo(t)
				query, args := siteInfoByID, []any{"2024-02-29", sid}
				uid := int64(0)
				if source.user {
					uid, err = legacy.ParseInt64(c.UserID)
					if err != nil {
						t.Fatal(err)
					}
					query, args = userInfoByID, append(args, uid)
				}
				// sqlmock's driver-valued arguments are bound explicitly below.
				expect := mock.ExpectQuery(query)
				if source.user {
					expect.WithArgs(args[0], args[1], args[2])
				} else {
					expect.WithArgs(args[0], args[1])
				}
				queryFailure := errors.New("controlled original query failure")
				if c.FailQuery {
					expect.WillReturnError(queryFailure)
				} else {
					expect.WillReturnRows(adminRows(t, c.adminFixture))
				}
				at := time.Date(2024, 2, 29, 12, 0, 0, 0, legacy.Shanghai())
				var model *auth.WAPUserModel
				if source.user {
					model, err = repo.GetWAPUserInfo(context.Background(), uid, sid, at)
				} else {
					model, err = repo.GetWAPSiteInfo(context.Background(), sid, at)
				}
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
					t.Fatal("unexpected original conversion error", err)
				}
				if name != "" {
					exception = &name
				}
				if !reflect.DeepEqual(exception, c.Result.Exception) || !reflect.DeepEqual(wapInfoModelValues(model), c.Result.Model) {
					t.Fatal("complete original model/exception differs", err)
				}
				if model != nil {
					getter, err := auth.WAPUserModelAccessors().UserText(model, "nickname")
					if err != nil || !reflect.DeepEqual(getter, model.Nickname) {
						t.Fatal("DAL returned a projection instead of the current full model", err)
					}
				}
			})
		}
	}
}

func TestWAPInfoFullDALObjectsAreIndependent(t *testing.T) {
	repo, mock := testRepo(t)
	c := siteFixtures(t).Cases[0]
	for range 2 {
		mock.ExpectQuery(siteInfoByID).WithArgs("2024-02-29", int64(1000)).WillReturnRows(adminRows(t, c.adminFixture))
	}
	at := time.Date(2024, 2, 29, 0, 0, 0, 0, legacy.Shanghai())
	a, err := repo.GetWAPSiteInfo(context.Background(), 1000, at)
	if err != nil {
		t.Fatal(err)
	}
	b, err := repo.GetWAPSiteInfo(context.Background(), 1000, at)
	if err != nil || a == b || a.Password != nil || b.Password != nil {
		t.Fatal("DAL shared objects or defaulted unassigned password", err)
	}
	a.SiteMoneyName = legacy.TextFromString("changed in memory")
	if reflect.DeepEqual(a.SiteMoneyName, b.SiteMoneyName) {
		t.Fatal("DAL model mutation escaped to independent lookup")
	}
	plain := legacy.TextFromString("plain")
	if got := wapInfoUnbracket(plain); &got[0] != &plain[0] {
		t.Fatal("no-match bracket Replace lost original reference")
	}
}
