package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

var ErrNativeAdminDeleteMetadataVisibility = errors.New("native deletion metadata visibility is incomplete")

// MySQL 8.4.7 CAN_ACCESS_TABLE retains global REFERENCES via check_access's
// table/column-check branch, then accepts it in TABLE_OP_ACLS. This proves FK
// child-table ACL visibility across schemas without requiring global SELECT.
// The caller still rejects actual FKs/triggers and owns the bound role-free lease.
func nativeAdminDeleteMetadataGrantsVisible(catalog string, tables []string, grants []string, partialRevokes int) bool {
	if catalog == "" || strings.ContainsAny(catalog, "\x00\r\n") || len(tables) == 0 || partialRevokes != 0 && partialRevokes != 1 {
		return false
	}
	visible := make(map[string]bool, len(tables))
	for _, table := range tables {
		if table == "" || strings.ContainsAny(table, "\x00\r\n") {
			return false
		}
		if _, duplicate := visible[table]; duplicate {
			return false
		}
		visible[table] = false
	}
	quote := func(name string) string { return "`" + strings.ReplaceAll(name, "`", "``") + "`" }
	quotedCatalog := quote(catalog)
	escapedCatalog := quote(strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog))
	completeFK := false
	for _, raw := range grants {
		grant := strings.TrimSpace(raw)
		// SHOW GRANTS exposes partial restrictions as REVOKE rows. Reject all
		// such rows, rather than infer that an unseen child schema is harmless.
		if strings.HasPrefix(grant, "REVOKE") {
			return false
		}
		if !strings.HasPrefix(grant, "GRANT ") {
			return false
		}
		parts := strings.SplitN(strings.TrimPrefix(grant, "GRANT "), " ON ", 2)
		// Role grants have no ON clause; the enclosing pool requires CURRENT_ROLE=NONE.
		if len(parts) != 2 {
			continue
		}
		to := strings.SplitN(parts[1], " TO ", 2)
		if len(to) != 2 || to[1] == "" {
			return false
		}
		scope := to[0]
		global := scope == "*.*"
		// Database grants are patterns with partial_revokes=0, while table
		// grants always use literal DB names. A raw backslash is not evidence
		// of an exact database-pattern match; only the explicit escaped form is.
		schema := scope == quotedCatalog+".*" && (partialRevokes == 1 || !strings.Contains(catalog, "\\")) || partialRevokes == 0 && scope == escapedCatalog+".*"
		for _, rawPrivilege := range strings.Split(parts[0], ",") {
			privilege := strings.TrimSpace(rawPrivilege)
			all := privilege == "ALL PRIVILEGES"
			completeFK = completeFK || global && (all || privilege == "SELECT" || privilege == "REFERENCES")
			if !all && privilege != "TRIGGER" {
				continue
			}
			for table := range visible {
				visible[table] = visible[table] || global || schema || scope == quotedCatalog+"."+quote(table)
			}
		}
	}
	if !completeFK {
		return false
	}
	for _, present := range visible {
		if !present {
			return false
		}
	}
	return true
}

func nativeAdminDeleteMetadataVisibility(ctx context.Context, conn *sql.Conn, catalog string, tables []string) error {
	if ctx == nil || conn == nil {
		return ErrNativeAdminDeleteMetadataVisibility
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	var grants []string
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return errors.Join(err, rows.Close())
		}
		grants = append(grants, grant)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	var partial int
	if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partial); err != nil {
		return err
	}
	if !nativeAdminDeleteMetadataGrantsVisible(catalog, tables, grants, partial) {
		return ErrNativeAdminDeleteMetadataVisibility
	}
	return ctx.Err()
}
