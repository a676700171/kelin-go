package repository

import (
	"context"

	"kelin-go/internal/auth"
)

// Read order and the bounded list are gamesindex.Page_Load, not game-specific
// aggregates. Missing configurations are interpreted by its GetTodayState.
type NativeGamesDirectoryData struct {
	Ads     *auth.WAPAdShowModel
	Configs []auth.NativeWaBaoConfig
}

type NativeGamesDirectoryRepository struct{ Pool NativeAdminDirectPool }

func nativeGamesDirectoryConfigQuery(site int64) (string, []any, error) {
	if site <= 0 {
		return "", nil, auth.ErrNativeWaBaoDependency
	}
	query, limits, err := nativeWaBaoWindow("wap2_games_config", nativeWaBaoConfigColumns, "siteid=?", "id", auth.NativeWaBaoListWindow{Size: 100, Page: 1, Total: 100}, true)
	return query, append([]any{site}, limits...), err
}

func (s NativeGamesDirectoryRepository) ReadNativeGamesDirectory(ctx context.Context, site int64) (NativeGamesDirectoryData, error) {
	var result NativeGamesDirectoryData
	if ctx == nil || site <= 0 {
		return result, auth.ErrNativeWaBaoDependency
	}
	ads, err := (NativeWaBaoPresentationRepository{Pool: s.Pool}).ReadWaBaoGamesAds(ctx, site)
	if err != nil {
		return result, err
	}
	result.Ads = ads
	query, args, err := nativeGamesDirectoryConfigQuery(site)
	if err != nil {
		return result, err
	}
	conn, c, done, err := s.Pool.OpenRead(ctx)
	if err != nil {
		return result, err
	}
	defer done()
	defer conn.Close()
	rows, err := conn.QueryContext(c, query, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		row, e := nativeWaBaoConfig(rows)
		if e != nil {
			return result, e
		}
		result.Configs = append(result.Configs, row)
	}
	if err = rows.Err(); err != nil {
		return result, err
	}
	if err = rows.Close(); err != nil {
		return result, err
	}
	return result, nil
}
