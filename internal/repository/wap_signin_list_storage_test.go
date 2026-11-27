package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const signinStorageTestPageSQL = "exec UP_GetRecordByPageOrder @tblName,@fldName,@OrderfldName,@StatfldName,@TotalCount,@PageSize,@PageIndex,@IsReCount,@OrderType,@strWhere"

func signinStorageTestParameters(table string, total, size, page int64, direction int32) []*auth.WAPSigninListParameter {
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	order := "id"
	if table == "wap_qiandao_total" {
		order = "Total"
	}
	values := []any{legacy.TextFromString(table), legacy.TextFromString("*"), legacy.TextFromString(order), legacy.Text{}, &auth.WAPCountInt64{Value: total}, &auth.WAPCountInt64{Value: size}, &auth.WAPCountInt64{Value: page}, &auth.WAPCounterInt32{}, &auth.WAPCounterInt32{Value: direction}, legacy.TextFromString(" siteid=1000")}
	params := make([]*auth.WAPSigninListParameter, 10)
	for i := range params {
		params[i] = &auth.WAPSigninListParameter{Name: legacy.TextFromString(names[i]), Type: types[i], Value: values[i]}
	}
	return params
}

func TestWAPSigninStorageDirect(t *testing.T) {
	for _, table := range []string{"wap_qiandao", "wap_qiandao_total"} {
		for _, state := range []string{"count-site", "count-empty", "list-no-top", "list-positive", "list-no-order"} {
			t.Run(table+"-"+state, func(t *testing.T) {
				scalar := strings.HasPrefix(state, "count")
				source := "select count(*) FROM " + table + " where siteid=1000"
				if state == "count-empty" {
					source = "select count(*) FROM " + table + " "
				}
				order := "id"
				if table == "wap_qiandao_total" {
					order = "Total"
				}
				if !scalar {
					source = "select  *  FROM " + table + " where siteid=1000 order by " + order + " desc"
				}
				if state == "list-positive" {
					source = strings.Replace(source, "select  * ", "select  top 5 * ", 1)
				}
				if state == "list-no-order" {
					source = strings.Split(source, " order by ")[0]
				}
				plan, err := planWAPSigninDirect(legacy.TextFromString(source), scalar)
				if err != nil || plan.table != table {
					t.Fatal("direct/count profile rejected", err)
				}
				wantArgs := []any{"1000"}
				if state == "count-empty" {
					wantArgs = nil
				}
				if state == "list-positive" {
					wantArgs = append(wantArgs, int64(5))
				}
				if !reflect.DeepEqual(plan.args, wantArgs) {
					t.Fatal("direct/count arguments differ", plan.args)
				}
				if scalar {
					want := "SELECT COUNT(*) FROM `" + table + "`"
					if state != "count-empty" {
						want += " WHERE `siteid`=CAST(? AS DECIMAL(38,0))"
					}
					if plan.query != want || plan.columns != nil {
						t.Fatal("count uses wrong projection/List/tie")
					}
				} else {
					key := "`ID`"
					if table == "wap_qiandao_total" {
						key = "`Total`"
					}
					wantOrders := 1
					if state == "list-no-order" {
						wantOrders = 0
					}
					if len(plan.columns) != 6 || strings.Count(plan.query, "ORDER BY") != wantOrders || strings.Contains(plan.query, "ORDER BY "+key+" DESC,") || strings.Contains(plan.query, "COUNT(") {
						t.Fatal("direct borrowed procedure secondary or lost complete projection", plan.query)
					}
					if state == "list-positive" && !strings.HasSuffix(plan.query, "LIMIT ?") {
						t.Fatal("TOP lost")
					}
				}
			})
		}
	}
}

func TestWAPSigninStorageDay(t *testing.T) {
	for _, scalar := range []bool{false, true} {
		t.Run(strconv.FormatBool(scalar), func(t *testing.T) {
			prefix := "select top 3 *"
			if scalar {
				prefix = "select count(*)"
			}
			source := prefix + " FROM wap_qiandao where siteid=1000 and year(date)= 2026  and month(date)= 11 and day(date)= 12"
			if !scalar {
				source += " order by id asc"
			}
			plan, err := planWAPSigninDirect(legacy.TextFromString(source), scalar)
			wantArgs := []any{"1000", "2026", "11", "12"}
			if !scalar {
				wantArgs = append(wantArgs, int64(3))
			}
			if err != nil || !reflect.DeepEqual(plan.args, wantArgs) || !strings.Contains(plan.query, "YEAR(`date`)=CAST(? AS DECIMAL(38,0)) AND MONTH(`date`)=CAST(? AS DECIMAL(38,0)) AND DAY(`date`)=CAST(? AS DECIMAL(38,0))") || strings.Contains(strings.ToLower(plan.query), "now(") {
				t.Fatal("application day snapshot changed", err, plan)
			}
		})
	}
}

