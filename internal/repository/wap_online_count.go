package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapOnlineCountAllSQL = "SELECT COUNT(`fid`) AS `__online_count` FROM `fcount` WHERE `fuserid` = ?"

func onlineCountStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPOnlineCountPending, stage)
}

// The original provider evidence includes empty quoted site values and signed
// decimal literals with leading zeroes. Expressions and failed conversions
// stay pending; MySQL must not silently turn them into a different predicate.
func parseWAPOnlineCountSQL(source legacy.Text) (string, []any, error) {
	const prefix = "select  count(fid)  from fcount where  fuserid='"
	sqlText := source.String()
	if !strings.HasPrefix(sqlText, prefix) {
		return "", nil, onlineCountStoragePending("non-GetOnlineCount SELECT shape")
	}
	rest := strings.TrimPrefix(sqlText, prefix)
	at := strings.IndexByte(rest, '\'')
	if at < 0 {
		return "", nil, onlineCountStoragePending("unclosed original fuserid literal")
	}
	site, err := onlineCountBigIntLiteral(rest[:at], true)
	if err != nil {
		return "", nil, err
	}
	args := []any{site}
	suffix := rest[at:]
	if suffix == "' " {
		return wapOnlineCountAllSQL, args, nil
	}
	const classPrefix = "' and classid="
	if !strings.HasPrefix(suffix, classPrefix) {
		return "", nil, onlineCountStoragePending("original fuserid predicate SQL grammar")
	}
	class, err := onlineCountBigIntLiteral(strings.TrimPrefix(suffix, classPrefix), false)
	if err != nil {
		return "", nil, err
	}
	return wapOnlineCountAllSQL + " AND `classid` = ?", append(args, class), nil
}

func onlineCountBigIntLiteral(value string, quoted bool) (int64, error) {
	if value == "" && quoted {
		return 0, nil
	}
	digits := value
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	if digits == "" {
		return 0, onlineCountStoragePending("original SQL empty/sign-only BIGINT literal")
	}
	for _, digit := range []byte(digits) {
		if digit < '0' || digit > '9' {
			return 0, onlineCountStoragePending("original SQL BIGINT grammar/coercion")
		}
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, onlineCountStoragePending("original SQL BIGINT literal overflow")
	}
	return n, nil
}

func (c *WAPBLLConnection) QueryOnlineCount(ctx context.Context, command int32, source legacy.Text) (*auth.WAPOnlineCountDataset, error) {
	if c == nil || c.Users.DB == nil {
		return nil, onlineCountStoragePending("GetOnlineCount saved connection database mapping")
	}
	ctx, cancel := context.WithTimeout(ctx, c.Users.Timeout)
	defer cancel()
	conn, err := c.Users.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if command != 1 {
		return nil, onlineCountStoragePending("non-Text command type")
	}
	statement, args, err := parseWAPOnlineCountSQL(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if len(names) != 1 || names[0] != "__online_count" {
		return nil, onlineCountStoragePending("MySQL COUNT projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != 1 || (types[0].DatabaseTypeName() != "BIGINT" && types[0].DatabaseTypeName() != "UNSIGNED BIGINT") {
		return nil, onlineCountStoragePending("MySQL COUNT BIGINT driver mapping")
	}
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, onlineCountStoragePending("COUNT without GROUP BY returned no row")
	}
	var value sql.NullString
	if err := rows.Scan(&value); err != nil {
		return nil, err
	}
	if rows.Next() {
		return nil, onlineCountStoragePending("COUNT without GROUP BY returned multiple rows")
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return TranslateWAPOnlineCountScalar(value)
}

// MySQL widens COUNT to BIGINT; original SqlClient COUNT(fid) is boxed Int32.
// Do not preformat, coalesce NULL, wrap around, or fabricate an unobserved
// SQL Server overflow exception when the actual count exceeds Int32.
func TranslateWAPOnlineCountScalar(value sql.NullString) (*auth.WAPOnlineCountDataset, error) {
	if !value.Valid {
		return nil, onlineCountStoragePending("unexpected NULL MySQL COUNT")
	}
	if value.String == "" {
		return nil, onlineCountStoragePending("empty MySQL COUNT scalar")
	}
	for _, digit := range []byte(value.String) {
		if digit < '0' || digit > '9' {
			return nil, onlineCountStoragePending("non-integral/nonnegative MySQL COUNT scalar")
		}
	}
	n, err := strconv.ParseUint(value.String, 10, 64)
	if err != nil || n > math.MaxInt32 {
		return nil, onlineCountStoragePending("COUNT(fid) Int32 overflow boundary")
	}
	boxed := int32(n)
	return auth.NewWAPOnlineCountDataset(&boxed), nil
}
