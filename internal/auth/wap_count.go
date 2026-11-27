package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPCountPending = errors.New("original GetCount reached dependency is missing")

type WAPCountSteps struct {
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

func wapCountPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPCountPending, stage)
}

// GetWAPCount preserves the original 218-IL leaf, including the query before
// CountType dispatch and the second collection read only for a matched name.
func GetWAPCount(kind, site legacy.Text, p WAPCountSteps) (legacy.Text, error) {
	source := concatWAPGateText(legacy.TextFromString("select top 1 vtoday,vyestaday,vtotal,vmonth,vweek from vcount where vuser='"), site, legacy.TextFromString("'"))
	if p.Connection == nil {
		return nil, wapCountPending("_ConnStr")
	}
	connection, err := p.Connection()
	if err != nil {
		return nil, err
	}
	if p.ExecuteDataset == nil {
		return nil, wapCountPending("ExecuteDataset")
	}
	data, err := p.ExecuteDataset(connection, 1, source)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return legacy.Text{}, nil
	}
	readRows := func() (any, error) {
		if p.Tables == nil {
			return nil, wapCountPending("DataSet.Tables")
		}
		tables, err := p.Tables(data)
		if err != nil {
			return nil, err
		}
		if p.Table == nil {
			return nil, wapCountPending("DataTableCollection[0]")
		}
		table, err := p.Table(tables, 0)
		if err != nil {
			return nil, err
		}
		if p.Rows == nil {
			return nil, wapCountPending("DataTable.Rows")
		}
		return p.Rows(table)
	}
	rows, err := readRows()
	if err != nil {
		return nil, err
	}
	if p.Count == nil {
		return nil, wapCountPending("DataRowCollection.Count")
	}
	count, err := p.Count(rows)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return legacy.Text{}, nil
	}
	matched := false
	if kind != nil {
		for _, name := range []string{"vtoday", "vyestaday", "vtotal", "vmonth", "vweek"} {
			if slices.Equal(kind, legacy.TextFromString(name)) {
				matched = true
				break
			}
		}
	}
	if !matched {
		return legacy.Text{}, nil
	}
	rows, err = readRows()
	if err != nil {
		return nil, err
	}
	if p.Row == nil {
		return nil, wapCountPending("DataRowCollection[0]")
	}
	row, err := p.Row(rows, 0)
	if err != nil {
		return nil, err
	}
	if p.Cell == nil {
		return nil, wapCountPending("DataRow[column]")
	}
	cell, err := p.Cell(row, kind)
	if err != nil {
		return nil, err
	}
	if p.ToString == nil {
		return nil, wapCountPending("Object.ToString")
	}
	return p.ToString(cell)
}
