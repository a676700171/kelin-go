package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeForumReplyRepository struct {
	Pool NativeAdminDirectPool
	// Parent supplies actual captured complete mapped DDL, never invented DDL.
	Schema map[string]string
}

type NativeForumReplyUserState struct {
	SiteID, UserID, ReplyCount int64
	ActionTime                 time.Time
	ActionState                string
}

type NativeForumReplyReceipt struct {
	Stage                string
	Attempted, Confirmed bool
	Rows, Identity       int64
}
type NativeForumReplyRecord struct {
	NativeForumDetailReply
	Profile *auth.UserInfo
}
type NativeForumReplyPage struct {
	Rows                     []NativeForumReplyRecord
	Pinned                   []bool
	Total, Page, Pages, Size int64
}
type NativeForumReplyMessage struct {
	SiteID, UserID, ToUserID int64
	Nickname, Title, Content string
}

var nativeReplyTables = []string{"user", "class", "wap_bbs", "wap_bbsre", "wap_message", "wap_banklog", "wap_action", "user_lock", "fcount", "wap2_smalltype"}
var nativeReplyIdentityDDL = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

func (r NativeForumReplyRepository) table(name string) (string, error) {
	if !nativeAdminDirectBindingValid(r.Pool.Binding) || !slices.Contains(nativeReplyTables, name) || strings.ContainsAny(r.Pool.Binding.Schema, "`\x00\\/") {
		return "", auth.ErrNativeForumReply
	}
	return "`" + r.Pool.Binding.Schema + "`.`" + name + "`", nil
}

func nativeReplyDDLNormalized(ddl string) string {
	return nativeReplyIdentityDDL.ReplaceAllString(ddl, "")
}

func (r NativeForumReplyRepository) guard(ctx context.Context, conn *sql.Conn, write bool) error {
	for _, table := range nativeReplyTables {
		qualified, err := r.table(table)
		if err != nil {
			return err
		}
		expected := r.Schema[table]
		if expected == "" || !strings.HasPrefix(expected, "CREATE TABLE `"+table+"` (") || !strings.Contains(expected, "ENGINE=InnoDB") {
			return auth.ErrNativeForumReply
		}
		var name, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE "+qualified).Scan(&name, &ddl); err != nil {
			return err
		}
		if name != table || nativeReplyDDLNormalized(ddl) != nativeReplyDDLNormalized(expected) {
			return auth.ErrNativeForumReply
		}
		if table == "wap_bbsre" && !bookReplyAddDDLProven(ddl) {
			return auth.ErrNativeForumReply
		}
		if table == "wap_banklog" && !nativeBankLogDDLProven(ddl) {
			return auth.ErrNativeForumReply
		}
		if table == "wap_bbs" {
			if _, err := nativeForumDetailDDL(ddl); err != nil {
				return err
			}
		}
		if write {
			var effects int64
			query := "SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE=?) + (SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=? AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=? AND REFERENCED_TABLE_NAME=?))"
			if err := conn.QueryRowContext(ctx, query, r.Pool.Binding.Schema, table, r.Pool.Binding.Schema, table, r.Pool.Binding.Schema, table).Scan(&effects); err != nil {
				return err
			}
			if effects != 0 {
				return auth.ErrNativeForumReply
			}
		}
	}
	return nil
}

func (r NativeForumReplyRepository) open(ctx context.Context, write bool) (*sql.Conn, context.Context, func() error, error) {
	var conn *sql.Conn
	var cancel context.CancelFunc
	var err error
	if write {
		conn, ctx, cancel, err = r.Pool.OpenCommand(ctx)
	} else {
		conn, ctx, cancel, err = r.Pool.OpenRead(ctx)
	}
	if err != nil {
		return nil, ctx, func() error { return nil }, err
	}
	close := func() error { defer cancel(); return conn.Close() }
	if err := r.guard(ctx, conn, write); err != nil {
		return nil, ctx, func() error { return nil }, errors.Join(err, close())
	}
	return conn, ctx, close, nil
}

