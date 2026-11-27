package auth

import (
	"time"

	"kelin-go/internal/legacy"
)

type WAPGamesConfigDatasetOptions struct {
	Formatting WAPCounterFormatting
	Observe    func(*WAPBBSListDatasetEvent) error
	NewModel   func(*WAPGamesConfigModel)
}

func MapWAPGamesConfigDataset(data *WAPCounterDataset, options WAPGamesConfigDatasetOptions) ([]*WAPGamesConfigModel, error) {
	if data == nil {
		return nil, nil
	}
	if data.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(data.Tables.Values) == 0 {
		return nil, nil
	}
	table := data.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	p := wapBBSListMapper{options: WAPBBSListDatasetOptions{Formatting: options.Formatting, Observe: options.Observe}, steps: WAPCounterDatasetSteps(options.Formatting)}
	var result []*WAPGamesConfigModel
	for _, row := range table.Rows.Values {
		// The original model has only zero/null field defaults, including dates.
		m := &WAPGamesConfigModel{}
		if options.NewModel != nil {
			options.NewModel(m)
		}
		fields := []struct {
			name string
			out  any
		}{
			{"id", &m.ID}, {"siteid", &m.SiteID}, {"gameEn", &m.GameEn}, {"gameCn", &m.GameCn},
			{"config", &m.Config}, {"todayTimes", &m.TodayTimes}, {"todayMoney", &m.TodayMoney},
			{"updateTime", &m.UpdateTime}, {"addtime", &m.AddTime}, {"HangBiaoShi", &m.HangBiaoShi},
		}
		for _, field := range fields {
			if _, text := field.out.(*legacy.Text); !text {
				v, err := p.cell(row, field.name)
				if err != nil {
					return nil, err
				}
				if textEqual(v, "") {
					continue
				}
			}
			v, err := p.cell(row, field.name)
			if err != nil {
				return nil, err
			}
			switch out := field.out.(type) {
			case *legacy.Text:
				*out = v
			case *int64:
				if options.Formatting.ParseInt64 == nil {
					return nil, ErrWAPGamesIndexPending
				}
				*out, err = options.Formatting.ParseInt64(v)
			case *time.Time:
				if options.Formatting.ParseDate == nil {
					return nil, ErrWAPGamesIndexPending
				}
				var date legacy.CLRDateTimeValue
				date, err = options.Formatting.ParseDate(v)
				if err == nil {
					*out, err = wapLayoutUserDate(date)
				}
			default:
				return nil, ErrWAPGamesIndexPending
			}
			if err != nil {
				return nil, err
			}
		}
		result = append(result, m)
	}
	return result, nil
}
