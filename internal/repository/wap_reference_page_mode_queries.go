package repository

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var referenceLayoutWhere = regexp.MustCompile(`^siteid=(-?[0-9]+) and ishidden=1 and issystem= 0 order by rank asc$`)

func (b *WAPReferencePageModelBLL) GetLayoutListFromSource(ctx context.Context, where legacy.Text) ([]*auth.WAPReferencePageModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	parts := referenceLayoutWhere.FindStringSubmatch(where.String())
	if parts == nil {
		return nil, fmt.Errorf("%w: layout PageModel predicate", auth.ErrWAPReferencePageModePending)
	}
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(parts[1]))
	if err != nil {
		return nil, err
	}
	return b.GetLayoutListVo(ctx, site)
}

const referenceAncestorQuery = "SELECT `childid` FROM `class` WHERE `userid`=? AND `classid`=? LIMIT 1"

// The caller supplies WapTool's saved connection, not a newly resolved class
// BLL. TOP1 has no ORDER BY, and no cycle or repeated-parent filter is added.
func (c *WAPBLLConnection) QueryWAPReferenceAncestors(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPReferenceAncestorParameter) (*auth.WAPCounterDataset, error) {
	pending := func(name string) error {
		return fmt.Errorf("%w: ancestor %s", auth.ErrWAPReferencePageModePending, name)
	}
	if c == nil || c.CommandDB == nil {
		return nil, pending("saved CommandDB")
	}
	if command != 1 || !slices.Equal(source, legacy.TextFromString("select top 1 childid from [class] where userid=@siteid and classid=@classid")) || len(parameters) != 2 {
		return nil, pending("original query shape")
	}
	args := make([]any, 2)
	for i, name := range []string{"@siteid", "@classid"} {
		p := parameters[i]
		if p == nil || p.Type != 0 || !slices.Equal(p.Name, legacy.TextFromString(name)) {
			return nil, pending("BigInt parameter shape")
		}
		args[i] = p.Value
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	rows, err := conn.QueryContext(ctx, referenceAncestorQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []sql.NullInt64
	for rows.Next() {
		var value sql.NullInt64
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	var result []*auth.WAPCounterRow
	for _, value := range values {
		var cell any = &auth.WAPCountDBNull{}
		if value.Valid {
			cell = &auth.WAPCountInt64{Value: value.Int64}
		}
		result = append(result, &auth.WAPCounterRow{Cells: map[string]any{"childid": cell}})
	}
	return auth.NewWAPCounterDataset(result), nil
}