func (r NativeForumReplyRepository) ReadReplyPost(ctx context.Context, q NativeForumPostQuery) (out *NativeForumPostSnapshot, err error) {
	if q.SiteID <= 0 || q.ClassID <= 0 || q.PostID <= 0 {
		return nil, auth.ErrNativeForumReply
	}
	conn, ctx, close, err := r.open(ctx, false)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	columns, e := nativeForumDetailDDL(r.Schema["wap_bbs"])
	if e != nil {
		return nil, e
	}
	table, _ := r.table("wap_bbs")
	query := "SELECT " + nativeForumDetailProjection(columns, nativeForumDetailDates) + " FROM " + table + " WHERE `userid`=? AND `book_classid`=? AND `id`=? LIMIT 2"
	rows, e := nativeCommonRead(ctx, conn, query, q.SiteID, q.ClassID, q.PostID)
	if e != nil {
		return nil, e
	}
	if len(rows) > 1 {
		return nil, auth.ErrNativeForumReply
	}
	if len(rows) == 0 {
		return nil, nil
	}
	value, e := nativeForumDetailMap(rows[0], r.Pool.Binding)
	if e != nil {
		return nil, e
	}
	return &value, nil
}

func (r NativeForumReplyRepository) ReadReplyUserState(ctx context.Context, site, user int64) (out NativeForumReplyUserState, err error) {
	if site <= 0 || user < 0 {
		return out, auth.ErrNativeForumReply
	}
	conn, ctx, close, err := r.open(ctx, false)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	out.SiteID, out.UserID = site, user
	if user == 0 {
		out.ActionState = "0"
		return out, nil
	}
	table, _ := r.table("user")
	rows, e := conn.QueryContext(ctx, "SELECT `bbsReCount`,DATE_FORMAT(`actionTime`,'%Y-%m-%d %H:%i:%s'),`actionState` FROM "+table+" WHERE `siteid`=? AND `userid`=? LIMIT 2", site, user)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	if !rows.Next() {
		return out, auth.ErrNativeForumReply
	}
	var count sql.NullInt64
	var date, state sql.NullString
	if e := rows.Scan(&count, &date, &state); e != nil {
		return out, e
	}
	if count.Valid {
		out.ReplyCount = count.Int64
	}
	out.ActionState = state.String
	if out.ActionState == "" {
		out.ActionState = "0"
	}
	if date.Valid {
		out.ActionTime, e = time.Parse("2006-01-02 15:04:05", date.String)
		if e != nil {
			return out, e
		}
	} else {
		out.ActionTime = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	if rows.Next() {
		return out, auth.ErrNativeForumReply
	}
	return out, rows.Err()
}

func (r NativeForumReplyRepository) ReadReplyTarget(ctx context.Context, q NativeForumReplyQuery, id int64) (out *NativeForumDetailReply, err error) {
	if q.SiteID <= 0 || q.ClassID <= 0 || q.PostID <= 0 || id <= 0 {
		return nil, auth.ErrNativeForumReply
	}
	conn, ctx, close, err := r.open(ctx, false)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_bbsre")
	rows, e := nativeCommonRead(ctx, conn, "SELECT "+nativeForumDetailProjection(nativeForumDetailReplyColumns, map[string]bool{"redate": true})+" FROM "+table+" WHERE `devid`=? AND `classid`=? AND `bookid`=? AND `id`=? AND `ischeck`=0 LIMIT 2", strconv.FormatInt(q.SiteID, 10), q.ClassID, q.PostID, id)
	if e != nil {
		return nil, e
	}
	if len(rows) != 1 {
		return nil, auth.ErrNativeForumReply
	}
	value, e := nativeForumMapReply(rows[0], q)
	if e != nil {
		return nil, e
	}
	return &value, nil
}

func (r NativeForumReplyRepository) scalar(ctx context.Context, query string, args ...any) (value int64, err error) {
	conn, ctx, close, err := r.open(ctx, false)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	err = conn.QueryRowContext(ctx, query, args...).Scan(&value)
	return
}

func (r NativeForumReplyRepository) ReplyElapsed(ctx context.Context, site, user int64, ip string) (value int64, err error) {
	if site <= 0 || user < 0 {
		return 0, auth.ErrNativeForumReply
	}
	conn, ctx, close, err := r.open(ctx, false)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("fcount")
	rows, e := conn.QueryContext(ctx, "SELECT TIMESTAMPDIFF(SECOND,`ftime`,DATE_FORMAT("+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+",'%Y-%m-%d %H:%i:%s')) FROM "+table+" WHERE `fuserid`=? AND `userid`=? AND BINARY `fip`=BINARY ?", site, user, ip)
	if e != nil {
		return 0, e
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var n sql.NullInt64
		if e := rows.Scan(&n); e != nil {
			return 0, e
		}
		if !n.Valid {
			continue
		}
		if n.Int64 < math.MinInt32 || n.Int64 > math.MaxInt32 {
			return 0, auth.ErrNativeForumReply
		}
		if found && n.Int64 != value {
			return 0, auth.ErrNativeForumReply
		}
		found = true
		value = n.Int64
	}
	return value, rows.Err()
}

func (r NativeForumReplyRepository) ReplyCountToday(ctx context.Context, site, user int64) (int64, error) {
	if site <= 0 || user < 0 {
		return 0, auth.ErrNativeForumReply
	}
	table, err := r.table("wap_bbsre")
	if err != nil {
		return 0, err
	}
	return r.scalar(ctx, "SELECT COUNT(`id`) FROM "+table+" WHERE `devid`=? AND `userid`=? AND DATEDIFF(CURRENT_DATE(),DATE(`redate`))<1", strconv.FormatInt(site, 10), user)
}

func (r NativeForumReplyRepository) HasReplyToday(ctx context.Context, site, user, post int64) (bool, error) {
	if site <= 0 || user < 0 || post <= 0 {
		return false, auth.ErrNativeForumReply
	}
	if user == 0 {
		return false, nil
	}
	table, err := r.table("wap_bbsre")
	if err != nil {
		return false, err
	}
	n, err := r.scalar(ctx, "SELECT COUNT(`id`) FROM "+table+" WHERE `devid`=? AND `userid`=? AND `bookid`=? AND DATEDIFF(CURRENT_DATE(),DATE(`redate`))<1", strconv.FormatInt(site, 10), user, post)
	return n > 0, err
}

func (r NativeForumReplyRepository) ReplyLock(ctx context.Context, site, user, class int64) (value int64, err error) {
	if site <= 0 || user < 0 || class <= 0 {
		return -1, auth.ErrNativeForumReply
	}
	conn, ctx, close, err := r.open(ctx, false)
	if err != nil {
		return -1, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("user_lock")
	var days, remaining sql.NullInt64
	err = conn.QueryRowContext(ctx, "SELECT `lockdate`,DATEDIFF(DATE_ADD(`operdate`,INTERVAL `lockdate` DAY),CURRENT_DATE()) FROM "+table+" WHERE `siteid`=? AND (`classid`=? OR `classid`=0) AND `lockuserid`=? LIMIT 1", site, class, user).Scan(&days, &remaining)
	if errors.Is(err, sql.ErrNoRows) {
		return -1, nil
	}
	if err != nil {
		return -1, err
	}
	if !days.Valid || !remaining.Valid {
		return -1, auth.ErrNativeForumReply
	}
	if days.Int64 == 0 {
		return 0, nil
	}
	if remaining.Int64 == 0 {
		return -1, nil
	}
	return remaining.Int64, nil
}

func (r NativeForumReplyRepository) ReadReplyPage(ctx context.Context, q NativeForumReplyQuery, storedTotal int64, countFresh bool) (out NativeForumReplyPage, err error) {
	if q.SiteID <= 0 || q.ClassID <= 0 || q.PostID <= 0 || q.Page < 1 || q.Size < 1 || q.Size > math.MaxInt32 || storedTotal < 0 {
		return out, auth.ErrNativeForumReply
	}
	conn, ctx, close, err := r.open(ctx, false)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_bbsre")
	where := "`devid`=? AND `bookid`=? AND `ischeck`=0 AND `book_top`=0"
	args := []any{strconv.FormatInt(q.SiteID, 10), q.PostID}
	if q.AuthorID != nil {
		where += " AND `userid`=?"
		args = append(args, *q.AuthorID)
	}
	out.Total = storedTotal
	if countFresh {
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(`id`) FROM "+table+" WHERE "+where, args...).Scan(&out.Total); err != nil {
			return out, err
		}
	}
	out.Page, out.Size = q.Page, q.Size
	out.Pages = 1
	if out.Total > 0 {
		out.Pages = 1 + (out.Total-1)/q.Size
	}
	if out.Page > out.Pages {
		out.Page = out.Pages
	}
	direction := "ASC"
	if q.Descending {
		direction = "DESC"
	}
	projection := nativeForumDetailProjection(nativeForumDetailReplyColumns, map[string]bool{"redate": true})
	arguments := append(slices.Clone(args), out.Size, (out.Page-1)*out.Size)
	rows, e := nativeCommonRead(ctx, conn, "SELECT "+projection+" FROM "+table+" WHERE "+where+" ORDER BY `id` "+direction+" LIMIT ? OFFSET ?", arguments...)
	if e != nil {
		return out, e
	}
	for _, row := range rows {
		reply, e := nativeForumMapReply(row, q)
		if e != nil {
			return out, e
		}
		profile, e := r.replyProfile(ctx, conn, q.SiteID, reply.AuthorID.Int64)
		if e != nil {
			return out, e
		}
		out.Rows = append(out.Rows, NativeForumReplyRecord{NativeForumDetailReply: reply, Profile: profile})
		out.Pinned = append(out.Pinned, false)
	}
	if out.Page == 1 {
		pinDirection := "DESC"
		if q.Descending {
			pinDirection = "ASC"
		}
		pins, e := nativeCommonRead(ctx, conn, "SELECT "+projection+" FROM "+table+" WHERE "+strings.Replace(where, "`book_top`=0", "`book_top`=1", 1)+" ORDER BY `id` "+pinDirection+" LIMIT 12", args...)
		if e != nil {
			return out, e
		}
		// Original repeatedly Insert(0), reversing the first up-to-12 pins.
		pinnedQuery := q
		pinnedQuery.Pinned = true
		for _, row := range pins {
			reply, e := nativeForumMapReply(row, pinnedQuery)
			if e != nil {
				return out, e
			}
			profile, e := r.replyProfile(ctx, conn, q.SiteID, reply.AuthorID.Int64)
			if e != nil {
				return out, e
			}
			out.Rows = append([]NativeForumReplyRecord{{NativeForumDetailReply: reply, Profile: profile}}, out.Rows...)
			out.Pinned = append([]bool{true}, out.Pinned...)
		}
	}
	return out, nil
}

func (r NativeForumReplyRepository) ReplyMention(ctx context.Context, site int64, text string, numeric bool) (userid, nickname string, err error) {
	if site <= 0 || len(legacy.TextFromString(text)) > 16 {
		return "", "", auth.ErrNativeForumReply
	}
	conn, ctx, close, err := r.open(ctx, false)
	if err != nil {
		return "", "", err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("user")
	var id int64
	var name sql.NullString
	query := "SELECT `userid`,`nickname` FROM " + table + " WHERE `siteid`=? AND `nickname`=? LIMIT 1"
	args := []any{site, text}
	if numeric {
		n, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(text))
		if e != nil {
			return "", "", e
		}
		query = "SELECT `userid`,`nickname` FROM " + table + " WHERE `siteid`=? AND `userid`=? LIMIT 1"
		args = []any{site, n}
	}
	err = conn.QueryRowContext(ctx, query, args...).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		if numeric {
			return text, text, nil
		}
		return "0", text, nil
	}
	if err != nil {
		return "", "", err
	}
	if numeric {
		nickname = name.String
		if nickname == "" {
			nickname = text
		}
		return text, nickname, nil
	}
	return strconv.FormatInt(id, 10), text, nil
}

