package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapRolePassPrefix = "SELECT top 1 a.* FROM sys_role_class a WHERE a.role_id IN  (SELECT b.role_id from sys_user_role b WHERE b.user_id = "
const wapRolePassMiddle = ") and a.classid="
const wapRolePassSQL = "SELECT a.* FROM `sys_role_class` a WHERE a.role_id IN (SELECT b.role_id FROM `sys_user_role` b WHERE b.user_id=?) AND a.classid=? LIMIT 1"

func rolePassStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPRolePassPending, stage)
}

// This is a SQL integer literal, not SqlClient parameter coercion or CLR.Parse.
// Unverified expressions remain explicit boundaries rather than false grants.
func rolePassIntegerLiteral(value legacy.Text) (any, error) {
	for _, unit := range value {
		if unit > 127 || unit == 0 {
			return nil, rolePassStoragePending("original SQL literal encoding/grammar")
		}
	}
	literal := strings.Trim(value.String(), " \t\r\n")
	if strings.EqualFold(literal, "NULL") {
		return nil, nil
	}
	digits := literal
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	if digits == "" {
		return nil, rolePassStoragePending("empty original SQL expression")
	}
	if len(digits) > 19 {
		return nil, rolePassStoragePending("original SQL literal precision outside verified domain")
	}
	for _, digit := range digits {
		if digit < '0' || digit > '9' {
			return nil, rolePassStoragePending("original SQL expression outside verified integer domain")
		}
	}
	value64, err := strconv.ParseInt(literal, 10, 64)
	if err != nil {
		return nil, rolePassStoragePending("original SQL numeric literal outside signed BIGINT domain")
	}
	return value64, nil
}

func parseWAPRolePassSQL(source legacy.Text) (user, class any, err error) {
	prefix, middle := legacy.TextFromString(wapRolePassPrefix), legacy.TextFromString(wapRolePassMiddle)
	if !slices.Equal(source[:min(len(source), len(prefix))], prefix) {
		return nil, nil, rolePassStoragePending("non-RolePass SELECT shape")
	}
	body := source[len(prefix):]
	separator := -1
	for i := 0; i+len(middle) <= len(body); i++ {
		if slices.Equal(body[i:i+len(middle)], middle) {
			if separator >= 0 {
				return nil, nil, rolePassStoragePending("ambiguous original RolePass SQL shape")
			}
			separator = i
		}
	}
	if separator < 0 {
		return nil, nil, rolePassStoragePending("non-RolePass WHERE shape")
	}
	user, err = rolePassIntegerLiteral(body[:separator])
	if err != nil {
		return nil, nil, err
	}
	class, err = rolePassIntegerLiteral(body[separator+len(middle):])
	return user, class, err
}

func (c *WAPBLLConnection) QueryRolePass(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, rolePassStoragePending("saved WapTool command database mapping")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return nil, rolePassStoragePending("non-Text command type")
	}
	user, class, err := parseWAPRolePassSQL(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, wapRolePassSQL, user, class)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, []string{"role_id", "classid", "siteid", "HangBiaoShi"}) {
		return nil, rolePassStoragePending("original role projection")
	}
	var result []*auth.WAPCountRow
	for rows.Next() {
		// Fill the real result, but do not turn unobserved cells into permissions.
		values := make([]sql.RawBytes, len(columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if len(result) != 0 {
			return nil, rolePassStoragePending("TOP 1 result cardinality")
		}
		result = append(result, &auth.WAPCountRow{})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCountDataset(result), nil
}
