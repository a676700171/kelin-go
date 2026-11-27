package auth

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

const NativeHorseDefaultConfig = "95|5|5|5|5|5|5|5|100|20000|1000000|5|5|0"
const NativeHorseGameName = "\u8d5b\u9a6c\u573a"

var ErrNativeHorseDependency = errors.New("native Horse dependency or original projection unavailable")

// These are persisted original models, not alternate frontend DTOs.
type NativeHorseRound struct {
	ID, SiteID, PeriodID     int64
	StartTime, EndTime       time.Time
	Number                   int64
	Result                   string
	Bets                     [6]int64
	WinAllMoney, HangBiaoShi int64
}
type NativeHorseBet struct {
	ID, SiteID, UserID                  int64
	Nickname                            string
	PeriodID, Type                      int64
	TypesName                           string
	Money, GetMoney, State, HangBiaoShi int64
}
type NativeHorseFilter struct {
	SiteID           int64
	UserID, PeriodID *int64
	State            *int64
}
type NativeHorseStore interface {
	HorseConfig(context.Context, int64) (*NativeWaBaoConfig, error)
	AddHorseConfig(context.Context, *NativeWaBaoConfig) error
	UpdateHorseConfig(context.Context, NativeWaBaoConfig) error
	HorseRound(context.Context, int64, *int64, bool) (*NativeHorseRound, error)
	AddHorseRound(context.Context, *NativeHorseRound) error
	UpdateHorseRound(context.Context, NativeHorseRound) error
	CountHorseBets(context.Context, NativeHorseFilter) (int64, error)
	TotalHorseBets(context.Context, NativeHorseFilter) (int64, error)
	HorseBets(context.Context, NativeHorseFilter, NativeWaBaoListWindow, bool) ([]NativeHorseBet, error)
	AddHorseBet(context.Context, *NativeHorseBet) error
	UpdateHorseBet(context.Context, NativeHorseBet) error
	ChangeHorseMoney(context.Context, int64, int64, int64) error
	MarkHorseLosers(context.Context, int64, int64) error
	ClearHorse(context.Context, int64) error
	SaveHorseRank(context.Context, int64, int64, string, bool, int64) error
}
type NativeHorseEffects interface {
	SaveHorseBank(context.Context, NativeWaBaoBankEntry) error
	SaveHorseMessage(context.Context, NativeWaBaoMessage) error
	HorseUserAction(context.Context, NativeWaBaoActor) error
}
type NativeHorseBusiness struct {
	Store   NativeHorseStore
	Effects NativeHorseEffects
	Now     func() time.Time
	Tick    func() (int32, error)
}
type NativeHorseIndexState struct {
	Config                *NativeWaBaoConfig
	Current, Last         *NativeHorseRound
	LeftSeconds, ShowChat int64
}
type NativeHorseDoitState struct {
	Config                                     *NativeWaBaoConfig
	Current                                    *NativeHorseRound
	Min, Max, Percent, CountLimit, LeftSeconds int64
	MoneyLimit, Choice, Money, Info, Tip       string
	Error                                      error
}

