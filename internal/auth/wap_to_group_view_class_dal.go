package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

var ErrWAPToGroupViewClassPending = errors.New("original toGroupView class read dependency is pending")

func toGroupViewClassPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPToGroupViewClassPending, stage)
}

const WAPToGroupViewClassCountSQL = "select count(classid) FROM class "
const WAPToGroupViewClassListSQL = "exec UP_GetRecordByPageOrder @tblName,@fldName,@OrderfldName,@StatfldName,@TotalCount,@PageSize,@PageIndex,@IsReCount,@OrderType,@strWhere"

type WAPToGroupViewClassParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPToGroupViewClassEvent struct {
	Stage, Name string
	Completed   bool
	Value       any
	Model       *WAPClassModel
}

type WAPToGroupViewClassEnumerator interface {
	MoveNext() (bool, error)
	Current() (any, error)
}

type WAPToGroupViewClassDALSteps struct {
	Connection     func() (any, error)
	ExecuteScalar  func(any, int32, legacy.Text) (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPToGroupViewClassParameter) (*WAPCounterDataset, error)
	Formatting     WAPCounterFormatting
	ToString       func(any) (legacy.Text, error)
	ParseInt32     func(legacy.Text) (int32, error)
	Observe        func(*WAPToGroupViewClassEvent) error
	NewModel       func(*WAPClassModel)
	GetEnumerator  func(*WAPCounterRows) (WAPToGroupViewClassEnumerator, error)
}

type toGroupViewClassDAL struct {
	p     WAPToGroupViewClassDALSteps
	model *WAPClassModel
	list  *WAPClassList
}

func (r *toGroupViewClassDAL) op(stage, name string, action func() (any, error)) (any, error) {
	e := &WAPToGroupViewClassEvent{Stage: stage, Name: name, Model: r.model}
	if r.p.Observe != nil {
		if err := r.p.Observe(e); err != nil {
			return nil, err
		}
	}
	v, err := action()
	if err == nil {
		e.Completed, e.Value, e.Model = true, v, r.model
	}
	return v, err
}

func (r *toGroupViewClassDAL) text(value any) (legacy.Text, error) {
	v, err := r.op("to-string", "", func() (any, error) {
		if value == nil {
			return nil, legacy.ErrCLRNullString
		}
		if r.p.ToString != nil {
			return r.p.ToString(value)
		}
		m := wapBBSListMapper{steps: WAPCounterDatasetSteps(r.p.Formatting)}
		return m.cell(&WAPCounterRow{Cells: map[string]any{"value": value}}, "value")
	})
	if err != nil {
		return nil, err
	}
	text, ok := v.(legacy.Text)
	if !ok && v != nil {
		return nil, toGroupViewClassPending("Object.ToString receiver")
	}
	return text, nil
}

func (r *toGroupViewClassDAL) cell(row *WAPCounterRow, name string) (any, error) {
	return r.op("cell", name, func() (any, error) {
		if row == nil {
			return nil, legacy.ErrCLRNullString
		}
		if value, ok := row.Cells[name]; ok {
			return value, nil
		}
		var value any
		found := false
		for column, candidate := range row.Cells {
			if !wapBBSASCIIEqualFold(column, name) {
				continue
			}
			if found {
				return nil, &WAPBBSListAmbiguousColumnError{Name: name}
			}
			value, found = candidate, true
		}
		if !found {
			return nil, &WAPCounterDataColumnError{Name: legacy.TextFromString(name)}
		}
		return value, nil
	})
}

func (r *toGroupViewClassDAL) cellText(row *WAPCounterRow, name string) (legacy.Text, error) {
	value, err := r.cell(row, name)
	if err != nil {
		return nil, err
	}
	return r.text(value)
}

