package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func smsRegTestBLL(t *testing.T) (*WAPSMSRegBLL, sqlmock.Sqlmock) {
	t.Helper()
	c, mock := userVisitReadTestConnection(t)
	return &WAPSMSRegBLL{ctx: context.Background(), connection: c}, mock
}

func smsRegCapturedDDL(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/captured_wap_sms_reg_mysql_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "wap_sms_reg\t") {
		t.Fatal("captured table identity differs")
	}
	return strings.TrimSuffix(strings.TrimPrefix(text, "wap_sms_reg\t"), "\n")
}

func smsRegTestModel() *auth.WAPSMSRegModel {
	return &auth.WAPSMSRegModel{ID: 19, SiteID: 1000, MyOrder: legacy.TextFromString("raw'\x00order"), MyOrderID: 23, CheckCode: legacy.TextFromString("code"), IsClose: -2, Remark: legacy.TextFromString(" raw<>\U0001f600 "), FirstName: nil, HangBiaoShi: 9}
}

func expectSMSRegGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(smsRegSessionQuery)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536, 1, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_sms_reg`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_sms_reg", smsRegCapturedDDL(t)))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT INSERT, UPDATE, TRIGGER ON `kelin`.`wap_sms_reg` TO `kelin`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_sms_reg'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func TestWAPSMSRegSavedProviderAndIndependentStatic(t *testing.T) {
	first, firstMock := userVisitReadTestConnection(t)
	second, secondMock := userVisitReadTestConnection(t)
	var r *WAPBLLRuntime
	failure := errors.New("saved SMS provider failed")
	r = &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if !reflect.DeepEqual(r.LastSMSRegInstance(), instance) {
			t.Fatal("static assignment after DAL construction")
		}
		if instance.String() == "first" {
			return first, nil
		}
		if instance.String() == "second" {
			return second, nil
		}
		return nil, failure
	}}
	user, message, siteType := legacy.TextFromString("user"), legacy.TextFromString("message"), legacy.TextFromString("category")
	r.last.Store(&user)
	r.messageLast.Store(&message)
	r.siteTypeLast.Store(&siteType)
	a, err := r.NewSMSRegBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.NewSMSRegBLL(context.Background(), legacy.TextFromString("second"))
	if err != nil || a.connection != first || b.connection != second {
		t.Fatal("saved connections replaced", err)
	}
	for _, item := range []struct {
		b    *WAPSMSRegBLL
		mock sqlmock.Sqlmock
	}{{a, firstMock}, {b, secondMock}} {
		item.mock.ExpectQuery(regexp.QuoteMeta(smsRegModelQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(smsRegColumns))
		if m, err := item.b.GetModel(legacy.TextFromString("1000")); m != nil || err != nil {
			t.Fatal(m, err)
		}
	}
	if b, err := r.NewSMSRegBLL(context.Background(), nil); b != nil || err != failure || r.LastSMSRegInstance() != nil {
		t.Fatal("failed constructor lost null static assignment", b, err)
	}
	if r.LastInstance().String() != "user" || r.LastPrivateMessageInstance().String() != "message" || r.LastSiteTypeInstance().String() != "category" {
		t.Fatal("SMS static contaminated unrelated BLL")
	}
}

func TestWAPSMSRegTypedSiteStringConversionWitness(t *testing.T) {
	for _, c := range []struct {
		raw   string
		want  int64
		cause error
	}{
		{"", 0, legacy.ErrCLRFormat}, {" ", 0, legacy.ErrCLRFormat}, {"12x", 0, legacy.ErrCLRFormat},
		{"1.0", 0, legacy.ErrCLRFormat}, {"1e2", 0, legacy.ErrCLRFormat}, {"\uff11\uff12", 0, legacy.ErrCLRFormat},
		{"  +0012  ", 12, nil}, {"\t12\r\n", 12, nil},
		{"9223372036854775807", math.MaxInt64, nil}, {"-9223372036854775808", math.MinInt64, nil},
		{"9223372036854775808", 0, legacy.ErrCLROverflow}, {"-9223372036854775809", 0, legacy.ErrCLROverflow},
	} {
		v, err := smsRegSiteParameter(legacy.TextFromString(c.raw))
		if c.cause == nil {
			if err != nil || v != c.want {
				t.Fatal(c.raw, v, err)
			}
		} else if !errors.Is(err, c.cause) {
			t.Fatal(c.raw, err)
		}
	}
	if v, err := smsRegSiteParameter(nil); v != nil || err != nil {
		t.Fatal(v, err)
	}
}

func TestWAPSMSRegReadNineColumnsAndDBNullDefaults(t *testing.T) {
	b, mock := smsRegTestBLL(t)
	mock.ExpectQuery(regexp.QuoteMeta(smsRegModelQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(smsRegColumns).AddRow(math.MaxInt64, 1000, nil, math.MinInt64, nil, nil, nil, "", nil))
	m, err := b.GetModel(legacy.TextFromString("+01000"))
	if err != nil || m.ID != math.MaxInt64 || m.SiteID != 1000 || m.MyOrderID != math.MinInt64 || m.IsClose != 0 || m.HangBiaoShi != 0 || m.MyOrder == nil || m.CheckCode == nil || m.Remark == nil || m.FirstName != nil {
		t.Fatal("nine original defaults/mapping changed", m, err)
	}
	b, mock = smsRegTestBLL(t)
	mock.ExpectQuery(regexp.QuoteMeta(smsRegModelQuery)).WithArgs(nil).WillReturnRows(sqlmock.NewRows(smsRegColumns))
	if m, err := b.GetModel(nil); m != nil || err != nil {
		t.Fatal(m, err)
	}
}

func TestWAPSMSRegOpenOrderTimeoutAndNilModel(t *testing.T) {
	opens, queries := 0, 0
	failure := errors.New("controlled Open failed")
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, found := ctx.Deadline(); found {
			t.Fatal("timeout installed before Open")
		}
		return nil, failure
	})
	b := &WAPSMSRegBLL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: pool}}
	if _, err := b.GetModel(legacy.TextFromString("")); err != failure || opens != 1 {
		t.Fatal("parse masked Open", err, opens)
	}
	m := smsRegTestModel()
	m.IsClose = math.MaxInt64
	if _, err := b.Add(m); err != failure || opens != 2 {
		t.Fatal("Int coercion masked Open", err, opens)
	}
	if err := b.Update(nil); !errors.Is(err, legacy.ErrCLRNullString) || opens != 2 {
		t.Fatal("nil getter ran after Open", err, opens)
	}
	pool = orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		if _, found := ctx.Deadline(); found {
			t.Fatal("timeout installed before Open")
		}
		return &replyCommandProbeConn{t: t, query: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
			queries++
			assertReplyCommandTimeout(t, ctx)
			if q != smsRegModelQuery || args[0].Value != int64(12) {
				t.Fatal(q, args)
			}
			return &replyCommandProbeRows{columns: smsRegColumns}, nil
		}}, nil
	})
	b.connection = &WAPBLLConnection{CommandDB: pool}
	if _, err := b.GetModel(legacy.TextFromString("12")); err != nil || queries != 1 {
		t.Fatal(err, queries)
	}
}

func TestWAPSMSRegFullTypedUpdateAndParameterOrder(t *testing.T) {
	m := smsRegTestModel()
	values, err := snapshotSMSRegParameters(m, true)
	if err != nil || values[0] != int64(19) || values[1] != int64(1000) || !reflect.DeepEqual(values[2], m.MyOrder) {
		t.Fatal(values, err)
	}
	p, err := planSMSRegMutation(values, true)
	if err != nil || p.query != smsRegUpdateQuery || p.args[8] != int64(19) || p.args[6] != nil || p.args[4] != int64(-2) {
		t.Fatal(p, err)
	}
	b, mock := smsRegTestBLL(t)
	expectSMSRegGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(smsRegUpdateQuery)).WithArgs(int64(1000), m.MyOrder.String(), int64(23), "code", int64(-2), m.Remark.String(), nil, int64(9), int64(19)).WillReturnResult(sqlmock.NewErrorResult(errors.New("RowsAffected must not be read")))
	if err := b.Update(m); err != nil {
		t.Fatal(err)
	}
	b, mock = smsRegTestBLL(t)
	expectSMSRegGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(smsRegUpdateQuery)).WillReturnResult(sqlmock.NewResult(0, 0))
	if err := b.Update(m); err != nil {
		t.Fatal("zero-row void update became failure", err)
	}
}

func TestWAPSMSRegInsertIdentityConversionAfterCommit(t *testing.T) {
	for _, scenario := range []string{"success", "overflow", "identity-query", "null-object", "dbnull", "insert-failure"} {
		t.Run(scenario, func(t *testing.T) {
			b, mock := smsRegTestBLL(t)
			expectSMSRegGuard(t, mock)
			exec := mock.ExpectExec(regexp.QuoteMeta(smsRegInsertQuery)).WithArgs(int64(1000), "raw'\x00order", int64(23), "code", int64(-2), " raw<>\U0001f600 ", nil, int64(9))
			failure := errors.New("identity query failed after committed INSERT")
			var want error
			var identity int32 = 17
			if scenario == "insert-failure" {
				exec.WillReturnError(&mysql.MySQLError{Number: 1406, Message: "controlled truncation"})
				want = ErrWAPSMSRegStoragePending
			} else {
				exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("pooled LastInsertId/RowsAffected forbidden")))
				q := mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()"))
				switch scenario {
				case "success":
					q.WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(17))
				case "overflow":
					q.WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(int64(math.MaxInt32) + 1))
					want = legacy.ErrCLROverflow
				case "identity-query":
					q.WillReturnError(failure)
					want = failure
				case "null-object":
					q.WillReturnRows(sqlmock.NewRows([]string{"identity"}))
					identity = 1
				case "dbnull":
					q.WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(nil))
					want = ErrWAPSMSRegStoragePending
				}
			}
			n, err := b.Add(smsRegTestModel())
			if want != nil {
				if !errors.Is(err, want) {
					t.Fatal(n, err, want)
				}
			} else if err != nil || n != identity {
				t.Fatal(n, err, identity)
			}
		})
	}
}

func TestWAPSMSRegTypedInt32AndStorageBoundaries(t *testing.T) {
	for _, name := range []string{"isClose", "HangBiaoShi"} {
		for _, n := range []int64{math.MinInt32, math.MaxInt32, math.MinInt32 - 1, math.MaxInt32 + 1} {
			m := smsRegTestModel()
			if err := m.Set(name, n); err != nil {
				t.Fatal(err)
			}
			values, _ := snapshotSMSRegParameters(m, false)
			_, err := planSMSRegMutation(values, false)
			if n < math.MinInt32 || n > math.MaxInt32 {
				var p *WAPBLLParameterError
				if !errors.Is(err, legacy.ErrCLROverflow) || !errors.As(err, &p) || p.Parameter != "@"+name {
					t.Fatal(name, n, err)
				}
			} else if err != nil {
				t.Fatal(name, n, err)
			}
		}
	}
	for _, name := range []string{"myorder", "checkCode", "remark", "firstname"} {
		limit := map[string]int{"myorder": 50, "checkCode": 20, "remark": 200, "firstname": 10}[name]
		for _, raw := range []legacy.Text{legacy.TextFromString(strings.Repeat("x", limit)), legacy.TextFromString(strings.Repeat("x", limit+1)), {0xd800}} {
			m := smsRegTestModel()
			if err := m.Set(name, raw); err != nil {
				t.Fatal(err)
			}
			values, _ := snapshotSMSRegParameters(m, false)
			_, err := planSMSRegMutation(values, false)
			if len(raw) > limit || !replyAddWellFormed(raw) {
				if !errors.Is(err, ErrWAPSMSRegStoragePending) {
					t.Fatal(name, raw, err)
				}
			} else if err != nil {
				t.Fatal(name, err)
			}
		}
	}
	m := smsRegTestModel()
	m.MyOrder = nil
	m.IsClose = math.MaxInt64
	values, _ := snapshotSMSRegParameters(m, false)
	if _, err := planSMSRegMutation(values, false); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("SQL null constraint preceded provider Int overflow", err)
	}
}

func TestWAPSMSRegFullCapturedDDLGuard(t *testing.T) {
	ddl := smsRegCapturedDDL(t)
	if !smsRegDDLProven(ddl) || !smsRegDDLProven(strings.Replace(ddl, "AUTO_INCREMENT=2", "AUTO_INCREMENT=2147483648", 1)) || !smsRegDDLProven(strings.Replace(ddl, " AUTO_INCREMENT=2", "", 1)) {
		t.Fatal("captured DDL/allocator did not match")
	}
	for _, altered := range []string{
		strings.Replace(ddl, "KEY `PK_sms_siteid`", "UNIQUE KEY `PK_sms_siteid`", 1),
		strings.Replace(ddl, "varchar(200)", "varchar(201)", 1),
		strings.Replace(ddl, "`firstName`", "`firstname`", 1),
		strings.Replace(ddl, "DEFAULT '0'", "DEFAULT '1'", 1),
		strings.Replace(ddl, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1),
		strings.Replace(ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1),
	} {
		if smsRegDDLProven(altered) {
			t.Fatal("unwitnessed schema admitted", altered)
		}
	}
}

func TestWAPSMSRegReadFailurePropagation(t *testing.T) {
	for _, scenario := range []string{"query", "projection", "numeric", "row", "close"} {
		t.Run(scenario, func(t *testing.T) {
			b, mock := smsRegTestBLL(t)
			failure := errors.New("controlled SMS read failure")
			q := mock.ExpectQuery(regexp.QuoteMeta(smsRegModelQuery)).WithArgs(int64(1000))
			rows := sqlmock.NewRows(smsRegColumns).AddRow(1, 1000, "", 0, "", 0, "", nil, 0)
			want := failure
			switch scenario {
			case "query":
				q.WillReturnError(failure)
			case "projection":
				q.WillReturnRows(sqlmock.NewRows([]string{"id"}))
				want = ErrWAPSMSRegStoragePending
			case "numeric":
				q.WillReturnRows(sqlmock.NewRows(smsRegColumns).AddRow("12x", 1000, "", 0, "", 0, "", nil, 0))
				want = legacy.ErrCLRFormat
			case "row":
				q.WillReturnRows(rows.RowError(0, failure))
			case "close":
				q.WillReturnRows(rows.CloseError(failure))
			}
			m, err := b.GetModel(legacy.TextFromString("1000"))
			if m != nil || err == nil || (want != nil && !errors.Is(err, want)) {
				t.Fatal(m, err, want)
			}
		})
	}
}

func TestWAPSMSRegSessionAndTriggerGuardsPreventWrites(t *testing.T) {
	for _, scenario := range []string{"mode", "auto", "client", "connection", "results", "roles", "increment", "offset", "packet", "ddl", "visibility", "trigger"} {
		t.Run(scenario, func(t *testing.T) {
			b, mock := smsRegTestBLL(t)
			profile := []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(65536), int64(1), int64(1)}
			fields := map[string]int{"mode": 0, "auto": 2, "client": 3, "connection": 4, "results": 5, "roles": 7, "packet": 8, "increment": 9, "offset": 10}
			if i, found := fields[scenario]; found {
				if _, number := profile[i].(int64); number {
					profile[i] = int64(0)
				} else {
					profile[i] = "unwitnessed"
				}
			}
			mock.ExpectQuery(regexp.QuoteMeta(smsRegSessionQuery)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow(profile...))
			if scenario == "ddl" || scenario == "visibility" || scenario == "trigger" {
				ddl := smsRegCapturedDDL(t)
				if scenario == "ddl" {
					ddl = strings.Replace(ddl, "KEY `PK_sms_siteid`", "UNIQUE KEY `PK_sms_siteid`", 1)
				}
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_sms_reg`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_sms_reg", ddl))
				if scenario != "ddl" {
					grant := "GRANT UPDATE ON `kelin`.`wap_sms_reg` TO `kelin`@`localhost`"
					if scenario == "trigger" {
						grant = "GRANT UPDATE, TRIGGER ON `kelin`.`wap_sms_reg` TO `kelin`@`localhost`"
					}
					mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant))
					if scenario == "trigger" {
						mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_sms_reg'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
					}
				}
			}
			if _, err := b.Add(smsRegTestModel()); !errors.Is(err, ErrWAPSMSRegStoragePending) {
				t.Fatal("unsupported session/schema/trigger admitted", err)
			}
		})
	}
}

