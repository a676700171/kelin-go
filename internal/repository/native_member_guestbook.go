package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberGuestbookPending = errors.New("native latest guestbook storage domain pending")

type NativeMemberGuestbookRepository struct {
	Store NativeMemberUserInfoRepository
}

func (r NativeMemberGuestbookRepository) AdvanceAction5(ctx context.Context, site, user int64) (NativeMemberUserInfoReceipt, error) {
	return r.Store.AdvanceAction5(ctx, site, user)
}
func (r NativeMemberGuestbookRepository) CompletedActionCount(ctx context.Context, site, user int64) (int64, error) {
	return r.Store.CompletedActionCount(ctx, site, user)
}
func (r NativeMemberGuestbookRepository) RewardActions(ctx context.Context, site, user, money, experience int64) (NativeMemberUserInfoReceipt, error) {
	return r.Store.RewardActions(ctx, site, user, money, experience)
}
func (r NativeMemberGuestbookRepository) SaveActionBankLog(ctx context.Context, site, user int64, money, nickname, remark, ip legacy.Text) (NativeMemberUserInfoReceipt, error) {
	return r.Store.SaveActionBankLog(ctx, site, user, money, nickname, remark, ip)
}
func NewNativeMemberGuestbookRepository(pool NativeAdminDirectPool) (NativeMemberGuestbookRepository, error) {
	store, err := NewNativeMemberUserInfoRepository(pool)
	if err != nil {
		return NativeMemberGuestbookRepository{}, err
	}
	for _, table := range []string{"wap2_userguessbook", "fcount", "user_lock", "wap_message", "wap_action", "user", "wap_banklog"} {
		if _, err := nativeUserInfoSchema(table); err != nil {
			return NativeMemberGuestbookRepository{}, errors.Join(ErrNativeMemberGuestbookPending, err)
		}
	}
	return NativeMemberGuestbookRepository{Store: store}, nil
}
func nativeMemberGuestbookTarget(raw legacy.Text) (int64, error) {
	value, err := nativeMemberUASQLIntegerLiteral(raw, "touserid")
	if err != nil {
		return 0, errors.Join(ErrNativeMemberGuestbookPending, err)
	}
	return value, nil
}
func (r NativeMemberGuestbookRepository) TodayCount(ctx context.Context, site, viewer int64) (out int64, err error) {
	err = r.Store.with(ctx, false, []string{"wap2_userguessbook"}, func(ctx context.Context, conn *sql.Conn) error {
		var e error
		out, e = nativeUserInfoCount(ctx, conn, "SELECT COUNT(*) FROM `wap2_userguessbook` WHERE DATEDIFF(DATE("+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+"),DATE(`addtime`))<1 AND `siteid`=? AND `fromuserid`=?", site, viewer)
		return e
	})
	return out, err
}
func (r NativeMemberGuestbookRepository) Count(ctx context.Context, site int64, target legacy.Text) (out int64, err error) {
	user, err := nativeMemberGuestbookTarget(target)
	if err != nil {
		return 0, err
	}
	err = r.Store.with(ctx, false, []string{"wap2_userguessbook"}, func(ctx context.Context, conn *sql.Conn) error {
		var e error
		out, e = nativeUserInfoCount(ctx, conn, "SELECT COUNT(*) FROM `wap2_userguessbook` WHERE `ischeck`=0 AND `siteid`=? AND `userid`=?", site, user)
		return e
	})
	return out, err
}
func nativeMemberGuestbookModel(row referenceUserInfoRow) (out auth.NativeMemberGuestbook, err error) {
	for _, field := range []struct {
		name string
		dest *int64
	}{{"id", &out.ID}, {"siteid", &out.SiteID}, {"userid", &out.UserID}, {"fromuserid", &out.FromUserID}} {
		*field.dest, err = nativeUserInfoRowInt(row, field.name)
		if err != nil {
			return out, err
		}
	}
	out.FromNickname, err = row.text("fromnickname")
	if err != nil {
		return out, err
	}
	out.Content, err = row.text("content")
	if err != nil {
		return out, err
	}
	date, err := row.text("addtime")
	if err != nil {
		return out, err
	}
	out.AddTime, err = nativeMemberDataRowDate(date.String())
	if err != nil {
		return out, err
	}
	out.IsCheck, err = nativeUserInfoRowInt(row, "ischeck")
	return out, err
}
func (r NativeMemberGuestbookRepository) List(ctx context.Context, site int64, target legacy.Text, size, page, total int64, direction int32) (out []auth.NativeMemberGuestbook, err error) {
	user, err := nativeMemberGuestbookTarget(target)
	if err != nil {
		return nil, err
	}
	query, paging, err := nativeMemberUAListSQL("`ischeck`=0 AND `siteid`=? AND `userid`=?", size, page, total, int64(direction))
	if err != nil {
		return nil, err
	}
	query = strings.ReplaceAll(query, "`wap2_mobile_ua`", "`wap2_userguessbook`")
	args := append([]any{site, user}, paging...)
	err = r.Store.with(ctx, false, []string{"wap2_userguessbook"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, query, args...)
		if e != nil {
			return e
		}
		for _, row := range rows {
			model, e := nativeMemberGuestbookModel(row)
			if e != nil {
				return e
			}
			out = append(out, model)
		}
		return nil
	})
	if err != nil {
		out = nil
	}
	return out, err
}

