package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type privateMessageInsertPlan struct {
	query       string
	args        []any
	packetBytes int64
}

func snapshotPrivateMessageInsert(m *auth.WAPMessageRecord, all bool) ([]any, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	values := []any{m.SiteID, m.UserID, m.Nickname, m.Title, m.Content}
	if all {
		return append(values, m.SiteID), nil
	}
	return append(values, m.ToUserID, m.ToNickname, m.IsNew, m.IsSystem, m.AddTime, m.HangBiaoShi), nil
}

func planPrivateMessageInsert(values []any, all bool) (privateMessageInsertPlan, error) {
	p := privateMessageInsertPlan{packetBytes: 4096}
	width := 11
	if all {
		width = 6
	}
	if len(values) != width {
		return p, privateMessagePending("original message typed parameter width")
	}
	for i, value := range values {
		switch v := value.(type) {
		case legacy.Text:
			if v == nil {
				p.args = append(p.args, nil)
				continue
			}
			limit := replyContentUTF16Limit
			if i == 2 || i == 6 {
				limit = 50
			}
			if !replyAddWellFormed(v) || len(v) > limit {
				return p, privateMessagePending("NVARCHAR/NTEXT length/surrogate/failed identity domain")
			}
			p.args = append(p.args, v.String())
			p.packetBytes += int64(len(v.String()))*2 + 32
		case int64:
			if !all && (i == 7 || i == 8) && (v < math.MinInt16 || v > math.MaxInt16) {
				return p, privateMessagePending("SmallInt provider conversion")
			}
			if !all && i == 10 && (v < math.MinInt32 || v > math.MaxInt32) {
				return p, privateMessagePending("Int32 provider conversion")
			}
			p.args = append(p.args, v)
		case legacy.CLRDateTimeValue:
			date, err := replySmallDateTime(v)
			if err != nil {
				return p, privateMessagePending("DateTime to SMALLDATETIME conversion")
			}
			p.args = append(p.args, date)
		default:
			return p, privateMessagePending("original message typed parameter type")
		}
	}
	if all {
		// Keep all six parameters and the original seven business columns.
		// Only the omitted SMALLDATETIME GETDATE default needs SQL adaptation;
		// isnew/tonickname/HangBiaoShi retain their original database defaults.
		p.query = "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`,`addtime`) SELECT ?,?,?,?,?,`userid`,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + " FROM `user` WHERE `siteid`=?"
	} else {
		p.query = "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?,?,?)"
	}
	return p, nil
}

func guardPrivateMessageMutation(ctx context.Context, conn *sql.Conn, packetBytes int64, defaultClock bool) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packetBytes >= packet {
		return privateMessagePending("message mutation session/packet profile")
	}
	if defaultClock {
		return guardWAPVisitWrite(ctx, conn, "wap_message", wapBookReplyMessageDDLProven)
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_message", wapBookReplyMessageDDLProven, catalog); err != nil {
		return fmt.Errorf("%w: %w", ErrWAPPrivateMessageStoragePending, err)
	}
	return nil
}

func (b *WAPPrivateMessageBLL) insert(m *auth.WAPMessageRecord, all bool) (int64, error) {
	// DAL model getter/parameter assignments precede ExecuteScalar/Open.
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	values, err := snapshotPrivateMessageInsert(m, all)
	if err != nil {
		return 0, err
	}
	conn, ctx, cancel, err := b.open()
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	p, err := planPrivateMessageInsert(values, all)
	if err != nil {
		return 0, err
	}
	if err := guardPrivateMessageMutation(ctx, conn, p.packetBytes, all); err != nil {
		return 0, err
	}
	if _, err := conn.ExecContext(ctx, p.query, p.args...); err != nil {
		return 0, err
	}
	// A no-trigger INSERT has no scalar result: original Add/AddALL return1,
	// even a zero-match INSERT SELECT. Never substitute generated identity.
	return 1, nil
}

func (b *WAPPrivateMessageBLL) Add(m *auth.WAPMessageRecord) (int64, error) {
	return b.insert(m, false)
}
func (b *WAPPrivateMessageBLL) AddALL(m *auth.WAPMessageRecord) (int64, error) {
	return b.insert(m, true)
}

func planPrivateMessageDelete(source legacy.Text) (string, []any, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "=<>+-")
	if err != nil {
		return "", nil, privateMessagePending("message DELETE tokens")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("delete") || !p.take("from") || p.ident() != "wap_message" || !p.take("where") {
		return "", nil, privateMessagePending("message DELETE shape")
	}
	var terms, shape []string
	var args []any
	for {
		name := p.ident()
		if !slices.Contains([]string{"siteid", "touserid", "id", "isnew"}, name) {
			return "", nil, privateMessagePending("message DELETE column")
		}
		op := "="
		if !p.take("=") {
			if !p.take("<") {
				return "", nil, privateMessagePending("message DELETE operator")
			}
			op = "<"
		}
		n, err := p.number()
		if err != nil {
			return "", nil, privateMessagePending("message DELETE numeric literal")
		}
		if name == "isnew" && (n != "2" || (op != "=" && op != "<")) {
			return "", nil, privateMessagePending("message DELETE inbox type")
		}
		shape = append(shape, name+op)
		terms = append(terms, "`"+name+"`"+op+"CAST(? AS DECIMAL(38,0))")
		args = append(args, n)
		if !p.take("and") {
			break
		}
	}
	signature := strings.Join(shape, ",")
	if p.pos != len(tokens) || !slices.Contains([]string{"siteid=,touserid=,id=", "siteid=,isnew=,touserid=", "siteid=,isnew<,touserid="}, signature) {
		return "", nil, privateMessagePending("complete original message DELETE predicate")
	}
	return "DELETE FROM `wap_message` WHERE " + strings.Join(terms, " AND "), args, nil
}

func (b *WAPUserBLL) DeleteSQLPrivateMessage(ctx context.Context, source legacy.Text) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return privateMessagePending("saved message DELETE MainBll")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	q, args, err := planPrivateMessageDelete(source)
	if err != nil {
		return err
	}
	if !c.userVisitWriteFoundRows {
		return privateMessagePending("ExecuteQuery matched-row connector")
	}
	if err := guardPrivateMessageMutation(ctx, conn, int64(len(q))+4096, false); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n < math.MinInt32 || n > math.MaxInt32 {
		return privateMessagePending("message DELETE ExecuteQuery Int32 result")
	}
	return nil
}
