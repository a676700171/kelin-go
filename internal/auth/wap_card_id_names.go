package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPCardIDNamesPending = errors.New("original GetCardIDNameFormID_multiple dependency is pending")

type WAPCardIDNamesSteps struct {
	Trim           func(legacy.Text) (legacy.Text, error)
	Numeric        func(legacy.Text) (bool, error)
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (any, error)
	Tables         func(any) (any, error)
	TableCount     func(any) (int32, error)
	Table          func(any, int32) (any, error)
	Rows           func(any) (any, error)
	RowCount       func(any) (int32, error)
	GetEnumerator  func(any) (any, error)
	MoveNext       func(any) (bool, error)
	Current        func(any) (any, error)
	CastRow        func(any) (any, error)
	Cell           func(any, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
	MyID           func(legacy.Text, legacy.Text) (legacy.Text, error)
	Disposable     func(any) (any, error)
	Dispose        func(any) error
}

func wapCardIDNamesPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPCardIDNamesPending, stage)
}

// GetWAPCardIDNames owns the original control flow, not a slice enumeration.
// Dataset getters are repeated, and the acquired enumerator's finally runs on
// both success and failure. A Dispose failure replaces an earlier body error.
func GetWAPCardIDNames(site, ids, lang legacy.Text, p WAPCardIDNamesSteps) (result legacy.Text, err error) {
	if ids == nil {
		return nil, legacy.ErrCLRNullString
	}
	parts := make([]legacy.Text, 0)
	start := 0
	for i, unit := range ids {
		if unit == '|' {
			parts = append(parts, ids[start:i])
			start = i + 1
		}
	}
	parts = append(parts, ids[start:])
	numbers := legacy.Text{}
	for _, part := range parts {
		if p.Trim == nil {
			return nil, wapCardIDNamesPending("String.Trim")
		}
		trimmed, e := p.Trim(part)
		if e != nil {
			return nil, e
		}
		if textEqual(trimmed, "") {
			continue
		}
		trimmed, e = p.Trim(part)
		if e != nil {
			return nil, e
		}
		if p.Numeric == nil {
			return nil, wapCardIDNamesPending("IsNumeric")
		}
		numeric, e := p.Numeric(trimmed)
		if e != nil {
			return nil, e
		}
		if !numeric {
			continue
		}
		trimmed, e = p.Trim(part)
		if e != nil {
			return nil, e
		}
		numbers = concatWAPGateText(numbers, trimmed, legacy.TextFromString(","))
	}
	if len(numbers) == 0 {
		return legacy.Text{}, nil
	}
	numbers = append(numbers, '0')
	sql := concatWAPGateText(legacy.TextFromString("select * from [wap2_smallType] where siteid = "), site,
		legacy.TextFromString(" and systype='card' and id in ("), numbers, legacy.TextFromString(")"))
	if p.Connection == nil {
		return nil, wapCardIDNamesPending("_ConnStr")
	}
	connection, err := p.Connection()
	if err != nil {
		return nil, err
	}
	if p.ExecuteDataset == nil {
		return nil, wapCardIDNamesPending("ExecuteDataset")
	}
	data, err := p.ExecuteDataset(connection, 1, sql)
	if err != nil {
		return nil, err
	}
	space := legacy.TextFromString(" ")
	if wapNullModelReference(data) {
		return space, nil
	}
	getRows := func() (any, error) {
		if p.Tables == nil {
			return nil, wapCardIDNamesPending("DataSet.Tables")
		}
		tables, err := p.Tables(data)
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(tables) {
			return nil, legacy.ErrCLRNullString
		}
		if p.Table == nil {
			return nil, wapCardIDNamesPending("DataTableCollection[0]")
		}
		table, err := p.Table(tables, 0)
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(table) {
			return nil, legacy.ErrCLRNullString
		}
		if p.Rows == nil {
			return nil, wapCardIDNamesPending("DataTable.Rows")
		}
		return p.Rows(table)
	}
	if p.Tables == nil {
		return nil, wapCardIDNamesPending("DataSet.Tables")
	}
	tables, err := p.Tables(data)
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(tables) {
		return nil, legacy.ErrCLRNullString
	}
	if p.TableCount == nil {
		return nil, wapCardIDNamesPending("DataTableCollection.Count")
	}
	count, err := p.TableCount(tables)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return space, nil
	}
	rows, err := getRows()
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(rows) {
		return nil, legacy.ErrCLRNullString
	}
	if p.RowCount == nil {
		return nil, wapCardIDNamesPending("DataRowCollection.Count")
	}
	count, err = p.RowCount(rows)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return space, nil
	}
	rows, err = getRows()
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(rows) {
		return nil, legacy.ErrCLRNullString
	}
	if p.GetEnumerator == nil {
		return nil, wapCardIDNamesPending("DataRowCollection.GetEnumerator")
	}
	enumerator, err := p.GetEnumerator(rows)
	if err != nil {
		return nil, err
	}
	defer func() {
		var disposable any
		var finalErr error
		if p.Disposable != nil {
			disposable, finalErr = p.Disposable(enumerator)
		} else if !wapNullModelReference(enumerator) {
			finalErr = wapCardIDNamesPending("IEnumerator is IDisposable")
		}
		if finalErr == nil && !wapNullModelReference(disposable) {
			if p.Dispose == nil {
				finalErr = wapCardIDNamesPending("IDisposable.Dispose")
			} else {
				finalErr = p.Dispose(disposable)
			}
		}
		if finalErr != nil {
			result, err = nil, finalErr
		}
	}()
	output := legacy.Text{}
	for {
		if wapNullModelReference(enumerator) {
			return nil, legacy.ErrCLRNullString
		}
		if p.MoveNext == nil {
			return nil, wapCardIDNamesPending("IEnumerator.MoveNext")
		}
		more, err := p.MoveNext(enumerator)
		if err != nil {
			return nil, err
		}
		if !more {
			return output, nil
		}
		if p.Current == nil {
			return nil, wapCardIDNamesPending("IEnumerator.Current")
		}
		current, err := p.Current(enumerator)
		if err != nil {
			return nil, err
		}
		if p.CastRow == nil {
			return nil, wapCardIDNamesPending("castclass DataRow")
		}
		row, err := p.CastRow(current)
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(row) {
			return nil, legacy.ErrCLRNullString
		}
		if p.Cell == nil {
			return nil, wapCardIDNamesPending("DataRow[subclassname]")
		}
		cell, err := p.Cell(row, legacy.TextFromString("subclassname"))
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(cell) {
			return nil, legacy.ErrCLRNullString
		}
		if p.ToString == nil {
			return nil, wapCardIDNamesPending("Object.ToString")
		}
		name, err := p.ToString(cell)
		if err != nil {
			return nil, err
		}
		if p.MyID == nil {
			return nil, wapCardIDNamesPending("GetMyID")
		}
		name, err = p.MyID(name, lang)
		if err != nil {
			return nil, err
		}
		output = concatWAPGateText(output, name, legacy.TextFromString(" ; "))
	}
}
