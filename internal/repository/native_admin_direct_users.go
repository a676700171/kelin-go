package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminDirectUsers         = errors.New("native admin user read unavailable")
	ErrNativeAdminDirectUsersInvalid  = errors.New("invalid native admin user read input")
	ErrNativeAdminDirectUsersConflict = errors.New("native admin user read changed or is ambiguous")
)

// Super and SiteID must be supplied by the native authorization producer, never
// by request values. Search text is already storage-transformed by that caller;
// this reader does not apply ToHtm again or expose a mutation/runtime seam.
type NativeAdminDirectUsersRepository struct{ Pool NativeAdminDirectPool }

// The latest UserManage table also displays bank deposit and registration time
// omitted by the earlier 15-column Go list. No password or SID is selected.
var nativeAdminDirectUserListColumns = append(slices.Clone(adminUserListColumns), "myBankMoney", "RegTime")
var nativeAdminDirectUserRMB = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,14})\.[0-9]{4}$`)

func nativeAdminDirectUsersFailure(stage string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%w: %s", ErrNativeAdminDirectUsers, stage)
	}
	return fmt.Errorf("%w: %s: %w", ErrNativeAdminDirectUsers, stage, cause)
}

func nativeAdminDirectUsersCleanup(conn *sql.Conn, err *error) {
	if closeErr := conn.Close(); closeErr != nil {
		*err = nativeAdminDirectUsersFailure("connection close", errors.Join(*err, closeErr))
	}
}

func nativeAdminDirectUsersSchema(ctx context.Context, conn *sql.Conn, table string) error {
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
		return nativeAdminDirectUsersFailure("complete "+table+" DDL", err)
	}
	proven := false
	switch table {
	case "user":
		columns := nativeDefaultsSchemaColumns(ddl)
		proven = len(columns) != 0
		for _, selected := range nativeAdminDirectUserListColumns {
			proven = proven && slices.ContainsFunc(columns, func(column string) bool { return strings.EqualFold(column, selected) })
		}
	case "class":
		proven = linkReturnClassDDLProven(ddl)
	case "wap2_smalltype":
		// Deliberate mapping to the complete captured lower-case table. Do not
		// assume the legacy source spelling is portable on a Linux database.
		_, proven = nativeAdminDirectUsersIdentityDDL(ddl)
	}
	if name != table || !proven {
		return nativeAdminDirectUsersFailure("complete "+table+" DDL", nil)
	}
	return nil
}

func nativeAdminDirectUsersSort(s AdminUserSearch) (string, error) {
	if s.SiteID <= 0 || s.Page < 1 || s.PageSize < 1 || int64(s.Page) > math.MaxInt32 || int64(s.PageSize) > math.MaxInt32 {
		return "", ErrNativeAdminDirectUsersInvalid
	}
	for _, text := range []string{s.Role, s.State, s.Username, s.Nickname, s.Email, s.Mobile, s.QQ, s.Sort} {
		if !utf8.ValidString(text) {
			return "", ErrNativeAdminDirectUsersInvalid
		}
	}
	if _, _, err := adminUserSearchSQL(s, nil); err != nil {
		return "", errors.Join(ErrNativeAdminDirectUsersInvalid, err)
	}
	sort := s.Sort
	if sort == "" {
		sort = "userid"
	}
	for _, column := range nativeAdminDirectUserListColumns {
		if strings.EqualFold(column, sort) {
			return column, nil
		}
	}
	return "", ErrNativeAdminDirectUsersInvalid
}

func nativeAdminDirectUsersProjection(alias string, columns []string) string {
	parts := make([]string, len(columns))
	for i, column := range columns {
		parts[i] = "CAST(" + alias + "`" + column + "` AS BINARY) AS `" + column + "`"
	}
	return strings.Join(parts, ",")
}

func nativeAdminDirectUsersOneCell(ctx context.Context, conn *sql.Conn, query, column string, args ...any) (value string, err error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{column}) {
		return "", nativeAdminDirectUsersFailure("single cell projection", err)
	}
	if !rows.Next() {
		return "", nativeAdminDirectUsersFailure("missing single cell", rows.Err())
	}
	var cell sql.NullString
	if err := rows.Scan(&cell); err != nil || !cell.Valid || !utf8.ValidString(cell.String) {
		return "", nativeAdminDirectUsersFailure("single cell value", err)
	}
	if rows.Next() {
		return "", ErrNativeAdminDirectUsersConflict
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return cell.String, nil
}

func nativeAdminDirectUsersCount(ctx context.Context, conn *sql.Conn, where string, args []any) (int, error) {
	value, err := nativeAdminDirectUsersOneCell(ctx, conn, "SELECT COUNT(*) AS `total` FROM `user` u WHERE "+where, "total", args...)
	if err != nil {
		return 0, err
	}
	total, err := strconv.ParseInt(value, 10, 32)
	if err != nil || total < 0 || strconv.FormatInt(total, 10) != value {
		return 0, nativeAdminDirectUsersFailure("original Int32 count domain", err)
	}
	return int(total), nil
}

const nativeAdminDirectUsersDateSQL = "SELECT CAST(CURRENT_DATE() AS BINARY) AS `today`"

func nativeAdminDirectUsersDate(ctx context.Context, conn *sql.Conn) (string, error) {
	value, err := nativeAdminDirectUsersOneCell(ctx, conn, nativeAdminDirectUsersDateSQL, "today")
	if err != nil {
		return "", err
	}
	if len(value) != 10 {
		return "", nativeAdminDirectUsersFailure("calendar date shape", nil)
	}
	if _, err := nativeAdminDirectRawDate(value + " 00:00:00"); err != nil {
		return "", nativeAdminDirectUsersFailure("calendar date value", err)
	}
	return value, nil
}

type nativeAdminDirectUsersClassRow struct {
	id, site int64
	admins   string
}

var nativeAdminDirectUsersClassColumns = []string{"classid", "userid", "adminusername"}
var nativeAdminDirectUsersClassSQL = "SELECT " + nativeAdminDirectUsersProjection("", nativeAdminDirectUsersClassColumns) + " FROM `class` WHERE `userid`=? AND `adminusername`<>'' ORDER BY `classid` ASC"

func nativeAdminDirectUsersClassAdmins(ctx context.Context, conn *sql.Conn, siteID int64) (admins []int64, snapshot []nativeAdminDirectUsersClassRow, err error) {
	rows, err := conn.QueryContext(ctx, nativeAdminDirectUsersClassSQL, siteID)
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminDirectUsersClassColumns) {
		return nil, nil, nativeAdminDirectUsersFailure("class admin projection", err)
	}
	seen := make(map[int64]bool)
	for rows.Next() {
		var cells [3]sql.NullString
		if err := rows.Scan(&cells[0], &cells[1], &cells[2]); err != nil {
			return nil, nil, err
		}
		id, err := nativeAdminDirectUsersInteger(cells[0], 64, true)
		if err != nil || id <= 0 || len(snapshot) != 0 && id <= snapshot[len(snapshot)-1].id {
			return nil, nil, nativeAdminDirectUsersFailure("class id/order", err)
		}
		site, err := nativeAdminDirectUsersInteger(cells[1], 64, true)
		if err != nil || site != siteID || !cells[2].Valid || !utf8.ValidString(cells[2].String) || utf8.RuneCountInString(cells[2].String) > 200 || strings.TrimRight(cells[2].String, " ") == "" {
			return nil, nil, nativeAdminDirectUsersFailure("class site/admin text", err)
		}
		snapshot = append(snapshot, nativeAdminDirectUsersClassRow{id: id, site: site, admins: cells[2].String})
		for _, token := range strings.Split(cells[2].String, "|") {
			text := legacy.TextFromString(token).Trim()
			// Latest GetClassAdmin skips nonnumeric tokens and appends 0. It
			// does not turn those tokens into page authorization capabilities.
			numeric, err := legacy.CLRIsNumericZhCN(text)
			if err != nil {
				return nil, nil, err
			}
			if !numeric {
				continue
			}
			n, err := legacy.ParseCLRInt64ZhCN(text)
			if err != nil {
				return nil, nil, err
			}
			if !seen[n] {
				seen[n] = true
				admins = append(admins, n)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	slices.Sort(admins)
	return admins, snapshot, nil
}

func nativeAdminDirectUsersInteger(cell sql.NullString, bits int, required bool) (int64, error) {
	if !cell.Valid {
		if required {
			return 0, nativeAdminDirectUsersFailure("required integer is NULL", nil)
		}
		return 0, nil
	}
	n, err := strconv.ParseInt(cell.String, 10, bits)
	if err != nil || strconv.FormatInt(n, 10) != cell.String {
		return 0, nativeAdminDirectUsersFailure("canonical integer storage", err)
	}
	return n, nil
}

func nativeAdminDirectUsersDecode(cells []sql.NullString, s AdminUserSearch, admins []int64) (AdminManagedUser, error) {
	var result AdminManagedUser
	if len(cells) != len(nativeAdminDirectUserListColumns) {
		return result, nativeAdminDirectUsersFailure("list cell count", nil)
	}
	result.Values = make(map[string]string, len(cells))
	for i, column := range nativeAdminDirectUserListColumns {
		cell := cells[i]
		if !cell.Valid {
			// Existing ABI has no NullString. An absent map key preserves SQL
			// NULL distinctly from the present empty-string value.
			if column == "userid" || column == "siteid" || column == "nickname" || column == "LockUser" || column == "RMB" || column == "expr" || column == "myBankMoney" {
				return AdminManagedUser{}, nativeAdminDirectUsersFailure("required list column "+column, nil)
			}
			continue
		}
		if !utf8.ValidString(cell.String) {
			return AdminManagedUser{}, nativeAdminDirectUsersFailure("UTF8 list column "+column, nil)
		}
		switch column {
		case "userid", "siteid", "money", "expr", "LoginTimes", "SessionTimeout", "myBankMoney":
			if _, err := nativeAdminDirectUsersInteger(cell, 64, true); err != nil {
				return AdminManagedUser{}, err
			}
		case "LockUser", "sex":
			if _, err := nativeAdminDirectUsersInteger(cell, 16, true); err != nil {
				return AdminManagedUser{}, err
			}
		case "RMB":
			if !nativeAdminDirectUserRMB.MatchString(cell.String) {
				return AdminManagedUser{}, nativeAdminDirectUsersFailure("exact decimal(19,4) RMB", nil)
			}
		case "endTime":
			if _, err := nativeAdminUserAccessExpiryCivil(cell); err != nil {
				return AdminManagedUser{}, nativeAdminDirectUsersFailure("raw list date "+column, err)
			}
			result.Values[column] = cell.String[:19]
			continue
		case "LastLoginTime", "RegTime":
			display, err := nativeAdminDirectDisplayDate(cell.String)
			if err != nil {
				return AdminManagedUser{}, nativeAdminDirectUsersFailure("raw list date "+column, err)
			}
			result.Values[column] = display
			continue
		case "username", "nickname", "managerlvl", "mobile":
			limit := map[string]int{"username": 50, "nickname": 16, "managerlvl": 2, "mobile": 15}[column]
			// The admitted live DDL is MySQL VARCHAR, whose limit is Unicode
			// characters, not CLR UTF-16 units. Keep valid supplementary text.
			if utf8.RuneCountInString(cell.String) > limit {
				return AdminManagedUser{}, nativeAdminDirectUsersFailure("list text width "+column, nil)
			}
		}
		result.Values[column] = cell.String
	}
	result.UserID, _ = strconv.ParseInt(result.Values["userid"], 10, 64)
	result.SiteID, _ = strconv.ParseInt(result.Values["siteid"], 10, 64)
	siteBound := !s.Super || s.Role == "01" || s.Role == "02" || s.Role == "03" || s.Role == "04" || s.Role == "classadmin"
	if result.UserID <= 0 || result.SiteID <= 0 || siteBound && result.SiteID != s.SiteID || s.UserID != nil && result.UserID != *s.UserID {
		return AdminManagedUser{}, ErrNativeAdminDirectUsersConflict
	}
	level := result.Values["managerlvl"]
	if s.Role == "00_01" && level != "00" && level != "01" || s.Role != "" && s.Role != "00_01" && s.Role != "classadmin" && level != s.Role || s.Role == "classadmin" && !slices.Contains(admins, result.UserID) {
		return AdminManagedUser{}, ErrNativeAdminDirectUsersConflict
	}
	if s.State != "" && result.Values["LockUser"] != s.State || s.Identity != nil && result.Values["SessionTimeout"] != strconv.FormatInt(*s.Identity, 10) {
		return AdminManagedUser{}, ErrNativeAdminDirectUsersConflict
	}
	snapshot, err := nativeAdminUserAccessExpirySnapshot(result.UserID, result.SiteID,
		cells[slices.Index(nativeAdminDirectUserListColumns, "SessionTimeout")], cells[slices.Index(nativeAdminDirectUserListColumns, "endTime")])
	if err != nil {
		return AdminManagedUser{}, err
	}
	result.AccessExpiry = &snapshot
	return result, nil
}

func nativeAdminDirectUsersCompare(a, b sql.NullString, column string) (int, error) {
	if !a.Valid || !b.Valid {
		if a.Valid == b.Valid {
			return 0, nil
		}
		if !a.Valid {
			return -1, nil
		}
		return 1, nil
	}
	switch column {
	case "userid", "siteid", "LockUser", "sex", "money", "expr", "LoginTimes", "SessionTimeout", "myBankMoney":
		left, err := nativeAdminDirectUsersInteger(a, 64, true)
		if err != nil {
			return 0, err
		}
		right, err := nativeAdminDirectUsersInteger(b, 64, true)
		if err != nil {
			return 0, err
		}
		if left < right {
			return -1, nil
		}
		if left > right {
			return 1, nil
		}
		return 0, nil
	case "RMB":
		left, ok := new(big.Rat).SetString(a.String)
		if !ok {
			return 0, nativeAdminDirectUsersFailure("RMB ordering", nil)
		}
		right, ok := new(big.Rat).SetString(b.String)
		if !ok {
			return 0, nativeAdminDirectUsersFailure("RMB ordering", nil)
		}
		return left.Cmp(right), nil
	case "LastLoginTime", "endTime", "RegTime":
		left, err := nativeAdminDirectRawDate(a.String)
		if err != nil {
			return 0, err
		}
		right, err := nativeAdminDirectRawDate(b.String)
		if err != nil {
			return 0, err
		}
		return left.Compare(right), nil
	default:
		// All admitted text sort columns use the captured utf8mb4_bin PAD
		// SPACE collation. Preserve the raw value in the returned view.
		return strings.Compare(strings.TrimRight(a.String, " "), strings.TrimRight(b.String, " ")), nil
	}
}

func nativeAdminDirectUsersListSQL(where, sort string, ascending bool) string {
	direction := " DESC"
	if ascending {
		direction = " ASC"
	}
	order := "u.`" + sort + "`" + direction
	if sort != "userid" {
		order += ",u.`userid`" + direction
	}
	return "SELECT " + nativeAdminDirectUsersProjection("u.", nativeAdminDirectUserListColumns) + " FROM `user` u WHERE " + where + " ORDER BY " + order + " LIMIT ? OFFSET ?"
}

func nativeAdminDirectUsersReadPage(ctx context.Context, conn *sql.Conn, s AdminUserSearch, admins []int64, where, sort string, args []any, total, page int) (result []AdminManagedUser, err error) {
	offset := int64(page-1) * int64(s.PageSize)
	expected := int64(total) - offset
	if expected < 0 || offset < 0 {
		return nil, ErrNativeAdminDirectUsersConflict
	}
	if expected > int64(s.PageSize) {
		expected = int64(s.PageSize)
	}
	listArgs := append(slices.Clone(args), s.PageSize, offset)
	rows, err := conn.QueryContext(ctx, nativeAdminDirectUsersListSQL(where, sort, s.Ascending), listArgs...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminDirectUserListColumns) {
		return nil, nativeAdminDirectUsersFailure("complete list projection", err)
	}
	seen := make(map[int64]bool)
	var previous []sql.NullString
	sortIndex := slices.Index(nativeAdminDirectUserListColumns, sort)
	result = []AdminManagedUser{}
	for rows.Next() {
		if int64(len(result)) >= expected {
			return nil, ErrNativeAdminDirectUsersConflict
		}
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		user, err := nativeAdminDirectUsersDecode(cells, s, admins)
		if err != nil {
			return nil, err
		}
		if seen[user.UserID] {
			return nil, ErrNativeAdminDirectUsersConflict
		}
		if previous != nil {
			order, err := nativeAdminDirectUsersCompare(previous[sortIndex], cells[sortIndex], sort)
			if err != nil {
				return nil, err
			}
			if order == 0 && sort != "userid" {
				order, err = nativeAdminDirectUsersCompare(previous[0], cells[0], "userid")
				if err != nil {
					return nil, err
				}
			}
			if s.Ascending && order >= 0 || !s.Ascending && order <= 0 {
				return nil, ErrNativeAdminDirectUsersConflict
			}
		}
		seen[user.UserID] = true
		previous = cells
		result = append(result, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if int64(len(result)) != expected {
		return nil, ErrNativeAdminDirectUsersConflict
	}
	return result, nil
}

func (r NativeAdminDirectUsersRepository) AdminManagedUsers(ctx context.Context, s AdminUserSearch) (result []AdminManagedUser, total, page int, err error) {
	sort, err := nativeAdminDirectUsersSort(s)
	if err != nil {
		return nil, 0, 0, err
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return nil, 0, 0, err
	}
	defer func() {
		nativeAdminDirectUsersCleanup(conn, &err)
		if err != nil {
			result, total, page = nil, 0, 0
		}
	}()
	if err := nativeAdminDirectUsersSchema(ctx, conn, "user"); err != nil {
		return nil, 0, 0, err
	}
	var admins []int64
	var classes []nativeAdminDirectUsersClassRow
	if s.Role == "classadmin" {
		if err := nativeAdminDirectUsersSchema(ctx, conn, "class"); err != nil {
			return nil, 0, 0, err
		}
		admins, classes, err = nativeAdminDirectUsersClassAdmins(ctx, conn, s.SiteID)
		if err != nil {
			return nil, 0, 0, err
		}
	}
	where, args, err := adminUserSearchSQL(s, admins)
	if err != nil {
		return nil, 0, 0, err
	}
	var date string
	if s.ExpiredDays != nil || s.RemainingDays != nil {
		date, err = nativeAdminDirectUsersDate(ctx, conn)
		if err != nil {
			return nil, 0, 0, err
		}
	}
	total, err = nativeAdminDirectUsersCount(ctx, conn, where, args)
	if err != nil {
		return nil, 0, 0, err
	}
	page = s.Page
	last := 1
	if total != 0 {
		last = (total-1)/s.PageSize + 1
	}
	if page > last {
		page = last
	}
	result, err = nativeAdminDirectUsersReadPage(ctx, conn, s, admins, where, sort, args, total, page)
	if err != nil {
		return nil, 0, 0, err
	}
	// Best-effort live paging, not an immutable transaction snapshot. Reject
	// observed count, calendar, class-filter, binding or schema drift without
	// silently retrying or presenting a partial page as an empty success.
	countAfter, err := nativeAdminDirectUsersCount(ctx, conn, where, args)
	if err != nil || countAfter != total {
		return nil, 0, 0, errors.Join(ErrNativeAdminDirectUsersConflict, err)
	}
	if date != "" {
		after, err := nativeAdminDirectUsersDate(ctx, conn)
		if err != nil || after != date {
			return nil, 0, 0, errors.Join(ErrNativeAdminDirectUsersConflict, err)
		}
	}
	if s.Role == "classadmin" {
		if err := nativeAdminDirectUsersSchema(ctx, conn, "class"); err != nil {
			return nil, 0, 0, err
		}
		_, after, err := nativeAdminDirectUsersClassAdmins(ctx, conn, s.SiteID)
		if err != nil || !slices.Equal(classes, after) {
			return nil, 0, 0, errors.Join(ErrNativeAdminDirectUsersConflict, err)
		}
	}
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return nil, 0, 0, err
	}
	if err := nativeAdminDirectUsersSchema(ctx, conn, "user"); err != nil {
		return nil, 0, 0, err
	}
	return result, total, page, nil
}

var nativeAdminDirectUserIdentityColumns = []string{"id", "siteid", "subclassName", "systype"}
var nativeAdminDirectUserIdentitySQL = "SELECT " + nativeAdminDirectUsersProjection("", nativeAdminDirectUserIdentityColumns) + " FROM `wap2_smalltype` WHERE `siteid`=? AND `systype`='card' ORDER BY `id` ASC"

type nativeAdminDirectUsersIdentityLayout struct {
	nameCharacters int
	layout         string
}

// The current read-only branch is the complete 2026-11-16 SHOW CREATE witness.
// Only the identity counter varies; this does not widen any shared writer guard.
const nativeAdminDirectUsersIdentity500DDL = "CREATE TABLE `wap2_smalltype` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `subclassName` varchar(500) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `maker` bigint NOT NULL,\n" +
	"  `rank` bigint NOT NULL DEFAULT '0',\n" +
	"  `systype` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `addtime` datetime(3) DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func nativeAdminDirectUsersIdentityDDL(ddl string) (nativeAdminDirectUsersIdentityLayout, bool) {
	if smallTypeListDDLProven(ddl) {
		return nativeAdminDirectUsersIdentityLayout{200, "captured-200"}, true
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(ddl, "\r\n", "\n")), "\n")
	for i, line := range lines {
		lines[i] = visitWriteDDLIdentityLine(line)
	}
	if strings.Join(lines, "\n") == nativeAdminDirectUsersIdentity500DDL {
		return nativeAdminDirectUsersIdentityLayout{500, "current-500-dynamic"}, true
	}
	return nativeAdminDirectUsersIdentityLayout{}, false
}

func nativeAdminDirectUsersIdentitySchema(ctx context.Context, conn *sql.Conn) (nativeAdminDirectUsersIdentityLayout, error) {
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap2_smalltype`").Scan(&name, &ddl); err != nil {
		return nativeAdminDirectUsersIdentityLayout{}, nativeAdminDirectUsersFailure("complete wap2_smalltype DDL", err)
	}
	layout, proven := nativeAdminDirectUsersIdentityDDL(ddl)
	if name != "wap2_smalltype" || !proven {
		return nativeAdminDirectUsersIdentityLayout{}, nativeAdminDirectUsersFailure("complete wap2_smalltype DDL", nil)
	}
	return layout, nil
}

