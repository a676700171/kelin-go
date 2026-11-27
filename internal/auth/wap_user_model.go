package auth

import (
	"reflect"
	"time"

	"kelin-go/internal/legacy"
)

// Complete original user_Model, not getUserInfo/getSiteInfo/GetModel's DAL
// projection. Null strings and constructor-only properties remain distinct.
type WAPUserModel struct {
	ZoneCount          int64          `legacy:"zoneCount"`
	SiteVIP            legacy.Text    `legacy:"siteVIP"`
	RMB                legacy.Decimal `legacy:"RMB"`
	IsOnline           legacy.Text    `legacy:"isonline"`
	IDName             legacy.Text    `legacy:"idname"`
	Expr               int64          `legacy:"expr"`
	Days               int64          `legacy:"dtimes"`
	IsValid            int64          `legacy:"isValid"`
	UserID             int64          `legacy:"userid"`
	SiteID             int64          `legacy:"siteid"`
	Username           legacy.Text    `legacy:"username"`
	Nickname           legacy.Text    `legacy:"nickname"`
	Password           legacy.Text    `legacy:"password"`
	ManagerLevel       legacy.Text    `legacy:"managerlvl"`
	Sex                int64          `legacy:"sex"`
	Age                int64          `legacy:"age"`
	ShengGao           legacy.Text    `legacy:"shenggao"`
	TiZhong            legacy.Text    `legacy:"tizhong"`
	XingZuo            legacy.Text    `legacy:"xingzuo"`
	AiHao              legacy.Text    `legacy:"aihao"`
	FenFuo             legacy.Text    `legacy:"fenfuo"`
	ZhiYe              legacy.Text    `legacy:"zhiye"`
	City               legacy.Text    `legacy:"city"`
	Mobile             legacy.Text    `legacy:"mobile"`
	Email              legacy.Text    `legacy:"email"`
	Money              int64          `legacy:"money"`
	MoneyName          legacy.Text    `legacy:"moneyname"`
	MoneyRegular       legacy.Text    `legacy:"moneyregular"`
	RegTime            time.Time      `legacy:"RegTime"`
	LastLoginIP        legacy.Text    `legacy:"LastLoginIP"`
	LastLoginTime      time.Time      `legacy:"LastLoginTime"`
	LoginTimes         int64          `legacy:"LoginTimes"`
	LockUser           int64          `legacy:"LockUser"`
	HeadImg            legacy.Text    `legacy:"headimg"`
	Remark             legacy.Text    `legacy:"remark"`
	SiteName           legacy.Text    `legacy:"sitename"`
	SiteImg            legacy.Text    `legacy:"siteimg"`
	SiteUpTip          legacy.Text    `legacy:"siteuptip"`
	SiteDownTip        legacy.Text    `legacy:"sitedowntip"`
	SitePosition       legacy.Text    `legacy:"siteposition"`
	SiteRowRemark      legacy.Text    `legacy:"siterowremark"`
	SiteListFlag       int64          `legacy:"sitelistflag"`
	SiteList           int64          `legacy:"sitelist"`
	SiteType           int64          `legacy:"sitetype"`
	MaxPerPageDefault  int64          `legacy:"MaxPerPage_Default"`
	MaxPerPageContent  int64          `legacy:"MaxPerPage_Content"`
	MaxFileSize        int64          `legacy:"MaxFileSize"`
	SaveUpFilesPath    legacy.Text    `legacy:"SaveUpFilesPath"`
	UpFileType         legacy.Text    `legacy:"UpFileType"`
	CharFilter         legacy.Text    `legacy:"CharFilter"`
	UAFilter           legacy.Text    `legacy:"UAFilter"`
	SessionTimeout     int64          `legacy:"SessionTimeout"`
	MailServer         legacy.Text    `legacy:"MailServer"`
	MailServerUserName legacy.Text    `legacy:"MailServerUserName"`
	MailServerPassWord legacy.Text    `legacy:"MailServerPassWord"`
	SiteMoneyName      legacy.Text    `legacy:"sitemoneyname"`
	SiteSpace          int64          `legacy:"sitespace"`
	MySpace            int64          `legacy:"myspace"`
	SiteRight          int64          `legacy:"siteRight"`
	IsCheck            int64          `legacy:"isCheck"`
	IsCheckSite        int64          `legacy:"isCheckSite"`
	EndTime            time.Time      `legacy:"endTime"`
	SIDTimeOut         legacy.Text    `legacy:"SidTimeOut"`
	LvlNumer           legacy.Text    `legacy:"lvlNumer"`
	LvlTimeImg         legacy.Text    `legacy:"lvlTimeImg"`
	LvlRegular         legacy.Text    `legacy:"lvlRegular"`
	MyBankMoney        int64          `legacy:"myBankMoney"`
	MyBankTime         time.Time      `legacy:"myBankTime"`
	ChuiNiu            legacy.Text    `legacy:"chuiNiu"`
	HangBiaoShi        int64          `legacy:"HangBiaoShi"`
	Version            legacy.Text    `legacy:"Version"`
	Lang               legacy.Text    `legacy:"lang"`
	Width              legacy.Text    `legacy:"width"`
}

