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

type uaCell struct {
	Field, Type string
	Value       *string
}
type uaFixture struct {
	Name, ID  string
	Row       []uaCell
	NoRows    bool `json:"no_rows"`
	FailQuery bool `json:"fail_query"`
	Result    struct {
		Model     map[string]*string
		Exception *string
		Events    []struct {
			Kind, SQL   string
			CommandType string `json:"command_type"`
			Parameters  []struct{ Name, Type, Value string }
		}
	}
}

var errUAQueryProbe = errors.New("test UA query failure")

func uaFixtures(t *testing.T) []uaFixture {
	t.Helper()
	data, err := os.ReadFile("testdata/csharp_ua_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Cases []uaFixture }
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 194 {
		t.Fatal("incomplete original UA vectors")
	}
	return fixture.Cases
}

func uaRows(t *testing.T, cells []uaCell) *sqlmock.Rows {
	t.Helper()
	columns := make([]string, len(cells))
	values := make([]driver.Value, len(cells))
	for i, c := range cells {
		columns[i] = c.Field
		if c.Value == nil {
			continue
		}
		value := *c.Value
		switch c.Type {
		case "integer":
			v, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			values[i] = v
		case "datetime":
			// Adapt the SQL Server DateTime cell to the configured MySQL
			// driver's canonical raw DATETIME representation, not a new value.
			v, err := time.Parse("2006-01-02T15:04:05.9999999", value)
			if err != nil {
				t.Fatal(err)
			}
			values[i] = []byte(v.Format("2006-01-02 15:04:05.9999999"))
		case "string":
			values[i] = []byte(value)
		default:
			t.Fatalf("unexpected fixture cell type %s", c.Type)
		}
	}
	return sqlmock.NewRows(columns).AddRow(values...)
}

func uaModelValues(m *auth.MobileUA) map[string]*string {
	if m == nil {
		return nil
	}
	text := func(s string) *string { return &s }
	number := func(n int64) *string { return text(strconv.FormatInt(n, 10)) }
	return map[string]*string{"id": number(m.ID), "nameCN": text(m.NameCN), "nameEN": text(m.NameEN), "Mode": text(m.Mode),
		"Series": text(m.Series), "OSystem": text(m.OSystem), "widthpx": number(m.WidthPX), "heightpx": number(m.HeightPX),
		"version": m.Version, "ischeck": number(m.IsCheck), "ismodify": m.IsModify, "userid": number(m.UserID), "siteid": number(m.SiteID),
		"rand": number(m.Rand), "addtime": text(m.AddTime.Format("2006-01-02T15:04:05.0000000")), "showindex": number(m.ShowIndex), "remark": text(m.Remark)}
}

func normalizeUASQL(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, " = ", "=")
	return strings.ReplaceAll(s, ", ", ",")
}

func TestMobileUAAgainstIsolatedOriginalDAL(t *testing.T) {
	for _, c := range uaFixtures(t) {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Result.Events) == 0 {
				t.Fatal("missing original DAL query")
			}
			query := c.Result.Events[0]
			if query.Kind != "query" || query.CommandType != "Text" || len(query.Parameters) != 1 ||
				query.Parameters[0].Name != "@id" || query.Parameters[0].Type != "BigInt" || query.Parameters[0].Value != c.ID {
				t.Fatal("unexpected original query contract")
			}
			translated := strings.Replace(normalizeUASQL(query.SQL), "select top 1 ", "select ", 1)
			translated = strings.Replace(translated, "@id", "?", 1) + " limit 1"
			if translated != normalizeUASQL(mobileUAByID) {
				t.Fatal("query changed beyond SQL dialect", translated)
			}
			userRepo, mock := testRepo(t)
			repo := MobileUAs{DB: userRepo.DB, Timeout: userRepo.Timeout}
			id, err := strconv.ParseInt(c.ID, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			expect := mock.ExpectQuery(mobileUAByID).WithArgs(id)
			switch {
			case c.FailQuery:
				expect.WillReturnError(errUAQueryProbe)
			case c.NoRows:
				columns := []string{}
				for _, cell := range c.Row {
					columns = append(columns, cell.Field)
				}
				expect.WillReturnRows(sqlmock.NewRows(columns))
			default:
				expect.WillReturnRows(uaRows(t, c.Row))
			}
			model, err := repo.FindMobileUA(context.Background(), id)
			var exception *string
			switch {
			case err == nil:
			case errors.Is(err, legacy.ErrCLRFormat):
				s := "System.FormatException"
				exception = &s
			case errors.Is(err, legacy.ErrCLROverflow):
				s := "System.OverflowException"
				exception = &s
			case errors.Is(err, errUAQueryProbe):
				s := "System.InvalidOperationException"
				exception = &s
			default:
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(exception, c.Result.Exception) {
				t.Fatalf("exception mismatch: Go %v; original %v", err, c.Result.Exception)
			}
			if got := uaModelValues(model); !reflect.DeepEqual(got, c.Result.Model) {
				g, _ := json.Marshal(got)
				w, _ := json.Marshal(c.Result.Model)
				t.Fatalf("model mismatch\noriginal %s\nGo %s", w, g)
			}
		})
	}
}

