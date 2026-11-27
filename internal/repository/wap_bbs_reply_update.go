package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPBBSReplyUpdatePending = errors.New("original reply full-model UPDATE storage is pending")

var replyUpdateNames = strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi", ",")

func snapshotWAPBBSReplyUpdate(m *auth.WAPBBSReplyModel) ([]any, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	return []any{m.ID, m.DevID, m.UserID, m.Nickname, m.ClassID, m.BookID, m.Content, m.ReDate, m.MyGetMoney, m.BookTop, m.HangBiaoShi}, nil
}

func planWAPBBSReplyUpdate(values []any) (bbsUpdatePlan, error) {
	fail := func(domain string) (bbsUpdatePlan, error) {
		return bbsUpdatePlan{}, fmt.Errorf("%w: %s", ErrWAPBBSReplyUpdatePending, domain)
	}
	if len(values) != 11 {
		return fail("original eleven parameter slots")
	}
	plan := bbsUpdatePlan{packetBytes: 4096}
	converted, set := make([]any, len(values)), make([]string, len(values)-1)
	for i, value := range values {
		if i > 0 {
			set[i-1] = "`" + replyUpdateNames[i] + "`=?"
		}
		switch i {
		case 1, 3, 6:
			text, ok := value.(legacy.Text)
			if !ok {
				return fail("original text parameter")
			}
			if text == nil {
				converted[i] = nil
				continue
			}
			limit := replyContentUTF16Limit
			if i == 1 {
				limit = 255
			} else if i == 3 {
				limit = 100
			}
			if !replyAddWellFormed(text) || len(text) > limit {
				return fail("NVARCHAR/NTEXT provider/native length domain")
			}
			converted[i] = text.String()
			plan.packetBytes += int64(len(text.String()))*2 + 32
		case 7:
			date, ok := value.(legacy.CLRDateTimeValue)
			if !ok {
				return fail("DateTime parameter")
			}
			text, err := bbsAddDateTime(date, true)
			if err != nil {
				return fail("DateTime provider/SMALLDATETIME native domain")
			}
			converted[i] = text
		default:
			number, ok := value.(int64)
			typ := int32(0)
			if i == 8 || i == 10 {
				typ = 8
			} else if i == 9 {
				typ = 16
			}
			if _, err := replyInt64Provider(number, typ); !ok || err != nil {
				return fail("original integer provider domain")
			}
			converted[i] = number
		}
	}
	plan.args = append(converted[1:], converted[0])
	plan.query = "UPDATE `wap_bbsre` SET " + strings.Join(set, ",") + " WHERE `id`=?"
	return plan, nil
}

func (b *WAPBBSReplyBLL) Update(model *auth.WAPBBSReplyModel) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	values, err := snapshotWAPBBSReplyUpdate(model)
	if err != nil {
		return err
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return ErrWAPBBSReplyUpdatePending
	}
	conn, err := c.CommandDB.Conn(b.ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPBBSReplyUpdate(values)
	if err != nil {
		return err
	}
	if err := guardWAPBBSReplyMutation(ctx, conn, plan.packetBytes); err != nil {
		return err
	}
	// Original void Update ignores affected rows and never reads an allocator.
	_, err = conn.ExecContext(ctx, plan.query, plan.args...)
	return err
}

func guardWAPBBSReplyMutation(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packetBytes >= packet {
		return ErrWAPBBSReplyUpdatePending
	}
	return guardWAPWriteTableMetadata(ctx, conn, "wap_bbsre", replyAddDDLProven, catalog)
}