func TestWAPSigninStoragePage(t *testing.T) {
	for _, table := range []string{"wap_qiandao", "wap_qiandao_total"} {
		for _, order := range []string{"caller", "empty", "hangbiaoshi"} {
			for _, direction := range []int32{0, 1, -7} {
				t.Run(table+"-"+order+"-"+strconv.Itoa(int(direction)), func(t *testing.T) {
					params := signinStorageTestParameters(table, 23, 10, 3, direction)
					params[3].Value = legacy.TextFromString("unused original Stat field")
					key := "`ID`"
					if table == "wap_qiandao_total" {
						key = "`Total`"
					}
					if order != "caller" {
						params[2].Value = legacy.Text{}
						key = "`hangbiaoshi`"
						if order == "hangbiaoshi" {
							params[2].Value = legacy.TextFromString(order)
						}
					}
					plan, err := planWAPSigninPage(legacy.TextFromString(signinStorageTestPageSQL), params)
					if err != nil || !reflect.DeepEqual(plan.args, []any{"1000", int32(30), int32(3)}) || len(plan.columns) != 6 || strings.Count(plan.query, "LIMIT ?") != 2 || strings.Count(plan.query, "ORDER BY") != 3 || strings.Contains(plan.query, "OFFSET") {
						t.Fatal("original window/projection differs", err, plan)
					}
					forward, reverse := key+" ASC", key+" DESC"
					if direction != 0 && order != "empty" {
						forward, reverse = reverse, forward
					}
					if order == "caller" {
						forward += ",`hangbiaoshi` ASC"
						reverse += ",`hangbiaoshi` DESC"
					}
					if strings.Count(plan.query, "ORDER BY "+forward) != 2 || strings.Count(plan.query, "ORDER BY "+reverse) != 1 || !strings.HasSuffix(plan.query, "ORDER BY "+forward) {
						t.Fatal("procedure primary/secondary order differs", plan.query)
					}
				})
			}
		}
	}
}

func TestWAPSigninStorageParameters(t *testing.T) {
	for slot := 0; slot < 10; slot++ {
		for _, state := range []string{"name", "type", "value", "nil-parameter"} {
			t.Run(strconv.Itoa(slot)+"-"+state, func(t *testing.T) {
				params := signinStorageTestParameters("wap_qiandao", 23, 10, 1, 1)
				switch state {
				case "name":
					params[slot].Name = legacy.TextFromString("@wrong")
				case "type":
					params[slot].Type = 99
				case "value":
					params[slot].Value = struct{}{}
				case "nil-parameter":
					params[slot] = nil
				}
				_, err := planWAPSigninPage(legacy.TextFromString(signinStorageTestPageSQL), params)
				if !errors.Is(err, ErrWAPSigninListStoragePending) {
					t.Fatal("unsupported parameter was normalized", err)
				}
			})
		}
	}
}

func TestWAPSigninStorageCoercion(t *testing.T) {
	for _, slot := range []int{4, 5, 6} {
		for _, state := range []string{"max", "min", "overflow", "underflow", "typed-nil"} {
			t.Run(strconv.Itoa(slot)+"-"+state, func(t *testing.T) {
				params := signinStorageTestParameters("wap_qiandao", 0, 0, 0, 1)
				n := int64(math.MaxInt32)
				if state == "min" {
					n = math.MinInt32
				}
				if state == "overflow" {
					n = math.MaxInt32 + 1
				}
				if state == "underflow" {
					n = math.MinInt32 - 1
				}
				params[slot].Value = &auth.WAPCountInt64{Value: n}
				if state == "typed-nil" {
					params[slot].Value = (*auth.WAPCountInt64)(nil)
				}
				_, err := planWAPSigninPage(legacy.TextFromString(signinStorageTestPageSQL), params)
				if state == "overflow" || state == "underflow" {
					var p *WAPSigninListParameterError
					if !errors.As(err, &p) || p.Parameter != []string{"@TotalCount", "@PageSize", "@PageIndex"}[slot-4] || !errors.Is(err, legacy.ErrCLROverflow) {
						t.Fatal("wrong parameter error slot", err)
					}
				} else if state == "typed-nil" {
					if !errors.Is(err, ErrWAPSigninListStoragePending) {
						t.Fatal("typed nil box accepted", err)
					}
				} else {
					wantCode := 0
					if state == "min" && slot == 4 {
						wantCode = 8115
					}
					if state == "min" && slot == 5 {
						wantCode = 102
					}
					if wantCode == 0 {
						if err != nil {
							t.Fatal("legal SQL Int/profile unexpectedly failed", err)
						}
					} else {
						var e *WAPSigninListSQLError
						if !errors.As(err, &e) || e.Number != wantCode {
							t.Fatal("legal Int failed at wrong window boundary", err)
						}
					}
				}
			})
		}
	}
}