func (r NativeForumReplyRepository) execute(ctx context.Context, stage, query string, args []any, insert bool, proof nativeReplyProof) (out NativeForumReplyReceipt, err error) {
	out.Stage = stage
	conn, ctx, close, err := r.open(ctx, true)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	if insert {
		if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
			return out, err
		}
	}
	if proof == nil {
		return out, auth.ErrNativeForumReply
	}
	verify, err := proof(ctx, conn)
	if err != nil {
		return out, err
	}
	if verify == nil {
		return out, auth.ErrNativeForumReply
	}
	out.Attempted = true
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return out, err
	}
	out.Rows, err = result.RowsAffected()
	if err != nil {
		return out, err
	}
	if insert && out.Rows > 0 {
		out.Identity, err = result.LastInsertId()
		if err != nil || out.Identity <= 0 {
			return out, errors.Join(auth.ErrNativeForumReply, err)
		}
	}
	if out.Rows < 0 {
		return out, auth.ErrNativeForumReply
	}
	if err := verify(out); err != nil {
		return out, err
	}
	out.Confirmed = true
	return out, nil
}

func (r NativeForumReplyRepository) InsertReply(ctx context.Context, model *auth.WAPBBSReplyModel) (out NativeForumReplyReceipt, err error) {
	if model == nil {
		return out, auth.ErrNativeForumReply
	}
	var plan replyAddTypedPlan
	_, err = auth.WAPBBSReplyAdd(model, auth.WAPBBSReplyAddSteps{Connection: func() (any, error) { return r, nil }, ExecuteScalar: func(_ any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
		var e error
		plan, e = planWAPBBSReplyAdd(command, source, parameters)
		return nil, e
	}})
	if err != nil {
		return out, err
	}
	table, err := r.table("wap_bbsre")
	if err != nil {
		return out, err
	}
	out, err = r.execute(ctx, "reply-insert", strings.Replace(plan.query, "`wap_bbsre`", table, 1), plan.args, true, nativeReplyInsertProof(table, replyAddNames, plan.args))
	if err == nil && out.Rows != 1 {
		out.Confirmed = false
		err = auth.ErrNativeForumReply
	}
	return out, err
}

