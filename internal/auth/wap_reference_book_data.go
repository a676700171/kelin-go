package auth

import "kelin-go/internal/legacy"

// Optional data belongs to the reference profile, not to the old model's
// constructor or JSON contract. Keeping it on each row preserves cache identity.
type WAPReferenceBookData struct {
	MyGetMoney, MarkSixBetID, MarkSixWin int64
	BookImg                              legacy.Text
}

type WAPReferenceBookModel struct {
	Model *WAPBBSModel
	Data  WAPReferenceBookData
}

type WAPReferenceReplyData struct {
	Sex, City, HeadImg, IDName, IsOnline legacy.Text
	Money, Expr                          int64
}

func ReadWAPReferenceBookMoney(reference *WAPReferenceBookModel, m *WAPBBSModel) (int64, error) {
	if m == nil {
		return 0, legacy.ErrCLRNullString
	}
	if reference == nil || reference.Model != m {
		return 0, wapBookViewPending("reference book data was not loaded")
	}
	return reference.Data.MyGetMoney, nil
}

func ReadWAPReferenceReplyText(m *WAPBBSReplyModel, field string) (legacy.Text, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	if m.Reference == nil {
		return nil, wapBookViewPending("reference reply profile was not loaded")
	}
	switch field {
	case "sex":
		return m.Reference.Sex, nil
	case "headimg":
		return m.Reference.HeadImg, nil
	case "isonline":
		return m.Reference.IsOnline, nil
	case "idname":
		return m.Reference.IDName, nil
	case "city":
		return m.Reference.City, nil
	}
	return nil, wapBookViewPending("reference reply field " + field)
}

// The extra assignments follow the existing reply assignments, immediately
// before List.Add, in the newer DAL's GetListVo method.
func (r *wapBBSReplyMapper) assignReference(row *WAPCounterRow) error {
	r.model.Reference = &WAPReferenceReplyData{}
	for _, f := range []struct {
		name   string
		text   *legacy.Text
		number *int64
	}{
		{"sex", &r.model.Reference.Sex, nil}, {"city", &r.model.Reference.City, nil},
		{"money", nil, &r.model.Reference.Money}, {"expr", nil, &r.model.Reference.Expr},
		{"headimg", &r.model.Reference.HeadImg, nil}, {"idname", &r.model.Reference.IDName, nil},
		{"isonline", &r.model.Reference.IsOnline, nil},
	} {
		if f.number != nil {
			value, err := r.cell(row, f.name)
			if err != nil {
				return err
			}
			if value != nil && len(value) == 0 {
				continue
			}
		}
		value, err := r.cell(row, f.name)
		if err != nil {
			return err
		}
		if f.text != nil {
			*f.text = value
			continue
		}
		if r.options.Formatting.ParseInt64 == nil {
			return wapBBSReplyPending("reference Int64.Parse")
		}
		number, err := r.options.Formatting.ParseInt64(value)
		if err != nil {
			return err
		}
		*f.number = number
	}
	return nil
}

func WAPReferenceBBSReplyGetListVo(size, index int64, where, fields, order legacy.Text, total int64, typ int32, p WAPBBSReplyListSteps) (*WAPBBSReplyList, error) {
	return wapBBSReplyGetListVo(size, index, where, fields, order, total, typ, p, true)
}

// Top and ordinary reference lists share every row assignment, not paging I/O.
func MapWAPReferenceBBSReplyListDataset(dataset *WAPCounterDataset, options WAPBBSReplyDatasetOptions) (*WAPBBSReplyList, error) {
	r := wapBBSReplyMapper{reference: true, options: options}
	if err := r.newList(); err != nil {
		return nil, err
	}
	return r.mapDataset(dataset)
}
