package auth

import (
	"context"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPSigninSubmitState struct {
	Content, ErrorText legacy.Text
	ToDaySign          *WAPSigninModel
	Coin, Experience   int64
	Submitted          bool
	Continued          bool
}

type WAPSigninSubmitSteps struct {
	UserID, ClassID func() legacy.Text
	MainOwner       func() any
	Response        func() (*WAPPageResponse, error)
	FormGet         func(string) (legacy.Text, error)
	ToHtm           func(legacy.Text) (legacy.Text, error)
	ParseInt64      func(legacy.Text) (int64, error)
	Now             func() (legacy.CLRDateTimeValue, error)
	DateText        func(legacy.CLRDateTimeValue) (legacy.Text, error)
	DatePart        func(legacy.CLRDateTimeValue, string) (int32, error)
	StringConcat    func([]legacy.Text) (legacy.Text, error)
	ObjectConcat    func([]any) (legacy.Text, error)
	DoTodaySign     func(context.Context, int64) (*WAPSigninModel, error)
	Duser           func(context.Context, int64) (*WAPSigninUserModel, error)
	UpdateSQL       func(context.Context, any, legacy.Text) (int64, error)
	ToDoubleText    func(legacy.Text) (float64, error)
	ToDoubleInt64   func(int64) (float64, error)
	DoubleMultiply  func(float64, float64) (float64, error)
	DoubleToInt64   func(float64) (int64, error)
}

// F0F16..19A1. Each reached write commits independently; neither failures nor
// duplicate/rejected submissions introduce S's Action13/banklog or retries.
func LoadWAPSigninSubmit(ctx context.Context, prefix *WAPSigninPrefixState, p WAPSigninSubmitSteps) (s *WAPSigninSubmitState, err error) {
	s = &WAPSigninSubmitState{ErrorText: legacy.Text{}, Continued: true}
	defer func() {
		if failure := recover(); failure != nil {
			if stopped, ok := failure.(signinPrefixFailure); ok {
				err = stopped.err
			} else {
				panic(failure)
			}
		}
	}()
	signinPrefixNonNull(prefix != nil)
	x := legacy.TextFromString
	equal := func(text legacy.Text, value string) bool { return text != nil && slices.Equal(text, x(value)) }
	if !equal(prefix.Action, "index") || !equal(prefix.Mod, "Signin") {
		return s, nil
	}
	signinPrefixRequire(p.UserID != nil)
	guest := p.UserID() == nil
	if !guest {
		guest = equal(p.UserID(), "0")
	}
	if !guest {
		guest = equal(p.UserID(), "")
	}
	strings := func(parts ...legacy.Text) legacy.Text {
		signinPrefixRequire(p.StringConcat != nil)
		return signinPrefixValue(p.StringConcat(parts))
	}
	objects := func(parts ...any) legacy.Text {
		signinPrefixRequire(p.ObjectConcat != nil)
		return signinPrefixValue(p.ObjectConcat(parts))
	}
	if guest {
		s.Continued = false
		signinPrefixRequire(p.Response != nil && p.ClassID != nil)
		response := signinPrefixValue(p.Response())
		target := strings(x("/WapLogin.aspx?siteid="), prefix.SiteID, x("&classid="), p.ClassID(), x("&sid="), prefix.SID)
		signinPrefixNonNull(response != nil)
		signinPrefixRequire(response.Redirect != nil)
		signinPrefixValue(struct{}{}, response.Redirect(target))
		response = signinPrefixValue(p.Response())
		signinPrefixNonNull(response != nil)
		signinPrefixRequire(response.End != nil)
		signinPrefixValue(struct{}{}, response.End())
		return s, nil
	}
	parseUser := func() int64 {
		signinPrefixRequire(p.ParseInt64 != nil)
		return signinPrefixValue(p.ParseInt64(p.UserID()))
	}
	signinPrefixRequire(p.DoTodaySign != nil)
	s.ToDaySign = signinPrefixValue(p.DoTodaySign(ctx, parseUser()))
	if s.ToDaySign != nil {
		s.ErrorText = x("\u4e00\u5929\u53ea\u80fd\u7b7e\u5230\u4e00\u6b21\u54e6\uff0c\u4eb2\uff01")
		return s, nil
	}
	form := func(name string) legacy.Text {
		signinPrefixRequire(p.FormGet != nil)
		return signinPrefixValue(p.FormGet(name))
	}
	htm := func(text legacy.Text) legacy.Text {
		signinPrefixRequire(p.ToHtm != nil)
		return signinPrefixValue(p.ToHtm(text))
	}
	s.Content = htm(form("content"))
	if equal(s.Content, "") {
		s.ErrorText = x("\u4eb2\uff0c\u60a8\u8fd8\u6ca1\u6709\u5206\u4eab\u5fc3\u60c5\u54e6")
		return s, nil
	}
	signinPrefixNonNull(s.Content != nil)
	if int64(len(s.Content)) > prefix.Settings.SigninCap {
		s.ErrorText = x("-_-||\u53d1\u4e2a\u5fc3\u60c5\u800c\u5df2\uff0c\u81f3\u4e8e\u8fd9\u4e48\u957f\u7bc7\u5927\u8bba\u4e48\u3002\u3002\u3002")
		return s, nil
	}
	if int64(len(s.Content)) < prefix.Settings.SigninFloor {
		s.ErrorText = x("\u7cfb\u7edf\u8bf4\uff1a\u5b57\u6570\u592a\u5c11\uff0c\u4e0d\u7ed9\u53d1\u8868\uff01")
		return s, nil
	}
	if !equal(htm(form("FaceSelect")), "") && !equal(form("FaceSelect"), "\u8bf7\u9009\u62e9") && htm(form("FaceSelect")) != nil {
		s.Content = strings(x("[img]/Signin/face/"), htm(form("FaceSelect")), x("[/img]"), s.Content)
	}
	date := func() legacy.Text {
		signinPrefixRequire(p.Now != nil && p.DateText != nil)
		return signinPrefixValue(p.DateText(signinPrefixValue(p.Now())))
	}
	write := func(build func() legacy.Text) {
		signinPrefixRequire(p.MainOwner != nil)
		owner := p.MainOwner()
		source := build()
		signinPrefixRequire(p.UpdateSQL != nil)
		signinPrefixValue(p.UpdateSQL(ctx, owner, source))
	}
	s.Coin, s.Experience = prefix.Settings.Coin, prefix.Settings.Experience
	firstDay := prefix.TheDayStar == nil
	if firstDay {
		s.ErrorText = strings(s.ErrorText, x("\u54c7\u585e\uff01\u60a8\u662f\u4eca\u5929\u7b2c\u4e00\u4e2a\u7b7e\u5230\u7684\u54e6\uff0c\u5956\u52b1\u60a8\u53cc\u500d\u5e01\u548c\u7ecf\u9a8c\uff01<br />"))
	}
	write(func() legacy.Text {
		return strings(x("insert into [wap_qiandao](userid,content,date,siteid) values ("), p.UserID(), x(",'"), s.Content, x("','"), date(), x("',"), prefix.SiteID, x(")"))
	})
	if firstDay {
		signinPrefixRequire(p.Duser != nil)
		user := signinPrefixValue(p.Duser(ctx, parseUser()))
		signinPrefixNonNull(user != nil && user.MoneyName != nil)
		medal := user.MoneyName
		added := false
		if equal(medal, "") {
			write(func() legacy.Text {
				return strings(x("update [user] set moneyname='43.gif'  where userid="), p.UserID())
			})
			added = true
		} else if !signinSubmitContains(medal, x("43.gif")) {
			medal = strings(medal, x("|43.gif"))
			write(func() legacy.Text {
				return strings(x("update [user] set moneyname='"), medal, x("'  where userid="), p.UserID())
			})
			added = true
		}
		if added {
			write(func() legacy.Text {
				return strings(x("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), prefix.SiteID, x(","), prefix.SiteID,
					x(",'\u7cfb\u7edf\u6d88\u606f','\u4eca\u5929\u7b7e\u5230\u60a8\u4eba\u54c1\u7206\u53d1\u5566\uff01','\u606d\u559c\uff01\u60a8\u662f\u4eca\u5929\u7b2c\u4e00\u4e2a\u7b7e\u5230\u7684\uff0c\u8d60\u9001\u60a8\u4e00\u679a\u591c\u732b\u52cb\u7ae0\uff01',"), p.UserID(), x(",0)"))
			})
			s.ErrorText = strings(s.ErrorText, x("\u4eba\u54c1\u7206\u53d1\uff0c\u83b7\u5f97\u4e00\u679a\u591c\u732b\u52cb\u7ae0\uff01<br />"))
		}
		s.Coin *= prefix.Settings.ALLFirstSigninCoin
		s.Experience *= prefix.Settings.ALLFirstSigninExperience
	}
	if prefix.SigninTotals == nil {
		write(func() legacy.Text {
			return strings(x("insert into [wap_qiandao_total](userid,Total,LastSigninTime,siteid) values ("), p.UserID(), x(",1,'"), date(), x("',"), prefix.SiteID, x(")"))
		})
		s.ErrorText = strings(s.ErrorText, x("\u606d\u559c\uff0c\u60a8\u662f\u7b2c\u4e00\u6b21\u7b7e\u5230\u54e6\uff0c\u7ed9\u60a8\u4e00\u4e2a\u65b0\u4eba\u53cc\u500d\u7ea2\u5305\uff01<br />"))
		s.Coin *= prefix.Settings.FirstSigninCoin
		s.Experience *= prefix.Settings.FirstSigninExperience
	} else {
		write(func() legacy.Text {
			return strings(x("update [wap_qiandao_total] set Total=Total+1 ,LastSigninTime='"), date(), x("' where userid="), p.UserID())
		})
		if prefix.SigninTotals.IDNum > prefix.Settings.ALLCoinIncrease {
			prefix.SigninTotals.IDNum = prefix.Settings.ALLCoinIncrease
		}
		signinPrefixRequire(p.ToDoubleText != nil)
		ratio := signinPrefixValue(p.ToDoubleText(prefix.Settings.CoinIncrease))
		signinPrefixValue(p.ToDoubleText(prefix.Settings.ExperienceIncrease))
		signinPrefixRequire(p.ToDoubleInt64 != nil)
		coin := signinPrefixValue(p.ToDoubleInt64(s.Coin))
		experience := signinPrefixValue(p.ToDoubleInt64(s.Experience))
		for i := int32(1); int64(i) < prefix.SigninTotals.IDNum; i++ {
			signinPrefixRequire(p.DoubleMultiply != nil)
			coin = signinPrefixValue(p.DoubleMultiply(coin, ratio))
			experience = signinPrefixValue(p.DoubleMultiply(experience, ratio))
		}
		signinPrefixRequire(p.DoubleToInt64 != nil)
		s.Coin = signinPrefixValue(p.DoubleToInt64(coin))
		s.Experience = signinPrefixValue(p.DoubleToInt64(experience))
	}
	s.ErrorText = objects(s.ErrorText, x("\u7ecf\u8fc7\u8ba1\u7b97\uff0c\u60a8\u4eca\u5929\u83b7\u5f97"), s.Coin, x("\u4e2a\u5e01\u3001"), s.Experience, x("\u70b9\u7ecf\u9a8c\uff0c\u6bcf\u5929\u575a\u6301\u7b7e\u5230\u6709\u60ca\u559c\u54e6\uff01"))
	write(func() legacy.Text {
		return objects(x("update [user] set money=money+"), s.Coin, x(" ,expR=expR+"), s.Experience, x("  where userid="), p.UserID())
	})
	where := strings(x("siteid="), prefix.SiteID)
	signinPrefixNonNull(prefix.BLL != nil)
	signinPrefixRequire(prefix.BLL.GetList != nil)
	prefix.AllNew = signinPrefixValue(prefix.BLL.GetList(ctx, prefix.Settings.NewSigninTop, where, x("id desc")))
	parts := []any{x("siteid="), prefix.SiteID, x(" and year(date)= "), nil, x("  and month(date)= "), nil, x(" and day(date)= "), nil}
	signinPrefixRequire(p.DatePart != nil)
	for i, name := range []string{"Year", "Month", "Day"} {
		parts[3+2*i] = signinPrefixValue(p.DatePart(prefix.Now, name))
	}
	where = objects(parts...)
	prefix.NewDay = signinPrefixValue(prefix.BLL.GetList(ctx, prefix.Settings.StarSigninTop, where, x("id asc")))
	signinPrefixRequire(prefix.BLL.GetListHot != nil)
	where = strings(x("siteid="), prefix.SiteID)
	prefix.AllHot = signinPrefixValue(prefix.BLL.GetListHot(ctx, prefix.Settings.StarSigninTop, where, x("Total desc")))
	signinPrefixRequire(p.ParseInt64 != nil)
	site := signinPrefixValue(p.ParseInt64(prefix.SiteID))
	signinPrefixRequire(prefix.BLL.DayStar != nil)
	prefix.TheDayStar = signinPrefixValue(prefix.BLL.DayStar(ctx, site))
	prefix.Total++
	prefix.Streak++
	s.Submitted = true
	return s, nil
}

func signinSubmitContains(text, value legacy.Text) bool {
	for i := 0; i+len(value) <= len(text); i++ {
		if slices.Equal(text[i:i+len(value)], value) {
			return true
		}
	}
	return false
}
