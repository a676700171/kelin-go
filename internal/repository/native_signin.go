package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeSigninRepository struct {
	Pool   NativeAdminDirectPool
	Schema NativeMemberRelationsSchema
}

var _ auth.NativeSigninStore = NativeSigninRepository{}

func (r NativeSigninRepository) guard(ctx context.Context, conn *sql.Conn, table, operation string) error {
	if !slices.Contains([]string{"wap_qiandao", "wap_qiandao_total", "wap_qiandao_config"}, table) {
		return (NativeMemberRelationsRepository{Pool: r.Pool, Schema: r.Schema}).guard(ctx, conn, table, operation)
	}
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != table || !signinMainDDLProven(table, ddl) {
		return auth.ErrNativeSignin
	}
	if operation == "" {
		return nil
	}
	if !slices.Contains([]string{"INSERT", "UPDATE", "DELETE"}, operation) {
		return auth.ErrNativeSignin
	}
	var packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset").Scan(&packet, &increment, &offset); err != nil {
		return err
	}
	if packet <= 4096 || increment != 1 || offset != 1 {
		return auth.ErrNativeSignin
	}
	if err := nativeRelationsPrivilege(ctx, conn, r.Pool.Binding.Schema, table, operation); err != nil {
		return err
	}
	var n int64
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", table).Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return auth.ErrNativeSignin
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)", table, table).Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return auth.ErrNativeSignin
	}
	return nil
}
func (r NativeSigninRepository) run(ctx context.Context, table, operation string, call func(context.Context, *sql.Conn) error) (err error) {
	if ctx == nil || call == nil {
		return auth.ErrNativeSignin
	}
	var conn *sql.Conn
	var cancel context.CancelFunc
	if operation == "" {
		conn, ctx, cancel, err = r.Pool.OpenRead(ctx)
	} else {
		conn, ctx, cancel, err = r.Pool.OpenCommand(ctx)
	}
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err = r.guard(ctx, conn, table, operation); err != nil {
		return err
	}
	return call(ctx, conn)
}

// Fixed SQL only. No generated legacy SQL, parser, procedure dispatcher or CLR
// invocation is on this production path.
func nativeSigninCells(ctx context.Context, conn *sql.Conn, query string, args ...any) (out [][]sql.NullString, err error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		row := make([]sql.NullString, len(cols))
		dest := make([]any, len(cols))
		for i := range row {
			dest[i] = &row[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return out, rows.Close()
}
func nativeSigninNumber(x sql.NullString) (int64, error) {
	if !x.Valid {
		return 0, nil
	}
	return strconv.ParseInt(x.String, 10, 64)
}
func nativeSigninText(x sql.NullString) legacy.Text {
	if !x.Valid {
		return nil
	}
	return legacy.TextFromString(x.String)
}
func nativeSigninTime(x sql.NullString) (time.Time, error) {
	if !x.Valid {
		return time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai()), nil
	}
	return time.ParseInLocation("2006-01-02 15:04:05.999999", x.String, legacy.Shanghai())
}
func nativeSigninClock(t time.Time) string {
	return t.In(legacy.Shanghai()).Truncate(time.Second).Format("2006-01-02 15:04:05")
}
func nativeSigninValue(v any) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	switch x := v.(type) {
	case legacy.Text:
		if x == nil {
			return sql.NullString{}
		}
		return sql.NullString{String: x.String(), Valid: true}
	case string:
		return sql.NullString{String: x, Valid: true}
	case int64:
		return sql.NullString{String: strconv.FormatInt(x, 10), Valid: true}
	}
	return sql.NullString{}
}

const nativeSigninConfigSelect = "SELECT `ID`,`coin`,`experience`,`face`,`SigninCap`,`SigninFloor`,`CoinIncrease`,`ExperienceIncrease`,`NewSigninTop`,`StarSigninTop`,`FirstSigninCoin`,`FirstSigninExperience`,`ALLFirstSigninCoin`,`ALLFirstSigninExperience`,`ALLCoinIncrease`,`Sitename`,`Greetings`,`siteid`,`DLLKEY` FROM `wap_qiandao_config`"

