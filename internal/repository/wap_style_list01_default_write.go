package repository

import (
	"context"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
)

// The online backup has no create_time default and retains ROW_FORMAT=DYNAMIC.
// This full profile is admitted only for the two site-scoped style_type UPDATEs,
// never for CSS creation/import, shared layout writes, or system-wide defaults.
func styleList01DefaultDDLProven(ddl string) bool {
	if wapIndexEditStyleDDLProven(ddl) {
		return true
	}
	for name, kind := range map[string]string{"style_name": "varchar(20)", "style": "longtext", "style_color": "varchar(7)"} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	return wapIndexEditDDLHash(ddl) == "213AD6C586C3EF0401AF28E0958BAC8C78468646F9F8D878B105B6A49893FBB7"
}

func styleList01DefaultPlan(command auth.WapIndexEditStyleCommand) (WapIndexEditStylePlan, error) {
	plan, err := ParseWapIndexEditStylePlan(command)
	if err != nil {
		return plan, err
	}
	if !plan.HasSiteID {
		return WapIndexEditStylePlan{}, auth.ErrWAPStyleList01Pending
	}
	return plan, nil
}

func (c *WAPBLLConnection) ExecuteWAPStyleList01Default(ctx context.Context, command auth.WapIndexEditStyleCommand) (int, error) {
	if c == nil || c.CommandDB == nil || !database.LegacyCommandUsesMatchedRows(c.CommandDB) {
		return 0, auth.ErrWAPStyleList01Pending
	}
	plan, err := styleList01DefaultPlan(command)
	if err != nil {
		return 0, err
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if err := guardWapIndexEditWrite(ctx, conn, "wap2_style", styleList01DefaultDDLProven); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.Query, plan.ID, plan.SiteID)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, auth.ErrWAPStyleList01Pending
	}
	return int(count), nil
}
