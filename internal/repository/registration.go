package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type RegistrationConfig struct {
	IsClose             int64
	MyOrder             string
	MyOrderID           int64
	CheckCode, Remark   string
	FirstName           string
	MinimumUsernameSize int64
	UsernameFilter      string
}

type RegistrationInput struct {
	SiteID                         int64
	Username, Nickname, Password   string
	Mobile, Sex, Email, IP, Remark string
	InitialMoney, MaxPerPage       int64
	// Non-nil preserves the original quoted MailServerPassWord SQL value.
	// Only the new writer understands it; nil keeps the typed legacy adapter.
	InitialMoneyLiteral *string
	ReferrerID          *int64
	// Non-nil retains TJ's CLR gate and unquoted SQL token; it overrides ReferrerID.
	ReferrerLiteral *string
	InviteMode      bool
	RegCode         string
}

func (r Users) GetRegistrationConfig(ctx context.Context, siteID int64) (RegistrationConfig, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	config := RegistrationConfig{IsClose: 1}
	var order, check, remark, first sql.NullString
	err := r.DB.QueryRowContext(ctx, "SELECT isClose,myorder,myorderid,checkCode,remark,firstName FROM wap_sms_reg WHERE siteid=? ORDER BY id LIMIT 1", siteID).
		Scan(&config.IsClose, &order, &config.MyOrderID, &check, &remark, &first)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return RegistrationConfig{}, err
	}
	if err == nil {
		config.MyOrder, config.CheckCode, config.Remark, config.FirstName = order.String, check.String, remark.String, first.String
	}
	var filter sql.NullString
	if err := r.DB.QueryRowContext(ctx, "SELECT length,filter FROM domainname WHERE ID=1 LIMIT 1").
		Scan(&config.MinimumUsernameSize, &filter); err != nil {
		return RegistrationConfig{}, err
	}
	config.UsernameFilter = filter.String
	return config, nil
}

func (r Users) RecentRegistrationNames(ctx context.Context, siteID int64) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	rows, err := r.DB.QueryContext(ctx, "SELECT username FROM `user` WHERE siteid=? ORDER BY userid DESC LIMIT 8", siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name sql.NullString
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name.String)
	}
	return names, rows.Err()
}

func (r Users) RegistrationNameExists(ctx context.Context, username string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return queryRegistrationNameExists(ctx, r.DB, registrationUsernameCandidates, username)
}

func (r Users) RegistrationNicknameExists(ctx context.Context, siteID int64, nickname string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return queryRegistrationNameExists(ctx, r.DB, registrationNicknameCandidates, nickname, siteID)
}

// UserActionSeconds reproduces user_DAL.userActionTime(..., "ss"). The
// original query returned zero when no matching fcount row existed.
func (r Users) UserActionSeconds(ctx context.Context, siteID, userID int64, ip string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var seconds int64
	err := r.DB.QueryRowContext(ctx, "SELECT TIMESTAMPDIFF(SECOND,ftime,CURRENT_TIMESTAMP) FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1",
		ip, siteID, userID).Scan(&seconds)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return seconds, err
}

// RegistrationCodeUserID reproduces user_regcode_BLL.GetUserid: blank and
// missing codes return -1, an unused code returns 0, and a used code returns
// the member ID. The original lookup is global and does not filter by siteid.
func (r Users) RegistrationCodeUserID(ctx context.Context, regCode string) (int64, error) {
	regCode = strings.TrimSpace(regCode)
	if regCode == "" {
		return -1, nil
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var userID sql.NullString
	err := r.DB.QueryRowContext(ctx, "SELECT userid FROM user_regcode WHERE regcode COLLATE utf8mb4_general_ci = ? COLLATE utf8mb4_general_ci LIMIT 1", regCode).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return -1, nil
	}
	if err != nil {
		return 0, err
	}
	if !userID.Valid || userID.String == "" {
		return -1, nil
	}
	value, err := legacy.ParseInt64(userID.String)
	if err != nil {
		return 0, err
	}
	return value, nil
}

