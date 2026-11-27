package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeWaBaoNicknameIdentity struct {
	UserID int64
	IDName string
}
type NativeWaBaoChat struct {
	ID, SiteID, UserID, IsCheck, HangBiaoShi int64
	GameID, GameName, Nickname, Content      string
	At                                       time.Time
}
type NativeWaBaoPresentationRepository struct{ Pool NativeAdminDirectPool }

func (s NativeWaBaoPresentationRepository) ReadWaBaoGamesAds(ctx context.Context, site int64) (*auth.WAPAdShowModel, error) {
	if site <= 0 {
		return nil, auth.ErrNativeWaBaoDependency
	}
	// Reuse the witnessed SQL/type predicate and original dataset mapper; games
	// is a distinct scope, not an album/BBS advertisement alias.
	source := legacy.TextFromString(wapAdShowOriginalPrefix + " and systype='games' and siteid=" + fmt.Sprint(site))
	query, args, err := planWAPAdShowQueryFor(source, "games", false)
	if err != nil {
		return nil, err
	}
	conn, c, done, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	defer conn.Close()
	rows, err := conn.QueryContext(c, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []*auth.WAPCounterRow
	columns := strings.Split(wapAdShowColumns, ",")
	for rows.Next() {
		cells, err := nativeWaBaoCells(rows, len(columns))
		if err != nil {
			return nil, err
		}
		if !cells[2].Valid {
			continue
		}
		key, err := adShowTypeKey(cells[2].String)
		if err != nil {
			return nil, err
		}
		if key != "games" {
			continue
		}
		if len(values) > 0 {
			return nil, adShowPending("unordered TOP 1 with multiple matching game advertisements")
		}
		row := &auth.WAPCounterRow{Cells: map[string]any{}}
		for i, column := range columns {
			cell, e := adShowCell(column, cells[i])
			if e != nil {
				return nil, e
			}
			row.Cells[column] = cell
		}
		values = append(values, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	return auth.MapWAPAdShowDataset(auth.NewWAPCounterDataset(values))
}

func nativeWaBaoNicknameQuery(site int64, ids []int64) (string, []any, error) {
	if site <= 0 {
		return "", nil, auth.ErrNativeWaBaoDependency
	}
	args := []any{site}
	marks := []string{}
	for _, id := range ids {
		marks = append(marks, "?")
		args = append(args, id)
	}
	marks = append(marks, "0")
	// The original userVO_view retains its userid-only fcount join; do not
	// replace it with per-user lookups or deduplicate away original rows.
	inner := "SELECT userid,idname,HangBiaoShi FROM (" + userInfoView + ") AS `_wabao_users` WHERE siteid=? AND userid IN(" + strings.Join(marks, ",") + ") ORDER BY userid DESC,HangBiaoShi ASC LIMIT 50"
	query := "SELECT userid,idname,HangBiaoShi FROM (SELECT * FROM (" + inner + ") AS `_wabao_first` ORDER BY userid ASC,HangBiaoShi DESC LIMIT 50) AS `_wabao_last` ORDER BY userid DESC,HangBiaoShi ASC"
	return query, args, nil
}

func (s NativeWaBaoPresentationRepository) ReadWaBaoNicknameIdentities(ctx context.Context, site int64, ids []int64, at time.Time) ([]NativeWaBaoNicknameIdentity, error) {
	query, args, err := nativeWaBaoNicknameQuery(site, ids)
	if err != nil {
		return nil, err
	}
	args = append([]any{siteLookupDay(at)}, args...)
	conn, c, done, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	defer conn.Close()
	rows, err := conn.QueryContext(c, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []NativeWaBaoNicknameIdentity
	for rows.Next() {
		var user, name, tie sql.NullString
		if err = rows.Scan(&user, &name, &tie); err != nil {
			return nil, err
		}
		id, e := nativeWaBaoInteger(user)
		if e != nil {
			return nil, e
		}
		result = append(result, NativeWaBaoNicknameIdentity{UserID: id, IDName: name.String})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

const nativeWaBaoChatColumns = "id,siteid,gameEn,gameCn,userid,nickName,content,addtime,ischeck,HangBiaoShi"

func nativeWaBaoChatQuery(site, show int64) (string, []any, error) {
	if site <= 0 || show <= 0 {
		return "", nil, auth.ErrNativeWaBaoDependency
	}
	query, args, err := nativeWaBaoWindow("wap2_games_chat", nativeWaBaoChatColumns, "siteid=?", "id", auth.NativeWaBaoListWindow{Size: show, Page: 1, Total: 100}, true)
	return query, append([]any{site}, args...), err
}

func (s NativeWaBaoPresentationRepository) ReadWaBaoChat(ctx context.Context, site, show int64) ([]NativeWaBaoChat, error) {
	if show <= 0 {
		return nil, nil
	}
	return s.ReadNativeGamesChatList(ctx, site, auth.NativeWaBaoListWindow{Size: show, Page: 1, Total: 100})
}
