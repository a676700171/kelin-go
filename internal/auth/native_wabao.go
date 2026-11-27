package auth

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeWaBaoDependency = errors.New("native waBao dependency unavailable")

type NativeWaBaoCommandFailure struct {
	Command          string
	CommandCommitted bool
	Cause            error
}

func (e *NativeWaBaoCommandFailure) Error() string {
	return "native waBao storage failed after " + e.Command
}
func (e *NativeWaBaoCommandFailure) Unwrap() error { return e.Cause }

const NativeWaBaoDefaultConfig = "95|1.95|5|7|10|15|25|5|100|20000|1000000|5|2|50|8|100|25|1.95|3|0|0|40"

type NativeWaBaoConfig struct {
	ID, SiteID, TodayTimes, TodayMoney, HangBiaoShi int64
	GameEN, GameCN, Config                          string
	UpdateTime, AddTime                             time.Time
}

func (c NativeWaBaoConfig) Slot(index int) string {
	values := strings.Split(c.Config, "|")
	if index < 0 || index >= len(values) {
		return ""
	}
	return values[index]
}

func (c *NativeWaBaoConfig) SetSlot(index int, value string) error {
	values := strings.Split(c.Config, "|")
	if index < 0 || index >= len(values) {
		return ErrNativeWaBaoDependency
	}
	values[index] = value
	c.Config = strings.Join(values, "|")
	return nil
}

type NativeWaBaoRound struct {
	ID, SiteID, Period, State, HangBiaoShi int64
	Year                                   string
	Balls                                  [8]string
	OpenTime                               time.Time
}

type NativeWaBaoBet struct {
	ID, SiteID, BookID, Period, UserID, Type, Num, BetMoney, GetMoney, State, Attribute, HangBiaoShi int64
	Year, Nickname, Content, IDName                                                                  string
	BetTime                                                                                          time.Time
}

type NativeWaBaoRank struct {
	ID, SiteID, UserID, TimesTotal, RankTimes, MoneyTotal, RankMoney, HangBiaoShi int64
	GameEN, GameCN, Nickname                                                      string
}

type NativeWaBaoFilter struct {
	SiteID                        int64
	BookID, Period, UserID, Type  *int64
	Year, State                   string
	Redeemable, Unsettled, Opened bool
}

type NativeWaBaoListWindow struct{ Size, Page, Total int64 }
type NativeWaBaoStatistics struct{ People, Money, Count, Winners, WinningCount, Prize string }

// Each method is an independent original command. The game must not wrap this
// interface in a new transaction: failed tails leave earlier writes committed.
type NativeWaBaoStore interface {
	Config(context.Context, int64) (*NativeWaBaoConfig, error)
	AddConfig(context.Context, *NativeWaBaoConfig) error
	UpdateConfig(context.Context, NativeWaBaoConfig) error
	LatestRound(context.Context, int64) (*NativeWaBaoRound, error)
	Round(context.Context, int64, int64) (*NativeWaBaoRound, error)
	AddRound(context.Context, *NativeWaBaoRound) error
	UpdateRound(context.Context, NativeWaBaoRound) error
	PassCount(context.Context, int64) (int64, error)
	CountRounds(context.Context, NativeWaBaoFilter) (int64, error)
	Rounds(context.Context, NativeWaBaoFilter, NativeWaBaoListWindow) ([]NativeWaBaoRound, error)
	CountBets(context.Context, NativeWaBaoFilter) (int64, error)
	BetTotal(context.Context, NativeWaBaoFilter) (int64, error)
	Bets(context.Context, NativeWaBaoFilter, *NativeWaBaoListWindow) ([]NativeWaBaoBet, error)
	Winners(context.Context, NativeWaBaoFilter, NativeWaBaoListWindow) ([]NativeWaBaoBet, error)
	Statistics(context.Context, NativeWaBaoFilter) (NativeWaBaoStatistics, error)
	AddBet(context.Context, *NativeWaBaoBet) error
	UpdateBet(context.Context, NativeWaBaoBet) error
	MarkRedeemed(context.Context, int64) error
	DebitMoney(context.Context, int64, int64, int64) error
	ChangeMoney(context.Context, int64, int64, int64) error
	Rank(context.Context, int64, int64) (*NativeWaBaoRank, error)
	AddRank(context.Context, *NativeWaBaoRank) error
	UpdateRank(context.Context, NativeWaBaoRank) error
	CountRanks(context.Context, int64, string) (int64, error)
	Ranks(context.Context, int64, string, *NativeWaBaoListWindow, int) ([]NativeWaBaoRank, error)
}

