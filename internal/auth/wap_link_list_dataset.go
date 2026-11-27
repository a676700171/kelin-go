package auth

import (
	"fmt"
	"math"

	"kelin-go/internal/legacy"
)

// Only the DataSet collection storage is shared. Link has its own ordered
// GetListVo mapper; it must not read the additional GetModel/view fields.
type WAPLinkListDataset = WAPCounterDataset
type WAPLinkListInt16 struct{ Value int16 }
type WAPLinkListEnumerator struct {
	MoveNext func() (bool, error)
	Current  func() (*WAPCounterRow, error)
	Dispose  func() error
}

type WAPLinkListMapperSteps struct {
	Enumerator func(*WAPCounterRows) (*WAPLinkListEnumerator, error)
	NewModel   func() (*WAPLinkModel, error)
	Cell       func(*WAPCounterRow, string) (any, error)
	ToString   func(any) (legacy.Text, error)
	ParseInt64 func(legacy.Text) (int64, error)
	ParseDate  func(legacy.Text) (legacy.CLRDateTimeValue, error)
}

type WAPLinkListColumnError struct{ Name string }

func (e *WAPLinkListColumnError) Error() string {
	return "original Link column was not found: " + e.Name
}
func (*WAPLinkListColumnError) CLRType() string { return "System.ArgumentException" }

func linkListMapperPending(stage string) error {
	return fmt.Errorf("%w: GetListVo %s", ErrWAPLinkPending, stage)
}

func WAPLinkListDatasetSteps(format WAPCounterFormatting) WAPLinkListMapperSteps {
	return WAPLinkListMapperSteps{
		Enumerator: func(rows *WAPCounterRows) (*WAPLinkListEnumerator, error) {
			if rows == nil {
				return nil, legacy.ErrCLRNullString
			}
			index := -1
			return &WAPLinkListEnumerator{
				MoveNext: func() (bool, error) { index++; return index < len(rows.Values), nil },
				Current: func() (*WAPCounterRow, error) {
					if index < 0 || index >= len(rows.Values) {
						return nil, &WAPCounterDataIndexError{Collection: "rows", Index: int32(index)}
					}
					return rows.Values[index], nil
				},
			}, nil
		},
		NewModel: func() (*WAPLinkModel, error) { return &WAPLinkModel{}, nil },
		Cell: func(row *WAPCounterRow, name string) (any, error) {
			if row == nil {
				return nil, legacy.ErrCLRNullString
			}
			cell, ok := row.Cells[name]
			if !ok {
				return nil, &WAPLinkListColumnError{Name: name}
			}
			return cell, nil
		},
		ToString: func(v any) (legacy.Text, error) {
			switch value := v.(type) {
			case *WAPCountDBNull:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.Text{}, nil
			case *WAPCountString:
				if value == nil || value.Value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return value.Value, nil
			case *WAPCountInt64:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				if format.Int64Text == nil {
					return nil, linkListMapperPending("Int64.ToString")
				}
				return format.Int64Text(value.Value)
			case *WAPCounterInt32:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				if format.Int32Text == nil {
					return nil, linkListMapperPending("Int32.ToString")
				}
				return format.Int32Text(value.Value)
			case *WAPLinkListInt16:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				if format.Int32Text == nil {
					return nil, linkListMapperPending("Int16.ToString")
				}
				return format.Int32Text(int32(value.Value))
			case *WAPCounterDateTime:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				if format.DateText == nil {
					return nil, linkListMapperPending("DateTime.ToString")
				}
				return format.DateText(value.Value)
			case nil:
				return nil, legacy.ErrCLRNullString
			default:
				return nil, linkListMapperPending("boxed CLR cell.ToString")
			}
		},
		ParseInt64: format.ParseInt64, ParseDate: format.ParseDate,
	}
}

func MapWAPLinkListDataset(dataset *WAPLinkListDataset, p WAPLinkListMapperSteps) (result []*WAPLinkModel, err error) {
	return mapWAPLinkListDataset(nil, dataset, p)
}

