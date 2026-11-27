package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPReplyGuardPending = errors.New("original reply guard dependency is pending")

type WAPReplyGuardEvent struct {
	Stage, Name string
	Args        []any
	Value       any
	Completed   bool
}

type WAPReplyGuardSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (*WAPCounterDataset, error)
	Tables         func(any) (any, error)
	Table          func(any, int32) (any, error)
	Rows           func(any) (any, error)
	Count          func(any) (int32, error)
	Row            func(any, int32) (any, error)
	Cell           func(any, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
	ParseInt64     func(legacy.Text) (int64, error)
	IsNumeric      func(legacy.Text) (bool, error)
	Observe        func(*WAPReplyGuardEvent) error
	AfterOperation func(*WAPReplyGuardEvent) error
}

type WAPCheckIPTimeSteps struct {
	MainBLL        func() (any, error)
	Text           func(string) (legacy.Text, error)
	UserActionTime func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (int64, error)
	Observe        func(*WAPReplyGuardEvent) error
	AfterOperation func(*WAPReplyGuardEvent) error
}

func replyGuardPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPReplyGuardPending, stage)
}

type replyGuardFailure struct{ err error }
type replyGuardRun struct{ p WAPReplyGuardSteps }

func replyGuardRecover(err *error) {
	if v := recover(); v != nil {
		if f, ok := v.(replyGuardFailure); ok {
			*err = f.err
		} else {
			panic(v)
		}
	}
}
func (r replyGuardRun) check(err error) {
	if err != nil {
		panic(replyGuardFailure{err})
	}
}
func (r replyGuardRun) need(ok bool, stage string) {
	if !ok {
		r.check(replyGuardPending(stage))
	}
}
func (r replyGuardRun) reference(v any) {
	if wapNullModelReference(v) {
		r.check(legacy.ErrCLRNullString)
	}
}
func replyGuardOperation[T any](r replyGuardRun, stage, name string, args []any, fn func() (T, error)) T {
	e := &WAPReplyGuardEvent{Stage: stage, Name: name, Args: args}
	if r.p.Observe != nil {
		r.check(r.p.Observe(e))
	}
	v, err := fn()
	r.check(err)
	e.Value, e.Completed = v, true
	if r.p.AfterOperation != nil {
		r.check(r.p.AfterOperation(e))
	}
	return v
}
func (r replyGuardRun) connection() any {
	return replyGuardOperation(r, "connection", "", nil, func() (any, error) {
		r.need(r.p.Connection != nil, "saved WapTool._ConnStr")
		return r.p.Connection()
	})
}
func (r replyGuardRun) query(owner any, sql legacy.Text) *WAPCounterDataset {
	return replyGuardOperation(r, "query", "", []any{owner, sql}, func() (*WAPCounterDataset, error) {
		r.need(r.p.ExecuteDataset != nil, "DbHelperSQL.ExecuteDataset")
		return r.p.ExecuteDataset(owner, 1, sql)
	})
}
func (r replyGuardRun) parse(v legacy.Text) int64 {
	return replyGuardOperation(r, "parse", "", []any{v}, func() (int64, error) {
		if r.p.ParseInt64 != nil {
			return r.p.ParseInt64(v)
		}
		return legacy.ParseCLRInt64ZhCN(v)
	})
}
func (r replyGuardRun) rows(data *WAPCounterDataset) any {
	r.reference(data)
	tables := replyGuardOperation(r, "tables", "", nil, func() (any, error) { r.need(r.p.Tables != nil, "DataSet.Tables"); return r.p.Tables(data) })
	r.reference(tables)
	table := replyGuardOperation(r, "table", "", []any{int32(0)}, func() (any, error) { r.need(r.p.Table != nil, "DataTableCollection[0]"); return r.p.Table(tables, 0) })
	r.reference(table)
	return replyGuardOperation(r, "rows", "", nil, func() (any, error) { r.need(r.p.Rows != nil, "DataTable.Rows"); return r.p.Rows(table) })
}
func (r replyGuardRun) count(data *WAPCounterDataset) int32 {
	rows := r.rows(data)
	r.reference(rows)
	return replyGuardOperation(r, "count", "", nil, func() (int32, error) { r.need(r.p.Count != nil, "DataRowCollection.Count"); return r.p.Count(rows) })
}
func (r replyGuardRun) text(data *WAPCounterDataset, name string) legacy.Text {
	rows := r.rows(data)
	r.reference(rows)
	row := replyGuardOperation(r, "row", "", []any{int32(0)}, func() (any, error) { r.need(r.p.Row != nil, "DataRowCollection[0]"); return r.p.Row(rows, 0) })
	r.reference(row)
	cell := replyGuardOperation(r, "cell", name, nil, func() (any, error) {
		r.need(r.p.Cell != nil, "DataRow[column]")
		return r.p.Cell(row, legacy.TextFromString(name))
	})
	r.reference(cell)
	return replyGuardOperation(r, "to-string", "", nil, func() (legacy.Text, error) { r.need(r.p.ToString != nil, "Object.ToString"); return r.p.ToString(cell) })
}

