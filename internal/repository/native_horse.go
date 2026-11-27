package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeHorseRepository struct{ Pool NativeAdminDirectPool }

var _ auth.NativeHorseStore = NativeHorseRepository{}
var _ auth.NativeHorseEffects = NativeHorseRepository{}

const nativeHorseRoundColumns = "id,siteid,periodID,startTime,endTime,num,Result,type1Money,type2Money,type3Money,type4Money,type5Money,type6Money,winAllMoney,HangBiaoShi"
const nativeHorseBetColumns = "id,siteid,userid,nickname,periodID,types,typesName,myMoney,getMoney,state,HangBiaoShi"

func (s NativeHorseRepository) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	conn, ctx, cancel, err := s.Pool.OpenCommand(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	return conn.ExecContext(ctx, query, args...)
}
func (s NativeHorseRepository) scalar(ctx context.Context, query string, args ...any) (int64, error) {
	conn, ctx, cancel, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	defer conn.Close()
	var cell sql.NullString
	if err = conn.QueryRowContext(ctx, query, args...).Scan(&cell); err != nil {
		return 0, err
	}
	return nativeWaBaoInteger(cell)
}
func nativeHorseRound(scanner nativeWaBaoScanner) (auth.NativeHorseRound, error) {
	cells, err := nativeWaBaoCells(scanner, 15)
	if err != nil {
		return auth.NativeHorseRound{}, err
	}
	row := auth.NativeHorseRound{Result: cells[6].String}
	for i, p := range map[int]*int64{0: &row.ID, 1: &row.SiteID, 2: &row.PeriodID, 5: &row.Number, 13: &row.WinAllMoney, 14: &row.HangBiaoShi} {
		*p, err = nativeWaBaoInteger(cells[i])
		if err != nil {
			return row, err
		}
	}
	for i := range row.Bets {
		row.Bets[i], err = nativeWaBaoInteger(cells[i+7])
		if err != nil {
			return row, err
		}
	}
	row.StartTime, err = nativeWaBaoDate(cells[3])
	if err != nil {
		return row, err
	}
	row.EndTime, err = nativeWaBaoDate(cells[4])
	return row, err
}
func nativeHorseBet(scanner nativeWaBaoScanner) (auth.NativeHorseBet, error) {
	cells, err := nativeWaBaoCells(scanner, 11)
	if err != nil {
		return auth.NativeHorseBet{}, err
	}
	row := auth.NativeHorseBet{Nickname: cells[3].String, TypesName: cells[6].String}
	for i, p := range map[int]*int64{0: &row.ID, 1: &row.SiteID, 2: &row.UserID, 4: &row.PeriodID, 5: &row.Type, 7: &row.Money, 8: &row.GetMoney, 9: &row.State, 10: &row.HangBiaoShi} {
		*p, err = nativeWaBaoInteger(cells[i])
		if err != nil {
			return row, err
		}
	}
	return row, nil
}
func (s NativeHorseRepository) HorseConfig(ctx context.Context, site int64) (*auth.NativeWaBaoConfig, error) {
	conn, ctx, cancel, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	row, err := nativeWaBaoConfig(conn.QueryRowContext(ctx, "SELECT "+nativeWaBaoConfigColumns+" FROM `wap2_games_config` WHERE gameen='horse' AND siteid=? LIMIT 1", site))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}
