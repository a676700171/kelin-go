package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPAdShowDataset = WAPCounterDataset

var ErrWAPAdShowDatasetPending = errors.New("original advertising dataset operation is outside the verified domain")

type WAPAdShowDatasetEvent struct {
	Stage, Name, Number string
	Text                legacy.Text
	Completed           bool
}

type WAPAdShowDatasetOptions struct {
	Formatting WAPCounterFormatting
	Observe    func(*WAPAdShowDatasetEvent) error
	// A DAL can return its model constructed before ExecuteDataset here.
	NewModel func() (*WAPAdShowModel, error)
}

type WAPAdShowAmbiguousColumnError struct{ Name string }

func (e *WAPAdShowAmbiguousColumnError) Error() string {
	return "original advertising column name is ambiguous: " + e.Name
}
func (*WAPAdShowAmbiguousColumnError) CLRType() string { return "System.ArgumentException" }

type wapAdShowMapper struct {
	options WAPAdShowDatasetOptions
	steps   WAPCounterMapperSteps
	data    *WAPAdShowDataset
}

func wapAdObserved[T any](p wapAdShowMapper, stage, name string, action func(*WAPAdShowDatasetEvent) (T, error)) (T, error) {
	var zero T
	e := &WAPAdShowDatasetEvent{Stage: stage, Name: name}
	if p.options.Observe != nil {
		if err := p.options.Observe(e); err != nil {
			return zero, err
		}
	}
	v, err := action(e)
	if err != nil {
		return zero, err
	}
	e.Completed = true
	return v, nil
}

func wapAdASCIIEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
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

func (p wapAdShowMapper) rows() (*WAPCounterRows, error) {
	if p.data == nil {
		return nil, legacy.ErrCLRNullString
	}
	tables, err := wapAdObserved(p, "tables", "", func(*WAPAdShowDatasetEvent) (any, error) { return p.steps.Tables(p.data) })
	if err != nil {
		return nil, err
	}
	if tables.(*WAPCounterTables) == nil {
		return nil, legacy.ErrCLRNullString
	}
	table, err := wapAdObserved(p, "table", "", func(e *WAPAdShowDatasetEvent) (any, error) {
		e.Number = "0"
		return p.steps.Table(tables, 0)
	})
	if err != nil {
		return nil, err
	}
	if table.(*WAPCounterTable) == nil {
		return nil, legacy.ErrCLRNullString
	}
	rows, err := wapAdObserved(p, "rows", "", func(*WAPAdShowDatasetEvent) (any, error) { return p.steps.Rows(table) })
	if err != nil {
		return nil, err
	}
	return rows.(*WAPCounterRows), nil
}

func (p wapAdShowMapper) text(name string) (legacy.Text, error) {
	rows, err := p.rows()
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	row, err := wapAdObserved(p, "row", "", func(e *WAPAdShowDatasetEvent) (any, error) {
		e.Number = "0"
		return p.steps.Row(rows, 0)
	})
	if err != nil {
		return nil, err
	}
	if row.(*WAPCounterRow) == nil {
		return nil, legacy.ErrCLRNullString
	}
	box, err := wapAdObserved(p, "cell", name, func(*WAPAdShowDatasetEvent) (any, error) {
		cells := row.(*WAPCounterRow).Cells
		if value, ok := cells[name]; ok {
			return value, nil
		}
		var value any
		found := false
		for column, item := range cells {
			if !wapAdASCIIEqualFold(column, name) {
				continue
			}
			if found {
				return nil, &WAPAdShowAmbiguousColumnError{Name: name}
			}
			found, value = true, item
		}
		if !found {
			return nil, &WAPCounterDataColumnError{Name: legacy.TextFromString(name)}
		}
		return value, nil
	})
	if err != nil {
		return nil, err
	}
	if box == nil {
		return nil, legacy.ErrCLRNullString
	}
	return wapAdObserved(p, "to-string", "", func(e *WAPAdShowDatasetEvent) (legacy.Text, error) {
		var value legacy.Text
		var err error
		if text, ok := box.(legacy.Text); ok {
			value = text
		} else {
			value, err = p.steps.ToString(box)
		}
		if err != nil {
			return nil, err
		}
		e.Text = value
		return value, nil
	})
}

