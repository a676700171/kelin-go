package repository

import (
	"context"
	"database/sql"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type privateMessageHelperShape struct {
	pattern             *regexp.Regexp
	query, column, kind string
}

var privateMessageHelperShapes = []privateMessageHelperShape{
	{regexp.MustCompile(`^SELECT top 1 userid from \[user\] where siteid=(-?[0-9]+) and userid=(-?[0-9]+)$`), "SELECT `userid` FROM `user` WHERE `siteid`=? AND `userid`=? LIMIT 1", "userid", "exists"},
	{regexp.MustCompile(`^select top 1 id from wap_friends where friendtype=1 and siteid=([+0-9 \t\r\n-]+) and userid=([+0-9 \t\r\n-]+) and frienduserid=([+0-9 \t\r\n-]+)$`), "SELECT `id` FROM `wap_friends` WHERE `friendtype`=1 AND `siteid`=? AND `userid`=? AND `frienduserid`=? LIMIT 1", "id", "exists"},
	{regexp.MustCompile(`^select frienduserid from wap_friends where siteid=(-?[0-9]+) and userid=(-?[0-9]+) and friendtype=0$`), "SELECT `frienduserid` FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `friendtype`=0", "frienduserid", "list"},
	{regexp.MustCompile(`^select adminusername from \[class\] where adminusername<>'' and adminusername is not null and userid=(-?[0-9]+)$`), "SELECT `adminusername` FROM `class` WHERE `adminusername` IS NOT NULL AND `userid`=?", "adminusername", "admins"},
	{regexp.MustCompile(`^select count\(id\) as n from wap_message where \(DATEDIFF\(dd, addtime, GETDATE\(\)\) < 1\) and siteid=(-?[0-9]+) and userid=(-?[0-9]+) and isnew=1$`), "SELECT COUNT(`id`) AS `n` FROM `wap_message` WHERE DATEDIFF(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",`addtime`)<1 AND `siteid`=? AND `userid`=? AND `isnew`=1", "n", "count"},
}

func planPrivateMessageHelper(source legacy.Text) (privateMessageHelperShape, []any, error) {
	if !slices.Equal(legacy.TextFromString(source.String()), source) {
		return privateMessageHelperShape{}, nil, privateMessagePending("helper SQL UTF16")
	}
	for _, shape := range privateMessageHelperShapes {
		parts := shape.pattern.FindStringSubmatch(source.String())
		if parts == nil {
			continue
		}
		args := make([]any, len(parts)-1)
		for i, value := range parts[1:] {
			n, err := replyGuardRawInteger(legacy.TextFromString(value))
			if err != nil {
				return shape, nil, privateMessagePending("helper integer literal")
			}
			args[i] = n
		}
		return shape, args, nil
	}
	return privateMessageHelperShape{}, nil, privateMessagePending("original static helper SELECT shape")
}

// Static WapTool calls resolve _ConnStr, not the page's MainBll or message DAL.
// Only existence is observed for TOP queries; list order remains a separate
// source-engine boundary rather than an invented MySQL ORDER BY.
func (c *WAPBLLConnection) QueryWAPPrivateMessageHelper(ctx context.Context, source legacy.Text) (*auth.WAPCountDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, privateMessagePending("saved WapTool helper CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	p, args, err := planPrivateMessageHelper(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, p.query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, []string{p.column}) {
		return nil, privateMessagePending("helper one-column projection")
	}
	var result []*auth.WAPCountRow
	for rows.Next() {
		var cell any = &auth.WAPCountDBNull{}
		if p.kind == "admins" {
			var v sql.NullString
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			// SQL Server <>'' pads trailing U+0020 for this comparison.
			if !v.Valid || strings.TrimRight(v.String, " ") == "" {
				continue
			}
			cell = &auth.WAPCountString{Value: legacy.TextFromString(v.String)}
		} else {
			var v sql.NullInt64
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			if v.Valid {
				if p.kind == "count" {
					if v.Int64 < 0 || v.Int64 > math.MaxInt32 {
						return nil, privateMessagePending("original helper COUNT Int32 overflow")
					}
					cell = &auth.WAPCounterInt32{Value: int32(v.Int64)}
				} else {
					cell = &auth.WAPCountInt64{Value: v.Int64}
				}
			}
		}
		result = append(result, &auth.WAPCountRow{Cells: map[string]any{p.column: cell}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if (p.kind == "list" || p.kind == "admins") && len(result) > 1 {
		return nil, privateMessagePending("unordered helper list source-engine row order")
	}
	if p.kind == "count" && len(result) != 1 {
		return nil, privateMessagePending("helper COUNT cardinality")
	}
	return auth.NewWAPCountDataset(result), nil
}
