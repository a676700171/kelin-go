package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeSignin = errors.New("native signin source contract failed")

type NativeSigninRow struct {
	ID, UserID, SiteID, Total int64
	Content                   legacy.Text
	Date                      time.Time
}
type NativeSigninTotal struct {
	Total int64
	Last  time.Time
}
type NativeSigninReceipt struct {
	Operation                              string
	RecordID                               int64
	Attempted, Committed, ReadBackVerified bool
}
type NativeSigninStore interface {
	Config(context.Context, int64) (*WAPSigninConfigModel, error)
	CreateConfig(context.Context, WAPSigninConfigModel) (NativeSigninReceipt, error)
	Records(context.Context, int64, string, int64, int64) ([]NativeSigninRow, error)
	Count(context.Context, int64, bool) (int64, error)
	CountUser(context.Context, int64) (int64, error)
	Total(context.Context, int64) (*NativeSigninTotal, error)
	User(context.Context, int64) (*WAPSigninUserModel, error)
	Today(context.Context, int64, time.Time) (*NativeSigninRow, error)
	DayStar(context.Context, int64, time.Time) (*NativeSigninRow, error)
	ResetTotal(context.Context, int64, int64, time.Time) (NativeSigninReceipt, error)
	InsertSignin(context.Context, int64, int64, legacy.Text, time.Time) (NativeSigninReceipt, error)
	SaveMedal(context.Context, int64, legacy.Text) (NativeSigninReceipt, error)
	MedalMessage(context.Context, int64, int64) (NativeSigninReceipt, error)
	IncrementTotal(context.Context, int64, int64, bool, time.Time) (NativeSigninReceipt, error)
	Reward(context.Context, int64, int64, int64) (NativeSigninReceipt, error)
	BankLog(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (NativeSigninReceipt, error)
	Delete(context.Context, int64, int64) (NativeSigninReceipt, error)
	UpdateConfig(context.Context, int64, string, WAPSigninConfigModel) (NativeSigninReceipt, error)
}

type NativeSigninState struct {
	Config             WAPSigninConfigModel
	Latest, Today, Hot []NativeSigninRow
	DayStar            *NativeSigninRow
	CachedTotal        *NativeSigninTotal
	Total, Streak      int64
	CloseMessage       bool
	Messages           []string
	Receipts           []NativeSigninReceipt
	Outcome            string
	SignedID           int64
}
type NativeSigninFailure struct {
	Stage    string
	Receipts []NativeSigninReceipt
	Cause    error
}

func (e *NativeSigninFailure) Error() string {
	return "native signin failed at " + e.Stage + "; replay forbidden"
}
func (e *NativeSigninFailure) Unwrap() error { return e.Cause }

func NativeSigninDefaults(site int64) WAPSigninConfigModel {
	x := legacy.TextFromString
	return WAPSigninConfigModel{SiteID: site, Coin: 100, Experience: 100, SigninCap: 60, SigninFloor: 1,
		CoinIncrease: x("1.05"), ExperienceIncrease: x("1.05"), NewSigninTop: 10, StarSigninTop: 3,
		FirstSigninCoin: 2, FirstSigninExperience: 2, ALLFirstSigninCoin: 2, ALLFirstSigninExperience: 2, ALLCoinIncrease: 30,
		SiteName:  x("\u5feb\u4e50\u4e00\u5929"),
		Face:      x("\u65e9\u5b89|\u665a\u5b89|\u4eb2\u4eb2|\u51cf\u80a5|\u54e6\u8036|\u953b\u70bc|\u6cea\u5954|\u5c3c\u739b|\u751f\u75c5|\u53e3\u6c34|\u5f97\u745f|\u6263\u9f3b|\u597d\u8272|\u5496\u5561|\u5077\u7b11|\u9b3c\u554a|\u819c\u62dc|\u4f5c\u4e1a|\u4e0a\u5b66|\u4e0a\u73ed_1.gif|2.gif|3.gif|4.gif|5.gif|6.gif|7.gif|8.gif|9.gif|10.gif|11.gif|12.gif|13.gif|14.gif|15.gif|16.gif|17.gif|18.gif|19.gif|20.gif"),
		Greetings: x("\u5168\u56fd\u5927\u8303\u56f4\u964d\u6e29\u4e86\uff0c\u4f60\u90a3\u91cc\u4e0b\u96ea\u4e86\u5417\uff1f|\u8bf4\u8bf4\u4f60\u6536\u5230\u7684\u6700\u7ed9\u529b\u65b0\u5e74\u793c\u7269\u662f\u4ec0\u4e48\uff1f|\u8bf4\u8bf4\u54ea\u53e5\u4e0d\u7ecf\u610f\u7684\u8bdd\uff0c\u5f71\u54cd\u4e86\u4f60\u4e00\u5929\u7684\u5fc3\u60c5\uff01|\u6211\u60f3\u7ed92012\u4e00\u53e5\u8bdd...|\u8bf4\u8bf4\u4f60\u5bb6\u4e61\u6709\u4ec0\u4e48\u597d\u5403\u7684\u4e1c\u897f|\u4f60\u80fd\u80cc\u51fa\u4f60\u5bb6\u4eb2\u7231\u7684\u624b\u673a\u53f7\u7801\u5417\uff1f|\u8bf4\u8bf4\u4e0a\u5b66\u65f6\uff0c\u8ba9\u4f60\u6700\u5934\u75bc\u7684\u79d1\u76ee\u662f\u4ec0\u4e48\uff1f|\u60c5\u4eba\u8282\uff0c\u4f60\u51c6\u5907\u9001\u4ec0\u4e48\u793c\u7269\u7ed9\u4f60\u7684TA\uff1f")}
}

type NativeSigninController struct {
	Store NativeSigninStore
	Now   func() time.Time
}

func (c NativeSigninController) fail(s *NativeSigninState, stage string, err error) error {
	return &NativeSigninFailure{Stage: stage, Receipts: slices.Clone(s.Receipts), Cause: err}
}
func (c NativeSigninController) write(s *NativeSigninState, stage string, receipt NativeSigninReceipt, err error) error {
	s.Receipts = append(s.Receipts, receipt)
	if err != nil {
		return c.fail(s, stage, err)
	}
	if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
		return c.fail(s, stage, ErrNativeSignin)
	}
	return nil
}
func (c NativeSigninController) Refresh(ctx context.Context, site int64, s *NativeSigninState) (err error) {
	s.Latest, err = c.Store.Records(ctx, site, "latest", s.Config.NewSigninTop, 0)
	if err != nil {
		return c.fail(s, "latest", err)
	}
	s.Today, err = c.Store.Records(ctx, site, "today", s.Config.StarSigninTop, 0)
	if err != nil {
		return c.fail(s, "today", err)
	}
	s.Hot, err = c.Store.Records(ctx, site, "hot", s.Config.StarSigninTop, 0)
	if err != nil {
		return c.fail(s, "hot", err)
	}
	return nil
}
func (c NativeSigninController) Prefix(ctx context.Context, site, user int64, close bool) (s NativeSigninState, err error) {
	s.Outcome, s.CloseMessage = "READY", close
	if ctx == nil || site <= 0 || user < 0 || c.Store == nil || c.Now == nil {
		return s, ErrNativeSignin
	}
	config, err := c.Store.Config(ctx, site)
	if err != nil {
		return s, c.fail(&s, "config", err)
	}
	if config == nil {
		receipt, e := c.Store.CreateConfig(ctx, NativeSigninDefaults(site))
		if e = c.write(&s, "default-config", receipt, e); e != nil {
			return s, e
		}
		config, err = c.Store.Config(ctx, site)
		if err != nil || config == nil {
			return s, c.fail(&s, "default-config-read", errors.Join(err, ErrNativeSignin))
		}
	}
	s.Config = *config
	if err = c.Refresh(ctx, site, &s); err != nil {
		return s, err
	}
	s.Total, err = c.Store.CountUser(ctx, user)
	if err != nil {
		return s, c.fail(&s, "total-count", err)
	}
	s.CachedTotal, err = c.Store.Total(ctx, user)
	if err != nil {
		return s, c.fail(&s, "cached-streak", err)
	}
	if s.CachedTotal != nil {
		s.Streak = s.CachedTotal.Total
	}
	if user != 0 {
		// The second original TotalSignins read is independent of the cached
		// TotalSignins2 object used for later reward multiplication.
		total, e := c.Store.Total(ctx, user)
		if e != nil {
			return s, c.fail(&s, "streak-reset-read", e)
		}
		if total != nil {
			now := c.Now().In(legacy.Shanghai())
			midnight := func(t time.Time) time.Time {
				t = t.In(legacy.Shanghai())
				return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, legacy.Shanghai())
			}
			if midnight(now).Sub(midnight(total.Last)).Hours()/24 > 1 {
				receipt, e := c.Store.ResetTotal(ctx, site, user, now)
				if e = c.write(&s, "streak-reset", receipt, e); e != nil {
					return s, e
				}
				s.Streak = 0
			}
		}
	}
	s.DayStar, err = c.Store.DayStar(ctx, site, c.Now())
	if err != nil {
		return s, c.fail(&s, "day-star", err)
	}
	return s, nil
}

