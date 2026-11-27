package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

func MapWAPAdShowGetModelDataset(dataset *WAPAdShowDataset) (*WAPAdShowModel, error) {
	return MapWAPAdShowGetModelDatasetWithOptions(dataset, WAPAdShowDatasetOptions{Formatting: WAPCounterFormattingZhCN()})
}

// The two-argument DAL overload returns null for no rows, parses both IDs
// without empty guards, and never reads the selected HangBiaoShi column.
func MapWAPAdShowGetModelDatasetWithOptions(dataset *WAPAdShowDataset, options WAPAdShowDatasetOptions) (*WAPAdShowModel, error) {
	p := wapAdShowMapper{options: options, steps: WAPCounterDatasetSteps(options.Formatting), data: dataset}
	model, err := wapAdObserved(p, "new-model", "", func(*WAPAdShowDatasetEvent) (*WAPAdShowModel, error) {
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
		e.Number = strconv.FormatInt(int64(n), 10)
		return n, err
	})
	if err != nil || count <= 0 {
		return nil, err
	}
	for _, name := range []string{"id", "siteid"} {
		receiver := model
		value, err := p.text(name)
		if err != nil {
			return nil, err
		}
		number, err := wapAdObserved(p, "parse-number", "", func(e *WAPAdShowDatasetEvent) (int64, error) {
			e.Text = value
			if options.Formatting.ParseInt64 == nil {
				return 0, ErrWAPAdShowDatasetPending
			}
			n, err := options.Formatting.ParseInt64(value)
			e.Number = strconv.FormatInt(n, 10)
			return n, err
		})
		if err != nil {
			return nil, err
		}
		if receiver == nil {
			return nil, legacy.ErrCLRNullString
		}
		_, err = wapAdObserved(p, "set-number", name, func(e *WAPAdShowDatasetEvent) (bool, error) {
			e.Number = strconv.FormatInt(number, 10)
			if name == "id" {
				receiver.ID = number
			} else {
				receiver.SiteID = number
			}
			return true, nil
		})
		if err != nil {
			return nil, err
		}
	}
	for _, name := range []string{"systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown"} {
		receiver := model
		value, err := p.text(name)
		if err != nil {
			return nil, err
		}
		if err := p.setText(receiver, name, value); err != nil {
			return nil, err
		}
	}
	return model, nil
}