type NativeWaBaoActor struct {
	SiteID, UserID, Money                                 int64
	Nickname                                              string
	Manager                                               bool
	Now                                                   time.Time
	IP, SiteVersion, SiteNickname, MoneyName, ActionState string
	ActionTime                                            time.Time
	ActionStateRead                                       bool
}

type NativeWaBaoBankEntry struct {
	SiteID, UserID, OperatorID             int64
	Title, Money, OperatorName, Remark, IP string
}

type NativeWaBaoActionNotice struct{ Message string }

func (e *NativeWaBaoActionNotice) Error() string { return "native waBao daily-task completion notice" }

type NativeWaBaoMessage struct {
	SiteID, UserID         int64
	Sender, Title, Content string
}

type NativeWaBaoEffects interface {
	SaveWaBaoBank(context.Context, NativeWaBaoBankEntry) error
	SaveWaBaoMessage(context.Context, NativeWaBaoMessage) error
	WaBaoUserAction(context.Context, NativeWaBaoActor, int) error
}

type NativeWaBaoBusiness struct {
	Store     NativeWaBaoStore
	Effects   NativeWaBaoEffects
	TickCount func() (int32, error)
}

type NativeWaBaoOutcome struct {
	Info, Message                      string
	Status                             int
	Committed                          bool
	OriginalNoMutationSuccessConfirmed bool
	Writes                             int
}

type NativeWaBaoFailure struct {
	Stage  string
	Writes int
	Cause  error
}

func (e *NativeWaBaoFailure) Error() string { return "native waBao failed at " + e.Stage }
func (e *NativeWaBaoFailure) Unwrap() error { return e.Cause }

func WaBaoCountNum(content string) int64 {
	var count int64
	for _, value := range strings.Split(content, ",") {
		if strings.TrimSpace(value) != "" {
			count++
		}
	}
	return count
}

func WaBaoPlayName(id int64) string {
	names := map[int64]string{1: "\u5927\u5c0f", 2: "\u603b\u548c9,10,11,12", 3: "\u603b\u548c8,13", 4: "\u603b\u548c7,14", 5: "\u603b\u548c6,15", 6: "\u603b\u548c5,16", 13: "\u603b\u548c4,17", 14: "\u5bf9\u5b50", 15: "\u6307\u5b9a\u8c79\u5b50", 16: "\u4efb\u610f\u8c79\u5b50", 17: "\u5355\u53cc"}
	if value, ok := names[id]; ok {
		return value
	}
	return " "
}

func WaBaoBigSmall(sum string) string {
	if strings.Contains(",11,12,13,14,15,16,17,", ","+sum+",") {
		return "\u5927"
	}
	if strings.Contains(",4,5,6,7,8,9,10,", ","+sum+",") {
		return "\u5c0f"
	}
	return " "
}

func WaBaoSingleDouble(sum string) string {
	if strings.Contains(",5,7,9,11,13,15,17,", ","+sum+",") {
		return "\u5355"
	}
	if strings.Contains(",4,6,8,10,12,14,16,", ","+sum+",") {
		return "\u53cc"
	}
	return " "
}