// The exact "0" bypass precedes _ConnStr capture and both parses. SQL GETDATE,
// not the page clock, decides date-boundary membership including future rows.
func IsWAPHasReplyToday(site, user, book legacy.Text, p WAPReplyGuardSteps) (result bool, err error) {
	defer replyGuardRecover(&err)
	if textEqual(user, "0") {
		return false, nil
	}
	r := replyGuardRun{p}
	owner := r.connection()
	u := r.parse(user)
	b := r.parse(book)
	sql := concatWAPGateText(legacy.TextFromString("select top 1 id from [wap_bbsre]  where (DATEDIFF(dd, redate, GETDATE()) < 1) and devid='"), site, legacy.TextFromString("' and userid="), legacy.TextFromString(strconv.FormatInt(u, 10)), legacy.TextFromString(" and bookid="), legacy.TextFromString(strconv.FormatInt(b, 10)))
	data := r.query(owner, sql)
	return data != nil && r.count(data) > 0, nil
}

// Raw userid is deliberately not parsed. Numeric(n) precedes Parse(n) and
// Parse(count); malformed count is never reached for absent/nonnumeric data.
func CheckWAPUserBBSCount(site, user, count, stype legacy.Text, p WAPReplyGuardSteps) (result bool, err error) {
	defer replyGuardRecover(&err)
	if textEqual(count, "0") {
		return true, nil
	}
	r := replyGuardRun{p}
	sql := legacy.Text{}
	if textEqual(stype, "bbsre") {
		sql = concatWAPGateText(legacy.TextFromString("select count(id) as n from [wap_bbsre] where devid='"), site, legacy.TextFromString("' and userid="), user, legacy.TextFromString(" and   DATEDIFF(dd, redate, GETDATE()) <1"))
	} else if textEqual(stype, "bbs") {
		sql = concatWAPGateText(legacy.TextFromString("select count(id) as n from [wap_bbs] where userid="), site, legacy.TextFromString(" and book_pub='"), user, legacy.TextFromString("' and   DATEDIFF(dd, book_date, GETDATE()) <1"))
	}
	owner := r.connection()
	data := r.query(owner, sql)
	n := legacy.Text{}
	if data != nil && r.count(data) > 0 {
		n = r.text(data, "n")
	}
	numeric := replyGuardOperation(r, "numeric", "", []any{n}, func() (bool, error) {
		if p.IsNumeric != nil {
			return p.IsNumeric(n)
		}
		return legacy.CLRIsNumericZhCN(n)
	})
	if !numeric {
		return false, nil
	}
	v := r.parse(n)
	limit := r.parse(count)
	return v < limit, nil
}

