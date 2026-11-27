package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These fakes expose native provider ownership/coercion/typed projection only.
// They do not prove MySQL DATEDIFF, collation, storage, server or HTTP parity.
func userVisitReadTestConnection(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return &WAPBLLConnection{CommandDB: db}, mock
}

func userVisitReadTestRows(kind string, values ...[]driver.Value) *sqlmock.Rows {
	var columns []*sqlmock.Column
	if kind != "n" {
		columns = append(columns, sqlmock.NewColumn("fip").OfType("VARCHAR", "").Nullable(true))
	}
	if kind == "login" {
		columns = append(columns, sqlmock.NewColumn("fid").OfType("BIGINT", int64(0)).Nullable(false))
	} else {
		// MySQL reports DATETIME here; both original source dates are nullable
		// SMALLDATETIME, so non-null samples must satisfy its minute/range domain.
		columns = append(columns, sqlmock.NewColumn("visit_date").OfType("DATETIME", "").Nullable(true), sqlmock.NewColumn("n").OfType("BIGINT", int64(0)).Nullable(true))
	}
	rows := sqlmock.NewRowsWithColumnDefinition(columns...)
	for _, value := range values {
		rows.AddRow(value...)
	}
	return rows
}

func userVisitReadTestParams(kind string, site, user, ip legacy.Text) (legacy.Text, []*auth.WAPUserVisitParameter) {
	p := func(name string, typ int32, value legacy.Text) *auth.WAPUserVisitParameter {
		return &auth.WAPUserVisitParameter{Name: legacy.TextFromString(name), Type: typ, Value: value}
	}
	switch kind {
	case "login":
		return legacy.TextFromString(wapUserIsLoginSource), []*auth.WAPUserVisitParameter{p("@ip", 12, ip), p("@siteid", 0, site), p("@userid", 0, user)}
	case "n":
		return legacy.TextFromString(wapUserMinuteSource), []*auth.WAPUserVisitParameter{p("@siteid", 0, site), p("@userid", 0, user)}
	default:
		return legacy.TextFromString(wapUserSecondSource), []*auth.WAPUserVisitParameter{p("@siteid", 0, site), p("@userid", 0, user), p("@fip", 12, ip)}
	}
}

func userVisitReadTestSQL(kind string) string {
	switch kind {
	case "login":
		return wapUserIsLoginSQL
	case "n":
		return wapUserMinuteSQL("CURRENT_TIMESTAMP(6)")
	default:
		return wapUserSecondSQL("CURRENT_TIMESTAMP(6)")
	}
}

var userVisitReadOpenFailure = errors.New("controlled saved user command-pool Open failure")
var userVisitReadOpenCalls atomic.Int32
var userVisitReadDriverOnce sync.Once

type userVisitReadFailOpenDriver struct{}

func (userVisitReadFailOpenDriver) Open(string) (driver.Conn, error) {
	userVisitReadOpenCalls.Add(1)
	return nil, userVisitReadOpenFailure
}

func TestWAPNativeUserVisitSavedCommandPoolOpenPrecedesCoercion(t *testing.T) {
	userVisitReadDriverOnce.Do(func() { sql.Register("wap-user-visit-test-fail-open", userVisitReadFailOpenDriver{}) })
	db, err := sql.Open("wap-user-visit-test-fail-open", "controlled")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	before := userVisitReadOpenCalls.Load()
	connection := &WAPBLLConnection{CommandDB: db}
	source, params := userVisitReadTestParams("login", legacy.TextFromString("not-an-integer"), nil, nil)
	data, err := connection.QueryWAPUserVisit(context.Background(), 1, source, params)
	if data != nil || err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
		t.Fatal("invalid BigInt or a fallback DB bypassed saved pool Open", data, err)
	}
	for _, p := range params {
		if p.AttachedNull {
			t.Fatal("parameter attachment/coercion preceded failing Open", p.Name.String())
		}
	}
}