func NativeHorseSlot(config string, index int) string {
	values := strings.Split(config, "|")
	if index < 0 || index >= len(values) {
		return ""
	}
	return values[index]
}
func NativeHorseSeconds(end, now time.Time) (int64, error) { return WaBaoLeftSeconds(end, now) }
func NativeHorseAddMinutes(now time.Time, value string) (time.Time, error) {
	minutes, err := waBaoDouble(value)
	if err != nil {
		return time.Time{}, err
	}
	millis := minutes * 60000
	if math.IsNaN(millis) || math.IsInf(millis, 0) || millis <= -315537897600000 || millis >= 315537897600000 {
		return time.Time{}, legacy.ErrCLROverflow
	}
	delta := int64(math.Round(millis))
	result := time.Unix(now.Unix()+delta/1000, int64(now.Nanosecond())+(delta%1000)*1000000).In(legacy.Shanghai())
	if _, err = legacy.CLRBusinessDateTime(result, 0); err != nil {
		return time.Time{}, err
	}
	return result, nil
}
func NativeHorseTimeText(seconds int64) string {
	units := []struct {
		limit  int64
		suffix string
	}{{60, "\u79d2"}, {60, "\u5206"}, {24, "\u5c0f\u65f6"}, {30, "\u5929"}, {12, "\u4e2a\u6708"}}
	parts := []string{}
	remaining := seconds
	for _, unit := range units {
		if remaining <= unit.limit {
			if remaining < 0 {
				remaining = 1
			}
			parts = append(parts, strconv.FormatInt(remaining, 10)+unit.suffix)
			remaining = 0
			break
		}
		parts = append(parts, strconv.FormatInt(remaining%unit.limit, 10)+unit.suffix)
		remaining /= unit.limit
	}
	if remaining != 0 {
		parts = append(parts, strconv.FormatInt(remaining, 10)+"\u5e74")
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, "")
}
func (b NativeHorseBusiness) Config(ctx context.Context, site int64, initialize bool) (*NativeWaBaoConfig, error) {
	if b.Store == nil || b.Now == nil || ctx == nil {
		return nil, ErrNativeHorseDependency
	}
	config, err := b.Store.HorseConfig(ctx, site)
	if err != nil || config != nil || !initialize {
		return config, err
	}
	config = &NativeWaBaoConfig{SiteID: site, GameEN: "horse", GameCN: NativeHorseGameName, Config: NativeHorseDefaultConfig, UpdateTime: b.Now(), AddTime: b.Now()}
	if err = b.Store.AddHorseConfig(ctx, config); err != nil {
		return nil, err
	}
	return config, nil
}
func (b NativeHorseBusiness) Index(ctx context.Context, actor NativeWaBaoActor) (NativeHorseIndexState, error) {
	var out NativeHorseIndexState
	config, err := b.Config(ctx, actor.SiteID, true)
	if err != nil {
		return out, err
	}
	out.Config = config
	round, err := b.Store.HorseRound(ctx, actor.SiteID, nil, false)
	if err != nil {
		return out, err
	}
	create := round == nil
	start := int64(0)
	if round != nil {
		if round.Result != "" {
			create = true
		} else {
			out.LeftSeconds, err = NativeHorseSeconds(round.EndTime, b.Now())
			if err != nil {
				return out, err
			}
			if out.LeftSeconds <= 0 {
				if b.Tick == nil || b.Effects == nil {
					return out, ErrNativeHorseDependency
				}
				start = round.PeriodID
				random, err := legacy.NewDefaultFrameworkRandom(b.Tick)
				if err != nil {
					return out, err
				}
				number, err := random.NextRange(1, 7)
				if err != nil {
					return out, err
				}
				round.Number = int64(number)
				round.EndTime = b.Now()
				round.Result = strconv.Itoa(number) + "\u53f7\u9a6c"
				if err = b.Store.UpdateHorseRound(ctx, *round); err != nil {
					return out, err
				}
				period := round.PeriodID
				filter := NativeHorseFilter{SiteID: actor.SiteID, PeriodID: &period}
				total, err := b.Store.CountHorseBets(ctx, filter)
				if err != nil {
					return out, err
				}
				bets, err := b.Store.HorseBets(ctx, filter, NativeWaBaoListWindow{Size: total, Page: 1, Total: total}, false)
				if err != nil {
					return out, err
				}
				paid := int64(0)
				for _, bet := range bets {
					if round.Number == bet.Type {
						odds, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(NativeHorseSlot(config.Config, int(bet.Type))))
						if e != nil {
							odds = 1
						}
						percent, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(NativeHorseSlot(config.Config, 0)))
						if e != nil {
							return out, e
						}
						bet.State = 1
						bet.GetMoney = bet.Money * odds * percent / 100
						paid += bet.GetMoney
						if err = b.Store.UpdateHorseBet(ctx, bet); err != nil {
							return out, err
						}
						if err = b.Store.ChangeHorseMoney(ctx, actor.SiteID, bet.UserID, bet.GetMoney); err != nil {
							return out, err
						}
						if err = b.Effects.SaveHorseBank(ctx, NativeWaBaoBankEntry{SiteID: actor.SiteID, UserID: bet.UserID, Title: "\u6e38\u620f\u8d62\u5e01", Money: strconv.FormatInt(bet.GetMoney, 10), OperatorID: actor.SiteID, OperatorName: "\u7cfb\u7edf", Remark: "\u8d5b\u9a6c\u573a[" + strconv.FormatInt(bet.Type, 10) + "]\u4e2d\u4e86", IP: actor.IP}); err != nil {
							return out, err
						}
						if NativeHorseSlot(actor.SiteVersion, 46) == "1" {
							if err = b.Effects.SaveHorseMessage(ctx, NativeWaBaoMessage{SiteID: actor.SiteID, UserID: bet.UserID, Sender: "\u7cfb\u7edf\u6d88\u606f", Title: "\u7b2c" + strconv.FormatInt(round.PeriodID, 10) + "\u671f\u8d5b\u9a6c\u8d62\u4e86", Content: "\u8d5b\u9a6c" + strconv.FormatInt(round.PeriodID, 10) + "\u671f\u6295\u6ce8[" + strconv.FormatInt(bet.Type, 10) + "]\u8d62:" + strconv.FormatInt(bet.GetMoney, 10) + "\u4e2a" + actor.MoneyName}); err != nil {
								return out, err
							}
						}
						if err = b.Store.SaveHorseRank(ctx, actor.SiteID, bet.UserID, bet.Nickname, true, bet.GetMoney); err != nil {
							return out, err
						}
					} else {
						// Preserve the source's requesting-user loser rank, not the bet owner.
						if err = b.Store.SaveHorseRank(ctx, actor.SiteID, actor.UserID, actor.Nickname, false, bet.Money); err != nil {
							return out, err
						}
					}
				}
				if err = b.Store.MarkHorseLosers(ctx, actor.SiteID, round.PeriodID); err != nil {
					return out, err
				}
				round.WinAllMoney = paid
				if err = b.Store.UpdateHorseRound(ctx, *round); err != nil {
					return out, err
				}
				create = true
			}
		}
	}
	if create {
		if start == 0 {
			start = 1000
		}
		round = &NativeHorseRound{SiteID: actor.SiteID, PeriodID: start + 1, StartTime: b.Now(), Result: ""}
		round.EndTime, err = NativeHorseAddMinutes(b.Now(), NativeHorseSlot(config.Config, 7))
		if err != nil {
			return out, err
		}
		if err = b.Store.AddHorseRound(ctx, round); err != nil {
			return out, err
		}
		out.LeftSeconds, err = NativeHorseSeconds(round.EndTime, b.Now())
		if err != nil {
			return out, err
		}
	}
	out.Current = round
	out.Last, err = b.Store.HorseRound(ctx, actor.SiteID, nil, true)
	if err != nil {
		return out, err
	}
	out.ShowChat = 5
	if value := NativeHorseSlot(config.Config, 10); value != "" {
		out.ShowChat, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
	}
	return out, err
}
func (b NativeHorseBusiness) Doit(ctx context.Context, actor NativeWaBaoActor, id, choice, action, money string) (NativeHorseDoitState, error) {
	return b.DoitWithMoney(ctx, actor, id, choice, action, func() (string, error) { return money, nil })
}
func (b NativeHorseBusiness) DoitWithMoney(ctx context.Context, actor NativeWaBaoActor, id, choice, action string, readMoney func() (string, error)) (NativeHorseDoitState, error) {
	out := NativeHorseDoitState{Choice: choice}
	config, err := b.Config(ctx, actor.SiteID, false)
	if err != nil {
		return out, err
	}
	out.Config = config
	if config == nil {
		out.Tip = "\u6b64\u6e38\u620f\u8fd8\u6ca1\u6709\u914d\u7f6e\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u914d\u7f6e\uff01"
		return out, nil
	}
	for slot, target := range map[int]*int64{8: &out.Min, 9: &out.Max, 0: &out.Percent} {
		*target, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(NativeHorseSlot(config.Config, slot)))
		if err != nil {
			out.Tip = "\u6b64\u6e38\u620f\u8fd8\u6ca1\u6709\u914d\u7f6e\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u914d\u7f6e\uff01"
			return out, nil
		}
	}
	out.CountLimit = 5
	if value := NativeHorseSlot(config.Config, 11); WaBaoNumeric(value) {
		out.CountLimit, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
		if err != nil {
			return out, err
		}
	}
	out.MoneyLimit = NativeHorseSlot(config.Config, 12)
	if !WaBaoNumeric(out.MoneyLimit) {
		out.MoneyLimit = "0"
	}
	period, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(id))
	if err != nil {
		return out, err
	}
	out.Current, err = b.Store.HorseRound(ctx, actor.SiteID, &period, false)
	if err != nil {
		return out, err
	}
	if out.Current == nil {
		out.Tip = "\u4e0d\u5b58\u5728\u6b64\u671f\uff01"
		return out, nil
	}
	if out.Current.Result != "" {
		out.Tip = "\u6b64\u671f\u5df2\u7ed3\u675f"
		return out, nil
	}
	out.LeftSeconds, err = NativeHorseSeconds(out.Current.EndTime, b.Now())
	if err != nil {
		return out, err
	}
	if out.LeftSeconds < 10 {
		out.Tip = "\u6700\u540e10\u79d2\u4e0d\u80fd\u6295\u6ce8\u4e86\uff01"
		return out, nil
	}
	filter := NativeHorseFilter{SiteID: actor.SiteID, UserID: &actor.UserID, PeriodID: &period}
	count, err := b.Store.CountHorseBets(ctx, filter)
	if err != nil {
		return out, err
	}
	if out.CountLimit != 0 && count >= out.CountLimit {
		out.Tip = "\u6bcf\u671f\u6700\u591a\u4e0b" + strconv.FormatInt(out.CountLimit, 10) + "\u6ce8\uff01\u60a8\u5df2\u4e0b" + strconv.FormatInt(count, 10) + "\u6ce8\u4e86\uff01"
		return out, nil
	}
	if action != "gomod" {
		return out, nil
	}
	if choice != "1" && choice != "2" && choice != "3" && choice != "4" && choice != "5" && choice != "6" {
		out.Choice = "1"
	}
	if readMoney == nil {
		out.Error = ErrNativeHorseDependency
		return out, nil
	}
	money, err := readMoney()
	if err != nil {
		out.Error = err
		return out, nil
	}
	out.Money = money
	if !WaBaoNumeric(money) {
		out.Money = "0"
	}
	if out.Money == "0" {
		out.Info = "NUMBER"
		return out, nil
	}
	amount, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(out.Money))
	if err != nil {
		out.Error = err
		return out, nil
	}
	if actor.Money < amount {
		out.Info = "NOMONEY"
		return out, nil
	}
	if amount < out.Min || amount > out.Max {
		out.Info = "NUMBER"
		return out, nil
	}
	if out.MoneyLimit != "0" {
		total, e := b.Store.TotalHorseBets(ctx, filter)
		if e != nil {
			out.Error = e
			return out, nil
		}
		cap, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(out.MoneyLimit))
		if e != nil {
			out.Error = e
			return out, nil
		}
		if total+amount > cap {
			out.Tip = "\u6bcf\u671f\u6700\u591a\u6295" + out.MoneyLimit + "\u5e01\uff01\u60a8\u5df2\u6295" + strconv.FormatInt(total, 10) + "\u5e01\u4e86\uff0c\u52a0\u4e0a\u672c\u6b21\u6295\u6ce8\u5e01\u5df2\u8d85\u8fc7\u6700\u5927\u9650\u989d\uff01"
			return out, nil
		}
	}
	bet := NativeHorseBet{SiteID: actor.SiteID, UserID: actor.UserID, Nickname: actor.Nickname, PeriodID: period, Money: amount, TypesName: out.Choice + "\u53f7\u9a6c"}
	bet.Type, _ = strconv.ParseInt(out.Choice, 10, 64)
	// Each source command commits independently. Never retry or wrap these in a
	// compensating transaction; a later exception retains earlier mutations.
	if err = b.Store.AddHorseBet(ctx, &bet); err != nil {
		out.Error = err
		return out, nil
	}
	if err = b.Store.ChangeHorseMoney(ctx, actor.SiteID, actor.UserID, -amount); err != nil {
		out.Error = err
		return out, nil
	}
	if b.Effects == nil {
		out.Error = ErrNativeHorseDependency
		return out, nil
	}
	if err = b.Effects.SaveHorseBank(ctx, NativeWaBaoBankEntry{SiteID: actor.SiteID, UserID: actor.UserID, Title: "\u6e38\u620f\u4e0b\u6ce8", Money: "-" + out.Money, OperatorID: actor.UserID, OperatorName: actor.Nickname, Remark: "\u8d5b\u9a6c\u4e0b\u6ce8", IP: actor.IP}); err != nil {
		out.Error = err
		return out, nil
	}
	if config.UpdateTime.Day() == b.Now().Day() {
		config.TodayTimes++
		config.TodayMoney += amount
	} else {
		config.TodayTimes = 1
		config.TodayMoney = amount
		config.UpdateTime = b.Now()
	}
	if err = b.Store.UpdateHorseConfig(ctx, *config); err != nil {
		out.Error = err
		return out, nil
	}
	out.Current.Bets[bet.Type-1] += amount
	if err = b.Store.UpdateHorseRound(ctx, *out.Current); err != nil {
		out.Error = err
		return out, nil
	}
	out.Info = "OK"
	actor.Now = b.Now()
	out.Error = b.Effects.HorseUserAction(ctx, actor)
	return out, nil
}
func (b NativeHorseBusiness) SaveConfig(ctx context.Context, config *NativeWaBaoConfig, parameters [13]string) ([13]string, string, error) {
	for i := range parameters {
		if !WaBaoNumeric(parameters[i]) {
			parameters[i] = "0"
		}
		if i == 11 {
			value, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(parameters[10]))
			if err != nil {
				return parameters, "", err
			}
			if value > 10 {
				parameters[10] = "10"
			}
		}
	}
	config.Config = strings.Join(parameters[:], "|")
	if err := b.Store.UpdateHorseConfig(ctx, *config); err != nil {
		return parameters, "", err
	}
	return parameters, "OK", nil
}
