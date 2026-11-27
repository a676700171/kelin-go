package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const referenceUserInfoMobileSQL = "SELECT `nameCN`,`nameEN`,`Mode` FROM `wap2_mobile_UA` WHERE `id`=? LIMIT 1"

// GetMobielUA is a three-column WapTool read, not the login UA model lookup.
func (c *WAPBLLConnection) ReferenceUserInfoMobile(ctx context.Context, id, lang legacy.Text) (legacy.Text, error) {
	empty := legacy.Text{}
	numeric, err := auth.IsWAPReferenceMobileID(id)
	if err != nil || !numeric {
		return empty, err
	}
	key, err := legacy.ParseCLRInt64ZhCN(id)
	if err != nil {
		return nil, err
	}
	rows, err := c.referenceUserInfoQuery(ctx, referenceUserInfoMobileSQL, key)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return empty, nil
	}
	column := "nameCN"
	if len(lang) == 1 && lang[0] == '2' {
		column = "nameEN"
	}
	name, err := rows[0].text(column)
	if err != nil {
		return nil, err
	}
	mode, err := rows[0].text("Mode")
	if err != nil {
		return nil, err
	}
	out := append(legacy.Text{}, name...)
	out = append(out, ' ')
	return append(out, mode...), nil
}
