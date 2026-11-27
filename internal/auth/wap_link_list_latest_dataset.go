package auth

import (
	"math"

	"kelin-go/internal/legacy"
)

// Latest GetListVo reads book_img after smalltype and before List.Add. The
// retained mapper remains unchanged; later-row failures retain the same prefix.
func MapWAPLinkListLatestDataset(dataset *WAPLinkListDataset, p WAPLinkListMapperSteps) (result []*WAPLinkModel, err error) {
	return mapWAPLinkListLatestDataset(nil, dataset, p)
}

func mapWAPLinkListLatestDataset(buffer *WAPLinkListBuffer, dataset *WAPLinkListDataset, p WAPLinkListMapperSteps) (result []*WAPLinkModel, err error) {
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
		image, e := read("book_img")
		if e != nil {
			return nil, e
		}
		model.Image = image
		list = append(list, model)
		if buffer != nil {
			buffer.Values = list
		}
	}
}