// RegisterManual preserves the original non-transactional order: the user row
// remains inserted if a later welcome-message write fails.
func (r Users) RegisterManual(ctx context.Context, in RegistrationInput, site *auth.SiteInfo) (int64, error) {
	if in.InitialMoneyLiteral != nil {
		return 0, registrationWritePending("raw initial money requires the admitted registration writer")
	}
	if in.ReferrerLiteral != nil {
		return 0, registrationWritePending("raw referrer requires the admitted registration writer")
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	result, err := r.DB.ExecContext(ctx, "INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)",
		in.SiteID, in.Username, in.Nickname, legacy.MD5(in.Password), "02", in.Sex, in.Mobile, in.Email, in.InitialMoney, in.IP, in.MaxPerPage, in.Remark)
	if err != nil {
		return 0, err
	}
	userID, err := result.LastInsertId()
	if err != nil || userID <= 0 {
		return 0, errors.New("legacy registration identity was unavailable")
	}
	if site != nil && strings.TrimSpace(site.MailServer) != "" {
		_, err = r.DB.ExecContext(ctx, "INSERT INTO wap_message(siteid,userid,nickname,title,content,touserid,issystem) VALUES (?,?,?,?,?,?,1)",
			in.SiteID, in.SiteID, site.Nickname, site.SiteName+" 欢迎您！", site.MailServer, userID)
		if err != nil {
			return userID, err
		}
	}
	if site != nil && in.ReferrerID != nil {
		money := registrationRuleAt(site.MoneyRegular, 4)
		expr := registrationRuleAt(site.LvlRegular, 4)
		if money != 0 {
			if _, err = r.DB.ExecContext(ctx, "UPDATE `user` SET money=money+?,expr=expr+? WHERE userid=?", money, expr, *in.ReferrerID); err != nil {
				return userID, err
			}
			if _, err = r.DB.ExecContext(ctx, "INSERT INTO wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,`rank`,addtime,friendtype) VALUES (?,?,?,?,?,0,CURRENT_TIMESTAMP(3),5)",
				in.SiteID, *in.ReferrerID, userID, "", in.Nickname); err != nil {
				return userID, err
			}
			title := "新会员 " + in.Nickname + " 注册成功，你获得" + strconv.FormatInt(money, 10) + "个" + site.SiteMoneyName + "奖励！经验获得：" + strconv.FormatInt(expr, 10)
			if _, err = r.DB.ExecContext(ctx, "INSERT INTO wap_message(siteid,userid,nickname,title,content,touserid,issystem) VALUES (?,?,?,?,?,?,1)",
				in.SiteID, in.SiteID, site.Nickname, title, "推荐成功", *in.ReferrerID); err != nil {
				return userID, err
			}
		}
	}
	if in.InviteMode {
		_, err = r.DB.ExecContext(ctx, "UPDATE user_regcode SET userid=? WHERE siteid=? AND regcode COLLATE utf8mb4_general_ci = ? COLLATE utf8mb4_general_ci",
			userID, in.SiteID, in.RegCode)
		if err != nil {
			return userID, err
		}
	}
	return userID, nil
}

func registrationRuleAt(value string, index int) int64 {
	parts := strings.Split(value, "|")
	if index < 0 || index >= len(parts) {
		return 0
	}
	n, err := legacy.ParseInt64(parts[index])
	if err != nil {
		return 0
	}
	return n
}

// RecordLoginVisit is the existing partial preview adapter, not full
// VisiteCount. Duration/experience, new-visit counters and conditional logging
// still require the separately replayed original state/storage integration.
// VisiteCount swallowed its own failures, so callers must do the same.
func (r Users) RecordLoginVisit(ctx context.Context, site *auth.SiteInfo, siteID, userID int64, nickname, ip, referer, userAgent string, now time.Time) error {
	return r.recordPageVisit(ctx, site, siteID, userID, nickname, ip, referer, userAgent, now, "进入网站。")
}

func (r Users) RecordMobileAdminVisit(ctx context.Context, site *auth.SiteInfo, siteID, userID int64, nickname, ip, referer, userAgent string, now time.Time) error {
	return r.recordPageVisit(ctx, site, siteID, userID, nickname, ip, referer, userAgent, now, "进入后台管理!")
}

func (r Users) recordPageVisit(ctx context.Context, site *auth.SiteInfo, siteID, userID int64, nickname, ip, referer, userAgent string, now time.Time, action string) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	refererUnits := legacy.TextFromString(referer)
	if len(refererUnits) > 250 {
		referer = refererUnits[:250].String()
	}
	var present int
	err := r.DB.QueryRowContext(ctx, "SELECT 1 FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1", ip, siteID, userID).Scan(&present)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// SQL Server's original isLogin checks existence, not MySQL changed rows.
	// An unchanged UPDATE must not create a duplicate and lose ADMPASS state.
	if errors.Is(err, sql.ErrNoRows) {
		owner := ""
		if site != nil {
			owner = site.Username
		}
		browser, system := legacy.VisitAgent(userAgent)
		_, err = r.DB.ExecContext(ctx, "INSERT INTO fcount(fuser,fyear,fmonth,fday,fweek,fweeknum,fhour,fsystem,fwindows,furl,fip,userid,nickname,classname,fuserid,classid) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0)",
			owner, strconv.Itoa(now.Year()), strconv.Itoa(int(now.Month())), strconv.Itoa(now.Day()), strconv.Itoa(int(now.Weekday())+1), strconv.Itoa(legacyWeek(now)), strconv.Itoa(now.Hour()), browser, system, referer, ip, userID, nickname, action, siteID)
		if err != nil {
			return err
		}
	} else {
		_, err = r.DB.ExecContext(ctx, "UPDATE fcount SET userid=?,nickname=?,classid=0,classname=?,ftime=? WHERE fip=? AND fuserid=? AND userid=?", userID, nickname, action, now, ip, siteID, userID)
		if err != nil {
			return err
		}
	}
	_, err = r.DB.ExecContext(ctx, "INSERT INTO wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip) VALUES (?,?,?,1,?,?)", siteID, userID, nickname, action, ip)
	return err
}

func legacyWeek(t time.Time) int {
	return legacy.VisitWeek(t)
}