func TestWAPSigninStorageWindow(t *testing.T) {
	for _, tc := range []struct {
		name              string
		total, size, page int32
		first, last       int32
		code              int
	}{
		{"first", 23, 10, 1, 10, 10, 0}, {"second", 23, 10, 2, 20, 10, 0}, {"last", 23, 10, 3, 30, 3, 0}, {"stale-total", 25, 10, 3, 30, 5, 0}, {"zero", 0, 0, 0, 0, 0, 0}, {"zero-first", 0, 10, 0, 0, 10, 0},
		{"mul-overflow", 1, math.MaxInt32, 2, 0, 0, 8115}, {"delta-overflow", math.MinInt32, 0, 0, 0, 0, 8115}, {"last-overflow", -1, math.MinInt32, 0, 0, 0, 8115}, {"negative-first", 0, -1, 1, 0, 0, 102}, {"negative-last", 0, 1, 2, 0, 0, 102},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, last, err := signinListWindow(tc.total, tc.size, tc.page)
			if tc.code == 0 {
				if err != nil || first != tc.first || last != tc.last {
					t.Fatal("caller-total window changed", first, last, err)
				}
			} else {
				var e *WAPSigninListSQLError
				if !errors.As(err, &e) || e.Number != tc.code {
					t.Fatal("SQL window error changed", err)
				}
			}
		})
	}
}

func TestWAPSigninStorageCell(t *testing.T) {
	for _, tc := range []struct {
		name, column, value string
		valid               bool
		want                any
		pending             bool
	}{
		{"int64-max", "ID", "9223372036854775807", true, &auth.WAPCountInt64{Value: math.MaxInt64}, false}, {"int64-min", "userid", "-9223372036854775808", true, &auth.WAPCountInt64{Value: math.MinInt64}, false},
		{"int32-max", "hangbiaoshi", "2147483647", true, &auth.WAPCounterInt32{Value: math.MaxInt32}, false}, {"int32-min", "hangbiaoshi", "-2147483648", true, &auth.WAPCounterInt32{Value: math.MinInt32}, false},
		{"int32-overflow", "hangbiaoshi", "2147483648", true, nil, true}, {"bad-number", "Total", "01", true, nil, true}, {"unknown", "other", "1", true, nil, true},
		{"text", "content", "raw <>&", true, &auth.WAPCountString{Value: legacy.TextFromString("raw <>&")}, false}, {"empty", "content", "", true, &auth.WAPCountString{Value: legacy.Text{}}, false}, {"dbnull", "content", "", false, &auth.WAPCountDBNull{}, false}, {"invalid-utf8", "content", string([]byte{0xff}), true, nil, true},
		{"date0", "date", "2026-11-12 13:14:15.000", true, &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: 639300860550000000}}, false},
		{"date3", "date", "2026-11-12 13:14:15.003", true, &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: 639300860550030000}}, false},
		{"date7", "LastSigninTime", "2026-11-12 13:14:15.007", true, &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: 639300860550070000}}, false},
		{"date4", "date", "2026-11-12 13:14:15.004", true, nil, true}, {"bad-date", "date", "bad", true, nil, true}, {"microseconds", "date", "2026-11-12 13:14:15.003001", true, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := signinListCell(tc.column, sql.NullString{String: tc.value, Valid: tc.valid})
			if tc.pending {
				if got != nil || !errors.Is(err, ErrWAPSigninListStoragePending) {
					t.Fatal("cell outside witnessed type domain succeeded", err)
				}
			} else if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatal("boxed cell differs", got, tc.want, err)
			}
		})
	}
}

