package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPCounterMapperPending = errors.New("original vcount GetModel2 reached dependency is pending")

const WAPCounterModel2SQL = "select top 1 startcount,vid,vtoday,vyestaday,vtotal,vstarttime,vdate,vtotal1,vip,vmonth,vnowmonth,vpremonth,vyear,vnowyear,vweek,vweeknum,vuser,vpass,vemail,vtitle,vurl,vcontent,vbanzhu,vregtime,HangBiaoShi from vcount  where vuser=@UserName"

type WAPCounterMapperSteps struct {
	NewParameter   func(legacy.Text, int32, int32) (any, error)
	SetValue       func(any, legacy.Text) error
	NewModel       func() (any, error)
	Connection     func() (any, error)
	SQLText        func(legacy.Text) (legacy.Text, error)
	ExecuteDataset func(any, int32, legacy.Text, []any) (any, error)
	Tables         func(any) (any, error)
	Table          func(any, int32) (any, error)
	Rows           func(any) (any, error)
	Count          func(any) (int32, error)
	Row            func(any, int32) (any, error)
	Cell           func(any, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
	ParseInt64     func(legacy.Text) (int64, error)
	ParseDate      func(legacy.Text) (legacy.CLRDateTimeValue, error)
	SetNumber      func(any, string, int64) error
	SetDate        func(any, string, legacy.CLRDateTimeValue) error
	SetText        func(any, string, legacy.Text) error
}

type wapCounterMapperFailure struct{ err error }

// The original has no catch. Only this implementation's internal error carrier
// is recovered; callback errors are returned without normalization or fallback.
func GetWAPCounterModel2(username legacy.Text, p WAPCounterMapperSteps) (model any, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapCounterMapperFailure); ok {
				model, err = nil, failure.err
			} else {
				panic(caught)
			}
		}
	}()
	check := func(err error) {
		if err != nil {
			panic(wapCounterMapperFailure{err})
		}
	}
	require := func(ok bool, name string) {
		if !ok {
			check(fmt.Errorf("%w: %s", ErrWAPCounterMapperPending, name))
		}
	}
	nonnull := func(value any) {
		if wapNullModelReference(value) {
			check(legacy.ErrCLRNullString)
		}
	}
	require(p.NewParameter != nil, "SqlParameter VarChar(50)")
	parameter, e := p.NewParameter(legacy.TextFromString("@UserName"), 22, 50)
	check(e)
	nonnull(parameter)
	require(p.SetValue != nil, "parameter.Value")
	check(p.SetValue(parameter, username))
	require(p.NewModel != nil, "vcount_Model constructor")
	model, e = p.NewModel()
	check(e)
	require(p.Connection != nil, "saved DAL connection")
	connection, e := p.Connection()
	check(e)
	require(p.SQLText != nil, "StringBuilder.ToString")
	sql, e := p.SQLText(legacy.TextFromString(WAPCounterModel2SQL))
	check(e)
	require(p.ExecuteDataset != nil, "ExecuteDataset")
	data, e := p.ExecuteDataset(connection, 1, sql, []any{parameter})
	check(e)
	getRows := func() any {
		nonnull(data)
		require(p.Tables != nil, "DataSet.Tables")
		tables, e := p.Tables(data)
		check(e)
		nonnull(tables)
		require(p.Table != nil, "Tables[0]")
		table, e := p.Table(tables, 0)
		check(e)
		nonnull(table)
		require(p.Rows != nil, "DataTable.Rows")
		rows, e := p.Rows(table)
		check(e)
		return rows
	}
	rows := getRows()
	nonnull(rows)
	require(p.Count != nil, "Rows.Count")
	count, e := p.Count(rows)
	check(e)
	if count <= 0 {
		return nil, nil
	}
	readText := func(name string) legacy.Text {
		rows := getRows()
		nonnull(rows)
		require(p.Row != nil, "Rows[0]")
		row, e := p.Row(rows, 0)
		check(e)
		nonnull(row)
		require(p.Cell != nil, "Row["+name+"]")
		cell, e := p.Cell(row, legacy.TextFromString(name))
		check(e)
		nonnull(cell)
		require(p.ToString != nil, "Object.ToString")
		text, e := p.ToString(cell)
		check(e)
		return text
	}
	for _, field := range []struct{ name, kind string }{
		{"startcount", "number"}, {"vid", "number"}, {"vtoday", "number"}, {"vyestaday", "number"}, {"vtotal", "number"},
		{"vstarttime", "date"}, {"vdate", "date"}, {"vtotal1", "number"}, {"vip", "text"}, {"vmonth", "text"},
		{"vnowmonth", "number"}, {"vpremonth", "number"}, {"vyear", "text"}, {"vnowyear", "number"}, {"vweek", "number"},
		{"vweeknum", "text"}, {"vuser", "text"}, {"vpass", "text"}, {"vemail", "text"}, {"vtitle", "text"},
		{"vurl", "text"}, {"vcontent", "text"}, {"vbanzhu", "text"}, {"vregtime", "date"}, {"HangBiaoShi", "number"},
	} {
		value := readText(field.name)
		if field.kind != "text" && value != nil && len(value) == 0 {
			continue
		}
		// Numeric/date guards and assignments perform independent complete
		// DataSet/Table/Row/Cell/ToString reads, even for an immutable dataset.
		switch field.kind {
		case "number":
			value = readText(field.name)
			require(p.ParseInt64 != nil, "Int64.Parse")
			number, e := p.ParseInt64(value)
			check(e)
			nonnull(model)
			require(p.SetNumber != nil, "model."+field.name)
			check(p.SetNumber(model, field.name, number))
		case "date":
			value = readText(field.name)
			require(p.ParseDate != nil, "DateTime.Parse")
			date, e := p.ParseDate(value)
			check(e)
			nonnull(model)
			require(p.SetDate != nil, "model."+field.name)
			check(p.SetDate(model, field.name, date))
		case "text":
			nonnull(model)
			require(p.SetText != nil, "model."+field.name)
			check(p.SetText(model, field.name, value))
		}
	}
	return model, nil
}
