package repository

import (
	"context"
	"database/sql"
)

func (r Users) ActiveSystemMessageTitles(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	rows, err := r.DB.QueryContext(ctx, "SELECT msg_title FROM sys_wap_message WHERE valid_date>=NOW()")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var titles []string
	for rows.Next() {
		var title sql.NullString
		if err = rows.Scan(&title); err != nil {
			return nil, err
		}
		titles = append(titles, title.String)
	}
	return titles, rows.Err()
}
