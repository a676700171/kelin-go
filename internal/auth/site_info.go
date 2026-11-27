package auth

import "time"

// SiteInfo is getSiteInfo's projection, not the administrative account mapper.
type SiteInfo struct {
	UserID             int64     `legacy:"userid"`
	SiteID             int64     `legacy:"siteid"`
	Username           string    `legacy:"username"`
	Nickname           string    `legacy:"nickname"`
	ManagerLevel       string    `legacy:"managerlvl"`
	Mobile             string    `legacy:"mobile"`
	Email              string    `legacy:"email"`
	MoneyRegular       string    `legacy:"moneyregular"`
	LockUser           int64     `legacy:"LockUser"`
	SiteName           string    `legacy:"sitename"`
	SiteImg            string    `legacy:"siteimg"`
	SiteUpTip          string    `legacy:"siteuptip"`
	SiteDownTip        string    `legacy:"sitedowntip"`
	SitePosition       string    `legacy:"siteposition"`
	SiteRowRemark      string    `legacy:"siterowremark"`
	SiteListFlag       int64     `legacy:"sitelistflag"`
	SiteList           int64     `legacy:"sitelist"`
	SiteType           int64     `legacy:"sitetype"`
	MaxPerPageDefault  int64     `legacy:"MaxPerPage_Default"`
	MaxPerPageContent  int64     `legacy:"MaxPerPage_Content"`
	MaxFileSize        int64     `legacy:"MaxFileSize"`
	UpFileType         string    `legacy:"UpFileType"`
	CharFilter         string    `legacy:"CharFilter"`
	UAFilter           string    `legacy:"UAFilter"`
	MailServer         string    `legacy:"MailServer"`
	MailServerPassWord string    `legacy:"MailServerPassWord"`
	SiteMoneyName      string    `legacy:"sitemoneyname"`
	SiteRight          int64     `legacy:"siteRight"`
	IsValid            int64     `legacy:"isValid"`
	EndTime            time.Time `legacy:"endTime"`
	LvlNumer           string    `legacy:"lvlNumer"`
	LvlTimeImg         string    `legacy:"lvlTimeImg"`
	LvlRegular         string    `legacy:"lvlRegular"`
	SaveUpFilesPath    string    `legacy:"SaveUpFilesPath"`
	SIDTimeOut         string    `legacy:"SidTimeOut"`
	Version            string    `legacy:"Version"`
	SiteSpace          int64     `legacy:"sitespace"`
	MySpace            int64     `legacy:"myspace"`
	SiteVIP            string    `legacy:"siteVIP"`
	IsCheck            int64     `legacy:"isCheck"`
	IsCheckSite        int64     `legacy:"isCheckSite"`
}
