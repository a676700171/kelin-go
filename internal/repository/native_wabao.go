package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The selected pool is supplied by the native site's existing deployment.
// This repository opens no pool, changes no schema and executes no old BLL.
type NativeWaBaoRepository struct{ DB *sql.DB }

var _ auth.NativeWaBaoStore = NativeWaBaoRepository{}

const nativeWaBaoRoundColumns = "id,siteid,years,period,ball1,ball2,ball3,ball4,ball5,ball6,ball7,ball8,OpenTime,state,HangBiaoShi"
const nativeWaBaoBetColumns = "id,siteid,bookid,years,peroid,userid,nickname,types,types_content,num,betTime,betMoney,GetMoney,state,attribute,HangBiaoShi"
const nativeWaBaoConfigColumns = "id,siteid,gameEn,gameCn,config,todayTimes,todayMoney,updateTime,addtime,HangBiaoShi"
const nativeWaBaoRankColumns = "id,siteid,gameEn,gameCn,userid,nickName,TimesTotal,rankTimes,moneyTotal,rankMoney,HangBiaoShi"

type nativeWaBaoScanner interface{ Scan(...any) error }

func nativeWaBaoCells(scanner nativeWaBaoScanner, n int) ([]sql.NullString, error) {
	cells := make([]sql.NullString, n)
	args := make([]any, n)
	for i := range cells {
		args[i] = &cells[i]
	}
	if err := scanner.Scan(args...); err != nil {
		return nil, err
	}
	return cells, nil
}

func nativeWaBaoInteger(value sql.NullString) (int64, error) {
	if !value.Valid || value.String == "" {
		return 0, nil
	}
	return legacy.ParseInt64(value.String)
}

func nativeWaBaoDate(value sql.NullString) (time.Time, error) {
	if !value.Valid || value.String == "" {
		return time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai()), nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05.999999999", time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, value.String, legacy.Shanghai()); err == nil {
			return t.In(legacy.Shanghai()), nil
		}
	}
	return time.Time{}, auth.ErrNativeWaBaoDependency
}

func nativeWaBaoDateArg(value time.Time) (string, error) {
	date, err := legacy.CLRBusinessDateTime(value, 0)
	if err != nil {
		return "", err
	}
	return bbsAddDateTime(date, false)
}

func nativeWaBaoInt32(values ...int64) error {
	for _, value := range values {
		if value < -2147483648 || value > 2147483647 {
			return legacy.ErrCLROverflow
		}
	}
	return nil
}

func nativeWaBaoIdentity(result sql.Result, command string) (int64, error) {
	id, err := result.LastInsertId()
	if err == nil {
		err = nativeWaBaoInt32(id)
	}
	if err != nil {
		return id, &auth.NativeWaBaoCommandFailure{Command: command, CommandCommitted: true, Cause: err}
	}
	return id, nil
}

func nativeWaBaoRound(scanner nativeWaBaoScanner) (auth.NativeWaBaoRound, error) {
	cells, err := nativeWaBaoCells(scanner, 15)
	if err != nil {
		return auth.NativeWaBaoRound{}, err
	}
	row := auth.NativeWaBaoRound{Year: cells[2].String}
	for i, target := range map[int]*int64{0: &row.ID, 1: &row.SiteID, 3: &row.Period, 13: &row.State, 14: &row.HangBiaoShi} {
		*target, err = nativeWaBaoInteger(cells[i])
		if err != nil {
			return row, err
		}
	}
	for i := range row.Balls {
		row.Balls[i] = cells[i+4].String
	}
	row.OpenTime, err = nativeWaBaoDate(cells[12])
	return row, err
}

func nativeWaBaoBet(scanner nativeWaBaoScanner) (auth.NativeWaBaoBet, error) {
	cells, err := nativeWaBaoCells(scanner, 16)
	if err != nil {
		return auth.NativeWaBaoBet{}, err
	}
	row := auth.NativeWaBaoBet{Year: cells[3].String, Nickname: cells[6].String, Content: cells[8].String}
	for i, target := range map[int]*int64{0: &row.ID, 1: &row.SiteID, 2: &row.BookID, 4: &row.Period, 5: &row.UserID, 7: &row.Type, 9: &row.Num, 11: &row.BetMoney, 12: &row.GetMoney, 13: &row.State, 14: &row.Attribute, 15: &row.HangBiaoShi} {
		*target, err = nativeWaBaoInteger(cells[i])
		if err != nil {
			return row, err
		}
	}
	row.BetTime, err = nativeWaBaoDate(cells[10])
	return row, err
}