func (r NativeForumReplyRepository) UpdateReplyPost(ctx context.Context, site, class, post, gift int64, date *time.Time) (NativeForumReplyReceipt, error) {
	if site <= 0 || class <= 0 || post <= 0 {
		return NativeForumReplyReceipt{}, auth.ErrNativeForumReply
	}
	table, err := r.table("wap_bbs")
	if err != nil {
		return NativeForumReplyReceipt{}, err
	}
	query := "UPDATE " + table + " SET `book_re`=CAST(`book_re` AS DECIMAL(38,0))+1"
	args := []any{}
	if date != nil {
		query += ",`reDate`=?"
		args = append(args, date.Format("2006-01-02 15:04:05"))
	}
	if gift > 0 {
		query += ",`freeleftmoney`=CAST(`freeleftmoney` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0))"
		args = append(args, gift)
	}
	// Original ID-only target is admitted by actual same-site/class post read.
	// The native boundary additionally refuses a moved/rebound target at DML.
	query += " WHERE `id`=? AND `userid`=? AND `book_classid`=?"
	args = append(args, post, site, class)
	projection := "`id`,`userid`,`book_classid`,`book_re`,DATE_FORMAT(`reDate`,'%Y-%m-%d %H:%i:%s') AS `reDate`,`freeleftmoney`"
	proof := nativeReplyUpdateProof("SELECT "+projection+" FROM "+table+" WHERE `id`=? AND `userid`=? AND `book_classid`=? ORDER BY `id`", []any{post, site, class}, func(row *nativeCommonRow) error {
		if err := nativeReplyAddCell(row, "book_re", 1); err != nil {
			return err
		}
		if date != nil {
			if err := nativeReplySetCell(row, "reDate", date.Format("2006-01-02 15:04:05")); err != nil {
				return err
			}
		}
		if gift > 0 {
			return nativeReplyAddCell(row, "freeleftmoney", -gift)
		}
		return nil
	})
	out, err := r.execute(ctx, "post-counter", query, args, false, proof)
	if err == nil && out.Rows != 1 {
		out.Confirmed = false
		err = auth.ErrNativeForumReply
	}
	return out, err
}