func WAPToGroupViewClassGetListCount(where legacy.Text, p WAPToGroupViewClassDALSteps) (int32, error) {
	r := toGroupViewClassDAL{p: p}
	if _, err := r.op("builder-new", "", func() (any, error) { return legacy.Text{}, nil }); err != nil {
		return 0, err
	}
	source := legacy.Text{}
	if _, err := r.op("append", "", func() (any, error) { source = legacy.TextFromString(WAPToGroupViewClassCountSQL); return source, nil }); err != nil {
		return 0, err
	}
	v, err := r.op("trim", "where", func() (any, error) {
		if where == nil {
			return nil, legacy.ErrCLRNullString
		}
		return where.Trim(), nil
	})
	if err != nil {
		return 0, err
	}
	if len(v.(legacy.Text)) != 0 {
		if _, err := r.op("append", "where", func() (any, error) {
			source = concatWAPGateText(source, legacy.TextFromString(" where "), where)
			return source, nil
		}); err != nil {
			return 0, err
		}
	}
	owner, err := r.op("connection", "", func() (any, error) {
		if p.Connection == nil {
			return nil, toGroupViewClassPending("saved class DAL b")
		}
		return p.Connection()
	})
	if err != nil {
		return 0, err
	}
	if _, err = r.op("builder-to-string", "", func() (any, error) { return source, nil }); err != nil {
		return 0, err
	}
	scalar, err := r.op("scalar", "", func() (any, error) {
		if p.ExecuteScalar == nil {
			return nil, toGroupViewClassPending("ExecuteScalar")
		}
		return p.ExecuteScalar(owner, 1, source)
	})
	if err != nil {
		return 0, err
	}
	text, err := r.text(scalar)
	if err != nil {
		return 0, err
	}
	v, err = r.op("parse-int32", "", func() (any, error) {
		parse := p.ParseInt32
		if parse == nil {
			parse = wapBookViewParseInt32
		}
		return parse(text)
	})
	if err != nil {
		return 0, err
	}
	return v.(int32), nil
}

