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

const wapUserIsLoginSource = "select  top 1 fid  from fcount where fip=@ip and fuserid=@siteid and userid=@userid"
const wapUserMinuteSource = "select DATEDIFF(n,lastLogintime,GETDATE()) as n  from [user] where siteid=@siteid and userid=@userid"
const wapUserSecondSource = "select top 1 DATEDIFF(ss,ftime,GETDATE()) as n  from [fcount] where fip=@fip and fuserid=@siteid and userid=@userid"
const wapUserIsLoginSQL = "SELECT `fip`,`fid` FROM `fcount` WHERE `fuserid`=? AND `userid`=?"

func wapUserMinuteSQL(clock string) string {
	return "SELECT `LastLoginTime` AS `visit_date`,TIMESTAMPDIFF(MINUTE,DATE_FORMAT(`LastLoginTime`,'%Y-%m-%d %H:%i:00')," + visitMinuteClockSQL(clock) + ") AS `n` FROM `user` WHERE `siteid`=? AND `userid`=?"
}
func wapUserSecondSQL(clock string) string {
	return "SELECT `fip`,`ftime` AS `visit_date`,TIMESTAMPDIFF(SECOND,`ftime`,DATE_FORMAT(" + visitDateTimeClockSQL(clock) + ",'%Y-%m-%d %H:%i:%s')) AS `n` FROM `fcount` WHERE `fuserid`=? AND `userid`=?"
}

func userVisitStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPUserVisitDALPending, stage)
}

type WAPUserVisitDateDiffOverflow struct{}

func (*WAPUserVisitDateDiffOverflow) Error() string {
	return "original DATEDIFF overflowed signed Int32"
}
func (*WAPUserVisitDateDiffOverflow) CLRType() string { return "System.Data.SqlClient.SqlException" }
func (*WAPUserVisitDateDiffOverflow) SQLNumber() int  { return 535 }

func userVisitParameters(source legacy.Text, params []*auth.WAPUserVisitParameter) (kind string, site, user *int64, ip legacy.Text, err error) {
	var names []string
	var types []int32
	switch source.String() {
	case wapUserIsLoginSource:
		kind = "login"
		names = []string{"@ip", "@siteid", "@userid"}
		types = []int32{12, 0, 0}
	case wapUserMinuteSource:
		kind = "n"
		names = []string{"@siteid", "@userid"}
		types = []int32{0, 0}
	case wapUserSecondSource:
		kind = "ss"
		names = []string{"@siteid", "@userid", "@fip"}
		types = []int32{0, 0, 12}
	default:
		err = userVisitStoragePending("SELECT shape")
		return
	}
	if source == nil || len(params) != len(names) {
		err = userVisitStoragePending("parameter count")
		return
	}
	for i, p := range params {
		if p == nil || p.Type != types[i] || !slices.Equal(p.Name, legacy.TextFromString(names[i])) {
			err = userVisitStoragePending("parameter shape/order")
			return
		}
	}
	// The helper attaches all parameters before SqlClient coerces typed values.
	for _, p := range params {
		p.AttachedNull = p.Value == nil
	}
	for _, p := range params {
		switch p.Name.String() {
		case "@siteid":
			site, err = legacy.CoerceSQLBigInt(p.Value)
		case "@userid":
			user, err = legacy.CoerceSQLBigInt(p.Value)
		default:
			ip = p.Value
		}
		if err != nil {
			return
		}
	}
	return
}

func userVisitIPKey(value legacy.Text) (string, error) {
	for _, unit := range value {
		if unit >= 'a' && unit <= 'z' || unit >= 'A' && unit <= 'Z' || unit >= '0' && unit <= '9' || unit == '.' || unit == '_' || unit == '@' || unit == '-' || unit == ':' || unit == ' ' {
			continue
		}
		return "", userVisitStoragePending("NVarChar fip comparison outside witnessed ASCII domain")
	}
	return strings.ToLower(strings.TrimRight(value.String(), " ")), nil
}

func userVisitStoredDate(value string) error {
	// Live source metadata proves BOTH ftime and LastLoginTime are nullable
	// SMALLDATETIME. A DATETIME comment in the old Visit adapter is not evidence.
	if _, err := counterSmallDate(value); err != nil {
		return userVisitStoragePending("original user visit SMALLDATETIME storage")
	}
	return nil
}