func nativeWaBaoConfig(scanner nativeWaBaoScanner) (auth.NativeWaBaoConfig, error) {
	cells, err := nativeWaBaoCells(scanner, 10)
	if err != nil {
		return auth.NativeWaBaoConfig{}, err
	}
	row := auth.NativeWaBaoConfig{GameEN: cells[2].String, GameCN: cells[3].String, Config: cells[4].String}
	for i, target := range map[int]*int64{0: &row.ID, 1: &row.SiteID, 5: &row.TodayTimes, 6: &row.TodayMoney, 9: &row.HangBiaoShi} {
		*target, err = nativeWaBaoInteger(cells[i])
		if err != nil {
			return row, err
		}
	}
	row.UpdateTime, err = nativeWaBaoDate(cells[7])
	if err != nil {
		return row, err
	}
	row.AddTime, err = nativeWaBaoDate(cells[8])
	return row, err
}

func nativeWaBaoRank(scanner nativeWaBaoScanner) (auth.NativeWaBaoRank, error) {
	cells, err := nativeWaBaoCells(scanner, 11)
	if err != nil {
		return auth.NativeWaBaoRank{}, err
	}
	row := auth.NativeWaBaoRank{GameEN: cells[2].String, GameCN: cells[3].String, Nickname: cells[5].String}
	for i, target := range map[int]*int64{0: &row.ID, 1: &row.SiteID, 4: &row.UserID, 6: &row.TimesTotal, 7: &row.RankTimes, 8: &row.MoneyTotal, 9: &row.RankMoney, 10: &row.HangBiaoShi} {
		*target, err = nativeWaBaoInteger(cells[i])
		if err != nil {
			return row, err
		}
	}
	return row, nil
}

func (s NativeWaBaoRepository) conn(ctx context.Context) (*sql.Conn, error) {
	if s.DB == nil || ctx == nil {
		return nil, auth.ErrNativeWaBaoDependency
	}
	return s.DB.Conn(ctx)
}

func (s NativeWaBaoRepository) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return conn.ExecContext(ctx, query, args...)
}

func (s NativeWaBaoRepository) scalar(ctx context.Context, query string, args ...any) (int64, error) {
	conn, err := s.conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var cell sql.NullString
	if err = conn.QueryRowContext(ctx, query, args...).Scan(&cell); err != nil {
		return 0, err
	}
	return nativeWaBaoInteger(cell)
}

func (s NativeWaBaoRepository) count(ctx context.Context, query string, args ...any) (int64, error) {
	value, err := s.scalar(ctx, query, args...)
	if err == nil {
		err = nativeWaBaoInt32(value)
	}
	return value, err
}

func (s NativeWaBaoRepository) Config(ctx context.Context, site int64) (*auth.NativeWaBaoConfig, error) {
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	row, err := nativeWaBaoConfig(conn.QueryRowContext(ctx, "SELECT "+nativeWaBaoConfigColumns+" FROM `wap2_games_config` WHERE gameen='waBao' AND siteid=? LIMIT 1", site))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s NativeWaBaoRepository) AddConfig(ctx context.Context, row *auth.NativeWaBaoConfig) error {
	if row == nil {
		return auth.ErrNativeWaBaoDependency
	}
	if err := nativeWaBaoInt32(row.HangBiaoShi); err != nil {
		return err
	}
	update, err := nativeWaBaoDateArg(row.UpdateTime)
	if err != nil {
		return err
	}
	added, err := nativeWaBaoDateArg(row.AddTime)
	if err != nil {
		return err
	}
	result, err := s.exec(ctx, "INSERT INTO `wap2_games_config` (siteid,gameEn,gameCn,config,todayTimes,todayMoney,updateTime,addtime,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?)", row.SiteID, row.GameEN, row.GameCN, row.Config, row.TodayTimes, row.TodayMoney, update, added, row.HangBiaoShi)
	if err != nil {
		return err
	}
	row.ID, err = nativeWaBaoIdentity(result, "config insert")
	return err
}

