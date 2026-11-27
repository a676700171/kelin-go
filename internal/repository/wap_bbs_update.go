package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPBBSUpdateStoragePending = errors.New("original forum full-model UPDATE storage is pending")

func bbsUpdatePending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSUpdateStoragePending, name)
}

var bbsUpdateNames = strings.Split("id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,ischeck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,viewtype,viewmoney,HangBiaoShi,freeMoney,freeLeftMoney,freeRule", ",")

type bbsUpdateValues []any

type bbsUpdatePlan struct {
	query       string
	args        []any
	packetBytes int64
}

// DAL assigns the id parameter first, before opening DbHelper's connection.
func snapshotWAPBBSUpdate(m *auth.WAPBBSModel) (bbsUpdateValues, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	return bbsUpdateValues{m.ID, m.UserID, m.BookClassID, m.BookTitle, m.BookAuthor, m.BookPub, m.BookContent, m.BookRe, m.BookClick, m.BookDate, m.BookGood, m.BookTop, m.SysID, m.ReDate, m.ReShow, m.Suport, m.Oppose, m.Topic, m.IsLock, m.IsCheck, m.IsVote, m.WhyLock, m.SendMoney, m.HasMoney, m.IsDown, m.SmallType, m.ViewType, m.ViewMoney, m.HangBiaoShi, m.FreeMoney, m.FreeLeftMoney, m.FreeRule}, nil
}

func planWAPBBSUpdate(values bbsUpdateValues) (bbsUpdatePlan, error) {
	if len(values) != 32 {
		return bbsUpdatePlan{}, bbsUpdatePending("original32 parameter count")
	}
	plan := bbsUpdatePlan{packetBytes: 4096}
	converted := make([]any, len(values))
	assignments := make([]string, 31)
	for i, value := range values {
		valid := false
		switch i {
		case 3, 4, 5, 6, 21, 31:
			_, valid = value.(legacy.Text)
		case 9, 13:
			_, valid = value.(legacy.CLRDateTimeValue)
		default:
			_, valid = value.(int64)
		}
		if !valid {
			return bbsUpdatePlan{}, bbsUpdatePending("original typed parameter slot")
		}
		if i > 0 {
			assignments[i-1] = "`" + bbsUpdateNames[i] + "`=?"
		}
		switch v := value.(type) {
		case legacy.Text:
			// DbHelper's parameter attachment converts a null Value to DBNull.
			if v == nil {
				converted[i] = nil
				continue
			}
			limit := replyContentUTF16Limit
			switch i {
			case 3:
				limit = 200
			case 4, 5:
				limit = 50
			}
			if !replyAddWellFormed(v) || len(v) > limit {
				return bbsUpdatePlan{}, bbsUpdatePending("NVARCHAR/NTEXT length or surrogate native error domain")
			}
			converted[i] = v.String()
			plan.packetBytes += int64(len(v.String()))*2 + 32
		case legacy.CLRDateTimeValue:
			// Both parameters are DATETIME; the book_date column is SMALLDATETIME.
			text, err := bbsAddDateTime(v, i == 9)
			if err != nil {
				return bbsUpdatePlan{}, bbsUpdatePending("DateTime provider/stored-column native error domain")
			}
			converted[i] = text
		case int64:
			sqlType := int32(0)
			switch i {
			case 10, 11, 14, 20, 22, 23, 28:
				sqlType = 8
			case 18, 19, 24:
				sqlType = 16
			}
			if _, err := replyInt64Provider(v, sqlType); err != nil {
				return bbsUpdatePlan{}, bbsUpdatePending("Int32/SmallInt provider overflow")
			}
			if i == 26 && (v < math.MinInt16 || v > math.MaxInt16) {
				return bbsUpdatePlan{}, bbsUpdatePending("viewtype BIGINT-to-SMALLINT native error domain")
			}
			converted[i] = v
		default:
			return bbsUpdatePlan{}, bbsUpdatePending("original typed parameter")
		}
	}
	plan.args = append(converted[1:], converted[0])
	plan.query = "UPDATE `wap_bbs` SET " + strings.Join(assignments, ",") + " WHERE `id`=?"
	return plan, nil
}

const bbsUpdateSessionSQL = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"

func guardWAPBBSUpdate(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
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
		return bbsUpdatePending("strict/autocommit/UTF8/packet profile")
	}
	return guardWAPWriteTableMetadata(ctx, conn, "wap_bbs", wapBBSXiNuHanDDLProven, catalog)
}

func (b *WAPBBSListBLL) Update(model *auth.WAPBBSModel) error {
	c, err := b.connection()
	if err != nil {
		return err
	}
	values, err := snapshotWAPBBSUpdate(model)
	if err != nil {
		return err
	}
	if c == nil || c.CommandDB == nil {
		return bbsUpdatePending("saved BBS DAL command pool")
	}
	conn, err := c.CommandDB.Conn(b.ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPBBSUpdate(values)
	if err != nil {
		return err
	}
	if err := guardWAPBBSUpdate(ctx, conn, plan.packetBytes); err != nil {
		return err
	}
	// Original DAL Update is void. It ignores row counts and does not read identity.
	_, err = conn.ExecContext(ctx, plan.query, plan.args...)
	return err
}