func nativeHorseConfigArgs(row auth.NativeWaBaoConfig) ([]any, error) {
	if err := nativeWaBaoInt32(row.HangBiaoShi); err != nil {
		return nil, err
	}
	updated, err := nativeWaBaoDateArg(row.UpdateTime)
	if err != nil {
		return nil, err
	}
	added, err := nativeWaBaoDateArg(row.AddTime)
	if err != nil {
		return nil, err
	}
	return []any{row.SiteID, row.GameEN, row.GameCN, row.Config, row.TodayTimes, row.TodayMoney, updated, added, row.HangBiaoShi}, nil
}
func (s NativeHorseRepository) AddHorseConfig(ctx context.Context, row *auth.NativeWaBaoConfig) error {
	if row == nil {
		return auth.ErrNativeHorseDependency
	}
	args, err := nativeHorseConfigArgs(*row)
	if err != nil {
		return err
	}
	result, err := s.exec(ctx, "INSERT INTO `wap2_games_config` (siteid,gameEn,gameCn,config,todayTimes,todayMoney,updateTime,addtime,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?)", args...)
	if err != nil {
		return err
	}
	row.ID, err = nativeWaBaoIdentity(result, "horse config insert")
	return err
}
func (s NativeHorseRepository) UpdateHorseConfig(ctx context.Context, row auth.NativeWaBaoConfig) error {
	args, err := nativeHorseConfigArgs(row)
	if err != nil {
		return err
	}
	args = append(args, row.ID)
	_, err = s.exec(ctx, "UPDATE `wap2_games_config` SET siteid=?,gameEn=?,gameCn=?,config=?,todayTimes=?,todayMoney=?,updateTime=?,addtime=?,HangBiaoShi=? WHERE id=?", args...)
	return err
}
func (s NativeHorseRepository) HorseRound(ctx context.Context, site int64, period *int64, finished bool) (*auth.NativeHorseRound, error) {
	where := "siteid=?"
	args := []any{site}
	if period != nil {
		where += " AND periodID=?"
		args = append(args, *period)
	}
	if finished {
		where += " AND Result<>''"
	}
	if period == nil {
		where += " ORDER BY id DESC"
	}
	conn, ctx, cancel, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	row, err := nativeHorseRound(conn.QueryRowContext(ctx, "SELECT "+nativeHorseRoundColumns+" FROM `wap2_games_horse` WHERE "+where+" LIMIT 1", args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}
func nativeHorseRoundArgs(row auth.NativeHorseRound) ([]any, error) {
	if err := nativeWaBaoInt32(row.Number, row.HangBiaoShi); err != nil {
		return nil, err
	}
	start, err := nativeWaBaoDateArg(row.StartTime)
	if err != nil {
		return nil, err
	}
	end, err := nativeWaBaoDateArg(row.EndTime)
	if err != nil {
		return nil, err
	}
	args := []any{row.SiteID, row.PeriodID, start, end, row.Number, row.Result}
	for _, money := range row.Bets {
		args = append(args, money)
	}
	return append(args, row.WinAllMoney, row.HangBiaoShi), nil
}
func (s NativeHorseRepository) AddHorseRound(ctx context.Context, row *auth.NativeHorseRound) error {
	if row == nil {
		return auth.ErrNativeHorseDependency
	}
	args, err := nativeHorseRoundArgs(*row)
	if err != nil {
		return err
	}
	result, err := s.exec(ctx, "INSERT INTO `wap2_games_horse` (siteid,periodID,startTime,endTime,num,Result,type1Money,type2Money,type3Money,type4Money,type5Money,type6Money,winAllMoney,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)", args...)
	if err != nil {
		return err
	}
	row.ID, err = nativeWaBaoIdentity(result, "horse round insert")
	return err
}
func (s NativeHorseRepository) UpdateHorseRound(ctx context.Context, row auth.NativeHorseRound) error {
	args, err := nativeHorseRoundArgs(row)
	if err != nil {
		return err
	}
	args = append(args, row.ID)
	_, err = s.exec(ctx, "UPDATE `wap2_games_horse` SET siteid=?,periodID=?,startTime=?,endTime=?,num=?,Result=?,type1Money=?,type2Money=?,type3Money=?,type4Money=?,type5Money=?,type6Money=?,winAllMoney=?,HangBiaoShi=? WHERE id=?", args...)
	return err
}
func nativeHorseFilter(f auth.NativeHorseFilter) (string, []any) {
	where := "siteid=?"
	args := []any{f.SiteID}
	if f.UserID != nil {
		where += " AND userid=?"
		args = append(args, *f.UserID)
	}
	if f.PeriodID != nil {
		where += " AND periodID=?"
		args = append(args, *f.PeriodID)
	}
	if f.State != nil {
		where += " AND state=?"
		args = append(args, *f.State)
	}
	return where, args
}
func (s NativeHorseRepository) CountHorseBets(ctx context.Context, f auth.NativeHorseFilter) (int64, error) {
	where, args := nativeHorseFilter(f)
	n, err := s.scalar(ctx, "SELECT COUNT(*) FROM `wap2_games_horseuser` WHERE "+where, args...)
	if err == nil {
		err = nativeWaBaoInt32(n)
	}
	return n, err
}
func (s NativeHorseRepository) TotalHorseBets(ctx context.Context, f auth.NativeHorseFilter) (int64, error) {
	where, args := nativeHorseFilter(f)
	return s.scalar(ctx, "SELECT SUM(myMoney) FROM `wap2_games_horseuser` WHERE "+where, args...)
}
func nativeHorseWindow(columns, table, where string, w auth.NativeWaBaoListWindow, descending bool) (string, []any, error) {
	total, err := bbsListIntParameter("@TotalCount", w.Total)
	if err != nil {
		return "", nil, err
	}
	size, err := bbsListIntParameter("@PageSize", w.Size)
	if err != nil {
		return "", nil, err
	}
	page, err := bbsListIntParameter("@PageIndex", w.Page)
	if err != nil {
		return "", nil, err
	}
	first, last, err := bbsListPageWindow(total, size, page)
	if err != nil {
		return "", nil, err
	}
	forward, reverse := "id ASC,HangBiaoShi ASC", "id DESC,HangBiaoShi DESC"
	if descending {
		forward, reverse = "id DESC,HangBiaoShi ASC", "id ASC,HangBiaoShi DESC"
	}
	query := "SELECT " + columns + " FROM (SELECT * FROM (SELECT " + columns + " FROM `" + table + "` WHERE " + where + " ORDER BY " + forward + " LIMIT ?) AS `_horse_first` ORDER BY " + reverse + " LIMIT ?) AS `_horse_last` ORDER BY " + forward
	return query, []any{first, last}, nil
}
func (s NativeHorseRepository) HorseBets(ctx context.Context, f auth.NativeHorseFilter, w auth.NativeWaBaoListWindow, descending bool) ([]auth.NativeHorseBet, error) {
	where, args := nativeHorseFilter(f)
	query, limits, err := nativeHorseWindow(nativeHorseBetColumns, "wap2_games_horseuser", where, w, descending)
	if err != nil {
		return nil, err
	}
	args = append(args, limits...)
	conn, ctx, cancel, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []auth.NativeHorseBet
	for rows.Next() {
		row, err := nativeHorseBet(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return result, rows.Close()
}
func nativeHorseBetArgs(row auth.NativeHorseBet) ([]any, error) {
	if err := nativeWaBaoInt32(row.Type, row.State, row.HangBiaoShi); err != nil {
		return nil, err
	}
	return []any{row.SiteID, row.UserID, row.Nickname, row.PeriodID, row.Type, row.TypesName, row.Money, row.GetMoney, row.State, row.HangBiaoShi}, nil
}
func (s NativeHorseRepository) AddHorseBet(ctx context.Context, row *auth.NativeHorseBet) error {
	if row == nil {
		return auth.ErrNativeHorseDependency
	}
	args, err := nativeHorseBetArgs(*row)
	if err != nil {
		return err
	}
	result, err := s.exec(ctx, "INSERT INTO `wap2_games_horseuser` (siteid,userid,nickname,periodID,types,typesName,myMoney,getMoney,state,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?,?)", args...)
	if err != nil {
		return err
	}
	row.ID, err = nativeWaBaoIdentity(result, "horse bet insert")
	return err
}
func (s NativeHorseRepository) UpdateHorseBet(ctx context.Context, row auth.NativeHorseBet) error {
	args, err := nativeHorseBetArgs(row)
	if err != nil {
		return err
	}
	args = append(args, row.ID)
	_, err = s.exec(ctx, "UPDATE `wap2_games_horseuser` SET siteid=?,userid=?,nickname=?,periodID=?,types=?,typesName=?,myMoney=?,getMoney=?,state=?,HangBiaoShi=? WHERE id=?", args...)
	return err
}
func (s NativeHorseRepository) ChangeHorseMoney(ctx context.Context, site, user, delta int64) error {
	_, err := s.exec(ctx, "UPDATE `user` SET money=money+? WHERE siteid=? AND userid=?", delta, site, user)
	return err
}
func (s NativeHorseRepository) MarkHorseLosers(ctx context.Context, site, period int64) error {
	_, err := s.exec(ctx, "UPDATE `wap2_games_horseuser` SET state=2 WHERE siteid=? AND periodID=? AND state=0", site, period)
	return err
}
func (s NativeHorseRepository) ClearHorse(ctx context.Context, site int64) error {
	_, err := s.exec(ctx, "DELETE FROM `wap2_games_horse` WHERE siteid=?", site)
	return err
}
func (s NativeHorseRepository) PruneHorseHistory(ctx context.Context, site int64) error {
	// The first original outer DELETE has no site restriction. This is explicit
	// original business scope, not a readonly probe or a site-filtered substitute.
	_, err := s.exec(ctx, "DELETE FROM `wap2_games_horse` WHERE id NOT IN (SELECT id FROM (SELECT id FROM `wap2_games_horse` WHERE siteid=? ORDER BY id DESC LIMIT 10) AS `_horse_keep`)", site)
	if err != nil {
		return err
	}
	_, err = s.exec(ctx, "DELETE FROM `wap2_games_horseuser` WHERE siteid=? AND periodID NOT IN (SELECT periodID FROM (SELECT periodID FROM `wap2_games_horse` WHERE siteid=? LIMIT 10) AS `_horse_periods`)", site, site)
	return err
}
func (s NativeHorseRepository) HorseHistory(ctx context.Context, site int64) ([]auth.NativeHorseRound, error) {
	query, limits, err := nativeHorseWindow(nativeHorseRoundColumns, "wap2_games_horse", "siteid=?", auth.NativeWaBaoListWindow{Size: 10, Page: 1, Total: 10}, true)
	if err != nil {
		return nil, err
	}
	args := append([]any{site}, limits...)
	conn, ctx, cancel, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []auth.NativeHorseRound
	for rows.Next() {
		row, err := nativeHorseRound(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return result, rows.Close()
}
func (s NativeHorseRepository) SaveHorseRank(ctx context.Context, site, user int64, nickname string, won bool, money int64) error {
	conn, readContext, cancel, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return err
	}
	row, err := nativeWaBaoRank(conn.QueryRowContext(readContext, "SELECT "+nativeWaBaoRankColumns+" FROM `wap2_games_rank` WHERE siteid=? AND gameen='horse' AND userid=? LIMIT 1", site, user))
	conn.Close()
	cancel()
	missing := errors.Is(err, sql.ErrNoRows)
	if err != nil && !missing {
		return err
	}
	if missing {
		row = auth.NativeWaBaoRank{SiteID: site, UserID: user, GameEN: "horse"}
	}
	row.GameCN = auth.NativeHorseGameName
	row.Nickname = nickname
	row.TimesTotal++
	row.MoneyTotal += money
	if won {
		row.RankTimes++
		row.RankMoney += money
	} else {
		row.RankTimes--
		row.RankMoney -= money
	}
	args := []any{row.SiteID, row.GameEN, row.GameCN, row.UserID, row.Nickname, row.TimesTotal, row.RankTimes, row.MoneyTotal, row.RankMoney, row.HangBiaoShi}
	if missing {
		result, e := s.exec(ctx, "INSERT INTO `wap2_games_rank` (siteid,gameEn,gameCn,userid,nickName,TimesTotal,rankTimes,moneyTotal,rankMoney,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?,?)", args...)
		if e != nil {
			return e
		}
		_, e = nativeWaBaoIdentity(result, "horse rank insert")
		return e
	}
	_, err = s.exec(ctx, "UPDATE `wap2_games_rank` SET siteid=?,gameEn=?,gameCn=?,userid=?,nickName=?,TimesTotal=?,rankTimes=?,moneyTotal=?,rankMoney=?,HangBiaoShi=? WHERE id=?", append(args, row.ID)...)
	return err
}
func (s NativeHorseRepository) HorseSubMoneyFlag(ctx context.Context, site, user int64, ip string) (string, error) {
	conn, ctx, cancel, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return "", err
	}
	defer cancel()
	defer conn.Close()
	var flag sql.NullString
	err = conn.QueryRowContext(ctx, "SELECT SubMoneyFlag FROM `fcount` WHERE fip=? AND fuserid=? AND userid=? ORDER BY fid DESC LIMIT 1", ip, site, user).Scan(&flag)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return flag.String, err
}
func (s NativeHorseRepository) SetHorseSubMoneyFlag(ctx context.Context, site, user int64, ip, flag string) error {
	_, err := s.exec(ctx, "UPDATE `fcount` SET SubMoneyFlag=? WHERE fip=? AND fuserid=? AND userid=?", flag+"horse,", ip, site, user)
	return err
}
func (s NativeHorseRepository) SaveHorseBank(ctx context.Context, entry auth.NativeWaBaoBankEntry) error {
	_, err := s.exec(ctx, nativeBankLogInsertSQL, entry.SiteID, entry.UserID, nativeWaBaoLeft(entry.Title, 10), entry.Money, entry.OperatorID, entry.OperatorName, nativeWaBaoLeft(entry.Remark, 200), entry.IP, entry.UserID, entry.SiteID)
	return err
}
func (s NativeHorseRepository) SaveHorseMessage(ctx context.Context, message auth.NativeWaBaoMessage) error {
	_, err := s.exec(ctx, "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`) VALUES (?,?,?,?,?,?,?,1,1,"+visitSmallClockSQL("CURRENT_TIMESTAMP(6)")+")", message.SiteID, message.SiteID, message.Sender, message.Title, message.Content, message.UserID, "")
	return err
}
func (s NativeHorseRepository) HorseUserAction(ctx context.Context, actor auth.NativeWaBaoActor) error {
	if actor.UserID == 0 {
		return nil
	}
	if !actor.ActionStateRead {
		return auth.ErrNativeHorseDependency
	}
	if actor.ActionTime.Format("2006-01-02") != actor.Now.Format("2006-01-02") {
		return nil
	}
	_, err := s.exec(ctx, "UPDATE `wap_action` SET state=(CASE WHEN (numFinish+1)>=num THEN 1 ELSE 0 END),numFinish=numFinish+1 WHERE siteid=? AND userid=? AND issystem=0 AND actionID=25", actor.SiteID, actor.UserID)
	if err != nil {
		return err
	}
	if actor.ActionState != "0" {
		return nil
	}
	count, err := s.scalar(ctx, "SELECT COUNT(*) FROM `wap_action` WHERE siteid=? AND userid=? AND issystem=0 AND state=1", actor.SiteID, actor.UserID)
	if err != nil {
		return err
	}
	if err = nativeWaBaoInt32(count); err != nil {
		return err
	}
	values := [3]string{}
	for i := range values {
		values[i] = auth.NativeHorseSlot(actor.SiteVersion, 36+i)
		if !auth.WaBaoNumeric(values[i]) {
			values[i] = "0"
		}
	}
	if values[0] == "0" || values[0] != strconv.FormatInt(count, 10) {
		return nil
	}
	_, err = s.exec(ctx, "UPDATE `user` SET money=money+("+values[1]+"),expR=expR+("+values[2]+"),actionstate=1 WHERE siteid=? AND userid=?", actor.SiteID, actor.UserID)
	if err != nil {
		return err
	}
	date, err := legacy.CLRBusinessDateTime(actor.Now, 0)
	if err != nil {
		return err
	}
	text, err := legacy.FormatCLRVisitGeneralDateZhCN(date)
	if err != nil {
		return err
	}
	if err = s.SaveHorseBank(ctx, auth.NativeWaBaoBankEntry{SiteID: actor.SiteID, UserID: actor.UserID, Title: "\u5b8c\u6210\u4efb\u52a1", Money: values[1], OperatorID: actor.UserID, OperatorName: actor.Nickname, Remark: "\u5b8c\u6210\u65f6\u95f4[" + text.String() + "]", IP: actor.IP}); err != nil {
		return err
	}
	return &auth.NativeWaBaoActionNotice{Message: "\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u6210" + values[0] + "\u4e2a\u4efb\u52a1\uff0c\u9001" + actor.MoneyName + ":" + values[1] + "\u4e2a\uff1b\u9001\u7ecf\u9a8c:" + values[2] + "\u4e2a\u3002"}
}
