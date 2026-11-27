package repository

import (
	"context"
	"strings"

	"kelin-go/internal/auth"
)

func nativeGamesChatModel(scanner nativeWaBaoScanner) (NativeWaBaoChat, error) {
	cells, err := nativeWaBaoCells(scanner, 10)
	if err != nil {
		return NativeWaBaoChat{}, err
	}
	var row NativeWaBaoChat
	row.ID, err = nativeWaBaoInteger(cells[0])
	if err != nil {
		return row, err
	}
	row.SiteID, err = nativeWaBaoInteger(cells[1])
	if err != nil {
		return row, err
	}
	row.GameID, row.GameName = cells[2].String, cells[3].String
	row.UserID, err = nativeWaBaoInteger(cells[4])
	if err != nil {
		return row, err
	}
	row.Nickname = cells[5].String
	// Latest DAL deliberately maps BOTH bracket sides to U+FF3D. The later
	// single ToWML restores them to ']'; do not execute submitted UBB here.
	row.Content = strings.ReplaceAll(strings.ReplaceAll(cells[6].String, "[", "\uff3d"), "]", "\uff3d")
	row.At, err = nativeWaBaoDate(cells[7])
	if err != nil {
		return row, err
	}
	row.IsCheck, err = nativeWaBaoInteger(cells[8])
	if err != nil {
		return row, err
	}
	row.HangBiaoShi, err = nativeWaBaoInteger(cells[9])
	return row, err
}

// Exact original site-wide list. Neither read adds an ischeck/game/user filter.
// The HTTP source must supply its already admitted selected site and original
// page window; this repository is storage, not an authentication factory.
func (s NativeWaBaoPresentationRepository) ReadNativeGamesChatList(ctx context.Context, site int64, window auth.NativeWaBaoListWindow) ([]NativeWaBaoChat, error) {
	if ctx == nil || site <= 0 {
		return nil, auth.ErrNativeWaBaoDependency
	}
	query, limits, err := nativeWaBaoWindow("wap2_games_chat", nativeWaBaoChatColumns, "siteid=?", "id", window, true)
	if err != nil {
		return nil, err
	}
	conn, c, done, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	defer conn.Close()
	rows, err := conn.QueryContext(c, query, append([]any{site}, limits...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []NativeWaBaoChat
	for rows.Next() {
		row, e := nativeGamesChatModel(rows)
		// Original DAL's local partial list is NOT returned on mapping failure;
		// the caller's old listVo remains unchanged. Do not publish a prefix.
		if e != nil {
			return nil, e
		}
		result = append(result, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s NativeWaBaoPresentationRepository) CountNativeGamesChat(ctx context.Context, site int64) (int64, error) {
	if ctx == nil || site <= 0 {
		return 0, auth.ErrNativeWaBaoDependency
	}
	conn, c, done, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return 0, err
	}
	defer done()
	defer conn.Close()
	var total int64
	if err = conn.QueryRowContext(c, "SELECT COUNT(*) FROM `wap2_games_chat` WHERE siteid=?", site).Scan(&total); err != nil {
		return 0, err
	}
	if err = nativeWaBaoInt32(total); err != nil {
		return 0, err
	}
	return total, nil
}

// Store only. No HTTP caller, user identity or session is fabricated. Insert
// completes once on the existing command pool; a later identity failure keeps
// the committed-command marker rather than retrying or pretending rollback.
func (s NativeWaBaoPresentationRepository) AddNativeGamesChat(ctx context.Context, row NativeWaBaoChat) (int64, error) {
	if ctx == nil || row.SiteID <= 0 || row.UserID <= 0 {
		return 0, auth.ErrNativeWaBaoDependency
	}
	if err := nativeWaBaoInt32(row.IsCheck, row.HangBiaoShi); err != nil {
		return 0, err
	}
	at, err := nativeWaBaoDateArg(row.At)
	if err != nil {
		return 0, err
	}
	conn, c, done, err := s.Pool.OpenCommand(ctx)
	if err != nil {
		return 0, err
	}
	defer done()
	defer conn.Close()
	result, err := conn.ExecContext(c, "INSERT INTO `wap2_games_chat` (siteid,gameEn,gameCn,userid,nickName,content,addtime,ischeck,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?)",
		row.SiteID, row.GameID, row.GameName, row.UserID, row.Nickname, row.Content, at, row.IsCheck, row.HangBiaoShi)
	if err != nil {
		return 0, err
	}
	return nativeWaBaoIdentity(result, "games chat insert")
}
