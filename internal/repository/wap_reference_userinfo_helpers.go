package repository

import (
	"context"
	"strings"

	"kelin-go/internal/legacy"
)

const referenceUserInfoBackgroundSQL = "SELECT `bgimage` FROM `user_info` WHERE `userid`=? AND `siteid`=?"
const referenceUserInfoClanSQL = "SELECT a.`id`,a.`clan_name` FROM `wap_clan_list` a,`wap_clan_user` b WHERE a.`id`=b.`clan_id` AND a.`siteid`=b.`siteid` AND b.`siteid`=? AND b.`userid`=?"
const referenceUserInfoClassSQL = "SELECT `classid`,`classname`,`adminusername` FROM `class` WHERE `adminusername` IS NOT NULL AND `userid`=?"

func (c *WAPBLLConnection) referenceUserInfoQuery(ctx context.Context, query string, args ...any) ([]referenceUserInfoRow, error) {
	b := &WAPReferenceUserInfoBLL{connection: c}
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return readReferenceUserInfoRows(ctx, conn, query, args...)
}

func (c *WAPBLLConnection) ReferenceUserInfoBackground(ctx context.Context, site, user legacy.Text) (legacy.Text, error) {
	fallback := legacy.TextFromString("/background/sysimg/1.jpg")
	if ok, _ := legacy.CLRIsNumericZhCN(site); !ok {
		return fallback, nil
	}
	if ok, _ := legacy.CLRIsNumericZhCN(user); !ok {
		return fallback, nil
	}
	// The parameter initializers parse user before site, after numeric checks.
	uid, err := legacy.ParseCLRInt64ZhCN(user)
	if err != nil {
		return nil, err
	}
	sid, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return nil, err
	}
	rows, err := c.referenceUserInfoQuery(ctx, referenceUserInfoBackgroundSQL, uid, sid)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return fallback, nil
	}
	value, err := rows[0].text("bgimage")
	if err != nil {
		return nil, err
	}
	if len(value) == 0 {
		return fallback, nil
	}
	value, err = rows[0].text("bgimage")
	if err != nil {
		return nil, err
	}
	return append(legacy.TextFromString("/"), value...), nil
}

func (c *WAPBLLConnection) ReferenceUserInfoClan(ctx context.Context, site, user int64) ([][2]legacy.Text, error) {
	rows, err := c.referenceUserInfoQuery(ctx, referenceUserInfoClanSQL, site, user)
	if err != nil {
		return nil, err
	}
	var result [][2]legacy.Text
	for _, row := range rows {
		id, err := row.text("id")
		if err != nil {
			return nil, err
		}
		name, err := row.text("clan_name")
		if err != nil {
			return nil, err
		}
		result = append(result, [2]legacy.Text{id, name})
	}
	return result, nil
}

func (c *WAPBLLConnection) ReferenceUserInfoClassAdmin(ctx context.Context, start, sid, site, user legacy.Text) (legacy.Text, error) {
	empty := legacy.Text{}
	if ok, _ := legacy.CLRIsNumericZhCN(site); !ok {
		return empty, nil
	}
	if ok, _ := legacy.CLRIsNumericZhCN(user); !ok {
		return empty, nil
	}
	siteID, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return nil, err
	}
	key, err := wapClassAdminKey(user.String())
	if err != nil {
		return nil, err
	}
	rows, err := c.referenceUserInfoQuery(ctx, referenceUserInfoClassSQL, siteID)
	if err != nil {
		return nil, err
	}
	out, count := legacy.Text{}, 0
	for _, row := range rows {
		admins, err := row.text("adminusername")
		if err != nil {
			return nil, err
		}
		if strings.TrimRight(admins.String(), " ") == "" {
			continue
		}
		match := false
		for _, token := range strings.Split(admins.String(), "|") {
			candidate, err := wapClassAdminKey(token)
			if err != nil {
				return nil, err
			}
			if candidate == key {
				match = true
			}
		}
		if !match {
			continue
		}
		id, err := row.text("classid")
		if err != nil {
			return nil, err
		}
		name, err := row.text("classname")
		if err != nil {
			return nil, err
		}
		for _, part := range []legacy.Text{legacy.TextFromString("<a href=\""), start, legacy.TextFromString("wapindex.aspx?siteid="), site, legacy.TextFromString("&amp;classid="), id, legacy.TextFromString("&amp;sid="), sid, legacy.TextFromString("\">"), name, legacy.TextFromString("</a>")} {
			out = append(out, part...)
		}
		count++
		if count%2 == 0 {
			out = append(out, legacy.TextFromString("<br/>")...)
		} else {
			out = append(out, ' ')
		}
	}
	if count%2 == 1 {
		out = append(out, legacy.TextFromString("<br/>")...)
	}
	return out, nil
}

