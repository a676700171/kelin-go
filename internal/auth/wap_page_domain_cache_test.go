package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func pageDomainRow(id, domain any) *WAPCountRow {
	return &WAPCountRow{Cells: map[string]any{"id": id, "domain": domain}}
}

func pageDomainString(value string) *WAPCountString {
	return &WAPCountString{Value: legacy.TextFromString(value)}
}

func pageDomainCacheFixture(rows ...*WAPCountRow) WAPPageDomainCacheSteps {
	return WAPPageDomainCacheSteps{
		Config:         func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("current"), nil },
		Connection:     func(legacy.Text) (any, error) { return "connection", nil },
		ExecuteDataset: func(any, int32, legacy.Text) (*WAPCountDataset, error) { return NewWAPCountDataset(rows), nil },
	}
}

func TestWAPDomainCacheResetOnlyDefaultAndLazyCurrentProvider(t *testing.T) {
	c := &WAPPageDomainCache{}
	if c.DefaultDomain() == nil || c.OtherDomains() == nil {
		t.Fatal("zero owner did not represent original initialized empty statics")
	}
	storePageDomainText(&c.other, legacy.TextFromString("stale|"))
	rows := []*WAPCountRow{
		pageDomainRow(&WAPCounterInt32{Value: 2}, pageDomainString("Alpha")),
		pageDomainRow(&WAPCounterInt32{Value: 1}, pageDomainString("ROOT")),
		pageDomainRow(&WAPCounterInt32{Value: 3}, &WAPCountDBNull{}),
		pageDomainRow(&WAPCounterInt32{Value: 1}, pageDomainString("LAST")),
	}
	var events []string
	p := pageDomainCacheFixture(rows...)
	p.Config = func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "config")
		if name.String() != "InstanceName" || c.OtherDomains().String() != "" {
			t.Fatal("aggregate not cleared before current config", name, c.OtherDomains())
		}
		return legacy.TextFromString("changed"), nil
	}
	p.Connection = func(instance legacy.Text) (any, error) {
		events = append(events, "resolve:"+instance.String())
		return "fresh", nil
	}
	p.ExecuteDataset = func(owner any, command int32, sql legacy.Text) (*WAPCountDataset, error) {
		events = append(events, "fill")
		if owner != "fresh" || command != 1 || sql.String() != WAPPageDomainCacheSQL {
			t.Fatal(owner, command, sql)
		}
		return NewWAPCountDataset(rows), nil
	}
	if err := LoadWAPPageDomainCache(c, p); err != nil || c.DefaultDomain().String() != "last" || c.OtherDomains().String() != "alpha||" || !reflect.DeepEqual(events, []string{"config", "resolve:changed", "fill"}) {
		t.Fatal(c.DefaultDomain(), c.OtherDomains(), events, err)
	}
	if err := LoadWAPPageDomainCache(c, WAPPageDomainCacheSteps{}); err != nil {
		t.Fatal("populated cache eagerly required dependencies", err)
	}
	before := c.OtherDomains().String()
	if err := c.ResetDefaultDomain(); err != nil || c.DefaultDomain().String() != "" || c.OtherDomains().String() != before {
		t.Fatal("setDefaultdn cleared aggregate or reloaded", err)
	}
	if err := LoadWAPPageDomainCache(c, p); err != nil || len(events) != 6 {
		t.Fatal("reset did not re-read current provider", events, err)
	}
	snapshot := c.DefaultDomain()
	snapshot[0] = 'X'
	if c.DefaultDomain().String() != "last" {
		t.Fatal("caller mutated shared string")
	}
}

