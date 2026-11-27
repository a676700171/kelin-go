package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapFcountFlagPrefix = "select SubMoneyFlag from fcount where fip='"
const wapFcountFlagMiddle = "' and fuserid="
const wapFcountFlagUser = " and userid="
const wapFcountFlagSQL = "SELECT `fip`,`SubMoneyFlag` FROM `fcount` WHERE `fuserid`=? AND `userid`=?"

func fcountFlagStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPFcountSubMoneyFlagPending, stage)
}

// This leaf formats parsed longs, not arbitrary original SQL expressions.
func fcountFlagInteger(value string) (int64, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != value {
		return 0, fcountFlagStoragePending("noncanonical boxed Int64 literal")
	}
	return n, nil
}

func fcountFlagComparisonKey(value legacy.Text) (string, error) {
	for _, c := range value {
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == '.' || c == ':' || c == '-' || c == ' ' {
			continue
		}
		return "", fcountFlagStoragePending("fip literal/codepage/comparison outside verified ASCII domain")
	}
	return strings.ToLower(strings.TrimRight(value.String(), " ")), nil
}

func parseWAPFcountFlagSQL(source legacy.Text) (ip string, site, user int64, err error) {
	prefix := legacy.TextFromString(wapFcountFlagPrefix)
	if len(source) < len(prefix) || !slices.Equal(source[:len(prefix)], prefix) {
		return "", 0, 0, fcountFlagStoragePending("non-Fcount flag SELECT shape")
	}
	// Accepted literals are ASCII; unknown UTF-16 must not be normalized.
	for _, c := range source {
		if c > 127 || c == 0 {
			return "", 0, 0, fcountFlagStoragePending("Fcount flag SQL encoding")
		}
	}
	address, body, ok := strings.Cut(source[len(prefix):].String(), wapFcountFlagMiddle)
	if !ok {
		return "", 0, 0, fcountFlagStoragePending("non-Fcount flag WHERE shape")
	}
	ip, err = fcountFlagComparisonKey(legacy.TextFromString(address))
	if err != nil {
		return "", 0, 0, err
	}
	siteText, userText, ok := strings.Cut(body, wapFcountFlagUser)
	if !ok {
		return "", 0, 0, fcountFlagStoragePending("non-Fcount flag user predicate")
	}
	site, err = fcountFlagInteger(siteText)
	if err != nil {
		return "", 0, 0, err
	}
	user, err = fcountFlagInteger(userText)
	return ip, site, user, err
}

func (c *WAPBLLConnection) QueryFcountSubMoneyFlag(ctx context.Context, command int32, source legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, fcountFlagStoragePending("saved WapTool command database mapping")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return nil, fcountFlagStoragePending("non-Text command type")
	}
	key, site, user, err := parseWAPFcountFlagSQL(source)
	if err != nil {
		return nil, err
	}
	// Imported binary collation is not Chinese_PRC_CI_AS. Filter the fip
	// predicate from this one SELECT snapshot without changing the schema.
	rows, err := conn.QueryContext(ctx, wapFcountFlagSQL, site, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, []string{"fip", "SubMoneyFlag"}) {
		return nil, fcountFlagStoragePending("Fcount flag projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != 2 {
		return nil, fcountFlagStoragePending("Fcount flag type count")
	}
	for i, typ := range types {
		want := "VARCHAR"
		if i == 1 {
			want = "TEXT"
		}
		nullable, known := typ.Nullable()
		if typ.DatabaseTypeName() != want || !known || !nullable {
			return nil, fcountFlagStoragePending("Fcount flag original nullable NVARCHAR/NTEXT mapping")
		}
	}
	var result []*auth.WAPFcountSubMoneyFlagRow
	for rows.Next() {
		var address, flag sql.NullString
		if err := rows.Scan(&address, &flag); err != nil {
			return nil, err
		}
		if !address.Valid {
			continue
		}
		if !utf8.ValidString(address.String) || len(legacy.TextFromString(address.String)) > 200 {
			return nil, fcountFlagStoragePending("fip original UTF-16 NVARCHAR(200) storage")
		}
		stored, err := fcountFlagComparisonKey(legacy.TextFromString(address.String))
		if err != nil {
			return nil, err
		}
		if stored != key {
			continue
		}
		// Original SELECT has no ORDER BY. Neither LIMIT nor a new sort may
		// invent its first-row winner when equivalent keys are duplicated.
		if len(result) != 0 {
			return nil, fcountFlagStoragePending("multiple matching fip rows without original order witness")
		}
		var cell any = &auth.WAPCountDBNull{}
		if flag.Valid {
			if !utf8.ValidString(flag.String) {
				return nil, fcountFlagStoragePending("SubMoneyFlag original UTF-16 NTEXT mapping")
			}
			cell = &auth.WAPCountString{Value: legacy.TextFromString(flag.String)}
		}
		result = append(result, &auth.WAPFcountSubMoneyFlagRow{Cells: map[string]any{"SubMoneyFlag": cell}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPFcountSubMoneyFlagDataset(result), nil
}