func WaBaoIsWin(id int64, content string, balls [8]string) bool {
	triple := balls[0] == balls[2] && balls[2] == balls[1]
	switch id {
	case 1:
		return !triple && content == WaBaoBigSmall(balls[3])
	case 17:
		return !triple && content == WaBaoSingleDouble(balls[3])
	case 2, 3, 4, 5, 6, 13:
		allowed := map[int64]string{2: ",9,10,11,12,", 3: ",8,13,", 4: ",7,14,", 5: ",6,15,", 6: ",5,16,", 13: ",4,17,"}
		return !triple && strings.Contains(allowed[id], ","+content+",") && balls[3] == content
	case 14:
		combined := balls[0] + balls[1] + balls[2]
		return !triple && content != "" && len(strings.ReplaceAll(combined, content, "")) == len(combined)-2
	case 15:
		// Latest Tool uses the sum slot here, not ball1. Preserve its actual
		// comparison; the display's advertised triple does not override it.
		return balls[3] == content && balls[3] == balls[2] && balls[2] == balls[1]
	case 16:
		return triple
	}
	return false
}

func waBaoInt(value string) (int64, error) {
	return legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
}
func WaBaoNumeric(value string) bool {
	trimmed := legacy.TextFromString(value).Trim()
	if len(trimmed) != 0 && trimmed[0] == '-' {
		return false
	}
	ok, err := legacy.CLRIsNumericZhCN(legacy.TextFromString(value))
	return err == nil && ok
}

func WaBaoLeftSeconds(open, now time.Time) (int64, error) {
	date, err := legacy.CLRBusinessDateTime(open, 0)
	if err != nil {
		return 0, err
	}
	current, err := legacy.CLRBusinessDateTime(now, 0)
	if err != nil {
		return 0, err
	}
	ticks, err := legacy.CLRDateTimeSubtract(date, current)
	if err != nil {
		return 0, err
	}
	text, err := wapReferenceDateDefaultDoubleText(float64(ticks) * 1e-7)
	if err != nil {
		return 0, err
	}
	head, err := wapReferenceDateSecondsHead(text)
	if err != nil {
		return 0, err
	}
	return legacy.ParseCLRInt64ZhCN(head)
}

func waBaoDouble(value string) (float64, error) {
	raw := strings.Trim(strings.TrimRight(value, "\x00"), " \t\r\n\v\f")
	switch strings.TrimSpace(raw) {
	case "\u975e\u6570\u5b57":
		return math.NaN(), nil
	case "\u6b63\u65e0\u7a77\u5927":
		return math.Inf(1), nil
	case "\u8d1f\u65e0\u7a77\u5927":
		return math.Inf(-1), nil
	}
	i := 0
	if i < len(raw) && (raw[i] == '+' || raw[i] == '-') {
		i++
	}
	digits, dot := false, false
	for i < len(raw) {
		c := raw[i]
		if c >= '0' && c <= '9' {
			digits = true
		} else if c == ',' && digits && !dot {
		} else if c == '.' && !dot {
			dot = true
		} else {
			break
		}
		i++
	}
	if !digits {
		return 0, legacy.ErrCLRFormat
	}
	if i < len(raw) && (raw[i] == 'e' || raw[i] == 'E') {
		i++
		if i < len(raw) && (raw[i] == '+' || raw[i] == '-') {
			i++
		}
		start := i
		for i < len(raw) && raw[i] >= '0' && raw[i] <= '9' {
			i++
		}
		if start == i {
			return 0, legacy.ErrCLRFormat
		}
	}
	if i != len(raw) {
		return 0, legacy.ErrCLRFormat
	}
	number, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", ""), 64)
	if err != nil {
		return 0, legacy.ErrCLROverflow
	}
	return number, nil
}

