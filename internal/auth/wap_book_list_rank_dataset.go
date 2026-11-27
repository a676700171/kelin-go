package auth

import (
	"time"

	"kelin-go/internal/legacy"
)

// Rank's paged DAL assigns 18 fields, not the 44-field nickname batch mapper.
func MapWAPBookListRankDataset(data *WAPCounterDataset, options WAPLayoutUserDatasetOptions) ([]*WAPLayoutUserModel, error) {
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
	var result []*WAPLayoutUserModel
	for _, row := range table.Rows.Values {
		m := NewWAPLayoutUserModel()
		if options.NewModel != nil {
			options.NewModel(m)
		}
		fields := []struct {
			name     string
			out      any
			optional bool
		}{
			{"userid", &m.UserID, false}, {"username", &m.Username, false}, {"nickname", &m.Nickname, false},
			{"managerlvl", &m.ManagerLevel, false}, {"sex", &m.Sex, true}, {"money", &m.Money, false},
			{"expr", &m.Expr, false}, {"city", &m.City, false}, {"mobile", &m.Mobile, false},
			{"isonline", &m.IsOnline, false}, {"headimg", &m.HeadImg, false}, {"remark", &m.Remark, false},
			{"idname", &m.IDName, false}, {"bbsCount", &m.BBSCount, true}, {"bbsReCount", &m.BBSReCount, true},
			{"zoneCount", &m.ZoneCount, true}, {"TJCount", &m.TJCount, true}, {"RegTime", &m.RegTime, false},
		}
		for _, field := range fields {
			if field.optional {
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
				if field.name == "nickname" {
					v, err = readWAPLayoutUserNickname(out)
					if err != nil {
						return nil, err
					}
				}
				if field.name == "nickname" || field.name == "city" || field.name == "remark" {
					if v == nil {
						return nil, legacy.ErrCLRNullString
					}
					if field.name == "remark" {
						*out = v.Replace("[", "\uff3b").Replace("]", "\uff3d")
					} else {
						*out = v.Replace("[", "").Replace("]", "")
					}
				}
			case *int64:
				if options.Formatting.ParseInt64 == nil {
					return nil, ErrWAPLayoutUserPending
				}
				*out, err = options.Formatting.ParseInt64(v)
			case *time.Time:
				if options.Formatting.ParseDate == nil {
					return nil, ErrWAPLayoutUserPending
				}
				var d legacy.CLRDateTimeValue
				d, err = options.Formatting.ParseDate(v)
				if err == nil {
					*out, err = wapLayoutUserDate(d)
				}
			default:
				return nil, ErrWAPLayoutUserPending
			}
			if err != nil {
				return nil, err
			}
		}
		result = append(result, m)
	}
	return result, nil
}
