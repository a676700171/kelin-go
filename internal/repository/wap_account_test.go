package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"

	"github.com/DATA-DOG/go-sqlmock"
)

type wapAccountFixture struct {
	Name, Method, SiteID, ID, Username string
	Row                                []uaCell
	NoRows                             bool `json:"no_rows"`
	FailQuery                          bool `json:"fail_query"`
	SecondRow                          bool `json:"second_row"`
	Result                             struct {
		Model     map[string]*string
		Exception *string
		Events    []struct {
			Kind, SQL, Field, Value string
			CommandType             string `json:"command_type"`
			Parameters              []struct{ Name, Type, Value string }
		}
	}
}

func wapAccountFixtures(t *testing.T) []wapAccountFixture {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_account.json"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "059E892A23BCFC5FF54FAEB129DB53EA1912A21944391FE3C56AA3092C6C11EF" {
		t.Fatal("original WAP DAL fixture missing or changed", err)
	}
	var fixture struct{ Cases []wapAccountFixture }
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 138 {
		t.Fatal("incomplete original WAP DAL cases")
	}
	return fixture.Cases
}

func wapAccountValues(a *auth.Account) map[string]*string {
	if a == nil {
		return nil
	}
	text := func(s string) *string { return &s }
	number := func(n int64) *string { return text(strconv.FormatInt(n, 10)) }
	return map[string]*string{"password": text(a.Password), "LockUser": number(a.LockUser), "userid": number(a.UserID),
		"username": text(a.Username), "MailServerUserName": text(a.MailServerUserName), "siteid": number(a.SiteID)}
}

var errWAPAccountQuery = errors.New("test WAP account query failure")

// These original-DLL fixtures inject an already selected DataSet, including
// impossible predicate/row combinations. They prove field mapping, not SQL
// equality; actual candidate filtering is covered in wap_username_query_test.
const wapByName = "SELECT password, lockuser, userid, username, MailServerUserName FROM `user` WHERE (username = ? OR username = ?) AND siteid = ? ORDER BY userid DESC LIMIT 1"

