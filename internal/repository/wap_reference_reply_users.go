package repository

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceReplyUsersPlan(site legacy.Text, ids []int64) (string, []any, error) {
	id, err := strconv.ParseInt(site.String(), 10, 64)
	if err != nil || strconv.FormatInt(id, 10) != site.String() {
		return "", nil, bllPending("reference reply users canonical integer site")
	}
	if len(ids) == 0 || len(ids) > 5 {
		return "", nil, bllPending("reference reply users prepared ID count")
	}
	args := []any{id}
	seen := make(map[int64]bool, len(ids))
	for _, user := range ids {
		if user <= 0 || seen[user] {
			return "", nil, bllPending("reference reply users prepared positive unique IDs")
		}
		seen[user] = true
		args = append(args, user)
	}
	// Book_View appends 0 after its HashSet IDs; the source DAL adds no order.
	query := "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(" + strings.Repeat("?,", len(ids)) + "0)"
	return query, args, nil
}

func referenceReplyUsersCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	switch strings.ToLower(column) {
	case "regtime", "lastlogintime", "endtime", "mybanktime", "actiontime":
		// Convert native storage to a boxed DateTime before the original mapper
		// performs DateTime.ToString followed by its qualified CLR parser.
		cell, err := bbsListDateCell(value.String, column == "regtime" || column == "lastlogintime")
		if err != nil {
			return nil, bllPending("reference reply user date storage " + column)
		}
		return cell, nil
	}
	if !utf8.ValidString(value.String) {
		return nil, bllPending("reference reply user UTF-16 storage " + column)
	}
	return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
}

// GetReferenceReplyUsers is the newer user_DAL.GetUserListVo(string) batch,
// not GetUserInfo or authentication. The caller prepares the first five reply
// IDs and handles its no-ID branch; all 44 source assignments are still mapped.
func (b *WAPUserBLL) GetReferenceReplyUsers(ctx context.Context, site legacy.Text, ids []int64) ([]*auth.WAPUserModel, error) {
	return b.getReferenceReplyUsers(ctx, site, ids, referenceReplyUsersPlan)
}

func (b *WAPUserBLL) getReferenceReplyUsers(ctx context.Context, site legacy.Text, ids []int64, plan func(legacy.Text, []int64) (string, []any, error)) ([]*auth.WAPUserModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.dal.connection == nil || b.dal.connection.CommandDB == nil {
		return nil, bllPending("saved reference reply users command pool")
	}
	conn, err := b.dal.connection.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	query, args, err := plan(site, ids)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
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
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, name := range names {
			column := strings.ToLower(name)
			if _, exists := row.Cells[column]; exists {
				return nil, bllPending("reference reply user duplicate column " + name)
			}
			cell, err := referenceReplyUsersCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	models, err := auth.MapWAPLayoutUserList(auth.NewWAPCounterDataset(result))
	if err != nil || models == nil {
		return nil, err
	}
	users := make([]*auth.WAPUserModel, len(models))
	for i, model := range models {
		users[i] = model.WAPUserModel
	}
	return users, nil
}
