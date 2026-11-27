package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeAdminDirectUserSnapshotSQL(columns []string) string {
	return "SELECT " + nativeAdminDirectAccountProjection(columns) + " FROM `user` WHERE `userid`=? AND `siteid`=? LIMIT 2"
}

func nativeAdminDirectReadUserSnapshot(ctx context.Context, conn *sql.Conn, columns []string, siteID, userID int64) ([]sql.NullString, error) {
	rows, err := conn.QueryContext(ctx, nativeAdminDirectUserSnapshotSQL(columns), userID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return nil, nativeAdminDirectAccountFailure("complete raw SID projection", err)
	}
	var cells []sql.NullString
	for rows.Next() {
		if cells != nil {
			return nil, ErrNativeAdminDirectAccountConflict
		}
		cells = make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range dest {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for i, expected := range []int64{userID, siteID} {
			value := cells[i]
			if !value.Valid || value.String != strconv.FormatInt(expected, 10) {
				return nil, ErrNativeAdminDirectAccountConflict
			}
		}
		for _, cell := range cells {
			if cell.Valid && !utf8.ValidString(cell.String) {
				return nil, nativeAdminDirectAccountFailure("raw user UTF8 cells", nil)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cells == nil {
		return nil, ErrNativeAdminDirectAccountConflict
	}
	return cells, nil
}

func nativeAdminDirectSIDUpdate(columns []string, cells []sql.NullString, sid string) (string, []any, int64, error) {
	if len(columns) != len(cells) || len(cells) < 2 {
		return "", nil, 0, ErrNativeAdminDirectAccountInvalid
	}
	predicates := []string{"`userid`=?", "`siteid`=?"}
	args := []any{sid, cells[0].String, cells[1].String}
	packet := int64(4096 + len(sid)*2)
	for i, column := range columns {
		predicates = append(predicates, "BINARY `"+column+"` <=> BINARY ?")
		cell := cells[i]
		if cell.Valid {
			if int64(len(cell.String)) > (math.MaxInt64-packet-32)/2 {
				return "", nil, 0, ErrNativeAdminDirectAccountInvalid
			}
			packet += int64(len(cell.String))*2 + 32
			args = append(args, cell.String)
		} else {
			if packet > math.MaxInt64-32 {
				return "", nil, 0, ErrNativeAdminDirectAccountInvalid
			}
			packet += 32
			args = append(args, nil)
		}
	}
	query := "UPDATE `user` SET `SidTimeOut`=? WHERE " + strings.Join(predicates, " AND ")
	if packet > math.MaxInt64-int64(len(query)) {
		return "", nil, 0, ErrNativeAdminDirectAccountInvalid
	}
	return query, args, packet + int64(len(query)), nil
}

func nativeAdminDirectAccountFromSnapshot(columns []string, cells []sql.NullString) (*auth.Account, error) {
	if len(columns) != len(cells) {
		return nil, ErrNativeAdminDirectAccountInvalid
	}
	var projection [65]sql.NullString
	for i, target := range nativeAdminDirectAccountColumns {
		index := slices.IndexFunc(columns, func(column string) bool { return strings.EqualFold(column, target) })
		if index < 0 {
			return nil, nativeAdminDirectAccountFailure("65-column snapshot mapping", nil)
		}
		projection[i] = cells[index]
	}
	return nativeAdminDirectDecodeAccount(projection)
}

// Complete live witness captured on 2026-11-16 by the parent. SHOW CREATE uses
// lower-case table spelling on this server; the returned query name is retained.
// Receipt p3-schema-57c4d9d5b07e490985819db28ff6f3af, BackGround_menu TSV SHA256
// D61052549F6CDD23489335E6BA6838AD0188C0C4905279E626735540B2F5E67D.
const nativeAdminDirectMenuDDL = "CREATE TABLE `background_menu` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `name` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `menu` longtext COLLATE utf8mb4_bin,\n" +
	"  `touserid` varchar(1000) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `style` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `rank` int NOT NULL DEFAULT '0',\n" +
	"  `addtime` datetime(3) DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func nativeAdminDirectMenuDDLProven(ddl string) bool {
	lines := strings.Split(ddl, "\n")
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	return strings.Join(lines, "\n") == nativeAdminDirectMenuDDL
}

func nativeAdminDirectReadMenu(ctx context.Context, conn *sql.Conn, siteID, userID int64) (*auth.NativeAdminMenu, error) {
	columns := strings.Split(nativeAdminDirectMenuColumns, ",")
	query := "SELECT " + nativeAdminDirectAccountProjection(columns) + " FROM `BackGround_menu` WHERE `siteid`=? AND `touserid` LIKE ? LIMIT 1"
	member := "," + strconv.FormatInt(userID, 10) + ","
	rows, err := conn.QueryContext(ctx, query, siteID, "%"+member+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return nil, nativeAdminDirectAccountFailure("nine-column assigned menu projection", err)
	}
	var result *auth.NativeAdminMenu
	for rows.Next() {
		if result != nil {
			return nil, ErrNativeAdminDirectAccountConflict
		}
		var cells [9]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for i, cell := range cells {
			if cell.Valid && !utf8.ValidString(cell.String) {
				return nil, &AdminAccountColumnError{Column: columns[i], Cause: legacy.ErrCLRFormat}
			}
		}
		for _, i := range []int{0, 1, 2, 6} {
			if !cells[i].Valid {
				return nil, nativeAdminDirectAccountFailure("non-NULL assigned menu cells", nil)
			}
		}
		result = &auth.NativeAdminMenu{Name: cells[2].String, Content: cells[3].String, UserIDs: cells[4].String,
			Style: cells[5].String, AddedAt: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
		for _, field := range []struct {
			index  int
			target *int64
		}{{0, &result.ID}, {1, &result.SiteID}, {6, &result.Rank}, {8, &result.Marker}} {
			if cells[field.index].String == "" {
				continue
			}
			value, err := legacy.ParseInt64(cells[field.index].String)
			if err != nil {
				return nil, &AdminAccountColumnError{Column: columns[field.index], Cause: err}
			}
			*field.target = value
		}
		if cells[7].Valid && cells[7].String != "" {
			text, err := nativeAdminDirectDisplayDate(cells[7].String)
			if err != nil {
				return nil, &AdminAccountColumnError{Column: "addtime", Cause: err}
			}
			result.AddedAt, err = time.ParseInLocation("2006-01-02 15:04:05", text, legacy.Shanghai())
			if err != nil {
				return nil, err
			}
		}
		if result.ID <= 0 || result.SiteID != siteID || !strings.Contains(result.UserIDs, member) {
			return nil, ErrNativeAdminDirectAccountConflict
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

const nativeAdminDirectLoginInfo = "\u767b\u5f55WEB\u540e\u53f0\u6210\u529f!"

var nativeAdminDirectLogColumns = strings.Split("id,siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip,oper_time,HangBiaoShi", ",")

const nativeAdminDirectLogInsert = "INSERT INTO `wap_log` (`siteid`,`oper_userid`,`oper_nickname`,`oper_type`,`log_info`,`oper_ip`,`oper_time`) VALUES (?,?,?,2,?,?,?)"
const nativeAdminDirectLogFK = "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='wap_log') OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='wap_log')"

func nativeAdminDirectLogText(value string) bool {
	return utf8.ValidString(value) && len(legacy.TextFromString(value)) <= 50
}

func nativeAdminDirectLogDDLProven(ddl string) bool {
	return wapLogVisitWriteDDLProven(ddl) || onlineVisitDDLProven("wap_log", ddl)
}

func (r NativeAdminDirectAccountsRepository) guardLoginLog(ctx context.Context, conn *sql.Conn) error {
	var packet int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet").Scan(&packet); err != nil {
		return err
	}
	if packet <= 8192 {
		return nativeAdminDirectAccountFailure("login log packet budget", nil)
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_log", nativeAdminDirectLogDDLProven, r.Pool.Binding.Schema); err != nil {
		return err
	}
	var foreign int64
	if err := conn.QueryRowContext(ctx, nativeAdminDirectLogFK).Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return nativeAdminDirectAccountFailure("login log foreign-key dependencies", nil)
	}
	return guardWAPVisitInsertIdentity(ctx, conn)
}

func nativeAdminDirectLogClockSQL() string {
	return "SELECT CAST(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + " AS CHAR)"
}

func (r NativeAdminDirectAccountsRepository) recordLoginOnLease(ctx context.Context, conn *sql.Conn, siteID, userID int64, username, ip string) (bool, error) {
	if ctx == nil || conn == nil || siteID <= 0 || userID <= 0 || !nativeAdminDirectLogText(username) || !nativeAdminDirectLogText(ip) {
		return false, ErrNativeAdminDirectAccountInvalid
	}
	if err := r.guardLoginLog(ctx, conn); err != nil {
		return false, err
	}
	var raw string
	if err := conn.QueryRowContext(ctx, nativeAdminDirectLogClockSQL()).Scan(&raw); err != nil {
		return false, err
	}
	date, err := nativeAdminDirectRawDate(raw)
	ms := date.Nanosecond() / int(time.Millisecond)
	if err != nil || date.Year() < 1753 || date.Nanosecond()%int(time.Millisecond) != 0 || ms%10 != 0 && ms%10 != 3 && ms%10 != 7 {
		return false, nativeAdminDirectAccountFailure("original SQL DATETIME login clock", err)
	}
	clock := date.Format("2006-01-02 15:04:05.000")
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return false, err
	}
	if err := r.guardLoginLog(ctx, conn); err != nil {
		return false, err
	}
	write, err := conn.ExecContext(ctx, nativeAdminDirectLogInsert, siteID, userID, username, nativeAdminDirectLoginInfo, ip, clock)
	if err != nil {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	if write == nil {
		return true, ErrNativeAdminDirectAccountUnconfirmed
	}
	count, err := write.RowsAffected()
	if err != nil || count != 1 {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	id, err := write.LastInsertId()
	if err != nil || id <= 0 {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	query := "SELECT " + nativeAdminDirectAccountProjection(nativeAdminDirectLogColumns) + " FROM `wap_log` WHERE `id`=? LIMIT 2"
	rows, err := conn.QueryContext(ctx, query, id)
	if err != nil {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminDirectLogColumns) {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	expected := []sql.NullString{{String: strconv.FormatInt(id, 10), Valid: true}, {String: strconv.FormatInt(siteID, 10), Valid: true},
		{String: strconv.FormatInt(userID, 10), Valid: true}, {String: username, Valid: true}, {String: "2", Valid: true},
		{String: nativeAdminDirectLoginInfo, Valid: true}, {String: ip, Valid: true}, {String: clock, Valid: true}, {}}
	found := false
	for rows.Next() {
		if found {
			return true, ErrNativeAdminDirectAccountUnconfirmed
		}
		found = true
		cells := make([]sql.NullString, len(expected))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
		}
		if !slices.Equal(cells, expected) {
			return true, ErrNativeAdminDirectAccountUnconfirmed
		}
	}
	if err := rows.Err(); err != nil {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	if err := rows.Close(); err != nil {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	if err := ctx.Err(); err != nil {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	if !found {
		return true, ErrNativeAdminDirectAccountUnconfirmed
	}
	return true, nil
}
