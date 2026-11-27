package repository

import (
	"context"
	"database/sql"
	"math"
	"regexp"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var signinDayStarCommand = regexp.MustCompile(`^select top 1 userid from wap_qiandao  where year\(date\)= ([+-]?[0-9]+)  and month\(date\)= ([+-]?[0-9]+) and day\(date\)= ([+-]?[0-9]+) and siteid=@siteid order by id asc $`)

func signinConfigColumns() []string {
	return []string{"ID", "coin", "experience", "face", "SigninCap", "SigninFloor", "CoinIncrease", "ExperienceIncrease",
		"NewSigninTop", "StarSigninTop", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience",
		"ALLCoinIncrease", "Sitename", "Greetings", "siteid", "DLLKEY", "hangbiaoshi"}
}

func planWAPSigninPrefixRead(source legacy.Text, params []*auth.WAPSigninListParameter) (wapSigninListPlan, error) {
	prefix := legacy.TextFromString(auth.WAPSigninDoTodaySelect)
	if len(source) >= len(prefix) && slices.Equal(source[:len(prefix)], prefix) {
		return planWAPSigninDoTodayRead(source, params)
	}
	if slices.Equal(source, legacy.TextFromString(auth.WAPSigninTotalSignins2SQL)) {
		return planWAPSigninRead(source, params)
	}
	name := "@siteid"
	if slices.Equal(source, legacy.TextFromString(auth.WAPSigninTotalSigninSQL)) {
		name = "@userid"
	}
	if len(params) != 1 || params[0] == nil || params[0].Type != 0 || !slices.Equal(params[0].Name, legacy.TextFromString(name)) {
		return wapSigninListPlan{}, signinListPending("signin prefix single BigInt parameter")
	}
	box, ok := params[0].Value.(*auth.WAPCountInt64)
	if !ok || box == nil {
		return wapSigninListPlan{}, signinListPending("signin prefix Int64 parameter box")
	}
	switch {
	case slices.Equal(source, legacy.TextFromString(auth.WAPSigninConfigSQL)):
		return wapSigninListPlan{query: "select * from wap_qiandao_config where siteid=?", args: []any{box.Value}, columns: signinConfigColumns()}, nil
	case slices.Equal(source, legacy.TextFromString(auth.WAPSigninTotalSigninSQL)):
		return wapSigninListPlan{query: "select count(id) as idnum from wap_qiandao where userid=?", args: []any{box.Value}, columns: []string{"idnum"}}, nil
	default:
		text, err := signinListASCII(source, math.MaxInt)
		if err != nil {
			return wapSigninListPlan{}, err
		}
		match := signinDayStarCommand.FindStringSubmatch(text)
		if match == nil {
			return wapSigninListPlan{}, signinListPending("signin prefix original command")
		}
		args := make([]any, 0, 4)
		for _, part := range match[1:] {
			value, err := strconv.ParseInt(part, 10, 64)
			if err != nil {
				return wapSigninListPlan{}, signinListPending("signin DayStar SQL literal comparison domain")
			}
			args = append(args, strconv.FormatInt(value, 10))
		}
		args = append(args, box.Value)
		return wapSigninListPlan{query: "select userid from wap_qiandao where YEAR(`date`)=CAST(? AS DECIMAL(38,0)) AND MONTH(`date`)=CAST(? AS DECIMAL(38,0)) AND DAY(`date`)=CAST(? AS DECIMAL(38,0)) AND siteid=? order by id asc limit 1",
			args: args, columns: []string{"userid"}}, nil
	}
}

func signinPrefixReadCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	switch column {
	case "id":
		return signinListCell("ID", value)
	case "face", "CoinIncrease", "ExperienceIncrease", "Sitename", "Greetings", "DLLKEY":
		if !utf8.ValidString(value.String) {
			return nil, signinListPending("signin config SQL String materialization")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	case "coin", "experience", "SigninCap", "SigninFloor", "NewSigninTop", "StarSigninTop", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience", "ALLCoinIncrease":
		n, err := strconv.ParseInt(value.String, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != value.String {
			return nil, signinListPending("signin config BigInt materialization")
		}
		return &auth.WAPCountInt64{Value: n}, nil
	case "idnum":
		n, err := strconv.ParseInt(value.String, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != value.String || n < 0 {
			return nil, signinListPending("signin COUNT(id) materialization")
		}
		if n > math.MaxInt32 {
			return nil, &WAPSigninListSQLError{Number: 8115}
		}
		return &auth.WAPCounterInt32{Value: int32(n)}, nil
	default:
		return signinListCell(column, value)
	}
}

func queryWAPSigninPrefixDataset(ctx context.Context, conn *sql.Conn, plan wapSigninListPlan) (*auth.WAPCounterDataset, error) {
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, signinListQueryError(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, plan.columns) {
		return nil, signinListPending("signin prefix result projection")
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(names))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, column := range names {
			cell, err := signinPrefixReadCell(column, cells[i])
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

func (c *WAPBLLConnection) QueryWAPSigninPrefixRead(ctx context.Context, typ int32, source legacy.Text, params []*auth.WAPSigninListParameter) (*auth.WAPCounterDataset, error) {
	conn, err := c.signinListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if typ != 1 {
		return nil, signinListPending("signin prefix CommandType.Text")
	}
	plan, err := planWAPSigninPrefixRead(source, params)
	if err != nil {
		return nil, err
	}
	return queryWAPSigninPrefixDataset(ctx, conn, plan)
}

var _ auth.WAPSigninPrefixQueryConnection = (*WAPBLLConnection)(nil)