func TestWAPNativeUserVisitNullableEmptyParametersAndIP(t *testing.T) {
	text := legacy.TextFromString
	t.Run("null-id", func(t *testing.T) {
		connection, mock := userVisitReadTestConnection(t)
		source, params := userVisitReadTestParams("login", nil, text("8"), text("127.0.0.1"))
		mock.ExpectQuery(regexp.QuoteMeta(wapUserIsLoginSQL)).WithArgs(nil, int64(8)).WillReturnRows(userVisitReadTestRows("login"))
		data, err := connection.QueryWAPUserVisit(context.Background(), 1, source, params)
		if err != nil || data == nil || len(data.Tables.Values[0].Rows.Values) != 0 || !params[1].AttachedNull || params[0].AttachedNull || params[2].AttachedNull {
			t.Fatal("NULL ID became zero/empty or attachment changed", err)
		}
	})
	t.Run("empty-id", func(t *testing.T) {
		connection, _ := userVisitReadTestConnection(t)
		source, params := userVisitReadTestParams("login", legacy.Text{}, nil, nil)
		data, err := connection.QueryWAPUserVisit(context.Background(), 1, source, params)
		var conversion *legacy.SQLBigIntConversionError
		if data != nil || !errors.As(err, &conversion) || !errors.Is(err, legacy.ErrCLRFormat) || params[1].AttachedNull || !params[0].AttachedNull || !params[2].AttachedNull {
			t.Fatal("empty ID became NULL/zero or not all parameters attached before coercion", err)
		}
	})
	for _, tc := range []struct {
		name string
		ip   legacy.Text
		want bool
	}{{"null-ip", nil, false}, {"empty-ip", legacy.Text{}, true}} {
		t.Run(tc.name, func(t *testing.T) {
			connection, mock := userVisitReadTestConnection(t)
			mock.ExpectQuery(regexp.QuoteMeta(wapUserIsLoginSQL)).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows("login", []driver.Value{nil, int64(11)}, []driver.Value{"", int64(12)}))
			value, err := auth.IsLoginWAPUserDAL(text("7"), text("8"), tc.ip, auth.WAPUserVisitDatasetSteps(context.Background(), connection))
			if err != nil || value != tc.want {
				t.Fatal("NULL/empty fip comparison collapsed", value, err)
			}
		})
	}
}

func TestWAPNativeUserVisitIsLoginMultipleMatchesOnlyObservesCount(t *testing.T) {
	text := legacy.TextFromString
	connection, mock := userVisitReadTestConnection(t)
	source, params := userVisitReadTestParams("login", text("7"), text("8"), text("A::1"))
	rows := func() *sqlmock.Rows {
		return userVisitReadTestRows("login", []driver.Value{"a::1", int64(11)}, []driver.Value{"A::1  ", int64(22)}, []driver.Value{nil, int64(33)})
	}
	mock.ExpectQuery(regexp.QuoteMeta(wapUserIsLoginSQL)).WithArgs(int64(7), int64(8)).WillReturnRows(rows())
	data, err := connection.QueryWAPUserVisit(context.Background(), 1, source, params)
	if err != nil || data == nil || len(data.Tables.Values[0].Rows.Values) != 1 {
		t.Fatal("TOP Count was not represented without selecting fid", err)
	}
	row := data.Tables.Values[0].Rows.Values[0]
	if row.Cells != nil {
		t.Fatal("multiple matches invented a TOP fid winner", row.Cells)
	}
	p := auth.WAPUserVisitDatasetSteps(context.Background(), connection)
	if _, err := p.Cell(row, text("fid")); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("unobserved TOP fid read was not pending", err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(wapUserIsLoginSQL)).WithArgs(int64(7), int64(8)).WillReturnRows(rows())
	p.Row = func(any, int32) (any, error) { t.Fatal("IsLogin read a row instead of Count"); return nil, nil }
	p.Cell = func(any, legacy.Text) (any, error) { t.Fatal("IsLogin read fid"); return nil, nil }
	if value, err := auth.IsLoginWAPUserDAL(text("7"), text("8"), text("A::1"), p); !value || err != nil {
		t.Fatal(value, err)
	}
}

