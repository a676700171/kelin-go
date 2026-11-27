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

// GetMobileFromPathList is separate from the fixed forum path-list caller.
// The old non-N literal is compared after its CP936 roundtrip, not using
// MySQL's imported binary text predicate.
func (b *WAPClassBLL) GetMobileFromPathList(site int64, path legacy.Text) (*auth.WAPClassList, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return nil, ErrWAPClassPathPending
	}
	wire, err := legacy.SQLVarCharCP936(path)
	if err != nil {
		return nil, err
	}
	if strings.ContainsRune(wire.String(), '\'') {
		return nil, fmt.Errorf("%w: mobile raw path SQL literal", ErrWAPClassPathPending)
	}
	key, err := wapClassPathComparisonKey(wire.String())
	if err != nil {
		return nil, err
	}
	conn, err := b.connection.CommandDB.Conn(b.ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	defer cancel()
	rows, err := conn.QueryContext(ctx, wapClassPathQuery, site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var data [][7]sql.NullString
	for rows.Next() {
		var row [7]sql.NullString
		dest := make([]any, len(row))
		for i := range row {
			dest[i] = &row[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		data = append(data, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var result []*auth.WAPClassModel
	for _, row := range data {
		if !row[4].Valid {
			continue
		}
		candidate, err := wapClassPathComparisonKey(row[4].String)
		if err != nil {
			return nil, err
		}
		if candidate != key {
			continue
		}
		model, err := decodeWAPClassPathRow(row)
		if err != nil {
			return nil, err
		}
		result = append(result, model)
	}
	return auth.WAPClassListFromRows(result), nil
}
