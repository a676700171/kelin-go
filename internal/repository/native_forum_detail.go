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

	"kelin-go/internal/legacy"
)

var ErrNativeForumDetail = errors.New("native forum detail storage unavailable or unconfirmed")

type NativeForumDetailRepository NativeForumPublicRepository

type NativeForumPostQuery struct {
	SiteID, ClassID, PostID int64
}

// Optional cells retain SQL NULL. Presentation may apply the original model's
// defaults, but a write must compare the actual persisted cells, not defaults.
type NativeForumDetailPost struct {
	ID, SiteID, ClassID                                                    int64
	Title, Author, AuthorID, Content, Date, ReplyDate, WhyLocked, FreeRule sql.NullString
	Replies, Views, Good, Top, SystemID, ReplyShow, Support, Oppose        sql.NullInt64
	Topic, Lock, Vote, Bounty, AwardedBounty, Down, Check, SmallType       sql.NullInt64
	MakerID, Marker, ViewType, ViewMoney, Gift, RemainingGift              sql.NullInt64
	Reward, MarkSixBetID, MarkSixWin                                       sql.NullInt64
	Image                                                                  sql.NullString
	Extended                                                               bool
}

type NativeForumPostSnapshot struct {
	Post    NativeForumDetailPost
	binding NativeMemberCommonEffectsBinding
	columns []string
	cells   []sql.NullString
}

type NativeForumReplyQuery struct {
	SiteID, ClassID, PostID, Page, Size int64
	Descending, Pinned                  bool
	AuthorID                            *int64
}

type NativeForumDetailReply struct {
	ID, SiteID, PostID                                            int64
	ClassID, AuthorID, Reward, Top, Check, Marker, Down, ParentID sql.NullInt64
	Nickname, Content, Date                                       sql.NullString
}

type NativeForumReplies struct {
	Replies                  []NativeForumDetailReply
	Total, Page, Pages, Size int64
}

// The latest controller requests myorder=desc. Its previous/left link has a
// higher ID, while next/right has a lower ID; reply-time sorting selects the
// actual record in each range rather than assuming consecutive IDs.
type NativeForumNeighbors struct {
	Previous, Next *NativeForumDetailPost
}

// The caller supplies this only after real site/class/post admission and full
// response preflight. Reading a post never implicitly increments its counter.
type NativeForumViewAuthorization struct {
	SiteID, ClassID, PostID                        int64
	AdmissionConfirmed, ResponsePreflightConfirmed bool
	Increment                                      bool
	// DeltaText is the already-normalized Slot65 value. Empty retains the
	// existing +1 API default; lexical forms such as 00 and -2 keep their value.
	DeltaText string
}

type NativeForumViewResult struct {
	Post           NativeForumPostSnapshot
	Receipt        NativeMemberCommonEffectsReceipt
	RetryForbidden bool
}

var nativeForumDetailColumns = strings.Split("id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,isVote,whylock,sendMoney,hasMoney,isdown,isCheck,smalltype,MakerID,HangBiaoShi,viewType,viewMoney,freeMoney,freeleftMoney,freeRule", ",")
var nativeForumDetailExtendedColumns = []string{"myGetMoney", "book_img", "MarkSixBetID", "MarkSixWin"}
var nativeForumDetailDates = map[string]bool{"book_date": true, "reDate": true}
var nativeForumDetailReplyColumns = strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,isCheck,HangBiaoShi,isdown,reply", ",")

func nativeForumDetailProjection(columns []string, dates map[string]bool) string {
	parts := make([]string, len(columns))
	for n, column := range columns {
		parts[n] = "`" + column + "`"
		if dates[column] {
			parts[n] = "DATE_FORMAT(" + parts[n] + ",'%Y-%m-%d %H:%i:%s.%f') AS `" + column + "`"
		}
	}
	return strings.Join(parts, ",")
}

func nativeForumDetailDDL(ddl string) ([]string, error) {
	columns := slices.Clone(nativeForumDetailColumns)
	if onlineBBSViewDDLProven(ddl) {
		return append(columns, nativeForumDetailExtendedColumns...), nil
	}
	if wapBBSXiNuHanDDLProven(ddl) {
		return columns, nil
	}
	return nil, ErrNativeForumDetail
}

