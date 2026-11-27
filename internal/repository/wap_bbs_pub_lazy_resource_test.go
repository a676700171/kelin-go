package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func lazyPubTestPage(where string) WAPBBSPageQuery {
	return WAPBBSPageQuery{Fields: legacy.TextFromString("id,hangbiaoshi"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(where), TotalCount: 5, PageSize: 2, PageIndex: 2}
}

func TestNewBBSPubLazyResourceOrdinaryPath(t *testing.T) {
	calls := 0
	resource := bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) {
		calls++
		return nil, errors.New("ordinary commands must not load a resource")
	}}
	for _, where := range []string{"userid=+0007", "1=2", "book_title like '%book_pub%'", strings.Repeat("(", 70) + "userid=7" + strings.Repeat(")", 70)} {
		t.Run(where, func(t *testing.T) {
			count := legacy.TextFromString("select count(id) from wap_bbs where " + where)
			top := legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where " + where + " order by book_top desc")
			page := lazyPubTestPage(where)
			for _, pair := range [][2]func() (wapBBSListPlan, error){
				{func() (wapBBSListPlan, error) { return planWAPBBSListCount(count) }, func() (wapBBSListPlan, error) { return planWAPBBSListCountWithPubResource(count, resource) }},
				{func() (wapBBSListPlan, error) { return planWAPBBSListTop(top) }, func() (wapBBSListPlan, error) { return planWAPBBSListTopWithPubResource(top, resource) }},
				{func() (wapBBSListPlan, error) { return planWAPBBSListPage(page) }, func() (wapBBSListPlan, error) { return planWAPBBSListPageWithPubResource(page, resource) }},
			} {
				original, oldErr := pair[0]()
				got, err := pair[1]()
				sameError := oldErr == nil && err == nil || oldErr != nil && err != nil && oldErr.Error() == err.Error()
				if !sameError || !reflect.DeepEqual(original, got) {
					t.Fatal("ordinary planner changed", original, got, oldErr, err)
				}
			}
		})
	}
	if calls != 0 {
		t.Fatal("non-pub loader calls", calls)
	}
}

func TestNewBBSPubLazyResourceDemandAndOrder(t *testing.T) {
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		t.Fatal(err)
	}
	count := legacy.TextFromString("select count(id) from wap_bbs where book_pub='1000' or book_pub='1001'")
	top := legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where book_pub='1000' order by book_top desc")
	page := lazyPubTestPage("book_pub='1000'")
	page.PageSize = 0
	for name, plan := range map[string]func(bbsPubResourceSource) (wapBBSListPlan, error){
		"count-two-pub-leaves": func(r bbsPubResourceSource) (wapBBSListPlan, error) {
			return planWAPBBSListCountWithPubResource(count, r)
		},
		"top": func(r bbsPubResourceSource) (wapBBSListPlan, error) { return planWAPBBSListTopWithPubResource(top, r) },
		"page-zero-top": func(r bbsPubResourceSource) (wapBBSListPlan, error) {
			return planWAPBBSListPageWithPubResource(page, r)
		},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			got, err := plan(bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) { calls++; return bundle, nil }})
			fixed, fixedErr := plan(bbsPubResourceSource{bundle: bundle})
			if err != nil || fixedErr != nil || calls != 1 || got.pub == nil || !reflect.DeepEqual(got, fixed) {
				t.Fatal("one lazy demand changed the fixed candidate plan", calls, got, fixed, err, fixedErr)
			}
		})
	}
	loadErr := errors.New("controlled resource failure")
	for name, plan := range map[string]func(bbsPubResourceSource) (wapBBSListPlan, error){
		"count-tail": func(r bbsPubResourceSource) (wapBBSListPlan, error) {
			return planWAPBBSListCountWithPubResource(append(count, legacy.TextFromString(" unexpected")...), r)
		},
		"top-tail": func(r bbsPubResourceSource) (wapBBSListPlan, error) {
			return planWAPBBSListTopWithPubResource(append(top, legacy.TextFromString(" unexpected")...), r)
		},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			_, err := plan(bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) { calls++; return nil, loadErr }})
			if calls != 1 || !errors.Is(err, loadErr) || !errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("resource failure no longer precedes final command suffix", calls, err)
			}
		})
	}
	t.Run("page-original-error-mask", func(t *testing.T) {
		calls := 0
		input := lazyPubTestPage("book_pub='1000' unexpected")
		_, err := planWAPBBSListPageWithPubResource(input, bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) { calls++; return nil, loadErr }})
		if calls != 1 || !errors.Is(err, ErrWAPBBSListStoragePending) || errors.Is(err, loadErr) || !strings.Contains(err.Error(), "complete forum predicate") {
			t.Fatal("Page exposed a different WHERE failure", calls, err)
		}
	})
	t.Run("clone-before-load", func(t *testing.T) {
		calls := 0
		source := legacy.TextFromString("select count(id) from wap_bbs where " + strings.Repeat("(", 65) + "book_pub='1000'" + strings.Repeat(")", 65))
		_, err := planWAPBBSListCountWithPubResource(source, bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) { calls++; return bundle, nil }})
		if calls != 0 || err == nil || !strings.Contains(err.Error(), "pub evaluation tree extent") {
			t.Fatal("resource loaded before bounded typed-pub clone", calls, err)
		}
	})
	t.Run("parameters-before-load", func(t *testing.T) {
		calls := 0
		input := lazyPubTestPage("book_pub='1000'")
		input.TotalCount, input.PageSize, input.PageIndex = math.MaxInt32+1, math.MaxInt32+1, math.MaxInt32+1
		_, err := planWAPBBSListPageWithPubResource(input, bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) { calls++; return bundle, nil }})
		var parameter *WAPBBSListParameterError
		if calls != 0 || !errors.As(err, &parameter) || parameter.Parameter != "@TotalCount" {
			t.Fatal("collection order or loader priority changed", calls, err)
		}
	})
	for name, loaded := range map[string]*sql80resources.Bundle{"nil": nil, "wrong-profile": {}} {
		t.Run(name, func(t *testing.T) {
			_, err := planWAPBBSListCountWithPubResource(count, bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) { return loaded, nil }})
			if !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.Contains(err.Error(), "explicit saved SQL80 pub resource/profile") {
				t.Fatal("invalid loaded resource admitted", err)
			}
		})
	}
}

