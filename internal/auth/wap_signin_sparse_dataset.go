package auth

import (
	"errors"
	"math"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninSparseMapperPending = errors.New("original signin sparse mapper dependency is pending")

type WAPSigninSparseDatasetOptions struct {
	Formatting WAPCounterFormatting
	Observe    func(*WAPBBSListDatasetEvent) error
}

type wapSigninSparseMapper struct {
	p    wapBBSListMapper
	data *WAPCounterDataset
}

func newWAPSigninSparseMapper(data *WAPCounterDataset, options WAPSigninSparseDatasetOptions) wapSigninSparseMapper {
	return wapSigninSparseMapper{data: data, p: wapBBSListMapper{
		options: WAPBBSListDatasetOptions{Formatting: options.Formatting, Observe: options.Observe},
		steps:   WAPCounterDatasetSteps(options.Formatting),
	}}
}

func (m wapSigninSparseMapper) tables() (*WAPCounterTables, error) {
	tables, err := wapBBSObserved(m.p, "tables", "", func() (any, error) { return m.p.steps.Tables(m.data) }, nil)
	if err != nil {
		return nil, err
	}
	return tables.(*WAPCounterTables), nil
}

func (m wapSigninSparseMapper) rows() (*WAPCounterRows, error) {
	tables, err := m.tables()
	if err != nil {
		return nil, err
	}
	table, err := wapBBSObserved(m.p, "table", "", func() (any, error) { return m.p.steps.Table(tables, 0) }, func(e *WAPBBSListDatasetEvent, _ any) { e.Number = "0" })
	if err != nil {
		return nil, err
	}
	rows, err := wapBBSObserved(m.p, "rows", "", func() (any, error) { return m.p.steps.Rows(table) }, nil)
	if err != nil {
		return nil, err
	}
	return rows.(*WAPCounterRows), nil
}

func (m wapSigninSparseMapper) rowCount() (int32, error) {
	rows, err := m.rows()
	if err != nil {
		return 0, err
	}
	return wapBBSObserved(m.p, "count", "", func() (int32, error) { return m.p.steps.Count(rows) }, func(e *WAPBBSListDatasetEvent, n int32) { e.Number = strconv.FormatInt(int64(n), 10) })
}

func (m wapSigninSparseMapper) start(protected bool) (bool, error) {
	if protected {
		if m.data == nil {
			return false, nil
		}
		tables, err := m.tables()
		if err != nil {
			return false, err
		}
		count, err := wapBBSObserved(m.p, "tables-count", "", func() (int32, error) {
			if tables == nil {
				return 0, legacy.ErrCLRNullString
			}
			if len(tables.Values) > math.MaxInt32 {
				return 0, ErrWAPSigninSparseMapperPending
			}
			return int32(len(tables.Values)), nil
		}, func(e *WAPBBSListDatasetEvent, n int32) { e.Number = strconv.FormatInt(int64(n), 10) })
		if err != nil || count == 0 {
			return false, err
		}
		first, err := m.rowCount()
		if err != nil || first == 0 {
			return false, err
		}
	}
	// The two totals DAL methods repeat this expression after their early
	// guards. Direct methods reach it once; neither path caches the rows.
	count, err := m.rowCount()
	return count > 0 && err == nil, err
}

func (m wapSigninSparseMapper) read(name string) (legacy.Text, error) {
	rows, err := m.rows()
	if err != nil {
		return nil, err
	}
	row, err := wapBBSObserved(m.p, "row", name, func() (any, error) { return m.p.steps.Row(rows, 0) }, func(e *WAPBBSListDatasetEvent, _ any) { e.Number = "0" })
	if err != nil {
		return nil, err
	}
	return m.p.cell(row.(*WAPCounterRow), name)
}

func (m wapSigninSparseMapper) number(name string, set func(int64) error) error {
	text, err := m.read(name)
	if err != nil {
		return err
	}
	number, err := wapBBSObserved(m.p, "parse-number", name, func() (int64, error) {
		if m.p.options.Formatting.ParseInt64 == nil {
			return 0, ErrWAPSigninSparseMapperPending
		}
		return m.p.options.Formatting.ParseInt64(text)
	}, func(e *WAPBBSListDatasetEvent, n int64) { e.Text, e.Number = text, strconv.FormatInt(n, 10) })
	if err != nil {
		return err
	}
	_, err = wapBBSObserved(m.p, "set-number", name, func() (bool, error) { return true, set(number) }, func(e *WAPBBSListDatasetEvent, _ bool) { e.Number = strconv.FormatInt(number, 10) })
	return err
}

// These APIs map caller-owned models only. false/nil means no first row;
// construction, query and provider failures are not simulated by the mapper.
func MapWAPSigninTotalSigninDatasetInto(target *WAPSigninModel, data *WAPCounterDataset, options WAPSigninSparseDatasetOptions) (bool, error) {
	m := newWAPSigninSparseMapper(data, options)
	ok, err := m.start(false)
	if !ok || err != nil {
		return false, err
	}
	err = m.number("idnum", func(n int64) error {
		if target == nil {
			return legacy.ErrCLRNullString
		}
		target.IDNum = n
		return nil
	})
	return err == nil, err
}

func MapWAPSigninTotalSigninsDatasetInto(target *WAPSigninTotalModel, data *WAPCounterDataset, options WAPSigninSparseDatasetOptions) (bool, error) {
	m := newWAPSigninSparseMapper(data, options)
	ok, err := m.start(true)
	if !ok || err != nil {
		return false, err
	}
	text, err := m.read("LastSigninTime")
	if err != nil {
		return false, err
	}
	date, err := wapBBSObserved(m.p, "parse-date", "LastSigninTime", func() (legacy.CLRDateTimeValue, error) {
		if options.Formatting.ParseDate == nil {
			return legacy.CLRDateTimeValue{}, ErrWAPSigninSparseMapperPending
		}
		return options.Formatting.ParseDate(text)
	}, func(e *WAPBBSListDatasetEvent, date legacy.CLRDateTimeValue) {
		e.Text, e.Number = text, strconv.FormatInt(date.Ticks, 10)
	})
	if err != nil {
		return false, err
	}
	_, err = wapBBSObserved(m.p, "set-date", "LastSigninTime", func() (bool, error) {
		if target == nil {
			return false, legacy.ErrCLRNullString
		}
		target.LastSigninTime = date
		return true, nil
	}, func(e *WAPBBSListDatasetEvent, _ bool) { e.Number = strconv.FormatInt(date.Ticks, 10) })
	return err == nil, err
}

func MapWAPSigninTotalSignins2DatasetInto(target *WAPSigninTotalModel, data *WAPCounterDataset, options WAPSigninSparseDatasetOptions) (bool, error) {
	m := newWAPSigninSparseMapper(data, options)
	ok, err := m.start(true)
	if !ok || err != nil {
		return false, err
	}
	err = m.number("Total", func(n int64) error {
		if target == nil {
			return legacy.ErrCLRNullString
		}
		target.IDNum = n
		return nil
	})
	return err == nil, err
}

func MapWAPSigninDayStarDatasetInto(target *WAPSigninModel, data *WAPCounterDataset, options WAPSigninSparseDatasetOptions) (bool, error) {
	m := newWAPSigninSparseMapper(data, options)
	ok, err := m.start(false)
	if !ok || err != nil {
		return false, err
	}
	err = m.number("userid", func(n int64) error {
		if target == nil {
			return legacy.ErrCLRNullString
		}
		target.UserID = n
		return nil
	})
	return err == nil, err
}

func MapWAPSigninDoTodaySignDatasetInto(target *WAPSigninModel, data *WAPCounterDataset, options WAPSigninSparseDatasetOptions) (bool, error) {
	m := newWAPSigninSparseMapper(data, options)
	ok, err := m.start(false)
	if !ok || err != nil {
		return false, err
	}
	err = m.number("id", func(n int64) error {
		if target == nil {
			return legacy.ErrCLRNullString
		}
		target.ID = n
		return nil
	})
	return err == nil, err
}

func MapWAPSigninDuserDatasetInto(target *WAPSigninUserModel, data *WAPCounterDataset, options WAPSigninSparseDatasetOptions) (bool, error) {
	m := newWAPSigninSparseMapper(data, options)
	ok, err := m.start(false)
	if !ok || err != nil {
		return false, err
	}
	for _, name := range []string{"nickname", "password", "moneyname"} {
		text, err := m.read(name)
		if err != nil {
			return false, err
		}
		_, err = wapBBSObserved(m.p, "set-text", name, func() (bool, error) {
			if target == nil {
				return false, legacy.ErrCLRNullString
			}
			switch name {
			case "nickname":
				target.Nickname = text
			case "password":
				target.Password = text
			case "moneyname":
				target.MoneyName = text
			}
			return true, nil
		}, func(e *WAPBBSListDatasetEvent, _ bool) { e.Text = text })
		if err != nil {
			return false, err
		}
	}
	return true, nil
}
