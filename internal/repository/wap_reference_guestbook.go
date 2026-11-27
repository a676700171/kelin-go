package repository

import (
	"context"
	"fmt"
	"math"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceGuestbookBLL struct{ connection *WAPBLLConnection }

func guestbookStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPReferenceGuestbookPending, stage)
}

func (r *WAPBLLRuntime) NewReferenceGuestbookBLL(instance legacy.Text) (*WAPReferenceGuestbookBLL, error) {
	b, err := r.NewReferenceUserInfoBLL("wap2_userGuessBook", instance)
	if err != nil {
		return nil, err
	}
	return &WAPReferenceGuestbookBLL{connection: b.connection}, nil
}

func referenceGuestbookPageSQL(site, target, size, page int64, order int32) (string, []any) {
	size, page = min(int64(20), max(int64(1), size)), min(int64(100), max(int64(1), page))
	start, end := (page-1)*size+1, page*size
	limit := min(int64(2000), max(end, size))
	direction := "DESC"
	if order == 0 {
		direction = "ASC"
	}
	fields := "`id`,`siteid`,`userid`,`fromuserid`,`fromnickname`,`content`,`addtime`,`ischeck`"
	query := "WITH sourceRows AS (SELECT " + fields + " FROM `wap2_userguessbook` WHERE `ischeck`=0 AND `siteid`=? AND `userid`=? ORDER BY `id` " + direction + " LIMIT ?), pagedRows AS (SELECT ROW_NUMBER() OVER(ORDER BY `id` " + direction + ") AS rn," + fields + " FROM sourceRows) SELECT " + fields + " FROM pagedRows WHERE rn BETWEEN ? AND ? ORDER BY rn"
	return query, []any{site, target, limit, start, end}
}

// This page uses its direct bounded CTE, not the DAL's old stored procedure.
func (c *WAPBLLConnection) ReferenceGuestbookPage(ctx context.Context, site, target, size, page int64, order int32, now func() (legacy.CLRDateTimeValue, error)) ([]*auth.WAPReferenceGuestbookItem, error) {
	query, args := referenceGuestbookPageSQL(site, target, size, page, order)
	rows, err := c.referenceUserInfoQuery(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var result []*auth.WAPReferenceGuestbookItem
	for _, row := range rows {
		item, err := mapReferenceGuestbookPage(row, now)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func mapReferenceGuestbookPage(row referenceUserInfoRow, now func() (legacy.CLRDateTimeValue, error)) (*auth.WAPReferenceGuestbookItem, error) {
	item := &auth.WAPReferenceGuestbookItem{}
	for _, field := range []struct {
		name   string
		number *int64
		text   *legacy.Text
	}{
		{"id", &item.ID, nil}, {"siteid", &item.SiteID, nil}, {"userid", &item.UserID, nil}, {"fromuserid", &item.FromUserID, nil},
		{"fromnickname", nil, &item.FromNickname}, {"content", nil, &item.Content}, {"addtime", nil, nil}, {"ischeck", &item.IsCheck, nil},
	} {
		value, err := row.text(field.name)
		if err != nil {
			return nil, err
		}
		switch {
		case field.number != nil:
			n, err := legacy.ParseCLRInt64ZhCN(value)
			if err == nil {
				*field.number = n
			}
		case field.text != nil:
			*field.text = value
		default:
			item.AddTime, err = referenceUserInfoDate(value)
			if err != nil {
				if now == nil {
					return nil, guestbookStoragePending("ReadDateValue DateTime.Now")
				}
				item.AddTime, err = now()
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return item, nil
}

func referenceGuestbookTodaySQL() string {
	return "SELECT COUNT(*) FROM `wap2_userguessbook` WHERE `addtime`>=DATE(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ") AND `siteid`=? AND `fromuserid`=?"
}

func (b *WAPReferenceGuestbookBLL) TodayCount(ctx context.Context, site, user int64) (int64, error) {
	if b == nil || b.connection == nil {
		return 0, guestbookStoragePending("saved BLL")
	}
	n, err := b.connection.referenceUserInfoCount(ctx, referenceGuestbookTodaySQL(), false, site, user)
	if err == nil && (n < math.MinInt32 || n > math.MaxInt32) {
		err = legacy.ErrCLROverflow
	}
	return n, err
}

const referenceGuestbookInsertSQL = "INSERT INTO `wap2_userguessbook` (`siteid`,`userid`,`fromuserid`,`fromnickname`,`content`,`addtime`,`ischeck`) VALUES (?,?,?,?,?,?,?)"

func referenceGuestbookParameters(item *auth.WAPReferenceGuestbookItem) ([]any, error) {
	if item == nil {
		return nil, legacy.ErrCLRNullString
	}
	if item.FromNickname == nil || item.Content == nil || len(item.FromNickname) > 50 || !replyAddWellFormed(item.FromNickname) || !replyAddWellFormed(item.Content) {
		return nil, guestbookStoragePending("NVARCHAR overflow or unpaired UTF-16")
	}
	if item.IsCheck < math.MinInt16 || item.IsCheck > math.MaxInt16 {
		return nil, legacy.ErrCLROverflow
	}
	date, err := bbsAddDateTime(item.AddTime, false)
	if err != nil {
		return nil, err
	}
	var nickname, content any
	if item.FromNickname != nil {
		nickname = item.FromNickname.String()
	}
	if item.Content != nil {
		content = item.Content.String()
	}
	return []any{item.SiteID, item.UserID, item.FromUserID, nickname, content, date, item.IsCheck}, nil
}

func (b *WAPReferenceGuestbookBLL) Add(ctx context.Context, item *auth.WAPReferenceGuestbookItem) (int32, error) {
	if b == nil || b.connection == nil {
		return 0, guestbookStoragePending("saved BLL")
	}
	args, err := referenceGuestbookParameters(item)
	if err != nil {
		return 0, err
	}
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: b.connection}).open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, referenceGuestbookInsertSQL, args...); err != nil {
		return 0, err
	}
	// Same autocommit session; native no-trigger acceptance is a separate gate.
	// Int32 conversion failure is after INSERT and must not undo that row.
	var id int64
	if err = conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&id); err != nil {
		return 0, err
	}
	if id < math.MinInt32 || id > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(id), nil
}

func (c *WAPBLLConnection) InsertReferenceGuestbookMessage(ctx context.Context, site, target int64, title, content legacy.Text) error {
	if !replyAddWellFormed(title) || !replyAddWellFormed(content) {
		return guestbookStoragePending("message UTF-16")
	}
	// This statement uses the site ID as sender, not the acting member ID.
	query := "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`,`addtime`) VALUES (?,?,?, ?,?,?,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")"
	if len(title) > 200 {
		title = title[:200]
	}
	if len(content) > 1000 {
		content = content[:1000]
	}
	if !replyAddWellFormed(title) || !replyAddWellFormed(content) {
		return guestbookStoragePending("message truncated UTF-16")
	}
	return c.referenceUserInfoExecute(ctx, query, site, site, "\u7cfb\u7edf", title.String(), content.String(), target)
}
