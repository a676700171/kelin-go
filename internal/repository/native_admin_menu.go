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

const nativeAdminMenuQuery = "SELECT id,siteid,name,menu,touserid,style,rank,addtime,HangBiaoShi FROM BackGround_menu WHERE siteid=? AND touserid LIKE ? LIMIT 1"

func (r Users) LoadNativeAdminMenu(ctx context.Context, siteID, userID int64) (*auth.NativeAdminMenu, error) {
	if r.DB == nil || r.Timeout <= 0 || siteID <= 0 || userID <= 0 {
		return nil, errors.New("native admin menu dependencies are missing")
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	member := "," + strconv.FormatInt(userID, 10) + ","
	var cells [9]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	if err := r.DB.QueryRowContext(ctx, nativeAdminMenuQuery, siteID, "%"+member+"%").Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	menu := &auth.NativeAdminMenu{Name: cells[2].String, Content: cells[3].String,
		UserIDs: cells[4].String, Style: cells[5].String,
		AddedAt: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
	for _, field := range []struct {
		index int
		name  string
		dest  *int64
	}{
		{0, "id", &menu.ID}, {1, "siteid", &menu.SiteID}, {6, "rank", &menu.Rank}, {8, "HangBiaoShi", &menu.Marker},
	} {
		if cells[field.index].String == "" {
			continue
		}
		value, err := legacy.ParseInt64(cells[field.index].String)
		if err != nil {
			return nil, &AdminAccountColumnError{Column: field.name, Cause: err}
		}
		*field.dest = value
	}
	if cells[7].String != "" {
		var err error
		menu.AddedAt, err = time.ParseInLocation("2006-01-02 15:04:05", cells[7].String, legacy.Shanghai())
		if err != nil || menu.AddedAt.Year() < 1 {
			return nil, &AdminAccountColumnError{Column: "addtime", Cause: legacy.ErrCLRFormat}
		}
		menu.AddedAt = menu.AddedAt.Truncate(time.Second)
	}
	if menu.ID <= 0 || menu.SiteID != siteID || !strings.Contains(menu.UserIDs, member) {
		return nil, errors.New("native admin menu assignment is inconsistent")
	}
	return menu, nil
}
