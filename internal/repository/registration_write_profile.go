package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"math"
	"strings"
)

// These full restored-table profiles belong only to the explicit-clock
// registration plans. No shared Visit, reply, bank or payment guard is widened.
func registrationInsertDDLProven(table, ddl string) bool {
	var expected string
	switch table {
	case "user":
		expected = "F341A7D6FDA66110AC7BD054CD3FDC02686AAD24934A624CCEDD8C5801EDFF6D"
	case "wap_message":
		expected = "6FC3FB8FDD6BD4E8789BE9F3E980A9B610C33376E988CFD73A30DC4A73252674"
	case "wap_friends":
		expected = "35F07E42DB12C0B8897444AD2AA6C7BBE2722187D7D64C6F16040182993DFB02"
	default:
		return false
	}
	lines := strings.Split(ddl, "\n")
	for i, line := range lines {
		if table == "user" {
			lines[i] = registrationUserDDLCharsetLine(line)
		} else {
			lines[i] = registrationContinuationDDLCharsetLine(table, line)
		}
	}
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == expected
}

// Fresh SHOW CREATE may spell the inherited charset on these seven original
// continuation columns. Full DDL fingerprints still check every other byte.
func registrationContinuationDDLCharsetLine(table, line string) string {
	prefix, suffix, ok := strings.Cut(line, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	if !ok {
		return line
	}
	allowed := false
	switch table {
	case "wap_message":
		switch prefix {
		case "  `nickname` varchar(50)", "  `title` longtext", "  `content` longtext", "  `tonickname` varchar(50)":
			allowed = true
		}
	case "wap_friends":
		allowed = prefix == "  `friendusername` varchar(50)" || prefix == "  `friendnickname` varchar(50)"
	case "user_regcode":
		allowed = prefix == "  `regcode` varchar(8)"
	}
	if !allowed {
		return line
	}
	return prefix + " COLLATE utf8mb4_bin" + suffix
}

// SHOW CREATE may spell the inherited charset on these exact restored columns.
// Only that redundant spelling is removed; the full DDL hash still checks all
// widths, defaults, NULL rules, indexes and remaining table options.
func registrationUserDDLCharsetLine(line string) string {
	prefix, suffix, ok := strings.Cut(line, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	if !ok {
		return line
	}
	switch prefix {
	case "  `username` varchar(50)",
		"  `nickname` varchar(16)",
		"  `password` varchar(20)",
		"  `managerlvl` varchar(2)",
		"  `shenggao` varchar(20)",
		"  `tizhong` varchar(20)",
		"  `xingzuo` varchar(20)",
		"  `aihao` varchar(100)",
		"  `fenfuo` varchar(10)",
		"  `zhiye` varchar(30)",
		"  `city` varchar(50)",
		"  `mobile` varchar(15)",
		"  `email` varchar(50)",
		"  `moneyname` longtext",
		"  `moneyregular` longtext",
		"  `LastLoginIP` varchar(20)",
		"  `headimg` varchar(100)",
		"  `remark` varchar(50)",
		"  `sitename` varchar(50)",
		"  `siteimg` varchar(100)",
		"  `siteuptip` longtext",
		"  `sitedowntip` longtext",
		"  `siteposition` varchar(10)",
		"  `siterowremark` longtext",
		"  `SaveUpFilesPath` varchar(20)",
		"  `UpFileType` longtext",
		"  `CharFilter` longtext",
		"  `UAFilter` longtext",
		"  `MailServer` longtext",
		"  `MailServerUserName` varchar(15)",
		"  `MailServerPassWord` varchar(10)",
		"  `sitemoneyname` varchar(10)",
		"  `SidTimeOut` varchar(16)",
		"  `lvlNumer` longtext",
		"  `lvlTimeImg` longtext",
		"  `lvlRegular` longtext",
		"  `chuiNiu` varchar(1)",
		"  `version` longtext",
		"  `siteVIP` varchar(1)",
		"  `actionState` varchar(1)":
		return prefix + " COLLATE utf8mb4_bin" + suffix
	default:
		return line
	}
}

type registrationInsertSession interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func guardRegistrationInsert(ctx context.Context, conn *sql.Conn, plan registrationWritePlan) error {
	if conn == nil {
		return registrationWritePending("INSERT connection/table")
	}
	return guardRegistrationInsertSession(ctx, conn, plan)
}

// Only registration's first-command transaction uses this local adapter. The
// shared Visit/reply guards and their connection contracts remain unchanged.
func guardRegistrationInsertSession(ctx context.Context, conn registrationInsertSession, plan registrationWritePlan) error {
	if conn == nil || plan.table != "user" && plan.table != "wap_message" && plan.table != "wap_friends" {
		return registrationWritePending("INSERT connection/table")
	}
	var mode, zone, clock, client, connection, results, catalog, roles string
	var autocommit int
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").
		Scan(&mode, &zone, &autocommit, &clock, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, value := range strings.Split(mode, ",") {
		strict = strict || value == "STRICT_ALL_TABLES" || value == "STRICT_TRANS_TABLES"
	}
	clockValid := clock >= "1900-01-01" && clock < "2079-06-06"
	if plan.table == "wap_friends" {
		clockValid = clock >= "1753-01-01" && clock < "9999-12-31"
	}
	if !strict || zone != "+08:00" || autocommit != 1 || !clockValid || catalog == "" || roles != "NONE" ||
		client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" {
		return registrationWritePending("INSERT strict/autocommit/Shanghai/clock/charset/role profile")
	}
	var table, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+plan.table+"`").Scan(&table, &ddl); err != nil {
		return err
	}
	if table != plan.table || !registrationInsertDDLProven(table, ddl) {
		return registrationWritePending("INSERT full restored table/default profile")
	}
	if err := checkRegistrationInsertSessionPrivileges(ctx, conn, catalog, table); err != nil {
		return err
	}
	var triggers int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='"+table+"'").Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return registrationWritePending("INSERT trigger/@@IDENTITY behavior")
	}
	var increment, offset int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.auto_increment_increment,@@session.auto_increment_offset").Scan(&increment, &offset); err != nil {
		return err
	}
	if increment != 1 || offset != 1 {
		return userVisitStoragePending("INSERT original IDENTITY(1,1) session profile")
	}
	// Refresh metadata only on this held connection, never reset an allocator.
	if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		return err
	}
	var allocator sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='"+table+"' AND TABLE_TYPE='BASE TABLE'").Scan(&allocator); err != nil {
		return err
	}
	if !allocator.Valid || allocator.Int64 <= 0 || allocator.Int64 >= math.MaxInt64 {
		return registrationWritePending("INSERT identity exhaustion/failed allocation domain")
	}
	var maxPacket uint64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet").Scan(&maxPacket); err != nil {
		return err
	}
	// Upper-bound both prepared values and quote-expanded interpolation. The
	// plan never truncates a message to make it fit a different packet limit.
	packet := uint64(len(plan.query)) + 1024
	for _, arg := range plan.args {
		switch value := arg.(type) {
		case string:
			packet += uint64(len(value))*2 + 16
		case int64:
			packet += 32
		default:
			return registrationWritePending("INSERT parameter transport type")
		}
	}
	if packet >= maxPacket {
		return registrationWritePending("INSERT packet/failed identity domain")
	}
	return nil
}