func TestWAPSessionWithFullUARepository(t *testing.T) {
	cells := uaFixtures(t)[0].Row
	for _, fault := range []string{"none", "query", "null-addtime"} {
		t.Run(fault, func(t *testing.T) {
			users, mock := testRepo(t)
			ua := MobileUAs{DB: users.DB, Timeout: users.Timeout}
			mock.ExpectExec(setSID).WithArgs("62DA405FA704CB73", int64(1000), int64(1001)).WillReturnResult(sqlmock.NewResult(0, 1))
			query := mock.ExpectQuery(mobileUAByID).WithArgs(int64(7))
			switch fault {
			case "query":
				query.WillReturnError(errUAQueryProbe)
			case "null-addtime":
				copyRow := append([]uaCell(nil), cells...)
				copyRow[14].Value = nil
				query.WillReturnRows(uaRows(t, copyRow))
			default:
				query.WillReturnRows(uaRows(t, cells))
			}
			clockCalls := 0
			step := auth.WAPSessionStep{Writer: users, UA: ua, Nonce: func() int { return 54321 }, Now: func() time.Time {
				clockCalls++
				return time.Date(2024, 2, 29, 14, 15, 16, 0, time.FixedZone("site", 8*60*60))
			}}
			state := &auth.WAPUserState{SID: "before", MyUA: "0", Width: "240"}
			err := step.CheckUser(context.Background(), auth.WAPUserInput{Account: &auth.Account{UserID: 1001, Password: "49BA59ABBE56E057", MailServerUserName: "7"},
				Password: "123456", SiteID: "1000", Host: "wap.example.test", Ver: "1", CS: "0", Lang: "1"}, state)
			if fault == "none" {
				if err != nil || state.Info != auth.OK || state.MyUA != "7" || state.Width != "360" || len(state.Cookies) != 1 || clockCalls != 1 {
					t.Fatalf("database-backed step failed: %v %+v", err, state)
				}
			} else {
				if err == nil || state.Info != "" || state.SID != "before" || state.SessID != "62DA405FA704CB73" || len(state.Cookies) != 0 || clockCalls != 0 {
					t.Fatal("UA failure after SID write must not complete login", err, state)
				}
			}
			// sqlmock enforces UPDATE before SELECT, with no BEGIN or ROLLBACK.
		})
	}
}

func TestUAConversionErrorNamesColumnWithoutCellValue(t *testing.T) {
	users, mock := testRepo(t)
	cells := uaFixtures(t)[0].Row
	secret := "private-invalid-value"
	cells[6].Type, cells[6].Value = "string", &secret
	mock.ExpectQuery(mobileUAByID).WithArgs(int64(7)).WillReturnRows(uaRows(t, cells))
	_, err := (MobileUAs{DB: users.DB, Timeout: users.Timeout}).FindMobileUA(context.Background(), 7)
	var column *UAColumnError
	if !errors.As(err, &column) || column.Column != "widthpx" || strings.Contains(err.Error(), secret) {
		t.Fatal("lost conversion boundary or leaked cell", err)
	}
}