func (r NativeForumReplyRepository) InsertReplyMessage(ctx context.Context, in NativeForumReplyMessage) (NativeForumReplyReceipt, error) {
	if in.SiteID <= 0 || in.UserID < 0 || in.ToUserID < 0 {
		return NativeForumReplyReceipt{}, auth.ErrNativeForumReply
	}
	table, err := r.table("wap_message")
	if err != nil {
		return NativeForumReplyReceipt{}, err
	}
	// Latest reply/mention SQL omits addtime; retain its real mapped DEFAULT.
	columns := []string{"siteid", "userid", "nickname", "title", "content", "touserid", "issystem"}
	args := []any{in.SiteID, in.UserID, in.Nickname, in.Title, in.Content, in.ToUserID, int64(1)}
	query := "INSERT INTO " + table + " (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`) VALUES(?,?,?,?,?,?,?)"
	return r.execute(ctx, "notice", query, args, true, nativeReplyInsertProof(table, columns, args))
}

func (r NativeForumReplyRepository) UpdateReplyUser(ctx context.Context, site, user, money, expr, replyCount int64) (NativeForumReplyReceipt, error) {
	if site <= 0 || user < 0 {
		return NativeForumReplyReceipt{}, auth.ErrNativeForumReply
	}
	table, err := r.table("user")
	if err != nil {
		return NativeForumReplyReceipt{}, err
	}
	query := "UPDATE " + table + " SET `money`=(CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`bbsReCount`=? WHERE `siteid`=? AND `userid`=?"
	proof := nativeReplyUpdateProof("SELECT `userid`,`siteid`,`money`,`expR`,`bbsReCount` FROM "+table+" WHERE `siteid`=? AND `userid`=? ORDER BY `userid`", []any{site, user}, nativeReplyMemberChange(money, expr, &replyCount, false))
	return r.execute(ctx, "member-reward-count", query, []any{money, expr, replyCount, site, user}, false, proof)
}

