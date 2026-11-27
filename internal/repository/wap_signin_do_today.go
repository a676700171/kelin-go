package repository

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var signinDoTodayCommand = regexp.MustCompile(`^select top 1 id from wap_qiandao  where year\(date\)= ([+-]?[0-9]+)  and month\(date\)= ([+-]?[0-9]+) and day\(date\)= ([+-]?[0-9]+) and userid=@userid $`)

func (b *WAPSigninBLL) DoTodaySign(ctx context.Context, userid int64, options auth.WAPSigninPrefixQueryOptions) (*auth.WAPSigninModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.dal.prefix.DoTodaySign(ctx, userid, options)
}

func planWAPSigninDoTodayRead(source legacy.Text, params []*auth.WAPSigninListParameter) (wapSigninListPlan, error) {
	if len(params) != 1 || params[0] == nil || params[0].Type != 0 || !slices.Equal(params[0].Name, legacy.TextFromString("@userid")) {
		return wapSigninListPlan{}, signinListPending("DoTodaySign single BigInt parameter")
	}
	box, ok := params[0].Value.(*auth.WAPCountInt64)
	if !ok || box == nil {
		return wapSigninListPlan{}, signinListPending("DoTodaySign Int64 parameter box")
	}
	text, err := signinListASCII(source, math.MaxInt)
	if err != nil {
		return wapSigninListPlan{}, err
	}
	match := signinDoTodayCommand.FindStringSubmatch(text)
	if match == nil {
		return wapSigninListPlan{}, signinListPending("DoTodaySign exact original command")
	}
	args := make([]any, 0, 4)
	for _, part := range match[1:] {
		value, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return wapSigninListPlan{}, signinListPending("DoTodaySign date comparison literal")
		}
		args = append(args, strconv.FormatInt(value, 10))
	}
	args = append(args, box.Value)
	return wapSigninListPlan{query: "select ID AS id from wap_qiandao where YEAR(`date`)=CAST(? AS DECIMAL(38,0)) AND MONTH(`date`)=CAST(? AS DECIMAL(38,0)) AND DAY(`date`)=CAST(? AS DECIMAL(38,0)) AND userid=? limit 1", args: args, columns: []string{"id"}}, nil
}