func (r NativeForumDetailRepository) open(ctx context.Context, command, replies bool) (*sql.Conn, context.Context, []string, func() error, error) {
	close := func() error { return nil }
	db := r.DB
	if command {
		db = r.CommandDB
	}
	if ctx == nil || db == nil || r.Timeout <= 0 || r.Binding.ServerUUID == "" || r.Binding.Schema == "" || r.Binding.Actor == "" {
		return nil, ctx, nil, close, ErrNativeForumDetail
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	conn, err := db.Conn(ctx)
	if err != nil {
		cancel()
		return nil, ctx, nil, close, err
	}
	close = func() error { defer cancel(); return conn.Close() }
	var server, catalog, actor, client, connection, results, zone, roles, mode string
	var auto int
	err = conn.QueryRowContext(ctx, nativeMemberOnlineBindingSQL).Scan(&server, &catalog, &actor, &auto, &client, &connection, &results, &zone, &roles, &mode)
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if err == nil && (server != r.Binding.ServerUUID || catalog != r.Binding.Schema || actor != r.Binding.Actor || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || roles != "NONE" || !strict) {
		err = ErrNativeForumDetail
	}
	var columns []string
	for _, table := range []string{"wap_bbs", "class"} {
		if err != nil {
			break
		}
		var name, ddl string
		err = conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl)
		if err == nil && name != table {
			err = ErrNativeForumDetail
		}
		if err == nil && table == "wap_bbs" {
			columns, err = nativeForumDetailDDL(ddl)
		} else if err == nil && !linkReturnClassDDLProven(ddl) {
			err = ErrNativeForumDetail
		}
	}
	if err == nil && replies {
		var name, ddl string
		err = conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_bbsre`").Scan(&name, &ddl)
		if err == nil && (name != "wap_bbsre" || !bookReplyAddDDLProven(ddl)) {
			err = ErrNativeForumDetail
		}
	}
	if err == nil && command {
		err = guardWAPWriteTableMetadata(ctx, conn, "wap_bbs", func(ddl string) bool {
			observed, err := nativeForumDetailDDL(ddl)
			return err == nil && slices.Equal(columns, observed)
		}, catalog)
		if err == nil {
			var foreign int64
			err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbs') OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='wap_bbs')").Scan(&foreign)
			if err == nil && foreign != 0 {
				err = ErrNativeForumDetail
			}
		}
	}
	if err != nil {
		return nil, ctx, nil, func() error { return nil }, errors.Join(err, close())
	}
	return conn, ctx, columns, close, nil
}

func nativeForumDetailNumber(value sql.NullString) (sql.NullInt64, error) {
	if !value.Valid {
		return sql.NullInt64{}, nil
	}
	n, err := strconv.ParseInt(value.String, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != value.String {
		return sql.NullInt64{}, ErrNativeForumDetail
	}
	return sql.NullInt64{Int64: n, Valid: true}, nil
}

func nativeForumDetailMap(row nativeCommonRow, binding NativeMemberCommonEffectsBinding) (NativeForumPostSnapshot, error) {
	var out NativeForumPostSnapshot
	if len(row.values) != len(row.columns) || len(row.columns) != len(nativeForumDetailColumns) && len(row.columns) != len(nativeForumDetailColumns)+len(nativeForumDetailExtendedColumns) {
		return out, ErrNativeForumDetail
	}
	want := slices.Clone(nativeForumDetailColumns)
	if len(row.columns) > len(want) {
		want = append(want, nativeForumDetailExtendedColumns...)
	}
	if !slices.Equal(row.columns, want) {
		return out, ErrNativeForumDetail
	}
	p := &out.Post
	texts := map[string]*sql.NullString{"book_title": &p.Title, "book_author": &p.Author, "book_pub": &p.AuthorID, "book_content": &p.Content, "book_date": &p.Date, "reDate": &p.ReplyDate, "whylock": &p.WhyLocked, "freeRule": &p.FreeRule, "book_img": &p.Image}
	numbers := map[string]*sql.NullInt64{"book_re": &p.Replies, "book_click": &p.Views, "book_good": &p.Good, "book_top": &p.Top, "sysid": &p.SystemID, "reShow": &p.ReplyShow, "suport": &p.Support, "oppose": &p.Oppose, "topic": &p.Topic, "islock": &p.Lock, "isVote": &p.Vote, "sendMoney": &p.Bounty, "hasMoney": &p.AwardedBounty, "isdown": &p.Down, "isCheck": &p.Check, "smalltype": &p.SmallType, "MakerID": &p.MakerID, "HangBiaoShi": &p.Marker, "viewType": &p.ViewType, "viewMoney": &p.ViewMoney, "freeMoney": &p.Gift, "freeleftMoney": &p.RemainingGift, "myGetMoney": &p.Reward, "MarkSixBetID": &p.MarkSixBetID, "MarkSixWin": &p.MarkSixWin}
	ids := map[string]*int64{"id": &p.ID, "userid": &p.SiteID, "book_classid": &p.ClassID}
	for n, name := range row.columns {
		cell := row.values[n]
		if target := texts[name]; target != nil {
			if nativeForumDetailDates[name] && cell.Valid {
				if _, err := time.Parse("2006-01-02 15:04:05.000000", cell.String); err != nil {
					return out, ErrNativeForumDetail
				}
			}
			*target = cell
		} else if target := numbers[name]; target != nil {
			value, err := nativeForumDetailNumber(cell)
			if err != nil {
				return out, err
			}
			*target = value
		} else if target := ids[name]; target != nil {
			value, err := nativeForumDetailNumber(cell)
			if err != nil || !value.Valid || value.Int64 <= 0 {
				return out, ErrNativeForumDetail
			}
			*target = value.Int64
		} else {
			return out, ErrNativeForumDetail
		}
	}
	p.Extended = len(row.columns) > len(nativeForumDetailColumns)
	out.binding, out.columns, out.cells = binding, slices.Clone(row.columns), slices.Clone(row.values)
	return out, nil
}

func nativeForumPostSelect(q NativeForumPostQuery, columns []string) (string, []any) {
	query := "SELECT " + nativeForumDetailProjection(columns, nativeForumDetailDates) + " FROM `wap_bbs` WHERE `userid`=? AND `id`=?"
	args := []any{q.SiteID, q.PostID}
	if q.ClassID != 0 {
		query += " AND `book_classid`=?"
		args = append(args, q.ClassID)
	}
	return query + " LIMIT 2", args
}

func nativeForumReadPost(ctx context.Context, conn *sql.Conn, q NativeForumPostQuery, columns []string, binding NativeMemberCommonEffectsBinding) (*NativeForumPostSnapshot, error) {
	query, args := nativeForumPostSelect(q, columns)
	rows, err := nativeCommonRead(ctx, conn, query, args...)
	if err != nil || len(rows) > 1 {
		return nil, errors.Join(ErrNativeForumDetail, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if !slices.Equal(rows[0].columns, columns) {
		return nil, ErrNativeForumDetail
	}
	post, err := nativeForumDetailMap(rows[0], binding)
	if err != nil || post.Post.ID != q.PostID || post.Post.SiteID != q.SiteID || q.ClassID != 0 && post.Post.ClassID != q.ClassID {
		return nil, errors.Join(ErrNativeForumDetail, err)
	}
	return &post, nil
}

func (r NativeForumDetailRepository) ReadPost(ctx context.Context, q NativeForumPostQuery) (out *NativeForumPostSnapshot, err error) {
	if q.SiteID <= 0 || q.PostID <= 0 || q.ClassID < 0 {
		return nil, ErrNativeForumDetail
	}
	conn, ctx, columns, close, err := r.open(ctx, false, false)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	return nativeForumReadPost(ctx, conn, q, columns, r.Binding)
}

func nativeForumNeighborSelect(q NativeForumPostQuery, columns []string, lower bool) (string, []any) {
	operator, direction := ">", "ASC"
	if lower {
		operator, direction = "<", "DESC"
	}
	query := "SELECT " + nativeForumDetailProjection(columns, nativeForumDetailDates) + " FROM `wap_bbs` WHERE `userid`=? AND `book_classid`=? AND `isCheck`=0 AND `id`" + operator + "? ORDER BY `book_top` ASC,`reDate` " + direction + " LIMIT 1"
	return query, []any{q.SiteID, q.ClassID, q.PostID}
}

func (r NativeForumDetailRepository) ReadNeighbors(ctx context.Context, q NativeForumPostQuery) (out NativeForumNeighbors, err error) {
	if q.SiteID <= 0 || q.ClassID < 0 || q.PostID <= 0 {
		return out, ErrNativeForumDetail
	}
	conn, ctx, columns, close, err := r.open(ctx, false, false)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	current, err := nativeForumReadPost(ctx, conn, q, columns, r.Binding)
	if err != nil || current == nil {
		return out, errors.Join(ErrNativeForumDetail, err)
	}
	q.ClassID = current.Post.ClassID
	for _, lower := range []bool{true, false} {
		query, args := nativeForumNeighborSelect(q, columns, lower)
		rows, readErr := nativeCommonRead(ctx, conn, query, args...)
		if readErr != nil || len(rows) > 1 {
			return NativeForumNeighbors{}, errors.Join(ErrNativeForumDetail, readErr)
		}
		if len(rows) == 0 {
			continue
		}
		if !slices.Equal(rows[0].columns, columns) {
			return NativeForumNeighbors{}, ErrNativeForumDetail
		}
		neighbor, mapErr := nativeForumDetailMap(rows[0], r.Binding)
		post := neighbor.Post
		if mapErr != nil || post.SiteID != q.SiteID || post.ClassID != q.ClassID || !post.Check.Valid || post.Check.Int64 != 0 || lower && post.ID >= q.PostID || !lower && post.ID <= q.PostID {
			return NativeForumNeighbors{}, errors.Join(ErrNativeForumDetail, mapErr)
		}
		if lower {
			out.Next = &post
		} else {
			out.Previous = &post
		}
	}
	return out, nil
}

func nativeForumReplyPredicate(q NativeForumReplyQuery) (string, []any) {
	where := "`bookid`=? AND " + vcountVisitStoredKeySQL("`devid`") + "=CAST(? AS BINARY) AND `isCheck`=0 AND `book_top`=?"
	top := int64(0)
	if q.Pinned {
		top = 1
	}
	args := []any{q.PostID, strconv.FormatInt(q.SiteID, 10), top}
	if q.AuthorID != nil {
		where += " AND `userid`=?"
		args = append(args, *q.AuthorID)
	}
	return where, args
}

func nativeForumMapReply(row nativeCommonRow, q NativeForumReplyQuery) (NativeForumDetailReply, error) {
	var out NativeForumDetailReply
	if !slices.Equal(row.columns, nativeForumDetailReplyColumns) || len(row.values) != len(row.columns) {
		return out, ErrNativeForumDetail
	}
	site, err := bbsHasReplyKey(legacy.TextFromString(row.values[1].String))
	if err != nil || !row.values[1].Valid || site != strconv.FormatInt(q.SiteID, 10) {
		return out, ErrNativeForumDetail
	}
	out.SiteID, out.Nickname, out.Content, out.Date = q.SiteID, row.values[3], row.values[6], row.values[7]
	if out.Date.Valid {
		if _, err := time.Parse("2006-01-02 15:04:05.000000", out.Date.String); err != nil {
			return out, ErrNativeForumDetail
		}
	}
	for n, target := range map[int]*sql.NullInt64{2: &out.AuthorID, 4: &out.ClassID, 8: &out.Reward, 9: &out.Top, 10: &out.Check, 11: &out.Marker, 12: &out.Down, 13: &out.ParentID} {
		value, err := nativeForumDetailNumber(row.values[n])
		if err != nil {
			return out, err
		}
		*target = value
	}
	for n, target := range map[int]*int64{0: &out.ID, 5: &out.PostID} {
		value, err := nativeForumDetailNumber(row.values[n])
		if err != nil || !value.Valid || value.Int64 <= 0 {
			return out, ErrNativeForumDetail
		}
		*target = value.Int64
	}
	expectedTop := int64(0)
	if q.Pinned {
		expectedTop = 1
	}
	// Moving a post does not rewrite the old replies' classid. The original
	// query binds replies by site and post, not this historical optional cell.
	if out.PostID != q.PostID || !out.Check.Valid || out.Check.Int64 != 0 || !out.Top.Valid || out.Top.Int64 != expectedTop || q.AuthorID != nil && (!out.AuthorID.Valid || out.AuthorID.Int64 != *q.AuthorID) {
		return out, ErrNativeForumDetail
	}
	return out, nil
}

func (r NativeForumDetailRepository) ReadReplies(ctx context.Context, q NativeForumReplyQuery) (out NativeForumReplies, err error) {
	if q.SiteID <= 0 || q.ClassID <= 0 || q.PostID <= 0 || q.Page < 1 || q.Page > 1000 || q.Size < 1 || q.Size > 100 || q.AuthorID != nil && *q.AuthorID <= 0 {
		return out, ErrNativeForumDetail
	}
	conn, ctx, columns, close, err := r.open(ctx, false, true)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	post, err := nativeForumReadPost(ctx, conn, NativeForumPostQuery{SiteID: q.SiteID, ClassID: q.ClassID, PostID: q.PostID}, columns, r.Binding)
	if err != nil || post == nil {
		return out, errors.Join(ErrNativeForumDetail, err)
	}
	where, args := nativeForumReplyPredicate(q)
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_bbsre` WHERE "+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	if out.Total < 0 {
		return out, ErrNativeForumDetail
	}
	out.Size, out.Pages = q.Size, out.Total/q.Size
	if out.Total%q.Size != 0 {
		out.Pages++
	}
	out.Page = min(q.Page, max(1, out.Pages))
	direction := "ASC"
	if q.Descending {
		direction = "DESC"
	}
	query := "SELECT " + nativeForumDetailProjection(nativeForumDetailReplyColumns, map[string]bool{"redate": true}) + " FROM `wap_bbsre` WHERE " + where + " ORDER BY `id` " + direction + ",`HangBiaoShi` ASC LIMIT ? OFFSET ?"
	args = append(slices.Clone(args), q.Size, (out.Page-1)*q.Size)
	rows, err := nativeCommonRead(ctx, conn, query, args...)
	if err != nil || int64(len(rows)) > q.Size {
		return out, errors.Join(ErrNativeForumDetail, err)
	}
	for _, row := range rows {
		reply, err := nativeForumMapReply(row, q)
		if err != nil {
			return out, err
		}
		out.Replies = append(out.Replies, reply)
	}
	return out, nil
}

