package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

const WAPSmallTypeGetModelCommand = "select  top 1 id,siteid,subclassName,maker,rank,systype from wap2_smallType  where id=@id "
const WAPSmallTypeUpdateCommand = "update wap2_smallType set siteid=@siteid,subclassName=@subclassName,maker=@maker,rank=@rank,systype=@systype where id=@id  "

type WAPSmallTypeDALGetModelSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (*WAPCounterDataset, error)
	Formatting     WAPCounterFormatting
	ToString       func(any) (legacy.Text, error)
	Observe        func(*WAPSmallTypeListEvent) error
	NewModel       func(*WAPSmallTypeModel)
}

func smallTypeGetModelRows(r *wapSmallTypeListMapper, dataset *WAPCounterDataset) (*WAPCounterRows, error) {
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPSmallTypeListEvent) error {
		if dataset == nil {
			return legacy.ErrCLRNullString
		}
		tables = dataset.Tables
		return nil
	}); err != nil {
		return nil, err
	}
	var table *WAPCounterTable
	if err := r.op("table", "", func(e *WAPSmallTypeListEvent) error {
		e.Number = "0"
		if tables == nil {
			return legacy.ErrCLRNullString
		}
		if len(tables.Values) == 0 {
			return &WAPCounterDataIndexError{Collection: "tables", Index: 0}
		}
		table = tables.Values[0]
		return nil
	}); err != nil {
		return nil, err
	}
	var rows *WAPCounterRows
	err := r.op("rows", "", func(e *WAPSmallTypeListEvent) error {
		if table == nil {
			return legacy.ErrCLRNullString
		}
		rows = table.Rows
		return nil
	})
	return rows, err
}

func smallTypeGetModelCell(r *wapSmallTypeListMapper, dataset *WAPCounterDataset, name string) (legacy.Text, error) {
	rows, err := smallTypeGetModelRows(r, dataset)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	var row *WAPCounterRow
	if err := r.op("row", "", func(e *WAPSmallTypeListEvent) error {
		e.Number = "0"
		if len(rows.Values) == 0 {
			return &WAPCounterDataIndexError{Collection: "rows", Index: 0}
		}
		row = rows.Values[0]
		return nil
	}); err != nil {
		return nil, err
	}
	return r.cell(row, name)
}

func WAPSmallTypeGetModel(id int64, p WAPSmallTypeDALGetModelSteps) (*WAPSmallTypeModel, error) {
	r := wapSmallTypeListMapper{steps: WAPSmallTypeDALListSteps{Formatting: p.Formatting, ToString: p.ToString, Observe: p.Observe}}
	parameter := &WAPSmallTypeParameter{Name: legacy.TextFromString("@id"), Type: 0, Value: id}
	if err := r.op("new-model", "", func(e *WAPSmallTypeListEvent) error {
		r.model = &WAPSmallTypeModel{}
		e.Model = r.model
		return nil
	}); err != nil {
		return nil, err
	}
	if p.NewModel != nil {
		p.NewModel(r.model)
	}
	var saved any
	if err := r.op("connection", "", func(e *WAPSmallTypeListEvent) (err error) {
		if p.Connection == nil {
			return smallTypeListPending("saved GetModel DAL b")
		}
		saved, err = p.Connection()
		return err
	}); err != nil {
		return nil, err
	}
	var dataset *WAPCounterDataset
	if err := r.op("query", "", func(e *WAPSmallTypeListEvent) (err error) {
		e.Text, e.Number, e.Parameter = legacy.TextFromString(WAPSmallTypeGetModelCommand), "1", parameter
		if p.ExecuteDataset == nil {
			return smallTypeListPending("saved GetModel ExecuteDataset")
		}
		dataset, err = p.ExecuteDataset(saved, 1, e.Text, []*WAPSmallTypeParameter{parameter})
		return err
	}); err != nil {
		return nil, err
	}
	rows, err := smallTypeGetModelRows(&r, dataset)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	var count int
	if err := r.op("count", "", func(e *WAPSmallTypeListEvent) error {
		count = len(rows.Values)
		e.Number = strconv.Itoa(count)
		return nil
	}); err != nil || count == 0 {
		return nil, err
	}
	for _, name := range []string{"id", "siteid", "subclassName", "maker", "rank", "systype"} {
		text, err := smallTypeGetModelCell(&r, dataset, name)
		if err != nil {
			return nil, err
		}
		if name == "subclassName" || name == "systype" {
			if err := r.op("set-text", name, func(e *WAPSmallTypeListEvent) error {
				if name == "subclassName" {
					r.model.SubclassName = text
				} else {
					r.model.SysType = text
				}
				e.Text = text
				return nil
			}); err != nil {
				return nil, err
			}
			continue
		}
		if textEqual(text, "") {
			continue
		}
		// Original numeric guards and assignments independently evaluate Rows[0].
		text, err = smallTypeGetModelCell(&r, dataset, name)
		if err != nil {
			return nil, err
		}
		var number int64
		if err := r.op("parse-number", "", func(e *WAPSmallTypeListEvent) (err error) {
			e.Text = text
			if p.Formatting.ParseInt64 == nil {
				return smallTypeListPending("GetModel Int64.Parse")
			}
			number, err = p.Formatting.ParseInt64(text)
			if err == nil {
				e.Number = strconv.FormatInt(number, 10)
			}
			return err
		}); err != nil {
			return nil, err
		}
		if err := r.op("set-number", name, func(e *WAPSmallTypeListEvent) error {
			switch name {
			case "id":
				r.model.ID = number
			case "siteid":
				r.model.SiteID = number
			case "maker":
				r.model.Maker = number
			case "rank":
				r.model.Rank = number
			}
			e.Number = strconv.FormatInt(number, 10)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return r.model, nil
}

type WAPSmallTypeDALUpdateSteps struct {
	Value           func(*WAPSmallTypeModel, string) (any, error)
	Connection      func() (any, error)
	ExecuteNonQuery func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (int64, error)
}

func WAPSmallTypeUpdate(model *WAPSmallTypeModel, p WAPSmallTypeDALUpdateSteps) error {
	names := []string{"id", "siteid", "subclassName", "maker", "rank", "systype"}
	types := []int32{0, 0, 12, 0, 0, 12}
	parameters := make([]*WAPSmallTypeParameter, len(names))
	for i, name := range names {
		parameters[i] = &WAPSmallTypeParameter{Name: legacy.TextFromString("@" + name), Type: types[i]}
	}
	value := p.Value
	if value == nil {
		value = func(m *WAPSmallTypeModel, name string) (any, error) {
			if m == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name {
			case "id":
				return m.ID, nil
			case "siteid":
				return m.SiteID, nil
			case "subclassName":
				return m.SubclassName, nil
			case "maker":
				return m.Maker, nil
			case "rank":
				return m.Rank, nil
			default:
				return m.SysType, nil
			}
		}
	}
	for i, name := range names {
		v, err := value(model, name)
		if err != nil {
			return err
		}
		parameters[i].Value = v
	}
	if p.Connection == nil {
		return smallTypeListPending("saved Update DAL b")
	}
	saved, err := p.Connection()
	if err != nil {
		return err
	}
	if p.ExecuteNonQuery == nil {
		return smallTypeListPending("saved Update ExecuteNonQuery")
	}
	_, err = p.ExecuteNonQuery(saved, 1, legacy.TextFromString(WAPSmallTypeUpdateCommand), parameters)
	return err
}
