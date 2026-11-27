package auth

import (
	"context"
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninPrefixPending = errors.New("original signin prefix dependency is pending")

const wapSigninDefaultConfigSQL = "insert into [wap_qiandao_config](coin,experience,face,SigninCap,SigninFloor,CoinIncrease,ExperienceIncrease,NewSigninTop,StarSigninTop,FirstSigninCoin,FirstSigninExperience,ALLFirstSigninCoin,ALLFirstSigninExperience,ALLCoinIncrease,Greetings,Sitename,siteid)values(100,100,'\u65e9\u5b89|\u665a\u5b89|\u4eb2\u4eb2|\u51cf\u80a5|\u54e6\u8036|\u953b\u70bc|\u6cea\u5954|\u5c3c\u739b|\u751f\u75c5|\u53e3\u6c34|\u5f97\u745f|\u6263\u9f3b|\u597d\u8272|\u5496\u5561|\u5077\u7b11|\u9b3c\u554a|\u819c\u62dc|\u4f5c\u4e1a|\u4e0a\u5b66|\u4e0a\u73ed_1.gif|2.gif|3.gif|4.gif|5.gif|6.gif|7.gif|8.gif|9.gif|10.gif|11.gif|12.gif|13.gif|14.gif|15.gif|16.gif|17.gif|18.gif|19.gif|20.gif',60,1,'1.05','1.05',10,3,2,2,2,2,30,'\u5168\u56fd\u5927\u8303\u56f4\u964d\u6e29\u4e86\uff0c\u4f60\u90a3\u91cc\u4e0b\u96ea\u4e86\u5417\uff1f|\u8bf4\u8bf4\u4f60\u6536\u5230\u7684\u6700\u7ed9\u529b\u65b0\u5e74\u793c\u7269\u662f\u4ec0\u4e48\uff1f|\u8bf4\u8bf4\u54ea\u53e5\u4e0d\u7ecf\u610f\u7684\u8bdd\uff0c\u5f71\u54cd\u4e86\u4f60\u4e00\u5929\u7684\u5fc3\u60c5\uff01|\u6211\u60f3\u7ed92012\u4e00\u53e5\u8bdd...|\u8bf4\u8bf4\u4f60\u5bb6\u4e61\u6709\u4ec0\u4e48\u597d\u5403\u7684\u4e1c\u897f|\u4f60\u80fd\u80cc\u51fa\u4f60\u5bb6\u4eb2\u7231\u7684\u624b\u673a\u53f7\u7801\u5417\uff1f|\u8bf4\u8bf4\u4e0a\u5b66\u65f6\uff0c\u8ba9\u4f60\u6700\u5934\u75bc\u7684\u79d1\u76ee\u662f\u4ec0\u4e48\uff1f|\u60c5\u4eba\u8282\uff0c\u4f60\u51c6\u5907\u9001\u4ec0\u4e48\u793c\u7269\u7ed9\u4f60\u7684TA\uff1f','\u5feb\u4e50\u4e00\u5929',"

type WAPSigninPrefixBLL struct {
	Config        func(context.Context, int64) (*WAPSigninConfigModel, error)
	GetList       func(context.Context, int64, legacy.Text, legacy.Text) ([]*WAPSigninModel, error)
	GetListHot    func(context.Context, int64, legacy.Text, legacy.Text) ([]*WAPSigninModel, error)
	TotalSignin   func(context.Context, int64) (*WAPSigninModel, error)
	TotalSignins2 func(context.Context, int64) (*WAPSigninTotalModel, error)
	TotalSignins  func(context.Context, int64) (*WAPSigninTotalModel, error)
	DayStar       func(context.Context, int64) (*WAPSigninModel, error)
}

type WAPSigninPrefixRandom interface {
	Next(int32, int32) (int32, error)
}

type WAPSigninPrefixSteps struct {
	// These are Page fields, not new request lookups or a connection resolver.
	SiteID, SID, UserID, Instance func() legacy.Text
	GetRequestValue               func(string) (legacy.Text, error)
	NewBLL                        func(legacy.Text) (*WAPSigninPrefixBLL, error)
	ParseInt64                    func(legacy.Text) (int64, error)
	UpdateSQL                     func(context.Context, legacy.Text) (int64, error)
	ServerVariable                func(string) (legacy.Text, error)
	Now                           func() (legacy.CLRDateTimeValue, error)
	DatePart                      func(legacy.CLRDateTimeValue, string) (int32, error)
	ObjectConcat                  func([]any) (legacy.Text, error)
	DateText                      func(legacy.CLRDateTimeValue) (legacy.Text, error)
	NewRandom                     func() (WAPSigninPrefixRandom, error)
}

type WAPSigninPrefixState struct {
	SiteID, SID, Action, Mod legacy.Text
	Version, Build, Key      legacy.Text
	Config                   *WAPSigninConfigModel
	Settings                 WAPSigninConfigModel
	BLL                      *WAPSigninPrefixBLL
	Host, UpdateInfo, DLLKEY legacy.Text
	Now                      legacy.CLRDateTimeValue
	AllNew, NewDay, AllHot   []*WAPSigninModel
	SigninTotal              *WAPSigninModel
	SigninTotals             *WAPSigninTotalModel
	Total, Streak            int64
	LastSignin               *WAPSigninTotalModel
	Greetings                []legacy.Text
	Random                   WAPSigninPrefixRandom
	GreetingIndex            int32
	FaceSelect               legacy.Text
	TheDayStar               *WAPSigninModel
}

type signinPrefixFailure struct{ err error }

func signinPrefixValue[T any](value T, err error) T {
	if err != nil {
		panic(signinPrefixFailure{err})
	}
	return value
}

func signinPrefixRequire(ok bool) {
	if !ok {
		panic(signinPrefixFailure{ErrWAPSigninPrefixPending})
	}
}

func signinPrefixNonNull(ok bool) {
	if !ok {
		panic(signinPrefixFailure{legacy.ErrCLRNullString})
	}
}

func signinPrefixConcat(parts ...legacy.Text) legacy.Text {
	result := legacy.Text{}
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

// LoadWAPSigninPrefix follows F's first entry through the DayStar field store
// (IL0000..0E9A). It must run before Action dispatch, even for list pages.
// It is not a standalone HTTP lifecycle or a replacement for later actions.
func LoadWAPSigninPrefix(ctx context.Context, p WAPSigninPrefixSteps) (s *WAPSigninPrefixState, err error) {
	s = &WAPSigninPrefixState{}
	defer func() {
		if failure := recover(); failure != nil {
			if stopped, ok := failure.(signinPrefixFailure); ok {
				err = stopped.err
			} else {
				panic(failure)
			}
		}
	}()
	s.Version = legacy.TextFromString("2.0.0")
	s.Build = legacy.TextFromString("192.0.2.9.20120527")
	s.Key = legacy.TextFromString("6EAA277CD5869C9EFF35788B3A3F7078B825159B")
	signinPrefixRequire(p.SiteID != nil)
	s.SiteID = p.SiteID()
	signinPrefixRequire(p.SID != nil)
	s.SID = p.SID()
	signinPrefixRequire(p.GetRequestValue != nil)
	s.Action = signinPrefixValue(p.GetRequestValue("Action"))
	s.Mod = signinPrefixValue(p.GetRequestValue("Mod"))
	s.Settings.Face = legacy.Text{}
	s.Settings.CoinIncrease = legacy.Text{}
	s.Settings.ExperienceIncrease = legacy.Text{}
	s.Settings.SiteName = legacy.Text{}
	s.Settings.Greetings = legacy.Text{}
	s.Settings.DLLKEY = legacy.Text{}
	signinPrefixRequire(p.Instance != nil)
	instance := p.Instance()
	signinPrefixRequire(p.NewBLL != nil)
	s.BLL = signinPrefixValue(p.NewBLL(instance))
	parse := func(text legacy.Text) int64 {
		signinPrefixRequire(p.ParseInt64 != nil)
		return signinPrefixValue(p.ParseInt64(text))
	}
	config := func() *WAPSigninConfigModel {
		id := parse(s.SiteID)
		signinPrefixNonNull(s.BLL != nil)
		signinPrefixRequire(s.BLL.Config != nil)
		return signinPrefixValue(s.BLL.Config(ctx, id))
	}
	s.Config = config()
	if s.Config == nil {
		command := signinPrefixConcat(legacy.TextFromString(wapSigninDefaultConfigSQL), s.SiteID, legacy.TextFromString(")"))
		signinPrefixRequire(p.UpdateSQL != nil)
		signinPrefixValue(p.UpdateSQL(ctx, command))
		s.Config = config()
	}
	signinPrefixNonNull(s.Config != nil)
	s.Settings.Coin = s.Config.Coin
	s.Settings.Experience = s.Config.Experience
	s.Settings.Face = s.Config.Face
	s.Settings.SigninCap = s.Config.SigninCap
	s.Settings.SigninFloor = s.Config.SigninFloor
	s.Settings.CoinIncrease = s.Config.CoinIncrease
	s.Settings.ExperienceIncrease = s.Config.ExperienceIncrease
	s.Settings.NewSigninTop = s.Config.NewSigninTop
	s.Settings.StarSigninTop = s.Config.StarSigninTop
	s.Settings.FirstSigninCoin = s.Config.FirstSigninCoin
	s.Settings.FirstSigninExperience = s.Config.FirstSigninExperience
	s.Settings.ALLFirstSigninCoin = s.Config.ALLFirstSigninCoin
	s.Settings.ALLFirstSigninExperience = s.Config.ALLFirstSigninExperience
	s.Settings.ALLCoinIncrease = s.Config.ALLCoinIncrease
	s.Settings.SiteName = s.Config.SiteName
	s.Settings.Greetings = s.Config.Greetings
	s.Settings.DLLKEY = s.Config.DLLKEY
	s.UpdateInfo = legacy.TextFromString("\u65e0\u9700\u66f4\u65b0")
	signinPrefixRequire(p.ServerVariable != nil)
	s.Host = signinPrefixValue(p.ServerVariable("HTTP_HOST"))
	s.DLLKEY = s.Settings.DLLKEY
	now := func() legacy.CLRDateTimeValue {
		signinPrefixRequire(p.Now != nil)
		return signinPrefixValue(p.Now())
	}
	s.Now = now()
	where := signinPrefixConcat(legacy.TextFromString("siteid="), s.SiteID)
	signinPrefixRequire(s.BLL.GetList != nil)
	s.AllNew = signinPrefixValue(s.BLL.GetList(ctx, s.Settings.NewSigninTop, where, legacy.TextFromString("id desc")))
	part := func(name string) int32 {
		signinPrefixRequire(p.DatePart != nil)
		return signinPrefixValue(p.DatePart(s.Now, name))
	}
	dayParts := []any{legacy.TextFromString("siteid="), s.SiteID, legacy.TextFromString(" and year(date)= "), part("Year"),
		legacy.TextFromString("  and month(date)= "), part("Month"), legacy.TextFromString(" and day(date)= "), part("Day")}
	signinPrefixRequire(p.ObjectConcat != nil)
	dayWhere := signinPrefixValue(p.ObjectConcat(dayParts))
	s.NewDay = signinPrefixValue(s.BLL.GetList(ctx, s.Settings.StarSigninTop, dayWhere, legacy.TextFromString("id asc")))
	signinPrefixRequire(s.BLL.GetListHot != nil)
	s.AllHot = signinPrefixValue(s.BLL.GetListHot(ctx, s.Settings.StarSigninTop,
		signinPrefixConcat(legacy.TextFromString("siteid="), s.SiteID), legacy.TextFromString("Total desc")))
	user := func() legacy.Text {
		signinPrefixRequire(p.UserID != nil)
		return p.UserID()
	}
	id := parse(user())
	signinPrefixRequire(s.BLL.TotalSignin != nil)
	s.SigninTotal = signinPrefixValue(s.BLL.TotalSignin(ctx, id))
	id = parse(user())
	signinPrefixRequire(s.BLL.TotalSignins2 != nil)
	s.SigninTotals = signinPrefixValue(s.BLL.TotalSignins2(ctx, id))
	if s.SigninTotal != nil {
		s.Total = s.SigninTotal.IDNum
	}
	if s.SigninTotals != nil {
		s.Streak = s.SigninTotals.IDNum
	}
	// These fresh reads occur only after both unconditional total queries.
	if user() != nil && !signinPrefixEqual(user(), "0") && !signinPrefixEqual(user(), "") {
		s.LastSignin = &WAPSigninTotalModel{}
		id = parse(user())
		signinPrefixRequire(s.BLL.TotalSignins != nil)
		s.LastSignin = signinPrefixValue(s.BLL.TotalSignins(ctx, id))
		if s.LastSignin != nil && signinPrefixValue(legacy.WAPDateDiff(now(), s.LastSignin.LastSigninTime, legacy.TextFromString("DD"))) > 1 {
			date := now()
			signinPrefixRequire(p.DateText != nil)
			dateText := signinPrefixValue(p.DateText(date))
			command := signinPrefixConcat(legacy.TextFromString("update [wap_qiandao_total] set Total=0 ,LastSigninTime='"),
				dateText, legacy.TextFromString("' where siteid="), p.SiteID(), legacy.TextFromString(" and userid="), user())
			signinPrefixRequire(p.UpdateSQL != nil)
			signinPrefixValue(p.UpdateSQL(ctx, command))
			// The old model fields remain unchanged; only local8 is reset.
			s.Streak = 0
		}
	}
	signinPrefixNonNull(s.Settings.Greetings != nil)
	start := 0
	for i, ch := range s.Settings.Greetings {
		if ch == '|' {
			s.Greetings = append(s.Greetings, append(legacy.Text{}, s.Settings.Greetings[start:i]...))
			start = i + 1
		}
	}
	s.Greetings = append(s.Greetings, append(legacy.Text{}, s.Settings.Greetings[start:]...))
	signinPrefixRequire(p.NewRandom != nil)
	s.Random = signinPrefixValue(p.NewRandom())
	signinPrefixNonNull(!wapNullModelReference(s.Random))
	s.GreetingIndex = signinPrefixValue(s.Random.Next(0, int32(len(s.Greetings))))
	s.FaceSelect = legacy.TextFromString("<select name=\"FaceSelect\"><option value=\"\">\u8bf7\u9009\u62e9</option>")
	if signinPrefixEqual(s.Action, "") {
		s.Action = legacy.TextFromString("index")
	}
	id = parse(s.SiteID)
	signinPrefixRequire(s.BLL.DayStar != nil)
	s.TheDayStar = signinPrefixValue(s.BLL.DayStar(ctx, id))
	return s, nil
}

func signinPrefixEqual(value legacy.Text, literal string) bool {
	return value != nil && signinRenderEqual(value, literal)
}