func (r NativeForumDetailRepository) RecordView(ctx context.Context, authorization NativeForumViewAuthorization, before NativeForumPostSnapshot) (out NativeForumViewResult, err error) {
	out.Receipt.Stage = "native forum view counter"
	if !authorization.AdmissionConfirmed || !authorization.ResponsePreflightConfirmed || authorization.SiteID <= 0 || authorization.ClassID <= 0 || authorization.PostID <= 0 || before.binding != r.Binding || before.Post.SiteID != authorization.SiteID || before.Post.ClassID != authorization.ClassID || before.Post.ID != authorization.PostID {
		return out, ErrNativeForumDetail
	}
	mapped, err := nativeForumDetailMap(nativeCommonRow{columns: before.columns, values: before.cells}, before.binding)
	if err != nil || mapped.Post != before.Post {
		return out, ErrNativeForumDetail
	}
	if !authorization.Increment {
		out.Post, out.Receipt.Confirmed = before, true
		return out, nil
	}
	delta, err := nativeForumViewDelta(authorization.DeltaText)
	if err != nil {
		return out, err
	}
	if before.Post.Views.Valid && (delta > 0 && before.Post.Views.Int64 > math.MaxInt64-delta || delta < 0 && before.Post.Views.Int64 < math.MinInt64-delta) {
		return out, ErrNativeForumDetail
	}
	conn, ctx, columns, close, err := r.open(ctx, true, false)
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, close())
		if err != nil && out.Receipt.Attempted {
			out.RetryForbidden = true
		}
	}()
	if !slices.Equal(columns, before.columns) {
		return out, ErrNativeForumDetail
	}
	args := make([]any, len(before.cells)+1)
	args[0] = delta
	for n, cell := range before.cells {
		if cell.Valid {
			args[n+1] = cell.String
		}
	}
	query := "UPDATE `wap_bbs` SET `book_click`=`book_click`+? WHERE " + nativeCountCAS(columns, nativeForumDetailDates)
	out.Receipt.Attempted, out.RetryForbidden = true, true
	written, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return out, err
	}
	out.Receipt.Affected, err = written.RowsAffected()
	if err != nil || out.Receipt.Affected < 0 || out.Receipt.Affected > 1 {
		return out, errors.Join(ErrNativeForumDetail, err)
	}
	fresh, err := nativeForumReadPost(ctx, conn, NativeForumPostQuery{authorization.SiteID, authorization.ClassID, authorization.PostID}, columns, r.Binding)
	if err != nil || fresh == nil {
		return out, errors.Join(ErrNativeForumDetail, err)
	}
	expected := slices.Clone(before.cells)
	if before.Post.Views.Valid {
		expected[slices.Index(columns, "book_click")] = sql.NullString{String: strconv.FormatInt(before.Post.Views.Int64+delta, 10), Valid: true}
	}
	if !slices.Equal(fresh.cells, expected) || before.Post.Views.Valid && delta != 0 && out.Receipt.Affected != 1 {
		return out, ErrNativeForumDetail
	}
	out.Post, out.Receipt.Confirmed, out.RetryForbidden = *fresh, true, false
	return out, nil
}

func nativeForumViewDelta(text string) (int64, error) {
	if text == "" {
		return 1, nil
	}
	digits := text
	if digits[0] == '+' || digits[0] == '-' {
		digits = digits[1:]
	}
	if digits == "" {
		return 0, ErrNativeForumDetail
	}
	for _, digit := range digits {
		if digit < '0' || digit > '9' {
			return 0, ErrNativeForumDetail
		}
	}
	delta, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, errors.Join(ErrNativeForumDetail, err)
	}
	return delta, nil
}
