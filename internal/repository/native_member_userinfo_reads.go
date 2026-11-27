package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeMemberUserInfoSummary struct {
	Logs, Microblogs, Albums, Guestbook              []auth.WAPReferenceUserInfoItem
	MicroblogCount, AlbumCount, GuestbookCount, Fans int64
	ManagedClasses                                   [][2]legacy.Text
}

func nativeUserInfoCount(ctx context.Context, conn *sql.Conn, query string, args ...any) (int64, error) {
	var count int64
	if err := conn.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, ErrNativeMemberUserInfo
	}
	return count, nil
}

func nativeUserInfoList(ctx context.Context, conn *sql.Conn, kind string, site, target, size, total int64) ([]auth.WAPReferenceUserInfoItem, error) {
	p, ok := referenceUserInfoPredicates[kind]
	if !ok || total < 0 || total > 2147483647 {
		return nil, ErrNativeMemberUserInfo
	}
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `" + p.view + "` WHERE " + p.where + " ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT ?) AS ui_inner ORDER BY `id` ASC,`HangBiaoShi` DESC LIMIT ?) AS ui_outer ORDER BY `id` DESC,`HangBiaoShi` ASC"
	rows, err := readReferenceUserInfoRows(ctx, conn, query, site, target, size, min(size, total))
	if err != nil {
		return nil, err
	}
	var result []auth.WAPReferenceUserInfoItem
	for _, row := range rows {
		item, err := mapReferenceUserInfoItem(kind, row)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

// Source order: log3, rizhi count/list3, album count/list4, guestbook
// count/list3, raw-text class-admin LIKE, then incoming-fan count. No snapshot
// transaction/cache shortcut or production WAPBLL connection is constructed.
func (r NativeMemberUserInfoRepository) ReadSummary(ctx context.Context, site, target int64, targetText legacy.Text) (out NativeMemberUserInfoSummary, err error) {
	if site <= 0 || target <= 0 || !auth.NativeMemberProfileSourceNumeric(targetText) {
		return out, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, false, []string{"wap_log", "wap_rizhi", "wap_rizhi_view", "wap_album", "wap_album_view", "wap2_userguessbook", "class", "wap_friends"}, func(ctx context.Context, conn *sql.Conn) error {
		var e error
		out.Logs, e = nativeUserInfoList(ctx, conn, "wap_log", site, target, 3, 3)
		if e != nil {
			return e
		}
		out.MicroblogCount, e = nativeUserInfoCount(ctx, conn, "SELECT COUNT(*) FROM `wap_rizhi` WHERE `ischeck`=0 AND `ishidden`=0 AND `book_type`=0 AND `userid`=? AND `makerid`=?", site, target)
		if e != nil {
			return e
		}
		out.Microblogs, e = nativeUserInfoList(ctx, conn, "wap_rizhi", site, target, 3, out.MicroblogCount)
		if e != nil {
			return e
		}
		out.AlbumCount, e = nativeUserInfoCount(ctx, conn, "SELECT COUNT(*) FROM `wap_album` WHERE `ischeck`=0 AND `ishidden`=0 AND `userid`=? AND `makerid`=?", site, target)
		if e != nil {
			return e
		}
		out.Albums, e = nativeUserInfoList(ctx, conn, "wap_album", site, target, 4, out.AlbumCount)
		if e != nil {
			return e
		}
		out.GuestbookCount, e = nativeUserInfoCount(ctx, conn, "SELECT COUNT(*) FROM `wap2_userguessbook` WHERE `ischeck`=0 AND `siteid`=? AND `userid`=?", site, target)
		if e != nil {
			return e
		}
		out.Guestbook, e = nativeUserInfoList(ctx, conn, "wap2_userGuessBook", site, target, 3, out.GuestbookCount)
		if e != nil {
			return e
		}
		classes, e := readReferenceUserInfoRows(ctx, conn, "SELECT `classid`,`classname` FROM `class` WHERE `adminusername` IS NOT NULL AND `adminusername`<>'' AND `userid`=? AND CONCAT('|',`adminusername`,'|') LIKE ?", site, "%|"+targetText.String()+"|%")
		if e != nil {
			return e
		}
		for _, row := range classes {
			id, e := row.text("classid")
			if e != nil {
				return e
			}
			name, e := row.text("classname")
			if e != nil {
				return e
			}
			out.ManagedClasses = append(out.ManagedClasses, [2]legacy.Text{id, name})
		}
		out.Fans, e = nativeUserInfoCount(ctx, conn, "SELECT COUNT(*) FROM `wap_friends` WHERE `siteid`=? AND `friendtype`=0 AND `frienduserid`=?", site, target)
		return e
	})
	if err != nil {
		out = NativeMemberUserInfoSummary{}
	}
	return out, err
}

// Clan SQL intentionally has no site predicate or site-equality join. Those
// clauses in the old reference helper are not in the latest executed source.
func (r NativeMemberUserInfoRepository) ReadClan(ctx context.Context, target int64) (out [][2]legacy.Text, err error) {
	if target <= 0 {
		return nil, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, false, []string{"wap_clan_list", "wap_clan_user"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT a.`id`,a.`clan_name` FROM `wap_clan_list` a,`wap_clan_user` b WHERE a.`id`=b.`clan_id` AND b.`userid`=?", target)
		if e != nil {
			return e
		}
		for _, row := range rows {
			id, e := row.text("id")
			if e != nil {
				return e
			}
			name, e := row.text("clan_name")
			if e != nil {
				return e
			}
			out = append(out, [2]legacy.Text{id, name})
		}
		return nil
	})
	if err != nil {
		out = nil
	}
	return out, err
}

func (r NativeMemberUserInfoRepository) ReadFriendRemark(ctx context.Context, site, viewer, target int64) (out legacy.Text, err error) {
	out = legacy.Text{}
	if site <= 0 || viewer <= 0 || target <= 0 {
		return nil, ErrNativeMemberUserInfo
	}
	var id int64
	err = r.with(ctx, false, []string{"wap_friends"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT `id` FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `friendtype`=0 AND `frienduserid`=? LIMIT 1", site, viewer, target)
		if e != nil || len(rows) == 0 {
			return e
		}
		value, e := rows[0].text("id")
		if e != nil || len(value) == 0 {
			return e
		}
		id, e = legacy.ParseCLRInt64ZhCN(value)
		return e
	})
	if err != nil || id == 0 {
		return out, err
	}
	// Preserve the source DAL's second GetModel call on a separate read lease.
	err = r.with(ctx, false, []string{"wap_friends"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT `id`,`siteid`,`userid`,`frienduserid`,`friendusername`,`friendnickname`,`rank`,`addtime`,`friendtype`,`HangBiaoShi` FROM `wap_friends` WHERE `id`=? LIMIT 1", id)
		if e != nil || len(rows) == 0 {
			return e
		}
		item, e := mapReferenceUserInfoFriend(rows[0])
		if e != nil {
			return e
		}
		out = item.FriendUsername
		return nil
	})
	if err != nil {
		out = nil
	}
	return out, err
}

func (r NativeMemberUserInfoRepository) ReadBackground(ctx context.Context, site, target int64) (out legacy.Text, err error) {
	if site <= 0 || target <= 0 {
		return nil, ErrNativeMemberUserInfo
	}
	out = legacy.TextFromString("/background/sysimg/1.jpg")
	err = r.with(ctx, false, []string{"user_info"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, referenceUserInfoBackgroundSQL, target, site)
		if e != nil || len(rows) == 0 {
			return e
		}
		value, e := rows[0].text("bgimage")
		if e != nil {
			return e
		}
		if len(value) > 0 {
			out = append(legacy.TextFromString("/"), value...)
		}
		return nil
	})
	if err != nil {
		out = nil
	}
	return out, err
}

func nativeUserInfoRowInt(row referenceUserInfoRow, name string) (int64, error) {
	value, e := row.text(name)
	if e != nil {
		return 0, e
	}
	return legacy.ParseCLRInt64ZhCN(value)
}
func nativeUserInfoStrictID(row referenceUserInfoRow, name string, want int64) error {
	got, e := nativeUserInfoRowInt(row, name)
	if e != nil || got != want {
		return errors.Join(e, ErrNativeMemberUserInfo)
	}
	return nil
}
func nativeUserInfoIntegerText(value int64) legacy.Text {
	return legacy.TextFromString(strconv.FormatInt(value, 10))
}
