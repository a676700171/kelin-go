package repository

import (
	"context"
	"database/sql"
	"strings"
)

// These definitions encode the complete two-table metadata captured from the
// authorized working schema, not tables to create or migrations to run.
func nativeMemberCountDDL(table string) string {
	var columns []string
	if table == "wap_vcount_everydate" {
		columns = []string{"`id` bigint NOT NULL AUTO_INCREMENT", "`siteid` bigint NOT NULL", "`types` bigint NOT NULL", "`everyDate` datetime(3) NOT NULL"}
		for n, name := range nativeMemberCountColumns[4:29] {
			definition := "`" + name + "` bigint NOT NULL"
			if n < 4 {
				definition += " DEFAULT '0'"
			}
			columns = append(columns, definition)
		}
		columns = append(columns, "`HangBiaoShi` int DEFAULT NULL", "UNIQUE KEY `PK_ID` (`id`)", "KEY `PK_types` (`siteid`,`types`)", "KEY `PK_everyDate` (`everyDate`)")
	} else if table == "wap_vcount_detail" {
		columns = []string{"`id` bigint NOT NULL AUTO_INCREMENT", "`siteid` bigint NOT NULL", "`types` bigint NOT NULL", "`bookid` bigint NOT NULL"}
		for _, column := range []struct{ name, domain string }{
			{"localURL", "varchar(300)"}, {"welcomeURL", "varchar(300)"}, {"fromTypes", "varchar(4)"}, {"search", "varchar(10)"}, {"searchKey", "varchar(10)"},
			{"UA", "longtext"}, {"browser", "varchar(10)"}, {"IP", "varchar(20)"}, {"city1", "varchar(10)"}, {"city2", "varchar(10)"}, {"net", "varchar(2)"},
		} {
			definition := "`" + column.name + "` " + column.domain + " COLLATE utf8mb4_bin"
			if column.domain != "longtext" {
				definition += " DEFAULT NULL"
			}
			columns = append(columns, definition)
		}
		columns = append(columns, "`everyDate` datetime(3) DEFAULT NULL", "`HangBiaoShi` int DEFAULT NULL", "`mobile` varchar(20) COLLATE utf8mb4_bin DEFAULT NULL", "`cookies` varchar(16) COLLATE utf8mb4_bin DEFAULT NULL", "`userid` bigint NOT NULL DEFAULT '0'", "`classname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL", "`book_title` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL", "UNIQUE KEY `PK_ID` (`id`)", "KEY `PK_vcount_siteid` (`siteid`)", "KEY `PK_v_addtime` (`everyDate`)")
	} else {
		return ""
	}
	return "CREATE TABLE `" + table + "` (\n  " + strings.Join(columns, ",\n  ") + "\n) ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
}

func nativeMemberCountDDLProven(table, ddl string) bool {
	expected := nativeMemberCountDDL(table)
	if expected == "" {
		return false
	}
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	lines := strings.Split(ddl, "\n")
	n := len(lines) - 1
	base := ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	if lines[n] == base {
		lines[n] = strings.Replace(base, "ENGINE=InnoDB ", "ENGINE=InnoDB AUTO_INCREMENT=0 ", 1)
	} else {
		lines[n] = visitWriteDDLIdentityLine(lines[n])
	}
	return strings.Join(lines, "\n") == expected
}

func guardNativeMemberCountTable(ctx context.Context, conn *sql.Conn, table, catalog string) error {
	if catalog == "" || nativeMemberCountDDL(table) == "" {
		return ErrNativeMemberCountUnavailable
	}
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != table || !nativeMemberCountDDLProven(table, ddl) {
		return ErrNativeMemberCountUnavailable
	}
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer rows.Close()
	quoted := "`" + strings.ReplaceAll(catalog, "`", "``") + "`"
	escaped := "`" + strings.ReplaceAll(strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog), "`", "``") + "`.*"
	visible, escapedVisible := false, false
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			return ErrNativeMemberCountUnavailable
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
			if p := strings.TrimSpace(privilege); p == "TRIGGER" || p == "ALL PRIVILEGES" {
				visible = visible || scope[0] == "*.*" || scope[0] == quoted+".*" || scope[0] == quoted+".`"+table+"`"
				escapedVisible = escapedVisible || scope[0] == escaped
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !visible && escapedVisible {
		var partial int
		if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partial); err != nil {
			return err
		}
		visible = partial == 0
	}
	if !visible {
		return ErrNativeMemberCountUnavailable
	}
	var triggers int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", table).Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return ErrNativeMemberCountUnavailable
	}
	return nil
}
