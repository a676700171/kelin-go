package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberOnlineVisitUnavailable = errors.New("native member online Visit storage unavailable")
var ErrNativeMemberOnlineVisitUnconfirmed = errors.New("native member online Visit write unconfirmed or scope changed")

type NativeMemberOnlineVisitBinding struct{ ServerUUID, Schema, Actor string }

type NativeMemberOnlineVisitInput struct {
	SiteID, UserID, ClassID                                 int64
	IP, Owner, Nickname, Action, LevelRegular, CloseLogInfo legacy.Text
}

type NativeMemberOnlineVisitReceipt struct {
	Stage                string
	Attempted, Confirmed bool
	Affected             int64
}

type NativeMemberOnlineVisitResult struct {
	Online         bool
	Receipts       []NativeMemberOnlineVisitReceipt
	FailureStage   string
	RetryForbidden bool
}

type NativeMemberOnlineVisitError struct {
	Stage          string
	RetryForbidden bool
	Cause          error
}

func (e *NativeMemberOnlineVisitError) Error() string {
	return "native member online Visit failed at " + e.Stage
}
func (e *NativeMemberOnlineVisitError) Unwrap() error { return e.Cause }

type NativeMemberOnlineVisitRepository struct {
	DB      *sql.DB
	Timeout time.Duration
	Binding NativeMemberOnlineVisitBinding
}

const nativeMemberOnlineBindingSQL = "SELECT @@server_uuid,DATABASE(),CURRENT_USER(),@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,@@session.time_zone,CURRENT_ROLE(),@@session.sql_mode"
const nativeMemberOnlineForeignKeySQL = "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME IN ('user','fcount','wap_log')) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME IN ('user','fcount','wap_log'))"
const nativeMemberOnlineColumns = "fid,fyear,fmonth,fweek,fday,fhour,fip,fwindows,fsystem,furl,DATE_FORMAT(ftime,'%Y-%m-%d %H:%i:%s') AS ftime,fweeknum,fuserid,fuser,userid,nickname,classid,classname,SubMoneyFlag,HangBiaoShi"
const nativeMemberOnlineReadSQL = "SELECT " + nativeMemberOnlineColumns + " FROM `fcount` WHERE `fuserid`=? AND `userid`=? ORDER BY `fid`"
const nativeMemberOnlineUpdateSQL = "UPDATE `fcount` SET `userid`=?,`nickname`=?,`classid`=?,`classname`=?,`ftime`=? WHERE `fid`=? AND `fuserid`=? AND `userid`=? AND BINARY `fip`=BINARY ?"
const nativeMemberOnlineInsertSQL = "INSERT INTO `fcount` (`fuser`,`fip`,`userid`,`nickname`,`classname`,`fuserid`,`classid`) VALUES (?,?,?,?,?,?,?)"
const nativeMemberOnlineClockSQL = "SELECT DATE_FORMAT(CURRENT_TIMESTAMP,'%Y-%m-%d %H:%i:%s')"
const nativeMemberOnlineUserSQL = "SELECT `userid`,`siteid`,DATE_FORMAT(`LastLoginTime`,'%Y-%m-%d %H:%i:%s') AS `last_login`,`LoginTimes` AS `login_times`,`expR` AS `experience`,`LastLoginIP` AS `last_ip`,TIMESTAMPDIFF(MINUTE,DATE_FORMAT(`LastLoginTime`,'%Y-%m-%d %H:%i:00'),DATE_FORMAT(CURRENT_TIMESTAMP,'%Y-%m-%d %H:%i:00')) AS `minutes` FROM `user` WHERE `userid`=?"
const nativeMemberOnlineRewardSQL = "UPDATE `user` SET `LastLoginTime`=?,`LoginTimes`=`LoginTimes`+?,`expR`=`expR`+? WHERE `userid`=? AND `siteid`=? AND `LoginTimes` <=> ? AND `expR` <=> ? AND BINARY `LastLoginTime` <=> BINARY ?"
const nativeMemberOnlineNewUserSQL = "UPDATE `user` SET `LastLoginIP`=?,`LoginTimes`=`LoginTimes`+100,`LastLoginTime`=? WHERE `userid`=? AND `siteid`=? AND `LoginTimes` <=> ? AND `expR` <=> ? AND BINARY `LastLoginTime` <=> BINARY ?"
const nativeMemberOnlineLogSQL = "INSERT INTO `wap_log` (`siteid`,`oper_userid`,`oper_nickname`,`oper_type`,`log_info`,`oper_ip`,`oper_time`) VALUES (?,?,?,1,?,?,?)"
const nativeMemberOnlineLogReadSQL = "SELECT `id`,`siteid`,`oper_userid`,`oper_nickname`,`oper_type`,`log_info`,`oper_ip`,DATE_FORMAT(`oper_time`,'%Y-%m-%d %H:%i:%s') AS `oper_time`,`HangBiaoShi` FROM `wap_log` WHERE `id`=?"