func nativeAdminDirectUsersReadIdentities(ctx context.Context, conn *sql.Conn, siteID int64, layout nativeAdminDirectUsersIdentityLayout) (result []AdminUserIdentity, err error) {
	if layout != (nativeAdminDirectUsersIdentityLayout{200, "captured-200"}) && layout != (nativeAdminDirectUsersIdentityLayout{500, "current-500-dynamic"}) {
		return nil, nativeAdminDirectUsersFailure("unproven identity layout", nil)
	}
	rows, err := conn.QueryContext(ctx, nativeAdminDirectUserIdentitySQL, siteID)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminDirectUserIdentityColumns) {
		return nil, nativeAdminDirectUsersFailure("identity projection", err)
	}
	result = []AdminUserIdentity{}
	for rows.Next() {
		var cells [4]sql.NullString
		if err := rows.Scan(&cells[0], &cells[1], &cells[2], &cells[3]); err != nil {
			return nil, err
		}
		id, err := nativeAdminDirectUsersInteger(cells[0], 64, true)
		if err != nil || id <= 0 || len(result) != 0 && id <= result[len(result)-1].ID {
			return nil, nativeAdminDirectUsersFailure("identity id/order", err)
		}
		site, err := nativeAdminDirectUsersInteger(cells[1], 64, true)
		if err != nil || site != siteID || !cells[2].Valid || !utf8.ValidString(cells[2].String) || utf8.RuneCountInString(cells[2].String) > layout.nameCharacters || !cells[3].Valid || !utf8.ValidString(cells[3].String) || utf8.RuneCountInString(cells[3].String) > 50 || strings.TrimRight(cells[3].String, " ") != "card" {
			return nil, nativeAdminDirectUsersFailure("identity site/card/name domain", err)
		}
		// Keep existing ABI as plain full Name. Latest RIGHT(name,8), id_ and
		// ordinary-0 labels belong to the safe renderer, never stored HTML.
		result = append(result, AdminUserIdentity{ID: id, Name: cells[2].String})
	}
	return result, rows.Err()
}