func TestWAPNativeUserVisitActionMultipleMatchesRemainPending(t *testing.T) {
	text := legacy.TextFromString
	for _, kind := range []string{"n", "ss"} {
		t.Run(kind, func(t *testing.T) {
			connection, mock := userVisitReadTestConnection(t)
			values := [][]driver.Value{{"2026-10-31 12:00:00", int64(1)}, {"2026-10-31 12:01:00", int64(2)}}
			if kind == "ss" {
				values = [][]driver.Value{{"127.0.0.1", "2026-10-31 12:00:00", int64(1)}, {"127.0.0.1  ", "2026-10-31 12:01:00", int64(2)}}
			}
			mock.ExpectQuery(regexp.QuoteMeta(userVisitReadTestSQL(kind))).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows(kind, values...))
			bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
			if value, err := bll.UserActionTime(context.Background(), text("7"), text("8"), text("127.0.0.1"), text(kind)); value != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unordered first-row/TOP winner was invented", value, err)
			}
		})
	}
}

func TestWAPNativeUserVisitKnownLoginWithUnknownIPDoesNotChooseFID(t *testing.T) {
	text := legacy.TextFromString
	connection, mock := userVisitReadTestConnection(t)
	source, params := userVisitReadTestParams("login", text("7"), text("8"), text("127.0.0.1"))
	mock.ExpectQuery(regexp.QuoteMeta(wapUserIsLoginSQL)).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows("login", []driver.Value{"127.0.0.1", int64(11)}, []driver.Value{"\u2603", int64(22)}))
	data, err := connection.QueryWAPUserVisit(context.Background(), 1, source, params)
	if err != nil || len(data.Tables.Values[0].Rows.Values) != 1 {
		t.Fatal("known match did not prove TOP count despite unknown IP", err)
	}
	row := data.Tables.Values[0].Rows.Values[0]
	if _, err := auth.WAPUserVisitDatasetSteps(context.Background(), connection).Cell(row, text("fid")); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("unknown-IP candidate invented a TOP fid winner", err)
	}
}

func TestWAPNativeUserVisitActionBoxesDBNullInt32AndOverflow(t *testing.T) {
	text := legacy.TextFromString
	for _, kind := range []string{"n", "ss"} {
		for _, tc := range []struct {
			name             string
			value            driver.Value
			number           int32
			isNull, overflow bool
		}{
			{"min", int64(math.MinInt32), math.MinInt32, false, false},
			{"zero", int64(0), 0, false, false},
			{"max", int64(math.MaxInt32), math.MaxInt32, false, false},
			{"dbnull", nil, 0, true, false},
			{"underflow", int64(math.MinInt32) - 1, 0, false, true},
			{"overflow", int64(math.MaxInt32) + 1, 0, false, true},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				connection, mock := userVisitReadTestConnection(t)
				var date driver.Value = "2026-10-31 12:00:00"
				if tc.isNull {
					date = nil
				}
				values := []driver.Value{date, tc.value}
				if kind == "ss" {
					values = append([]driver.Value{"127.0.0.1"}, values...)
				}
				source, params := userVisitReadTestParams(kind, text("7"), text("8"), text("127.0.0.1"))
				mock.ExpectQuery(regexp.QuoteMeta(userVisitReadTestSQL(kind))).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows(kind, values))
				data, err := connection.QueryWAPUserVisit(context.Background(), 1, source, params)
				if tc.overflow {
					var overflow *WAPUserVisitDateDiffOverflow
					if data != nil || !errors.As(err, &overflow) || overflow.CLRType() != "System.Data.SqlClient.SqlException" || overflow.SQLNumber() != 535 {
						t.Fatal("DATEDIFF did not overflow original Int32 before Parse", err)
					}
					return
				}
				if err != nil || data == nil {
					t.Fatal(err)
				}
				box := data.Tables.Values[0].Rows.Values[0].Cells["n"]
				if tc.isNull {
					if _, ok := box.(*auth.WAPCountDBNull); !ok {
						t.Fatalf("SQL NULL was not DBNull: %T", box)
					}
				} else if number, ok := box.(*auth.WAPCounterInt32); !ok || number.Value != tc.number {
					t.Fatalf("original DATEDIFF box changed: %T %+v", box, box)
				}
				mock.ExpectQuery(regexp.QuoteMeta(userVisitReadTestSQL(kind))).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows(kind, values))
				value, err := (&WAPUserBLL{dal: &wapUserDAL{connection: connection}}).UserActionTime(context.Background(), text("7"), text("8"), text("127.0.0.1"), text(kind))
				if tc.isNull {
					if !errors.Is(err, legacy.ErrCLRFormat) {
						t.Fatal("DBNull changed to zero/null-reference instead of Parse(empty)", err)
					}
				} else if err != nil || value != int64(tc.number) {
					t.Fatal("Int32 result widening changed", value, err)
				}
			})
		}
	}
}

