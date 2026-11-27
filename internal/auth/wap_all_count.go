package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPAllCountPending = errors.New("original GetAllCount reached dependency is missing")

// References are opaque CLR-compatible adapter objects, not preformatted cells.
// Adapters normalize a null DataSet to nil and retain the same object identities.
type WAPAllCountSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (any, error)
	Tables         func(any) (any, error)
	Table          func(any, int32) (any, error)
	Rows           func(any) (any, error)
	Count          func(any) (int32, error)
	Row            func(any, int32) (any, error)
	Cell           func(any, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
}

func wapAllCountPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPAllCountPending, stage)
}

// GetWAPAllCount preserves the original 79-IL leaf. The Connection callback is
// its ldsfld boundary; static initialization and SQL execution belong to adapters.
func GetWAPAllCount(p WAPAllCountSteps) (legacy.Text, error) {
	if p.Connection == nil {
		return nil, wapAllCountPending("_ConnStr")
	}
	connection, err := p.Connection()
	if err != nil {
		return nil, err
	}
	if p.ExecuteDataset == nil {
		return nil, wapAllCountPending("ExecuteDataset")
	}
	data, err := p.ExecuteDataset(connection, 1, legacy.TextFromString("select  sum(vtotal) as mm  from vcount"))
	if err != nil {
		return nil, err
	}
	if data == nil {
		return legacy.TextFromString("0"), nil
	}
	if p.Tables == nil {
		return nil, wapAllCountPending("DataSet.Tables")
	}
	tables, err := p.Tables(data)
	if err != nil {
		return nil, err
	}
	if p.Table == nil {
		return nil, wapAllCountPending("DataTableCollection[0]")
	}
	table, err := p.Table(tables, 0)
	if err != nil {
		return nil, err
	}
	if p.Rows == nil {
		return nil, wapAllCountPending("DataTable.Rows")
	}
	rows, err := p.Rows(table)
	if err != nil {
		return nil, err
	}
	if p.Count == nil {
		return nil, wapAllCountPending("DataRowCollection.Count")
	}
	count, err := p.Count(rows)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return legacy.TextFromString("0"), nil
	}
	// The original re-reads all three collections after the count branch.
	if p.Tables == nil {
		return nil, wapAllCountPending("DataSet.Tables")
	}
	tables, err = p.Tables(data)
	if err != nil {
		return nil, err
	}
	if p.Table == nil {
		return nil, wapAllCountPending("DataTableCollection[0]")
	}
	table, err = p.Table(tables, 0)
	if err != nil {
		return nil, err
	}
	if p.Rows == nil {
		return nil, wapAllCountPending("DataTable.Rows")
	}
	rows, err = p.Rows(table)
	if err != nil {
		return nil, err
	}
	if p.Row == nil {
		return nil, wapAllCountPending("DataRowCollection[0]")
	}
	row, err := p.Row(rows, 0)
	if err != nil {
		return nil, err
	}
	if p.Cell == nil {
		return nil, wapAllCountPending("DataRow[mm]")
	}
	cell, err := p.Cell(row, legacy.TextFromString("mm"))
	if err != nil {
		return nil, err
	}
	if p.ToString == nil {
		return nil, wapAllCountPending("Object.ToString")
	}
	// DBNull becomes empty text in its adapter; a valid ToString may return null.
	return p.ToString(cell)
}
