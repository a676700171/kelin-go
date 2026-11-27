package repository

import (
	"context"
	"math"
	"time"

	"kelin-go/internal/legacy"
)

const linkAdminDeleteSQL = "DELETE FROM `wap_link` WHERE `id`=? AND `userid`=?"

// This is DAL.Delete(siteid,id), not the separate id-only overload. The page
// ignores the affected result, including a successful zero-row statement.
func (b *WAPLinkBLL) Delete(ctx context.Context, site, id int64) error {
	if b == nil {
		return legacy.ErrCLRNullString
	}
	c := b.connection
	if c == nil || c.CommandDB == nil {
		return linkStoragePending("Delete saved command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan := userVisitWritePlan{table: "wap_link", query: linkAdminDeleteSQL, args: []any{id, site}}
	if err := guardLinkViewWrite(ctx, conn, plan); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, linkAdminDeleteSQL, id, site)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n < 0 || n > math.MaxInt32 {
		return linkStoragePending("Delete ExecuteNonQuery Int32")
	}
	return nil
}