func WaBaoDraw(tick int32, pass int64, threshold int) ([8]string, string, error) {
	var balls [8]string
	random := legacy.NewFrameworkRandom(tick)
	var children [3]*legacy.FrameworkRandom
	for i := range children {
		seed, err := random.NextRange(1000, 9999999)
		if err != nil {
			return balls, "", err
		}
		children[i] = legacy.NewFrameworkRandom(int32(seed))
		value, err := children[i].NextRange(1, 7)
		if err != nil {
			return balls, "", err
		}
		balls[i] = strconv.Itoa(value)
	}
	if balls[0] == balls[1] && balls[0] == balls[2] {
		for i := 1; i < 3; i++ {
			value, err := children[i].NextRange(1, 7)
			if err != nil {
				return balls, "", err
			}
			balls[i] = strconv.Itoa(value)
		}
	}
	replacement := ""
	if pass == 0 || pass > int64(threshold) {
		balls[1], balls[2] = balls[0], balls[0]
		value, err := children[2].NextRange(50, 100)
		if err != nil {
			return balls, "", err
		}
		replacement = strconv.Itoa(value)
	}
	var sum int
	for i := 0; i < 3; i++ {
		value, _ := strconv.Atoi(balls[i])
		sum += value
	}
	balls[3] = strconv.Itoa(sum)
	balls[4], balls[5] = WaBaoBigSmall(balls[3]), WaBaoSingleDouble(balls[3])
	if balls[0] == balls[1] || balls[0] == balls[2] || balls[1] == balls[2] {
		balls[6] = "\u5bf9"
	}
	if balls[0] == balls[1] && balls[0] == balls[2] {
		balls[7] = "\u8c79"
		balls[4], balls[5], balls[6] = "", "", ""
	}
	return balls, replacement, nil
}

func waBaoPrize(money int64, odds, percent string) (int64, error) {
	multiplier, err := waBaoDouble(odds)
	if err != nil {
		return 0, err
	}
	rate, err := waBaoDouble(percent)
	if err != nil {
		return 0, err
	}
	value := math.RoundToEven(float64(money) * multiplier * rate / 100)
	if math.IsNaN(value) || math.IsInf(value, 0) || value < -9223372036854775808.0 || value >= 9223372036854775808.0 {
		return 0, ErrNativeWaBaoDependency
	}
	return int64(value), nil
}

func (b NativeWaBaoBusiness) saveRank(ctx context.Context, bet NativeWaBaoBet, won bool, money int64) error {
	rank, err := b.Store.Rank(ctx, bet.SiteID, bet.UserID)
	if err != nil {
		return err
	}
	fresh := rank == nil
	if fresh {
		rank = &NativeWaBaoRank{SiteID: bet.SiteID, UserID: bet.UserID, GameEN: "waBao"}
	}
	rank.GameCN, rank.Nickname = "\u6316\u5b9d", bet.Nickname
	rank.TimesTotal++
	rank.MoneyTotal += money
	if won {
		rank.RankTimes++
		rank.RankMoney += money
	} else {
		rank.RankTimes--
		rank.RankMoney -= money
	}
	if fresh {
		return b.Store.AddRank(ctx, rank)
	}
	return b.Store.UpdateRank(ctx, *rank)
}