func TestWAPSMSRegInsertAndIdentityUseOneDriverSession(t *testing.T) {
	opens, writes, scalar := 0, 0, 0
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, found := ctx.Deadline(); found {
			t.Fatal("command timeout before Open")
		}
		return &replyCommandProbeConn{t: t, query: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
			assertReplyCommandTimeout(t, ctx)
			var columns []string
			var row []driver.Value
			switch q {
			case smsRegSessionQuery:
				columns = []string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}
				row = []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(65536), int64(1), int64(1)}
			case "SHOW CREATE TABLE `wap_sms_reg`":
				columns = []string{"table", "ddl"}
				row = []driver.Value{"wap_sms_reg", smsRegCapturedDDL(t)}
			case "SHOW GRANTS":
				columns = []string{"grant"}
				row = []driver.Value{"GRANT INSERT, UPDATE, TRIGGER ON `kelin`.`wap_sms_reg` TO `kelin`@`localhost`"}
			case "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_sms_reg'":
				columns = []string{"count"}
				row = []driver.Value{int64(0)}
			case "SELECT LAST_INSERT_ID()":
				if writes != 1 || opens != 1 {
					t.Fatal("identity before INSERT or on second session", writes, opens)
				}
				scalar++
				columns = []string{"identity"}
				row = []driver.Value{int64(math.MaxInt32) + 1}
			default:
				t.Fatal("extra SMS query", q, args)
			}
			return &replyCommandProbeRows{columns: columns, values: [][]driver.Value{row}}, nil
		}, exec: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
			assertReplyCommandTimeout(t, ctx)
			if q != smsRegInsertQuery || len(args) != 8 {
				t.Fatal(q, args)
			}
			writes++
			return driver.RowsAffected(1), nil
		}}, nil
	})
	b := &WAPSMSRegBLL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: pool}}
	if _, err := b.Add(smsRegTestModel()); !errors.Is(err, legacy.ErrCLROverflow) || opens != 1 || writes != 1 || scalar != 1 {
		t.Fatal("overflow did not retain prior committed command", err, opens, writes, scalar)
	}
}
