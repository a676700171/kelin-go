package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPUAUBBPending = errors.New("original WapTool.GetUAUBB dependency is pending")

type WAPUAUBBSteps struct {
	Numeric        func(legacy.Text) (bool, error)
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (*WAPCounterDataset, error)
	Dataset        WAPCounterMapperSteps
	ParseInt64     func(legacy.Text) (int64, error)
	GetLang        func(legacy.Text, legacy.Text) (legacy.Text, error)
	Replace        func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
}

type wapUAUBBFailure struct{ err error }

func wapUAUBBMust[T any](v T, err error) T {
	if err != nil {
		panic(wapUAUBBFailure{err})
	}
	return v
}

// ver is an unused original parameter. A non-showAll caller never parses lang
// or reads either name column; each reached cell retains its own row traversal.
func GetWAPUAUBB(ua, ver, lang, sid legacy.Text, showAll int, p WAPUAUBBSteps) (result legacy.Text, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapUAUBBFailure); ok {
				result, err = nil, failure.err
			} else {
				panic(caught)
			}
		}
	}()
	need := func(ok bool, name string) {
		if !ok {
			panic(wapUAUBBFailure{fmt.Errorf("%w: %s", ErrWAPUAUBBPending, name)})
		}
	}
	reference := func(v any) {
		if wapNullModelReference(v) {
			panic(wapUAUBBFailure{legacy.ErrCLRNullString})
		}
	}
	numeric := p.Numeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if !wapUAUBBMust(numeric(ua)) {
		ua = legacy.TextFromString("0")
	}
	unselected := func() legacy.Text {
		need(p.GetLang != nil, "GetLang(unselected)")
		return wapUAUBBMust(p.GetLang(legacy.TextFromString("\u672a\u9009|\u672a\u9009|\u672a\u9009"), lang))
	}
	if textEqual(ua, "0") {
		return unselected(), nil
	}
	sql := concatWAPGateText(legacy.TextFromString("select  namecn,nameen,mode,remark from wap2_mobile_ua where id="), ua)
	need(p.Connection != nil, "static _ConnStr")
	connection := wapUAUBBMust(p.Connection())
	need(p.ExecuteDataset != nil, "ExecuteDataset")
	data := wapUAUBBMust(p.ExecuteDataset(connection, 1, sql))
	if data == nil {
		return unselected(), nil
	}
	d := p.Dataset
	defaults := WAPCounterDatasetSteps(WAPCounterFormatting{})
	if d.Tables == nil {
		d.Tables = defaults.Tables
	}
	if d.Table == nil {
		d.Table = defaults.Table
	}
	if d.Rows == nil {
		d.Rows = defaults.Rows
	}
	if d.Count == nil {
		d.Count = defaults.Count
	}
	if d.Row == nil {
		d.Row = defaults.Row
	}
	if d.Cell == nil {
		d.Cell = defaults.Cell
	}
	if d.ToString == nil {
		d.ToString = defaults.ToString
	}
	rows := func() any {
		reference(data)
		tables := wapUAUBBMust(d.Tables(data))
		reference(tables)
		table := wapUAUBBMust(d.Table(tables, 0))
		reference(table)
		return wapUAUBBMust(d.Rows(table))
	}
	r := rows()
	reference(r)
	if wapUAUBBMust(d.Count(r)) <= 0 {
		return unselected(), nil
	}
	cell := func(name string) legacy.Text {
		r := rows()
		reference(r)
		row := wapUAUBBMust(d.Row(r, 0))
		reference(row)
		value := wapUAUBBMust(d.Cell(row, legacy.TextFromString(name)))
		reference(value)
		return wapUAUBBMust(d.ToString(value))
	}
	var name legacy.Text
	if showAll == 1 {
		parse := p.ParseInt64
		if parse == nil {
			parse = func(v legacy.Text) (int64, error) {
				if v == nil {
					return 0, legacy.ErrCLRNullString
				}
				return legacy.ParseInt64(v.String())
			}
		}
		if wapUAUBBMust(parse(lang)) <= 1 {
			name = cell("namecn")
		} else {
			name = cell("nameen")
		}
	}
	mode := cell("mode")
	remark := cell("remark")
	if remark == nil {
		return nil, legacy.ErrCLRNullString
	}
	replace := p.Replace
	if replace == nil {
		replace = func(source, find, value legacy.Text) (legacy.Text, error) {
			return replaceWAPTextUnits(source, find, value), nil
		}
	}
	remark = wapUAUBBMust(replace(remark, legacy.TextFromString("[sid]"), sid))
	space := legacy.TextFromString(" ")
	if showAll == 1 {
		return concatWAPGateText(name, space, mode, space, remark), nil
	}
	return concatWAPGateText(mode, space, remark), nil
}