func TestWAPAccountAgainstOriginalDAL(t *testing.T) {
	for _, c := range wapAccountFixtures(t) {
		t.Run(c.Method+"/"+c.Name, func(t *testing.T) {
			if len(c.Row) != 5 || len(c.Result.Events) == 0 {
				t.Fatal("missing row or query evidence")
			}
			query := c.Result.Events[0]
			if query.Kind != "query" || query.CommandType != "Text" {
				t.Fatal("unexpected original query boundary")
			}
			siteID, err := strconv.ParseInt(c.SiteID, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			id, err := strconv.ParseInt(c.ID, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			original := strings.ReplaceAll(strings.ReplaceAll(normalizeUASQL(query.SQL), "[", ""), "]", "")
			translated := strings.Replace(original, "select top 1 ", "select ", 1)
			var args []driver.Value
			for _, p := range query.Parameters {
				translated = strings.Replace(translated, strings.ToLower(p.Name), "?", 1)
				switch p.Name {
				case "@userid", "@siteid":
					if p.Type != "BigInt" {
						t.Fatal("original integer parameter type changed")
					}
					v, err := strconv.ParseInt(p.Value, 10, 64)
					if err != nil || p.Name == "@userid" && v != id || p.Name == "@siteid" && v != siteID {
						t.Fatal("original integer binding differs", err)
					}
					args = append(args, v)
				case "@username1", "@username2":
					if p.Type != "VarChar" || p.Name == "@username1" && p.Value != c.Username || p.Name == "@username2" && p.Value != c.SiteID+c.Username {
						t.Fatal("original name binding differs")
					}
					v, err := legacy.SQLVarCharCP936(legacy.TextFromString(p.Value))
					if err != nil {
						t.Fatal(err)
					}
					args = append(args, v.String())
				default:
					t.Fatal("unexpected original parameter", p.Name)
				}
			}
			translated += " limit 1"
			sqlText := wapByID
			if c.Method == "GetPassFormUsername" {
				sqlText = wapByName
			} else if c.Method != "GetPassFormID" {
				t.Fatal("unexpected original method")
			}
			if translated != normalizeUASQL(sqlText) {
				t.Fatal("query changed beyond dialect", translated)
			}
			repo, mock := testRepo(t)
			expect := mock.ExpectQuery(sqlText).WithArgs(args...)
			if c.FailQuery {
				expect.WillReturnError(errWAPAccountQuery)
			} else if c.NoRows {
				expect.WillReturnRows(sqlmock.NewRows([]string{"password", "LockUser", "userid", "username", "MailServerUserName"}))
			} else {
				rows := uaRows(t, c.Row)
				if c.SecondRow {
					rows.AddRow("later", "bad", "bad", "ignored", "ignored")
				}
				expect.WillReturnRows(rows)
			}
			var a *auth.Account
			if c.Method == "GetPassFormID" {
				a, err = repo.FindWAPByID(context.Background(), siteID, id)
			} else {
				queryArgs := make([]any, len(args))
				for i := range args {
					queryArgs[i] = args[i]
				}
				a, err = scanWAP(repo.DB.QueryRowContext(context.Background(), sqlText, queryArgs...))
			}
			var exception *string
			name := ""
			switch {
			case err == nil:
			case errors.Is(err, legacy.ErrCLRFormat):
				name = "System.FormatException"
			case errors.Is(err, legacy.ErrCLROverflow):
				name = "System.OverflowException"
			case errors.Is(err, errWAPAccountQuery):
				name = "System.InvalidOperationException"
			default:
				t.Fatalf("unexpected conversion error: %v", err)
			}
			if name != "" {
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Result.Exception) {
				t.Fatalf("exception differs: Go %v original %v", err, c.Result.Exception)
			}
			order := []string{"password", "LockUser", "userid", "username", "MailServerUserName"}
			for i, event := range c.Result.Events[1:] {
				if i >= len(order) || event.Kind != "set" || event.Field != order[i] {
					t.Fatal("original field mapping order changed")
				}
			}
			if errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
				var column *WAPAccountColumnError
				next := len(c.Result.Events) - 1
				if !errors.As(err, &column) || next >= len(order) || column.Column != order[next] {
					t.Fatal("conversion failed at a different column from the original DAL", err)
				}
			}
			if got := wapAccountValues(a); !reflect.DeepEqual(got, c.Result.Model) {
				g, _ := json.Marshal(got)
				w, _ := json.Marshal(c.Result.Model)
				t.Fatalf("model differs: Go %s original %s", g, w)
			}
		})
	}
}

func TestWAPLookupSiteParameterIsNotModelSiteID(t *testing.T) {
	repo, mock := testRepo(t)
	mock.ExpectQuery(readFlag).WithArgs("127.0.0.1", int64(1000), int64(0)).WillReturnRows(sqlmock.NewRows([]string{"SubMoneyFlag"}).AddRow(nil))
	mock.ExpectQuery(wapByID).WithArgs(int64(1001), int64(1000)).WillReturnRows(sqlmock.NewRows(
		[]string{"password", "LockUser", "userid", "username", "MailServerUserName"}).AddRow("49BA59ABBE56E057", 0, 1001, "member", nil))
	service := auth.Credentials{Accounts: repo, Attempts: repo}
	decision, err := service.CheckWAP(context.Background(), auth.WAPInput{SiteID: 1000, LoginName: "1001", Password: "123456", IP: "127.0.0.1"})
	if err != nil || decision.Info != auth.OK || decision.Account == nil || decision.Account.UserID != 1001 || decision.Account.SiteID != 0 {
		t.Fatal("credential-stage result or original model default differs", err)
	}
	// No SID write or HTTP login is part of this credential-only operation.
}