func mapWAPLinkListDataset(buffer *WAPLinkListBuffer, dataset *WAPLinkListDataset, p WAPLinkListMapperSteps) (result []*WAPLinkModel, err error) {
	if dataset == nil {
		return nil, nil
	}
	if dataset.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(dataset.Tables.Values) == 0 {
		return nil, nil
	}
	table := dataset.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	rows := table.Rows
	if len(rows.Values) > math.MaxInt32 {
		return nil, linkListMapperPending("DataRowCollection capacity")
	}
	if len(rows.Values) == 0 {
		return nil, nil
	}
	if p.Enumerator == nil {
		return nil, linkListMapperPending("GetEnumerator")
	}
	enumerator, e := p.Enumerator(rows)
	if e != nil {
		return nil, e
	}
	if enumerator == nil {
		return nil, legacy.ErrCLRNullString
	}
	defer func() {
		if enumerator.Dispose != nil {
			if e := enumerator.Dispose(); e != nil {
				result, err = nil, e
			}
		}
	}()
	var list []*WAPLinkModel
	if buffer == nil {
		list = make([]*WAPLinkModel, 0)
	} else {
		list = buffer.Values
	}
	for {
		if enumerator.MoveNext == nil {
			return nil, linkListMapperPending("MoveNext")
		}
		next, e := enumerator.MoveNext()
		if e != nil {
			return nil, e
		}
		if !next {
			return list, nil
		}
		if enumerator.Current == nil {
			return nil, linkListMapperPending("Current")
		}
		row, e := enumerator.Current()
		if e != nil {
			return nil, e
		}
		if p.NewModel == nil {
			return nil, linkListMapperPending("new wap_link_Model")
		}
		model, e := p.NewModel()
		if e != nil {
			return nil, e
		}
		read := func(name string) (legacy.Text, error) {
			if p.Cell == nil {
				return nil, linkListMapperPending("DataRow.Item")
			}
			cell, e := p.Cell(row, name)
			if e != nil {
				return nil, e
			}
			if p.ToString == nil {
				return nil, linkListMapperPending("cell.ToString")
			}
			return p.ToString(cell)
		}
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		for _, field := range []struct {
			name   string
			number *int64
			text   *legacy.Text
			date   *legacy.CLRDateTimeValue
		}{
			{"userid", &model.UserID, nil, nil}, {"book_classid", &model.ClassID, nil, nil}, {"classname", nil, &model.ClassName, nil},
			{"id", &model.ID, nil, nil}, {"book_title", nil, &model.Title, nil}, {"book_re", &model.Re, nil, nil}, {"book_click", &model.Click, nil, nil},
			{"book_date", nil, nil, &model.BookDate}, {"book_good", &model.Good, nil, nil}, {"book_top", &model.Top, nil, nil}, {"ishidden", &model.Hidden, nil, nil},
		} {
			value, e := read(field.name)
			if e != nil {
				return nil, e
			}
			switch {
			case field.number != nil:
				if p.ParseInt64 == nil {
					return nil, linkListMapperPending("long.Parse")
				}
				n, e := p.ParseInt64(value)
				if e != nil {
					return nil, e
				}
				*field.number = n
			case field.text != nil:
				*field.text = value
			case field.date != nil:
				if p.ParseDate == nil {
					return nil, linkListMapperPending("DateTime.Parse")
				}
				date, e := p.ParseDate(value)
				if e != nil {
					return nil, e
				}
				*field.date = date
			}
		}
		small, e := read("smalltype")
		if e != nil {
			return nil, e
		}
		if !textEqual(small, "") {
			small, e = read("smalltype")
			if e != nil {
				return nil, e
			}
			if p.ParseInt64 == nil {
				return nil, linkListMapperPending("smalltype long.Parse")
			}
			n, e := p.ParseInt64(small)
			if e != nil {
				return nil, e
			}
			model.SmallType = n
		}
		list = append(list, model)
		if buffer != nil {
			buffer.Values = list
		}
	}
}