func TestWAPDomainCacheExactIDDBNullAndNoRootRetry(t *testing.T) {
	for _, root := range []bool{false, true} {
		c := &WAPPageDomainCache{}
		rows := []*WAPCountRow{
			pageDomainRow(pageDomainString("01"), pageDomainString(" A ")),
			pageDomainRow(pageDomainString(" 1 "), pageDomainString("B")),
			pageDomainRow(&WAPCountDBNull{}, &WAPCountDBNull{}),
		}
		if root {
			rows = append(rows, pageDomainRow(pageDomainString("1"), &WAPCountDBNull{}))
		}
		calls := 0
		p := pageDomainCacheFixture(rows...)
		p.Config = func(legacy.Text) (legacy.Text, error) { calls++; return nil, nil }
		for i := 0; i < 2; i++ {
			if err := LoadWAPPageDomainCache(c, p); err != nil || c.DefaultDomain().String() != "" || c.DefaultDomain() == nil || c.OtherDomains().String() != " a |b||" {
				t.Fatal(root, c.DefaultDomain(), c.OtherDomains(), err)
			}
		}
		if calls != 2 {
			t.Fatal("absent or empty root was marked initialized", calls)
		}
	}
}

func TestWAPDomainCacheFillFailuresAndMalformedDatasetKeepClear(t *testing.T) {
	failure := errors.New("controlled config/fill failure")
	for _, stage := range []string{"config", "resolve", "fill", "null-data", "no-tables", "null-rows"} {
		c := &WAPPageDomainCache{}
		storePageDomainText(&c.other, legacy.TextFromString("old|"))
		p := pageDomainCacheFixture()
		switch stage {
		case "config":
			p.Config = func(legacy.Text) (legacy.Text, error) { return nil, failure }
		case "resolve":
			p.Connection = func(legacy.Text) (any, error) { return nil, failure }
		case "fill":
			p.ExecuteDataset = func(any, int32, legacy.Text) (*WAPCountDataset, error) { return nil, failure }
		case "null-data":
			p.ExecuteDataset = func(any, int32, legacy.Text) (*WAPCountDataset, error) { return nil, nil }
		case "no-tables":
			p.ExecuteDataset = func(any, int32, legacy.Text) (*WAPCountDataset, error) {
				return &WAPCountDataset{Tables: &WAPCountTables{}}, nil
			}
		case "null-rows":
			p.ExecuteDataset = func(any, int32, legacy.Text) (*WAPCountDataset, error) {
				return &WAPCountDataset{Tables: &WAPCountTables{Values: []*WAPCountTable{{}}}}, nil
			}
		}
		if err := LoadWAPPageDomainCache(c, p); err == nil || c.DefaultDomain().String() != "" || c.OtherDomains().String() != "" {
			t.Fatal(stage, c.DefaultDomain(), c.OtherDomains(), err)
		}
	}
	var c *WAPPageDomainCache
	if err := c.ResetDefaultDomain(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := LoadWAPPageDomainCache(c, WAPPageDomainCacheSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	c = &WAPPageDomainCache{}
	storePageDomainText(&c.d, nil)
	if err := LoadWAPPageDomainCache(c, WAPPageDomainCacheSteps{}); err != nil {
		t.Fatal("null String was mistaken for empty String", err)
	}
}

type pageDomainTestEnumerator struct {
	rows                               []*WAPCountRow
	pos                                int
	failMove, failCurrent, failDispose error
	disposed                           bool
}

func (e *pageDomainTestEnumerator) MoveNext() (bool, error) {
	e.pos++
	if e.pos == 2 && e.failMove != nil {
		return false, e.failMove
	}
	return e.pos < len(e.rows), nil
}

func (e *pageDomainTestEnumerator) Current() (*WAPCountRow, error) {
	if e.pos == 2 && e.failCurrent != nil {
		return nil, e.failCurrent
	}
	return e.rows[e.pos], nil
}

func (e *pageDomainTestEnumerator) Dispose() error { e.disposed = true; return e.failDispose }

type pageDomainNonDisposable struct{ inner *pageDomainTestEnumerator }

func (e *pageDomainNonDisposable) MoveNext() (bool, error)        { return e.inner.MoveNext() }
func (e *pageDomainNonDisposable) Current() (*WAPCountRow, error) { return e.inner.Current() }

func TestWAPDomainCachePartialAssignmentsAndEnumeratorFinally(t *testing.T) {
	failure := errors.New("controlled later row failure")
	dispose := errors.New("controlled finally failure")
	for _, stage := range []string{"cell", "lower", "move", "current", "dispose", "dispose-overrides"} {
		c := &WAPPageDomainCache{}
		rows := []*WAPCountRow{
			pageDomainRow(pageDomainString("2"), pageDomainString("PREFIX")),
			pageDomainRow(pageDomainString("1"), pageDomainString("ROOT")),
			pageDomainRow(pageDomainString("3"), pageDomainString("LAST")),
		}
		e := &pageDomainTestEnumerator{rows: rows, pos: -1}
		p := pageDomainCacheFixture(rows...)
		p.GetEnumerator = func(*WAPCountRows) (WAPPageDomainEnumerator, error) { return e, nil }
		want, other := failure, "prefix|"
		switch stage {
		case "cell", "dispose-overrides":
			p.Cell = func(row *WAPCountRow, name legacy.Text) (any, error) {
				if row == rows[2] && name.String() == "domain" {
					return nil, failure
				}
				return row.Cells[name.String()], nil
			}
		case "lower":
			p.Lower = func(v legacy.Text) (legacy.Text, error) {
				if v.String() == "LAST" {
					return nil, failure
				}
				return legacy.CLRLowerZhCN(v)
			}
		case "move":
			e.failMove = failure
		case "current":
			e.failCurrent = failure
		case "dispose":
			other = "prefix|last|"
		}
		if stage == "dispose" || stage == "dispose-overrides" {
			e.failDispose, want = dispose, dispose
		}
		if err := LoadWAPPageDomainCache(c, p); err != want || !e.disposed || c.DefaultDomain().String() != "root" || c.OtherDomains().String() != other {
			t.Fatal(stage, c.DefaultDomain(), c.OtherDomains(), e.disposed, err)
		}
		if err := LoadWAPPageDomainCache(c, WAPPageDomainCacheSteps{}); err != nil {
			t.Fatal("failed enumeration rolled back nonempty root", err)
		}
	}
	t.Run("non-disposable", func(t *testing.T) {
		c := &WAPPageDomainCache{}
		row := pageDomainRow(pageDomainString("1"), pageDomainString("ROOT"))
		inner := &pageDomainTestEnumerator{rows: []*WAPCountRow{row}, pos: -1}
		p := pageDomainCacheFixture(row)
		p.GetEnumerator = func(*WAPCountRows) (WAPPageDomainEnumerator, error) {
			return &pageDomainNonDisposable{inner: inner}, nil
		}
		if err := LoadWAPPageDomainCache(c, p); err != nil || c.DefaultDomain().String() != "root" || inner.disposed {
			t.Fatal("foreach required IDisposable", c.DefaultDomain(), inner.disposed, err)
		}
	})
}

func TestWAPDomainCacheAggregateReadPrecedesGetterAndAllowsInterleaving(t *testing.T) {
	c := &WAPPageDomainCache{}
	row := pageDomainRow(pageDomainString("2"), pageDomainString("APPEND"))
	p := pageDomainCacheFixture(row)
	p.Cell = func(row *WAPCountRow, name legacy.Text) (any, error) {
		if name.String() == "domain" {
			storePageDomainText(&c.other, legacy.TextFromString("interleaved|"))
		}
		return row.Cells[name.String()], nil
	}
	if err := LoadWAPPageDomainCache(c, p); err != nil || c.OtherDomains().String() != "append|" {
		t.Fatal("m_c read moved after getter", c.OtherDomains(), err)
	}
	p = pageDomainCacheFixture(pageDomainRow(pageDomainString("1"), pageDomainString("OUTER")))
	p.Config = func(legacy.Text) (legacy.Text, error) {
		inner := pageDomainCacheFixture(pageDomainRow(pageDomainString("1"), pageDomainString("INNER")))
		if err := LoadWAPPageDomainCache(c, inner); err != nil {
			t.Fatal(err)
		}
		return legacy.TextFromString("outer"), nil
	}
	if err := LoadWAPPageDomainCache(c, p); err != nil || c.DefaultDomain().String() != "outer" {
		t.Fatal("loader serialized or rechecked d after resolution", c.DefaultDomain(), err)
	}
}
