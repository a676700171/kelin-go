package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPClassPathPending = errors.New("original class path-list storage is pending")

const wapClassPathQuery = "SELECT c.classid,c.classname,c.typeid,s.typename,s.typepath,c.`rank`,c.total" + classTreeJoin + " WHERE c.userid=? ORDER BY c.`rank` ASC"

type WAPClassBLL struct {
	connection *WAPBLLConnection
	ctx        context.Context
}

func (r *WAPBLLRuntime) LastClassInstance() legacy.Text {
	if r != nil {
		if value := r.classLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) NewClassBLL(ctx context.Context, instance legacy.Text) (*WAPClassBLL, error) {
	if r == nil {
		return nil, ErrWAPClassPathPending
	}
	r.classLast.Store(&instance)
	if r.Resolve == nil {
		return nil, ErrWAPClassPathPending
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPClassBLL{connection: connection, ctx: ctx}, nil
}

func (b *WAPClassBLL) GetFromPathList(site int64, path legacy.Text) (*auth.WAPClassList, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return nil, ErrWAPClassPathPending
	}
	// This page supplies a fixed non-N literal; do not widen the raw SQL domain.
	if !slices.Equal(path, legacy.TextFromString("bbs/index.aspx")) && !slices.Equal(path, legacy.TextFromString("album/index.aspx")) && !slices.Equal(path, legacy.TextFromString("link/index.aspx")) {
		return nil, fmt.Errorf("%w: original forum/album/link path literal", ErrWAPClassPathPending)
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
	// ExecuteDataset completes before the original sequential model setters.
	var result []*auth.WAPClassModel
	for _, row := range data {
		if !row[4].Valid {
			continue
		}
		key, err := wapClassPathComparisonKey(row[4].String)
		if err != nil {
			return nil, err
		}
		if key != path.String() {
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

// Binary MySQL text is not the original CI_AS predicate. Reuse its witnessed
// alphanumeric comparison domain per slash-separated segment, preserving
// spaces before a slash; SQL ignores only final U+0020 padding.
func wapClassPathComparisonKey(value string) (string, error) {
	if len(legacy.TextFromString(value)) > 1000 {
		return "", fmt.Errorf("%w: typepath NVARCHAR(1000)", ErrWAPClassPathPending)
	}
	parts := strings.Split(value, "/")
	for i, part := range parts {
		key, err := wapVuserComparisonKey(part + "@")
		if err != nil {
			return "", fmt.Errorf("%w: typepath Chinese_PRC_CI_AS domain", ErrWAPClassPathPending)
		}
		parts[i] = strings.TrimSuffix(key, "@")
	}
	return strings.TrimRight(strings.Join(parts, "/"), " "), nil
}

func decodeWAPClassPathRow(row [7]sql.NullString) (*auth.WAPClassModel, error) {
	m := auth.NewWAPClassModel()
	fields := []struct {
		name string
		n    *int64
		t    *legacy.Text
	}{
		{"classid", &m.ClassID, nil}, {"classname", nil, &m.Name},
		{"typeid", &m.TypeID, nil}, {"typename", nil, &m.TypeName},
		{"typepath", nil, &m.TypePath}, {"rank", &m.Rank, nil}, {"total", &m.Total, nil},
	}
	for i, field := range fields {
		if field.n != nil {
			value, err := legacy.ParseInt64(row[i].String)
			if err != nil {
				return nil, &ClassInfoColumnError{Column: field.name, Cause: err}
			}
			*field.n = value
		} else {
			*field.t = legacy.TextFromString(row[i].String)
		}
	}
	return m, nil
}