type WAPReferenceUserInfoFriend struct {
	ID, SiteID, UserID, FriendUserID, Rank, FriendType, HangBiaoShi int64
	FriendUsername, FriendNickname                                  legacy.Text
	AddTime                                                         legacy.CLRDateTimeValue
}

// The selected friends DAL first finds an ID, then calls GetModel on a new
// command/connection. Do not turn the two reads into a single joined snapshot.
func (b *WAPReferenceUserInfoBLL) Friend(ctx context.Context, site, user int64, kind int32, target int64) (*WAPReferenceUserInfoFriend, error) {
	if b == nil || b.kind != "wap_friends" {
		return nil, userInfoStoragePending("friends BLL receiver")
	}
	rows, err := b.connection.referenceUserInfoQuery(ctx, "SELECT `id` FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `friendtype`=? AND `frienduserid`=? LIMIT 1", site, user, kind, target)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	id, err := rows[0].text("id")
	if err != nil || len(id) == 0 {
		return nil, err
	}
	number, err := legacy.ParseCLRInt64ZhCN(id)
	if err != nil {
		return nil, err
	}
	rows, err = b.connection.referenceUserInfoQuery(ctx, "SELECT `id`,`siteid`,`userid`,`frienduserid`,`friendusername`,`friendnickname`,`rank`,`addtime`,`friendtype`,`HangBiaoShi` FROM `wap_friends` WHERE `id`=? LIMIT 1", number)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return mapReferenceUserInfoFriend(rows[0])
}

func mapReferenceUserInfoFriend(r referenceUserInfoRow) (*WAPReferenceUserInfoFriend, error) {
	out := &WAPReferenceUserInfoFriend{}
	number := func(name string, dest *int64) error {
		value, err := r.text(name)
		if err == nil && len(value) > 0 {
			*dest, err = legacy.ParseCLRInt64ZhCN(value)
		}
		if err != nil {
			return &UserInfoColumnError{Column: name, Cause: err}
		}
		return nil
	}
	for _, f := range []struct {
		name string
		dest *int64
	}{
		{"id", &out.ID}, {"siteid", &out.SiteID}, {"userid", &out.UserID}, {"frienduserid", &out.FriendUserID},
	} {
		if err := number(f.name, f.dest); err != nil {
			return nil, err
		}
	}
	var err error
	out.FriendUsername, err = r.text("friendusername")
	if err != nil {
		return nil, err
	}
	out.FriendNickname, err = r.text("friendnickname")
	if err != nil {
		return nil, err
	}
	if err := number("rank", &out.Rank); err != nil {
		return nil, err
	}
	date, err := r.text("addtime")
	if err != nil {
		return nil, err
	}
	if len(date) != 0 {
		out.AddTime, err = referenceUserInfoDate(date)
		if err != nil {
			return nil, &UserInfoColumnError{Column: "addtime", Cause: err}
		}
	}
	if err := number("friendtype", &out.FriendType); err != nil {
		return nil, err
	}
	if err := number("HangBiaoShi", &out.HangBiaoShi); err != nil {
		return nil, err
	}
	return out, nil
}