func (r NativeForumReplyRepository) ReplyBankLog(ctx context.Context, site, user, amount int64, nickname, ip, action, remark string) (NativeForumReplyReceipt, error) {
	if site <= 0 || user < 0 {
		return NativeForumReplyReceipt{}, auth.ErrNativeForumReply
	}
	table, err := r.table("wap_banklog")
	if err != nil {
		return NativeForumReplyReceipt{}, err
	}
	users, _ := r.table("user")
	a := legacy.TextFromString(action)
	a = a[:min(len(a), 10)]
	note := legacy.TextFromString(remark)
	note = note[:min(len(note), 200)]
	query := "INSERT INTO " + table + " (`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,`addtime`,`HangBiaoShi`) SELECT ?,?,?,?,`money`,?,?,?,?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",NULL FROM " + users + " WHERE `userid`=? AND `siteid`=?"
	proof := func(ctx context.Context, conn *sql.Conn) (func(NativeForumReplyReceipt) error, error) {
		var balance sql.NullString
		e := conn.QueryRowContext(ctx, "SELECT `money` FROM "+users+" WHERE `userid`=? AND `siteid`=?", user, site).Scan(&balance)
		if errors.Is(e, sql.ErrNoRows) {
			return func(receipt NativeForumReplyReceipt) error {
				if receipt.Rows != 0 {
					return auth.ErrNativeForumReply
				}
				return nil
			}, nil
		}
		if e != nil {
			return nil, e
		}
		clockQuery := "SELECT DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s.%f')"
		var earliest string
		if e := conn.QueryRowContext(ctx, clockQuery).Scan(&earliest); e != nil {
			return nil, e
		}
		values := []any{site, user, a.String(), strconv.FormatInt(amount, 10), nil, user, nickname, note.String(), ip, nil}
		if balance.Valid {
			values[4] = balance.String
		}
		check, e := nativeReplyInsertProof(table, []string{"siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "HangBiaoShi"}, values)(ctx, conn)
		if e != nil {
			return nil, e
		}
		return func(receipt NativeForumReplyReceipt) error {
			if e := check(receipt); e != nil {
				return e
			}
			var latest string
			if e := conn.QueryRowContext(ctx, clockQuery).Scan(&latest); e != nil {
				return e
			}
			// Same-lease clocks bracket the real INSERT's mapped DATETIME. We
			// prove the inserted time interval, not invented exact equality to
			// a preselected timestamp or a Go clock outside this SQL statement.
			var count int64
			if e := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE `id`=? AND `addtime`>=? AND `addtime`<=?", receipt.Identity, earliest, latest).Scan(&count); e != nil {
				return e
			}
			if count != 1 {
				return auth.ErrNativeForumReply
			}
			return nil
		}, nil
	}
	return r.execute(ctx, "bank-log", query, []any{site, user, a.String(), strconv.FormatInt(amount, 10), user, nickname, note.String(), ip, user, site}, true, proof)
}

func (r NativeForumReplyRepository) ReplyActionProgress(ctx context.Context, site, user int64) (NativeForumReplyReceipt, error) {
	if site <= 0 || user <= 0 {
		return NativeForumReplyReceipt{}, auth.ErrNativeForumReply
	}
	table, err := r.table("wap_action")
	if err != nil {
		return NativeForumReplyReceipt{}, err
	}
	// MySQL evaluates single-table assignments left-to-right; compute state
	// before changing numFinish so its original expression still sees old count.
	query := "UPDATE " + table + " SET `state`=(CASE WHEN (`numFinish`+1)>=`num` THEN 1 ELSE 0 END),`numFinish`=CAST(`numFinish` AS DECIMAL(38,0))+1 WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=2"
	proof := nativeReplyUpdateProof("SELECT `id`,`siteid`,`userid`,`num`,`numFinish`,`state` FROM "+table+" WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=2 ORDER BY `id`", []any{site, user}, nativeReplyActionCell)
	return r.execute(ctx, "reply-action-progress", query, []any{site, user}, false, proof)
}

func (r NativeForumReplyRepository) ReplyCompletedActions(ctx context.Context, site, user int64) (int64, error) {
	if site <= 0 || user <= 0 {
		return 0, auth.ErrNativeForumReply
	}
	table, err := r.table("wap_action")
	if err != nil {
		return 0, err
	}
	return r.scalar(ctx, "SELECT COUNT(*) FROM "+table+" WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `state`=1", site, user)
}

func (r NativeForumReplyRepository) ReplyActionReward(ctx context.Context, site, user, money, expr int64) (NativeForumReplyReceipt, error) {
	if site <= 0 || user <= 0 {
		return NativeForumReplyReceipt{}, auth.ErrNativeForumReply
	}
	table, err := r.table("user")
	if err != nil {
		return NativeForumReplyReceipt{}, err
	}
	query := "UPDATE " + table + " SET `money`=(CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`actionstate`=1 WHERE `siteid`=? AND `userid`=?"
	proof := nativeReplyUpdateProof("SELECT `userid`,`siteid`,`money`,`expR`,`actionstate` FROM "+table+" WHERE `siteid`=? AND `userid`=? ORDER BY `userid`", []any{site, user}, nativeReplyMemberChange(money, expr, nil, true))
	return r.execute(ctx, "reply-action-reward", query, []any{money, expr, site, user}, false, proof)
}

func (r NativeForumReplyRepository) ReplyStorageReady() bool {
	if r.Pool.ReadDB == nil || r.Pool.CommandDB == nil || r.Pool.Timeout <= 0 || !nativeAdminDirectBindingValid(r.Pool.Binding) {
		return false
	}
	for _, table := range nativeReplyTables {
		if r.Schema[table] == "" {
			return false
		}
	}
	return true
}

func (r NativeForumReplyRepository) String() string {
	return fmt.Sprintf("native original reply qualified storage (%d tables)", len(r.Schema))
}
