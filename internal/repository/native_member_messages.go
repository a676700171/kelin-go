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

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeMemberMessageRepository struct {
	Pool NativeAdminDirectPool
	// Complete actual SHOW CREATE TABLE captures, supplied by parent.
	Schema map[string]string
	// Actual SHOW CREATE TABLE identity for the optional source code module.
	// Core message admission does not invent or require a nonexistent code row.
	CodeTable string
}
type NativeMemberMessageRecord struct {
	Message   *auth.WAPMessageRecord
	HeadImage legacy.Text
}
type NativeMemberMessageQuery struct {
	Scope                 auth.NativeMemberMessageScope
	Outbox                bool
	System                *int64
	Key                   legacy.Text
	Page, Size            int64
	TotalHint             *int64
	RawPage, RawTotalHint *legacy.Text
	// Production calls the actual native GetPageLink producer at the original
	// point before GetListVo. This is not an injected presentation placeholder.
	BeforeRows func(total, size, page int64) error
}
type NativeMemberMessagePage struct {
	Rows                                                                                              []NativeMemberMessageRecord
	RowsNull                                                                                          bool
	Total, Page, Pages, Size                                                                          int64
	TotalRead, PageRead, PaginationReady, RowsRead, SystemUnreadRead, SystemTitleRead, SystemTimeRead bool
	SystemUnread                                                                                      int64
	SystemTitle                                                                                       legacy.Text
	SystemTime                                                                                        *legacy.CLRDateTimeValue
}
type NativeMemberMessageDelete struct {
	Scope            auth.NativeMemberMessageScope
	ID, PeerID       int64
	Operation, Types string
	System           *string
}

var nativeMessageTables = []string{"wap_message", "user", "class", "wap_friends", "user_lock", "fcount", "wap_action", "wap_banklog"}
var nativeMessageIdentityDDL = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

func (r NativeMemberMessageRepository) table(name string) (string, error) {
	if !nativeAdminDirectBindingValid(r.Pool.Binding) || !slices.Contains(nativeMessageTables, name) && name != "wap3_ModelFunc" && name != "wap3_modelfunc" && name != "wap2_mobile_ua" || strings.ContainsAny(r.Pool.Binding.Schema, "`\x00\\/") {
		return "", auth.ErrNativeMemberMessage
	}
	return "`" + r.Pool.Binding.Schema + "`.`" + name + "`", nil
}
func (r NativeMemberMessageRepository) open(ctx context.Context, write bool, tables ...string) (*sql.Conn, context.Context, func() error, error) {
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
	for _, name := range tables {
		qualified, e := r.table(name)
		if e != nil {
			return nil, ctx, func() error { return nil }, errors.Join(e, close())
		}
		expected := r.Schema[name]
		var got, ddl string
		if expected == "" || !strings.HasPrefix(expected, "CREATE TABLE `"+name+"` (") || !strings.Contains(expected, "ENGINE=InnoDB") {
			return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberMessage, close())
		}
		if e := conn.QueryRowContext(ctx, "SHOW CREATE TABLE "+qualified).Scan(&got, &ddl); e != nil {
			return nil, ctx, func() error { return nil }, errors.Join(e, close())
		}
		if got != name || nativeMessageIdentityDDL.ReplaceAllString(ddl, "") != nativeMessageIdentityDDL.ReplaceAllString(expected, "") {
			return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberMessage, close())
		}
		if name == "wap_message" && !nativeMessageDDLProven(ddl) {
			return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberMessage, close())
		}
		if name == "wap_banklog" && !nativeBankLogDDLProven(ddl) {
			return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberMessage, close())
		}
		if write {
			var effects int64
			query := "SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE=?) + (SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=? AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=? AND REFERENCED_TABLE_NAME=?))"
			if e := conn.QueryRowContext(ctx, query, r.Pool.Binding.Schema, name, r.Pool.Binding.Schema, name, r.Pool.Binding.Schema, name).Scan(&effects); e != nil {
				return nil, ctx, func() error { return nil }, errors.Join(e, close())
			}
			if effects != 0 {
				return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberMessage, close())
			}
		}
	}
	return conn, ctx, close, nil
}
func nativeMessageScopeValid(s auth.NativeMemberMessageScope) bool {
	return s.SiteID > 0 && s.UserID > 0 && s.ClassID >= 0
}

