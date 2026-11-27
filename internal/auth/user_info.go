package auth

import (
	"kelin-go/internal/legacy"
	"time"
)

// UserInfo contains fields assigned by getUserInfo, not GetModel/getSiteInfo.
type UserInfo struct {
	BBSCount    int64     `legacy:"bbsCount"`
	BBSReCount  int64     `legacy:"bbsReCount"`
	ActionTime  time.Time `legacy:"actionTime"`
	ActionState string    `legacy:"actionState"`
	TJCount     int64     `legacy:"TJCount"`
	// Set only by the latest native same-row scanner, never by date defaults.
	LatestProfileFieldsRead bool
	UserID                  int64          `legacy:"userid"`
	SiteID                  int64          `legacy:"siteid"`
	Username                string         `legacy:"username"`
	Nickname                string         `legacy:"nickname"`
	Password                string         `legacy:"password"`
	ManagerLevel            string         `legacy:"managerlvl"`
	Sex                     int64          `legacy:"sex"`
	Age                     int64          `legacy:"age"`
	ShengGao                string         `legacy:"shenggao"`
	TiZhong                 string         `legacy:"tizhong"`
	XingZuo                 string         `legacy:"xingzuo"`
	AiHao                   string         `legacy:"aihao"`
	FenFuo                  string         `legacy:"fenfuo"`
	ZhiYe                   string         `legacy:"zhiye"`
	City                    string         `legacy:"city"`
	Mobile                  string         `legacy:"mobile"`
	Email                   string         `legacy:"email"`
	Money                   int64          `legacy:"money"`
	MoneyName               string         `legacy:"moneyname"`
	RegTime                 time.Time      `legacy:"RegTime"`
	LastLoginIP             string         `legacy:"LastLoginIP"`
	LastLoginTime           time.Time      `legacy:"LastLoginTime"`
	LoginTimes              int64          `legacy:"LoginTimes"`
	LockUser                int64          `legacy:"LockUser"`
	HeadImg                 string         `legacy:"headimg"`
	Remark                  string         `legacy:"remark"`
	EndTime                 time.Time      `legacy:"endTime"`
	SessionTimeout          int64          `legacy:"SessionTimeout"`
	SIDTimeOut              string         `legacy:"SidTimeOut"`
	MyBankMoney             int64          `legacy:"myBankMoney"`
	MyBankTime              time.Time      `legacy:"myBankTime"`
	Days                    int64          `legacy:"dtimes"`
	Expr                    int64          `legacy:"expr"`
	MaxPerPageContent       int64          `legacy:"MaxPerPage_Content"`
	MailServerUserName      string         `legacy:"MailServerUserName"`
	IDName                  string         `legacy:"idname"`
	IsOnline                string         `legacy:"isonline"`
	RMB                     legacy.Decimal `legacy:"RMB"`
	ZoneCount               int64          `legacy:"zoneCount"`
}