func TestWAPNativeUserVisitSecondTOPOverflowDoesNotChooseWinner(t *testing.T) {
	text := legacy.TextFromString
	for _, overflowFirst := range []bool{false, true} {
		connection, mock := userVisitReadTestConnection(t)
		values := [][]driver.Value{{"127.0.0.1", "2026-10-31 12:00:00", int64(1)}, {"127.0.0.1 ", "1900-01-01 00:00:00", int64(math.MaxInt32) + 1}}
		if overflowFirst {
			values[0], values[1] = values[1], values[0]
		}
		mock.ExpectQuery(regexp.QuoteMeta(userVisitReadTestSQL("ss"))).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows("ss", values...))
		bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
		if _, err := bll.UserActionTime(context.Background(), text("7"), text("8"), text("127.0.0.1"), text("ss")); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproven TOP winner chose overflow", overflowFirst, err)
		}
	}
}

func TestWAPNativeUserVisitBothDatesRequireOriginalSmallDateTimeDomain(t *testing.T) {
	text := legacy.TextFromString
	for _, kind := range []string{"n", "ss"} {
		for _, date := range []string{"1899-12-31 23:59:00", "2079-06-07 00:00:00", "2026-10-31 12:00:01"} {
			t.Run(kind+"/"+date, func(t *testing.T) {
				connection, mock := userVisitReadTestConnection(t)
				values := []driver.Value{date, int64(1)}
				if kind == "ss" {
					values = append([]driver.Value{"127.0.0.1"}, values...)
				}
				mock.ExpectQuery(regexp.QuoteMeta(userVisitReadTestSQL(kind))).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows(kind, values))
				source, params := userVisitReadTestParams(kind, text("7"), text("8"), text("127.0.0.1"))
				if data, err := connection.QueryWAPUserVisit(context.Background(), 1, source, params); data != nil || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("unwitnessed source SMALLDATETIME storage was accepted", data, err)
				}
			})
		}
	}
}

func TestWAPNativeUserVisitSavedProvidersContextsAndUnknownUnit(t *testing.T) {
	text := legacy.TextFromString
	a, mockA := userVisitReadTestConnection(t)
	b, mockB := userVisitReadTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	a.Users.DB, b.Users.DB = decoy.CommandDB, decoy.CommandDB
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		if name.String() == "A" {
			return a, nil
		}
		return b, nil
	}}
	bllA, err := runtime.NewUserBLL(text("A"))
	if err != nil {
		t.Fatal(err)
	}
	bllB, err := runtime.NewUserBLL(text("B"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("saved user lookup re-resolved current provider")
		return nil, nil
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := bllA.IsLogin(canceled, text("bad-number"), nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled request reached ID coercion or lost its own context", err)
	}
	mockB.ExpectQuery(regexp.QuoteMeta(userVisitReadTestSQL("n"))).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows("n", []driver.Value{"2026-10-31 12:00:00", int64(42)}))
	if value, err := bllB.UserActionTime(context.Background(), text("7"), text("8"), nil, text("n")); value != 42 || err != nil {
		t.Fatal("A cancellation poisoned B context/provider", value, err)
	}
	mockA.ExpectQuery(regexp.QuoteMeta(wapUserIsLoginSQL)).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows("login", []driver.Value{"127.0.0.1", int64(99)}))
	if value, err := bllA.IsLogin(context.Background(), text("7"), text("8"), text("127.0.0.1")); !value || err != nil {
		t.Fatal("later lookup refreshed provider or reused canceled context", value, err)
	}
	for _, unit := range []legacy.Text{nil, {}, text("N"), text("SS"), text("ss\x00")} {
		if value, err := bllA.UserActionTime(canceled, text("bad-number"), nil, nil, unit); value != 0 || err != nil {
			t.Fatal("unknown unit queried, coerced IDs or opened saved pool", value, err)
		}
	}
	withoutPool := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{}}}
	if value, err := withoutPool.UserActionTime(context.Background(), nil, nil, nil, text("unknown")); value != 0 || err != nil {
		t.Fatal("unknown unit required a DB", value, err)
	}
}
