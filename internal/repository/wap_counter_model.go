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

const wapCounterProjection = "`startcount`,`vid`,`vtoday`,`vyestaday`,`vtotal`,`vstarttime`,`vdate`,`vtotal1`,`vip`,`vmonth`,`vnowmonth`,`vpremonth`,`vyear`,`vnowyear`,`vweek`,`vweeknum`,`vuser`,`vpass`,`vemail`,`vtitle`,`vurl`,`vcontent`,`vbanzhu`,`vregtime`,`HangBiaoShi`"
const wapCounterReadSQL = "SELECT " + wapCounterProjection + " FROM `vcount` WHERE ? IS NOT NULL"

var wapCounterStorageColumns = strings.Split("startcount,vid,vtoday,vyestaday,vtotal,vstarttime,vdate,vtotal1,vip,vmonth,vnowmonth,vpremonth,vyear,vnowyear,vweek,vweeknum,vuser,vpass,vemail,vtitle,vurl,vcontent,vbanzhu,vregtime,HangBiaoShi", ",")

func counterStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPCounterMapperPending, stage)
}

func counterUserParameter(params []*auth.WAPCounterParameter) (legacy.Text, error) {
	if len(params) != 1 || params[0] == nil {
		return nil, counterStoragePending("counter parameter collection")
	}
	p := params[0]
	if !slices.Equal(p.Name, legacy.TextFromString("@UserName")) || p.Type != 22 || p.Size != 50 {
		return nil, counterStoragePending("counter VarChar(50) parameter shape")
	}
	if p.Value == nil {
		return nil, nil
	}
	// SqlClient Size is a UTF-16 unit count, applied BEFORE CP936 encoding.
	value, err := legacy.SQLVarCharCP936(p.Value[:min(len(p.Value), 50)])
	if err != nil {
		// Codec integrity faults are migration failures, not caught CLR errors.
		return nil, fmt.Errorf("%w: counter CP936 parameter: %w", auth.ErrWAPCounterMapperPending, err)
	}
	return value, nil
}

func counterComparisonKey(value legacy.Text) (string, error) {
	key, err := wapCountComparisonKey(value.String())
	if err != nil {
		return "", counterStoragePending("counter vuser comparison outside witnessed key domain")
	}
	return key, nil
}

func counterSmallDate(value string) (legacy.CLRDateTimeValue, error) {
	d, err := time.Parse("2006-01-02 15:04:05", value)
	if err != nil || d.Format("2006-01-02 15:04:05") != value || d.Second() != 0 || d.Before(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) || d.After(time.Date(2079, 6, 6, 23, 59, 0, 0, time.UTC)) {
		return legacy.CLRDateTimeValue{}, counterStoragePending("counter original SMALLDATETIME storage")
	}
	return legacy.CLRDateTimeValue{Ticks: (d.Unix() + 62135596800) * 10000000}, nil
}

func counterColumnKind(index int) (string, int) {
	switch index {
	case 5, 6, 23:
		return "DATETIME", 0
	case 8:
		return "VARCHAR", 100
	case 9, 12:
		return "VARCHAR", 10
	case 15, 16, 17, 18, 19, 20, 21, 22:
		return "VARCHAR", 50
	case 24:
		return "INT", 0
	default:
		return "BIGINT", 0
	}
}

func translateWAPCounterRow(values []sql.NullString) (*auth.WAPCounterRow, error) {
	if len(values) != 25 {
		return nil, counterStoragePending("counter row width")
	}
	row := &auth.WAPCounterRow{Cells: make(map[string]any, 25)}
	for i, value := range values {
		var cell any = &auth.WAPCountDBNull{}
		if !value.Valid {
			if i == 1 {
				return nil, counterStoragePending("counter nonnullable vid")
			}
		} else {
			kind, limit := counterColumnKind(i)
			switch kind {
			case "VARCHAR":
				if !utf8.ValidString(value.String) {
					return nil, counterStoragePending("counter NVARCHAR UTF-16 mapping")
				}
				text := legacy.TextFromString(value.String)
				if len(text) > limit {
					return nil, counterStoragePending("counter NVARCHAR original unit length")
				}
				cell = &auth.WAPCountString{Value: text}
			case "DATETIME":
				date, err := counterSmallDate(value.String)
				if err != nil {
					return nil, err
				}
				cell = &auth.WAPCounterDateTime{Value: date}
			case "INT", "BIGINT":
				bits := 64
				if kind == "INT" {
					bits = 32
				}
				n, err := strconv.ParseInt(value.String, 10, bits)
				if err != nil || strconv.FormatInt(n, 10) != value.String {
					return nil, counterStoragePending("counter boxed integer storage")
				}
				if kind == "INT" {
					cell = &auth.WAPCounterInt32{Value: int32(n)}
				} else {
					cell = &auth.WAPCountInt64{Value: n}
				}
			}
		}
		row.Cells[wapCounterStorageColumns[i]] = cell
	}
	return row, nil
}

func (c *WAPBLLConnection) QueryWAPCounterModel2(ctx context.Context, command int32, source legacy.Text, params []*auth.WAPCounterParameter) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, counterStoragePending("saved counter DAL command database")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// The original connection Open precedes command setup and parameter coercion.
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPCounterModel2SQL)) {
		return nil, counterStoragePending("non-counter command shape")
	}
	value, err := counterUserParameter(params)
	if err != nil {
		return nil, err
	}
	var bound any
	var key string
	if value != nil {
		bound = value.String()
		key, err = counterComparisonKey(value)
		if err != nil {
			return nil, err
		}
	}
	rows, err := conn.QueryContext(ctx, wapCounterReadSQL, bound)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, wapCounterStorageColumns) {
		return nil, counterStoragePending("counter projection columns")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != 25 {
		return nil, counterStoragePending("counter projection types")
	}
	for i, typ := range types {
		want, _ := counterColumnKind(i)
		nullable, known := typ.Nullable()
		if typ.DatabaseTypeName() != want || !known || nullable != (i != 1) {
			return nil, counterStoragePending("counter original column type/nullability mapping")
		}
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		values := make([]sql.NullString, 25)
		dest := make([]any, 25)
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if value == nil || !values[16].Valid {
			continue
		}
		if !utf8.ValidString(values[16].String) || len(legacy.TextFromString(values[16].String)) > 50 {
			return nil, counterStoragePending("counter vuser original UTF-16 storage")
		}
		stored, err := counterComparisonKey(legacy.TextFromString(values[16].String))
		if err != nil {
			return nil, err
		}
		if key != stored {
			continue
		}
		// Neither LIMIT nor a new ordering may choose an unwitnessed TOP winner.
		if len(result) != 0 {
			return nil, counterStoragePending("counter multiple equivalent vuser rows without original TOP witness")
		}
		row, err := translateWAPCounterRow(values)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCounterDataset(result), nil
}
