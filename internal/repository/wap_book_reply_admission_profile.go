package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Admission reads the saved owners' current capabilities. It neither resolves
// another BLL nor reserves rows/identities; each later command retains its guard.
func (b *WAPUserBLL) CheckBookReplyWriteProfile(ctx context.Context, includeMessage bool) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil || !c.userVisitWriteFoundRows {
		return bookReplyWritePending("saved MainBLL admission command pool / CLIENT_FOUND_ROWS")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		return err
	}
	if err := guardWAPBBSXiNuHanDDL(ctx, conn, bookReplyPostDDLProven); err != nil {
		return err
	}
	if err := checkBookReplyExistingPrivilege(ctx, conn, "wap_bbs", "UPDATE"); err != nil {
		return err
	}
	if includeMessage {
		if err := guardWAPVisitWrite(ctx, conn, "wap_message", bookReplyMessageDDLProven); err != nil {
			return err
		}
		if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
			return err
		}
		if err := checkBookReplyExistingPrivilege(ctx, conn, "wap_message", "INSERT"); err != nil {
			return err
		}
		var allocator sql.NullInt64
		if err := conn.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_message' AND TABLE_TYPE='BASE TABLE'").Scan(&allocator); err != nil {
			return err
		}
		if !allocator.Valid || allocator.Int64 <= 0 || allocator.Int64 >= math.MaxInt64 {
			return bookReplyWritePending("message identity allocation admission range")
		}
	}
	if err := guardWAPVisitWrite(ctx, conn, "user", bookReplyRewardDDLProven); err != nil {
		return err
	}
	return checkBookReplyExistingPrivilege(ctx, conn, "user", "UPDATE")
}

// Plan only copied parameter containers: nullable values in the actual captured
// array must still be prepared exactly once by the real ExecuteScalar adapter.
func (c *WAPBLLConnection) CheckBBSReplyAddProfile(ctx context.Context, command int32, source legacy.Text, captured []*auth.WAPBBSReplyParameter) error {
	var copied []*auth.WAPBBSReplyParameter
	if captured != nil {
		copied = make([]*auth.WAPBBSReplyParameter, len(captured))
		for i, parameter := range captured {
			if parameter != nil {
				value := *parameter
				copied[i] = &value
			}
		}
	}
	plan, err := planWAPBBSReplyAdd(command, source, copied)
	if err != nil {
		return err
	}
	if c == nil || c.CommandDB == nil {
		return replyAddPending("saved reply DAL admission command pool")
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := guardWAPBBSReplyAdd(ctx, conn, plan.packetBytes); err != nil {
		return err
	}
	return checkBookReplyExistingPrivilege(ctx, conn, "wap_bbsre", "INSERT")
}

func checkBookReplyExistingPrivilege(ctx context.Context, conn *sql.Conn, table, privilege string) error {
	if table != "wap_bbs" && table != "wap_message" && table != "user" && table != "wap_bbsre" || privilege != "INSERT" && privilege != "UPDATE" {
		return bookReplyWritePending("admission privilege scope")
	}
	var catalog string
	if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil {
		return err
	}
	if catalog == "" {
		return bookReplyWritePending("admission saved catalog")
	}
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer rows.Close()
	quotedCatalog := "`" + strings.ReplaceAll(catalog, "`", "``") + "`"
	escapedCatalog := strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog)
	escapedDatabaseScope := "`" + strings.ReplaceAll(escapedCatalog, "`", "``") + "`.*"
	allowed := false
	escapedAllowed := false
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			return bookReplyWritePending("admission partial revoke")
		}
		permissions, target, ok := strings.Cut(grant, " ON ")
		if !ok || !strings.HasPrefix(permissions, "GRANT ") {
			continue
		}
		scope, _, ok := strings.Cut(target, " TO ")
		if !ok {
			continue
		}
		direct := scope == "*.*" || scope == quotedCatalog+".*" || scope == quotedCatalog+".`"+table+"`"
		escaped := scope == escapedDatabaseScope
		for _, value := range strings.Split(strings.TrimPrefix(permissions, "GRANT "), ",") {
			value = strings.TrimSpace(value)
			matches := value == privilege || value == "ALL PRIVILEGES"
			allowed = allowed || direct && matches
			escapedAllowed = escapedAllowed || escaped && matches
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !allowed && escapedAllowed {
		// Escaped database wildcards name this literal catalog only when
		// partial_revokes is off. Do not reinterpret a different literal name.
		var partialRevokes int
		if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partialRevokes); err != nil {
			return err
		}
		allowed = partialRevokes == 0
	}
	if !allowed {
		return fmt.Errorf("%w: admission existing %s on %s", ErrWAPBookReplyWritePending, privilege, table)
	}
	return nil
}
