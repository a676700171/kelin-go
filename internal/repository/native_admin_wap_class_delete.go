package repository

import (
	"context"
	"database/sql"
	"strings"
)

const nativeAdminWAPClassDeleteSQL = "DELETE FROM `class` WHERE `classid`=? AND `userid`=?"

type NativeAdminWAPClassDeleteInput struct{ SiteID, ClassID int64 }
type NativeAdminWAPClassDeleteResult struct{ Started, Completed, RetryForbidden bool }

// DELETE never invokes INSERT defaults. This local complete existing-row
// schema witness still excludes unexpected class DDL and unqualified triggers.
func nativeAdminWAPClassDeleteDDLProven(ddl string) bool {
	return toGroupViewClassReadDDLProven(ddl)
}

func (r NativeAdminClassRepository) DeleteWAPClass(ctx context.Context, in NativeAdminWAPClassDeleteInput) (NativeAdminWAPClassDeleteResult, error) {
	var out NativeAdminWAPClassDeleteResult
	if in.SiteID <= 0 || in.ClassID < 0 {
		return out, ErrNativeAdminClass
	}
	conn, scoped, cancel, err := r.Pool.OpenCommand(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer conn.Close()
	if err := guardWAPWriteTableMetadata(scoped, conn, "class", nativeAdminWAPClassDeleteDDLProven, r.Pool.Binding.Schema); err != nil {
		return out, err
	}
	if err := guardNativeAdminWAPClassDeleteReferences(scoped, conn, r.Pool.Binding.Schema); err != nil {
		return out, err
	}
	return nativeAdminWAPClassDeleteOnLease(scoped, conn, in)
}

const nativeAdminWAPClassDeleteReferencesSQL = "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='class' AND DELETE_RULE IN ('CASCADE','SET NULL')"

// This is metadata validation, not an original child/content business query.
// A local class DDL cannot reveal inbound references on other schema tables.
func guardNativeAdminWAPClassDeleteReferences(ctx context.Context, conn *sql.Conn, catalog string) error {
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	visible, escapedVisible := false, false
	quoted := "`" + strings.ReplaceAll(catalog, "`", "``") + "`.*"
	escaped := "`" + strings.ReplaceAll(strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog), "`", "``") + "`.*"
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			rows.Close()
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			rows.Close()
			return userVisitStoragePending("DELETE complete schema metadata with partial revokes")
		}
		parts := strings.SplitN(grant, " ON ", 2)
		if len(parts) != 2 || !strings.HasPrefix(parts[0], "GRANT ") {
			continue
		}
		scope := strings.SplitN(parts[1], " TO ", 2)
		if len(scope) != 2 {
			continue
		}
		for _, privilege := range strings.Split(strings.TrimPrefix(parts[0], "GRANT "), ",") {
			full := strings.TrimSpace(privilege) == "SELECT" || strings.TrimSpace(privilege) == "ALL PRIVILEGES"
			visible = visible || full && (scope[0] == "*.*" || scope[0] == quoted)
			escapedVisible = escapedVisible || full && scope[0] == escaped
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !visible && escapedVisible {
		var partialRevokes int
		if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partialRevokes); err != nil {
			return err
		}
		visible = partialRevokes == 0
	}
	if !visible {
		return userVisitStoragePending("DELETE complete schema SELECT metadata visibility")
	}
	var cascades int
	if err := conn.QueryRowContext(ctx, nativeAdminWAPClassDeleteReferencesSQL).Scan(&cascades); err != nil {
		return err
	}
	if cascades != 0 {
		return userVisitStoragePending("DELETE inbound CASCADE/SET NULL is not original class-only behavior")
	}
	return nil
}

func nativeAdminWAPClassDeleteOnLease(ctx context.Context, conn *sql.Conn, in NativeAdminWAPClassDeleteInput) (NativeAdminWAPClassDeleteResult, error) {
	out := NativeAdminWAPClassDeleteResult{Started: true, RetryForbidden: true}
	// Latest class_BLL -> class_DAL.Delete(site,class) executes exactly this
	// scoped statement. No child recursion/content cleanup or rowcount gate.
	_, err := conn.ExecContext(ctx, nativeAdminWAPClassDeleteSQL, in.ClassID, in.SiteID)
	out.Completed = err == nil
	return out, err
}
