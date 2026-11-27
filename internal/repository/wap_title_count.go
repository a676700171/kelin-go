package repository

import (
	"context"
	"fmt"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func titleCountPlan(module, class, site legacy.Text) (string, []any, error) {
	table := ""
	siteColumn, classColumn, condition := "userid", "book_classid", ""
	switch module.String() {
	case "bbs":
		table = "wap_bbs"
	case "article":
		table = "wap_book"
	case "wml":
		table = "wap_wml"
	case "bbsre":
		table = "wap_bbsre"
		siteColumn, classColumn, condition = "devid", "classid", " AND ischeck=0"
	default:
		return "", nil, fmt.Errorf("%w: title count module", auth.ErrWAPTitlePending)
	}
	parse := func(v legacy.Text) (int64, error) {
		if v == nil || !codeSQLInteger(v.String()) {
			return 0, auth.ErrWAPTitlePending
		}
		return strconv.ParseInt(v.String(), 10, 64)
	}
	siteID, err := parse(site)
	if err != nil {
		return "", nil, err
	}
	classID, err := parse(class)
	if err != nil {
		return "", nil, err
	}
	query := "SELECT COUNT(id) FROM `" + table + "` WHERE " + siteColumn + "=?" + condition
	args := []any{siteID}
	if class.String() != "0" {
		query += " AND " + classColumn + "=?"
		args = append(args, classID)
	}
	return query, args, nil
}

func (c *WAPBLLConnection) QueryTitleCount(ctx context.Context, module, class, site legacy.Text) (legacy.Text, error) {
	if c == nil || c.Users.DB == nil {
		return nil, auth.ErrWAPTitlePending
	}
	ctx, cancel := context.WithTimeout(ctx, c.Users.Timeout)
	defer cancel()
	query, args, err := titleCountPlan(module, class, site)
	if err != nil {
		return nil, err
	}
	var n int64
	if err := c.Users.DB.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return nil, err
	}
	if n > 2147483647 {
		return nil, legacy.ErrCLROverflow
	}
	return legacy.TextFromString(strconv.FormatInt(n, 10)), nil
}