func nativeSigninConfig(row []sql.NullString) (out auth.WAPSigninConfigModel, err error) {
	if len(row) != 19 {
		return out, auth.ErrNativeSignin
	}
	targets := map[int]*int64{0: &out.ID, 1: &out.Coin, 2: &out.Experience, 4: &out.SigninCap, 5: &out.SigninFloor, 8: &out.NewSigninTop, 9: &out.StarSigninTop, 10: &out.FirstSigninCoin, 11: &out.FirstSigninExperience, 12: &out.ALLFirstSigninCoin, 13: &out.ALLFirstSigninExperience, 14: &out.ALLCoinIncrease, 17: &out.SiteID}
	for i, dest := range targets {
		*dest, err = nativeSigninNumber(row[i])
		if err != nil {
			return out, err
		}
	}
	out.Face = nativeSigninText(row[3])
	out.CoinIncrease = nativeSigninText(row[6])
	out.ExperienceIncrease = nativeSigninText(row[7])
	out.SiteName = nativeSigninText(row[15])
	out.Greetings = nativeSigninText(row[16])
	out.DLLKEY = nativeSigninText(row[18])
	return
}
func (r NativeSigninRepository) Config(ctx context.Context, site int64) (out *auth.WAPSigninConfigModel, err error) {
	err = r.run(ctx, "wap_qiandao_config", "", func(ctx context.Context, c *sql.Conn) error {
		rows, e := nativeSigninCells(ctx, c, nativeSigninConfigSelect+" WHERE `siteid`=?", site)
		if e != nil {
			return e
		}
		if len(rows) == 0 {
			return nil
		}
		m, e := nativeSigninConfig(rows[0])
		out = &m
		return e
	})
	return
}
func (r NativeSigninRepository) CreateConfig(ctx context.Context, m auth.WAPSigninConfigModel) (auth.NativeSigninReceipt, error) {
	query := "INSERT INTO `wap_qiandao_config` (`coin`,`experience`,`face`,`SigninCap`,`SigninFloor`,`CoinIncrease`,`ExperienceIncrease`,`NewSigninTop`,`StarSigninTop`,`FirstSigninCoin`,`FirstSigninExperience`,`ALLFirstSigninCoin`,`ALLFirstSigninExperience`,`ALLCoinIncrease`,`Greetings`,`Sitename`,`siteid`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
	args := []any{m.Coin, m.Experience, m.Face.String(), m.SigninCap, m.SigninFloor, m.CoinIncrease.String(), m.ExperienceIncrease.String(), m.NewSigninTop, m.StarSigninTop, m.FirstSigninCoin, m.FirstSigninExperience, m.ALLFirstSigninCoin, m.ALLFirstSigninExperience, m.ALLCoinIncrease, m.Greetings.String(), m.SiteName.String(), m.SiteID}
	return r.insert(ctx, "wap_qiandao_config", "default-config", query, args, "SELECT `coin`,`experience`,`face`,`SigninCap`,`SigninFloor`,`CoinIncrease`,`ExperienceIncrease`,`NewSigninTop`,`StarSigninTop`,`FirstSigninCoin`,`FirstSigninExperience`,`ALLFirstSigninCoin`,`ALLFirstSigninExperience`,`ALLCoinIncrease`,`Greetings`,`Sitename`,`siteid` FROM `wap_qiandao_config` WHERE `ID`=?", args)
}
func (r NativeSigninRepository) Records(ctx context.Context, site int64, mode string, size, offset int64) (out []auth.NativeSigninRow, err error) {
	if site <= 0 || offset < 0 {
		return nil, auth.ErrNativeSignin
	}
	table, query := "wap_qiandao", "SELECT `ID`,`userid`,`siteid`,`content`,CAST(`date` AS CHAR) FROM `wap_qiandao` WHERE `siteid`=?"
	switch mode {
	case "latest":
		query += " ORDER BY `ID` DESC"
	case "today":
		query += " AND DATE(`date`)=CURRENT_DATE() ORDER BY `ID` ASC"
	case "hot":
		table = "wap_qiandao_total"
		query = "SELECT `ID`,`userid`,`siteid`,`Total`,CAST(`LastSigninTime` AS CHAR) FROM `wap_qiandao_total` WHERE `siteid`=? ORDER BY `Total` DESC"
	default:
		return nil, auth.ErrNativeSignin
	}
	args := []any{site}
	if size > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, size, offset)
	}
	err = r.run(ctx, table, "", func(ctx context.Context, c *sql.Conn) error {
		rows, e := nativeSigninCells(ctx, c, query, args...)
		if e != nil {
			return e
		}
		for _, row := range rows {
			m := auth.NativeSigninRow{}
			m.ID, e = nativeSigninNumber(row[0])
			if e != nil {
				return e
			}
			m.UserID, e = nativeSigninNumber(row[1])
			if e != nil {
				return e
			}
			m.SiteID, e = nativeSigninNumber(row[2])
			if e != nil {
				return e
			}
			m.Date, e = nativeSigninTime(row[4])
			if e != nil {
				return e
			}
			if mode == "hot" {
				m.Total, e = nativeSigninNumber(row[3])
				if e != nil {
					return e
				}
			} else {
				m.Content = nativeSigninText(row[3])
			}
			out = append(out, m)
		}
		return nil
	})
	return
}
func (r NativeSigninRepository) Count(ctx context.Context, site int64, hot bool) (n int64, err error) {
	table := "wap_qiandao"
	if hot {
		table = "wap_qiandao_total"
	}
	err = r.run(ctx, table, "", func(ctx context.Context, c *sql.Conn) error {
		e := c.QueryRowContext(ctx, "SELECT COUNT(`ID`) FROM `"+table+"` WHERE `siteid`=?", site).Scan(&n)
		if e == nil && (n < 0 || n > math.MaxInt32) {
			return legacy.ErrCLROverflow
		}
		return e
	})
	return
}
func (r NativeSigninRepository) CountUser(ctx context.Context, user int64) (n int64, err error) {
	err = r.run(ctx, "wap_qiandao", "", func(ctx context.Context, c *sql.Conn) error {
		e := c.QueryRowContext(ctx, "SELECT COUNT(`ID`) FROM `wap_qiandao` WHERE `userid`=?", user).Scan(&n)
		if e == nil && (n < 0 || n > math.MaxInt32) {
			return legacy.ErrCLROverflow
		}
		return e
	})
	return
}
func (r NativeSigninRepository) Total(ctx context.Context, user int64) (out *auth.NativeSigninTotal, err error) {
	err = r.run(ctx, "wap_qiandao_total", "", func(ctx context.Context, c *sql.Conn) error {
		rows, e := nativeSigninCells(ctx, c, "SELECT `Total`,CAST(`LastSigninTime` AS CHAR) FROM `wap_qiandao_total` WHERE `userid`=? LIMIT 1", user)
		if e != nil || len(rows) == 0 {
			return e
		}
		m := auth.NativeSigninTotal{}
		m.Total, e = nativeSigninNumber(rows[0][0])
		if e != nil {
			return e
		}
		m.Last, e = nativeSigninTime(rows[0][1])
		out = &m
		return e
	})
	return
}
func (r NativeSigninRepository) PageRecords(ctx context.Context, site int64, hot bool, size, page, total int64) (out []auth.NativeSigninRow, err error) {
	for _, n := range []int64{size, page, total} {
		if n < math.MinInt32 || n > math.MaxInt32 {
			return nil, legacy.ErrCLROverflow
		}
	}
	first, last, e := bbsListPageWindow(int32(total), int32(size), int32(page))
	if e != nil {
		return nil, e
	}
	table, order, projection := "wap_qiandao", "ID", "`ID`,`userid`,`siteid`,`content`,CAST(`date` AS CHAR) AS `native_date`"
	if hot {
		table = "wap_qiandao_total"
		order = "Total"
		projection = "`ID`,`userid`,`siteid`,`Total`,CAST(`LastSigninTime` AS CHAR) AS `native_date`"
	}
	query := "SELECT * FROM (SELECT * FROM (SELECT " + projection + " FROM `" + table + "` WHERE `siteid`=? ORDER BY `" + order + "` DESC LIMIT ?) AS `_native_signin_first` ORDER BY `" + order + "` ASC LIMIT ?) AS `_native_signin_last` ORDER BY `" + order + "` DESC"
	err = r.run(ctx, table, "", func(ctx context.Context, c *sql.Conn) error {
		rows, e := nativeSigninCells(ctx, c, query, site, first, last)
		if e != nil {
			return e
		}
		for _, row := range rows {
			m := auth.NativeSigninRow{}
			for i, p := range []*int64{&m.ID, &m.UserID, &m.SiteID} {
				*p, e = nativeSigninNumber(row[i])
				if e != nil {
					return e
				}
			}
			m.Date, e = nativeSigninTime(row[4])
			if e != nil {
				return e
			}
			if hot {
				m.Total, e = nativeSigninNumber(row[3])
				if e != nil {
					return e
				}
			} else {
				m.Content = nativeSigninText(row[3])
			}
			out = append(out, m)
		}
		return nil
	})
	return
}
func (r NativeSigninRepository) User(ctx context.Context, user int64) (out *auth.WAPSigninUserModel, err error) {
	err = r.run(ctx, "user", "", func(ctx context.Context, c *sql.Conn) error {
		rows, e := nativeSigninCells(ctx, c, "SELECT `nickname`,`password`,`moneyname` FROM `user` WHERE `userid`=? LIMIT 1", user)
		if e != nil || len(rows) == 0 {
			return e
		}
		out = &auth.WAPSigninUserModel{UserID: user, Nickname: nativeSigninText(rows[0][0]), Password: nativeSigninText(rows[0][1]), MoneyName: nativeSigninText(rows[0][2])}
		return nil
	})
	return
}
func (r NativeSigninRepository) single(ctx context.Context, where string, args ...any) (out *auth.NativeSigninRow, err error) {
	err = r.run(ctx, "wap_qiandao", "", func(ctx context.Context, c *sql.Conn) error {
		rows, e := nativeSigninCells(ctx, c, "SELECT `ID`,`userid`,`siteid`,`content`,CAST(`date` AS CHAR) FROM `wap_qiandao` WHERE "+where, args...)
		if e != nil || len(rows) == 0 {
			return e
		}
		m := auth.NativeSigninRow{}
		for i, p := range []*int64{&m.ID, &m.UserID, &m.SiteID} {
			*p, e = nativeSigninNumber(rows[0][i])
			if e != nil {
				return e
			}
		}
		m.Content = nativeSigninText(rows[0][3])
		m.Date, e = nativeSigninTime(rows[0][4])
		out = &m
		return e
	})
	return
}
func (r NativeSigninRepository) Today(ctx context.Context, user int64, now time.Time) (*auth.NativeSigninRow, error) {
	return r.single(ctx, "`userid`=? AND DATE(`date`)=? LIMIT 1", user, now.In(legacy.Shanghai()).Format("2006-01-02"))
}
func (r NativeSigninRepository) DayStar(ctx context.Context, site int64, now time.Time) (*auth.NativeSigninRow, error) {
	return r.single(ctx, "`siteid`=? AND DATE(`date`)=? ORDER BY `ID` ASC LIMIT 1", site, now.In(legacy.Shanghai()).Format("2006-01-02"))
}