func nativeMessageProjection(alias string) string {
	fields := make([]string, len(privateMessageColumns))
	for i, name := range privateMessageColumns {
		fields[i] = alias + ".`" + name + "`"
		if name == "addtime" {
			fields[i] = "DATE_FORMAT(" + fields[i] + ",'%Y-%m-%d %H:%i:%s') AS `addtime`"
		}
	}
	return strings.Join(fields, ",")
}
func nativeMessageMap(row nativeCommonRow, model bool) (NativeMemberMessageRecord, error) {
	columns := privateMessageColumns
	if !model {
		columns = append(slices.Clone(columns), "headimg")
	}
	if !slices.Equal(row.columns, columns) || len(row.values) != len(columns) {
		return NativeMemberMessageRecord{}, auth.ErrNativeMemberMessage
	}
	m, err := mapPrivateMessage(row.values[:12], model)
	if err != nil {
		return NativeMemberMessageRecord{}, err
	}
	out := NativeMemberMessageRecord{Message: m}
	if !model {
		out.HeadImage = legacy.TextFromString(row.values[12].String)
	}
	return out, nil
}
func (r NativeMemberMessageRepository) ReadMessage(ctx context.Context, scope auth.NativeMemberMessageScope, id int64) (out *auth.WAPMessageRecord, err error) {
	if !nativeMessageScopeValid(scope) || id < 0 {
		return nil, auth.ErrNativeMemberMessage
	}
	conn, ctx, close, err := r.open(ctx, false, "wap_message")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_message")
	rows, e := nativeCommonRead(ctx, conn, "SELECT "+nativeMessageProjection("m")+" FROM "+table+" m WHERE m.`siteid`=? AND m.`id`=? AND (m.`userid`=? OR m.`touserid`=?) LIMIT 2", scope.SiteID, id, scope.UserID, scope.UserID)
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if len(rows) != 1 {
		return nil, auth.ErrNativeMemberMessage
	}
	item, e := nativeMessageMap(rows[0], true)
	if e != nil {
		return nil, e
	}
	return item.Message, nil
}
func nativeMessageListWhere(q NativeMemberMessageQuery) (string, []any, error) {
	if !nativeMessageScopeValid(q.Scope) || q.Key == nil {
		return "", nil, auth.ErrNativeMemberMessage
	}
	where := "m.`siteid`=? AND m.`touserid`=? AND m.`isnew`<2"
	if q.Outbox {
		where = "m.`siteid`=? AND m.`touserid`=? AND m.`isnew`=2"
	}
	args := []any{q.Scope.SiteID, q.Scope.UserID}
	if q.System != nil {
		where += " AND m.`issystem`=?"
		args = append(args, *q.System)
	}
	return where, args, nil
}