func (s NativeWaBaoRepository) UpdateConfig(ctx context.Context, row auth.NativeWaBaoConfig) error {
	if err := nativeWaBaoInt32(row.HangBiaoShi); err != nil {
		return err
	}
	update, err := nativeWaBaoDateArg(row.UpdateTime)
	if err != nil {
		return err
	}
	added, err := nativeWaBaoDateArg(row.AddTime)
	if err != nil {
		return err
	}
	_, err = s.exec(ctx, "UPDATE `wap2_games_config` SET siteid=?,gameEn=?,gameCn=?,config=?,todayTimes=?,todayMoney=?,updateTime=?,addtime=?,HangBiaoShi=? WHERE id=?", row.SiteID, row.GameEN, row.GameCN, row.Config, row.TodayTimes, row.TodayMoney, update, added, row.HangBiaoShi, row.ID)
	return err
}

func (s NativeWaBaoRepository) LatestRound(ctx context.Context, site int64) (*auth.NativeWaBaoRound, error) {
	return s.round(ctx, "siteid=? ORDER BY id DESC", site)
}
func (s NativeWaBaoRepository) Round(ctx context.Context, site, id int64) (*auth.NativeWaBaoRound, error) {
	return s.round(ctx, "siteid=? AND id=?", site, id)
}
func (s NativeWaBaoRepository) round(ctx context.Context, where string, args ...any) (*auth.NativeWaBaoRound, error) {
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	row, err := nativeWaBaoRound(conn.QueryRowContext(ctx, "SELECT "+nativeWaBaoRoundColumns+" FROM `wap2_games_wabao` WHERE "+where+" LIMIT 1", args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s NativeWaBaoRepository) AddRound(ctx context.Context, row *auth.NativeWaBaoRound) error {
	if row == nil {
		return auth.ErrNativeWaBaoDependency
	}
	date, err := nativeWaBaoDateArg(row.OpenTime)
	if err != nil {
		return err
	}
	if err := nativeWaBaoInt32(row.State, row.HangBiaoShi); err != nil {
		return err
	}
	// Fresh original model ball fields are NULL, not an invented empty draw.
	result, err := s.exec(ctx, "INSERT INTO `wap2_games_wabao` (siteid,years,period,ball1,ball2,ball3,ball4,ball5,ball6,ball7,ball8,OpenTime,state,HangBiaoShi) VALUES (?,?,?,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,?,?,?)", row.SiteID, row.Year, row.Period, date, row.State, row.HangBiaoShi)
	if err != nil {
		return err
	}
	row.ID, err = nativeWaBaoIdentity(result, "round insert")
	return err
}

func (s NativeWaBaoRepository) UpdateRound(ctx context.Context, row auth.NativeWaBaoRound) error {
	if err := nativeWaBaoInt32(row.State, row.HangBiaoShi); err != nil {
		return err
	}
	date, err := nativeWaBaoDateArg(row.OpenTime)
	if err != nil {
		return err
	}
	args := []any{row.Year, row.Period}
	for _, ball := range row.Balls {
		args = append(args, ball)
	}
	args = append(args, date, row.State, row.HangBiaoShi, row.SiteID, row.ID)
	_, err = s.exec(ctx, "UPDATE `wap2_games_wabao` SET years=?,period=?,ball1=?,ball2=?,ball3=?,ball4=?,ball5=?,ball6=?,ball7=?,ball8=?,OpenTime=?,state=?,HangBiaoShi=? WHERE siteid=? AND id=?", args...)
	return err
}

func (s NativeWaBaoRepository) PassCount(ctx context.Context, site int64) (int64, error) {
	return s.scalar(ctx, "SELECT COUNT(id) FROM `wap2_games_wabao` WHERE siteid=? AND id>(SELECT id FROM `wap2_games_wabao` WHERE siteid=? AND ball8=? ORDER BY id DESC LIMIT 1)", site, site, "\u8c79")
}

func nativeWaBaoWhere(filter auth.NativeWaBaoFilter, round bool) (string, []any) {
	where := "siteid=?"
	args := []any{filter.SiteID}
	add := func(column string, value *int64) {
		if value != nil {
			where += " AND " + column + "=?"
			args = append(args, *value)
		}
	}
	if round {
		add("period", filter.Period)
		if filter.Year != "" {
			where += " AND years=?"
			args = append(args, filter.Year)
		}
		if filter.Opened {
			where += " AND state=2"
		}
	} else {
		add("bookid", filter.BookID)
		add("peroid", filter.Period)
		add("userid", filter.UserID)
		add("types", filter.Type)
		if filter.Year != "" {
			where += " AND years=?"
			args = append(args, filter.Year)
		}
		switch filter.State {
		case "0":
			where += " AND state=0"
		case "1":
			where += " AND state=1"
		case "2":
			where += " AND state=1 AND getmoney=0"
		case "3":
			where += " AND state=1 AND getmoney>0"
		case "4":
			where += " AND state=1 AND getmoney>0 AND attribute=0"
		case "5":
			where += " AND state=1 AND getmoney>0 AND attribute=1"
		}
		if filter.Redeemable {
			where += " AND state=1 AND getmoney>0 AND attribute=0"
		}
		if filter.Unsettled {
			where += " AND state=0"
		}
	}
	return where, args
}

func nativeWaBaoWindow(table, columns, where, order string, w auth.NativeWaBaoListWindow, tie bool) (string, []any, error) {
	if w.Size < 1 || w.Page < 0 || w.Total < 0 {
		return "", nil, auth.ErrNativeWaBaoDependency
	}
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
	forward, reverse := order+" DESC", order+" ASC"
	if tie {
		forward += ",HangBiaoShi ASC"
		reverse += ",HangBiaoShi DESC"
	}
	return "SELECT " + columns + " FROM (SELECT * FROM (SELECT " + columns + " FROM `" + table + "` WHERE " + where + " ORDER BY " + forward + " LIMIT ?) AS `_wabao_first` ORDER BY " + reverse + " LIMIT ?) AS `_wabao_last` ORDER BY " + forward, []any{first, last}, nil
}

func (s NativeWaBaoRepository) CountRounds(ctx context.Context, f auth.NativeWaBaoFilter) (int64, error) {
	where, args := nativeWaBaoWhere(f, true)
	return s.count(ctx, "SELECT COUNT(*) FROM `wap2_games_wabao` WHERE "+where, args...)
}
func (s NativeWaBaoRepository) CountBets(ctx context.Context, f auth.NativeWaBaoFilter) (int64, error) {
	where, args := nativeWaBaoWhere(f, false)
	return s.count(ctx, "SELECT COUNT(*) FROM `wap2_games_wabao_bet` WHERE "+where, args...)
}
func (s NativeWaBaoRepository) BetTotal(ctx context.Context, f auth.NativeWaBaoFilter) (int64, error) {
	where, args := nativeWaBaoWhere(f, false)
	return s.scalar(ctx, "SELECT SUM(betMoney*num) FROM `wap2_games_wabao_bet` WHERE "+where, args...)
}

func (s NativeWaBaoRepository) Rounds(ctx context.Context, f auth.NativeWaBaoFilter, w auth.NativeWaBaoListWindow) ([]auth.NativeWaBaoRound, error) {
	where, args := nativeWaBaoWhere(f, true)
	query, limits, err := nativeWaBaoWindow("wap2_games_wabao", nativeWaBaoRoundColumns, where, "id", w, true)
	if err != nil {
		return nil, err
	}
	args = append(args, limits...)
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []auth.NativeWaBaoRound
	for rows.Next() {
		row, err := nativeWaBaoRound(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

func (s NativeWaBaoRepository) Bets(ctx context.Context, f auth.NativeWaBaoFilter, w *auth.NativeWaBaoListWindow) ([]auth.NativeWaBaoBet, error) {
	where, args := nativeWaBaoWhere(f, false)
	query := "SELECT " + nativeWaBaoBetColumns + " FROM `wap2_games_wabao_bet` WHERE " + where
	if w != nil {
		q, limits, err := nativeWaBaoWindow("wap2_games_wabao_bet", nativeWaBaoBetColumns, where, "id", *w, true)
		if err != nil {
			return nil, err
		}
		query = q
		args = append(args, limits...)
	}
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []auth.NativeWaBaoBet
	for rows.Next() {
		row, err := nativeWaBaoBet(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

func (s NativeWaBaoRepository) Winners(ctx context.Context, f auth.NativeWaBaoFilter, w auth.NativeWaBaoListWindow) ([]auth.NativeWaBaoBet, error) {
	where := "siteid=?"
	args := []any{f.SiteID}
	if f.Type != nil {
		where += " AND types=?"
		args = append(args, *f.Type)
	}
	query, limits, err := nativeWaBaoWindow("wap2_games_wabao_win_view", "siteid,types,num,attribute,idname,nickname,HangBiaoShi", where, "attribute", w, true)
	if err != nil {
		return nil, err
	}
	args = append(args, limits...)
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []auth.NativeWaBaoBet
	for rows.Next() {
		cells, err := nativeWaBaoCells(rows, 7)
		if err != nil {
			return nil, err
		}
		row := auth.NativeWaBaoBet{IDName: cells[4].String, Nickname: cells[5].String}
		for i, target := range []*int64{&row.SiteID, &row.Type, &row.Num, &row.Attribute} {
			*target, err = nativeWaBaoInteger(cells[i])
			if err != nil {
				return nil, err
			}
		}
		row.HangBiaoShi, err = nativeWaBaoInteger(cells[6])
		if err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

func (s NativeWaBaoRepository) Statistics(ctx context.Context, f auth.NativeWaBaoFilter) (auth.NativeWaBaoStatistics, error) {
	where, args := nativeWaBaoWhere(f, false)
	query := "SELECT COUNT(DISTINCT userid),SUM(betMoney*num),SUM(num),COUNT(DISTINCT CASE WHEN state=1 AND getmoney>0 THEN userid END),SUM(CASE WHEN state=1 AND getmoney>0 THEN num END),SUM(CASE WHEN state=1 AND getmoney>0 THEN getmoney END) FROM `wap2_games_wabao_bet` WHERE " + where
	conn, err := s.conn(ctx)
	if err != nil {
		return auth.NativeWaBaoStatistics{}, err
	}
	defer conn.Close()
	cells, err := nativeWaBaoCells(conn.QueryRowContext(ctx, query, args...), 6)
	if err != nil {
		return auth.NativeWaBaoStatistics{}, err
	}
	var values [6]string
	for i, cell := range cells {
		values[i] = cell.String
		if values[i] == "" {
			values[i] = "0"
		}
	}
	return auth.NativeWaBaoStatistics{People: values[0], Money: values[1], Count: values[2], Winners: values[3], WinningCount: values[4], Prize: values[5]}, nil
}

func (s NativeWaBaoRepository) AddBet(ctx context.Context, row *auth.NativeWaBaoBet) error {
	if row == nil {
		return auth.ErrNativeWaBaoDependency
	}
	date, err := nativeWaBaoDateArg(row.BetTime)
	if err != nil {
		return err
	}
	if err := nativeWaBaoInt32(row.Type, row.State, row.Attribute, row.HangBiaoShi); err != nil {
		return err
	}
	result, err := s.exec(ctx, "INSERT INTO `wap2_games_wabao_bet` (siteid,bookid,years,peroid,userid,nickname,types,types_content,num,betTime,betMoney,GetMoney,state,attribute,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", row.SiteID, row.BookID, row.Year, row.Period, row.UserID, row.Nickname, row.Type, row.Content, row.Num, date, row.BetMoney, row.GetMoney, row.State, row.Attribute, row.HangBiaoShi)
	if err != nil {
		return err
	}
	row.ID, err = nativeWaBaoIdentity(result, "bet insert")
	return err
}

func (s NativeWaBaoRepository) UpdateBet(ctx context.Context, row auth.NativeWaBaoBet) error {
	if err := nativeWaBaoInt32(row.Type, row.State, row.Attribute, row.HangBiaoShi); err != nil {
		return err
	}
	date, err := nativeWaBaoDateArg(row.BetTime)
	if err != nil {
		return err
	}
	_, err = s.exec(ctx, "UPDATE `wap2_games_wabao_bet` SET bookid=?,years=?,peroid=?,userid=?,nickname=?,types=?,types_content=?,num=?,betTime=?,betMoney=?,GetMoney=?,state=?,attribute=?,HangBiaoShi=? WHERE siteid=? AND id=?", row.BookID, row.Year, row.Period, row.UserID, row.Nickname, row.Type, row.Content, row.Num, date, row.BetMoney, row.GetMoney, row.State, row.Attribute, row.HangBiaoShi, row.SiteID, row.ID)
	return err
}

func (s NativeWaBaoRepository) MarkRedeemed(ctx context.Context, id int64) error {
	_, err := s.exec(ctx, "UPDATE `wap2_games_wabao_bet` SET attribute=1 WHERE id=?", id)
	return err
}
func (s NativeWaBaoRepository) DebitMoney(ctx context.Context, site, user, money int64) error {
	_, err := s.exec(ctx, "UPDATE `user` SET money=money-? WHERE siteid=? AND userid=?", money, site, user)
	return err
}
func (s NativeWaBaoRepository) ChangeMoney(ctx context.Context, site, user, money int64) error {
	_, err := s.exec(ctx, "UPDATE `user` SET money=money+? WHERE siteid=? AND userid=?", money, site, user)
	return err
}

func (s NativeWaBaoRepository) Rank(ctx context.Context, site, user int64) (*auth.NativeWaBaoRank, error) {
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	row, err := nativeWaBaoRank(conn.QueryRowContext(ctx, "SELECT "+nativeWaBaoRankColumns+" FROM `wap2_games_rank` WHERE siteid=? AND gameen='waBao' AND userid=? LIMIT 1", site, user))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}
func (s NativeWaBaoRepository) AddRank(ctx context.Context, row *auth.NativeWaBaoRank) error {
	if row == nil {
		return auth.ErrNativeWaBaoDependency
	}
	if err := nativeWaBaoInt32(row.HangBiaoShi); err != nil {
		return err
	}
	result, err := s.exec(ctx, "INSERT INTO `wap2_games_rank` (siteid,gameEn,gameCn,userid,nickName,TimesTotal,rankTimes,moneyTotal,rankMoney,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?,?)", row.SiteID, row.GameEN, row.GameCN, row.UserID, row.Nickname, row.TimesTotal, row.RankTimes, row.MoneyTotal, row.RankMoney, row.HangBiaoShi)
	if err != nil {
		return err
	}
	row.ID, err = nativeWaBaoIdentity(result, "rank insert")
	return err
}
func (s NativeWaBaoRepository) UpdateRank(ctx context.Context, row auth.NativeWaBaoRank) error {
	if err := nativeWaBaoInt32(row.HangBiaoShi); err != nil {
		return err
	}
	_, err := s.exec(ctx, "UPDATE `wap2_games_rank` SET siteid=?,gameEn=?,gameCn=?,userid=?,nickName=?,TimesTotal=?,rankTimes=?,moneyTotal=?,rankMoney=?,HangBiaoShi=? WHERE id=?", row.SiteID, row.GameEN, row.GameCN, row.UserID, row.Nickname, row.TimesTotal, row.RankTimes, row.MoneyTotal, row.RankMoney, row.HangBiaoShi, row.ID)
	return err
}

func nativeWaBaoRankWhere(site int64, kind string) (string, []any) {
	where := "siteid=? AND gameen='waBao'"
	switch kind {
	case "0":
		where += " AND rankTimes>0"
	case "1":
		where += " AND rankMoney>0"
	case "2":
		where += " AND rankMoney<0"
	}
	return where, []any{site}
}
func (s NativeWaBaoRepository) CountRanks(ctx context.Context, site int64, kind string) (int64, error) {
	where, args := nativeWaBaoRankWhere(site, kind)
	return s.count(ctx, "SELECT COUNT(*) FROM `wap2_games_rank` WHERE "+where, args...)
}
func (s NativeWaBaoRepository) Ranks(ctx context.Context, site int64, kind string, w *auth.NativeWaBaoListWindow, top int) ([]auth.NativeWaBaoRank, error) {
	where, args := nativeWaBaoRankWhere(site, kind)
	query := "SELECT " + nativeWaBaoRankColumns + " FROM `wap2_games_rank` WHERE " + where
	if w != nil {
		order := "rankMoney"
		if kind == "0" {
			order = "rankTimes"
		}
		q, limits, err := nativeWaBaoWindow("wap2_games_rank", nativeWaBaoRankColumns, where, order, *w, true)
		if err != nil {
			return nil, err
		}
		query = q
		args = append(args, limits...)
	} else if top != 0 {
		if top < 0 {
			return nil, auth.ErrNativeWaBaoDependency
		}
		query += " LIMIT ?"
		args = append(args, top)
	}
	// The original rebate Top query has no ORDER BY. Do not sort its recipients.
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []auth.NativeWaBaoRank
	for rows.Next() {
		row, err := nativeWaBaoRank(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
}
