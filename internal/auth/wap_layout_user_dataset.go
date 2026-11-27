package auth

import (
	"errors"
	"fmt"
	"time"

	"kelin-go/internal/legacy"
)

// The newer list DAL extends user_Model without replacing the original login
// model or its mapping profile. Unassigned inherited properties stay at defaults.
type WAPLayoutUserModel struct {
	*WAPUserModel
	BBSCount, BBSReCount, TJCount          int64
	ActionTime                             time.Time
	ActionState                            legacy.Text
	Time, ImageURL, Keywords, Descriptions legacy.Text
}

func NewWAPLayoutUserModel() *WAPLayoutUserModel {
	return &WAPLayoutUserModel{WAPUserModel: NewWAPUserModel(), ActionTime: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
}

type WAPLayoutUserDatasetOptions struct {
	Formatting WAPCounterFormatting
	Observe    func(*WAPBBSListDatasetEvent) error
	NewModel   func(*WAPLayoutUserModel)
}

var ErrWAPLayoutUserPending = errors.New("layout userVO list dependency is outside the implemented domain")

func MapWAPLayoutUserList(data *WAPCounterDataset) ([]*WAPLayoutUserModel, error) {
	return MapWAPLayoutUserDataset(data, WAPLayoutUserDatasetOptions{Formatting: WAPBBSListFormattingZhCN()})
}

func wapLayoutUserDate(value legacy.CLRDateTimeValue) (time.Time, error) {
	if err := value.Validate(); err != nil {
		return time.Time{}, err
	}
	d := time.Unix(value.Ticks/10000000-62135596800, value.Ticks%10000000*100).UTC()
	return time.Date(d.Year(), d.Month(), d.Day(), d.Hour(), d.Minute(), d.Second(), d.Nanosecond(), legacy.Shanghai()), nil
}

func wapLayoutUserCaughtDate(err error) bool {
	var clr interface{ CLRType() string }
	return errors.As(err, &clr) || errors.Is(err, legacy.ErrCLRFormat) ||
		errors.Is(err, legacy.ErrCLROverflow) || errors.Is(err, legacy.ErrCLRNullString)
}

// The newer user_Model getter has five replacements; the old model getter
// deliberately retains its original ampersand-only behavior.
func readWAPLayoutUserNickname(raw *legacy.Text) (legacy.Text, error) {
	if raw == nil {
		return nil, legacy.ErrCLRNullString
	}
	if *raw != nil {
		*raw = raw.Replace("&", "\uff06").Replace("/", "\uff5c").Replace("[", "\uff3b").Replace("]", "\uff3d").Replace("\u3000", "\u7a7a\u683c")
	}
	return *raw, nil
}

func mapWAPLayoutUserRow(p wapBBSListMapper, row *WAPCounterRow, model *WAPLayoutUserModel) error {
	fields := []struct {
		name     string
		target   any
		optional bool
	}{
		{"userid", &model.UserID, false}, {"siteid", &model.SiteID, false},
		{"username", &model.Username, false}, {"nickname", &model.Nickname, false},
		{"password", &model.Password, false}, {"managerlvl", &model.ManagerLevel, false},
		{"sex", &model.Sex, true}, {"age", &model.Age, true},
		{"shenggao", &model.ShengGao, false}, {"tizhong", &model.TiZhong, false},
		{"xingzuo", &model.XingZuo, false}, {"aihao", &model.AiHao, false},
		{"fenfuo", &model.FenFuo, false}, {"zhiye", &model.ZhiYe, false},
		{"city", &model.City, false}, {"mobile", &model.Mobile, false},
		{"email", &model.Email, false}, {"money", &model.Money, false},
		{"moneyname", &model.MoneyName, false}, {"regtime", &model.RegTime, true},
		{"lastlogintime", &model.LastLoginTime, true}, {"lastloginip", &model.LastLoginIP, false},
		{"logintimes", &model.LoginTimes, false}, {"lockuser", &model.LockUser, false},
		{"headimg", &model.HeadImg, false}, {"remark", &model.Remark, false},
		{"endtime", &model.EndTime, true}, {"sessiontimeout", &model.SessionTimeout, true},
		{"SidTimeOut", &model.SIDTimeOut, false}, {"mybankmoney", &model.MyBankMoney, true},
		{"mybanktime", &model.MyBankTime, true}, {"dtimes", &model.Days, true},
		{"expR", &model.Expr, false}, {"MaxPerPage_Content", &model.MaxPerPageContent, false},
		{"MailServerUserName", &model.MailServerUserName, false}, {"idname", &model.IDName, false},
		{"isonline", &model.IsOnline, false}, {"RMB", &model.RMB, false},
		{"zoneCount", &model.ZoneCount, true}, {"bbsCount", &model.BBSCount, true},
		{"bbsReCount", &model.BBSReCount, true}, {"actionTime", &model.ActionTime, true},
		{"actionState", &model.ActionState, true}, {"TJCount", &model.TJCount, true},
	}
	skipLastLogin := false
	for _, field := range fields {
		if field.name == "lastlogintime" && skipLastLogin {
			continue
		}
		assign := func() error {
			if field.optional {
				value, err := p.cell(row, field.name)
				if err != nil {
					return err
				}
				if value != nil && len(value) == 0 {
					if field.name == "actionState" {
						return wapBBSReSetText(p, field.name, &model.ActionState, legacy.TextFromString("0"))
					}
					if field.name == "endtime" {
						_, err := wapBBSObserved(p, "set-date", field.name, func() (time.Time, error) {
							model.EndTime = time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
							return model.EndTime, nil
						}, nil)
						return err
					}
					return nil
				}
			}
			value, err := p.cell(row, field.name)
			if err != nil {
				return err
			}
			switch target := field.target.(type) {
			case *legacy.Text:
				if field.name != "nickname" && field.name != "city" && field.name != "remark" {
					return wapBBSReSetText(p, field.name, target, value)
				}
				if field.name != "remark" {
					if err := wapBBSReSetText(p, field.name, target, value); err != nil {
						return err
					}
					value, err = wapBBSObserved(p, "get-text", field.name, func() (legacy.Text, error) {
						if field.name == "nickname" {
							return readWAPLayoutUserNickname(target)
						}
						return *target, nil
					}, nil)
					if err != nil {
						return err
					}
				}
				value, err = wapBBSObserved(p, "replace-text", field.name, func() (legacy.Text, error) {
					if value == nil {
						return nil, legacy.ErrCLRNullString
					}
					if field.name == "remark" {
						return value.Replace("[", "\uff3b").Replace("]", "\uff3d"), nil
					}
					value = value.Replace("[", "").Replace("]", "")
					if field.name == "nickname" {
						value = value.Replace("'", "\u2019").Replace("<", "\u300a").Replace(">", "\u300b")
					}
					return value, nil
				}, nil)
				if err != nil {
					return err
				}
				return wapBBSReSetText(p, field.name, target, value)
			case *int64:
				if p.options.Formatting.ParseInt64 == nil {
					return ErrWAPLayoutUserPending
				}
				n, err := wapBBSObserved(p, "parse-number", field.name, func() (int64, error) { return p.options.Formatting.ParseInt64(value) }, nil)
				if err != nil {
					return err
				}
				_, err = wapBBSObserved(p, "set-number", field.name, func() (int64, error) { *target = n; return n, nil }, nil)
				if err != nil {
					return err
				}
				if field.name == "MaxPerPage_Content" && *target < 100 {
					_, err = wapBBSObserved(p, "set-number", field.name, func() (int64, error) { *target = 100; return 100, nil }, nil)
				}
				return err
			case *time.Time:
				if p.options.Formatting.ParseDate == nil {
					return ErrWAPLayoutUserPending
				}
				date, err := wapBBSObserved(p, "parse-date", field.name, func() (legacy.CLRDateTimeValue, error) { return p.options.Formatting.ParseDate(value) }, nil)
				if err != nil {
					return err
				}
				parsed, err := wapLayoutUserDate(date)
				if err != nil {
					return err
				}
				_, err = wapBBSObserved(p, "set-date", field.name, func() (time.Time, error) { *target = parsed; return parsed, nil }, nil)
				return err
			case *legacy.Decimal:
				if value == nil {
					return legacy.ErrCLRNullString
				}
				n, err := wapBBSObserved(p, "parse-decimal", field.name, func() (legacy.Decimal, error) { return legacy.ParseDecimal(value.String()) }, nil)
				if err != nil {
					return err
				}
				_, err = wapBBSObserved(p, "set-decimal", field.name, func() (legacy.Decimal, error) { *target = n; return n, nil }, nil)
				return err
			}
			return fmt.Errorf("%w: user field %s", ErrWAPLayoutUserPending, field.name)
		}
		err := assign()
		if err != nil {
			// The source catches CLR exceptions around these two dates only.
			// An unimplemented adapter is not evidence of a native exception.
			if (field.name == "regtime" || field.name == "lastlogintime") && wapLayoutUserCaughtDate(err) {
				skipLastLogin = field.name == "regtime"
				continue
			}
			return err
		}
	}
	return nil
}

func MapWAPLayoutUserDataset(data *WAPCounterDataset, options WAPLayoutUserDatasetOptions) ([]*WAPLayoutUserModel, error) {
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
	if len(table.Rows.Values) == 0 {
		return nil, nil
	}
	p := wapBBSListMapper{options: WAPBBSListDatasetOptions{Formatting: options.Formatting, Observe: options.Observe}, steps: WAPCounterDatasetSteps(options.Formatting)}
	var list []*WAPLayoutUserModel
	for _, row := range table.Rows.Values {
		m, err := wapBBSObserved(p, "new-model", "", func() (*WAPLayoutUserModel, error) { return NewWAPLayoutUserModel(), nil }, nil)
		if err != nil {
			return nil, err
		}
		if options.NewModel != nil {
			options.NewModel(m)
		}
		if err := mapWAPLayoutUserRow(p, row, m); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, nil
}
