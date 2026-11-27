package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPSmallTypeNamePending = errors.New("original getSmallTypeName dependency is pending")

// GetWAPSmallTypeName keeps raw Int64.Parse and the second collection read.
// The static WapTool connection is read after both parses, never from a BLL.
func GetWAPSmallTypeName(site, id legacy.Text, p WAPCountSteps) (legacy.Text, error) {
	pending := func(name string) error { return fmt.Errorf("%w: %s", ErrWAPSmallTypeNamePending, name) }
	if textEqual(id, "") || textEqual(id, "0") {
		return legacy.Text{}, nil
	}
	n, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return nil, err
	}
	i, err := legacy.ParseCLRInt64ZhCN(id)
	if err != nil {
		return nil, err
	}
	source := legacy.TextFromString("select subclassname from wap2_smalltype where siteid=" + strconv.FormatInt(n, 10) + " and id=" + strconv.FormatInt(i, 10))
	if p.Connection == nil {
		return nil, pending("saved _ConnStr")
	}
	owner, err := p.Connection()
	if err != nil {
		return nil, err
	}
	if p.ExecuteDataset == nil {
		return nil, pending("ExecuteDataset")
	}
	data, err := p.ExecuteDataset(owner, 1, source)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return legacy.Text{}, nil
	}
	readRows := func() (any, error) {
		if p.Tables == nil || p.Table == nil || p.Rows == nil {
			return nil, pending("DataSet.Tables[0].Rows")
		}
		tables, err := p.Tables(data)
		if err != nil {
			return nil, err
		}
		table, err := p.Table(tables, 0)
		if err != nil {
			return nil, err
		}
		return p.Rows(table)
	}
	rows, err := readRows()
	if err != nil {
		return nil, err
	}
	if p.Count == nil {
		return nil, pending("Rows.Count")
	}
	count, err := p.Count(rows)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return legacy.Text{}, nil
	}
	rows, err = readRows()
	if err != nil {
		return nil, err
	}
	if p.Row == nil {
		return nil, pending("Rows[0]")
	}
	row, err := p.Row(rows, 0)
	if err != nil {
		return nil, err
	}
	if p.Cell == nil {
		return nil, pending("subclassname column")
	}
	cell, err := p.Cell(row, legacy.TextFromString("subclassname"))
	if err != nil {
		return nil, err
	}
	if p.ToString == nil {
		return nil, pending("subclassname.ToString")
	}
	return p.ToString(cell)
}

type WAPSmallTypeNameConnection interface {
	QueryWAPSmallTypeName(context.Context, int32, legacy.Text) (*WAPCountDataset, error)
}

func WAPSmallTypeNameDatasetSteps() WAPCountSteps {
	p := WAPCountDatasetSteps(func(n int64) (legacy.Text, error) { return legacy.TextFromString(strconv.FormatInt(n, 10)), nil })
	p.Cell = func(v any, name legacy.Text) (any, error) {
		row, ok := v.(*WAPCountRow)
		if !ok {
			return nil, ErrWAPSmallTypeNamePending
		}
		if row == nil {
			return nil, legacy.ErrCLRNullString
		}
		if !slices.Equal(name, legacy.TextFromString("subclassname")) {
			return nil, ErrWAPSmallTypeNamePending
		}
		cell, found := row.Cells["subclassname"]
		if !found {
			return nil, &WAPCountDataColumnError{Name: name}
		}
		return cell, nil
	}
	return p
}

func (r *WAPCacheRuntime) GetSmallTypeName(ctx context.Context, site, id legacy.Text) (legacy.Text, error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	p := WAPSmallTypeNameDatasetSteps()
	p.Connection = func() (any, error) { return r.ConnectionHandle() }
	p.ExecuteDataset = func(owner any, command int32, sql legacy.Text) (any, error) {
		conn, ok := owner.(WAPSmallTypeNameConnection)
		if !ok {
			return nil, ErrWAPSmallTypeNamePending
		}
		data, err := conn.QueryWAPSmallTypeName(ctx, command, sql)
		if data == nil {
			return nil, err
		}
		return data, err
	}
	return GetWAPSmallTypeName(site, id, p)
}