type lazyPubTestConnector struct {
	columns []string
	events  *[]string
	query   string
}

func (c *lazyPubTestConnector) Driver() driver.Driver { return lazyPubTestDriver{} }
func (c *lazyPubTestConnector) Connect(context.Context) (driver.Conn, error) {
	*c.events = append(*c.events, "Open")
	return &lazyPubTestConn{owner: c}, nil
}

type lazyPubTestDriver struct{}

func (lazyPubTestDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("use controlled connector")
}

type lazyPubTestConn struct{ owner *lazyPubTestConnector }

func (*lazyPubTestConn) Close() error              { return nil }
func (*lazyPubTestConn) Begin() (driver.Tx, error) { return nil, errors.New("no transaction") }
func (*lazyPubTestConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("context query required")
}
func (c *lazyPubTestConn) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	*c.owner.events = append(*c.owner.events, "SELECT")
	end, ok := ctx.Deadline()
	if !ok || time.Until(end) <= 0 || time.Until(end) > 120*time.Second || query != c.owner.query {
		return nil, errors.New("original deadline or command changed")
	}
	return lazyPubTestRows{columns: c.owner.columns}, nil
}

type lazyPubTestRows struct{ columns []string }

func (r lazyPubTestRows) Columns() []string       { return r.columns }
func (lazyPubTestRows) Close() error              { return nil }
func (lazyPubTestRows) Next([]driver.Value) error { return io.EOF }

func TestNewBBSPubLazyResourceSavedOpenAndDeadline(t *testing.T) {
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		t.Fatal(err)
	}
	count := legacy.TextFromString("select count(id) from wap_bbs where book_pub='1000'")
	top := legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where book_pub='1000' order by book_top desc")
	page := lazyPubTestPage("book_pub='1000'")
	for _, name := range []string{"count", "top", "page"} {
		t.Run(name, func(t *testing.T) {
			var plan wapBBSListPlan
			switch name {
			case "count":
				plan, err = planWAPBBSListCountWithPub(count, bundle)
			case "top":
				plan, err = planWAPBBSListTopWithPub(top, bundle)
			case "page":
				plan, err = planWAPBBSListPageWithPub(page, bundle)
			}
			if err != nil {
				t.Fatal(err)
			}
			names, _, err := bbsPubCandidateNames(plan, name == "count")
			if err != nil {
				t.Fatal(err)
			}
			var events []string
			db := sql.OpenDB(&lazyPubTestConnector{columns: names, events: &events, query: plan.query})
			defer db.Close()
			connection := &WAPBLLConnection{CommandDB: db}
			resource := bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) { events = append(events, "load"); return bundle, nil }}
			switch name {
			case "count":
				var got int32
				got, err = connection.queryWAPBBSListCountWithPubResource(context.Background(), count, resource)
				if got != 0 {
					t.Fatal(got)
				}
			case "top":
				_, err = connection.queryWAPBBSListTopWithPubResource(context.Background(), top, resource)
			case "page":
				_, err = connection.queryWAPBBSListPageWithPubResource(context.Background(), page, resource)
			}
			if err != nil || !reflect.DeepEqual(events, []string{"Open", "load", "SELECT"}) {
				t.Fatal("controlled lazy dispatch, not real storage proof", events, err)
			}
		})
	}
	t.Run("failed-open-before-load", func(t *testing.T) {
		db := sql.OpenDB(&lazyPubTestConnector{})
		db.Close()
		calls := 0
		c := &WAPBLLConnection{CommandDB: db}
		resource := bbsPubResourceSource{load: func() (*sql80resources.Bundle, error) { calls++; return bundle, nil }}
		_, err := c.queryWAPBBSListPageWithPubResource(context.Background(), WAPBBSPageQuery{TotalCount: math.MaxInt32 + 1}, resource)
		if calls != 0 || err == nil || err.Error() != "sql: database is closed" {
			t.Fatal("provider failure did not precede parameters/resource", calls, err)
		}
	})
}