func (r NativeSigninRepository) insert(ctx context.Context, table, operation, query string, args []any, read string, expected []any) (receipt auth.NativeSigninReceipt, err error) {
	receipt.Operation = operation
	// Original MainBLL literals are non-N SQL strings. Retain their CP936
	// transport domain without retaining the SQL-string concatenation layer.
	args = slices.Clone(args)
	expected = slices.Clone(expected)
	for i, arg := range args {
		if text, ok := arg.(string); ok {
			converted, e := legacy.SQLVarCharCP936(legacy.TextFromString(text))
			if e != nil {
				return receipt, e
			}
			args[i] = converted.String()
			if i < len(expected) {
				expected[i] = converted.String()
			}
		}
	}
	err = r.run(ctx, table, "INSERT", func(ctx context.Context, c *sql.Conn) error {
		receipt.Attempted = true
		result, e := c.ExecContext(ctx, query, args...)
		if e != nil {
			return e
		}
		receipt.Committed = true
		receipt.RecordID, e = result.LastInsertId()
		if e != nil {
			return e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 || receipt.RecordID <= 0 {
			return auth.ErrNativeSignin
		}
		rows, e := nativeSigninCells(ctx, c, read, receipt.RecordID)
		if e != nil {
			return e
		}
		want := make([]sql.NullString, len(expected))
		for i := range expected {
			want[i] = nativeSigninValue(expected[i])
		}
		if len(rows) != 1 || !reflect.DeepEqual(rows[0], want) {
			return auth.ErrNativeSignin
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return
}

// Read all original matched rows on the command lease before mutation, then
// compare every target cell after commit. NULL arithmetic stays NULL.
func (r NativeSigninRepository) mutate(ctx context.Context, table, operation, read, query string, args, readArgs []any, transform func([]sql.NullString) ([]sql.NullString, error)) (receipt auth.NativeSigninReceipt, err error) {
	receipt.Operation = operation
	err = r.run(ctx, table, "UPDATE", func(ctx context.Context, c *sql.Conn) error {
		before, e := nativeSigninCells(ctx, c, read, readArgs...)
		if e != nil {
			return e
		}
		want := make([][]sql.NullString, len(before))
		for i, row := range before {
			want[i], e = transform(slices.Clone(row))
			if e != nil {
				return e
			}
		}
		receipt.Attempted = true
		res, e := c.ExecContext(ctx, query, args...)
		if e != nil {
			return e
		}
		receipt.Committed = true
		n, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if n != int64(len(before)) {
			return auth.ErrNativeSignin
		}
		after, e := nativeSigninCells(ctx, c, read, readArgs...)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(after, want) && !(len(after) == 0 && len(want) == 0) {
			return auth.ErrNativeSignin
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return
}
func nativeSigninIncrement(row []sql.NullString, index int, delta int64) error {
	if !row[index].Valid {
		return nil
	}
	n, e := nativeSigninNumber(row[index])
	if e != nil {
		return e
	}
	sum := n + delta
	if delta > 0 && sum < n || delta < 0 && sum > n {
		return auth.ErrNativeSignin
	}
	row[index] = nativeSigninValue(sum)
	return nil
}
func (r NativeSigninRepository) InsertSignin(ctx context.Context, site, user int64, content legacy.Text, now time.Time) (auth.NativeSigninReceipt, error) {
	args := []any{user, content.String(), nativeSigninClock(now), site}
	return r.insert(ctx, "wap_qiandao", "Signin", "INSERT INTO `wap_qiandao` (`userid`,`content`,`date`,`siteid`) VALUES (?,?,?,?)", args, "SELECT `userid`,`content`,DATE_FORMAT(`date`,'%Y-%m-%d %H:%i:%s'),`siteid` FROM `wap_qiandao` WHERE `ID`=?", args)
}
func (r NativeSigninRepository) SaveMedal(ctx context.Context, user int64, medal legacy.Text) (auth.NativeSigninReceipt, error) {
	medal, e := legacy.SQLVarCharCP936(medal)
	if e != nil {
		return auth.NativeSigninReceipt{}, e
	}
	return r.mutate(ctx, "user", "medal", "SELECT `siteid`,`moneyname` FROM `user` WHERE `userid`=? ORDER BY `siteid`", "UPDATE `user` SET `moneyname`=? WHERE `userid`=?", []any{medal.String(), user}, []any{user}, func(row []sql.NullString) ([]sql.NullString, error) {
		row[1] = nativeSigninValue(medal)
		return row, nil
	})
}
func (r NativeSigninRepository) MedalMessage(ctx context.Context, site, user int64) (auth.NativeSigninReceipt, error) {
	args := []any{site, site, "\u7cfb\u7edf\u6d88\u606f", "\u4eca\u5929\u7b7e\u5230\u60a8\u4eba\u54c1\u7206\u53d1\u5566\uff01", "\u606d\u559c\uff01\u60a8\u662f\u4eca\u5929\u7b2c\u4e00\u4e2a\u7b7e\u5230\u7684\uff0c\u8d60\u9001\u60a8\u4e00\u679a\u591c\u732b\u52cb\u7ae0\uff01", user, int64(0)}
	return r.insert(ctx, "wap_message", "medal-message", "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`) VALUES (?,?,?,?,?,?,?)", args, "SELECT `siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem` FROM `wap_message` WHERE `id`=?", args)
}
func (r NativeSigninRepository) ResetTotal(ctx context.Context, site, user int64, now time.Time) (auth.NativeSigninReceipt, error) {
	clock := nativeSigninClock(now)
	return r.mutate(ctx, "wap_qiandao_total", "streak-reset", "SELECT `ID`,`Total`,DATE_FORMAT(`LastSigninTime`,'%Y-%m-%d %H:%i:%s') FROM `wap_qiandao_total` WHERE `siteid`=? AND `userid`=? ORDER BY `ID`", "UPDATE `wap_qiandao_total` SET `Total`=0,`LastSigninTime`=? WHERE `siteid`=? AND `userid`=?", []any{clock, site, user}, []any{site, user}, func(row []sql.NullString) ([]sql.NullString, error) {
		row[1] = nativeSigninValue(int64(0))
		row[2] = nativeSigninValue(clock)
		return row, nil
	})
}
func (r NativeSigninRepository) IncrementTotal(ctx context.Context, site, user int64, fresh bool, now time.Time) (auth.NativeSigninReceipt, error) {
	clock := nativeSigninClock(now)
	if fresh {
		args := []any{user, int64(1), clock, site}
		return r.insert(ctx, "wap_qiandao_total", "streak-insert", "INSERT INTO `wap_qiandao_total` (`userid`,`Total`,`LastSigninTime`,`siteid`) VALUES (?,?,?,?)", args, "SELECT `userid`,`Total`,DATE_FORMAT(`LastSigninTime`,'%Y-%m-%d %H:%i:%s'),`siteid` FROM `wap_qiandao_total` WHERE `ID`=?", args)
	}
	return r.mutate(ctx, "wap_qiandao_total", "streak-increment", "SELECT `ID`,`Total`,DATE_FORMAT(`LastSigninTime`,'%Y-%m-%d %H:%i:%s') FROM `wap_qiandao_total` WHERE `userid`=? ORDER BY `ID`", "UPDATE `wap_qiandao_total` SET `Total`=`Total`+1,`LastSigninTime`=? WHERE `userid`=?", []any{clock, user}, []any{user}, func(row []sql.NullString) ([]sql.NullString, error) {
		e := nativeSigninIncrement(row, 1, 1)
		row[2] = nativeSigninValue(clock)
		return row, e
	})
}
func (r NativeSigninRepository) Reward(ctx context.Context, user, coin, exp int64) (auth.NativeSigninReceipt, error) {
	if user <= 0 {
		return auth.NativeSigninReceipt{}, auth.ErrNativeSignin
	}
	return r.mutate(ctx, "user", "reward", "SELECT `siteid`,`money`,`expR` FROM `user` WHERE `userid`=? ORDER BY `siteid`", "UPDATE `user` SET `money`=`money`+?,`expR`=`expR`+? WHERE `userid`=?", []any{coin, exp, user}, []any{user}, func(row []sql.NullString) ([]sql.NullString, error) {
		e := nativeSigninIncrement(row, 1, coin)
		if e != nil {
			return row, e
		}
		return row, nativeSigninIncrement(row, 2, exp)
	})
}
func (r NativeSigninRepository) BankLog(ctx context.Context, site, user int64, action, money, nickname, remark, ip legacy.Text) (receipt auth.NativeSigninReceipt, err error) {
	receipt.Operation = "banklog"
	action = action[:min(len(action), 10)]
	remark = remark[:min(len(remark), 200)]
	err = r.run(ctx, "wap_banklog", "INSERT", func(ctx context.Context, c *sql.Conn) error {
		if e := r.guard(ctx, c, "user", ""); e != nil {
			return e
		}
		balance, e := nativeSigninCells(ctx, c, "SELECT `money` FROM `user` WHERE `userid`=? AND `siteid`=?", user, site)
		if e != nil {
			return e
		}
		if len(balance) != 1 {
			return auth.ErrNativeSignin
		}
		actionArg := referenceUserInfoParameterText(action, 20)
		moneyArg := referenceUserInfoParameterText(money, 50)
		nicknameArg := referenceUserInfoParameterText(nickname, 100)
		remarkArg := referenceUserInfoParameterText(remark, 400)
		ipArg := referenceUserInfoParameterText(ip, 80)
		args := []any{site, user, actionArg, moneyArg, user, nicknameArg, remarkArg, ipArg, user, site}
		receipt.Attempted = true
		res, e := c.ExecContext(ctx, nativeBankLogInsertSQL, args...)
		if e != nil {
			return e
		}
		receipt.Committed = true
		receipt.RecordID, e = res.LastInsertId()
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 || receipt.RecordID <= 0 {
			return auth.ErrNativeSignin
		}
		rows, e := nativeSigninCells(ctx, c, "SELECT `siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip` FROM `wap_banklog` WHERE `id`=?", receipt.RecordID)
		if e != nil {
			return e
		}
		expected := []sql.NullString{nativeSigninValue(site), nativeSigninValue(user), nativeSigninValue(actionArg), nativeSigninValue(moneyArg), balance[0][0], nativeSigninValue(user), nativeSigninValue(nicknameArg), nativeSigninValue(remarkArg), nativeSigninValue(ipArg)}
		if len(rows) != 1 || !reflect.DeepEqual(rows[0], expected) {
			return auth.ErrNativeSignin
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return
}
func (r NativeSigninRepository) Delete(ctx context.Context, site, id int64) (receipt auth.NativeSigninReceipt, err error) {
	receipt.Operation = "del"
	receipt.RecordID = id
	err = r.run(ctx, "wap_qiandao", "DELETE", func(ctx context.Context, c *sql.Conn) error {
		var before, after int64
		if e := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_qiandao` WHERE `siteid`=? AND `ID`=?", site, id).Scan(&before); e != nil {
			return e
		}
		receipt.Attempted = true
		res, e := c.ExecContext(ctx, "DELETE FROM `wap_qiandao` WHERE `siteid`=? AND `ID`=?", site, id)
		if e != nil {
			return e
		}
		receipt.Committed = true
		n, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if n != before {
			return auth.ErrNativeSignin
		}
		if e = c.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_qiandao` WHERE `siteid`=? AND `ID`=?", site, id).Scan(&after); e != nil {
			return e
		}
		if after != 0 {
			return auth.ErrNativeSignin
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return
}

func (r NativeSigninRepository) UpdateConfig(ctx context.Context, site int64, kind string, m auth.WAPSigninConfigModel) (auth.NativeSigninReceipt, error) {
	var names []string
	var args []any
	switch kind {
	case "InfoSet":
		names = []string{"Sitename", "face", "Greetings", "DLLKEY"}
		args = []any{m.SiteName.String(), m.Face.String(), m.Greetings.String(), m.DLLKEY.String()}
	case "CoinSet":
		names = []string{"coin", "experience", "CoinIncrease", "ExperienceIncrease", "ALLCoinIncrease", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience"}
		args = []any{m.Coin, m.Experience, m.CoinIncrease.String(), m.ExperienceIncrease.String(), m.ALLCoinIncrease, m.FirstSigninCoin, m.FirstSigninExperience, m.ALLFirstSigninCoin, m.ALLFirstSigninExperience}
	case "OtherSet":
		names = []string{"SigninCap", "SigninFloor", "NewSigninTop", "StarSigninTop"}
		args = []any{m.SigninCap, m.SigninFloor, m.NewSigninTop, m.StarSigninTop}
	default:
		return auth.NativeSigninReceipt{}, auth.ErrNativeSignin
	}
	selectNames := []string{"`ID`"}
	assign := make([]string, len(names))
	for i, name := range names {
		selectNames = append(selectNames, "`"+name+"`")
		assign[i] = "`" + name + "`=?"
	}
	for i, arg := range args {
		if text, ok := arg.(string); ok {
			converted, e := legacy.SQLVarCharCP936(legacy.TextFromString(text))
			if e != nil {
				return auth.NativeSigninReceipt{}, e
			}
			args[i] = converted.String()
		}
	}
	expected := slices.Clone(args)
	query := "UPDATE `wap_qiandao_config` SET " + strings.Join(assign, ",") + " WHERE `siteid`=?"
	args = append(args, site)
	return r.mutate(ctx, "wap_qiandao_config", kind, "SELECT "+strings.Join(selectNames, ",")+" FROM `wap_qiandao_config` WHERE `siteid`=? ORDER BY `ID`", query, args, []any{site}, func(row []sql.NullString) ([]sql.NullString, error) {
		for i, value := range expected {
			row[i+1] = nativeSigninValue(value)
		}
		return row, nil
	})
}
