package auth

import "kelin-go/internal/legacy"

type WAPSiteTypeModel struct {
	ID, Rank, HangBiaoShi int64
	ClassName             legacy.Text
}

type WAPSiteTypeList struct{ Values []*WAPSiteTypeModel }

func (m *WAPSiteTypeModel) Get(name string) (any, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "ID":
		return m.ID, nil
	case "classname":
		return m.ClassName, nil
	case "rank":
		return m.Rank, nil
	case "HangBiaoShi":
		return m.HangBiaoShi, nil
	}
	return nil, wapBaseSiteModifyWMLInfoPending("sitetype_Model property " + name)
}

type WAPSiteTypeEnumerator interface {
	MoveNext() (bool, error)
	Current() (*WAPCountRow, error)
	Dispose() error
}

type WAPSiteTypeDatasetSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (*WAPCountDataset, error)
	Cell           func(*WAPCountRow, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
	ParseInt64     func(legacy.Text) (int64, error)
	Int64Text      func(int64) (legacy.Text, error)
	NewModel       func() (*WAPSiteTypeModel, error)
	SetNumber      func(*WAPSiteTypeModel, string, int64) error
	SetText        func(*WAPSiteTypeModel, string, legacy.Text) error
	GetEnumerator  func(*WAPCountRows) (WAPSiteTypeEnumerator, error)
}

const WAPSiteTypeListSQL = "select * from sitetype order by rank asc"

// The original DAL query uses its saved constructor connection. Dataset rows
// retain native rank-only ordering; HangBiaoShi is deliberately not projected.
func WAPSiteTypeGetListVoALL(p WAPSiteTypeDatasetSteps) (result *WAPSiteTypeList, err error) {
	defer wapBookActionRecover(&err)
	r := wapBaseSiteInfoRun{}
	list := &WAPSiteTypeList{Values: []*WAPSiteTypeModel{}}
	r.need(p.Connection != nil, "sitetype saved DAL connection")
	owner := wapBookActionMust(p.Connection())
	r.need(p.ExecuteDataset != nil, "sitetype ExecuteDataset")
	data := wapBookActionMust(p.ExecuteDataset(owner, 1, legacy.TextFromString(WAPSiteTypeListSQL)))
	if data == nil {
		return nil, nil
	}
	if data.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(data.Tables.Values) == 0 {
		return nil, nil
	}
	table := data.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(table.Rows.Values) == 0 {
		return nil, nil
	}
	getEnumerator := p.GetEnumerator
	if getEnumerator == nil {
		getEnumerator = func(rows *WAPCountRows) (WAPSiteTypeEnumerator, error) {
			return &wapSiteTypeRowsEnumerator{rows: rows, index: -1}, nil
		}
	}
	e := wapBookActionMust(getEnumerator(table.Rows))
	if wapNullModelReference(e) {
		return nil, legacy.ErrCLRNullString
	}
	// foreach's finally must run even when projection/parse/model setters fail.
	defer func() {
		if dispose := e.Dispose(); dispose != nil {
			result = nil
			wapBookActionMust(false, dispose)
		}
	}()
	for wapBookActionMust(e.MoveNext()) {
		row := wapBookActionMust(e.Current())
		m := &WAPSiteTypeModel{}
		if p.NewModel != nil {
			m = wapBookActionMust(p.NewModel())
		}
		if m == nil {
			return nil, legacy.ErrCLRNullString
		}
		for _, property := range []string{"ID", "classname", "rank"} {
			column := property
			if column == "ID" {
				column = "id"
			}
			v := wapBookActionMust(wapSiteTypeCell(row, column, p))
			if property == "classname" {
				if p.SetText != nil {
					wapBookActionMust(true, p.SetText(m, property, v))
				} else {
					m.ClassName = v
				}
			} else {
				parse := p.ParseInt64
				if parse == nil {
					parse = legacy.ParseCLRInt64ZhCN
				}
				n := wapBookActionMust(parse(v))
				if p.SetNumber != nil {
					wapBookActionMust(true, p.SetNumber(m, property, n))
				} else if property == "ID" {
					m.ID = n
				} else {
					m.Rank = n
				}
			}
		}
		list.Values = append(list.Values, m)
	}
	return list, nil
}

func wapSiteTypeCell(row *WAPCountRow, name string, p WAPSiteTypeDatasetSteps) (legacy.Text, error) {
	if row == nil {
		return nil, legacy.ErrCLRNullString
	}
	var cell any
	if p.Cell != nil {
		var err error
		cell, err = p.Cell(row, legacy.TextFromString(name))
		if err != nil {
			return nil, err
		}
	} else {
		var ok bool
		cell, ok = row.Cells[name]
		if !ok {
			return nil, &WAPCountDataColumnError{Name: legacy.TextFromString(name)}
		}
	}
	if p.ToString != nil {
		return p.ToString(cell)
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	if n, ok := cell.(*WAPCounterInt32); ok {
		if n == nil {
			return nil, legacy.ErrCLRNullString
		}
		return format(int64(n.Value))
	}
	return WAPCountDatasetSteps(format).ToString(cell)
}

type wapSiteTypeRowsEnumerator struct {
	rows  *WAPCountRows
	index int
}

func (e *wapSiteTypeRowsEnumerator) MoveNext() (bool, error) {
	e.index++
	return e.index < len(e.rows.Values), nil
}

func (e *wapSiteTypeRowsEnumerator) Current() (*WAPCountRow, error) {
	if e.index < 0 || e.index >= len(e.rows.Values) {
		return nil, &WAPCountDataIndexError{Collection: "enumerator", Index: int32(e.index)}
	}
	return e.rows.Values[e.index], nil
}

func (*wapSiteTypeRowsEnumerator) Dispose() error { return nil }
