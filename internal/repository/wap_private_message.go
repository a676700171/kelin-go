package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPPrivateMessageStoragePending = errors.New("original private message storage adapter pending")

func privateMessagePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPPrivateMessageStoragePending, stage)
}

type WAPPrivateMessageBLL struct {
	connection *WAPBLLConnection
	ctx        context.Context
}

func (r *WAPBLLRuntime) LastPrivateMessageInstance() legacy.Text {
	if r != nil {
		if value := r.messageLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) NewPrivateMessageBLL(ctx context.Context, instance legacy.Text) (*WAPPrivateMessageBLL, error) {
	if r == nil {
		return nil, privateMessagePending("BLL runtime")
	}
	r.messageLast.Store(&instance)
	if r.Resolve == nil {
		return nil, privateMessagePending("DAL connection provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPPrivateMessageBLL{connection: c, ctx: ctx}, nil
}

func (b *WAPPrivateMessageBLL) open() (*sql.Conn, context.Context, context.CancelFunc, error) {
	if b == nil {
		return nil, context.Background(), func() {}, legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return nil, b.ctx, func() {}, privateMessagePending("saved DAL CommandDB")
	}
	conn, err := b.connection.CommandDB.Conn(b.ctx)
	if err != nil {
		return nil, b.ctx, func() {}, err
	}
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	return conn, ctx, cancel, nil
}

// This parser is separate from forum/Visit: only witnessed numeric message
// predicates are translated. Imported binary LIKE is not the original CI_AS.
func privateMessageWhere(source legacy.Text) (string, []any, error) {
	if source == nil {
		return "", nil, privateMessagePending("null procedure WHERE")
	}
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "=<>+-")
	if err != nil {
		return "", nil, privateMessagePending("WHERE tokens")
	}
	if len(tokens) == 0 {
		if len(source.Trim()) == 0 {
			return "", nil, nil
		}
		return "", nil, privateMessagePending("WHERE whitespace")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	var terms []string
	var args []any
	for {
		name := p.ident()
		if name == "title" {
			return "", nil, privateMessagePending("title LIKE Chinese_PRC_CI_AS comparison")
		}
		if !slices.Contains([]string{"siteid", "userid", "touserid", "isnew", "id"}, name) {
			return "", nil, privateMessagePending("WHERE numeric column")
		}
		op := ""
		if p.take("=") {
			op = "="
		} else if p.take("<") {
			op = "<"
			if p.take(">") {
				op = "<>"
			}
		} else {
			return "", nil, privateMessagePending("WHERE operator")
		}
		number, err := p.number()
		if err != nil {
			return "", nil, privateMessagePending("WHERE signed numeric literal")
		}
		terms = append(terms, "`"+name+"`"+op+"CAST(? AS DECIMAL(38,0))")
		args = append(args, number)
		if !p.take("and") {
			break
		}
	}
	if p.pos != len(tokens) {
		return "", nil, privateMessagePending("complete WHERE")
	}
	return " WHERE " + strings.Join(terms, " AND "), args, nil
}

func (b *WAPPrivateMessageBLL) GetListCount(where legacy.Text) (int32, error) {
	// strWhere.Trim executes before ExecuteScalar opens its connection.
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	if where == nil {
		return 0, legacy.ErrCLRNullString
	}
	trimmed := where.Trim()
	conn, ctx, cancel, err := b.open()
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if len(trimmed) == 0 {
		where = legacy.Text{}
	}
	clause, args, err := privateMessageWhere(where)
	if err != nil {
		return 0, err
	}
	var count int64
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(`id`) FROM `wap_message`"+clause, args...).Scan(&count); err != nil {
		return 0, err
	}
	if count < 0 || count > math.MaxInt32 {
		return 0, privateMessagePending("COUNT SQL Int32 overflow")
	}
	return int32(count), nil
}

var privateMessageColumns = strings.Split("id,siteid,userid,nickname,title,content,touserid,tonickname,isnew,issystem,addtime,HangBiaoShi", ",")

const privateMessageProjection = "`id`,`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`,`HangBiaoShi`"

// Fill the complete result before DAL row conversion, as DataAdapter.Fill does.
func privateMessageRows(ctx context.Context, conn *sql.Conn, query string, args ...any) ([][]sql.NullString, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, privateMessageColumns) {
		return nil, privateMessagePending("twelve-column result projection")
	}
	var result [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		result = append(result, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func mapPrivateMessage(cells []sql.NullString, model bool) (*auth.WAPMessageRecord, error) {
	if len(cells) != 12 {
		return nil, privateMessagePending("DAL row width")
	}
	m := auth.NewWAPMessageRecord()
	p := auth.WAPMessageRecordAccessors()
	for i, name := range privateMessageColumns {
		if !model && (name == "tonickname" || name == "HangBiaoShi") {
			continue
		}
		value := cells[i].String // DBNull.ToString is empty, not a null string.
		switch name {
		case "nickname", "title", "content", "tonickname":
			if !utf8.ValidString(value) {
				return nil, privateMessagePending("UTF16 string mapping")
			}
			if err := p.SetText(m, name, legacy.TextFromString(value)); err != nil {
				return nil, err
			}
		case "addtime":
			if model && value == "" {
				continue
			}
			if value == "" {
				return nil, legacy.ErrCLRFormat
			}
			date, err := counterSmallDate(value)
			if err != nil {
				return nil, privateMessagePending("SMALLDATETIME result mapping")
			}
			m.AddTime = date
		default:
			if model && value == "" {
				continue
			}
			number, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
			if err != nil {
				return nil, err
			}
			if err := p.SetNumber(m, name, number); err != nil {
				return nil, err
			}
		}
	}
	return m, nil
}

func (b *WAPPrivateMessageBLL) GetModel(id int64) (*auth.WAPMessageRecord, error) {
	conn, ctx, cancel, err := b.open()
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	data, err := privateMessageRows(ctx, conn, "SELECT "+privateMessageProjection+" FROM `wap_message` WHERE `id`=? LIMIT 1", id)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	return mapPrivateMessage(data[0], true)
}

func (b *WAPPrivateMessageBLL) GetListVo(size, index int64, where, fields, order legacy.Text, total, direction int64) (*auth.WAPMessageList, error) {
	conn, ctx, cancel, err := b.open()
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// Typed SQL parameters are coerced after Open, in their original order.
	t, err := bbsListIntParameter("@TotalCount", total)
	if err != nil {
		return nil, err
	}
	s, err := bbsListIntParameter("@PageSize", size)
	if err != nil {
		return nil, err
	}
	i, err := bbsListIntParameter("@PageIndex", index)
	if err != nil {
		return nil, err
	}
	fields, err = legacy.SQLVarCharCP936(fields)
	if err != nil {
		return nil, err
	}
	order, err = legacy.SQLVarCharCP936(order)
	if err != nil {
		return nil, err
	}
	where, err = legacy.SQLVarCharCP936(where)
	if err != nil {
		return nil, err
	}
	if fields.String() != "*" || order.String() != "id" || fields == nil || order == nil || len(where) > 1000 {
		return nil, privateMessagePending("procedure fields/order/varchar truncation")
	}
	first, last, err := bbsListPageWindow(t, s, i)
	if err != nil {
		return nil, err
	}
	clause, args, err := privateMessageWhere(where)
	if err != nil {
		return nil, err
	}
	forward, reverse := "`id` ASC,`HangBiaoShi` ASC", "`id` DESC,`HangBiaoShi` DESC"
	if direction != 0 {
		forward, reverse = "`id` DESC,`HangBiaoShi` ASC", "`id` ASC,`HangBiaoShi` DESC"
	}
	query := "SELECT * FROM (SELECT * FROM (SELECT " + privateMessageProjection + " FROM `wap_message`" + clause + " ORDER BY " + forward + " LIMIT ?) AS `_message_first` ORDER BY " + reverse + " LIMIT ?) AS `_message_last` ORDER BY " + forward
	data, err := privateMessageRows(ctx, conn, query, append(args, first, last)...)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	list := &auth.WAPMessageList{}
	for _, row := range data {
		m, err := mapPrivateMessage(row, false)
		if err != nil {
			return nil, err
		}
		list.Rows = append(list.Rows, m)
	}
	return list, nil
}

func planPrivateMessageRead(source legacy.Text) (string, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return "", privateMessagePending("read UPDATE tokens")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "wap_message" || !p.take("set") || p.ident() != "isnew" || !p.take("=") || !p.take("0") || !p.take("where") || p.ident() != "id" || !p.take("=") {
		return "", privateMessagePending("read UPDATE shape")
	}
	id, err := p.number()
	if err != nil || p.pos != len(tokens) {
		return "", privateMessagePending("read id-only predicate")
	}
	return "UPDATE `wap_message` SET `isnew`=0 WHERE `id`=" + id, nil
}

func (b *WAPUserBLL) UpdateSQLPrivateMessageRead(ctx context.Context, source legacy.Text) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return privateMessagePending("saved MainBll CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	query, err := planPrivateMessageRead(source)
	if err != nil {
		return err
	}
	if !c.userVisitWriteFoundRows {
		return privateMessagePending("ExecuteQuery matched-row profile")
	}
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packet <= int64(len(query))+4096 {
		return privateMessagePending("read UPDATE connection profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_message", wapBookReplyMessageDDLProven, catalog); err != nil {
		return fmt.Errorf("%w: %w", ErrWAPPrivateMessageStoragePending, err)
	}
	result, err := conn.ExecContext(ctx, query)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n < math.MinInt32 || n > math.MaxInt32 {
		return privateMessagePending("ExecuteQuery Int32 result")
	}
	return nil
}
