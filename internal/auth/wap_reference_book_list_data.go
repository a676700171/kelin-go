package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPReferenceBookListData = WAPReferenceBookData

// Only the reference DAL's three additional list fields are assigned here.
// The retained mapper completes its old fields first and owns iteration/Add.
func assignWAPReferenceBookListData(row *WAPCounterRow, data *WAPReferenceBookData, options WAPBBSListDatasetOptions) error {
	if data == nil {
		return legacy.ErrCLRNullString
	}
	p := wapBBSListMapper{options: options, steps: WAPCounterDatasetSteps(options.Formatting)}
	image, err := p.cell(row, "book_img")
	if err != nil {
		return err
	}
	_, err = wapBBSObserved(p, "set-text", "book_img", func() (legacy.Text, error) {
		data.BookImg = image
		return image, nil
	}, func(e *WAPBBSListDatasetEvent, value legacy.Text) { e.Text = value })
	if err != nil {
		return err
	}
	for _, field := range []struct {
		name string
		slot *int64
	}{{"MarkSixBetID", &data.MarkSixBetID}, {"MarkSixWin", &data.MarkSixWin}} {
		value, err := p.cell(row, field.name)
		if err != nil {
			return err
		}
		if value != nil && len(value) == 0 {
			continue
		}
		value, err = p.cell(row, field.name)
		if err != nil {
			return err
		}
		event, err := p.begin("parse-number", "")
		if err != nil {
			return err
		}
		event.Text = value
		if options.Formatting.ParseInt64 == nil {
			return wapBookListPending("reference list Int64.Parse")
		}
		number, err := options.Formatting.ParseInt64(value)
		if err != nil {
			return err
		}
		event.Number, event.Completed = strconv.FormatInt(number, 10), true
		_, err = wapBBSObserved(p, "set-number", field.name, func() (int64, error) {
			*field.slot = number
			return number, nil
		}, func(e *WAPBBSListDatasetEvent, value int64) { e.Number = strconv.FormatInt(value, 10) })
		if err != nil {
			return err
		}
	}
	return nil
}

// Store sidecars on the same list object returned to the caller/cache, never in
// a process-wide model registry. Failed collections do not escape the mapper.
func MapWAPReferenceBBSListDataset(dataset *WAPBBSListDataset, top bool, options WAPBBSListDatasetOptions) (*WAPBBSList, error) {
	list := &WAPBBSList{referenceData: make(map[*WAPBBSModel]*WAPReferenceBookListData)}
	prior := options.BeforeAdd
	options.BeforeAdd = func(row *WAPCounterRow, model *WAPBBSModel) error {
		data := &WAPReferenceBookData{}
		list.referenceData[model] = data
		if err := assignWAPReferenceBookListData(row, data, options); err != nil {
			return err
		}
		if prior != nil {
			return prior(row, model)
		}
		return nil
	}
	rows, err := MapWAPBBSListDataset(dataset, top, options)
	if err != nil || rows == nil {
		return nil, err
	}
	list.Rows = rows
	return list, nil
}

func ReadWAPReferenceBookListData(list *WAPBBSList, model *WAPBBSModel) (*WAPReferenceBookListData, error) {
	if list == nil || model == nil {
		return nil, legacy.ErrCLRNullString
	}
	if data := list.referenceData[model]; data != nil {
		return data, nil
	}
	return nil, wapBookListPending("reference list row data was not loaded")
}

func ReadWAPReferenceBookListMarkSixWin(s *WAPBookListState, model *WAPBBSModel) (int64, error) {
	if s == nil || model == nil {
		return 0, legacy.ErrCLRNullString
	}
	for _, list := range []*WAPBBSList{s.List, s.ListTop} {
		if list != nil {
			if data := list.referenceData[model]; data != nil {
				return data.MarkSixWin, nil
			}
		}
	}
	return 0, wapBookListPending("reference list row data was not loaded")
}
