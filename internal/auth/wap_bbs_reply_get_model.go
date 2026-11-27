package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

// GetModel projects thirteen columns, unlike the full list: ischeck remains
// its constructor zero, while HangBiaoShi is explicitly assigned.
func MapWAPBBSReplyModelDataset(dataset *WAPCounterDataset, model *WAPBBSReplyModel, options WAPBBSReplyDatasetOptions) (*WAPBBSReplyModel, error) {
	if dataset == nil || model == nil {
		return nil, legacy.ErrCLRNullString
	}
	r := wapBBSReplyMapper{options: options, model: model}
	rows, err := r.readRows(dataset)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(rows.Values) == 0 {
		return nil, nil
	}
	row := rows.Values[0]
	for _, field := range []struct {
		name     string
		kind     byte
		optional bool
	}{
		{"id", 'n', true}, {"devid", 't', false}, {"userid", 'n', true},
		{"nickname", 't', false}, {"classid", 'n', true}, {"bookid", 'n', true},
		{"content", 't', false}, {"redate", 'd', true}, {"myGetMoney", 'n', true},
		{"book_top", 'n', true}, {"HangBiaoShi", 'n', true}, {"isdown", 'n', true}, {"reply", 'n', true},
	} {
		if field.name != "HangBiaoShi" {
			if err := r.assign(row, field.name, field.kind, field.optional); err != nil {
				return nil, err
			}
			continue
		}
		text, err := r.cell(row, field.name)
		if err != nil {
			return nil, err
		}
		if text != nil && len(text) == 0 {
			continue
		}
		text, err = r.cell(row, field.name)
		if err != nil {
			return nil, err
		}
		var value int64
		if err := r.op("parse-number", "", func(e *WAPBBSReplyEvent) (err error) {
			e.Text = text
			if options.Formatting.ParseInt64 == nil {
				return wapBBSReplyPending("Int64.Parse")
			}
			value, err = options.Formatting.ParseInt64(text)
			return err
		}); err != nil {
			return nil, err
		}
		if err := r.op("set-number", field.name, func(e *WAPBBSReplyEvent) error {
			model.HangBiaoShi = value
			e.Number = strconv.FormatInt(value, 10)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return model, nil
}
