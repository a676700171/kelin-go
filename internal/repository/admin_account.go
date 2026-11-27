package repository

import (
	"context"
	"database/sql"
	"errors"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"strings"
	"time"
)

const adminColumns = "userid,siteid,username,nickname,password,managerlvl,sex,age,shenggao,tizhong,xingzuo,aihao,fenfuo,zhiye,city,mobile,email,money,moneyname,moneyregular,RegTime,LastLoginIP,LastLoginTime,LoginTimes,LockUser,headimg,remark,sitename,siteimg,siteuptip,sitedowntip,siteposition,siterowremark,sitelistflag,sitelist,sitetype,MaxPerPage_Default,MaxPerPage_Content,MaxFileSize,SaveUpFilesPath,UpFileType,CharFilter,UAFilter,SessionTimeout,MailServer,MailServerUserName,MailServerPassWord,sitemoneyname,sitespace,myspace,siteRight,isCheck,endTime,SidTimeOut,lvlNumer,lvlTimeImg,lvlRegular,myBankMoney,myBankTime,chuiNiu,HangBiaoShi,Version,RMB,expr,siteVIP"
const adminByName = "SELECT " + adminColumns + " FROM `user` WHERE username = ? AND managerlvl <> '02' LIMIT 1"
const adminByID = "SELECT " + adminColumns + " FROM `user` WHERE userid = ? LIMIT 1"

// AdminAccountColumnError reports the failed boundary, never its cell value.
type AdminAccountColumnError struct {
	Column string
	Cause  error
}

func (e *AdminAccountColumnError) Error() string {
	return "legacy admin account conversion failed at " + e.Column
}
func (e *AdminAccountColumnError) Unwrap() error { return e.Cause }

func (r Users) FindAdminByName(ctx context.Context, username string) (*auth.Account, error) {
	// Original NVarChar input: do not apply the WAP VarChar/CP936 conversion.
	return r.scanAdminAccount(ctx, adminByName, username)
}

// FindAdminByID reproduces user_BLL.GetModel(userid), used after a successful
// sub-site administrator login to load the owning site's limits and settings.
func (r Users) FindAdminByID(ctx context.Context, userID int64) (*auth.Account, error) {
	return r.scanAdminAccount(ctx, adminByID, userID)
}

func (r Users) scanAdminAccount(ctx context.Context, query string, arg any) (*auth.Account, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var cells [65]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err := r.DB.QueryRowContext(ctx, query, arg).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	model, err := decodeAdminAccount(cells)
	if err != nil {
		return nil, err
	}
	return &auth.Account{
		UserID: model.UserID, SiteID: model.SiteID, Username: model.Username,
		Password: model.Password, ManagerLevel: model.ManagerLevel, LockUser: model.LockUser,
		MailServerUserName: model.MailServerUserName, SIDTimeOut: model.SIDTimeOut, Profile: model,
	}, nil
}

func (r Users) RecordAdminLogin(ctx context.Context, siteID, userID int64, username, ip string) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err := r.DB.ExecContext(ctx,
		"INSERT INTO wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip,oper_time) VALUES (?,?,?,2,'登录WEB后台成功!',?,CURRENT_TIMESTAMP(3))",
		siteID, userID, username, ip)
	return err
}