// The original uses wrapping Int64 multiplication for integer bonuses and
// rounds both double rewards only after the entire streak loop.
func NativeSigninRewards(config WAPSigninConfigModel, cached *NativeSigninTotal, dayFirst bool) (coin, exp int64, err error) {
	coin, exp = config.Coin, config.Experience
	if dayFirst {
		coin *= config.ALLFirstSigninCoin
		exp *= config.ALLFirstSigninExperience
	}
	if cached == nil {
		return coin * config.FirstSigninCoin, exp * config.FirstSigninExperience, nil
	}
	n := cached.Total
	if n > config.ALLCoinIncrease {
		n = config.ALLCoinIncrease
	}
	ratio, err := WAPSigninRatioDoubleCLR2ZhCN(config.CoinIncrease)
	if err != nil {
		return 0, 0, err
	}
	_, err = WAPSigninRatioDoubleCLR2ZhCN(config.ExperienceIncrease)
	if err != nil {
		return 0, 0, err
	}
	a, err := WAPSigninLongDoubleCLR2X64(coin)
	if err != nil {
		return 0, 0, err
	}
	b, err := WAPSigninLongDoubleCLR2X64(exp)
	if err != nil {
		return 0, 0, err
	}
	for i := int64(1); i < n; i++ {
		a, err = WAPSigninDoubleMultiplyCLR2X64(a, ratio)
		if err != nil {
			return 0, 0, err
		}
		b, err = WAPSigninDoubleMultiplyCLR2X64(b, ratio)
		if err != nil {
			return 0, 0, err
		}
	}
	coin, err = WAPSigninDoubleToLongCLR2X64(a)
	if err != nil {
		return 0, 0, err
	}
	exp, err = WAPSigninDoubleToLongCLR2X64(b)
	return
}

