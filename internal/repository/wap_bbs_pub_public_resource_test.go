package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const publicResourceFields = "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney"

type publicResourceMethod struct {
	name   string
	count  bool
	plan   func(*sql80resources.Bundle) (wapBBSListPlan, error)
	static func() (wapBBSListPlan, error)
	call   func(context.Context, *WAPBLLConnection) (any, error)
}

func publicResourceMethods(where string) []publicResourceMethod {
	t := legacy.TextFromString
	count := t("select count(id) from wap_bbs where " + where)
	top := t("select " + wapBBSListTopColumns + " from wap_bbs where " + where + " order by book_top desc")
	page := WAPBBSPageQuery{Fields: t(publicResourceFields), OrderField: t("id"), Where: t(where), TotalCount: 0, PageSize: 20, PageIndex: 0, OrderType: 1}
	return []publicResourceMethod{
		{"count", true, func(b *sql80resources.Bundle) (wapBBSListPlan, error) { return planWAPBBSListCountWithPub(count, b) }, func() (wapBBSListPlan, error) { return planWAPBBSListCount(count) }, func(ctx context.Context, c *WAPBLLConnection) (any, error) { return c.QueryWAPBBSListCount(ctx, count) }},
		{"top", false, func(b *sql80resources.Bundle) (wapBBSListPlan, error) { return planWAPBBSListTopWithPub(top, b) }, func() (wapBBSListPlan, error) { return planWAPBBSListTop(top) }, func(ctx context.Context, c *WAPBLLConnection) (any, error) { return c.QueryWAPBBSListTop(ctx, top) }},
		{"page", false, func(b *sql80resources.Bundle) (wapBBSListPlan, error) { return planWAPBBSListPageWithPub(page, b) }, func() (wapBBSListPlan, error) { return planWAPBBSListPage(page) }, func(ctx context.Context, c *WAPBLLConnection) (any, error) { return c.QueryWAPBBSListPage(ctx, page) }},
	}
}

type publicResourceConnector struct {
	query          string
	args           []driver.NamedValue
	columns        []string
	values         [][]driver.Value
	openErr        error
	queryErr       error
	parentDeadline *time.Time
	events         []string
	openDeadline   bool
	delivered      int
	closedRows     int
}

func (c *publicResourceConnector) Driver() driver.Driver { return publicResourceDriver{} }
func (c *publicResourceConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c.events = append(c.events, "saved Open")
	_, c.openDeadline = ctx.Deadline()
	if c.openErr != nil {
		return nil, c.openErr
	}
	return &publicResourceConn{owner: c}, nil
}

type publicResourceDriver struct{}

func (publicResourceDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("use the controlled saved connector")
}

type publicResourceConn struct{ owner *publicResourceConnector }

func (*publicResourceConn) Close() error { return nil }
func (*publicResourceConn) Begin() (driver.Tx, error) {
	return nil, errors.New("no transactions in public resource tests")
}
func (*publicResourceConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("the actual context SELECT is required")
}
func (c *publicResourceConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	x := c.owner
	x.events = append(x.events, "actual SELECT")
	end, ok := ctx.Deadline()
	if !ok || time.Until(end) <= 0 || time.Until(end) > 120*time.Second {
		return nil, errors.New("public command deadline changed")
	}
	if x.parentDeadline != nil && !end.Equal(*x.parentDeadline) {
		return nil, errors.New("public command extended its parent deadline")
	}
	sameArgs := slices.EqualFunc(args, x.args, func(a, b driver.NamedValue) bool {
		return a.Name == b.Name && a.Ordinal == b.Ordinal && reflect.DeepEqual(a.Value, b.Value)
	})
	if query != x.query || !sameArgs {
		return nil, fmt.Errorf("controlled transport differs: query=%q args=%v", query, args)
	}
	if x.queryErr != nil {
		return nil, x.queryErr
	}
	return &publicResourceRows{owner: x}, nil
}

type publicResourceRows struct {
	owner *publicResourceConnector
	next  int
}

func (r *publicResourceRows) Columns() []string { return slices.Clone(r.owner.columns) }
func (r *publicResourceRows) Close() error {
	r.owner.closedRows++
	return nil
}
func (r *publicResourceRows) Next(dest []driver.Value) error {
	if r.next >= len(r.owner.values) {
		return io.EOF
	}
	copy(dest, r.owner.values[r.next])
	r.next++
	r.owner.delivered++
	return nil
}

