package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPOnlineCountPending = errors.New("original GetOnlineCount reached dependency is missing")

type WAPOnlineCountSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (any, error)
	Tables         func(any) (any, error)
	Table          func(any, int32) (any, error)
	Rows           func(any) (any, error)
	Count          func(any) (int32, error)
	Row            func(any, int32) (any, error)
	Cell           func(any, int32) (any, error)
	ToString       func(any) (legacy.Text, error)
}

func wapOnlineCountPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPOnlineCountPending, stage)
}

// SQL string concatenation precedes the original _ConnStr field access. Null
// strType is not the empty/"0" branch; its null concatenation leaves classid=.
func WAPOnlineCountSQL(kind, site legacy.Text) legacy.Text {
	prefix := legacy.TextFromString("select  count(fid)  from fcount where  fuserid='")
	if textEqual(kind, "") || textEqual(kind, "0") {
		return concatWAPGateText(prefix, site, legacy.TextFromString("' "))
	}
	return concatWAPGateText(prefix, site, legacy.TextFromString("' and classid="), kind)
}

// Preserve the original 137-IL leaf and its lack of a local catch. Objects are
// opaque; actual SQL/typed DataSet adapters own the provider boundaries.
func GetWAPOnlineCount(kind, site legacy.Text, p WAPOnlineCountSteps) (legacy.Text, error) {
	source := WAPOnlineCountSQL(kind, site)
	if p.Connection == nil {
		return nil, wapOnlineCountPending("_ConnStr")
	}
	connection, err := p.Connection()
	if err != nil {
		return nil, err
	}
	if p.ExecuteDataset == nil {
		return nil, wapOnlineCountPending("ExecuteDataset")
	}
	data, err := p.ExecuteDataset(connection, 1, source)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return legacy.TextFromString("0"), nil
	}
	if p.Tables == nil {
		return nil, wapOnlineCountPending("DataSet.Tables")
	}
	tables, err := p.Tables(data)
	if err != nil {
		return nil, err
	}
	if p.Table == nil {
		return nil, wapOnlineCountPending("DataTableCollection[0]")
	}
	table, err := p.Table(tables, 0)
	if err != nil {
		return nil, err
	}
	if p.Rows == nil {
		return nil, wapOnlineCountPending("DataTable.Rows")
	}
	rows, err := p.Rows(table)
	if err != nil {
		return nil, err
	}
	if p.Count == nil {
		return nil, wapOnlineCountPending("DataRowCollection.Count")
	}
	count, err := p.Count(rows)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return legacy.TextFromString("0"), nil
	}
	// The original re-reads the collections, then indexes the first cell by
	// ordinal 0 rather than looking up a fabricated column name.
	tables, err = p.Tables(data)
	if err != nil {
		return nil, err
	}
	table, err = p.Table(tables, 0)
	if err != nil {
		return nil, err
	}
	rows, err = p.Rows(table)
	if err != nil {
		return nil, err
	}
	if p.Row == nil {
		return nil, wapOnlineCountPending("DataRowCollection[0]")
	}
	row, err := p.Row(rows, 0)
	if err != nil {
		return nil, err
	}
	if p.Cell == nil {
		return nil, wapOnlineCountPending("DataRow[0]")
	}
	cell, err := p.Cell(row, 0)
	if err != nil {
		return nil, err
	}
	if p.ToString == nil {
		return nil, wapOnlineCountPending("Object.ToString")
	}
	return p.ToString(cell)
}
