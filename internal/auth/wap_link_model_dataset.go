package auth

import "kelin-go/internal/legacy"

type WAPLinkModelMapperSteps struct {
	NewModel   func() (*WAPLinkModel, error)
	Cell       func(*WAPCounterRow, string) (any, error)
	ToString   func(any) (legacy.Text, error)
	ParseInt64 func(legacy.Text) (int64, error)
	ParseDate  func(legacy.Text) (legacy.CLRDateTimeValue, error)
}

func WAPLinkModelDatasetSteps(format WAPCounterFormatting) WAPLinkModelMapperSteps {
	// Share boxed-cell operations, not GetListVo's projection/NULL policy.
	cells := WAPLinkListDatasetSteps(format)
	return WAPLinkModelMapperSteps{NewModel: cells.NewModel, Cell: cells.Cell, ToString: cells.ToString,
		ParseInt64: cells.ParseInt64, ParseDate: cells.ParseDate}
}

// GetModel constructs its model before querying and maps only the first row.
// Every optional numeric/date cell is read again after its nonempty test.
func MapWAPLinkModelDataset(model *WAPLinkModel, data *WAPCounterDataset, p WAPLinkModelMapperSteps) (*WAPLinkModel, error) {
	if data == nil || data.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(data.Tables.Values) == 0 {
		return nil, &WAPCounterDataIndexError{Collection: "tables", Index: 0}
	}
	table := data.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(table.Rows.Values) == 0 {
		return nil, nil
	}
	row := table.Rows.Values[0]
	read := func(name string) (legacy.Text, error) {
		if p.Cell == nil || p.ToString == nil {
			return nil, ErrWAPLinkPending
		}
		cell, err := p.Cell(row, name)
		if err != nil {
			return nil, err
		}
		return p.ToString(cell)
	}
	for _, name := range []string{
		"id", "userid", "book_classid", "book_title", "book_author", "book_pub", "book_content", "book_re", "book_click", "book_date",
		"book_good", "book_top", "ishidden", "last_time", "smalltype", "makerid", "HangBiaoShi",
	} {
		value, err := read(name)
		if err != nil {
			return nil, err
		}
		stringField := name == "book_title" || name == "book_author" || name == "book_pub" || name == "book_content"
		if !stringField && textEqual(value, "") {
			if name == "makerid" {
				if model == nil {
					return nil, legacy.ErrCLRNullString
				}
				model.MakerID = 0
			}
			continue
		}
		if !stringField {
			value, err = read(name)
			if err != nil {
				return nil, err
			}
		}
		switch name {
		case "book_title", "book_author", "book_pub", "book_content":
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name {
			case "book_title":
				model.Title = value
			case "book_author":
				model.Author = value
			case "book_pub":
				model.Pub = value
			case "book_content":
				model.Content = value
			}
		case "book_date", "last_time":
			if p.ParseDate == nil {
				return nil, ErrWAPLinkPending
			}
			date, err := p.ParseDate(value)
			if err != nil {
				return nil, err
			}
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			if name == "book_date" {
				model.BookDate = date
			} else {
				model.LastTime = date
			}
		default:
			if p.ParseInt64 == nil {
				return nil, ErrWAPLinkPending
			}
			n, err := p.ParseInt64(value)
			if err != nil {
				return nil, err
			}
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name {
			case "id":
				model.ID = n
			case "userid":
				model.UserID = n
			case "book_classid":
				model.ClassID = n
			case "book_re":
				model.Re = n
			case "book_click":
				model.Click = n
			case "book_good":
				model.Good = n
			case "book_top":
				model.Top = n
			case "ishidden":
				model.Hidden = n
			case "smalltype":
				model.SmallType = n
			case "makerid":
				model.MakerID = n
			case "HangBiaoShi":
				model.HangBiaoShi = n
			}
		}
	}
	return model, nil
}
