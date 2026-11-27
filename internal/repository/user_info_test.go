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

type userInfoFixture struct {
	adminFixture
	UserID, SiteID string
}

func userInfoFixtures(t *testing.T) ([]userInfoFixture, string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_user_info.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases   []userInfoFixture
		ViewSQL string `json:"view_sql"`
	}
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) != 294 || f.ViewSQL == "" {
		t.Fatal("incomplete original user evidence")
	}
	return f.Cases, f.ViewSQL
}

func TestUserInfoViewMatchesRecoveredDefinition(t *testing.T) {
	_, original := userInfoFixtures(t)
	s := strings.ToLower(original)
	s = s[strings.Index(s, "select "):]
	s = strings.NewReplacer("dbo.[user].", "u.", "dbo.fcount.", "f.", "dbo.wap2_smalltype.", "s.", "dbo.[user]", "user u", "dbo.wap2_smalltype", "wap2_smalltype s", "dbo.fcount", "fcount f").Replace(s)
	s = normalizeUASQL(s)
	s = strings.Replace(s, "datediff(dd,u.mybanktime,getdate())", "datediff(?,u.mybanktime)", 1)
	s = strings.Replace(s, "isnull(s.subclassname,'')", "ifnull(s.subclassname,'')", 1)
	if s != normalizeUASQL(userInfoView) {
		t.Fatal("inlined view differs beyond aliases, dialect and explicit clock", s)
	}
}

func TestUserInfoAgainstOriginalDAL(t *testing.T) {
	cases, _ := userInfoFixtures(t)
	queryFailure := errors.New("test user query failure")
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Row) != 43 || len(c.Result.Events) == 0 {
				t.Fatal("missing original evidence")
			}
			q := c.Result.Events[0]
			if q.Kind != "query" || q.CommandType != "Text" || normalizeUASQL(q.SQL) != "select top 1 * from uservo_view where siteid=@siteid and userid=@userid" || len(q.Parameters) != 2 {
				t.Fatal("original query boundary differs")
			}
			for i, arg := range []struct{ name, value string }{{"@siteid", c.SiteID}, {"@userid", c.UserID}} {
				p := q.Parameters[i]
				if p.Name != arg.name || p.Type != "BigInt" || p.Value == nil || *p.Value != arg.value {
					t.Fatal("original parameter order/type differs")
				}
			}
			uid, err := legacy.ParseInt64(c.UserID)
			if err != nil {
				t.Fatal(err)
			}
			sid, err := legacy.ParseInt64(c.SiteID)
			if err != nil {
				t.Fatal(err)
			}
			repo, mock := testRepo(t)
			expect := mock.ExpectQuery(userInfoByID).WithArgs("2024-02-29", sid, uid)
			if c.FailQuery {
				expect.WillReturnError(queryFailure)
			} else {
				expect.WillReturnRows(adminRows(t, c.adminFixture))
			}
			model, err := historicalWAPUserInfo(repo, context.Background(), uid, sid, time.Date(2024, 2, 29, 12, 0, 0, 0, legacy.Shanghai()))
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
				t.Fatal("exception differs from original", err)
			}
			var got map[string]*string
			if model != nil {
				got = historicalUserInfoValues(*model)
			}
			if !reflect.DeepEqual(got, c.Result.Model) {
				for key, want := range c.Result.Model {
					if !reflect.DeepEqual(got[key], want) {
						t.Errorf("model field %s differs", key)
					}
				}
				t.Fatal("original user model differs")
			}
			if strings.HasPrefix(c.Name, "error order ") {
				var column *UserInfoColumnError
				if !errors.As(err, &column) || !strings.EqualFold(column.Column, strings.TrimPrefix(c.Name, "error order ")) {
					t.Fatal("original conversion order differs", err)
				}
			}
			if err != nil && model != nil {
				t.Fatal("partial model escaped")
			}
		})
	}
}

// These 294 captured rows belong to the historical 43-cell WAP DAL. Keep
// every assertion and fixture on that explicit adapter, not the native48 DAL.
func historicalWAPUserInfo(repo Users, ctx context.Context, uid, sid int64, at time.Time) (*auth.UserInfo, error) {
	model, err := repo.GetWAPUserInfo(ctx, uid, sid, at)
	if err != nil || model == nil {
		return nil, err
	}
	return userInfoProjection(model), nil
}

func historicalUserInfoValues(model auth.UserInfo) map[string]*string {
	result := make(map[string]*string)
	typ, v := reflect.TypeOf(model), reflect.ValueOf(model)
	for i := 0; i < v.NumField(); i++ {
		tag := typ.Field(i).Tag.Get("legacy")
		switch tag {
		case "", "bbsCount", "bbsReCount", "actionTime", "actionState", "TJCount":
			continue
		}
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
			panic("unmapped historical user info field")
		}
		result[tag] = &value
	}
	return result
}