func (b NativeWaBaoBusiness) Index(ctx context.Context, actor NativeWaBaoActor) (*NativeWaBaoConfig, *NativeWaBaoRound, error) {
	if b.Store == nil || b.TickCount == nil {
		return nil, nil, ErrNativeWaBaoDependency
	}
	config, err := b.Store.Config(ctx, actor.SiteID)
	if err != nil {
		return nil, nil, err
	}
	if config == nil {
		config = &NativeWaBaoConfig{SiteID: actor.SiteID, GameEN: "waBao", GameCN: "\u6316\u5b9d", Config: NativeWaBaoDefaultConfig, UpdateTime: actor.Now, AddTime: actor.Now}
		if err = b.Store.AddConfig(ctx, config); err != nil {
			return nil, nil, err
		}
	}
	round, err := b.Store.LatestRound(ctx, actor.SiteID)
	if err != nil {
		return nil, nil, err
	}
	var left int64
	if round != nil && round.State == 0 {
		left, err = WaBaoLeftSeconds(round.OpenTime, actor.Now)
		if err != nil {
			return nil, nil, err
		}
	}
	start := int64(0)
	create := round == nil || round.State != 0
	if round != nil && round.State == 0 && left <= 0 {
		start = round.Period
		threshold := config.Slot(21)
		if !WaBaoNumeric(threshold) {
			threshold = "40"
		}
		max, err := strconv.ParseInt(strings.TrimSpace(threshold), 10, 32)
		if err != nil {
			return nil, nil, err
		}
		tick, err := b.TickCount()
		if err != nil {
			return nil, nil, err
		}
		pass, err := b.Store.PassCount(ctx, actor.SiteID)
		if err != nil {
			return nil, nil, err
		}
		balls, replacement, err := WaBaoDraw(tick, pass, int(max))
		if err != nil {
			return nil, nil, err
		}
		if replacement != "" {
			if err = config.SetSlot(21, replacement); err != nil {
				return nil, nil, err
			}
			if err = b.Store.UpdateConfig(ctx, *config); err != nil {
				return nil, nil, err
			}
		}
		round.Balls, round.State = balls, 2
		if err = b.Store.UpdateRound(ctx, *round); err != nil {
			return nil, nil, err
		}
		bets, err := b.Store.Bets(ctx, NativeWaBaoFilter{SiteID: actor.SiteID, BookID: &round.ID, Unsettled: true}, nil)
		if err != nil {
			return nil, nil, err
		}
		for i := range bets {
			bet := bets[i]
			choices := []string{strings.TrimPrefix(bet.Content, ",")}
			if bet.Num > 1 {
				choices = strings.Split(bet.Content, ",")
			}
			for _, choice := range choices {
				if bet.Num <= 1 || choice != "" || bet.Type == 16 {
					won := WaBaoIsWin(bet.Type, choice, round.Balls)
					money := bet.BetMoney
					if won {
						money, err = waBaoPrize(bet.BetMoney, config.Slot(int(bet.Type)), config.Slot(0))
						if err != nil {
							return nil, nil, err
						}
						if bet.Num > 1 {
							bet.Attribute++
							bet.GetMoney += money
						} else {
							bet.GetMoney = money
						}
					}
					if err = b.saveRank(ctx, bet, won, money); err != nil {
						return nil, nil, err
					}
				}
				// The original update sits outside the empty-choice branch.
				// A leading/trailing comma still commits an UpdateBet command.
				if bet.Num > 1 {
					bet.Attribute, bet.State = 0, 1
					if err = b.Store.UpdateBet(ctx, bet); err != nil {
						return nil, nil, err
					}
				}
			}
			if bet.Num <= 1 {
				bet.Attribute, bet.State = 0, 1
				if err = b.Store.UpdateBet(ctx, bet); err != nil {
					return nil, nil, err
				}
			}
		}
		create = true
	}
	if create {
		if start == 0 {
			start = 1000
		}
		minutes, err := waBaoDouble(config.Slot(7))
		if err != nil || math.IsNaN(minutes) || math.IsInf(minutes, 0) || math.Abs(minutes*60000) >= 315537897600000.0 {
			if err == nil {
				err = ErrNativeWaBaoDependency
			}
			return nil, nil, err
		}
		// Framework DateTime.AddMinutes rounds milliseconds away from zero.
		millis := int64(math.Round(minutes * 60000))
		opens := actor.Now.AddDate(0, 0, int(millis/86400000)).Add(time.Duration(millis%86400000) * time.Millisecond)
		if opens.Year() < 1 || opens.Year() > 9999 {
			return nil, nil, legacy.ErrCLROverflow
		}
		round = &NativeWaBaoRound{SiteID: actor.SiteID, Period: start + 1, Year: strconv.Itoa(actor.Now.Year()), OpenTime: opens}
		if err = b.Store.AddRound(ctx, round); err != nil {
			return nil, nil, err
		}
	}
	return config, round, nil
}