func nativeMemberOnlineText(value legacy.Text, limit int) (string, error) {
	if value == nil || limit > 0 && len(value) > limit {
		return "", ErrNativeMemberOnlineVisitUnavailable
	}
	for n := 0; n < len(value); n++ {
		if value[n] >= 0xd800 && value[n] <= 0xdbff {
			if n+1 == len(value) || value[n+1] < 0xdc00 || value[n+1] > 0xdfff {
				return "", ErrNativeMemberOnlineVisitUnavailable
			}
			n++
		} else if value[n] >= 0xdc00 && value[n] <= 0xdfff {
			return "", ErrNativeMemberOnlineVisitUnavailable
		}
	}
	return string(utf16.Decode(value)), nil
}

func (r NativeMemberOnlineVisitRepository) guard(ctx context.Context, conn *sql.Conn) error {
	var server, catalog, actor, client, connection, results, zone, roles, mode string
	var auto int
	if err := conn.QueryRowContext(ctx, nativeMemberOnlineBindingSQL).Scan(&server, &catalog, &actor, &auto, &client, &connection, &results, &zone, &roles, &mode); err != nil {
		return err
	}
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if server != r.Binding.ServerUUID || catalog != r.Binding.Schema || actor != r.Binding.Actor || auto != 1 ||
		client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || roles != "NONE" || !strict {
		return ErrNativeMemberOnlineVisitUnavailable
	}
	for _, table := range []string{"user", "fcount"} {
		if err := guardWAPWriteTableMetadata(ctx, conn, table, func(ddl string) bool { return onlineVisitDDLProven(table, ddl) }, catalog); err != nil {
			return err
		}
	}
	var unique, foreign int64
	if err := conn.QueryRowContext(ctx, nativeLogoutUniqueUserSQL).Scan(&unique); err != nil {
		return err
	}
	if unique != 1 {
		return ErrNativeMemberOnlineVisitUnavailable
	}
	if err := conn.QueryRowContext(ctx, nativeMemberOnlineForeignKeySQL).Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return ErrNativeMemberOnlineVisitUnavailable
	}
	return nil
}

type nativeMemberOnlineRow [20]sql.NullString

