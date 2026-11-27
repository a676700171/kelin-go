package repository

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceActivityBLL struct{ summary *WAPReferenceUserInfoBLL }

func activityStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPReferenceActivityPending, stage)
}

func (r *WAPBLLRuntime) NewReferenceActivityBLL(instance legacy.Text) (*WAPReferenceActivityBLL, error) {
	b, err := r.NewReferenceUserInfoBLL("wap_log", instance)
	if err != nil {
		return nil, err
	}
	return &WAPReferenceActivityBLL{summary: b}, nil
}

var activityMyPredicate = regexp.MustCompile(`^ siteid=([+-]?[0-9]+) and oper_type=1 and oper_userid=([+-]?[0-9]+)$`)
var activityFriendsPredicate = regexp.MustCompile(`^siteid=([+-]?[0-9]+) and oper_type=1 and oper_userid in\(select frienduserid from wap_friends where siteid=([+-]?[0-9]+) and friendtype=0 and userid=([+-]?[0-9]+)\) $`)

func referenceActivityWhere(raw legacy.Text) (string, []any, error) {
	parts := activityMyPredicate.FindStringSubmatch(raw.String())
	where := "`siteid`=? AND `oper_type`=1 AND `oper_userid`=?"
	if parts == nil {
		parts = activityFriendsPredicate.FindStringSubmatch(raw.String())
		where = "`siteid`=? AND `oper_type`=1 AND `oper_userid` IN (SELECT `frienduserid` FROM `wap_friends` WHERE `siteid`=? AND `friendtype`=0 AND `userid`=?)"
	}
	if parts == nil {
		return "", nil, activityStoragePending("non-source or non-integral activity predicate")
	}
	args := make([]any, len(parts)-1)
	for i, value := range parts[1:] {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return "", nil, activityStoragePending("activity SQL numeric literal")
		}
		args[i] = n
	}
	return where, args, nil
}

func (b *WAPReferenceActivityBLL) Count(ctx context.Context, condition legacy.Text) (int32, error) {
	if b == nil || b.summary == nil {
		return 0, activityStoragePending("saved activity BLL")
	}
	conn, ctx, cancel, err := b.summary.open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	where, args, err := referenceActivityWhere(condition)
	if err != nil {
		return 0, err
	}
	var count int64
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_log` WHERE "+where, args...).Scan(&count); err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, activityStoragePending("SQL COUNT Int32 overflow")
	}
	return int32(count), nil
}

func referenceActivityListSQL(q auth.WAPReferenceUserInfoListQuery) (string, []any, error) {
	where, args, err := referenceActivityWhere(q.Where)
	if err != nil {
		return "", nil, err
	}
	if q.Fields.String() != "*" || q.Order.String() != "id" || q.Direction != 1 {
		return "", nil, activityStoragePending("activity stored-procedure arguments")
	}
	for _, n := range []int64{q.Total, q.Size, q.Page} {
		if n < -2147483648 || n > 2147483647 {
			return "", nil, legacy.ErrCLROverflow
		}
	}
	// SQL Server calculates these with checked Int32 arithmetic, even though
	// Page_Load stores long fields. Keep the nested TOP shape for stale counts.
	inner := q.Size * q.Page
	if inner < -2147483648 || inner > 2147483647 {
		return "", nil, activityStoragePending("SQL page product overflow")
	}
	delta := inner - q.Total
	if delta < -2147483648 || delta > 2147483647 {
		return "", nil, activityStoragePending("SQL return-count subtraction overflow")
	}
	returned := q.Size
	if delta > 0 {
		returned -= delta
	}
	if returned < -2147483648 || returned > 2147483647 {
		return "", nil, activityStoragePending("SQL return-count overflow")
	}
	if returned < 0 || inner < 0 {
		return "", nil, activityStoragePending("SQL negative TOP")
	}
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap_log` WHERE " + where + " ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT ?) AS activity_inner ORDER BY `id` ASC,`HangBiaoShi` DESC LIMIT ?) AS activity_outer ORDER BY `id` DESC,`HangBiaoShi` ASC"
	return query, append(args, inner, returned), nil
}

func (b *WAPReferenceActivityBLL) List(ctx context.Context, q auth.WAPReferenceUserInfoListQuery) ([]*auth.WAPReferenceActivityItem, error) {
	if b == nil || b.summary == nil {
		return nil, activityStoragePending("saved activity BLL")
	}
	conn, ctx, cancel, err := b.summary.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	query, args, err := referenceActivityListSQL(q)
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
	var out []*auth.WAPReferenceActivityItem
	for _, row := range rows {
		item, err := mapReferenceActivityItem(row)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func mapReferenceActivityItem(row referenceUserInfoRow) (*auth.WAPReferenceActivityItem, error) {
	out := &auth.WAPReferenceActivityItem{}
	// HangBiaoShi participates in sorting but the original list mapper never
	// assigns it. Parse every other mapped field in the original access order.
	for _, field := range []struct {
		name   string
		kind   byte
		number *int64
		text   *legacy.Text
	}{
		{"id", 'n', &out.ID, nil}, {"siteid", 'n', &out.SiteID, nil}, {"oper_userid", 'n', &out.OperUserID, nil},
		{"oper_nickname", 's', nil, &out.OperNickname}, {"oper_type", 'o', &out.OperType, nil},
		{"log_info", 's', nil, &out.LogInfo}, {"oper_ip", 's', nil, &out.OperIP}, {"oper_time", 'd', nil, nil},
	} {
		value, err := row.text(field.name)
		if err != nil {
			return nil, err
		}
		switch field.kind {
		case 's':
			*field.text = value
		case 'n', 'o':
			if field.kind == 'o' && len(value) == 0 {
				continue
			}
			n, err := legacy.ParseCLRInt64ZhCN(value)
			if err != nil {
				return nil, &UserInfoColumnError{Column: field.name, Cause: err}
			}
			*field.number = n
		case 'd':
			out.OperTime, err = referenceUserInfoDate(value)
			if err != nil {
				return nil, &UserInfoColumnError{Column: field.name, Cause: err}
			}
		}
	}
	return out, nil
}
