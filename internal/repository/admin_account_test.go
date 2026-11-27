package repository

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type adminFixture struct {
	Name, Username string
	Row            []uaCell
	NoRows         bool `json:"no_rows"`
	FailQuery      bool `json:"fail_query"`
	SecondRow      bool `json:"second_row"`
	Result         struct {
		Model     map[string]*string
		Exception *string
		Events    []struct {
			Kind, SQL, Field string
			Value            *string
			CommandType      string `json:"command_type"`
			Parameters       []struct {
				Name, Type string
				Value      *string
			}
		}
	}
}

func adminFixtures(t *testing.T) []adminFixture {
	t.Helper()
	data, err := os.ReadFile("testdata/csharp_admin_account.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Cases []adminFixture }
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 424 {
		t.Fatal("incomplete original admin vectors")
	}
	return fixture.Cases
}

func adminRows(t *testing.T, c adminFixture) *sqlmock.Rows {
	t.Helper()
	columns := make([]string, len(c.Row))
	values := make([]driver.Value, len(c.Row))
	for i, cell := range c.Row {
		columns[i] = cell.Field
		if cell.Value == nil {
			continue
		}
		value := *cell.Value
		if cell.Type == "datetime" {
			date, err := time.Parse("2006-01-02T15:04:05.9999999", value)
			if err != nil {
				t.Fatal(err)
			}
			value = date.Format("2006-01-02 15:04:05.9999999")
		}
		values[i] = []byte(value)
	}
	rows := sqlmock.NewRows(columns)
	if !c.NoRows {
		rows.AddRow(values...)
		if c.SecondRow {
			values[0] = []byte("bad")
			rows.AddRow(values...)
		}
	}
	return rows
}

func adminModelValues(model *auth.UserModel) map[string]*string {
	if model == nil {
		return nil
	}
	result := make(map[string]*string)
	typ, v := reflect.TypeOf(*model), reflect.ValueOf(*model)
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
			panic("unmapped original user field")
		}
		result[typ.Field(i).Tag.Get("legacy")] = &value
	}
	return result
}

func TestAdminAccountAgainstOriginalDAL(t *testing.T) {
	queryFailure := errors.New("test admin query failure")
	normalize := func(s string) string {
		s = normalizeUASQL(s)
		return strings.NewReplacer("[user]", "user", " <> ", "<>").Replace(s)
	}
	for _, c := range adminFixtures(t) {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Row) != 65 || len(c.Result.Events) == 0 {
				t.Fatal("missing original evidence")
			}
			query := c.Result.Events[0]
			if query.Kind != "query" || query.CommandType != "Text" || len(query.Parameters) != 1 ||
				query.Parameters[0].Name != "@username" || query.Parameters[0].Type != "NVarChar" || query.Parameters[0].Value == nil || *query.Parameters[0].Value != c.Username {
				t.Fatal("original query boundary changed")
			}
			translated := strings.Replace(normalize(query.SQL), "select top 1 ", "select ", 1)
			translated = strings.Replace(translated, "@username", "?", 1) + " limit 1"
			if translated != normalize(adminByName) {
				t.Fatal("SQL differs beyond dialect", translated)
			}
			repo, mock := testRepo(t)
			expectation := mock.ExpectQuery(adminByName).WithArgs(c.Username)
			if c.FailQuery {
				expectation.WillReturnError(queryFailure)
			} else {
				expectation.WillReturnRows(adminRows(t, c))
			}
			account, err := repo.FindAdminByName(context.Background(), c.Username)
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
			var model *auth.UserModel
			if account != nil {
				model = account.Profile
			}
			got := adminModelValues(model)
			if !reflect.DeepEqual(got, c.Result.Model) {
				for key, want := range c.Result.Model {
					if !reflect.DeepEqual(got[key], want) {
						t.Errorf("model field %s differs: got %v want %v", key, got[key], want)
					}
				}
				t.Fatal("full original model differs")
			}
			if model != nil && (account.UserID != model.UserID || account.SiteID != model.SiteID || account.Password != model.Password ||
				account.Username != model.Username || account.ManagerLevel != model.ManagerLevel || account.LockUser != model.LockUser ||
				account.SIDTimeOut != model.SIDTimeOut || account.MailServerUserName != model.MailServerUserName) {
				t.Fatal("credential view differs from full model")
			}
			if err != nil && account != nil {
				t.Fatal("partial model escaped after conversion failure")
			}
		})
	}
}

func TestAdminCredentialsRequireCompleteOriginalHydration(t *testing.T) {
	for _, broken := range []bool{false, true} {
		repo, mock := testRepo(t)
		fixture := adminFixtures(t)[0]
		password, unlocked := legacy.MD5("synthetic-preview-test"), "0"
		fixture.Row[4].Value, fixture.Row[24].Value = &password, &unlocked
		if broken {
			invalid := "invalid-rmb"
			fixture.Row[62].Value = &invalid
		}
		mock.ExpectQuery(adminByName).WithArgs("wap").WillReturnRows(adminRows(t, fixture))
		decision, err := (auth.Credentials{Accounts: repo}).CheckAdmin(context.Background(), "wap", "synthetic-preview-test")
		if broken {
			var column *AdminAccountColumnError
			if !errors.As(err, &column) || column.Column != "RMB" || decision.Account != nil {
				t.Fatal("correct password bypassed a later original mapping failure", err)
			}
		} else if err != nil || decision.Info != auth.OK || decision.Account == nil || decision.Account.Profile == nil {
			t.Fatal("credential stage lost the complete original model", err)
		}
	}
}
