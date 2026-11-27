package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const referenceFriendGetSQL = "SELECT `id`,`siteid`,`userid`,`frienduserid`,`friendusername`,`friendnickname`,`rank`,`addtime`,`friendtype`,`HangBiaoShi` FROM `wap_friends` WHERE `id`=? LIMIT 1"
const referenceFriendUpdateSQL = "UPDATE `wap_friends` SET `siteid`=?,`userid`=?,`frienduserid`=?,`friendusername`=?,`friendnickname`=?,`rank`=?,`addtime`=?,`friendtype`=?,`HangBiaoShi`=? WHERE `id`=?"
const referenceFriendDeleteSQL = "DELETE FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `id`=?"
const referenceFriendClearSQL = "DELETE FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `friendtype`=?"
const referenceFriendExistsSQL = "SELECT 1 FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `frienduserid`=? AND `friendtype`=? LIMIT 1 FOR UPDATE"

func referenceFriendTodaySQL() string {
	return "SELECT COUNT(1) FROM `wap_friends` WHERE `addtime`>=DATE(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ") AND `friendtype`=0 AND `siteid`=? AND `userid`=?"
}

func referenceFriendInsertSQL() string {
	return "INSERT INTO `wap_friends` (`siteid`,`userid`,`frienduserid`,`friendusername`,`friendnickname`,`friendtype`,`addtime`) VALUES (?,?,?,'',?,?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ")"
}

func referenceFriendMessageSQL() string {
	return "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`,`addtime`) VALUES (?,?,?,?,?,?,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")"
}

func referenceFriendModel(v *WAPReferenceUserInfoFriend) *auth.WAPReferenceFriendListItem {
	if v == nil {
		return nil
	}
	return &auth.WAPReferenceFriendListItem{ID: v.ID, SiteID: v.SiteID, UserID: v.UserID, FriendUserID: v.FriendUserID,
		FriendUsername: v.FriendUsername, FriendNickname: v.FriendNickname, Rank: v.Rank, AddTime: v.AddTime,
		FriendType: v.FriendType, HangBiaoShi: v.HangBiaoShi}
}

func (b *WAPReferenceFriendListBLL) GetModel(ctx context.Context, id int64) (*auth.WAPReferenceFriendListItem, error) {
	if b == nil || b.summary == nil {
		return nil, friendListStoragePending("GetModel receiver")
	}
	rows, err := b.summary.connection.referenceUserInfoQuery(ctx, referenceFriendGetSQL, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	v, err := mapReferenceUserInfoFriend(rows[0])
	return referenceFriendModel(v), err
}

func (b *WAPReferenceFriendListBLL) GetModelByFriend(ctx context.Context, site, user int64, kind int32, target int64) (*auth.WAPReferenceFriendListItem, error) {
	if b == nil || b.summary == nil {
		return nil, friendListStoragePending("GetModelBySiteUserFriend receiver")
	}
	v, err := b.summary.Friend(ctx, site, user, kind, target)
	return referenceFriendModel(v), err
}

func referenceFriendInt32(v int64) error {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return legacy.ErrCLROverflow
	}
	return nil
}

func referenceFriendText(v legacy.Text, size int) (any, error) {
	if v == nil {
		return nil, nil
	}
	if size >= 0 && len(v) > size {
		v = v[:size]
	}
	if !replyAddWellFormed(v) {
		return nil, friendListStoragePending("unpaired UTF-16 parameter")
	}
	return v.String(), nil
}

func (b *WAPReferenceFriendListBLL) Update(ctx context.Context, m *auth.WAPReferenceFriendListItem) error {
	if b == nil || b.summary == nil {
		return friendListStoragePending("Update receiver")
	}
	if m == nil {
		return legacy.ErrCLRNullString
	}
	if len(m.FriendUsername) > 50 || len(m.FriendNickname) > 50 {
		return friendListStoragePending("NVARCHAR(50) update overflow")
	}
	name, err := referenceFriendText(m.FriendUsername, -1)
	if err != nil {
		return err
	}
	nick, err := referenceFriendText(m.FriendNickname, -1)
	if err != nil {
		return err
	}
	if err = referenceFriendInt32(m.Rank); err != nil {
		return err
	}
	date, err := bbsAddDateTime(m.AddTime, false)
	if err != nil {
		return err
	}
	if err = referenceFriendInt32(m.FriendType); err != nil {
		return err
	}
	if err = referenceFriendInt32(m.HangBiaoShi); err != nil {
		return err
	}
	return b.summary.connection.referenceUserInfoExecute(ctx, referenceFriendUpdateSQL,
		m.SiteID, m.UserID, m.FriendUserID, name, nick, m.Rank, date, m.FriendType, m.HangBiaoShi, m.ID)
}

func (c *WAPBLLConnection) DeleteReferenceFriend(ctx context.Context, site, user, id int64, all bool) error {
	query := referenceFriendDeleteSQL
	if all {
		if err := referenceFriendInt32(id); err != nil {
			return err
		}
		query = referenceFriendClearSQL
	}
	return c.referenceUserInfoExecute(ctx, query, site, user, id)
}

func (c *WAPBLLConnection) ReferenceFriendTodayCount(ctx context.Context, site, user int64) (int64, error) {
	return c.referenceUserInfoCount(ctx, referenceFriendTodaySQL(), true, site, user)
}

func (c *WAPBLLConnection) InsertReferenceFriend(ctx context.Context, site, user, target int64, nickname legacy.Text, kind int64) (bool, error) {
	// This source IF/INSERT has no explicit transaction or unique-key promise.
	// Keep the existence statement and the INSERT in autocommit on one connection.
	if nickname == nil {
		nickname = legacy.Text{}
	}
	nick, err := referenceFriendText(nickname, 30)
	if err != nil {
		return false, err
	}
	if err = referenceFriendInt32(kind); err != nil {
		return false, err
	}
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	var exists int
	err = conn.QueryRowContext(ctx, referenceFriendExistsSQL, site, user, target, kind).Scan(&exists)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	_, err = conn.ExecContext(ctx, referenceFriendInsertSQL(), site, user, target, nick, kind)
	return err == nil, err
}

func (c *WAPBLLConnection) InsertReferenceFriendMessage(ctx context.Context, site, user int64, nickname, title, content legacy.Text, target int64) error {
	if nickname == nil {
		nickname = legacy.Text{}
	}
	nick, err := referenceFriendText(nickname, 30)
	if err != nil {
		return err
	}
	subject, err := referenceFriendText(title, 200)
	if err != nil {
		return err
	}
	body, err := referenceFriendText(content, -1)
	if err != nil {
		return err
	}
	return c.referenceUserInfoExecute(ctx, referenceFriendMessageSQL(), site, user, nick, subject, body, target)
}
