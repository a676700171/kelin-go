package repository

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var wapClassAdminShape = regexp.MustCompile(`^select top 1 classid from \[class\] where userid=(-?[0-9]+) and adminusername is not null and adminusername<>'' and  '\|'\+adminusername\+'\|' like '%\|(-?[0-9]+)\|%'$`)

const wapClassAdminCandidates = "SELECT `classid`,`adminusername` FROM `class` WHERE `userid`=? AND `adminusername` IS NOT NULL"

func classAdminPending(stage string) error {
	return fmt.Errorf("%w: isClassAdmin storage %s", auth.ErrWAPMyFilePending, stage)
}

// Only the numeric, wildcard-free LIKE domain is lowered. Padding inside the
// pipe delimiters is significant, unlike SQL equality's final-space padding.
func wapClassAdminKey(value string) (string, error) {
	key, err := wapVuserComparisonKey(value + "@")
	if err != nil {
		return "", classAdminPending("original CI_AS LIKE domain")
	}
	return strings.TrimSuffix(key, "@"), nil
}

func (c *WAPBLLConnection) QueryWAPClassAdmin(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, classAdminPending("saved WapTool CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return nil, classAdminPending("CommandType.Text")
	}
	parts := wapClassAdminShape.FindStringSubmatch(source.String())
	if parts == nil {
		return nil, classAdminPending("original raw SELECT shape")
	}
	site, err := bbsHasReplyInteger(legacy.TextFromString(parts[1]))
	if err != nil {
		return nil, classAdminPending("raw site numeric literal")
	}
	key, err := wapClassAdminKey(parts[2])
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, wapClassAdminCandidates, site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found *auth.WAPCounterRow
	var unresolved error
	for rows.Next() {
		var id sql.NullInt64
		var admins sql.NullString
		if err := rows.Scan(&id, &admins); err != nil {
			return nil, err
		}
		if !admins.Valid || strings.TrimRight(admins.String, " ") == "" {
			continue
		}
		for _, token := range strings.Split(admins.String, "|") {
			candidate, err := wapClassAdminKey(token)
			if err != nil {
				unresolved = err
				continue
			}
			if candidate == key && found == nil {
				var cell any = &auth.WAPCountDBNull{}
				if id.Valid {
					cell = &auth.WAPCountInt64{Value: id.Int64}
				}
				found = &auth.WAPCounterRow{Cells: map[string]any{"classid": cell}}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// The original only observes existence, not the unordered TOP id winner.
	if found != nil {
		return auth.NewWAPCounterDataset([]*auth.WAPCounterRow{found}), nil
	}
	if unresolved != nil {
		return nil, unresolved
	}
	return auth.NewWAPCounterDataset(nil), nil
}
