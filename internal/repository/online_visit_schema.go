package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"
)

// Complete SHOW CREATE values captured from the independently verified online
// backup working copy on 2026-11-07. Only its changing identity counter varies.
// Missing GETDATE defaults are safe only in the explicit-clock Visit plans and
// SID UPDATE below, not in registration, general inserts or financial commands.
func onlineVisitDDLProven(table, ddl string) bool {
	var expected string
	switch table {
	case "user":
		expected = "F341A7D6FDA66110AC7BD054CD3FDC02686AAD24934A624CCEDD8C5801EDFF6D"
	case "fcount":
		expected = "54F3446BDB7E587F8340AB6A772D4E9F4AE6CBB0E6D1B122DBACB307A4CA3A69"
	case "vcount":
		expected = "0DCBF2867416C67F0F6F9D3D017FB06416355371C090D040AFD4D3D559D452D1"
	case "wap_log":
		expected = "3080C0F3AA4B6BD3F7C632E5CA3E7C409F464F4114FBB90F87890B51AC13FD34"
	default:
		return false
	}
	lines := strings.Split(ddl, "\n")
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == expected
}

// Keep the old shared guards unchanged: purchases, bank operations, posting
// and registration also call them and need separate new-schema acceptance.
func visitCommandDDLProven(plan userVisitWritePlan) func(string) bool {
	var original func(string) bool
	switch plan.table {
	case "user":
		original = userVisitWriteDDLProven
	case "fcount":
		original = fcountVisitWriteDDLProven
	case "vcount":
		original = vcountVisitWriteDDLProven
	case "wap_log":
		original = wapLogVisitWriteDDLProven
	default:
		return nil
	}
	if plan.chargeMoney {
		return original
	}
	return func(ddl string) bool {
		return original(ddl) || onlineVisitDDLProven(plan.table, ddl)
	}
}

func guardWAPLoginSIDWrite(ctx context.Context, conn *sql.Conn) error {
	var auto int
	var client, connection, results, catalog, roles string
	if err := conn.QueryRowContext(ctx, "SELECT @@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&auto, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	if auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" {
		return ErrAdminLayoutTipStoragePending
	}
	return guardWAPWriteTableMetadata(ctx, conn, "user", visitCommandDDLProven(userVisitWritePlan{table: "user"}), catalog)
}