func (b NativeWaBaoBusiness) Bet(ctx context.Context, actor NativeWaBaoActor, config NativeWaBaoConfig, round NativeWaBaoRound, play, content, money string) (out NativeWaBaoOutcome, err error) {
	out.Status = 200
	if b.Store == nil || b.Effects == nil {
		return out, ErrNativeWaBaoDependency
	}
	if actor.UserID == 0 {
		out.Status = 401
		out.Message = "\u8bf7\u5148\u767b\u5f55\uff01"
		return out, nil
	}
	if round.State != 0 {
		out.Status = 409
		out.Message = "\u6b64\u671f\u5df2\u7ed3\u675f\u4e0b\u6ce8\uff01"
		return out, nil
	}
	left, err := WaBaoLeftSeconds(round.OpenTime, actor.Now)
	if err != nil {
		return out, err
	}
	if left < 10 {
		out.Status = 409
		out.Message = "\u6700\u540e10\u79d2\u4e0d\u80fd\u6295\u6ce8\u4e86\uff01"
		return out, nil
	}
	min, err := waBaoInt(config.Slot(8))
	if err != nil {
		return out, err
	}
	max, err := waBaoInt(config.Slot(9))
	if err != nil {
		return out, err
	}
	limit, err := waBaoInt(config.Slot(18))
	if err != nil {
		return out, err
	}
	filter := NativeWaBaoFilter{SiteID: actor.SiteID, UserID: &actor.UserID, BookID: &round.ID}
	count, err := b.Store.CountBets(ctx, filter)
	if err != nil {
		return out, err
	}
	if limit != 0 && count >= limit {
		out.Status = 429
		out.Message = fmt.Sprintf("\u6bcf\u671f\u6700\u591a\u4e0b%d\u6ce8\uff01\u60a8\u5df2\u4e0b%d\u6ce8\u4e86\uff01", limit, count)
		return out, nil
	}
	if !WaBaoNumeric(money) {
		money = "0"
	}
	num := WaBaoCountNum(content)
	if money == "0" || strings.TrimSpace(content) == "" || num == 0 {
		out.Info = "NUMBER"
		return out, nil
	}
	stake, err := waBaoInt(money)
	if err != nil {
		return out, err
	}
	cost := stake * num // Original unchecked Int64 multiplication precedes all limits.
	if actor.Money < cost {
		out.Info = "NOMONEY"
		return out, nil
	}
	if stake < min || stake > max {
		out.Info = "NUMBER"
		return out, nil
	}
	playID, err := waBaoInt(play)
	if err != nil {
		return out, err
	}
	if play == "16" {
		content = ""
	}
	for _, slot := range []int{19, 20} {
		capText := config.Slot(slot)
		if !WaBaoNumeric(capText) {
			capText = "0"
		}
		if capText == "0" {
			continue
		}
		cap, err := waBaoInt(capText)
		if err != nil {
			return out, err
		}
		selected := filter
		if slot == 20 {
			selected.Type = &playID
		}
		used, err := b.Store.BetTotal(ctx, selected)
		if err != nil {
			return out, err
		}
		if used+cost > cap {
			out.Status = 429
			if slot == 19 {
				out.Message = fmt.Sprintf("\u6bcf\u671f\u6700\u591a\u6295%s\u5e01\uff01\u60a8\u5df2\u6295%d\u5e01\u4e86\uff0c\u52a0\u4e0a\u672c\u6b21\u6295\u6ce8\u5e01\u5df2\u8d85\u8fc7\u6700\u5927\u9650\u989d\uff01", capText, used)
			} else {
				out.Message = fmt.Sprintf("\u6bcf\u671f\u6bcf\u79cd\u73a9\u6cd5\u6700\u591a\u6295%s\u5e01\uff01\u60a8\u5df2\u6295%d\u5e01\u4e86\uff0c\u52a0\u4e0a\u672c\u6b21\u6295\u6ce8\u5e01\u5df2\u8d85\u8fc7\u6700\u5927\u9650\u989d\uff01", capText, used)
			}
			return out, nil
		}
	}
	stage := "bet insert"
	defer func() {
		if err != nil {
			err = &NativeWaBaoFailure{Stage: stage, Writes: out.Writes, Cause: err}
		}
	}()
	bet := NativeWaBaoBet{SiteID: actor.SiteID, BookID: round.ID, Year: round.Year, Period: round.Period, UserID: actor.UserID, Nickname: actor.Nickname, Type: playID, Content: content, BetTime: actor.Now, BetMoney: stake, Num: num}
	if err = b.Store.AddBet(ctx, &bet); err != nil {
		return out, err
	}
	out.Writes++
	stage = "balance debit"
	if err = b.Store.DebitMoney(ctx, actor.SiteID, actor.UserID, cost); err != nil {
		return out, err
	}
	out.Writes++
	stage = "bank log"
	if err = b.Effects.SaveWaBaoBank(ctx, NativeWaBaoBankEntry{SiteID: actor.SiteID, UserID: actor.UserID, OperatorID: actor.UserID, OperatorName: actor.Nickname, Title: "\u6e38\u620f\u4e0b\u6ce8", Money: "-" + strconv.FormatInt(cost, 10), Remark: "\u6316\u5b9d\u4e0b\u6ce8", IP: actor.IP}); err != nil {
		return out, err
	}
	out.Writes++
	if config.UpdateTime.Day() == actor.Now.Day() {
		config.TodayTimes++
		config.TodayMoney += cost
	} else {
		config.TodayTimes = 1
		config.TodayMoney = cost
		config.UpdateTime = actor.Now
	}
	stage = "daily config"
	if err = b.Store.UpdateConfig(ctx, config); err != nil {
		return out, err
	}
	out.Writes++
	stage = "user action 14"
	if err = b.Effects.WaBaoUserAction(ctx, actor, 14); err != nil {
		var notice *NativeWaBaoActionNotice
		if errors.As(err, &notice) {
			out.Message = notice.Message
			err = nil
			return out, nil
		}
		return out, err
	}
	out.Writes++
	out.Info, out.Committed = "OK", true
	return out, nil
}

