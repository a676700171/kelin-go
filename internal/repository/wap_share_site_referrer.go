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

var ErrWAPShareSiteReferrerPending = errors.New("original shareSite referrer query is pending")

const wapShareSiteReferrerSQL = "SELECT `userid` FROM `wap_friends` WHERE `siteid`=? AND `friendtype`=5 AND `frienduserid`=?"

func shareSiteReferrerPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPShareSiteReferrerPending, stage)
}

func parseWAPShareSiteReferrerSQL(source legacy.Text) (int64, int64, error) {
	const prefix = "select userid  from wap_friends where siteid="
	const separator = " and  friendtype=5  and  frienduserid ="
	if !slices.Equal(legacy.TextFromString(source.String()), source) {
		return 0, 0, shareSiteReferrerPending("raw SELECT UTF16")
	}
	query, found := strings.CutPrefix(source.String(), prefix)
	if !found {
		return 0, 0, shareSiteReferrerPending("original referrer SELECT shape")
	}
	site, user, found := strings.Cut(query, separator)
	if !found {
		return 0, 0, shareSiteReferrerPending("original referrer predicates")
	}
	siteID, err := replyGuardRawInteger(legacy.TextFromString(site))
	if err != nil {
		return 0, 0, shareSiteReferrerPending("siteid signed BIGINT literal")
	}
	userID, err := replyGuardRawInteger(legacy.TextFromString(user))
	if err != nil {
		return 0, 0, shareSiteReferrerPending("frienduserid signed BIGINT literal")
	}
	return siteID, userID, nil
}

// The caller supplies the saved WapTool owner, independently of the page BLL.
// This candidate preserves its guarded command pool; it is not a storage
// acceptance result or proof of a native first-row winner for multiple rows.
func (c *WAPBLLConnection) QueryWAPShareSiteReferrer(ctx context.Context, commandType int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, shareSiteReferrerPending("saved WapTool CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// SqlHelper opens its saved connection before assigning CommandTimeout.
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if commandType != 1 {
		return nil, shareSiteReferrerPending("CommandType.Text")
	}
	siteID, userID, err := parseWAPShareSiteReferrerSQL(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, wapShareSiteReferrerSQL, siteID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, []string{"userid"}) {
		return nil, shareSiteReferrerPending("exact userid projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != 1 || types[0].DatabaseTypeName() != "BIGINT" {
		return nil, shareSiteReferrerPending("original signed BIGINT userid mapping")
	}
	var result []*auth.WAPCountRow
	for rows.Next() {
		var value sql.NullInt64
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var cell any = &auth.WAPCountDBNull{}
		if value.Valid {
			cell = &auth.WAPCountInt64{Value: value.Int64}
		}
		result = append(result, &auth.WAPCountRow{Cells: map[string]any{"userid": cell}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// Fill completes before Page_Load observes Count and the first row.
	// Neither a LIMIT nor a synthetic sort can establish SQL Server's winner.
	if len(result) > 1 {
		return nil, shareSiteReferrerPending("unordered referrer first-row source-engine witness")
	}
	return auth.NewWAPCountDataset(result), nil
}