func (p wapAdShowMapper) setText(m *WAPAdShowModel, name string, value legacy.Text) error {
	if m == nil {
		return legacy.ErrCLRNullString
	}
	_, err := wapAdObserved(p, "set-text", name, func(e *WAPAdShowDatasetEvent) (bool, error) {
		e.Text = value
		switch name {
		case "systype":
			m.SysType = value
		case "secondShowTop":
			m.SecondShowTop = value
		case "secondShowDown":
			m.SecondShowDown = value
		case "threeShowTop":
			m.ThreeShowTop = value
		case "threeShowDown":
			m.ThreeShowDown = value
		default:
			return false, fmt.Errorf("%w: property %s", ErrWAPAdShowDatasetPending, name)
		}
		return true, nil
	})
	return err
}

func (p wapAdShowMapper) optionalNumber(m *WAPAdShowModel, name string) error {
	value, err := p.text(name)
	if err != nil {
		return err
	}
	if value != nil && len(value) == 0 {
		return nil
	}
	value, err = p.text(name)
	if err != nil {
		return err
	}
	number, err := wapAdObserved(p, "parse-number", "", func(e *WAPAdShowDatasetEvent) (int64, error) {
		e.Text = value
		if p.options.Formatting.ParseInt64 == nil {
			return 0, ErrWAPAdShowDatasetPending
		}
		n, err := p.options.Formatting.ParseInt64(value)
		if err != nil {
			return 0, err
		}
		e.Number = strconv.FormatInt(n, 10)
		return n, nil
	})
	if err != nil {
		return err
	}
	if m == nil {
		return legacy.ErrCLRNullString
	}
	_, err = wapAdObserved(p, "set-number", name, func(e *WAPAdShowDatasetEvent) (bool, error) {
		e.Number = strconv.FormatInt(number, 10)
		switch name {
		case "id":
			m.ID = number
		case "siteid":
			m.SiteID = number
		case "HangBiaoShi":
			m.HangBiaoShi = number
		default:
			return false, fmt.Errorf("%w: property %s", ErrWAPAdShowDatasetPending, name)
		}
		return true, nil
	})
	return err
}

func MapWAPAdShowDataset(dataset *WAPAdShowDataset) (*WAPAdShowModel, error) {
	return MapWAPAdShowDatasetWithOptions(dataset, WAPAdShowDatasetOptions{Formatting: WAPCounterFormattingZhCN()})
}

// Only the original GetModelBySQL model/mapper section, never query I/O.
func MapWAPAdShowDatasetWithOptions(dataset *WAPAdShowDataset, options WAPAdShowDatasetOptions) (*WAPAdShowModel, error) {
	p := wapAdShowMapper{options: options, steps: WAPCounterDatasetSteps(options.Formatting), data: dataset}
	m, err := wapAdObserved(p, "new-model", "", func(*WAPAdShowDatasetEvent) (*WAPAdShowModel, error) {
		if options.NewModel != nil {
			return options.NewModel()
		}
		return NewWAPAdShowModel(), nil
	})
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
	count, err := wapAdObserved(p, "count", "", func(e *WAPAdShowDatasetEvent) (int32, error) {
		n, err := p.steps.Count(rows)
		if err != nil {
			return 0, err
		}
		e.Number = strconv.FormatInt(int64(n), 10)
		return n, nil
	})
	if err != nil {
		return nil, err
	}
	names := []string{"systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown"}
	if count <= 0 {
		for _, name := range names {
			if err = p.setText(m, name, legacy.Text{}); err != nil {
				return nil, err
			}
		}
		return m, nil
	}
	for _, name := range []string{"id", "siteid"} {
		if err = p.optionalNumber(m, name); err != nil {
			return nil, err
		}
	}
	for _, name := range names {
		value, err := p.text(name)
		if err != nil {
			return nil, err
		}
		if err = p.setText(m, name, value); err != nil {
			return nil, err
		}
	}
	if err = p.optionalNumber(m, "HangBiaoShi"); err != nil {
		return nil, err
	}
	return m, nil
}