func WAPToGroupViewClassGetListVo(size, page int64, where, fields, order legacy.Text, total int64, direction int32, p WAPToGroupViewClassDALSteps) (*WAPClassList, error) {
	r := toGroupViewClassDAL{p: p}
	if _, err := r.op("builder-new", "", func() (any, error) { return legacy.Text{}, nil }); err != nil {
		return nil, err
	}
	if _, err := r.op("list-new", "", func() (any, error) { r.list = &WAPClassList{Rows: []*WAPClassModel{}}; return r.list, nil }); err != nil {
		return nil, err
	}
	source := legacy.TextFromString(WAPToGroupViewClassListSQL)
	if _, err := r.op("append", "", func() (any, error) { return source, nil }); err != nil {
		return nil, err
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	parameters := make([]*WAPToGroupViewClassParameter, 10)
	if _, err := r.op("parameter-array-new", "", func() (any, error) { return parameters, nil }); err != nil {
		return nil, err
	}
	for i, name := range names {
		if _, err := r.op("parameter-new", name, func() (any, error) {
			parameters[i] = &WAPToGroupViewClassParameter{Name: legacy.TextFromString(name), Type: types[i]}
			return parameters[i], nil
		}); err != nil {
			return nil, err
		}
	}
	values := []any{legacy.TextFromString("ClassSystypeView"), fields, order, legacy.Text{}, total, size, page, int32(0), direction, where}
	for i, name := range names {
		if _, err := r.op("parameter-value", name, func() (any, error) { parameters[i].Value = values[i]; return parameters[i], nil }); err != nil {
			return nil, err
		}
	}
	owner, err := r.op("connection", "", func() (any, error) {
		if p.Connection == nil {
			return nil, toGroupViewClassPending("saved class DAL b")
		}
		return p.Connection()
	})
	if err != nil {
		return nil, err
	}
	if _, err = r.op("builder-to-string", "", func() (any, error) { return source, nil }); err != nil {
		return nil, err
	}
	v, err := r.op("dataset", "", func() (any, error) {
		if p.ExecuteDataset == nil {
			return nil, toGroupViewClassPending("ExecuteDataset")
		}
		return p.ExecuteDataset(owner, 1, source, parameters)
	})
	if err != nil {
		return nil, err
	}
	dataset, _ := v.(*WAPCounterDataset)
	return r.mapDataset(dataset)
}

func (r *toGroupViewClassDAL) rows(d *WAPCounterDataset) (*WAPCounterRows, error) {
	tables, err := r.op("tables", "", func() (any, error) { return d.Tables, nil })
	if err != nil {
		return nil, err
	}
	t := tables.(*WAPCounterTables)
	if t == nil {
		return nil, legacy.ErrCLRNullString
	}
	v, err := r.op("table", "0", func() (any, error) {
		if len(t.Values) == 0 {
			return nil, &WAPCounterDataIndexError{Collection: "tables", Index: 0}
		}
		return t.Values[0], nil
	})
	if err != nil {
		return nil, err
	}
	table := v.(*WAPCounterTable)
	if table == nil {
		return nil, legacy.ErrCLRNullString
	}
	v, err = r.op("rows", "", func() (any, error) { return table.Rows, nil })
	if err != nil {
		return nil, err
	}
	rows := v.(*WAPCounterRows)
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	return rows, nil
}

func (r *toGroupViewClassDAL) mapDataset(d *WAPCounterDataset) (result *WAPClassList, err error) {
	if d == nil {
		return nil, nil
	}
	v, err := r.op("tables", "", func() (any, error) { return d.Tables, nil })
	if err != nil {
		return nil, err
	}
	tables := v.(*WAPCounterTables)
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	v, err = r.op("count", "tables", func() (any, error) { return len(tables.Values), nil })
	if err != nil || v.(int) == 0 {
		return nil, err
	}
	rows, err := r.rows(d)
	if err != nil {
		return nil, err
	}
	v, err = r.op("count", "rows", func() (any, error) { return len(rows.Values), nil })
	if err != nil || v.(int) == 0 {
		return nil, err
	}
	rows, err = r.rows(d)
	if err != nil {
		return nil, err
	}
	v, err = r.op("get-enumerator", "", func() (any, error) {
		if r.p.GetEnumerator != nil {
			return r.p.GetEnumerator(rows)
		}
		return &wapSmallTypeRowsEnumerator{rows: rows, index: -1}, nil
	})
	if err != nil {
		return nil, err
	}
	enumerator, _ := v.(WAPToGroupViewClassEnumerator)
	// Acquisition is outside finally; an optional Dispose failure replaces the mapping error.
	defer func() {
		if !wapNullModelReference(enumerator) {
			if disposable, ok := enumerator.(interface{ Dispose() error }); ok {
				if _, e := r.op("dispose", "", func() (any, error) { return nil, disposable.Dispose() }); e != nil {
					result, err = nil, e
				}
			}
		}
	}()
	list := r.list
	for {
		v, err := r.op("move-next", "", func() (any, error) {
			if wapNullModelReference(enumerator) {
				return nil, legacy.ErrCLRNullString
			}
			return enumerator.MoveNext()
		})
		if err != nil {
			return nil, err
		}
		if !v.(bool) {
			return list, nil
		}
		current, err := r.op("current", "", enumerator.Current)
		if err != nil {
			return nil, err
		}
		row, ok := current.(*WAPCounterRow)
		if current != nil && !ok {
			return nil, &WAPSmallTypeInvalidCastError{}
		}
		if _, err = r.op("new-model", "", func() (any, error) { r.model = NewWAPClassModel(); return r.model, nil }); err != nil {
			return nil, err
		}
		if r.p.NewModel != nil {
			r.p.NewModel(r.model)
		}
		if err := r.assign(row); err != nil {
			return nil, err
		}
		if _, err = r.op("add", "", func() (any, error) { list.Rows = append(list.Rows, r.model); return r.model, nil }); err != nil {
			return nil, err
		}
	}
}

func (r *toGroupViewClassDAL) assign(row *WAPCounterRow) error {
	for _, f := range []struct{ name, kind string }{
		{"classid", "number"}, {"childid", "number"}, {"userid", "number"}, {"classname", "text"}, {"typeid", "number"}, {"position", "position"},
		{"smallimg", "text"}, {"siteimg", "text"}, {"sitelist", "number"}, {"siterowremark", "text"}, {"sitedowntip", "text"},
		{"hits", "number"}, {"articlenum", "number"}, {"adminusername", "text"}, {"introduce", "text"}, {"rank", "number"},
		{"creatdate", "date"}, {"ismodel", "number"}, {"ishidden", "number"}, {"password", "text"}, {"needMoney", "text"},
		{"subMoney", "text"}, {"allowUser", "text"}, {"topicID", "text"}, {"bbsFace", "text"}, {"bbsType", "text"},
		{"typeName", "text"}, {"typePath", "text"}, {"total", "required-number"},
	} {
		var text legacy.Text
		if f.kind == "position" {
			value, err := r.cell(row, f.name)
			if err != nil {
				return err
			}
			if value == nil {
				text = legacy.TextFromString("left")
			} else {
				// The getter is evaluated a second time. DBNull is not object null.
				text, err = r.cellText(row, f.name)
				if err != nil {
					return err
				}
			}
		} else {
			var err error
			text, err = r.cellText(row, f.name)
			if err != nil {
				return err
			}
			if f.kind == "number" || f.kind == "date" {
				if text != nil && len(text) == 0 {
					continue
				}
				text, err = r.cellText(row, f.name)
				if err != nil {
					return err
				}
			}
		}
		if f.kind == "text" || f.kind == "position" {
			if _, err := r.op("set-text", f.name, func() (any, error) {
				m := r.model
				switch f.name {
				case "classname":
					m.Name = text
				case "position":
					m.Position = text
				case "smallimg":
					m.SmallImg = text
				case "siteimg":
					m.SiteImg = text
				case "siterowremark":
					m.RowRemark = text
				case "sitedowntip":
					m.DownTip = text
				case "adminusername":
					m.Admin = text
				case "introduce":
					m.Introduce = text
				case "password":
					m.Password = text
				case "needMoney":
					m.NeedMoney = text
				case "subMoney":
					m.SubMoney = text
				case "allowUser":
					m.AllowUser = text
				case "topicID":
					m.TopicID = text
				case "bbsFace":
					m.BBSFace = text
				case "bbsType":
					m.BBSType = text
				case "typeName":
					m.TypeName = text
				case "typePath":
					m.TypePath = text
				}
				return text, nil
			}); err != nil {
				return err
			}
		} else if f.kind == "date" {
			v, err := r.op("parse-date", f.name, func() (any, error) {
				if r.p.Formatting.ParseDate == nil {
					return nil, toGroupViewClassPending("DateTime.Parse")
				}
				return r.p.Formatting.ParseDate(text)
			})
			if err != nil {
				return err
			}
			date := v.(legacy.CLRDateTimeValue)
			if _, err = r.op("set-date", f.name, func() (any, error) {
				if err := date.Validate(); err != nil {
					return nil, err
				}
				civil := time.Unix(date.Ticks/10000000-62135596800, date.Ticks%10000000*100).UTC()
				r.model.Created = time.Date(civil.Year(), civil.Month(), civil.Day(), civil.Hour(), civil.Minute(), civil.Second(), civil.Nanosecond(), legacy.Shanghai())
				return date, nil
			}); err != nil {
				return err
			}
		} else {
			v, err := r.op("parse-number", f.name, func() (any, error) {
				if r.p.Formatting.ParseInt64 == nil {
					return nil, toGroupViewClassPending("Int64.Parse")
				}
				return r.p.Formatting.ParseInt64(text)
			})
			if err != nil {
				return err
			}
			number := v.(int64)
			if _, err = r.op("set-number", f.name, func() (any, error) {
				m := r.model
				switch f.name {
				case "classid":
					m.ClassID = number
				case "childid":
					m.ParentID = number
				case "userid":
					m.UserID = number
				case "typeid":
					m.TypeID = number
				case "sitelist":
					m.SiteList = number
				case "hits":
					m.Hits = number
				case "articlenum":
					m.ArticleNum = number
				case "rank":
					m.Rank = number
				case "ismodel":
					m.IsModel = number
				case "ishidden":
					m.IsHidden = number
				case "total":
					m.Total = number
				}
				return strconv.FormatInt(number, 10), nil
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
