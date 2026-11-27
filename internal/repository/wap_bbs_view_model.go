package repository

import (
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapBBSViewModelColumns = "id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,ischeck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,HangBiaoShi,makerid,viewtype,viewmoney,freeMoney,freeLeftMoney,freeRule"
const wapBBSViewModelOriginalSQL = "select  top 1 " + wapBBSViewModelColumns + " from wap_bbs  where id=@id "

type WAPBBSViewModelOptions struct {
	reference  *auth.WAPReferenceBookModel
	Formatting auth.WAPCounterFormatting
	Observe    func(*auth.WAPBBSListDatasetEvent) error
	NewModel   func(*auth.WAPBBSModel)
}

type wapBBSViewModelMapper struct {
	options WAPBBSViewModelOptions
	steps   auth.WAPCounterMapperSteps
	dataset *auth.WAPCounterDataset
}

func (p wapBBSViewModelMapper) begin(stage, name string) (*auth.WAPBBSListDatasetEvent, error) {
	e := &auth.WAPBBSListDatasetEvent{Stage: stage, Name: name}
	if p.options.Observe != nil {
		if err := p.options.Observe(e); err != nil {
			return e, err
		}
	}
	return e, nil
}

func viewModelObserved[T any](p wapBBSViewModelMapper, stage, name string, action func(*auth.WAPBBSListDatasetEvent) (T, error)) (T, error) {
	var zero T
	e, err := p.begin(stage, name)
	if err != nil {
		return zero, err
	}
	v, err := action(e)
	if err == nil {
		e.Completed = true
	}
	return v, err
}

func (p wapBBSViewModelMapper) rows() (*auth.WAPCounterRows, error) {
	if p.dataset == nil {
		return nil, legacy.ErrCLRNullString
	}
	ts, err := viewModelObserved(p, "tables", "", func(*auth.WAPBBSListDatasetEvent) (any, error) { return p.steps.Tables(p.dataset) })
	if err != nil {
		return nil, err
	}
	if ts.(*auth.WAPCounterTables) == nil {
		return nil, legacy.ErrCLRNullString
	}
	t, err := viewModelObserved(p, "table", "", func(e *auth.WAPBBSListDatasetEvent) (any, error) { e.Number = "0"; return p.steps.Table(ts, 0) })
	if err != nil {
		return nil, err
	}
	if t.(*auth.WAPCounterTable) == nil {
		return nil, legacy.ErrCLRNullString
	}
	r, err := viewModelObserved(p, "rows", "", func(*auth.WAPBBSListDatasetEvent) (any, error) { return p.steps.Rows(t) })
	if err != nil {
		return nil, err
	}
	return r.(*auth.WAPCounterRows), nil
}

func viewModelASCIIEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'Z' {
			x += 'a' - 'A'
		}
		if y >= 'A' && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// Every original optional field evaluates Tables[0].Rows[0] twice. Do not
// cache the row: the observer also verifies failures and partial setter state.
func (p wapBBSViewModelMapper) cell(name string) (legacy.Text, error) {
	rows, err := p.rows()
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	r, err := viewModelObserved(p, "row", "", func(e *auth.WAPBBSListDatasetEvent) (any, error) { e.Number = "0"; return p.steps.Row(rows, 0) })
	if err != nil {
		return nil, err
	}
	row := r.(*auth.WAPCounterRow)
	if row == nil {
		return nil, legacy.ErrCLRNullString
	}
	v, err := viewModelObserved(p, "cell", name, func(*auth.WAPBBSListDatasetEvent) (any, error) {
		if v, ok := row.Cells[name]; ok {
			return v, nil
		}
		var result any
		found := false
		for column, value := range row.Cells {
			if !viewModelASCIIEqual(column, name) {
				continue
			}
			if found {
				return nil, &auth.WAPBBSListAmbiguousColumnError{Name: name}
			}
			result, found = value, true
		}
		if !found {
			return nil, &auth.WAPCounterDataColumnError{Name: legacy.TextFromString(name)}
		}
		return result, nil
	})
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, legacy.ErrCLRNullString
	}
	return viewModelObserved(p, "to-string", "", func(e *auth.WAPBBSListDatasetEvent) (legacy.Text, error) {
		var text legacy.Text
		var err error
		switch value := v.(type) {
		case legacy.Text:
			text = value
		case *auth.WAPBBSListInt16:
			if value == nil {
				return nil, legacy.ErrCLRNullString
			}
			text = legacy.TextFromString(strconv.FormatInt(int64(value.Value), 10))
		case bool:
			if value {
				text = legacy.TextFromString("True")
			} else {
				text = legacy.TextFromString("False")
			}
		default:
			text, err = p.steps.ToString(v)
		}
		if err == nil {
			e.Text = text
		}
		return text, err
	})
}

type wapBBSViewModelField struct {
	name   string
	number *int64
	date   *legacy.CLRDateTimeValue
	text   *legacy.Text
}