func (b NativeWaBaoBusiness) Redeem(ctx context.Context, actor NativeWaBaoActor) (out NativeWaBaoOutcome, err error) {
	out.Status = 200
	if b.Store == nil || b.Effects == nil {
		return out, ErrNativeWaBaoDependency
	}
	if actor.UserID == 0 {
		out.Status = 401
		out.Message = "\u8bf7\u5148\u767b\u5f55\uff01"
		return out, nil
	}
	stage := "redeem query"
	defer func() {
		if err != nil {
			err = &NativeWaBaoFailure{Stage: stage, Writes: out.Writes, Cause: err}
		}
	}()
	rows, err := b.Store.Bets(ctx, NativeWaBaoFilter{SiteID: actor.SiteID, UserID: &actor.UserID, Redeemable: true}, nil)
	if err != nil {
		return out, err
	}
	var total int64
	for _, bet := range rows {
		total += bet.GetMoney
		stage = "mark redeemed"
		if err = b.Store.MarkRedeemed(ctx, bet.ID); err != nil {
			return out, err
		}
		out.Writes++
	}
	if total <= 0 {
		out.Info = "NO"
		return out, nil
	}
	text := strconv.FormatInt(total, 10)
	stage = "redeem credit"
	if err = b.Store.ChangeMoney(ctx, actor.SiteID, actor.UserID, total); err != nil {
		return out, err
	}
	out.Writes++
	stage = "redeem bank"
	if err = b.Effects.SaveWaBaoBank(ctx, NativeWaBaoBankEntry{SiteID: actor.SiteID, UserID: actor.UserID, OperatorID: actor.UserID, OperatorName: actor.Nickname, Title: "\u6316\u5b9d\u7adf\u731c\u5151\u5956", Money: text, Remark: fmt.Sprintf("\u5171\u5151%d\u6ce8", len(rows)), IP: actor.IP}); err != nil {
		return out, err
	}
	out.Writes++
	stage = "redeem message"
	if err = b.Effects.SaveWaBaoMessage(ctx, NativeWaBaoMessage{SiteID: actor.SiteID, UserID: actor.UserID, Sender: "\u7cfb\u7edf\u6d88\u606f", Title: "\u6316\u5b9d\u7adf\u731c\u5956\u6210\u529f", Content: fmt.Sprintf("\u672c\u6b21\u5171\u5151%d\u6ce8\uff0c\u603b\u5956\u91d1:%s", len(rows), text)}); err != nil {
		return out, err
	}
	out.Writes++
	out.Info, out.Committed = "OK", true
	return out, nil
}

