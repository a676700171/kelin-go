package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

// The restored layout's reply-ranking DAL has a different projection and
// mapping order. Keep its extra fields out of the original 33-field model.
type WAPBBSReModel struct {
	*WAPBBSModel
	BookImg      legacy.Text `json:"book_img"`
	MarkSixBetID int64       `json:"MarkSixBetID"`
	MarkSixWin   int64       `json:"MarkSixWin"`
}

type WAPBBSReDatasetOptions struct {
	Formatting WAPCounterFormatting
	Observe    func(*WAPBBSListDatasetEvent) error
	NewModel   func(*WAPBBSReModel)
}

func MapWAPBBSReList(dataset *WAPBBSListDataset) ([]*WAPBBSReModel, error) {
	return MapWAPBBSReDataset(dataset, WAPBBSReDatasetOptions{Formatting: WAPBBSListFormattingZhCN()})
}

func wapBBSReSetText(p wapBBSListMapper, name string, target *legacy.Text, value legacy.Text) error {
	_, err := wapBBSObserved(p, "set-text", name, func() (legacy.Text, error) {
		*target = value
		return value, nil
	}, func(e *WAPBBSListDatasetEvent, v legacy.Text) { e.Text = v })
	return err
}

func wapBBSReNumber(p wapBBSListMapper, row *WAPCounterRow, name string, target *int64, optional bool) error {
	if optional {
		v, err := p.cell(row, name)
		if err != nil {
			return err
		}
		if v != nil && len(v) == 0 {
			return nil
		}
	}
	v, err := p.cell(row, name)
	if err != nil {
		return err
	}
	event, err := p.begin("parse-number", "")
	if err != nil {
		return err
	}
	event.Text = v
	n, err := p.options.Formatting.ParseInt64(v)
	if err != nil {
		return err
	}
	event.Number, event.Completed = strconv.FormatInt(n, 10), true
	_, err = wapBBSObserved(p, "set-number", name, func() (int64, error) {
		*target = n
		return n, nil
	}, func(e *WAPBBSListDatasetEvent, v int64) { e.Number = strconv.FormatInt(v, 10) })
	return err
}

func wapBBSReMapRow(p wapBBSListMapper, row *WAPCounterRow, m *WAPBBSReModel) error {
	for _, field := range []struct {
		name string
		kind byte
	}{{"book_classid", 'n'}, {"classname", 't'}, {"id", 'n'}} {
		if err := p.assign(row, m.WAPBBSModel, field.name, field.kind, false); err != nil {
			return err
		}
	}
	title, err := p.cell(row, "book_title")
	if err != nil {
		return err
	}
	title, err = wapBBSObserved(p, "replace-text", "book_title", func() (legacy.Text, error) {
		if title == nil {
			return nil, legacy.ErrCLRNullString
		}
		return title.Replace("[img]face/", "[img]/bbs/face/"), nil
	}, func(e *WAPBBSListDatasetEvent, v legacy.Text) { e.Text = v })
	if err != nil {
		return err
	}
	if err = wapBBSReSetText(p, "book_title", &m.BookTitle, title); err != nil {
		return err
	}
	for _, field := range []struct {
		name string
		kind byte
	}{{"book_click", 'n'}, {"book_date", 'd'}, {"book_re", 'n'}, {"book_author", 't'}, {"book_pub", 't'}} {
		if err = p.assign(row, m.WAPBBSModel, field.name, field.kind, false); err != nil {
			return err
		}
	}
	pub, err := wapBBSObserved(p, "get-text", "book_pub", func() (legacy.Text, error) {
		return m.BookPub, nil
	}, func(e *WAPBBSListDatasetEvent, v legacy.Text) { e.Text = v })
	if err != nil {
		return err
	}
	trimmed, err := wapBBSObserved(p, "trim-text", "book_pub", func() (legacy.Text, error) {
		if pub == nil {
			return nil, legacy.ErrCLRNullString
		}
		return pub.Trim(), nil
	}, func(e *WAPBBSListDatasetEvent, v legacy.Text) { e.Text = v })
	if err != nil {
		return err
	}
	if len(trimmed) == 0 {
		if err = wapBBSReSetText(p, "book_pub", &m.BookPub, legacy.TextFromString("0")); err != nil {
			return err
		}
	}
	for _, name := range []string{"book_top", "book_good"} {
		if err = p.assign(row, m.WAPBBSModel, name, 'n', false); err != nil {
			return err
		}
	}
	if err = wapBBSReNumber(p, row, "suport", &m.Suport, false); err != nil {
		return err
	}
	if err = wapBBSReNumber(p, row, "oppose", &m.Oppose, false); err != nil {
		return err
	}
	for _, name := range []string{"topic", "islock", "ischeck", "isVote", "sendMoney", "isdown", "freeMoney"} {
		if err = p.assign(row, m.WAPBBSModel, name, 'n', true); err != nil {
			return err
		}
	}
	img, err := p.cell(row, "book_img")
	if err != nil {
		return err
	}
	if err = wapBBSReSetText(p, "book_img", &m.BookImg, img); err != nil {
		return err
	}
	if err = wapBBSReNumber(p, row, "MarkSixBetID", &m.MarkSixBetID, true); err != nil {
		return err
	}
	return wapBBSReNumber(p, row, "MarkSixWin", &m.MarkSixWin, true)
}

