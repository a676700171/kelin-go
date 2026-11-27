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

var ErrWAPBBSAddStoragePending = errors.New("original forum post INSERT storage is pending")

func bbsAddStoragePending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSAddStoragePending, name)
}

var bbsAddNames = strings.Split("userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,ischeck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,HangBiaoShi,viewtype,viewmoney,freeMoney,freeLeftMoney,freeRule", ",")

type bbsAddPlan struct {
	query       string
	args        []any
	packetBytes int64
}

func bbsAddDateTime(value legacy.CLRDateTimeValue, small bool) (string, error) {
	if small {
		return replySmallDateTime(value)
	}
	day, clock, err := replySQLDateTime300(value)
	if err != nil {
		return "", err
	}
	seconds := replyCivilTicks(1900, 1, 1)/10000000 - 62135596800 + day*86400
	milliseconds := (clock*1000 + 150) / 300
	return time.Unix(seconds, milliseconds*1000000).UTC().Format("2006-01-02 15:04:05.000"), nil
}

func planWAPBBSAdd(m *auth.WAPBBSModel) (bbsAddPlan, error) {
	if m == nil {
		return bbsAddPlan{}, legacy.ErrCLRNullString
	}
	values := []any{m.UserID, m.BookClassID, m.BookTitle, m.BookAuthor, m.BookPub, m.BookContent, m.BookRe, m.BookClick, m.BookDate, m.BookGood, m.BookTop, m.SysID, m.ReDate, m.ReShow, m.Suport, m.Oppose, m.Topic, m.IsLock, m.IsCheck, m.IsVote, m.WhyLock, m.SendMoney, m.HasMoney, m.IsDown, m.SmallType, m.HangBiaoShi, m.ViewType, m.ViewMoney, m.FreeMoney, m.FreeLeftMoney, m.FreeRule}
	plan := bbsAddPlan{packetBytes: 4096}
	columns := make([]string, len(bbsAddNames))
	for i, value := range values {
		columns[i] = "`" + bbsAddNames[i] + "`"
		switch v := value.(type) {
		case legacy.Text:
			if v == nil {
				plan.args = append(plan.args, nil)
				continue
			}
			limit := replyContentUTF16Limit
			switch i {
			case 2:
				limit = 200
			case 3, 4:
				limit = 50
			}
			if !replyAddWellFormed(v) || len(v) > limit {
				return bbsAddPlan{}, bbsAddStoragePending("NVARCHAR/NTEXT length, surrogate or failed-INSERT identity domain")
			}
			text := v.String()
			plan.args = append(plan.args, text)
			plan.packetBytes += int64(len(text))*2 + 32
		case legacy.CLRDateTimeValue:
			text, err := bbsAddDateTime(v, i == 8)
			if err != nil {
				return bbsAddPlan{}, bbsAddStoragePending("DateTime provider/INSERT error domain")
			}
			plan.args = append(plan.args, text)
		case int64:
			sqlType := int32(0)
			switch i {
			case 9, 10, 13, 19, 21, 22, 25:
				sqlType = 8
			case 17, 18, 23:
				sqlType = 16
			}
			if _, err := replyInt64Provider(v, sqlType); err != nil {
				return bbsAddPlan{}, bbsAddStoragePending("Int32/SmallInt provider overflow")
			}
			if i == 26 && (v < math.MinInt16 || v > math.MaxInt16) {
				return bbsAddPlan{}, bbsAddStoragePending("viewtype BIGINT-to-SMALLINT failed-INSERT domain")
			}
			plan.args = append(plan.args, v)
		default:
			return bbsAddPlan{}, bbsAddStoragePending("original typed parameter")
		}
	}
	plan.query = "INSERT INTO `wap_bbs` (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", 31), ",") + ")"
	return plan, nil
}

func guardWAPBBSAdd(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		return err
	}
	var mode, zone, client, connection, results, catalog, roles string
	var auto, increment, offset, packet int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.auto_increment_increment,@@session.auto_increment_offset,@@session.max_allowed_packet").Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &increment, &offset, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || increment != 1 || offset != 1 || packetBytes >= packet {
		return bbsAddStoragePending("strict/autocommit/UTF8/identity/packet profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_bbs", bookAddDDLProven, catalog); err != nil {
		return err
	}
	var allocator sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbs' AND TABLE_TYPE='BASE TABLE'").Scan(&allocator); err != nil {
		return err
	}
	if !allocator.Valid || allocator.Int64 <= 0 || allocator.Int64 >= math.MaxInt64 {
		return bbsAddStoragePending("positive identity allocation")
	}
	return nil
}

type WAPBBSAddAdmission func(context.Context, *WAPBLLConnection, *sql.Conn, *auth.WAPBBSModel) error

// This is the existing wap_bbs BLL owner; adding a post must not construct a
// replacement owner or resolve its saved DAL connection a second time.
func (b *WAPBBSListBLL) AddAdmitted(model *auth.WAPBBSModel, admit WAPBBSAddAdmission) (int64, error) {
	c, err := b.connection()
	if err != nil {
		return 0, err
	}
	if c == nil || c.CommandDB == nil {
		return 0, bbsAddStoragePending("saved forum command pool")
	}
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	defer cancel()
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	plan, err := planWAPBBSAdd(model)
	if err != nil {
		return 0, err
	}
	if err := guardWAPBBSAdd(ctx, conn, plan.packetBytes); err != nil {
		return 0, err
	}
	if admit == nil {
		return 0, bbsAddStoragePending("post continuation admission")
	}
	if err := admit(ctx, c, conn, model); err != nil {
		return 0, err
	}
	if _, err := conn.ExecContext(ctx, plan.query, plan.args...); err != nil {
		return 0, err
	}
	// No transaction: @@IDENTITY's admitted no-trigger domain is read on the
	// same connection. Later reward/Visit failures do not undo this INSERT.
	var identity int64
	if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&identity); err != nil {
		return 0, err
	}
	return identity, nil
}