type signinStorageTestDriver struct {
	openErr, queryErr     error
	openN, queryN, closeN int
	columns               []string
	rows                  [][]driver.Value
	sql                   string
	args                  []driver.NamedValue
}
type signinStorageTestConn struct{ d *signinStorageTestDriver }
type signinStorageTestRows struct {
	d     *signinStorageTestDriver
	index int
}

var signinStorageTestDriverN atomic.Uint64

func (d *signinStorageTestDriver) Open(string) (driver.Conn, error) {
	d.openN++
	if d.openErr != nil {
		return nil, d.openErr
	}
	return &signinStorageTestConn{d}, nil
}
func (c *signinStorageTestConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected Prepare")
}
func (c *signinStorageTestConn) Close() error { c.d.closeN++; return nil }
func (c *signinStorageTestConn) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}
func (c *signinStorageTestConn) QueryContext(_ context.Context, sql string, args []driver.NamedValue) (driver.Rows, error) {
	c.d.queryN++
	c.d.sql = sql
	c.d.args = slices.Clone(args)
	if c.d.queryErr != nil {
		return nil, c.d.queryErr
	}
	return &signinStorageTestRows{d: c.d}, nil
}
func (r *signinStorageTestRows) Columns() []string { return slices.Clone(r.d.columns) }
func (r *signinStorageTestRows) Close() error      { return nil }
func (r *signinStorageTestRows) Next(values []driver.Value) error {
	if r.index == len(r.d.rows) {
		return io.EOF
	}
	copy(values, r.d.rows[r.index])
	r.index++
	return nil
}
func signinStorageTestDB(t *testing.T, d *signinStorageTestDriver) *sql.DB {
	t.Helper()
	name := "signin-storage-test-" + strconv.FormatUint(signinStorageTestDriverN.Add(1), 10)
	sql.Register(name, d)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	})
	return db
}