func publicResourceConnection(t *testing.T, plan wapBBSListPlan, count bool) (*WAPBLLConnection, *publicResourceConnector, *publicResourceConnector) {
	t.Helper()
	x := &publicResourceConnector{query: plan.query}
	for i, value := range plan.args {
		converted, err := driver.DefaultParameterConverter.ConvertValue(value)
		if err != nil {
			t.Fatal(err)
		}
		x.args = append(x.args, driver.NamedValue{Ordinal: i + 1, Value: converted})
	}
	if plan.pub != nil {
		var err error
		x.columns, _, err = bbsPubCandidateNames(plan, count)
		if err != nil {
			t.Fatal(err)
		}
	} else if count {
		x.columns, x.values = []string{"count"}, [][]driver.Value{{int64(0)}}
	} else {
		x.columns = slices.Clone(plan.columns)
		if plan.view && slices.Contains(plan.columns, "classname") {
			x.columns = append(x.columns, "__title_source_classid", "__title_missing_classname")
		}
		if plan.tie {
			x.columns = append(x.columns, "_bbs_tie_count")
		}
	}
	saved := sql.OpenDB(x)
	foreign := &publicResourceConnector{openErr: errors.New("Users.DB must not be borrowed")}
	userDB := sql.OpenDB(foreign)
	t.Cleanup(func() { saved.Close(); userDB.Close() })
	return &WAPBLLConnection{CommandDB: saved, Users: Users{DB: userDB}}, x, foreign
}

func publicResourceEmptyResult(t *testing.T, method publicResourceMethod, got any, x, foreign *publicResourceConnector, pub bool) {
	t.Helper()
	var want any = auth.NewWAPCounterDataset(nil)
	if method.count {
		want = int32(0)
	}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(x.events, []string{"saved Open", "actual SELECT"}) || len(foreign.events) != 0 || x.closedRows != 1 {
		t.Fatal("actual public saved-provider empty result differs", method.name, got, x.events, foreign.events, x.closedRows)
	}
	if pub && x.delivered != 0 {
		t.Fatal("pub rows would invoke the scalar; controlled candidate must remain empty")
	}
}

// The fixed candidate planner is a transport baseline, not an independent SQL
// semantic oracle. Empty driver rows cannot invoke Bundle.Equal/native scalar.
func TestNewBBSPubPublicResourceControlledEmpty(t *testing.T) {
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range publicResourceMethods("userid=1000 and book_pub='1000'") {
		t.Run(method.name, func(t *testing.T) {
			plan, err := method.plan(bundle)
			if err != nil || plan.pub == nil {
				t.Fatal("explicit saved transport baseline unavailable", err)
			}
			connection, x, foreign := publicResourceConnection(t, plan, method.count)
			got, err := method.call(context.Background(), connection)
			if err != nil || x.openDeadline {
				t.Fatal("public pub entry did not execute after saved Open; no missing-resource Pending is accepted", err, x.events)
			}
			publicResourceEmptyResult(t, method, got, x, foreign, true)
		})
	}
}

func TestNewBBSPubPublicResourceOrdinaryEquivalence(t *testing.T) {
	for name, where := range map[string]string{"raw-integer": "userid=+0007", "false": "1=2", "deep-ordinary": strings.Repeat("(", 70) + "userid=7" + strings.Repeat(")", 70)} {
		for _, method := range publicResourceMethods(where) {
			t.Run(name+"/"+method.name, func(t *testing.T) {
				plan, err := method.static()
				if err != nil || plan.pub != nil {
					t.Fatal("ordinary fixed-nil baseline unavailable", err)
				}
				connection, x, foreign := publicResourceConnection(t, plan, method.count)
				got, err := method.call(context.Background(), connection)
				if err != nil {
					t.Fatal("public ordinary SQL/args changed", err)
				}
				publicResourceEmptyResult(t, method, got, x, foreign, false)
			})
		}
	}
	for _, method := range publicResourceMethods("book_title like '%book_pub%'") {
		t.Run("unsupported-literal/"+method.name, func(t *testing.T) {
			_, want := method.static()
			if want == nil {
				t.Fatal("this old ordinary LIKE domain is not supported")
			}
			connection, x, foreign := publicResourceConnection(t, wapBBSListPlan{}, method.count)
			_, err := method.call(context.Background(), connection)
			publicResourceSameError(t, err, want)
			if !reflect.DeepEqual(x.events, []string{"saved Open"}) || len(foreign.events) != 0 {
				t.Fatal("ordinary error bypassed saved Open or executed SQL", x.events, foreign.events)
			}
		})
	}
}

func publicResourceSameError(t *testing.T, got, want error) {
	t.Helper()
	if got == nil || want == nil || reflect.TypeOf(got) != reflect.TypeOf(want) || got.Error() != want.Error() || errors.Is(got, ErrWAPBBSListStoragePending) != errors.Is(want, ErrWAPBBSListStoragePending) {
		t.Fatal("original public error type/stage changed", got, want)
	}
	var a, b *WAPBBSListParameterError
	if errors.As(want, &b) && (!errors.As(got, &a) || a.Parameter != b.Parameter || errors.Is(a.Cause, legacy.ErrCLROverflow) != errors.Is(b.Cause, legacy.ErrCLROverflow)) {
		t.Fatal("original parameter collection order changed", got, want)
	}
	var sqlA, sqlB *WAPBBSListSQLError
	if errors.As(want, &sqlB) && (!errors.As(got, &sqlA) || sqlA.Number != sqlB.Number) {
		t.Fatal("original SQL error number changed", got, want)
	}
}