func (c *WAPBLLConnection) QueryWAPUserVisit(ctx context.Context, command int32, source legacy.Text, params []*auth.WAPUserVisitParameter) (*auth.WAPUserVisitDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, userVisitStoragePending("saved user DAL command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return nil, userVisitStoragePending("CommandType.Text")
	}
	kind, site, user, ip, err := userVisitParameters(source, params)
	if err != nil {
		return nil, err
	}
	var key string
	if kind != "n" && ip != nil {
		key, err = userVisitIPKey(ip)
		if err != nil {
			return nil, err
		}
	}
	query := wapUserIsLoginSQL
	columns := []string{"fip", "fid"}
	if kind == "n" {
		query = wapUserMinuteSQL("CURRENT_TIMESTAMP(6)")
		columns = []string{"visit_date", "n"}
	}
	if kind == "ss" {
		query = wapUserSecondSQL("CURRENT_TIMESTAMP(6)")
		columns = []string{"fip", "visit_date", "n"}
	}
	rows, err := conn.QueryContext(ctx, query, site, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, columns) {
		return nil, userVisitStoragePending("projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	for i, typ := range types {
		want := "BIGINT"
		if columns[i] == "fip" {
			want = "VARCHAR"
		}
		if columns[i] == "visit_date" {
			want = "DATETIME"
		}
		nullable, known := typ.Nullable()
		if typ.DatabaseTypeName() != want || !known || nullable != (columns[i] != "fid") {
			return nil, userVisitStoragePending("original boxed projection types")
		}
	}
	var matches []*auth.WAPUserVisitRow
	var unknownIP error
	var secondOverflow bool
	for rows.Next() {
		v := make([]sql.NullString, len(columns))
		dest := make([]any, len(v))
		for i := range v {
			dest[i] = &v[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if kind != "n" {
			if ip == nil || !v[0].Valid {
				continue
			}
			if !utf8.ValidString(v[0].String) || len(legacy.TextFromString(v[0].String)) > 200 {
				unknownIP = userVisitStoragePending("fip NVARCHAR(200) storage")
				continue
			}
			stored, err := userVisitIPKey(legacy.TextFromString(v[0].String))
			if err != nil {
				unknownIP = err
				continue
			}
			if stored != key {
				continue
			}
		}
		row := &auth.WAPUserVisitRow{Cells: map[string]any{}}
		if kind == "login" {
			if !v[1].Valid {
				return nil, userVisitStoragePending("nonnullable fid")
			}
			n, err := strconv.ParseInt(v[1].String, 10, 64)
			if err != nil || strconv.FormatInt(n, 10) != v[1].String {
				return nil, userVisitStoragePending("fid BIGINT storage")
			}
			row.Cells["fid"] = &auth.WAPCountInt64{Value: n}
		} else {
			dateIndex := 0
			if kind == "ss" {
				dateIndex = 1
			}
			date := v[dateIndex]
			if date.Valid {
				if err := userVisitStoredDate(date.String); err != nil {
					return nil, err
				}
			}
			value := v[len(v)-1]
			var box any = &auth.WAPCountDBNull{}
			if value.Valid {
				n, err := strconv.ParseInt(value.String, 10, 64)
				if err != nil || strconv.FormatInt(n, 10) != value.String {
					return nil, userVisitStoragePending("DATEDIFF result storage")
				}
				if n < -2147483648 || n > 2147483647 {
					if kind != "ss" {
						return nil, &WAPUserVisitDateDiffOverflow{}
					}
					// The original TOP may select another matching row. Do not
					// let an unproven winner invent an overflow outcome.
					secondOverflow = true
				} else {
					box = &auth.WAPCounterInt32{Value: int32(n)}
				}
			}
			row.Cells["n"] = box
		}
		matches = append(matches, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if kind == "login" {
		if len(matches) > 1 || len(matches) > 0 && unknownIP != nil {
			// isLogin only observes TOP's row count, never fid. Its true result
			// is proven without selecting an invented fid; a reached cell is pending.
			matches = []*auth.WAPUserVisitRow{{}}
		}
		if len(matches) > 0 {
			return auth.NewWAPUserVisitDataset(matches), nil
		}
	}
	if unknownIP != nil {
		return nil, unknownIP
	}
	if len(matches) > 1 {
		return nil, userVisitStoragePending("userActionTime first-row/TOP winner")
	}
	if secondOverflow {
		return nil, &WAPUserVisitDateDiffOverflow{}
	}
	return auth.NewWAPUserVisitDataset(matches), nil
}

func (b *WAPUserBLL) IsLogin(ctx context.Context, site, user, ip legacy.Text) (bool, error) {
	if b == nil {
		return false, legacy.ErrCLRNullString
	}
	return auth.IsLoginWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, site, user, ip, auth.WAPUserVisitBLLSteps{IsLogin: func(saved any, site, user, ip legacy.Text) (bool, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return false, userVisitStoragePending("DAL receiver")
		}
		if dal == nil {
			return false, legacy.ErrCLRNullString
		}
		return auth.IsLoginWAPUserDAL(site, user, ip, auth.WAPUserVisitDatasetSteps(ctx, dal.connection))
	}})
}

func (b *WAPUserBLL) UserActionTime(ctx context.Context, site, user, ip, unit legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UserActionTimeWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, site, user, ip, unit, auth.WAPUserVisitBLLSteps{UserActionTime: func(saved any, site, user, ip, unit legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, userVisitStoragePending("DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UserActionTimeWAPUserDAL(site, user, ip, unit, auth.WAPUserVisitDatasetSteps(ctx, dal.connection))
	}})
}
