package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The original view is inlined only to bind its GETDATE boundary. In particular,
// fcount is joined by userid alone; duplicates and the unordered first row stay.
const userInfoView = "SELECT u.userid,u.HangBiaoShi,u.siteid,u.username,u.nickname,u.password,u.managerlvl,u.sex,u.age,u.shenggao,u.tizhong,u.xingzuo,u.aihao,u.fenfuo,u.zhiye,u.city,u.mobile,u.email,u.money,u.moneyname,u.moneyregular,u.RegTime,u.LastLoginIP,u.LastLoginTime,u.LoginTimes,u.LockUser,u.headimg,u.remark,u.MaxPerPage_Content,u.SessionTimeout,u.MailServerUserName,u.isCheck,u.endTime,u.SidTimeOut,u.myBankMoney,u.myBankTime,u.chuiNiu,u.expR,u.RMB,u.ZoneCount,DATEDIFF(?,u.myBankTime) AS dtimes,CASE WHEN f.fid IS NULL THEN '0' ELSE '1' END AS isonline,IFNULL(s.subclassName,'') AS idname FROM `user` u LEFT OUTER JOIN wap2_smallType s ON u.SessionTimeout=s.id LEFT OUTER JOIN fcount f ON u.userid=f.userid"
const userInfoByID = "SELECT * FROM (" + userInfoView + ") AS UserVO_View WHERE siteid=? AND userid=? LIMIT 1"

type UserInfoColumnError struct {
	Column string
	Cause  error
}

func (e *UserInfoColumnError) Error() string {
	return "legacy user info conversion failed at " + e.Column
}
func (e *UserInfoColumnError) Unwrap() error { return e.Cause }

// GetUserInfo expects already converted original BigInt parameters and an
// explicit GETDATE instant. A returned model is not a verified SID/session.
func (r Users) GetUserInfo(ctx context.Context, userID, siteID int64, at time.Time) (*auth.UserInfo, error) {
	return r.GetNativeLatestUserInfo(ctx, userID, siteID, at)
}

// GetWAPUserInfo hydrates the complete original model; unassigned properties
// retain constructor null/defaults. This is DAL only, not a SID/cache owner.
func (r Users) GetWAPUserInfo(ctx context.Context, userID, siteID int64, at time.Time) (*auth.WAPUserModel, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return scanWAPUserInfo(r.DB.QueryRowContext(ctx, userInfoByID, siteLookupDay(at), siteID, userID), &userID, &siteID)
}

func scanWAPUserInfo(row *sql.Row, userID, siteID *int64) (*auth.WAPUserModel, error) {
	var cells [43]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err := row.Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if userID == nil || siteID == nil {
		return nil, legacy.ErrCLRNullString
	}
	return decodeUserInfo(cells, *userID, *siteID)
}

func decodeUserInfo(cells [43]sql.NullString, userID, siteID int64) (*auth.WAPUserModel, error) {
	return decodeUserInfoProfile(cells, userID, siteID, false)
}

func decodeUserInfoProfile(cells [43]sql.NullString, userID, siteID int64, reference bool) (*auth.WAPUserModel, error) {
	m := auth.NewWAPUserModel()
	m.UserID, m.SiteID = userID, siteID
	fields := []struct {
		name     string
		index    int
		dest     any
		optional bool
	}{
		{"username", 3, &m.Username, false}, {"nickname", 4, &m.Nickname, false},
		{"password", 5, &m.Password, false}, {"managerlvl", 6, &m.ManagerLevel, false},
		{"sex", 7, &m.Sex, true}, {"age", 8, &m.Age, true},
		{"shenggao", 9, &m.ShengGao, false}, {"tizhong", 10, &m.TiZhong, false},
		{"xingzuo", 11, &m.XingZuo, false}, {"aihao", 12, &m.AiHao, false},
		{"fenfuo", 13, &m.FenFuo, false}, {"zhiye", 14, &m.ZhiYe, false},
		{"city", 15, &m.City, false}, {"mobile", 16, &m.Mobile, false}, {"email", 17, &m.Email, false},
		{"money", 18, &m.Money, false}, {"moneyname", 19, &m.MoneyName, false},
		{"RegTime", 21, &m.RegTime, true}, {"LastLoginTime", 23, &m.LastLoginTime, true},
		{"LastLoginIP", 22, &m.LastLoginIP, false}, {"LoginTimes", 24, &m.LoginTimes, false},
		{"LockUser", 25, &m.LockUser, false}, {"headimg", 26, &m.HeadImg, false}, {"remark", 27, &m.Remark, false},
		{"endTime", 32, &m.EndTime, true}, {"SessionTimeout", 29, &m.SessionTimeout, true},
		{"SidTimeOut", 33, &m.SIDTimeOut, false}, {"myBankMoney", 34, &m.MyBankMoney, true},
		{"myBankTime", 35, &m.MyBankTime, true}, {"dtimes", 40, &m.Days, true},
		{"expR", 37, &m.Expr, false}, {"MaxPerPage_Content", 28, &m.MaxPerPageContent, false},
		{"MailServerUserName", 30, &m.MailServerUserName, false}, {"idname", 42, &m.IDName, false},
		{"isonline", 41, &m.IsOnline, false}, {"RMB", 38, &m.RMB, false}, {"zoneCount", 39, &m.ZoneCount, reference},
	}
	skipLastLoginTime := false
	for _, f := range fields {
		if f.name == "LastLoginTime" && skipLastLoginTime {
			continue
		}
		value := cells[f.index].String
		var err error
		switch target := f.dest.(type) {
		case *legacy.Text:
			*target = legacy.TextFromString(value)
			if f.name == "nickname" || f.name == "city" {
				if f.name == "nickname" {
					// The original mapper reads the mutating nickname getter
					// before performing its two bracket replacements.
					if reference {
						*target, err = auth.ReadWAPReferenceUserInfoNickname(target)
					} else {
						*target, err = auth.ReadWAPNickname(target)
					}
				}
				*target = wapInfoUnbracket(*target)
				if reference && f.name == "nickname" {
					*target = target.Replace("'", "\u2019").Replace("<", "\u300a").Replace(">", "\u300b")
				}
			}
			if reference && f.name == "remark" {
				*target = target.Replace("[", "\uff3b").Replace("]", "\uff3d")
			}
		case *int64:
			if value != "" || !f.optional {
				*target, err = legacy.ParseInt64(value)
			}
		case *legacy.Decimal:
			*target, err = legacy.ParseDecimal(value)
		case *time.Time:
			if value != "" {
				var parsed time.Time
				if reference {
					parsed, err = nativeMemberDataRowDate(value)
				} else {
					parsed, err = time.ParseInLocation("2006-01-02 15:04:05", value, legacy.Shanghai())
				}
				if err != nil || parsed.Year() < 1 {
					err = legacy.ErrCLRFormat
				} else {
					*target = parsed
					if !reference {
						*target = parsed.Truncate(time.Second)
					}
				}
			}
		}
		if err != nil {
			// Both date parses share a single original try/catch. A bad RegTime
			// skips LastLoginTime; a bad LastLoginTime preserves RegTime.
			if f.name == "RegTime" {
				skipLastLoginTime = true
				continue
			}
			if f.name == "LastLoginTime" {
				continue
			}
			return nil, &UserInfoColumnError{Column: f.name, Cause: err}
		}
		if f.name == "MaxPerPage_Content" && m.MaxPerPageContent < 100 {
			m.MaxPerPageContent = 100
		}
	}
	return m, nil
}