func nativeMemberOnlineRead(ctx context.Context, conn *sql.Conn, input NativeMemberOnlineVisitInput, ipKey string) (*nativeMemberOnlineRow, error) {
	rows, err := conn.QueryContext(ctx, nativeMemberOnlineReadSQL, input.SiteID, input.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, strings.Split("fid,fyear,fmonth,fweek,fday,fhour,fip,fwindows,fsystem,furl,ftime,fweeknum,fuserid,fuser,userid,nickname,classid,classname,SubMoneyFlag,HangBiaoShi", ",")) {
		return nil, errors.Join(ErrNativeMemberOnlineVisitUnavailable, err)
	}
	var found *nativeMemberOnlineRow
	for rows.Next() {
		var cells nativeMemberOnlineRow
		dest := make([]any, len(cells))
		for n := range cells {
			dest[n] = &cells[n]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if !cells[6].Valid {
			continue
		}
		key, err := userVisitIPKey(legacy.TextFromString(cells[6].String))
		if err != nil {
			return nil, err
		}
		if key != ipKey {
			continue
		}
		if found != nil || !cells[0].Valid || !cells[12].Valid || !cells[14].Valid {
			return nil, ErrNativeMemberOnlineVisitUnconfirmed
		}
		id, e1 := strconv.ParseInt(cells[0].String, 10, 64)
		site, e2 := strconv.ParseInt(cells[12].String, 10, 64)
		user, e3 := strconv.ParseInt(cells[14].String, 10, 64)
		if e1 != nil || e2 != nil || e3 != nil || id <= 0 || site != input.SiteID || user != input.UserID {
			return nil, ErrNativeMemberOnlineVisitUnconfirmed
		}
		found = &cells
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return found, nil
}

type nativeMemberOnlineUser struct {
	ID, Site           int64
	Time               sql.NullString
	Logins, Experience sql.NullInt64
	IP                 sql.NullString
	Minutes            sql.NullInt64
}

func nativeMemberOnlineReadUser(ctx context.Context, conn *sql.Conn, input NativeMemberOnlineVisitInput) (*nativeMemberOnlineUser, error) {
	rows, err := conn.QueryContext(ctx, nativeMemberOnlineUserSQL, input.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"userid", "siteid", "last_login", "login_times", "experience", "last_ip", "minutes"}) {
		return nil, errors.Join(ErrNativeMemberOnlineVisitUnavailable, err)
	}
	var found *nativeMemberOnlineUser
	for rows.Next() {
		user := &nativeMemberOnlineUser{}
		if err := rows.Scan(&user.ID, &user.Site, &user.Time, &user.Logins, &user.Experience, &user.IP, &user.Minutes); err != nil {
			return nil, err
		}
		if found != nil || user.ID != input.UserID || user.Site != input.SiteID || !user.Experience.Valid ||
			user.Minutes.Valid && (user.Minutes.Int64 < math.MinInt32 || user.Minutes.Int64 > math.MaxInt32) {
			return nil, ErrNativeMemberOnlineVisitUnconfirmed
		}
		found = user
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	if found == nil && input.UserID != 0 {
		return nil, ErrNativeMemberOnlineVisitUnconfirmed
	}
	return found, nil
}

func nativeMemberOnlineClock(ctx context.Context, conn *sql.Conn) (string, error) {
	var clock string
	if err := conn.QueryRowContext(ctx, nativeMemberOnlineClockSQL).Scan(&clock); err != nil {
		return "", err
	}
	if _, err := time.Parse("2006-01-02 15:04:05", clock); err != nil {
		return "", ErrNativeMemberOnlineVisitUnavailable
	}
	return clock, nil
}

func nativeMemberOnlineWrite(ctx context.Context, conn *sql.Conn, result *NativeMemberOnlineVisitResult, stage, query string, args ...any) (sql.Result, error) {
	result.FailureStage = stage
	result.Receipts = append(result.Receipts, NativeMemberOnlineVisitReceipt{Stage: stage, Attempted: true})
	result.RetryForbidden = true
	written, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	affected, err := written.RowsAffected()
	if err != nil || affected < 0 || affected > 1 {
		return nil, errors.Join(ErrNativeMemberOnlineVisitUnconfirmed, err)
	}
	result.Receipts[len(result.Receipts)-1].Affected = affected
	return written, nil
}

// Record is an online-only autocommit chain. It does not authenticate, update
// vcount, perform Count or retry partially committed commands.
func (r NativeMemberOnlineVisitRepository) Record(ctx context.Context, input NativeMemberOnlineVisitInput) (out NativeMemberOnlineVisitResult, err error) {
	defer func() {
		if err != nil {
			err = &NativeMemberOnlineVisitError{Stage: out.FailureStage, RetryForbidden: out.RetryForbidden, Cause: err}
		}
	}()
	out.FailureStage = "input"
	if ctx == nil || r.DB == nil || r.Timeout <= 0 || r.Binding.ServerUUID == "" || r.Binding.Schema == "" || r.Binding.Actor == "" ||
		input.SiteID <= 0 || input.UserID < 0 || input.ClassID < 0 {
		return out, ErrNativeMemberOnlineVisitUnavailable
	}
	ip, err := nativeMemberOnlineText(input.IP, 200)
	if err != nil {
		return out, err
	}
	ipKey, err := userVisitIPKey(input.IP)
	if err != nil {
		return out, err
	}
	owner, err := nativeMemberOnlineText(input.Owner, 50)
	if err != nil {
		return out, err
	}
	nick, err := nativeMemberOnlineText(input.Nickname, 50)
	if err != nil {
		return out, err
	}
	action, err := nativeMemberOnlineText(input.Action.Replace("'", "\u2019"), 0)
	if err != nil || input.Action == nil || input.LevelRegular == nil || input.CloseLogInfo == nil {
		return out, errors.Join(ErrNativeMemberOnlineVisitUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return out, err
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil && err == nil {
			err = closeErr
			out.FailureStage = "close"
		}
	}()
	out.FailureStage = "binding/table guard"
	if err := r.guard(ctx, conn); err != nil {
		return out, err
	}
	out.FailureStage = "online read"
	before, err := nativeMemberOnlineRead(ctx, conn, input, ipKey)
	if err != nil {
		return out, err
	}
	out.Online = before != nil
	if before != nil {
		clock, err := nativeMemberOnlineClock(ctx, conn)
		if err != nil {
			return out, err
		}
		_, err = nativeMemberOnlineWrite(ctx, conn, &out, "online update", nativeMemberOnlineUpdateSQL,
			input.UserID, nick, input.ClassID, action, clock, before[0].String, input.SiteID, input.UserID, before[6].String)
		if err != nil {
			return out, err
		}
		expected := *before
		expected[10], expected[14], expected[15], expected[16], expected[17] = sql.NullString{String: clock, Valid: true},
			sql.NullString{String: strconv.FormatInt(input.UserID, 10), Valid: true}, sql.NullString{String: nick, Valid: true},
			sql.NullString{String: strconv.FormatInt(input.ClassID, 10), Valid: true}, sql.NullString{String: action, Valid: true}
		fresh, err := nativeMemberOnlineRead(ctx, conn, input, ipKey)
		if err != nil || fresh == nil || *fresh != expected {
			return out, errors.Join(ErrNativeMemberOnlineVisitUnconfirmed, err)
		}
		out.Receipts[len(out.Receipts)-1].Confirmed = true
		out.FailureStage = "user duration read"
		user, err := nativeMemberOnlineReadUser(ctx, conn, input)
		if err != nil {
			return out, err
		}
		if user != nil && user.Minutes.Valid && user.Minutes.Int64 > 0 && user.Minutes.Int64 <= 30 {
			rate := legacy.CLRVisitLevelRegularZhCN(input.LevelRegular, 10)
			if err := r.updateUser(ctx, conn, &out, input, *user, user.Minutes.Int64*60, user.Minutes.Int64*rate, "", false); err != nil {
				return out, err
			}
		}
		if input.CloseLogInfo.String() == "0" && !strings.Contains(action, "\u6d4f\u89c8") && !strings.Contains(action, "\u8fdb\u5165") && !strings.Contains(action, "\u7ad9\u5185\u4fe1\u606f") {
			if err := r.insertLog(ctx, conn, &out, input, nick, action, ip); err != nil {
				return out, err
			}
		}
	} else {
		if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
			return out, err
		}
		written, err := nativeMemberOnlineWrite(ctx, conn, &out, "new online insert", nativeMemberOnlineInsertSQL, owner, ip, input.UserID, nick, action, input.SiteID, input.ClassID)
		if err != nil {
			return out, err
		}
		id, err := written.LastInsertId()
		if err != nil || id <= 0 {
			return out, errors.Join(ErrNativeMemberOnlineVisitUnconfirmed, err)
		}
		fresh, err := nativeMemberOnlineRead(ctx, conn, input, ipKey)
		if err != nil || fresh == nil {
			return out, errors.Join(ErrNativeMemberOnlineVisitUnconfirmed, err)
		}
		var expected nativeMemberOnlineRow
		for n, value := range map[int]string{0: strconv.FormatInt(id, 10), 6: ip, 12: strconv.FormatInt(input.SiteID, 10), 13: owner,
			14: strconv.FormatInt(input.UserID, 10), 15: nick, 16: strconv.FormatInt(input.ClassID, 10), 17: action} {
			expected[n] = sql.NullString{String: value, Valid: true}
		}
		if *fresh != expected {
			return out, ErrNativeMemberOnlineVisitUnconfirmed
		}
		out.Receipts[len(out.Receipts)-1].Confirmed = true
		if input.UserID != 0 {
			user, err := nativeMemberOnlineReadUser(ctx, conn, input)
			if err != nil {
				return out, err
			}
			if err := r.updateUser(ctx, conn, &out, input, *user, 100, 0, ip, true); err != nil {
				return out, err
			}
		}
	}
	out.FailureStage, out.RetryForbidden = "", false
	return out, nil
}

func (r NativeMemberOnlineVisitRepository) updateUser(ctx context.Context, conn *sql.Conn, out *NativeMemberOnlineVisitResult, input NativeMemberOnlineVisitInput, before nativeMemberOnlineUser, logins, experience int64, ip string, newVisit bool) error {
	clock, err := nativeMemberOnlineClock(ctx, conn)
	if err != nil {
		return err
	}
	query, stage := nativeMemberOnlineRewardSQL, "user duration reward"
	args := []any{clock, logins, experience, input.UserID, input.SiteID, before.Logins, before.Experience, before.Time}
	if newVisit {
		query, stage = nativeMemberOnlineNewUserSQL, "new user visit"
		args = []any{ip, clock, input.UserID, input.SiteID, before.Logins, before.Experience, before.Time}
	}
	if _, err := nativeMemberOnlineWrite(ctx, conn, out, stage, query, args...); err != nil {
		return err
	}
	expected := before
	expected.Time = sql.NullString{String: clock, Valid: true}
	if before.Logins.Valid {
		if logins > 0 && before.Logins.Int64 > math.MaxInt64-logins || logins < 0 && before.Logins.Int64 < math.MinInt64-logins {
			return ErrNativeMemberOnlineVisitUnconfirmed
		}
		expected.Logins.Int64 += logins
	}
	if experience > 0 && before.Experience.Int64 > math.MaxInt64-experience || experience < 0 && before.Experience.Int64 < math.MinInt64-experience {
		return ErrNativeMemberOnlineVisitUnconfirmed
	}
	expected.Experience.Int64 += experience
	if newVisit {
		expected.IP = sql.NullString{String: ip, Valid: true}
	}
	fresh, err := nativeMemberOnlineReadUser(ctx, conn, input)
	if err != nil || fresh == nil || fresh.ID != expected.ID || fresh.Site != expected.Site || fresh.Time != expected.Time ||
		fresh.Logins != expected.Logins || fresh.Experience != expected.Experience || fresh.IP != expected.IP {
		return errors.Join(ErrNativeMemberOnlineVisitUnconfirmed, err)
	}
	out.Receipts[len(out.Receipts)-1].Confirmed = true
	return nil
}

func (r NativeMemberOnlineVisitRepository) insertLog(ctx context.Context, conn *sql.Conn, out *NativeMemberOnlineVisitResult, input NativeMemberOnlineVisitInput, nick, action, ip string) error {
	out.FailureStage = "log table guard"
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_log", func(ddl string) bool { return onlineVisitDDLProven("wap_log", ddl) }, r.Binding.Schema); err != nil {
		return err
	}
	if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
		return err
	}
	clock, err := nativeMemberOnlineClock(ctx, conn)
	if err != nil {
		return err
	}
	written, err := nativeMemberOnlineWrite(ctx, conn, out, "action log insert", nativeMemberOnlineLogSQL, input.SiteID, input.UserID, nick, action, ip, clock)
	if err != nil {
		return err
	}
	id, err := written.LastInsertId()
	if err != nil || id <= 0 {
		return errors.Join(ErrNativeMemberOnlineVisitUnconfirmed, err)
	}
	rows, err := conn.QueryContext(ctx, nativeMemberOnlineLogReadSQL, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"id", "siteid", "oper_userid", "oper_nickname", "oper_type", "log_info", "oper_ip", "oper_time", "HangBiaoShi"}) {
		return errors.Join(ErrNativeMemberOnlineVisitUnavailable, err)
	}
	if !rows.Next() {
		return errors.Join(ErrNativeMemberOnlineVisitUnconfirmed, rows.Err())
	}
	var storedID, site, user, typ int64
	var storedNick, storedAction, storedIP, storedTime sql.NullString
	var hang sql.NullInt64
	if err := rows.Scan(&storedID, &site, &user, &storedNick, &typ, &storedAction, &storedIP, &storedTime, &hang); err != nil {
		return err
	}
	if storedID != id || site != input.SiteID || user != input.UserID || typ != 1 || !storedNick.Valid || storedNick.String != nick ||
		!storedAction.Valid || storedAction.String != action || !storedIP.Valid || storedIP.String != ip ||
		!storedTime.Valid || storedTime.String != clock || hang.Valid || rows.Next() {
		return ErrNativeMemberOnlineVisitUnconfirmed
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	out.Receipts[len(out.Receipts)-1].Confirmed = true
	return nil
}
