package repository

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapInfoUnbracket(value legacy.Text) legacy.Text {
	if slices.Contains(value, '[') {
		value = value.Replace("[", "")
	}
	if slices.Contains(value, ']') {
		value = value.Replace("]", "")
	}
	return value
}

// Keep legacy caller projections separate from the complete page model. Both
// entrypoints share the actual DAL hydration, not a second defaulting mapper.
func userInfoProjection(m *auth.WAPUserModel) *auth.UserInfo {
	return &auth.UserInfo{
		UserID: m.UserID, SiteID: m.SiteID, Username: m.Username.String(), Nickname: m.Nickname.String(),
		Password: m.Password.String(), ManagerLevel: m.ManagerLevel.String(), Sex: m.Sex, Age: m.Age,
		ShengGao: m.ShengGao.String(), TiZhong: m.TiZhong.String(), XingZuo: m.XingZuo.String(),
		AiHao: m.AiHao.String(), FenFuo: m.FenFuo.String(), ZhiYe: m.ZhiYe.String(), City: m.City.String(),
		Mobile: m.Mobile.String(), Email: m.Email.String(), Money: m.Money, MoneyName: m.MoneyName.String(),
		RegTime: m.RegTime, LastLoginIP: m.LastLoginIP.String(), LastLoginTime: m.LastLoginTime,
		LoginTimes: m.LoginTimes, LockUser: m.LockUser, HeadImg: m.HeadImg.String(), Remark: m.Remark.String(),
		EndTime: m.EndTime, SessionTimeout: m.SessionTimeout, SIDTimeOut: m.SIDTimeOut.String(),
		MyBankMoney: m.MyBankMoney, MyBankTime: m.MyBankTime, Days: m.Days, Expr: m.Expr,
		MaxPerPageContent: m.MaxPerPageContent, MailServerUserName: m.MailServerUserName.String(),
		IDName: m.IDName.String(), IsOnline: m.IsOnline.String(), RMB: m.RMB, ZoneCount: m.ZoneCount,
	}
}

func siteInfoProjection(m *auth.WAPUserModel) *auth.SiteInfo {
	return &auth.SiteInfo{
		UserID: m.UserID, SiteID: m.SiteID, Username: m.Username.String(), Nickname: m.Nickname.String(),
		ManagerLevel: m.ManagerLevel.String(), Mobile: m.Mobile.String(), Email: m.Email.String(),
		MoneyRegular: m.MoneyRegular.String(), LockUser: m.LockUser, SiteName: m.SiteName.String(),
		SiteImg: m.SiteImg.String(), SiteUpTip: m.SiteUpTip.String(), SiteDownTip: m.SiteDownTip.String(),
		SitePosition: m.SitePosition.String(), SiteRowRemark: m.SiteRowRemark.String(), SiteListFlag: m.SiteListFlag,
		SiteList: m.SiteList, SiteType: m.SiteType, MaxPerPageDefault: m.MaxPerPageDefault,
		MaxPerPageContent: m.MaxPerPageContent, MaxFileSize: m.MaxFileSize, UpFileType: m.UpFileType.String(),
		CharFilter: m.CharFilter.String(), UAFilter: m.UAFilter.String(), MailServer: m.MailServer.String(),
		MailServerPassWord: m.MailServerPassWord.String(), SiteMoneyName: m.SiteMoneyName.String(),
		SiteRight: m.SiteRight, IsValid: m.IsValid, EndTime: m.EndTime, LvlNumer: m.LvlNumer.String(),
		LvlTimeImg: m.LvlTimeImg.String(), LvlRegular: m.LvlRegular.String(), SaveUpFilesPath: m.SaveUpFilesPath.String(),
		SIDTimeOut: m.SIDTimeOut.String(), Version: m.Version.String(), SiteSpace: m.SiteSpace, MySpace: m.MySpace,
		SiteVIP: m.SiteVIP.String(), IsCheck: m.IsCheck, IsCheckSite: m.IsCheckSite,
	}
}