func checkRegistrationInsertPrivileges(ctx context.Context, conn *sql.Conn, catalog, table string) error {
	if conn == nil {
		return registrationWritePending("INSERT privilege scope")
	}
	return checkRegistrationInsertSessionPrivileges(ctx, conn, catalog, table)
}

func checkRegistrationInsertSessionPrivileges(ctx context.Context, conn registrationInsertSession, catalog, table string) error {
	if conn == nil || catalog == "" || table != "user" && table != "wap_message" && table != "wap_friends" {
		return registrationWritePending("INSERT privilege scope")
	}
	return checkRegistrationSessionPrivileges(ctx, conn, catalog, table, 3)
}

const (
	registrationPrivilegeInsert  = 1
	registrationPrivilegeTrigger = 2
	registrationPrivilegeUpdate  = 4
	registrationPrivilegeSelect  = 8
)

func checkRegistrationSessionPrivileges(ctx context.Context, conn registrationInsertSession, catalog, table string, required int) error {
	if conn == nil || catalog == "" || required == 0 || required&^15 != 0 ||
		table != "user" && table != "wap_message" && table != "wap_friends" && table != "user_regcode" {
		return registrationWritePending("registration write privilege scope")
	}
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer rows.Close()
	quotedCatalog := "`" + strings.ReplaceAll(catalog, "`", "``") + "`"
	// A raw backslash in a database-wide grant is a pattern escape when
	// partial_revokes=0, not necessarily the literal catalog's privilege.
	directDatabaseScope := !strings.Contains(catalog, "\\")
	escapedCatalog := strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog)
	escapedScope := "`" + strings.ReplaceAll(escapedCatalog, "`", "``") + "`.*"
	direct, escaped := 0, 0
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			return registrationWritePending("INSERT partial revoke")
		}
		permissions, target, ok := strings.Cut(grant, " ON ")
		if !ok || !strings.HasPrefix(permissions, "GRANT ") {
			continue
		}
		scope, _, ok := strings.Cut(target, " TO ")
		if !ok {
			continue
		}
		mask := 0
		for _, permission := range strings.Split(strings.TrimPrefix(permissions, "GRANT "), ",") {
			switch strings.TrimSpace(permission) {
			case "INSERT":
				mask |= required & registrationPrivilegeInsert
			case "TRIGGER":
				mask |= required & registrationPrivilegeTrigger
			case "UPDATE":
				mask |= required & registrationPrivilegeUpdate
			case "SELECT":
				mask |= required & registrationPrivilegeSelect
			case "ALL PRIVILEGES":
				mask |= required
			}
		}
		if scope == "*.*" || directDatabaseScope && scope == quotedCatalog+".*" || scope == quotedCatalog+".`"+table+"`" {
			direct |= mask
		}
		if scope == escapedScope {
			escaped |= mask
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if direct == required {
		return nil
	}
	if direct|escaped == required {
		var partialRevokes int
		if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partialRevokes); err != nil {
			return err
		}
		if partialRevokes == 0 {
			return nil
		}
	}
	if required == 3 {
		return registrationWritePending("existing INSERT/TRIGGER privileges")
	}
	return registrationWritePending("existing selected registration privileges")
}