func (c NativeSigninController) Submit(ctx context.Context, site, user int64, s *NativeSigninState, content, rawFace, nickname, ip legacy.Text, toHtm func(legacy.Text) (legacy.Text, error), action13 func() (legacy.Text, error)) (err error) {
	if s == nil || user <= 0 || action13 == nil || toHtm == nil {
		return ErrNativeSignin
	}
	today, e := c.Store.Today(ctx, user, c.Now())
	if e != nil {
		return c.fail(s, "duplicate", e)
	}
	if today != nil {
		s.Outcome = "REPEATED"
		s.Messages = append(s.Messages, "\u4e00\u5929\u53ea\u80fd\u7b7e\u5230\u4e00\u6b21\u54e6\uff0c\u4eb2\uff01")
	} else {
		content, e = toHtm(content)
		if e != nil {
			return c.fail(s, "content-filter", e)
		}
		if !s.CloseMessage {
			switch {
			case len(content) == 0:
				s.Messages = append(s.Messages, "\u4eb2\uff0c\u60a8\u8fd8\u6ca1\u6709\u5206\u4eab\u5fc3\u60c5\u54e6")
			case int64(len(content)) > s.Config.SigninCap:
				s.Messages = append(s.Messages, "-_-||\u53d1\u4e2a\u5fc3\u60c5\u800c\u5df2\uff0c\u81f3\u4e8e\u8fd9\u4e48\u957f\u7bc7\u5927\u8bba\u4e48\u3002\u3002\u3002")
			case int64(len(content)) < s.Config.SigninFloor:
				s.Messages = append(s.Messages, "\u7cfb\u7edf\u8bf4\uff1a\u5b57\u6570\u592a\u5c11\uff0c\u4e0d\u7ed9\u53d1\u8868\uff01")
			}
		}
		if len(s.Messages) != 0 {
			s.Outcome = "REJECTED"
		} else {
			face, e := toHtm(rawFace)
			if e != nil {
				return c.fail(s, "face-filter", e)
			}
			if face != nil && len(face) != 0 && rawFace.String() != "\u8bf7\u9009\u62e9" {
				content = append(append(legacy.TextFromString("[img]/Signin/face/"), face...), append(legacy.TextFromString("[/img]"), content...)...)
			}
			receipt, e := c.Store.InsertSignin(ctx, site, user, content, c.Now())
			if e = c.write(s, "signin-insert", receipt, e); e != nil {
				return e
			}
			s.SignedID = receipt.RecordID
			if s.DayStar == nil {
				s.Messages = append(s.Messages, "\u54c7\u585e\uff01\u60a8\u662f\u4eca\u5929\u7b2c\u4e00\u4e2a\u7b7e\u5230\u7684\u54e6\uff0c\u5956\u52b1\u60a8\u53cc\u500d\u5e01\u548c\u7ecf\u9a8c\uff01")
				member, e := c.Store.User(ctx, user)
				if e != nil || member == nil {
					return c.fail(s, "medal-user", errors.Join(e, ErrNativeSignin))
				}
				if member.MoneyName == nil {
					return c.fail(s, "medal-null", legacy.ErrCLRNullString)
				}
				money := member.MoneyName.String()
				if money == "" {
					money = "43.gif"
				} else if !strings.Contains(money, "43.gif") {
					money += "|43.gif"
				} else {
					money = ""
				}
				if money != "" {
					receipt, e = c.Store.SaveMedal(ctx, user, legacy.TextFromString(money))
					if e = c.write(s, "medal", receipt, e); e != nil {
						return e
					}
					receipt, e = c.Store.MedalMessage(ctx, site, user)
					if e = c.write(s, "medal-message", receipt, e); e != nil {
						return e
					}
					s.Messages = append(s.Messages, "\u4eba\u54c1\u7206\u53d1\uff0c\u83b7\u5f97\u4e00\u679a\u591c\u732b\u52cb\u7ae0\uff01")
				}
			}
			receipt, e = c.Store.IncrementTotal(ctx, site, user, s.CachedTotal == nil, c.Now())
			if e = c.write(s, "streak", receipt, e); e != nil {
				return e
			}
			if s.CachedTotal == nil {
				s.Messages = append(s.Messages, "\u606d\u559c\uff0c\u60a8\u662f\u7b2c\u4e00\u6b21\u7b7e\u5230\u54e6\uff0c\u7ed9\u60a8\u4e00\u4e2a\u65b0\u4eba\u53cc\u500d\u7ea2\u5305\uff01")
			}
			coin, exp, e := NativeSigninRewards(s.Config, s.CachedTotal, s.DayStar == nil)
			if e != nil {
				return c.fail(s, "reward-math", e)
			}
			receipt, e = c.Store.Reward(ctx, user, coin, exp)
			if e = c.write(s, "reward", receipt, e); e != nil {
				return e
			}
			receipt, e = c.Store.BankLog(ctx, site, user, legacy.TextFromString("\u7b7e\u5230\u63d2\u4ef6"), legacy.TextFromString(strconv.FormatInt(coin, 10)), nickname, legacy.TextFromString("\u975e\u8bba\u575b\u7b7e\u5230"), ip)
			if e = c.write(s, "banklog", receipt, e); e != nil {
				return e
			}
			if e = c.Refresh(ctx, site, s); e != nil {
				return e
			}
			s.DayStar, e = c.Store.DayStar(ctx, site, c.Now())
			if e != nil {
				return c.fail(s, "signed-day-star", e)
			}
			s.Total++
			s.Streak++
			s.Outcome = "SIGNED"
			s.Messages = append(s.Messages, "\u7ecf\u8fc7\u8ba1\u7b97\uff0c\u60a8\u4eca\u5929\u83b7\u5f97"+strconv.FormatInt(coin, 10)+"\u4e2a\u5e01\u3001"+strconv.FormatInt(exp, 10)+"\u70b9\u7ecf\u9a8c\uff0c\u6bcf\u5929\u575a\u6301\u7b7e\u5230\u6709\u60ca\u559c\u54e6\uff01")
		}
	}
	// This is not a defer: a failed original statement exits before Action13.
	message, e := action13()
	if e != nil {
		return c.fail(s, "action13", e)
	}
	if len(message) != 0 {
		s.Messages = append(s.Messages, message.String())
	}
	return nil
}

func NativeSigninPassword(stored, input legacy.Text) (bool, error) {
	return NativeSigninPasswordRead(input, func() (legacy.Text, error) { return stored, nil })
}
func NativeSigninPasswordRead(input legacy.Text, read func() (legacy.Text, error)) (bool, error) {
	if read == nil {
		return false, ErrNativeSignin
	}
	first, err := read()
	if err != nil {
		return false, err
	}
	if first == nil {
		return false, legacy.ErrCLRNullString
	}
	if len(first) == 16 {
		input, err = legacy.MD5Text(input)
		if err != nil {
			return false, err
		}
	}
	input, err = legacy.CLRLowerZhCN(input)
	if err != nil {
		return false, err
	}
	second, err := read()
	if err != nil {
		return false, err
	}
	second, err = legacy.CLRLowerZhCN(second)
	if err != nil {
		return false, err
	}
	return slices.Equal(second, input), nil
}