func NewWAPUserModel() *WAPUserModel {
	minimum := time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	return &WAPUserModel{RegTime: minimum, LastLoginTime: minimum, EndTime: minimum, MyBankTime: minimum}
}

var wapUserModelFields = func() map[string]int {
	t := reflect.TypeFor[WAPUserModel]()
	fields := make(map[string]int, t.NumField())
	for n := range t.NumField() {
		fields[t.Field(n).Tag.Get("legacy")] = n
	}
	return fields
}()

func (m *WAPUserModel) field(property string) (reflect.Value, error) {
	if m == nil {
		return reflect.Value{}, legacy.ErrCLRNullString
	}
	n, ok := wapUserModelFields[property]
	if !ok {
		return reflect.Value{}, wapLoadBodyPending("full user_Model property " + property)
	}
	return reflect.ValueOf(m).Elem().Field(n), nil
}

// Generic access retains the original property type and reference; unknown or
// mismatched adapter slots are pending, not a fabricated empty model value.
func (m *WAPUserModel) Get(property string) (any, error) {
	f, err := m.field(property)
	if err != nil {
		return nil, err
	}
	if property == "nickname" {
		return ReadWAPNickname(&m.Nickname)
	}
	return f.Interface(), nil
}

func (m *WAPUserModel) Set(property string, value any) error {
	f, err := m.field(property)
	if err != nil {
		return err
	}
	v := reflect.ValueOf(value)
	if !v.IsValid() || v.Type() != f.Type() {
		return wapLoadBodyPending("full user_Model setter type " + property)
	}
	f.Set(v)
	return nil
}

// These accessors work on the complete current object. Lookup/GetLang are not
// supplied here: real DAL/cache/language dependencies must still be bound.
func WAPUserModelAccessors() WAPBodyUserSteps {
	model := func(v any) (*WAPUserModel, error) {
		if wapNullModelReference(v) {
			return nil, legacy.ErrCLRNullString
		}
		m, ok := v.(*WAPUserModel)
		if !ok {
			return nil, wapLoadBodyPending("complete user_Model adapter")
		}
		return m, nil
	}
	return WAPBodyUserSteps{
		UserText: func(v any, property string) (legacy.Text, error) {
			m, err := model(v)
			if err != nil {
				return nil, err
			}
			value, err := m.Get(property)
			if err != nil {
				return nil, err
			}
			text, ok := value.(legacy.Text)
			if !ok {
				return nil, wapLoadBodyPending("user_Model string getter " + property)
			}
			return text, nil
		},
		UserNumber: func(v any, property string) (int64, error) {
			m, err := model(v)
			if err != nil {
				return 0, err
			}
			value, err := m.Get(property)
			if err != nil {
				return 0, err
			}
			number, ok := value.(int64)
			if !ok {
				return 0, wapLoadBodyPending("user_Model Int64 getter " + property)
			}
			return number, nil
		},
		SetText: func(v any, property string, value legacy.Text) error {
			m, err := model(v)
			if err != nil {
				return err
			}
			return m.Set(property, value)
		},
		SetNumber: func(v any, property string, value int64) error {
			m, err := model(v)
			if err != nil {
				return err
			}
			return m.Set(property, value)
		},
	}
}
