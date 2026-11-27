package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The restored UserVO_View uses EXISTS for online state, not the older view's
// fcount join. Retain its column order and avoid multiplying user rows.
const referenceUserInfoView = "SELECT u.userid,u.HangBiaoShi,u.siteid,u.username,u.nickname,u.password,u.managerlvl,u.sex,u.age,u.shenggao,u.tizhong,u.xingzuo,u.aihao,u.fenfuo,u.zhiye,u.city,u.mobile,u.email,u.money,u.moneyname,u.moneyregular,u.RegTime,u.LastLoginIP,u.LastLoginTime,u.LoginTimes,u.LockUser,u.headimg,u.remark,u.MaxPerPage_Content,u.SessionTimeout,u.MailServerUserName,u.isCheck,u.endTime,u.SidTimeOut,u.myBankMoney,u.myBankTime,u.chuiNiu,u.expR,u.RMB,u.ZoneCount,DATEDIFF(?,u.myBankTime) AS dtimes,CASE WHEN EXISTS (SELECT 1 FROM fcount f WHERE f.userid=u.userid) THEN '1' ELSE '0' END AS isonline,IFNULL(s.subclassName,'') AS idname,u.bbsCount,u.bbsReCount,u.actionTime,u.actionState,u.TJCount FROM `user` u LEFT OUTER JOIN wap2_smallType s ON u.SessionTimeout=s.id"
const referenceUserInfoByID = "SELECT * FROM (" + referenceUserInfoView + ") AS UserVO_View WHERE siteid=? AND userid=? LIMIT 1"

// Same saved BLL/provider and single row snapshot as getUserInfo. No second
// lookup for counters/tasks, and no change to first-package user hydration.
func (b *WAPUserBLL) GetReferenceUserInfo(ctx context.Context, user, site legacy.Text) (*auth.WAPReferenceUserInfoUser, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	sid, err := bllID("@siteid", site)
	if err != nil {
		return nil, err
	}
	uid, err := bllID("@userid", user)
	if err != nil {
		return nil, err
	}
	at, err := b.clock()
	if err != nil {
		return nil, err
	}
	var cells [48]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err = conn.QueryRowContext(ctx, referenceUserInfoByID, siteLookupDay(at), sid, uid).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if sid == nil || uid == nil {
		return nil, legacy.ErrCLRNullString
	}
	return decodeReferenceUserInfo(cells, *uid, *sid)
}

func decodeReferenceUserInfo(cells [48]sql.NullString, user, site int64) (*auth.WAPReferenceUserInfoUser, error) {
	var original [43]sql.NullString
	copy(original[:], cells[:43])
	base, err := decodeUserInfoProfile(original, user, site, true)
	if err != nil {
		return nil, err
	}
	m := auth.NewWAPReferenceUserInfoUser()
	m.WAPUserModel = base
	for _, f := range []struct {
		name  string
		index int
		out   *int64
	}{{"bbsCount", 43, &m.BBSCount}, {"bbsReCount", 44, &m.BBSReplyCount}} {
		if cells[f.index].String != "" {
			*f.out, err = legacy.ParseInt64(cells[f.index].String)
			if err != nil {
				return nil, &UserInfoColumnError{Column: f.name, Cause: err}
			}
		}
	}
	if cells[45].String != "" {
		// Original DateTime cell -> general ToString -> DateTime.Parse loses
		// fractional seconds, as do the retained user date fields above.
		m.ActionTime, err = time.ParseInLocation("2006-01-02 15:04:05.999999", cells[45].String, legacy.Shanghai())
		if err != nil || m.ActionTime.Year() < 1753 || m.ActionTime.Year() > 9999 {
			return nil, &UserInfoColumnError{Column: "actionTime", Cause: legacy.ErrCLRFormat}
		}
		m.ActionTime = m.ActionTime.Truncate(time.Second)
	}
	m.ActionState = legacy.TextFromString(cells[46].String)
	if len(m.ActionState) == 0 {
		m.ActionState = legacy.TextFromString("0")
	}
	if cells[47].String != "" {
		m.TJCount, err = legacy.ParseInt64(cells[47].String)
		if err != nil {
			return nil, &UserInfoColumnError{Column: "TJCount", Cause: err}
		}
	}
	return m, nil
}
