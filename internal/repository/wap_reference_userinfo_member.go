package repository

import (
	"context"
	"database/sql"
	"kelin-go/internal/legacy"
)

const referenceUserInfoVisitUpdateSQL = "UPDATE `wap2_visitzone` SET `addtime`=NOW(3) WHERE `siteid`=? AND `userid`=? AND `touserid`=?"
const referenceUserInfoVisitInsertSQL = "INSERT INTO `wap2_visitzone` (`siteid`,`userid`,`nickname`,`touserid`,`tonickname`,`addtime`) VALUES (?,?,?,?,?,NOW(3))"
const referenceUserInfoTodaySQL = "SELECT COUNT(1) FROM `wap2_visitzone` WHERE `siteid`=? AND `touserid`=? AND `addtime`>=CURRENT_DATE()"
const referenceUserInfoZoneSQL = "UPDATE `user` SET `ZoneCount`=`ZoneCount`+1 WHERE `siteid`=? AND `userid`=?"
const referenceUserInfoFlagSQL = "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE `fip`=? AND `fuserid`=? AND `userid`=?"

// MySQL assignments are evaluated left to right; state must see the OLD count.
const referenceUserInfoActionSQL = "UPDATE `wap_action` SET `state`=CASE WHEN `numFinish`+1>=`num` THEN 1 ELSE 0 END,`numFinish`=`numFinish`+1 WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=?"
const referenceUserInfoActionCountSQL = "SELECT COUNT(1) FROM `wap_action` WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `state`=1"
const referenceUserInfoRewardSQL = "UPDATE `user` SET `money`=`money`+?,`expR`=`expR`+?,`actionstate`=1 WHERE `siteid`=? AND `userid`=?"
const referenceUserInfoBankSQL = "INSERT INTO `wap_banklog` (`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,`addtime`,`HangBiaoShi`) SELECT ?,?,?,?,`money`,?,?,?,?,NOW(3),NULL FROM `user` WHERE `userid`=? AND `siteid`=?"

// SaveVisitZone retains the original autocommit UPDATE then conditional INSERT.
// No invented id, UPSERT, uniqueness constraint, retry or encompassing transaction.
func (c *WAPBLLConnection) SaveReferenceUserInfoVisit(ctx context.Context, site, user, target int64, nickname, targetName legacy.Text) error {
	if c == nil || !c.userVisitWriteFoundRows {
		return userInfoStoragePending("visit UPDATE requires matched-row connector")
	}
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	result, err := conn.ExecContext(ctx, referenceUserInfoVisitUpdateSQL, site, user, target)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 0 {
		return nil
	}
	_, err = conn.ExecContext(ctx, referenceUserInfoVisitInsertSQL, site, user, referenceUserInfoParameterText(nickname, 50), target, referenceUserInfoParameterText(targetName, 50))
	return err
}

func referenceUserInfoParameterText(value legacy.Text, size int) any {
	if value == nil {
		return nil
	}
	if len(value) > size {
		value = value[:size]
	}
	return value.String()
}

func (c *WAPBLLConnection) referenceUserInfoExecute(ctx context.Context, query string, args ...any) error {
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.ExecContext(ctx, query, args...)
	return err
}

func (c *WAPBLLConnection) referenceUserInfoCount(ctx context.Context, query string, tryParse bool, args ...any) (int64, error) {
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var value sql.NullString
	if err := conn.QueryRowContext(ctx, query, args...).Scan(&value); err != nil {
		return 0, err
	}
	if !value.Valid {
		return 0, nil
	}
	n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value.String))
	if err != nil && tryParse {
		return 0, nil
	}
	return n, err
}

func (c *WAPBLLConnection) ReferenceUserInfoTodayCount(ctx context.Context, site, target int64) (int64, error) {
	return c.referenceUserInfoCount(ctx, referenceUserInfoTodaySQL, true, site, target)
}
func (c *WAPBLLConnection) UpdateReferenceUserInfoZone(ctx context.Context, site, user, target int64, flag, ip legacy.Text) error {
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, referenceUserInfoZoneSQL, site, target); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, referenceUserInfoFlagSQL, referenceUserInfoParameterText(flag, 4000), referenceUserInfoParameterText(ip, 80), site, user)
	return err
}
func (c *WAPBLLConnection) UpdateReferenceUserInfoAction(ctx context.Context, site, user int64, action int32) error {
	return c.referenceUserInfoExecute(ctx, referenceUserInfoActionSQL, site, user, action)
}
func (c *WAPBLLConnection) ReferenceUserInfoActionCount(ctx context.Context, site, user int64) (int64, error) {
	return c.referenceUserInfoCount(ctx, referenceUserInfoActionCountSQL, false, site, user)
}
func (c *WAPBLLConnection) RewardReferenceUserInfoActions(ctx context.Context, site, user, money, expr int64) error {
	return c.referenceUserInfoExecute(ctx, referenceUserInfoRewardSQL, money, expr, site, user)
}
func (c *WAPBLLConnection) SaveReferenceUserInfoBankLog(ctx context.Context, site, user int64, action, money, nickname, remark, ip legacy.Text) error {
	return c.referenceUserInfoExecute(ctx, referenceUserInfoBankSQL, site, user, referenceUserInfoParameterText(action, 20), referenceUserInfoParameterText(money, 50), user, referenceUserInfoParameterText(nickname, 100), referenceUserInfoParameterText(remark, 400), referenceUserInfoParameterText(ip, 80), user, site)
}
