package auth

import (
	"kelin-go/internal/legacy"
	"time"
)

// UserModel is the original 65-column DAL projection, not a database schema.
// Original tags support evidence comparisons; no ORM or migration uses them.
type UserModel struct {
	UserID             int64          `legacy:"userid"`
	SiteID             int64          `legacy:"siteid"`
	Username           string         `legacy:"username"`
	Nickname           string         `legacy:"nickname"`
	Password           string         `legacy:"password"`
	ManagerLevel       string         `legacy:"managerlvl"`
	Sex                int64          `legacy:"sex"`
	Age                int64          `legacy:"age"`
	ShengGao           string         `legacy:"shenggao"`
	TiZhong            string         `legacy:"tizhong"`
	XingZuo            string         `legacy:"xingzuo"`
	AiHao              string         `legacy:"aihao"`
	FenFuo             string         `legacy:"fenfuo"`
	ZhiYe              string         `legacy:"zhiye"`
	City               string         `legacy:"city"`
	Mobile             string         `legacy:"mobile"`
	Email              string         `legacy:"email"`
	Money              int64          `legacy:"money"`
	MoneyName          string         `legacy:"moneyname"`
	MoneyRegular       string         `legacy:"moneyregular"`
	RegTime            time.Time      `legacy:"RegTime"`
	LastLoginIP        string         `legacy:"LastLoginIP"`
	LastLoginTime      time.Time      `legacy:"LastLoginTime"`
	LoginTimes         int64          `legacy:"LoginTimes"`
	LockUser           int64          `legacy:"LockUser"`
	HeadImg            string         `legacy:"headimg"`
	Remark             string         `legacy:"remark"`
	SiteName           string         `legacy:"sitename"`
	SiteImg            string         `legacy:"siteimg"`
	SiteUpTip          string         `legacy:"siteuptip"`
	SiteDownTip        string         `legacy:"sitedowntip"`
	SitePosition       string         `legacy:"siteposition"`
	SiteRowRemark      string         `legacy:"siterowremark"`
	SiteListFlag       int64          `legacy:"sitelistflag"`
	SiteList           int64          `legacy:"sitelist"`
	SiteType           int64          `legacy:"sitetype"`
	MaxPerPageDefault  int64          `legacy:"MaxPerPage_Default"`
	MaxPerPageContent  int64          `legacy:"MaxPerPage_Content"`
	MaxFileSize        int64          `legacy:"MaxFileSize"`
	SaveUpFilesPath    string         `legacy:"SaveUpFilesPath"`
	UpFileType         string         `legacy:"UpFileType"`
	CharFilter         string         `legacy:"CharFilter"`
	UAFilter           string         `legacy:"UAFilter"`
	SessionTimeout     int64          `legacy:"SessionTimeout"`
	MailServer         string         `legacy:"MailServer"`
	MailServerUserName string         `legacy:"MailServerUserName"`
	MailServerPassWord string         `legacy:"MailServerPassWord"`
	SiteMoneyName      string         `legacy:"sitemoneyname"`
	SiteSpace          int64          `legacy:"sitespace"`
	MySpace            int64          `legacy:"myspace"`
	SiteRight          int64          `legacy:"siteRight"`
	IsCheck            int64          `legacy:"isCheck"`
	EndTime            time.Time      `legacy:"endTime"`
	SIDTimeOut         string         `legacy:"SidTimeOut"`
	LvlNumer           string         `legacy:"lvlNumer"`
	LvlTimeImg         string         `legacy:"lvlTimeImg"`
	LvlRegular         string         `legacy:"lvlRegular"`
	MyBankMoney        int64          `legacy:"myBankMoney"`
	MyBankTime         time.Time      `legacy:"myBankTime"`
	ChuiNiu            string         `legacy:"chuiNiu"`
	HangBiaoShi        int64          `legacy:"HangBiaoShi"`
	Version            string         `legacy:"Version"`
	RMB                legacy.Decimal `legacy:"RMB"`
	Expr               int64          `legacy:"expr"`
	SiteVIP            string         `legacy:"siteVIP"`
	IsCheckSite        int64          `legacy:"isCheckSite"`
}
