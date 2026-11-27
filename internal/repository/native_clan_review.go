package repository

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The per-target review read is TOP 1 from the base table, not the view used
// by okall and by the final paginated display. Neither read adds an ORDER BY.
func (l *NativeClanLease) JoinRequest(site, user, clan int64) (*NativeClanRequest, error) {
	rows, err := l.raw("wap_clan_request", nativeClanRequestColumns[:10], "`siteid`=? AND `userid`=? AND `clan_id`=?", "", []any{site, user, clan}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [12]sql.NullString
	copy(raw[:], rows[0])
	model, err := nativeClanRequestModel(raw)
	return &model, err
}

func (l *NativeClanLease) DeleteJoinRequests(site, user, clan int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_request"}, [][2]string{{"wap_clan_request", "DELETE"}}); err != nil {
		return receipt, err
	}
	receipt, err = l.exec("review request deletion", "DELETE FROM `wap_clan_request` WHERE `siteid`=? AND `userid`=? AND `clan_id`=?", site, user, clan)
	if err != nil {
		return receipt, err
	}
	remaining, err := l.count("wap_clan_request", "`siteid`=? AND `userid`=? AND `clan_id`=?", site, user, clan)
	if err != nil || remaining != 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

// Approval's inline INSERT omits HangBiaoShi and samples the database clock.
// Reusing the typed DAL AddMember would incorrectly write HangBiaoShi=0.
func (l *NativeClanLease) AddApprovedMember(site, user, clan, power int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_user"}, [][2]string{{"wap_clan_user", "INSERT"}}); err != nil {
		return receipt, err
	}
	receipt.Stage, receipt.Attempted = "review membership insertion", true
	result, err := l.conn.ExecContext(l.ctx, "INSERT INTO `wap_clan_user` (`siteid`,`userid`,`ismaster`,`clan_id`,`clan_joindate`,`power`,`mark`,`pk_attack`,`pk_attacked`) VALUES (?,?,0,?,"+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+",?,0,0,0)", site, user, clan, power)
	if err != nil {
		return receipt, err
	}
	receipt.Committed = true
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	rows, err := l.raw("wap_clan_user", nativeClanMemberColumns[:11], "`id`=?", "", []any{receipt.InsertID}, 1, 0)
	if err != nil || len(rows) != 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	want := map[int]string{0: strconv.FormatInt(receipt.InsertID, 10), 1: strconv.FormatInt(site, 10), 2: strconv.FormatInt(user, 10), 3: "0", 4: strconv.FormatInt(clan, 10), 6: strconv.FormatInt(power, 10), 7: "0", 8: "0", 9: "0"}
	for i, text := range want {
		if !rows[0][i].Valid || rows[0][i].String != text {
			return receipt, ErrNativeClan
		}
	}
	if !rows[0][5].Valid || rows[0][10].Valid {
		return receipt, ErrNativeClan
	}
	if _, err = nativeClanDate(rows[0][5]); err != nil {
		return receipt, err
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

// Shared PageWap.SaveMessage has no compose-page access or recipient lookup.
// Its physical omitted HangBiaoShi and empty to_nickname remain unchanged.
func (l *NativeClanLease) SaveClanMessage(site, from, to int64, nickname, title, content string) (receipt NativeClanReceipt, err error) {
	return l.saveClanMessage(site, from, to, nickname, title, content, 0)
}

func (l *NativeClanLease) SaveClanSystemMessage(site, from, to int64, nickname, title, content string) (NativeClanReceipt, error) {
	return l.saveClanMessage(site, from, to, nickname, title, content, 1)
}

func (l *NativeClanLease) saveClanMessage(site, from, to int64, nickname, title, content string, system int64) (receipt NativeClanReceipt, err error) {
	for _, value := range []string{nickname, title, content} {
		if !utf8.ValidString(value) {
			return receipt, ErrNativeClan
		}
	}
	if err = l.commandGuard([]string{"wap_message"}, [][2]string{{"wap_message", "INSERT"}}); err != nil {
		return receipt, err
	}
	var table, ddl string
	if err = l.conn.QueryRowContext(l.ctx, "SHOW CREATE TABLE `wap_message`").Scan(&table, &ddl); err != nil {
		return receipt, err
	}
	if table != "wap_message" || !nativeMessageDDLProven(strings.ReplaceAll(ddl, "\r\n", "\n")) {
		return receipt, ErrNativeClan
	}
	receipt.Stage, receipt.Attempted = "clan review message insertion", true
	result, err := l.conn.ExecContext(l.ctx, "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`) VALUES (?,?,?,?,?,?,'',1,?,"+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+")", site, from, nickname, title, content, to, system)
	if err != nil {
		return receipt, err
	}
	receipt.Committed = true
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	columns := []string{"id", "siteid", "userid", "nickname", "title", "content", "touserid", "tonickname", "isnew", "issystem", "addtime", "HangBiaoShi"}
	rows, err := l.raw("wap_message", columns, "`id`=?", "", []any{receipt.InsertID}, 1, 0)
	if err != nil || len(rows) != 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	want := map[int]string{0: strconv.FormatInt(receipt.InsertID, 10), 1: strconv.FormatInt(site, 10), 2: strconv.FormatInt(from, 10), 3: nickname, 4: title, 5: content, 6: strconv.FormatInt(to, 10), 7: "", 8: "1", 9: strconv.FormatInt(system, 10)}
	for i, text := range want {
		if !rows[0][i].Valid || rows[0][i].String != text {
			return receipt, ErrNativeClan
		}
	}
	if !rows[0][10].Valid || rows[0][11].Valid {
		return receipt, ErrNativeClan
	}
	if _, err = nativeClanDate(rows[0][10]); err != nil {
		return receipt, err
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

type NativeClanReviewResult struct {
	Info     string
	Repeated bool
	Receipts []NativeClanReceipt
}

// Each command is an independent original autocommit. No late error rolls
// back a consumed request, refund, membership, counter or earlier message.
func (l *NativeClanLease) ReviewJoinRequest(book *NativeClan, target int64, targetText string, reviewer int64, nickname, ip string, approve bool) (out NativeClanReviewResult, err error) {
	if book == nil {
		return out, ErrNativeClan
	}
	request, err := l.JoinRequest(book.SiteID, target, book.ID)
	if err != nil {
		return out, err
	}
	if request == nil {
		out.Repeated = true
		return out, nil
	}
	receipt, err := l.DeleteJoinRequests(book.SiteID, target, book.ID)
	out.Receipts = append(out.Receipts, receipt)
	if err != nil {
		return out, err
	}
	if approve {
		setting, e := l.Setting(book.SiteID)
		if e != nil {
			return out, e
		}
		if setting == nil {
			return out, legacy.ErrCLRNullString
		}
		total, e := l.CountMemberships(book.SiteID, target)
		if e != nil {
			return out, e
		}
		same, e := l.CountMember(book.SiteID, target, book.ID)
		if e != nil {
			return out, e
		}
		out.Info = auth.NativeClanReviewInfo(targetText, total, setting.MaxClanAdd, same)
		if out.Info == "" {
			receipt, e = l.AddApprovedMember(book.SiteID, target, book.ID, setting.Power)
			out.Receipts = append(out.Receipts, receipt)
			if e != nil {
				return out, e
			}
			book.MemberCount++
			book.Money += book.JoinMoney
			receipt, e = l.UpdateClan(*book)
			out.Receipts = append(out.Receipts, receipt)
			if e != nil {
				return out, e
			}
			receipt, e = l.SaveClanMessage(book.SiteID, reviewer, target, nickname, "\u606d\u559c\u60a8\u901a\u8fc7\u5bb6\u65cf\u5ba1\u6838\u4e86", "\u6b22\u8fce\u52a0\u5165\u6211\u4eec\u7684\u5bb6\u65cf\uff1a"+book.Name+"[br]\u5ba1\u6838\u4eba:"+nickname+"(ID:"+strconv.FormatInt(reviewer, 10)+")")
			out.Receipts = append(out.Receipts, receipt)
			if e != nil {
				return out, e
			}
			out.Info = "\u4f1a\u5458ID:" + targetText + "\u901a\u8fc7\u5ba1\u6838\u4e86\u3002"
			return out, nil
		}
	}
	if book.JoinMoney > 0 {
		more, e := l.RefundJoinMoney(book.SiteID, target, book.JoinMoney, ip, book.Name)
		out.Receipts = append(out.Receipts, more...)
		if e != nil {
			return out, e
		}
	}
	content := "\u5bb6\u65cf\uff1a" + book.Name + "[br]"
	if approve {
		content += "\u7406\u7531:" + out.Info + "[br]"
	}
	content += "\u5ba1\u6838\u4eba:" + nickname + "(ID:" + strconv.FormatInt(reviewer, 10) + ")"
	receipt, err = l.SaveClanMessage(book.SiteID, reviewer, target, nickname, "\u62b1\u6b49\u60a8\u6ca1\u6709\u901a\u8fc7\u5bb6\u65cf\u5ba1\u6838\u5e76\u5df2\u9000\u5e01", content)
	out.Receipts = append(out.Receipts, receipt)
	if err != nil {
		return out, err
	}
	if !approve {
		out.Info = "\u4f1a\u5458ID:" + targetText + "\u5ffd\u7565\u3002"
	}
	return out, nil
}
