package repository

import (
	"database/sql"
	"errors"
	"time"

	"kelin-go/internal/legacy"
)

type NativeClanChatRobConfig struct {
	ID, SiteID, TodayTimes, TodayMoney, HangBiaoShi int64
	GameEn, GameCn, Config                          string
	UpdateTime, AddTime                             time.Time
	Raw                                             [10]sql.NullString
}

var nativeClanChatRobColumns = []string{"id", "siteid", "gameEn", "gameCn", "config", "todayTimes", "todayMoney", "updateTime", "addtime", "HangBiaoShi"}

func nativeClanChatRobModel(raw [10]sql.NullString) (m NativeClanChatRobConfig, err error) {
	m.Raw = raw
	if err = nativeClanRawValid(raw[:]); err != nil {
		return m, err
	}
	if m.ID, err = nativeClanNumber(raw[0]); err != nil {
		return m, err
	}
	if m.SiteID, err = nativeClanNumber(raw[1]); err != nil {
		return m, err
	}
	m.GameEn, m.GameCn, m.Config = raw[2].String, raw[3].String, raw[4].String
	if m.TodayTimes, err = nativeClanNumber(raw[5]); err != nil {
		return m, err
	}
	if m.TodayMoney, err = nativeClanNumber(raw[6]); err != nil {
		return m, err
	}
	if m.UpdateTime, err = nativeClanDate(raw[7]); err != nil {
		return m, err
	}
	if m.AddTime, err = nativeClanDate(raw[8]); err != nil {
		return m, err
	}
	m.HangBiaoShi, err = nativeClanNumber(raw[9])
	return m, err
}

func (l *NativeClanLease) ChatRobConfig(site int64) (*NativeClanChatRobConfig, error) {
	if err := l.remainingObject("wap2_games_config"); err != nil {
		return nil, err
	}
	rows, err := l.raw("wap2_games_config", nativeClanChatRobColumns, "`gameEn`='chatGames' AND `siteid`=?", "", []any{site}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [10]sql.NullString
	copy(raw[:], rows[0])
	m, err := nativeClanChatRobModel(raw)
	return &m, err
}

func (l *NativeClanLease) SaveChatRobConfig(model NativeClanChatRobConfig, add bool) (receipt NativeClanReceipt, err error) {
	if err = l.remainingObject("wap2_games_config"); err != nil {
		return receipt, err
	}
	verb := "UPDATE"
	if add {
		verb = "INSERT"
	}
	if err = l.commandGuard([]string{"wap2_games_config"}, [][2]string{{"wap2_games_config", verb}}); err != nil {
		return receipt, err
	}
	update, err := nativeMemberUASQLDateTime(model.UpdateTime)
	if err != nil {
		return receipt, err
	}
	at, err := nativeMemberUASQLDateTime(model.AddTime)
	if err != nil {
		return receipt, err
	}
	hang, err := nativeClanInt32(model.HangBiaoShi)
	if err != nil {
		return receipt, err
	}
	args := []any{model.SiteID, model.GameEn, model.GameCn, model.Config, model.TodayTimes, model.TodayMoney, update, at, hang}
	if add {
		receipt.Stage, receipt.Attempted = "chatGames full config insertion", true
		result, e := l.conn.ExecContext(l.ctx, "INSERT INTO `wap2_games_config` (`siteid`,`gameEn`,`gameCn`,`config`,`todayTimes`,`todayMoney`,`updateTime`,`addtime`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?)", args...)
		if e != nil {
			return receipt, e
		}
		receipt.Committed = true
		receipt.Affected, err = result.RowsAffected()
		if err != nil || receipt.Affected != 1 {
			return receipt, errors.Join(ErrNativeClan, err)
		}
		receipt.InsertID, err = result.LastInsertId()
		if err != nil || receipt.InsertID <= 0 {
			return receipt, errors.Join(ErrNativeClan, err)
		}
		model.ID = receipt.InsertID
	} else {
		receipt, err = l.exec("chatGames full config update", "UPDATE `wap2_games_config` SET `siteid`=?,`gameEn`=?,`gameCn`=?,`config`=?,`todayTimes`=?,`todayMoney`=?,`updateTime`=?,`addtime`=?,`HangBiaoShi`=? WHERE `id`=?", append(args, model.ID)...)
		if err != nil {
			return receipt, err
		}
	}
	rows, err := l.raw("wap2_games_config", nativeClanChatRobColumns, "`id`=?", "", []any{model.ID}, 1, 0)
	if err != nil {
		return receipt, err
	}
	if !add && len(rows) == 0 && receipt.Affected == 0 {
		receipt.ReadBackVerified = true
		return receipt, nil
	}
	if len(rows) != 1 {
		return receipt, ErrNativeClan
	}
	var raw [10]sql.NullString
	copy(raw[:], rows[0])
	actual, err := nativeClanChatRobModel(raw)
	if err != nil || actual.ID != model.ID || actual.SiteID != model.SiteID || actual.GameEn != model.GameEn || actual.GameCn != model.GameCn || actual.Config != model.Config || actual.TodayTimes != model.TodayTimes || actual.TodayMoney != model.TodayMoney || actual.HangBiaoShi != model.HangBiaoShi || !actual.UpdateTime.Equal(update) || !actual.AddTime.Equal(at) || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) ChatRobElapsed(site, clan, user int64) (int64, error) {
	if err := l.remainingObject("wap_clan_pk_message"); err != nil {
		return 0, err
	}
	query := "SELECT TIMESTAMPDIFF(SECOND,DATE_FORMAT(`time`,'%Y-%m-%d %H:%i:%s'),DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s')) FROM `wap_clan_pk_message` WHERE `siteid`=? AND `clan_id`=? AND `userid`=? AND `message` LIKE ? ORDER BY `id` DESC LIMIT 1"
	var n sql.NullString
	err := l.conn.QueryRowContext(l.ctx, query, site, clan, user, "%\u62a2\u4e2d%").Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !n.Valid || n.String == "" {
		return 0, nil
	}
	v, err := legacy.ParseCLRInt32(legacy.TextFromString(n.String))
	return int64(v), err
}