func decodeAdminAccount(cells [65]sql.NullString) (*auth.UserModel, error) {
	zeroDate := time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	m := &auth.UserModel{RegTime: zeroDate, LastLoginTime: zeroDate, EndTime: zeroDate, MyBankTime: zeroDate}
	fields := []struct {
		name string
		dest any
	}{
		{"userid", &m.UserID},
		{"siteid", &m.SiteID},
		{"username", &m.Username},
		{"nickname", &m.Nickname},
		{"password", &m.Password},
		{"managerlvl", &m.ManagerLevel},
		{"sex", &m.Sex},
		{"age", &m.Age},
		{"shenggao", &m.ShengGao},
		{"tizhong", &m.TiZhong},
		{"xingzuo", &m.XingZuo},
		{"aihao", &m.AiHao},
		{"fenfuo", &m.FenFuo},
		{"zhiye", &m.ZhiYe},
		{"city", &m.City},
		{"mobile", &m.Mobile},
		{"email", &m.Email},
		{"money", &m.Money},
		{"moneyname", &m.MoneyName},
		{"moneyregular", &m.MoneyRegular},
		{"RegTime", &m.RegTime},
		{"LastLoginIP", &m.LastLoginIP},
		{"LastLoginTime", &m.LastLoginTime},
		{"LoginTimes", &m.LoginTimes},
		{"LockUser", &m.LockUser},
		{"headimg", &m.HeadImg},
		{"remark", &m.Remark},
		{"sitename", &m.SiteName},
		{"siteimg", &m.SiteImg},
		{"siteuptip", &m.SiteUpTip},
		{"sitedowntip", &m.SiteDownTip},
		{"siteposition", &m.SitePosition},
		{"siterowremark", &m.SiteRowRemark},
		{"sitelistflag", &m.SiteListFlag},
		{"sitelist", &m.SiteList},
		{"sitetype", &m.SiteType},
		{"MaxPerPage_Default", &m.MaxPerPageDefault},
		{"MaxPerPage_Content", &m.MaxPerPageContent},
		{"MaxFileSize", &m.MaxFileSize},
		{"SaveUpFilesPath", &m.SaveUpFilesPath},
		{"UpFileType", &m.UpFileType},
		{"CharFilter", &m.CharFilter},
		{"UAFilter", &m.UAFilter},
		{"SessionTimeout", &m.SessionTimeout},
		{"MailServer", &m.MailServer},
		{"MailServerUserName", &m.MailServerUserName},
		{"MailServerPassWord", &m.MailServerPassWord},
		{"sitemoneyname", &m.SiteMoneyName},
		{"sitespace", &m.SiteSpace},
		{"myspace", &m.MySpace},
		{"siteRight", &m.SiteRight},
		{"isCheck", &m.IsCheck},
		{"endTime", &m.EndTime},
		{"SidTimeOut", &m.SIDTimeOut},
		{"lvlNumer", &m.LvlNumer},
		{"lvlTimeImg", &m.LvlTimeImg},
		{"lvlRegular", &m.LvlRegular},
		{"myBankMoney", &m.MyBankMoney},
		{"myBankTime", &m.MyBankTime},
		{"chuiNiu", &m.ChuiNiu},
		{"HangBiaoShi", &m.HangBiaoShi},
		{"Version", &m.Version},
		{"RMB", &m.RMB},
		{"expr", &m.Expr},
		{"siteVIP", &m.SiteVIP},
	}
	for i, field := range fields {
		value := cells[i].String // DBNull.ToString() is empty.
		var err error
		switch target := field.dest.(type) {
		case *string:
			*target = value
			if field.name == "nickname" || field.name == "city" {
				*target = strings.NewReplacer("[", "", "]", "").Replace(value)
			}
		case *int64:
			// The original default is assigned BEFORE reading this column,
			// not used to clamp an explicitly stored value below 100.
			if field.name == "MaxPerPage_Content" {
				*target = 100
			}
			if value != "" || field.name == "expr" {
				*target, err = legacy.ParseInt64(value)
			}
		case *time.Time:
			if value != "" {
				// Typed SQL DateTime.ToString(zh-CN) discards subsecond ticks.
				*target, err = time.ParseInLocation("2006-01-02 15:04:05", value, legacy.Shanghai())
				if err != nil || target.Year() < 1 {
					err = legacy.ErrCLRFormat
				} else {
					*target = target.Truncate(time.Second)
				}
			}
		case *legacy.Decimal:
			*target, err = legacy.ParseDecimal(value)
		}
		if err != nil {
			return nil, &AdminAccountColumnError{Column: field.name, Cause: err}
		}
	}
	m.IsCheckSite = m.IsCheck
	version := strings.Split(m.Version, "|")
	if m.IsCheck == 1 || (len(version) > 30 && version[30] == "1") {
		m.IsCheck = 1
	} else {
		m.IsCheck = 0
	}
	return m, nil
}