func (r NativeMemberGuestbookRepository) IPSeconds(ctx context.Context, site, viewer int64, ip legacy.Text) (out int64, err error) {
	if ip == nil {
		return 0, auth.ErrNativeMemberGuestbook
	}
	key, err := userVisitIPKey(ip)
	if err != nil {
		return 0, errors.Join(ErrNativeMemberGuestbookPending, err)
	}
	err = r.Store.with(ctx, false, []string{"fcount"}, func(ctx context.Context, conn *sql.Conn) error {
		// Keep source TOP 1 unordered. The captured native table is binary;
		// select candidates then apply the witnessed ASCII CI/trailing-space
		// comparison, never an invented full SQL Server collation.
		query := "SELECT `fip`,TIMESTAMPDIFF(SECOND,DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:%s'),DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s')) AS `n` FROM `fcount` WHERE `fuserid`=? AND `userid`=?"
		rows, e := readReferenceUserInfoRows(ctx, conn, query, site, viewer)
		if e != nil {
			return e
		}
		var first *referenceUserInfoRow
		for i := range rows {
			if !rows[i]["fip"].Valid {
				continue
			}
			candidate, e := userVisitIPKey(legacy.TextFromString(rows[i]["fip"].String))
			if e != nil {
				return errors.Join(ErrNativeMemberGuestbookPending, e)
			}
			if candidate == key && first == nil {
				first = &rows[i]
			}
		}
		if first == nil {
			return nil
		}
		out, e = nativeUserInfoRowInt(*first, "n")
		if e != nil {
			return e
		}
		if out < -2147483648 || out > 2147483647 {
			return &WAPUserVisitDateDiffOverflow{}
		}
		return nil
	})
	return out, err
}