func TestWAPSigninStorageConnection(t *testing.T) {
	for _, state := range []string{"open-list", "open-scalar", "query-list", "query-scalar", "type-list", "type-scalar", "zero-scalar", "three-scalar", "overflow-scalar", "projection", "tie", "nullable-order", "empty-dataset", "full-dataset", "unknown-column", "missing-table"} {
		t.Run(state, func(t *testing.T) {
			marker := errors.New("owned driver marker")
			d := &signinStorageTestDriver{columns: []string{"count"}, rows: [][]driver.Value{{int64(3)}}}
			if strings.HasPrefix(state, "open") {
				d.openErr = marker
			}
			if strings.HasPrefix(state, "query") {
				d.queryErr = marker
			}
			if state == "unknown-column" {
				d.queryErr = &mysql.MySQLError{Number: 1054}
			}
			if state == "missing-table" {
				d.queryErr = &mysql.MySQLError{Number: 1146}
			}
			c := &WAPBLLConnection{CommandDB: signinStorageTestDB(t, d)}
			scalar := strings.HasSuffix(state, "scalar")
			typ := int32(1)
			if strings.HasPrefix(state, "type") {
				typ = 2
			}
			if state == "zero-scalar" {
				d.rows = [][]driver.Value{{int64(0)}}
			}
			if state == "overflow-scalar" {
				d.rows = [][]driver.Value{{int64(2147483648)}}
			}
			var value any
			var err error
			if scalar {
				source := legacy.TextFromString("select count(*) FROM wap_qiandao where siteid=1000")
				if state == "open-scalar" {
					source = legacy.TextFromString("bad command")
				}
				value, err = c.ScalarWAPSignin(context.Background(), typ, source)
			} else {
				d.columns = []string{"ID", "userid", "content", "date", "siteid", "hangbiaoshi"}
				d.rows = [][]driver.Value{{int64(1), int64(99), "raw", "2026-11-12 13:14:15.003", int64(1000), int64(7)}}
				if state == "projection" {
					d.columns[0] = "wrong"
				}
				if state == "tie" {
					d.rows = append(d.rows, slices.Clone(d.rows[0]))
				}
				if state == "nullable-order" {
					d.rows[0][5] = nil
				}
				if state == "empty-dataset" {
					d.rows = nil
				}
				params := signinStorageTestParameters("wap_qiandao", 23, 10, 1, 1)
				if state == "open-list" {
					params[4].Value = &auth.WAPCountInt64{Value: math.MaxInt64}
				}
				value, err = c.QueryWAPSigninList(context.Background(), typ, legacy.TextFromString(signinStorageTestPageSQL), params)
			}
			if strings.HasPrefix(state, "open") {
				if err != marker || d.openN != 1 || d.queryN != 0 {
					t.Fatal("Open failure lost precedence", err)
				}
				return
			}
			leaseCtx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			lease, leaseErr := c.CommandDB.Conn(leaseCtx)
			cancel()
			if leaseErr != nil {
				t.Fatal("adapter did not release its physical connection lease", leaseErr)
			}
			if err := lease.Close(); err != nil {
				t.Fatal(err)
			}
			if state == "unknown-column" {
				var e *WAPSigninListSQLError
				if !errors.As(err, &e) || e.Number != 207 {
					t.Fatal("SQL column diagnostic changed", err)
				}
				return
			}
			if state == "missing-table" {
				if !errors.Is(err, ErrWAPSigninListStoragePending) {
					t.Fatal("missing imported table silently succeeded", err)
				}
				return
			}
			if strings.HasPrefix(state, "query") {
				if err != marker || d.queryN != 1 {
					t.Fatal("query error became fallback", err)
				}
				return
			}
			if strings.HasPrefix(state, "type") || state == "projection" {
				wantQueries := 1
				if strings.HasPrefix(state, "type") {
					wantQueries = 0
				}
				if !errors.Is(err, ErrWAPSigninListStoragePending) || d.openN != 1 || d.queryN != wantQueries {
					t.Fatal("unsupported provider/projection/order succeeded", err)
				}
				return
			}
			if state == "overflow-scalar" {
				var e *WAPSigninListSQLError
				if !errors.As(err, &e) || e.Number != 8115 {
					t.Fatal("count Int32 SQL overflow lost", err)
				}
				return
			}
			if err != nil || d.openN != 1 || d.queryN != 1 {
				t.Fatal("physical connection/query path failed", err)
			}
			if scalar {
				want := int32(3)
				if state == "zero-scalar" {
					want = 0
				}
				box, ok := value.(*auth.WAPCounterInt32)
				if !ok || box.Value != want {
					t.Fatal("scalar not boxed Int32", value)
				}
				return
			}
			data := value.(*auth.WAPCounterDataset)
			if len(data.Tables.Values) != 1 {
				t.Fatal("dataset table count")
			}
			rows := data.Tables.Values[0].Rows.Values
			if state == "empty-dataset" {
				if len(rows) != 0 {
					t.Fatal("empty result invented rows")
				}
				return
			}
			wantRows := 1
			if state == "tie" {
				wantRows = 2
			}
			if len(rows) != wantRows || len(rows[0].Cells) != 6 || !reflect.DeepEqual(rows[0].Cells["ID"], &auth.WAPCountInt64{Value: 1}) || !reflect.DeepEqual(rows[0].Cells["date"], &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: 639300860550030000}}) {
				t.Fatal("result mapping differs")
			}
			if state == "nullable-order" {
				if _, ok := rows[0].Cells["hangbiaoshi"].(*auth.WAPCountDBNull); !ok {
					t.Fatal("nullable sort key did not reach dataset as DBNull")
				}
			}
		})
	}
}

type signinStorageTestEnumerator struct {
	rows  []*auth.WAPCounterRow
	index int
}

func (e *signinStorageTestEnumerator) MoveNext() (bool, error) {
	e.index++
	return e.index < len(e.rows), nil
}
func (e *signinStorageTestEnumerator) Current() (any, error) { return e.rows[e.index], nil }