func TestNewBBSPubPublicResourceProviderPriority(t *testing.T) {
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range publicResourceMethods("book_pub='1000'") {
		t.Run(method.name+"/failed-open", func(t *testing.T) {
			connection, x, foreign := publicResourceConnection(t, wapBBSListPlan{}, method.count)
			openErr := errors.New("controlled saved-provider Open failure")
			x.openErr = openErr
			_, err := method.call(context.Background(), connection)
			if !errors.Is(err, openErr) || !reflect.DeepEqual(x.events, []string{"saved Open"}) || len(foreign.events) != 0 {
				t.Fatal("public planner/resource failure preceded saved Open", err, x.events)
			}
		})
		t.Run(method.name+"/short-parent", func(t *testing.T) {
			plan, err := method.plan(bundle)
			if err != nil {
				t.Fatal(err)
			}
			connection, x, foreign := publicResourceConnection(t, plan, method.count)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			end, _ := ctx.Deadline()
			x.parentDeadline = &end
			got, err := method.call(ctx, connection)
			if err != nil || !x.openDeadline {
				t.Fatal("saved Open or caller deadline changed", err)
			}
			publicResourceEmptyResult(t, method, got, x, foreign, true)
		})
	}
	t.Run("closed-provider-before-page-parameters", func(t *testing.T) {
		connection, x, _ := publicResourceConnection(t, wapBBSListPlan{}, false)
		connection.CommandDB.Close()
		_, err := connection.QueryWAPBBSListPage(context.Background(), WAPBBSPageQuery{TotalCount: math.MaxInt32 + 1})
		if err == nil || err.Error() != "sql: database is closed" || len(x.events) != 0 {
			t.Fatal("Page parameters/resource preceded closed-provider error", err, x.events)
		}
	})
}

func TestNewBBSPubPublicResourceOriginalErrors(t *testing.T) {
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		t.Fatal(err)
	}
	txt := legacy.TextFromString
	count := txt("select count(id) from wap_bbs where book_pub='1000' unexpected")
	top := txt("select " + wapBBSListTopColumns + " from wap_bbs where book_pub='1000' order by id desc")
	tests := []publicResourceMethod{
		{"count-tail", true, func(b *sql80resources.Bundle) (wapBBSListPlan, error) { return planWAPBBSListCountWithPub(count, b) }, nil, func(ctx context.Context, c *WAPBLLConnection) (any, error) { return c.QueryWAPBBSListCount(ctx, count) }},
		{"top-order", false, func(b *sql80resources.Bundle) (wapBBSListPlan, error) { return planWAPBBSListTopWithPub(top, b) }, nil, func(ctx context.Context, c *WAPBLLConnection) (any, error) { return c.QueryWAPBBSListTop(ctx, top) }},
	}
	for _, where := range []string{"book_pub=1000", "book_pub='1000' unexpected"} {
		page := WAPBBSPageQuery{Fields: txt(publicResourceFields), OrderField: txt("id"), Where: txt(where), TotalCount: 0, PageSize: 20, PageIndex: 0}
		tests = append(tests, publicResourceMethod{"page-where-" + where, false, func(b *sql80resources.Bundle) (wapBBSListPlan, error) { return planWAPBBSListPageWithPub(page, b) }, nil, func(ctx context.Context, c *WAPBLLConnection) (any, error) { return c.QueryWAPBBSListPage(ctx, page) }})
	}
	for name, mutate := range map[string]func(*WAPBBSPageQuery){
		"total-first": func(q *WAPBBSPageQuery) {
			q.TotalCount, q.PageSize, q.PageIndex = math.MaxInt32+1, math.MaxInt32+1, math.MaxInt32+1
		},
		"size-second":         func(q *WAPBBSPageQuery) { q.PageSize, q.PageIndex = math.MaxInt32+1, math.MaxInt32+1 },
		"index-third":         func(q *WAPBBSPageQuery) { q.PageIndex = math.MaxInt32 + 1 },
		"window-before-WHERE": func(q *WAPBBSPageQuery) { q.PageSize, q.PageIndex = -1, 1 },
		"width-before-WHERE":  func(q *WAPBBSPageQuery) { q.Where = txt(strings.Repeat(" ", 1001) + "book_pub=1000") },
	} {
		page := WAPBBSPageQuery{Fields: txt(publicResourceFields), OrderField: txt("id"), Where: txt("book_pub=1000"), TotalCount: 0, PageSize: 20, PageIndex: 0}
		mutate(&page)
		tests = append(tests, publicResourceMethod{"page-" + name, false, func(b *sql80resources.Bundle) (wapBBSListPlan, error) { return planWAPBBSListPageWithPub(page, b) }, nil, func(ctx context.Context, c *WAPBLLConnection) (any, error) { return c.QueryWAPBBSListPage(ctx, page) }})
	}
	for _, method := range tests {
		t.Run(method.name, func(t *testing.T) {
			_, want := method.plan(bundle)
			connection, x, foreign := publicResourceConnection(t, wapBBSListPlan{}, method.count)
			_, err := method.call(context.Background(), connection)
			publicResourceSameError(t, err, want)
			if !reflect.DeepEqual(x.events, []string{"saved Open"}) || len(foreign.events) != 0 {
				t.Fatal("public malformed command executed SELECT or borrowed a provider", x.events, foreign.events)
			}
		})
	}
}