func (b NativeWaBaoBusiness) Rebate(ctx context.Context, actor NativeWaBaoActor, kind, num, percent, message string) (out NativeWaBaoOutcome, err error) {
	out.Status = 200
	if b.Store == nil || b.Effects == nil {
		return out, ErrNativeWaBaoDependency
	}
	if !actor.Manager {
		out.Status = 403
		out.Message = "\u6ca1\u6709\u7ba1\u7406\u6743\u9650\uff01"
		return out, nil
	}
	if !WaBaoNumeric(num) {
		num = "0"
	}
	if !WaBaoNumeric(percent) {
		percent = "0"
	}
	if percent == "0" {
		out.Status = 400
		out.Message = "\u8fd4\u5956\u6bd4\u7387\u4e0d\u80fd\u4e3a0\uff01"
		return out, nil
	}
	top, err := strconv.ParseInt(strings.TrimSpace(num), 10, 32)
	if err != nil {
		return out, err
	}
	if top < 0 {
		return out, ErrNativeWaBaoDependency
	}
	per, err := waBaoInt(percent)
	if err != nil {
		return out, err
	}
	stage := "rebate query"
	defer func() {
		if err != nil {
			err = &NativeWaBaoFailure{Stage: stage, Writes: out.Writes, Cause: err}
		}
	}()
	rows, err := b.Store.Ranks(ctx, actor.SiteID, kind, nil, int(top))
	if err != nil {
		return out, err
	}
	for _, rank := range rows {
		if rank.RankMoney == math.MinInt64 {
			return out, ErrNativeWaBaoDependency
		}
		money := rank.RankMoney
		if money < 0 {
			money = -money
		}
		money = money * per / 100
		stage = "rebate credit"
		if err = b.Store.ChangeMoney(ctx, actor.SiteID, rank.UserID, money); err != nil {
			return out, err
		}
		out.Writes++
		stage = "rebate bank"
		if err = b.Effects.SaveWaBaoBank(ctx, NativeWaBaoBankEntry{SiteID: actor.SiteID, UserID: rank.UserID, OperatorID: actor.UserID, OperatorName: actor.Nickname, Title: "\u6e38\u620f\u8fd4\u5229", Money: strconv.FormatInt(money, 10), Remark: "\u6316\u5b9d\u8fd4" + percent + "%", IP: actor.IP}); err != nil {
			return out, err
		}
		out.Writes++
		stage = "rebate message"
		if err = b.Effects.SaveWaBaoMessage(ctx, NativeWaBaoMessage{SiteID: actor.SiteID, UserID: rank.UserID, Sender: "\u7cfb\u7edf\u6d88\u606f", Title: "\u6316\u5b9d\u7adf\u731c\u8fd4\u5229", Content: strings.ReplaceAll(strings.ReplaceAll(message, "[per]", percent), "[money]", strconv.FormatInt(money, 10))}); err != nil {
			return out, err
		}
		out.Writes++
	}
	// This attestation follows the completed store query, never the requested
	// Top value. Empty original rebates succeed without a monetary commit.
	out.Info = "OK"
	out.Committed = len(rows) > 0
	out.OriginalNoMutationSuccessConfirmed = len(rows) == 0
	return out, nil
}