func (r NativeMemberGuestbookRepository) Insert(ctx context.Context, model auth.NativeMemberGuestbook) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "guestbook-insert"
	if model.ID != 0 || model.FromNickname == nil || model.Content == nil || model.IsCheck < -32768 || model.IsCheck > 32767 {
		return receipt, auth.ErrNativeMemberGuestbook
	}
	if !replyAddWellFormed(model.FromNickname) || !replyAddWellFormed(model.Content) {
		return receipt, ErrNativeMemberGuestbookPending
	}
	storedDate, err := nativeMemberUASQLDateTime(model.AddTime)
	if err != nil {
		return receipt, err
	}
	err = r.Store.with(ctx, true, []string{"wap2_userguessbook"}, func(ctx context.Context, conn *sql.Conn) error {
		query := "INSERT INTO `wap2_userguessbook` (`siteid`,`userid`,`fromuserid`,`fromnickname`,`content`,`addtime`,`ischeck`) VALUES (?,?,?,?,?,?,?)"
		args := []any{model.SiteID, model.UserID, model.FromUserID, model.FromNickname.String(), model.Content.String(), storedDate.Format("2006-01-02 15:04:05.000"), model.IsCheck}
		if e := nativeUserInfoExec(ctx, conn, &receipt, query, args...); e != nil {
			return e
		}
		if receipt.Affected != 1 || receipt.InsertID <= 0 || receipt.InsertID > 2147483647 {
			return ErrNativeMemberUserInfo
		}
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `wap2_userguessbook` WHERE `id`=?", receipt.InsertID)
		if e != nil {
			return e
		}
		if len(rows) != 1 || len(rows[0]) != 9 {
			return ErrNativeMemberUserInfo
		}
		row := rows[0]
		for name, want := range map[string]string{"id": strconv.FormatInt(receipt.InsertID, 10), "siteid": strconv.FormatInt(model.SiteID, 10), "userid": strconv.FormatInt(model.UserID, 10), "fromuserid": strconv.FormatInt(model.FromUserID, 10), "fromnickname": model.FromNickname.String(), "content": model.Content.String(), "ischeck": strconv.FormatInt(model.IsCheck, 10)} {
			if row[name] != (sql.NullString{String: want, Valid: true}) {
				return ErrNativeMemberUserInfo
			}
		}
		date, e := nativeLatestUserInfoDate(row["addtime"].String)
		if e != nil || !row["addtime"].Valid || !date.Equal(storedDate) || row["hangbiaoshi"].Valid {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}

func nativeMemberGuestbookLockDays(oper string, days int64, clock string) (int64, error) {
	at, err := nativeLatestUserInfoDate(oper)
	if err != nil {
		return 0, err
	}
	rounded, err := nativeMemberUASQLDateTime(at)
	if err != nil || !rounded.Equal(at) {
		return 0, errors.Join(ErrNativeMemberGuestbookPending, err)
	}
	// SQL DATETIME numeric addition is bounded by its physical date range.
	// Do not accept MySQL DATE_ADD NULL or duration wrap as an expired lock.
	if days < -3000000 || days > 3000000 {
		return 0, ErrNativeMemberGuestbookPending
	}
	expires := at.AddDate(0, 0, int(days))
	if expires.Year() < 1753 || expires.Year() > 9999 {
		return 0, ErrNativeMemberGuestbookPending
	}
	now, err := time.ParseInLocation("2006-01-02", clock, legacy.Shanghai())
	if err != nil {
		return 0, err
	}
	// DATEDIFF counts civil day boundaries, not Shanghai DST/LMT offsets.
	midnight := time.Date(expires.Year(), expires.Month(), expires.Day(), 0, 0, 0, 0, time.UTC)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return (midnight.Unix() - today.Unix()) / 86400, nil
}
func (r NativeMemberGuestbookRepository) Lock(ctx context.Context, site, viewer int64, class legacy.Text) (out int64, err error) {
	out = -1
	classID, err := nativeMemberUASQLIntegerLiteral(class, "classid")
	if err != nil {
		return out, errors.Join(ErrNativeMemberGuestbookPending, err)
	}
	err = r.Store.with(ctx, false, []string{"user_lock"}, func(ctx context.Context, conn *sql.Conn) error {
		query := "SELECT `lockdate`,`operdate`,DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d') AS `clock` FROM `user_lock` WHERE `siteid`=? AND (`classid`=? OR `classid`=0) AND `lockuserid`=?"
		rows, e := readReferenceUserInfoRows(ctx, conn, query, site, classID, viewer)
		if e != nil || len(rows) == 0 {
			return e
		}
		var firstDays, firstDD int64
		for i, row := range rows {
			days, e := nativeUserInfoRowInt(row, "lockdate")
			if e != nil {
				return e
			}
			oper, e := row.text("operdate")
			if e != nil {
				return e
			}
			clock, e := row.text("clock")
			if e != nil {
				return e
			}
			dd, e := nativeMemberGuestbookLockDays(oper.String(), days, clock.String())
			if e != nil {
				return e
			}
			if i == 0 {
				firstDays, firstDD = days, dd
			}
		}
		if firstDays == 0 {
			out = 0
		} else if firstDD != 0 {
			out = firstDD
		}
		return nil
	})
	return out, err
}

func nativeMemberGuestbookNotification(site, target, nickname legacy.Text) (legacy.Text, legacy.Text, error) {
	if site == nil || target == nil || nickname == nil || !replyAddWellFormed(nickname) || strings.Contains(nickname.String(), "'") {
		return nil, nil, ErrNativeMemberGuestbookPending
	}
	title := legacy.TextFromString(nickname.String() + "\u5728\u60a8\u7684\u7a7a\u95f4\u7559\u8a00\u4e86")
	content := legacy.TextFromString("[url=/bbs/userinfo.aspx?siteid=" + site.String() + "&amp;touserid=" + target.String() + "]\u5feb\u53bb\u770b\u770b\u5427\uff01[/url]")
	return title, content, nil
}
func (r NativeMemberGuestbookRepository) Notify(ctx context.Context, site int64, siteText, target, nickname legacy.Text) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "guestbook-notification"
	user, err := nativeMemberGuestbookTarget(target)
	if err != nil {
		return receipt, err
	}
	siteNumber, err := nativeMemberUASQLIntegerLiteral(siteText, "siteid")
	if err != nil || siteNumber != site {
		return receipt, errors.Join(ErrNativeMemberGuestbookPending, err)
	}
	title, content, err := nativeMemberGuestbookNotification(siteText, target, nickname)
	if err != nil {
		return receipt, err
	}
	err = r.Store.with(ctx, true, []string{"wap_message"}, func(ctx context.Context, conn *sql.Conn) error {
		query := "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`) VALUES (?,?,?,?,?,?,?)"
		if e := nativeUserInfoExec(ctx, conn, &receipt, query, site, site, "\u7cfb\u7edf", title.String(), content.String(), user, 1); e != nil {
			return e
		}
		if receipt.Affected != 1 || receipt.InsertID <= 0 {
			return ErrNativeMemberUserInfo
		}
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `wap_message` WHERE `id`=?", receipt.InsertID)
		if e != nil {
			return e
		}
		if len(rows) != 1 || len(rows[0]) != 12 {
			return ErrNativeMemberUserInfo
		}
		row := rows[0]
		for name, want := range map[string]string{"id": strconv.FormatInt(receipt.InsertID, 10), "siteid": strconv.FormatInt(site, 10), "userid": strconv.FormatInt(site, 10), "nickname": "\u7cfb\u7edf", "title": title.String(), "content": content.String(), "touserid": strconv.FormatInt(user, 10), "isnew": "1", "issystem": "1"} {
			if row[name] != (sql.NullString{String: want, Valid: true}) {
				return ErrNativeMemberUserInfo
			}
		}
		for _, name := range []string{"tonickname", "addtime", "hangbiaoshi"} {
			if value, ok := row[name]; !ok || value.Valid {
				return ErrNativeMemberUserInfo
			}
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}
