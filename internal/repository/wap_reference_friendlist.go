package repository

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceFriendListBLL struct{ summary *WAPReferenceUserInfoBLL }

func (c *WAPBLLConnection) ReferenceFriendNickname(ctx context.Context, site, user legacy.Text) (legacy.Text, error) {
	// Both reference helpers call the same second-package IsNumeric leaf.
	numeric, err := auth.IsWAPReferenceMobileID(user)
	if err != nil || !numeric {
		return user, err
	}
	siteID, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return nil, err
	}
	userID, err := legacy.ParseCLRInt64ZhCN(user)
	if err != nil {
		return nil, err
	}
	rows, err := c.referenceUserInfoQuery(ctx, "SELECT `nickname` FROM `user` WHERE `siteid`=? AND `userid`=?", siteID, userID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return legacy.TextFromString(""), nil
	}
	return rows[0].text("nickname")
}

func friendListStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPReferenceFriendListPending, stage)
}

func (r *WAPBLLRuntime) NewReferenceFriendListBLL(instance legacy.Text) (*WAPReferenceFriendListBLL, error) {
	b, err := r.NewReferenceUserInfoBLL("wap_friends", instance)
	if err != nil {
		return nil, err
	}
	return &WAPReferenceFriendListBLL{summary: b}, nil
}

var referenceFriendOrdinary = regexp.MustCompile(`^ siteid= ([+-]?[0-9]+) and  userid=([+-]?[0-9]+) and friendtype=([0125])(?: and  frienduserid = ([0-9]+) )?$`)
var referenceFriendIncoming = regexp.MustCompile(`^ siteid= ([+-]?[0-9]+) and frienduserid=([+-]?[0-9]+)(?: and  userid = ([0-9]+) )?$`)

func referenceFriendListWhere(raw legacy.Text, incoming bool) (string, []any, error) {
	pattern, where := referenceFriendOrdinary, "`siteid`=? AND `userid`=? AND `friendtype`=?"
	keyColumn := "`frienduserid`"
	if incoming {
		pattern, where, keyColumn = referenceFriendIncoming, "`siteid`=? AND `frienduserid`=?", "`userid`"
	}
	parts := pattern.FindStringSubmatch(raw.String())
	if parts == nil {
		return "", nil, friendListStoragePending("non-source list predicate")
	}
	var args []any
	for i, value := range parts[1:] {
		if i == len(parts)-2 && value == "" {
			continue
		}
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return "", nil, friendListStoragePending("predicate SQL BigInt")
		}
		args = append(args, n)
	}
	if parts[len(parts)-1] != "" {
		where += " AND " + keyColumn + "=?"
	}
	return where, args, nil
}

func (b *WAPReferenceFriendListBLL) Count(ctx context.Context, raw legacy.Text, incoming bool) (int64, error) {
	if b == nil || b.summary == nil {
		return 0, friendListStoragePending("saved friends owner")
	}
	conn, ctx, cancel, err := b.summary.open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	table, field := "wap_friends", "*"
	if incoming {
		const prefix = "select count(id) as n from wap_friends_VIEW where "
		if !strings.HasPrefix(raw.String(), prefix) {
			return 0, friendListStoragePending("GetListCount2 command")
		}
		raw = legacy.TextFromString(strings.TrimPrefix(raw.String(), prefix))
		table, field = "wap_friends_view", "`id`"
	}
	where, args, err := referenceFriendListWhere(raw, incoming)
	if err != nil {
		return 0, err
	}
	var count int64
	if err = conn.QueryRowContext(ctx, "SELECT COUNT("+field+") FROM `"+table+"` WHERE "+where, args...).Scan(&count); err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, friendListStoragePending("SQL COUNT overflow")
	}
	return count, nil
}

func referenceFriendListSQL(q auth.WAPReferenceUserInfoListQuery, incoming bool) (string, []any, error) {
	where, args, err := referenceFriendListWhere(q.Where, incoming)
	if err != nil {
		return "", nil, err
	}
	if q.Fields.String() != "*" || q.Order.String() != "id" || q.Direction != 1 {
		return "", nil, friendListStoragePending("stored-procedure arguments")
	}
	for _, n := range []int64{q.Size, q.Page, q.Total} {
		if n < -2147483648 || n > 2147483647 {
			return "", nil, legacy.ErrCLROverflow
		}
	}
	inner := q.Size * q.Page
	delta := inner - q.Total
	if inner < -2147483648 || inner > 2147483647 || delta < -2147483648 || delta > 2147483647 {
		return "", nil, friendListStoragePending("SQL paging arithmetic overflow")
	}
	returned := q.Size
	if delta > 0 {
		returned -= delta
	}
	if returned > 2147483647 || returned < 0 || inner < 0 {
		return "", nil, friendListStoragePending("SQL TOP boundary")
	}
	table := "wap_friends"
	if incoming {
		table = "wap_friends_view"
	}
	// Nested TOP order is significant when a supplied total is stale.
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `" + table + "` WHERE " + where + " ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT ?) AS friends_inner ORDER BY `id` ASC,`HangBiaoShi` DESC LIMIT ?) AS friends_outer ORDER BY `id` DESC,`HangBiaoShi` ASC"
	return query, append(args, inner, returned), nil
}

func (b *WAPReferenceFriendListBLL) List(ctx context.Context, q auth.WAPReferenceUserInfoListQuery, incoming bool) ([]*auth.WAPReferenceFriendListItem, error) {
	if b == nil || b.summary == nil {
		return nil, friendListStoragePending("saved friends owner")
	}
	conn, ctx, cancel, err := b.summary.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	query, args, err := referenceFriendListSQL(q, incoming)
	if err != nil {
		return nil, err
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, query, args...)
	if err != nil {
		return nil, err
	}
	if err = conn.Close(); err != nil {
		return nil, err
	}
	var out []*auth.WAPReferenceFriendListItem
	for _, row := range rows {
		item, err := mapReferenceFriendListItem(row)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func mapReferenceFriendListItem(row referenceUserInfoRow) (*auth.WAPReferenceFriendListItem, error) {
	out := &auth.WAPReferenceFriendListItem{}
	for _, field := range []struct {
		name   string
		number *int64
		text   *legacy.Text
	}{
		{"id", &out.ID, nil}, {"siteid", &out.SiteID, nil}, {"userid", &out.UserID, nil}, {"frienduserid", &out.FriendUserID, nil},
		{"friendusername", nil, &out.FriendUsername}, {"friendnickname", nil, &out.FriendNickname}, {"rank", &out.Rank, nil},
		{"addtime", nil, nil}, {"friendtype", &out.FriendType, nil},
	} {
		v, err := row.text(field.name)
		if err != nil {
			return nil, err
		}
		switch {
		case field.number != nil:
			*field.number, err = legacy.ParseCLRInt64ZhCN(v)
		case field.text != nil:
			*field.text = v
		default:
			out.AddTime, err = referenceUserInfoDate(v)
		}
		if err != nil {
			return nil, &UserInfoColumnError{Column: field.name, Cause: err}
		}
	}
	return out, nil
}