func nativeMessageCountInt32(value int64) (int64, error) {
	// Latest DAL returns int.Parse(ExecuteScalar(count(id)).ToString()), not
	// long. Outside this domain needs actual source COUNT/session overflow
	// evidence; do not synthesize SQL8115 or expose a successfully assigned long.
	if value < 0 || value > math.MaxInt32 {
		return 0, fmt.Errorf("%w: original GetListCount Int32 scalar domain unqualified", auth.ErrNativeMemberMessage)
	}
	return value, nil
}
func (r NativeMemberMessageRepository) ReadMessagePage(ctx context.Context, q NativeMemberMessageQuery) (out NativeMemberMessagePage, err error) {
	out = NativeMemberMessagePage{RowsNull: true, Page: 1, Size: 10}
	if q.Size < math.MinInt32 || q.Size > math.MaxInt32 {
		return out, legacy.ErrCLROverflow
	}
	out.Size = q.Size
	if q.Size < 0 {
		return out, auth.ErrNativeMemberMessage
	}
	where, args, err := nativeMessageListWhere(q)
	if err != nil {
		return out, err
	}
	if q.RawTotalHint != nil && len(*q.RawTotalHint) > 0 {
		value, e := legacy.ParseCLRInt64ZhCN(*q.RawTotalHint)
		if e != nil {
			return out, e
		}
		q.TotalHint = &value
	}
	if q.TotalHint != nil {
		out.Total = *q.TotalHint
		out.TotalRead = true
	}
	conn, ctx, close, err := r.open(ctx, false, "wap_message", "user")
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_message")
	users, _ := r.table("user")
	// Count/filter comes from the original base table, not from JOIN row count.
	// The captured source view is joined only for the current presentation page.
	query := "SELECT " + nativeMessageProjection("m") + " FROM " + table + " m WHERE " + where + " ORDER BY m.`id` DESC,m.`HangBiaoShi` ASC"
	var selected []nativeCommonRow
	selectedRead := false
	readSelected := func() error {
		if selectedRead {
			return nil
		}
		var matches func(sql.NullString) (bool, error)
		if len(q.Key.Trim()) > 0 {
			bundle, pattern, e := nativeMessageTitlePattern(q, true)
			if e != nil {
				return e
			}
			matches = func(cell sql.NullString) (bool, error) { return nativeMessageTitleMatches(cell, bundle, pattern) }
		}
		rows, e := nativeCommonRead(ctx, conn, query, args...)
		if e != nil {
			return e
		}
		for _, row := range rows {
			if !slices.Equal(row.columns, privateMessageColumns) || len(row.values) != 12 {
				return auth.ErrNativeMemberMessage
			}
			if matches != nil {
				match, e := matches(row.values[4])
				if e != nil {
					return e
				}
				if !match {
					continue
				}
			}
			selected = append(selected, row)
		}
		selectedRead = true
		return nil
	}
	if !out.TotalRead {
		if len(q.Key.Trim()) > 0 {
			bundle, pattern, e := nativeMessageTitlePattern(q, false)
			if e != nil {
				return out, e
			}
			rows, e := nativeCommonRead(ctx, conn, "SELECT m.`title` AS `title` FROM "+table+" m WHERE "+where, args...)
			if e != nil {
				return out, e
			}
			count := int64(0)
			for _, row := range rows {
				if !slices.Equal(row.columns, []string{"title"}) || len(row.values) != 1 {
					return out, auth.ErrNativeMemberMessage
				}
				match, e := nativeMessageTitleMatches(row.values[0], bundle, pattern)
				if e != nil {
					return out, e
				}
				if match {
					count++
				}
			}
			value, e := nativeMessageCountInt32(count)
			if e != nil {
				return out, e
			}
			out.Total = value
		} else {
			var count int64
			if e := conn.QueryRowContext(ctx, "SELECT COUNT(m.`id`) FROM "+table+" m WHERE "+where, args...).Scan(&count); e != nil {
				return out, e
			}
			value, e := nativeMessageCountInt32(count)
			if e != nil {
				return out, e
			}
			out.Total = value
		}
		out.TotalRead = true
	}
	if out.Total < 0 {
		return out, auth.ErrNativeMemberMessage
	}
	page := q.Page
	if q.RawPage != nil {
		page = 1
		if len(*q.RawPage) > 0 {
			page, err = legacy.ParseCLRInt64ZhCN(*q.RawPage)
			if err != nil {
				return out, err
			}
		}
	}
	out.Page = page
	out.PageRead = true
	checked, e := auth.WAPCheckCurrentPage(out.Total, q.Size, out.Page)
	if e != nil {
		return out, e
	}
	out.Page = checked
	out.Pages = out.Total / q.Size
	if out.Total%q.Size != 0 {
		out.Pages++
	}
	if q.BeforeRows != nil {
		if e := q.BeforeRows(out.Total, q.Size, out.Page); e != nil {
			return out, e
		}
		out.PaginationReady = true
	}
	if out.Total > math.MaxInt32 || out.Page < math.MinInt32 || out.Page > math.MaxInt32 {
		return out, legacy.ErrCLROverflow
	}
	first, last, e := bbsListPageWindow(int32(out.Total), int32(q.Size), int32(out.Page))
	if e != nil {
		return out, e
	}
	if e := readSelected(); e != nil {
		return out, e
	}
	end := min(int64(first), int64(len(selected)))
	start := max(int64(0), end-int64(last))
	pageRowsComplete := make([]NativeMemberMessageRecord, 0, end-start)
	// Original GetListVo converts only the current stored-procedure page. A
	// malformed off-page row must not prevent the current page from opening.
	for _, row := range selected[start:end] {
		id, e := strconv.ParseInt(row.values[0].String, 10, 64)
		if e != nil {
			return out, e
		}
		pageRows, e := nativeCommonRead(ctx, conn, "SELECT "+nativeMessageProjection("m")+",u.`headimg` AS `headimg` FROM "+table+" m LEFT JOIN "+users+" u ON u.`userid`=m.`userid` AND u.`siteid`=m.`siteid` WHERE m.`siteid`=? AND m.`id`=?", q.Scope.SiteID, id)
		if e != nil {
			return out, e
		}
		if len(pageRows) != 1 || len(pageRows[0].values) != 13 || !slices.Equal(pageRows[0].values[:12], row.values) {
			return out, auth.ErrNativeMemberMessage
		}
		item, e := nativeMessageMap(pageRows[0], false)
		if e != nil {
			return out, e
		}
		pageRowsComplete = append(pageRowsComplete, item)
	}
	// Original listVo assignment occurs only after the complete GetListVo call;
	// a mapper failure cannot expose a partial prefix as a non-null list.
	if len(pageRowsComplete) > 0 {
		out.Rows = pageRowsComplete
		out.RowsNull = false
	}
	out.RowsRead = true
	var unread int64
	if e := conn.QueryRowContext(ctx, "SELECT COUNT(`id`) FROM "+table+" WHERE `siteid`=? AND `touserid`=? AND `issystem`=1 AND `isnew`=1", q.Scope.SiteID, q.Scope.UserID).Scan(&unread); e != nil {
		return out, e
	}
	unread, e = nativeMessageCountInt32(unread)
	if e != nil {
		return out, e
	}
	out.SystemUnread = unread
	out.SystemUnreadRead = true
	latest, e := nativeCommonRead(ctx, conn, "SELECT m.`title`,DATE_FORMAT(m.`addtime`,'%Y-%m-%d %H:%i:%s') AS `addtime` FROM "+table+" m WHERE m.`siteid`=? AND m.`touserid`=? AND m.`issystem`=1 ORDER BY m.`id` DESC LIMIT 1", q.Scope.SiteID, q.Scope.UserID)
	if e != nil {
		return out, e
	}
	if len(latest) > 0 {
		if len(latest) != 1 || !slices.Equal(latest[0].columns, []string{"title", "addtime"}) || len(latest[0].values) != 2 {
			return out, auth.ErrNativeMemberMessage
		}
		out.SystemTitle = legacy.TextFromString(latest[0].values[0].String)
		out.SystemTitleRead = true
		value := latest[0].values[1].String
		if value == "" {
			return out, legacy.ErrCLRFormat
		}
		date, e := counterSmallDate(value)
		if e != nil {
			return out, privateMessagePending("SMALLDATETIME result mapping")
		}
		out.SystemTime = &date
		out.SystemTimeRead = true
	}
	return out, nil
}
func (r NativeMemberMessageRepository) ReadMessageDialogue(ctx context.Context, scope auth.NativeMemberMessageScope, peer, system int64) (out []NativeMemberMessageRecord, err error) {
	if !nativeMessageScopeValid(scope) || peer < 0 {
		return nil, auth.ErrNativeMemberMessage
	}
	conn, ctx, close, err := r.open(ctx, false, "wap_message", "user")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_message")
	users, _ := r.table("user")
	query := "SELECT " + nativeMessageProjection("m") + ",u.`headimg` AS `headimg` FROM " + table + " m LEFT JOIN " + users + " u ON u.`userid`=m.`userid` AND u.`siteid`=m.`siteid` WHERE m.`siteid`=? AND m.`isnew`<2 AND m.`issystem`=? AND ((m.`touserid`=? AND m.`userid`=?) OR (m.`touserid`=? AND m.`userid`=?)) ORDER BY m.`id` DESC LIMIT 30"
	rows, e := nativeCommonRead(ctx, conn, query, scope.SiteID, system, scope.UserID, peer, peer, scope.UserID)
	if e != nil {
		return nil, e
	}
	out = make([]NativeMemberMessageRecord, 0, len(rows))
	for _, row := range rows {
		item, e := nativeMessageMap(row, false)
		if e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	return out, nil
}
func (r NativeMemberMessageRepository) scalar(ctx context.Context, tables []string, query string, args ...any) (value int64, err error) {
	conn, ctx, close, err := r.open(ctx, false, tables...)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	err = conn.QueryRowContext(ctx, query, args...).Scan(&value)
	return
}
func (r NativeMemberMessageRepository) MessageRecipientExists(ctx context.Context, scope auth.NativeMemberMessageScope, target legacy.Text) (bool, error) {
	if !nativeMessageScopeValid(scope) {
		return false, auth.ErrNativeMemberMessage
	}
	numeric, e := auth.NativeMemberMessageIsNumeric(target)
	if e != nil {
		return false, e
	}
	if !numeric {
		return false, nil
	}
	id, e := legacy.ParseCLRInt64ZhCN(target)
	if e != nil {
		return false, e
	}
	table, e := r.table("user")
	if e != nil {
		return false, e
	}
	n, e := r.scalar(ctx, []string{"user"}, "SELECT COUNT(*) FROM "+table+" WHERE `siteid`=? AND `userid`=?", scope.SiteID, id)
	return n > 0, e
}
func (r NativeMemberMessageRepository) MessageRecipientBlocked(ctx context.Context, scope auth.NativeMemberMessageScope, target legacy.Text) (bool, error) {
	if !nativeMessageScopeValid(scope) {
		return false, auth.ErrNativeMemberMessage
	}
	numeric, e := auth.NativeMemberMessageIsNumeric(target)
	if e != nil {
		return false, e
	}
	if !numeric {
		return false, nil
	}
	id, e := legacy.ParseCLRInt64ZhCN(target)
	if e != nil {
		return false, e
	}
	table, e := r.table("wap_friends")
	if e != nil {
		return false, e
	}
	n, e := r.scalar(ctx, []string{"wap_friends"}, "SELECT COUNT(*) FROM "+table+" WHERE `siteid`=? AND `userid`=? AND `frienduserid`=? AND `friendtype`=1", scope.SiteID, id, scope.UserID)
	return n > 0, e
}
func (r NativeMemberMessageRepository) MessageCountToday(ctx context.Context, scope auth.NativeMemberMessageScope) (int64, error) {
	if !nativeMessageScopeValid(scope) {
		return 0, auth.ErrNativeMemberMessage
	}
	table, e := r.table("wap_message")
	if e != nil {
		return 0, e
	}
	n, e := r.scalar(ctx, []string{"wap_message"}, "SELECT COUNT(`id`) FROM "+table+" WHERE DATEDIFF(CURRENT_DATE(),`addtime`)<1 AND `siteid`=? AND `userid`=? AND `isnew`=1", scope.SiteID, scope.UserID)
	if e != nil {
		return 0, e
	}
	if n > math.MaxInt32 {
		return 0, auth.ErrNativeMemberMessage
	}
	return n, nil
}
func (r NativeMemberMessageRepository) MessageClassAdmin(ctx context.Context, scope auth.NativeMemberMessageScope) (bool, error) {
	if !nativeMessageScopeValid(scope) {
		return false, auth.ErrNativeMemberMessage
	}
	table, e := r.table("class")
	if e != nil {
		return false, e
	}
	n, e := r.scalar(ctx, []string{"class"}, "SELECT COUNT(*) FROM "+table+" WHERE `userid`=? AND `adminusername` IS NOT NULL AND `adminusername`<>'' AND CONCAT('|',`adminusername`,'|') LIKE ?", scope.SiteID, "%|"+strconv.FormatInt(scope.UserID, 10)+"|%")
	return n > 0, e
}
func (r NativeMemberMessageRepository) MessageImports(ctx context.Context, scope auth.NativeMemberMessageScope, who string) (out legacy.Text, err error) {
	if !nativeMessageScopeValid(scope) || who != "admin" && who != "friend" {
		return nil, auth.ErrNativeMemberMessage
	}
	name := "class"
	field := "adminusername"
	where := "`userid`=? AND `adminusername`<>'' AND `adminusername` IS NOT NULL"
	args := []any{scope.SiteID}
	if who == "friend" {
		name = "wap_friends"
		field = "frienduserid"
		where = "`siteid`=? AND `userid`=? AND `friendtype`=0"
		args = append(args, scope.UserID)
	}
	conn, ctx, close, err := r.open(ctx, false, name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table(name)
	// Original helper has no ORDER BY and preserves duplicates/trailing dot.
	rows, e := conn.QueryContext(ctx, "SELECT `"+field+"` FROM "+table+" WHERE "+where, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var b strings.Builder
	count := 0
	for rows.Next() {
		count++
		if count > 1 {
			return nil, fmt.Errorf("%w: original unsorted import order needs source-engine evidence", auth.ErrNativeMemberMessage)
		}
		var text sql.NullString
		if e := rows.Scan(&text); e != nil {
			return nil, e
		}
		b.WriteString(text.String)
		b.WriteByte('.')
	}
	if e := rows.Err(); e != nil {
		return nil, e
	}
	value := b.String()
	if who == "admin" {
		value = strings.ReplaceAll(value, "|", ".")
	}
	return legacy.TextFromString(value), nil
}