// Source-derived from the new package's seven-argument GetListVo. This is a
// separate mapping profile, not a replacement for the original DAL oracle.
func MapWAPBBSReDataset(dataset *WAPBBSListDataset, options WAPBBSReDatasetOptions) (result []*WAPBBSReModel, err error) {
	if options.Formatting.ParseInt64 == nil {
		options.Formatting.ParseInt64 = func(legacy.Text) (int64, error) {
			return 0, counterDatasetPending("reply-list Int64.Parse formatting")
		}
	}
	if options.Formatting.ParseDate == nil {
		options.Formatting.ParseDate = func(legacy.Text) (legacy.CLRDateTimeValue, error) {
			return legacy.CLRDateTimeValue{}, counterDatasetPending("reply-list DateTime.Parse formatting")
		}
	}
	p := wapBBSListMapper{
		options: WAPBBSListDatasetOptions{Formatting: options.Formatting, Observe: options.Observe},
		steps:   WAPCounterDatasetSteps(options.Formatting),
	}
	if dataset == nil {
		return nil, nil
	}
	_, err = wapBBSObserved(p, "tables", "", func() (any, error) { return p.steps.Tables(dataset) }, nil)
	if err != nil {
		return nil, err
	}
	if dataset.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	count, err := wapBBSObserved(p, "count", "", func() (int, error) { return len(dataset.Tables.Values), nil }, func(e *WAPBBSListDatasetEvent, n int) { e.Number = strconv.Itoa(n) })
	if err != nil || count == 0 {
		return nil, err
	}
	readRows := func() (*WAPCounterRows, error) {
		ts, e := wapBBSObserved(p, "tables", "", func() (any, error) { return p.steps.Tables(dataset) }, nil)
		if e != nil {
			return nil, e
		}
		if ts.(*WAPCounterTables) == nil {
			return nil, legacy.ErrCLRNullString
		}
		t, e := wapBBSObserved(p, "table", "", func() (any, error) { return p.steps.Table(ts, 0) }, func(e *WAPBBSListDatasetEvent, _ any) { e.Number = "0" })
		if e != nil {
			return nil, e
		}
		if t.(*WAPCounterTable) == nil {
			return nil, legacy.ErrCLRNullString
		}
		r, e := wapBBSObserved(p, "rows", "", func() (any, error) { return p.steps.Rows(t) }, nil)
		if e != nil {
			return nil, e
		}
		return r.(*WAPCounterRows), nil
	}
	rows, err := readRows()
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	rowCount, err := wapBBSObserved(p, "count", "", func() (int32, error) { return p.steps.Count(rows) }, func(e *WAPBBSListDatasetEvent, n int32) { e.Number = strconv.FormatInt(int64(n), 10) })
	if err != nil || rowCount == 0 {
		return nil, err
	}
	rows, err = readRows()
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	_, err = wapBBSObserved(p, "get-enumerator", "", func() (bool, error) { return true, nil }, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, disposeErr := wapBBSObserved(p, "dispose", "", func() (bool, error) { return true, nil }, nil)
		if disposeErr != nil {
			result, err = nil, disposeErr
		}
	}()
	for index := 0; ; index++ {
		hasRow, e := wapBBSObserved(p, "move-next", "", func() (bool, error) { return index < len(rows.Values), nil }, func(e *WAPBBSListDatasetEvent, b bool) {
			if b {
				e.Number = "1"
			} else {
				e.Number = "0"
			}
		})
		if e != nil {
			return nil, e
		}
		if !hasRow {
			return result, nil
		}
		row, e := wapBBSObserved(p, "current", "", func() (*WAPCounterRow, error) { return rows.Values[index], nil }, nil)
		if e != nil {
			return nil, e
		}
		m, e := wapBBSObserved(p, "new-model", "", func() (*WAPBBSReModel, error) {
			return &WAPBBSReModel{WAPBBSModel: NewWAPBBSModel()}, nil
		}, nil)
		if e != nil {
			return nil, e
		}
		if options.NewModel != nil {
			options.NewModel(m)
		}
		if e = wapBBSReMapRow(p, row, m); e != nil {
			return nil, e
		}
		_, e = wapBBSObserved(p, "add", "", func() (bool, error) { result = append(result, m); return true, nil }, nil)
		if e != nil {
			return nil, e
		}
	}
}