func TestWAPSigninStorageNullMapper(t *testing.T) {
	for _, method := range []string{"hot", "vo2"} {
		t.Run(method, func(t *testing.T) {
			d := &signinStorageTestDriver{columns: []string{"ID", "userid", "Total", "LastSigninTime", "siteid", "hangbiaoshi"}, rows: [][]driver.Value{{int64(1), int64(99), nil, "2026-11-12 13:14:15.003", int64(1000), nil}}}
			connection := &WAPBLLConnection{CommandDB: signinStorageTestDB(t, d)}
			bll := &auth.WAPSigninListBLL{DAL: &auth.WAPSigninListDAL{Connection: connection}}
			marker := errors.New("injected mandatory Int64 parser marker")
			parsedEmpty := 0
			var model *auth.WAPSigninModel
			options := auth.WAPSigninListQueryOptions{TrimEmpty: auth.WAPSigninCLR2TrimEmpty, TopText: legacy.FormatCLRMembershipInt64ZhCN, Dataset: auth.WAPSigninListDatasetOptions{
				GetEnumerator: func(rows *auth.WAPCounterRows) (auth.WAPSigninListEnumerator, error) {
					return &signinStorageTestEnumerator{rows: rows.Values, index: -1}, nil
				},
				NewModel: func(created *auth.WAPSigninModel) error { model = created; return nil },
				Formatting: auth.WAPCounterFormatting{Int64Text: legacy.FormatCLRMembershipInt64ZhCN, ParseInt64: func(text legacy.Text) (int64, error) {
					if text != nil && len(text) == 0 {
						parsedEmpty++
						return 0, marker
					}
					return strconv.ParseInt(text.String(), 10, 64)
				}},
			}}
			var err error
			if method == "hot" {
				_, err = bll.GetListHot(context.Background(), 1, legacy.TextFromString("siteid=1000"), legacy.TextFromString("Total desc"), options)
			} else {
				_, err = bll.GetListVo2(context.Background(), 10, 1, legacy.TextFromString(" siteid=1000"), legacy.TextFromString("*"), legacy.TextFromString("Total"), 1, 1, options)
			}
			if err != marker || parsedEmpty != 1 || d.queryN != 1 || model == nil || model.ID != 1 || model.UserID != 99 {
				t.Fatal("DBNull failed before original mandatory mapper stage", err, parsedEmpty, model)
			}
		})
	}
}

func TestWAPSigninStorageTiedMapper(t *testing.T) {
	for _, method := range []string{"hot", "vo2"} {
		t.Run(method, func(t *testing.T) {
			d := &signinStorageTestDriver{columns: []string{"ID", "userid", "Total", "LastSigninTime", "siteid", "hangbiaoshi"}, rows: [][]driver.Value{
				{int64(1), int64(99), int64(5), "2026-11-12 13:14:15.003", int64(1000), int64(7)},
				{int64(2), int64(100), int64(5), "2026-11-12 13:14:15.007", int64(1000), int64(7)},
			}}
			connection := &WAPBLLConnection{CommandDB: signinStorageTestDB(t, d)}
			bll := &auth.WAPSigninListBLL{DAL: &auth.WAPSigninListDAL{Connection: connection}}
			options := auth.WAPSigninListQueryOptions{TrimEmpty: auth.WAPSigninCLR2TrimEmpty, TopText: legacy.FormatCLRMembershipInt64ZhCN, Dataset: auth.WAPSigninListDatasetOptions{
				GetEnumerator: func(rows *auth.WAPCounterRows) (auth.WAPSigninListEnumerator, error) {
					return &signinStorageTestEnumerator{rows: rows.Values, index: -1}, nil
				},
				Formatting: auth.WAPCounterFormatting{Int64Text: legacy.FormatCLRMembershipInt64ZhCN, ParseInt64: func(text legacy.Text) (int64, error) { return strconv.ParseInt(text.String(), 10, 64) },
					DateText: func(legacy.CLRDateTimeValue) (legacy.Text, error) {
						return legacy.TextFromString("2026/11/12 13:14:15"), nil
					}, ParseDate: func(legacy.Text) (legacy.CLRDateTimeValue, error) {
						return legacy.CLRDateTimeValue{Ticks: 639300860550000000}, nil
					}},
			}}
			var models []*auth.WAPSigninModel
			var err error
			if method == "hot" {
				models, err = bll.GetListHot(context.Background(), 2, legacy.TextFromString("siteid=1000"), legacy.TextFromString("Total desc"), options)
			} else {
				models, err = bll.GetListVo2(context.Background(), 10, 1, legacy.TextFromString(" siteid=1000"), legacy.TextFromString("*"), legacy.TextFromString("Total"), 2, 1, options)
			}
			compactSQL := strings.ReplaceAll(strings.ToLower(d.sql), " ", "")
			if err != nil || len(models) != 2 || models[0].ID != 1 || models[1].ID != 2 || d.queryN != 1 || strings.Contains(d.sql, "COUNT(") || strings.Contains(d.sql, "ORDER BY `ID`") || strings.Contains(compactSQL, ",`id`") {
				t.Fatal("ordinary ranking ties rejected or repaired with extra key", err, d.sql)
			}
			for _, model := range models {
				if method == "hot" {
					if model.Total != 5 {
						t.Fatal("hot Total differs")
					}
				} else if model.IDNum != 5 {
					t.Fatal("Vo2 streak differs")
				}
			}
		})
	}
}