func viewModelFields(m *auth.WAPBBSModel) []wapBBSViewModelField {
	return []wapBBSViewModelField{
		{name: "id", number: &m.ID}, {name: "userid", number: &m.UserID}, {name: "book_classid", number: &m.BookClassID},
		{name: "book_title", text: &m.BookTitle}, {name: "book_author", text: &m.BookAuthor}, {name: "book_pub", text: &m.BookPub}, {name: "book_content", text: &m.BookContent},
		{name: "book_re", number: &m.BookRe}, {name: "book_click", number: &m.BookClick}, {name: "book_date", date: &m.BookDate},
		{name: "book_good", number: &m.BookGood}, {name: "book_top", number: &m.BookTop}, {name: "sysid", number: &m.SysID}, {name: "reDate", date: &m.ReDate},
		{name: "reShow", number: &m.ReShow}, {name: "suport", number: &m.Suport}, {name: "oppose", number: &m.Oppose}, {name: "topic", number: &m.Topic},
		{name: "islock", number: &m.IsLock}, {name: "ischeck", number: &m.IsCheck}, {name: "isVote", number: &m.IsVote}, {name: "whylock", text: &m.WhyLock},
		{name: "sendMoney", number: &m.SendMoney}, {name: "hasMoney", number: &m.HasMoney}, {name: "isdown", number: &m.IsDown},
		{name: "smalltype", number: &m.SmallType}, {name: "HangBiaoShi", number: &m.HangBiaoShi}, {name: "viewtype", number: &m.ViewType},
		{name: "viewmoney", number: &m.ViewMoney}, {name: "freeMoney", number: &m.FreeMoney}, {name: "freeLeftMoney", number: &m.FreeLeftMoney}, {name: "freeRule", text: &m.FreeRule},
	}
}

func (p wapBBSViewModelMapper) assign(f wapBBSViewModelField) error {
	if f.text == nil {
		v, err := p.cell(f.name)
		if err != nil {
			return err
		}
		if v != nil && len(v) == 0 {
			return nil
		}
	}
	v, err := p.cell(f.name)
	if err != nil {
		return err
	}
	if p.options.reference != nil && f.name == "book_title" {
		if v == nil {
			return legacy.ErrCLRNullString
		}
		v = referenceBookTitle(v)
	}
	if f.number != nil {
		n, err := viewModelObserved(p, "parse-number", "", func(e *auth.WAPBBSListDatasetEvent) (int64, error) {
			e.Text = v
			n, err := p.options.Formatting.ParseInt64(v)
			if err == nil {
				e.Number = strconv.FormatInt(n, 10)
			}
			return n, err
		})
		if err != nil {
			return err
		}
		_, err = viewModelObserved(p, "set-number", f.name, func(e *auth.WAPBBSListDatasetEvent) (bool, error) {
			e.Number = strconv.FormatInt(n, 10)
			*f.number = n
			return true, nil
		})
		return err
	}
	if f.date != nil {
		d, err := viewModelObserved(p, "parse-date", "", func(e *auth.WAPBBSListDatasetEvent) (legacy.CLRDateTimeValue, error) {
			e.Text = v
			d, err := p.options.Formatting.ParseDate(v)
			if err == nil {
				e.Number = strconv.FormatInt(d.Ticks, 10)
			}
			return d, err
		})
		if err != nil {
			return err
		}
		_, err = viewModelObserved(p, "set-date", f.name, func(e *auth.WAPBBSListDatasetEvent) (bool, error) {
			e.Number = strconv.FormatInt(d.Ticks, 10)
			*f.date = d
			return true, nil
		})
		return err
	}
	_, err = viewModelObserved(p, "set-text", f.name, func(e *auth.WAPBBSListDatasetEvent) (bool, error) { e.Text = v; *f.text = v; return true, nil })
	return err
}

func runWAPBBSViewModel(query func() (*auth.WAPCounterDataset, error), options WAPBBSViewModelOptions) (*auth.WAPBBSModel, error) {
	p := wapBBSViewModelMapper{options: options, steps: auth.WAPCounterDatasetSteps(options.Formatting)}
	m, err := viewModelObserved(p, "new-model", "", func(*auth.WAPBBSListDatasetEvent) (*auth.WAPBBSModel, error) { return auth.NewWAPBBSModel(), nil })
	if err != nil {
		return nil, err
	}
	if options.NewModel != nil {
		options.NewModel(m)
	}
	if options.reference != nil {
		options.reference.Model = m
	}
	p.dataset, err = viewModelObserved(p, "query", "", func(*auth.WAPBBSListDatasetEvent) (*auth.WAPCounterDataset, error) { return query() })
	if err != nil {
		return nil, err
	}
	rows, err := p.rows()
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	count, err := viewModelObserved(p, "count", "", func(e *auth.WAPBBSListDatasetEvent) (int32, error) {
		n, err := p.steps.Count(rows)
		if err == nil {
			e.Number = strconv.FormatInt(int64(n), 10)
		}
		return n, err
	})
	if err != nil || count == 0 {
		return nil, err
	}
	for _, f := range viewModelFields(m) {
		if err := p.assign(f); err != nil {
			return nil, err
		}
	}
	if options.reference != nil {
		data := &options.reference.Data
		for _, f := range []wapBBSViewModelField{
			{name: "myGetMoney", number: &data.MyGetMoney},
			{name: "book_img", text: &data.BookImg},
			{name: "MarkSixBetID", number: &data.MarkSixBetID},
			{name: "MarkSixWin", number: &data.MarkSixWin},
		} {
			if err := p.assign(f); err != nil {
				return nil, err
			}
		}
	}
	return m, nil
}

func (b *WAPBBSListBLL) GetModel(id int64) (*auth.WAPBBSModel, error) {
	connection, err := b.connection()
	if err != nil {
		return nil, err
	}
	return runWAPBBSViewModel(func() (*auth.WAPCounterDataset, error) { return connection.QueryWAPBBSViewModel(b.ctx, id) }, WAPBBSViewModelOptions{Formatting: auth.WAPBBSListFormattingZhCN()})
}
