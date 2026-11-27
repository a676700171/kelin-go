package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func signinListQueryError(err error) error {
	var native *mysql.MySQLError
	if errors.As(err, &native) {
		switch native.Number {
		case 1054:
			return &WAPSigninListSQLError{Number: 207}
		case 1146:
			return signinListPending("missing imported signin table")
		}
	}
	return err
}

func signinListDateCell(value string) (any, error) {
	date, err := time.Parse("2006-01-02 15:04:05.999999", value)
	if err != nil || date.Year() < 1753 || date.Year() > 9999 || date.Nanosecond()%1000000 != 0 {
		return nil, signinListPending("signin SQL DATETIME materialization")
	}
	// Imported SQL DATETIME values retain the .000/.003/.007 millisecond
	// lattice. Do not round arbitrary MySQL values into a fabricated old row.
	millis := date.Nanosecond() / 1000000
	if millis%10 != 0 && millis%10 != 3 && millis%10 != 7 {
		return nil, signinListPending("signin DATETIME quantum")
	}
	return &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: (date.Unix()+62135596800)*10000000 + int64(date.Nanosecond()/100)}}, nil
}

func signinListCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	switch column {
	case "date", "LastSigninTime":
		return signinListDateCell(value.String)
	case "content":
		if !utf8.ValidString(value.String) {
			return nil, signinListPending("signin UTF-16 String materialization")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	case "ID", "userid", "Total", "siteid", "hangbiaoshi":
		bits := 64
		if column == "hangbiaoshi" {
			bits = 32
		}
		n, err := strconv.ParseInt(value.String, 10, bits)
		if err != nil || strconv.FormatInt(n, 10) != value.String {
			return nil, signinListPending("signin integer box materialization")
		}
		if bits == 32 {
			return &auth.WAPCounterInt32{Value: int32(n)}, nil
		}
		return &auth.WAPCountInt64{Value: n}, nil
	default:
		return nil, signinListPending("signin column materialization")
	}
}

func queryWAPSigninListDataset(ctx context.Context, conn *sql.Conn, plan wapSigninListPlan) (*auth.WAPCounterDataset, error) {
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, signinListQueryError(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	expected := slices.Clone(plan.columns)
	if !slices.Equal(names, expected) {
		return nil, signinListPending("signin result projection")
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		destinations := make([]any, len(names))
		for i := range cells {
			destinations[i] = &cells[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(plan.columns))}
		for i, column := range plan.columns {
			cell, err := signinListCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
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

func (c *WAPBLLConnection) signinListConnection(ctx context.Context) (*sql.Conn, error) {
	if c == nil || c.CommandDB == nil {
		return nil, signinListPending("saved signin DAL provider")
	}
	// sql.Open is lazy. Get a physical connection before command/parameter
	// adaptation, preserving the existing helper's Open-before-bind boundary.
	return c.CommandDB.Conn(ctx)
}

func (c *WAPBLLConnection) QueryWAPSigninList(ctx context.Context, typ int32, source legacy.Text, params []*auth.WAPSigninListParameter) (*auth.WAPCounterDataset, error) {
	conn, err := c.signinListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if typ != 1 {
		return nil, signinListPending("signin CommandType.Text")
	}
	var plan wapSigninListPlan
	if params == nil {
		plan, err = planWAPSigninDirect(source, false)
	} else {
		plan, err = planWAPSigninPage(source, params)
	}
	if err != nil {
		return nil, err
	}
	return queryWAPSigninListDataset(ctx, conn, plan)
}

func (c *WAPBLLConnection) ScalarWAPSignin(ctx context.Context, typ int32, source legacy.Text) (any, error) {
	conn, err := c.signinListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if typ != 1 {
		return nil, signinListPending("signin scalar CommandType.Text")
	}
	plan, err := planWAPSigninDirect(source, true)
	if err != nil {
		return nil, err
	}
	var count int64
	if err := conn.QueryRowContext(ctx, plan.query, plan.args...).Scan(&count); err != nil {
		return nil, signinListQueryError(err)
	}
	if count < 0 || count > 2147483647 {
		return nil, &WAPSigninListSQLError{Number: 8115}
	}
	return &auth.WAPCounterInt32{Value: int32(count)}, nil
}
