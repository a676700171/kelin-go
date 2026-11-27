package auth

import "kelin-go/internal/legacy"

// These are the nine original CLR model slots, not a new schema or config.
type WAPSMSRegModel struct {
	ID, SiteID, MyOrderID, IsClose, HangBiaoShi int64
	MyOrder, CheckCode, Remark, FirstName       legacy.Text
}

func (m *WAPSMSRegModel) Get(name string) (any, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "id":
		return m.ID, nil
	case "siteid":
		return m.SiteID, nil
	case "myorder":
		return m.MyOrder, nil
	case "myorderid":
		return m.MyOrderID, nil
	case "checkCode":
		return m.CheckCode, nil
	case "isClose":
		return m.IsClose, nil
	case "remark":
		return m.Remark, nil
	case "firstname":
		return m.FirstName, nil
	case "HangBiaoShi":
		return m.HangBiaoShi, nil
	}
	return nil, wapModifySMSClosePending("wap_sms_reg_Model getter " + name)
}

func (m *WAPSMSRegModel) Set(name string, value any) error {
	if m == nil {
		return legacy.ErrCLRNullString
	}
	var number *int64
	var text *legacy.Text
	switch name {
	case "id":
		number = &m.ID
	case "siteid":
		number = &m.SiteID
	case "myorder":
		text = &m.MyOrder
	case "myorderid":
		number = &m.MyOrderID
	case "checkCode":
		text = &m.CheckCode
	case "isClose":
		number = &m.IsClose
	case "remark":
		text = &m.Remark
	case "firstname":
		text = &m.FirstName
	case "HangBiaoShi":
		number = &m.HangBiaoShi
	default:
		return wapModifySMSClosePending("wap_sms_reg_Model setter " + name)
	}
	if number != nil {
		v, ok := value.(int64)
		if !ok {
			return wapModifySMSClosePending("Int64 property assignment")
		}
		*number = v
	} else {
		if value == nil {
			*text = nil
			return nil
		}
		v, ok := value.(legacy.Text)
		if !ok {
			return wapModifySMSClosePending("String property assignment")
		}
		*text = v
	}
	return nil
}

const WAPSMSRegGetModelSQL = "select  top 1 id,siteid,myorder,myorderid,checkCode,isClose,remark,firstName,HangBiaoShi from wap_sms_reg  where siteid=@siteid "

type WAPSMSRegParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPSMSRegDatasetSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPSMSRegParameter) (*WAPCountDataset, error)
	NewModel       func() (*WAPSMSRegModel, error)
	Cell           func(*WAPCountRow, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
	ParseInt64     func(legacy.Text) (int64, error)
	SetModel       func(*WAPSMSRegModel, string, any) error
}

// This is the original string overload. Its BigInt parameter still contains
// the caller's String; conversion belongs to the later provider, not the page.
func WAPSMSRegGetModel(site legacy.Text, p WAPSMSRegDatasetSteps) (model *WAPSMSRegModel, err error) {
	defer wapBookActionRecover(&err)
	r := wapSMSCloseRun{}
	m := &WAPSMSRegModel{}
	if p.NewModel != nil {
		m = wapBookActionMust(p.NewModel())
	}
	r.need(p.Connection != nil, "saved wap_sms_reg_DAL connection")
	owner := wapBookActionMust(p.Connection())
	r.need(p.ExecuteDataset != nil, "wap_sms_reg ExecuteDataset")
	data := wapBookActionMust(p.ExecuteDataset(owner, 1, legacy.TextFromString(WAPSMSRegGetModelSQL), []*WAPSMSRegParameter{{Name: legacy.TextFromString("@siteid"), Type: 0, Value: site}}))
	if data == nil || data.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(data.Tables.Values) == 0 {
		return nil, &WAPCountDataIndexError{Collection: "tables", Index: 0}
	}
	table := data.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(table.Rows.Values) == 0 {
		return nil, nil
	}
	cell := func(name string) legacy.Text {
		if data.Tables == nil {
			return wapBookActionMust(legacy.Text(nil), legacy.ErrCLRNullString)
		}
		if len(data.Tables.Values) == 0 {
			return wapBookActionMust(legacy.Text(nil), &WAPCountDataIndexError{Collection: "tables", Index: 0})
		}
		current := data.Tables.Values[0]
		if current == nil || current.Rows == nil {
			return wapBookActionMust(legacy.Text(nil), legacy.ErrCLRNullString)
		}
		if len(current.Rows.Values) == 0 {
			return wapBookActionMust(legacy.Text(nil), &WAPCountDataIndexError{Collection: "rows", Index: 0})
		}
		row := current.Rows.Values[0]
		lookup := p.Cell
		if lookup == nil {
			lookup = func(row *WAPCountRow, column legacy.Text) (any, error) {
				if row == nil {
					return nil, legacy.ErrCLRNullString
				}
				key := column.String()
				v, ok := row.Cells[key]
				// The fixed SELECT spells firstName; its CLR getter spells firstname.
				// This transport alias is not a general DataColumn culture adapter.
				if !ok && key == "firstname" {
					v, ok = row.Cells["firstName"]
				}
				if !ok {
					return nil, &WAPCountDataColumnError{Name: column}
				}
				return v, nil
			}
		}
		return wapBookActionMust(wapSiteTypeCell(row, name, WAPSiteTypeDatasetSteps{Cell: lookup, ToString: p.ToString}))
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	set := p.SetModel
	if set == nil {
		set = (*WAPSMSRegModel).Set
	}
	for _, name := range []string{"id", "siteid", "myorder", "myorderid", "checkCode", "isClose", "remark", "HangBiaoShi", "firstname"} {
		v := cell(name)
		switch name {
		case "id", "siteid", "myorderid", "isClose", "HangBiaoShi":
			if v == nil || len(v) != 0 {
				wapBookActionMust(true, set(m, name, wapBookActionMust(parse(cell(name)))))
			}
		case "firstname":
			if v == nil || len(v) != 0 {
				wapBookActionMust(true, set(m, name, cell(name)))
			}
		default:
			wapBookActionMust(true, set(m, name, v))
		}
	}
	return m, nil
}
