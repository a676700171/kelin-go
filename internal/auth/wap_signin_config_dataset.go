package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninConfigMapperPending = errors.New("original signin config mapper dependency is pending")

type WAPSigninConfigDatasetOptions struct {
	Formatting WAPCounterFormatting
	Observe    func(*WAPBBSListDatasetEvent) error
}

// The caller owns target allocation and the query. A false/nil result means
// no first row. Errors leave completed assignments in the supplied target.
func MapWAPSigninConfigDatasetInto(target *WAPSigninConfigModel, data *WAPCounterDataset, options WAPSigninConfigDatasetOptions) (bool, error) {
	p := wapBBSListMapper{
		options: WAPBBSListDatasetOptions{Formatting: options.Formatting, Observe: options.Observe},
		steps:   WAPCounterDatasetSteps(options.Formatting),
	}
	readRows := func() (*WAPCounterRows, error) {
		tables, err := wapBBSObserved(p, "tables", "", func() (any, error) { return p.steps.Tables(data) }, nil)
		if err != nil {
			return nil, err
		}
		table, err := wapBBSObserved(p, "table", "", func() (any, error) { return p.steps.Table(tables, 0) }, func(e *WAPBBSListDatasetEvent, _ any) { e.Number = "0" })
		if err != nil {
			return nil, err
		}
		rows, err := wapBBSObserved(p, "rows", "", func() (any, error) { return p.steps.Rows(table) }, nil)
		if err != nil {
			return nil, err
		}
		return rows.(*WAPCounterRows), nil
	}
	read := func(name string) (legacy.Text, error) {
		// Each expression re-evaluates the whole path, including the parse read
		// after a nonempty guard. Only this single expression owns its row value.
		rows, err := readRows()
		if err != nil {
			return nil, err
		}
		row, err := wapBBSObserved(p, "row", name, func() (any, error) { return p.steps.Row(rows, 0) }, func(e *WAPBBSListDatasetEvent, _ any) { e.Number = "0" })
		if err != nil {
			return nil, err
		}
		return p.cell(row.(*WAPCounterRow), name)
	}
	rows, err := readRows()
	if err != nil {
		return false, err
	}
	count, err := wapBBSObserved(p, "count", "", func() (int32, error) { return p.steps.Count(rows) }, func(e *WAPBBSListDatasetEvent, count int32) { e.Number = strconv.FormatInt(int64(count), 10) })
	if err != nil || count == 0 {
		return false, err
	}
	fields := []struct {
		name string
		kind byte
	}{
		{"coin", 'n'}, {"experience", 'n'}, {"experience", 'n'}, {"face", 't'},
		{"SigninCap", 'n'}, {"SigninFloor", 'n'}, {"CoinIncrease", 't'},
		{"ExperienceIncrease", 't'}, {"NewSigninTop", 'n'}, {"StarSigninTop", 'n'},
		{"FirstSigninCoin", 'n'}, {"FirstSigninExperience", 'n'}, {"ALLFirstSigninCoin", 'n'},
		{"ALLFirstSigninExperience", 'n'}, {"ALLCoinIncrease", 'n'},
		{"Sitename", 't'}, {"Greetings", 't'}, {"DLLKEY", 't'},
	}
	for _, field := range fields {
		value, err := read(field.name)
		if err != nil {
			return false, err
		}
		if field.kind == 'n' {
			if textEqual(value, "") {
				continue
			}
			value, err = read(field.name)
			if err != nil {
				return false, err
			}
			number, err := wapBBSObserved(p, "parse-number", field.name, func() (int64, error) {
				if options.Formatting.ParseInt64 == nil {
					return 0, ErrWAPSigninConfigMapperPending
				}
				return options.Formatting.ParseInt64(value)
			}, func(e *WAPBBSListDatasetEvent, n int64) { e.Text, e.Number = value, strconv.FormatInt(n, 10) })
			if err != nil {
				return false, err
			}
			_, err = wapBBSObserved(p, "set-number", field.name, func() (bool, error) {
				return true, setWAPSigninConfigNumber(target, field.name, number)
			}, func(e *WAPBBSListDatasetEvent, _ bool) { e.Number = strconv.FormatInt(number, 10) })
			if err != nil {
				return false, err
			}
			continue
		}
		_, err = wapBBSObserved(p, "set-text", field.name, func() (bool, error) {
			return true, setWAPSigninConfigText(target, field.name, value)
		}, func(e *WAPBBSListDatasetEvent, _ bool) { e.Text = value })
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

func setWAPSigninConfigNumber(m *WAPSigninConfigModel, name string, n int64) error {
	if m == nil {
		return legacy.ErrCLRNullString
	}
	switch name {
	case "coin":
		m.Coin = n
	case "experience":
		m.Experience = n
	case "SigninCap":
		m.SigninCap = n
	case "SigninFloor":
		m.SigninFloor = n
	case "NewSigninTop":
		m.NewSigninTop = n
	case "StarSigninTop":
		m.StarSigninTop = n
	case "FirstSigninCoin":
		m.FirstSigninCoin = n
	case "FirstSigninExperience":
		m.FirstSigninExperience = n
	case "ALLFirstSigninCoin":
		m.ALLFirstSigninCoin = n
	case "ALLFirstSigninExperience":
		m.ALLFirstSigninExperience = n
	case "ALLCoinIncrease":
		m.ALLCoinIncrease = n
	default:
		return ErrWAPSigninConfigMapperPending
	}
	return nil
}

func setWAPSigninConfigText(m *WAPSigninConfigModel, name string, value legacy.Text) error {
	if m == nil {
		return legacy.ErrCLRNullString
	}
	switch name {
	case "face":
		m.Face = value
	case "CoinIncrease":
		m.CoinIncrease = value
	case "ExperienceIncrease":
		m.ExperienceIncrease = value
	case "Sitename":
		m.SiteName = value
	case "Greetings":
		m.Greetings = value
	case "DLLKEY":
		m.DLLKEY = value
	default:
		return ErrWAPSigninConfigMapperPending
	}
	return nil
}