// No ORDER BY, parse of inputs, max(lock) or early lockdate-zero short circuit.
// Both first-row cells are parsed before the original lockdate/dd decisions.
func IsWAPLockUser(site, user, class legacy.Text, p WAPReplyGuardSteps) (result int64, err error) {
	defer replyGuardRecover(&err)
	r := replyGuardRun{p}
	owner := r.connection()
	sql := concatWAPGateText(legacy.TextFromString("SELECT lockdate, DATEDIFF(dd, GETDATE(), operdate + lockdate) AS dd FROM user_lock where siteid="), site, legacy.TextFromString(" and (classid="), class, legacy.TextFromString(" or classid=0) and lockuserid="), user)
	data := r.query(owner, sql)
	lock, dd := int64(-1), int64(0)
	if data != nil && r.count(data) > 0 {
		lock = r.parse(r.text(data, "lockdate"))
		dd = r.parse(r.text(data, "dd"))
	}
	if lock == 0 {
		return 0, nil
	}
	if dd == 0 {
		return -1, nil
	}
	return dd, nil
}

func IsWAPCheckIPTime(iptime int64, p WAPCheckIPTimeSteps) (result bool, err error) {
	defer replyGuardRecover(&err)
	if iptime == 0 {
		return false, nil
	}
	r := replyGuardRun{WAPReplyGuardSteps{Observe: p.Observe, AfterOperation: p.AfterOperation}}
	owner := replyGuardOperation(r, "page-field", "MainBll", nil, func() (any, error) { r.need(p.MainBLL != nil, "Page.MainBll"); return p.MainBLL() })
	text := func(name string) legacy.Text {
		return replyGuardOperation(r, "page-field", name, nil, func() (legacy.Text, error) { r.need(p.Text != nil, "Page field "+name); return p.Text(name) })
	}
	site := text("siteid")
	user := text("userid")
	ip := text("IP")
	r.reference(owner)
	elapsed := replyGuardOperation(r, "action-time", "", []any{owner, site, user, ip, legacy.TextFromString("ss")}, func() (int64, error) {
		r.need(p.UserActionTime != nil, "saved user_BLL.userActionTime ss")
		return p.UserActionTime(owner, site, user, ip, legacy.TextFromString("ss"))
	})
	return iptime > elapsed, nil
}

type WAPReplyGuardConnection interface {
	QueryWAPReplyGuard(context.Context, int32, legacy.Text) (*WAPCounterDataset, error)
}

func (r *WAPCacheRuntime) ReplyGuardSteps(ctx context.Context) WAPReplyGuardSteps {
	mapper := WAPCounterDatasetSteps(WAPCounterFormattingZhCN())
	return WAPReplyGuardSteps{
		Connection: func() (any, error) {
			if r == nil {
				return nil, replyGuardPending("saved WapTool cache owner")
			}
			return r.ConnectionHandle()
		},
		ExecuteDataset: func(owner any, command int32, sql legacy.Text) (*WAPCounterDataset, error) {
			c, ok := owner.(WAPReplyGuardConnection)
			if !ok {
				return nil, replyGuardPending("saved WapTool command adapter")
			}
			return c.QueryWAPReplyGuard(ctx, command, sql)
		},
		Tables: mapper.Tables, Table: mapper.Table, Rows: mapper.Rows, Count: mapper.Count, Row: mapper.Row,
		Cell: func(v any, name legacy.Text) (any, error) {
			row, ok := v.(*WAPCounterRow)
			if !ok {
				return nil, replyGuardPending("typed DataRow")
			}
			if row == nil {
				return nil, legacy.ErrCLRNullString
			}
			for _, n := range []string{"n", "lockdate", "dd"} {
				if textEqual(name, n) {
					v, found := row.Cells[n]
					if !found {
						return nil, &WAPCounterDataColumnError{Name: name}
					}
					return v, nil
				}
			}
			return nil, replyGuardPending("column shape")
		},
		ToString: mapper.ToString, ParseInt64: legacy.ParseCLRInt64ZhCN,
		IsNumeric: legacy.CLRIsNumericZhCN,
	}
}