func (r NativeAdminDirectUsersRepository) AdminUserIdentities(ctx context.Context, siteID int64) (result []AdminUserIdentity, err error) {
	if siteID <= 0 {
		return nil, ErrNativeAdminDirectUsersInvalid
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer func() {
		nativeAdminDirectUsersCleanup(conn, &err)
		if err != nil {
			result = nil
		}
	}()
	if err := nativeAdminDirectUsersSchema(ctx, conn, "user"); err != nil {
		return nil, err
	}
	layout, err := nativeAdminDirectUsersIdentitySchema(ctx, conn)
	if err != nil {
		return nil, err
	}
	result, err = nativeAdminDirectUsersReadIdentities(ctx, conn, siteID, layout)
	if err != nil {
		return nil, err
	}
	after, err := nativeAdminDirectUsersReadIdentities(ctx, conn, siteID, layout)
	if err != nil || !slices.Equal(result, after) {
		return nil, errors.Join(ErrNativeAdminDirectUsersConflict, err)
	}
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return nil, err
	}
	if err := nativeAdminDirectUsersSchema(ctx, conn, "user"); err != nil {
		return nil, err
	}
	layoutAfter, err := nativeAdminDirectUsersIdentitySchema(ctx, conn)
	if err != nil || layoutAfter != layout {
		return nil, errors.Join(ErrNativeAdminDirectUsersConflict, err)
	}
	return result, nil
}
