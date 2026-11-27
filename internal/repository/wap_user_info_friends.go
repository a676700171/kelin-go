package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapUserInfoColumns = "userid,siteid,purpost,name,sex,age,CM,KG,city,birthday,nation,star,blood,education,profession,monthpay,religion,love,nature,looks,marriage,QQ,Email,speciality,condition,aphorism,loveClothes,loveStar,loveAnimal,loveFood,loveColor,loveMusic,other"
const wapUserInfoMetadataSQL = "SELECT COLUMN_NAME,DATA_TYPE,COLUMN_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='user_Info' ORDER BY ORDINAL_POSITION"

type WAPUserInfoBLL struct {
	connection *WAPBLLConnection
	instance   legacy.Text
	ctx        context.Context
}

func (r *WAPBLLRuntime) NewUserInfoBLL(ctx context.Context, instance legacy.Text) (*WAPUserInfoBLL, error) {
	if r == nil {
		return nil, auth.ErrWAPUserInfoPending
	}
	r.userInfoLast.Store(&instance)
	if r.Resolve == nil {
		return nil, auth.ErrWAPUserInfoPending
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPUserInfoBLL{connection: c, instance: instance, ctx: ctx}, nil
}

func wapUserInfoNativeSQL() string {
	columns := strings.Split(wapUserInfoColumns, ",")
	for i, name := range columns {
		columns[i] = "`" + name + "` AS `" + name + "`"
	}
	// Do not invent an ordering when imported duplicate keys make TOP 1's
	// source-engine row choice unproved. The normal zero/one-row domain is exact.
	return "SELECT " + strings.Join(columns, ",") + ",COUNT(*) OVER () AS `__user_info_count` FROM `user_Info` WHERE `userid`=? AND `siteid`=? LIMIT 1"
}

func guardWAPUserInfoProjection(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, wapUserInfoMetadataSQL)
	if err != nil {
		return err
	}
	defer rows.Close()
	types := make(map[string][2]string)
	for rows.Next() {
		var name, dataType, columnType string
		if err := rows.Scan(&name, &dataType, &columnType); err != nil {
			return err
		}
		types[name] = [2]string{dataType, columnType}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for i, name := range strings.Split(wapUserInfoColumns, ",") {
		typ, ok := types[name]
		if !ok || i < 2 && (typ[0] != "bigint" || typ[1] != "bigint") || i >= 2 && typ[0] != "longtext" {
			return fmt.Errorf("%w: original user_Info projection mapping %s", auth.ErrWAPUserInfoPending, name)
		}
	}
	return nil
}

func (b *WAPUserInfoBLL) GetModel(userID, siteID int64) (*auth.WAPUserInfoModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	// The original model ctor precedes DbHelper/Open, even on an empty dataset.
	model := auth.NewWAPUserInfoModel()
	c := b.connection
	if c == nil || c.Users.DB == nil {
		return nil, auth.ErrWAPUserInfoPending
	}
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	defer cancel()
	conn, err := c.Users.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := guardWAPUserInfoProjection(ctx, conn); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, wapUserInfoNativeSQL(), userID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := strings.Split(wapUserInfoColumns, ",")
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, append(slices.Clone(columns), "__user_info_count")) {
		return nil, auth.ErrWAPUserInfoPending
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if !cells[len(columns)].Valid || cells[len(columns)].String != "1" {
			return nil, fmt.Errorf("%w: source TOP 1 duplicate-key selection", auth.ErrWAPUserInfoPending)
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(columns))}
		for i, name := range columns {
			if !cells[i].Valid {
				row.Cells[name] = &auth.WAPCountDBNull{}
				continue
			}
			if !utf8.ValidString(cells[i].String) {
				return nil, auth.ErrWAPUserInfoPending
			}
			row.Cells[name] = &auth.WAPCountString{Value: legacy.TextFromString(cells[i].String)}
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.MapWAPUserInfoModel(auth.NewWAPCounterDataset(result), auth.WAPUserInfoMapOptions{
		NewModel: func() *auth.WAPUserInfoModel { return model },
	})
}
