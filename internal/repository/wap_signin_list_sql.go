package repository

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPSigninListStoragePending = errors.New("original signin list storage adapter pending")

type WAPSigninListSQLError struct{ Number int }

func (*WAPSigninListSQLError) Error() string {
	return "original signin list SQL failed (values suppressed)"
}

type WAPSigninListParameterError struct {
	Parameter string
	Cause     error
}

func (e *WAPSigninListParameterError) Error() string {
	return "original signin list parameter conversion failed at " + e.Parameter
}
func (e *WAPSigninListParameterError) Unwrap() error { return e.Cause }

type wapSigninListPlan struct {
	query, table string
	args         []any
	columns      []string
}

func signinListPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPSigninListStoragePending, stage)
}

func signinListColumns(table string) ([]string, string, error) {
	var columns []string
	switch table {
	case "wap_qiandao":
		columns = []string{"ID", "userid", "content", "date", "siteid", "hangbiaoshi"}
	case "wap_qiandao_total":
		columns = []string{"ID", "userid", "Total", "LastSigninTime", "siteid", "hangbiaoshi"}
	default:
		return nil, "", signinListPending("non-signin table")
	}
	quoted := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = "`" + column + "` AS `" + column + "`"
	}
	return columns, strings.Join(quoted, ","), nil
}

// The current callers generate ASCII SQL identifiers/numbers. Keep other
// VarChar conversion/truncation domains explicit, not a Go UTF-8 substitute.
func signinListASCII(text legacy.Text, limit int) (string, error) {
	if text == nil {
		return "", signinListPending("null VarChar provider binding")
	}
	if len(text) > limit {
		return "", signinListPending("procedure VarChar byte truncation")
	}
	for _, unit := range text {
		if unit > 0x7f {
			return "", signinListPending("non-ASCII SQL/VarChar conversion")
		}
	}
	return text.String(), nil
}

type signinListParser struct {
	userVisitWriteParser
	args []any
}

func newSigninListParser(text legacy.Text) (*signinListParser, error) {
	if _, err := signinListASCII(text, math.MaxInt); err != nil {
		return nil, err
	}
	tokens, literals, err := userVisitWriteTokensWithSymbols(text, "(),=+-*")
	if err != nil || len(literals) != 0 {
		return nil, signinListPending("signin command token/literal domain")
	}
	return &signinListParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}}, nil
}

func (p *signinListParser) number() (string, error) {
	sign := ""
	if p.take("-") {
		sign = "-"
	} else if p.take("+") {
		sign = "+"
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		return "", signinListPending("signin SQL numeric literal")
	}
	text := sign + p.tokens[p.pos].text
	p.pos++
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return "", signinListPending("signin SQL literal outside signed64 comparison domain")
	}
	return strconv.FormatInt(n, 10), nil
}

// This is the observed Signin site/day predicate, not the forum whitelist.
func (p *signinListParser) where() (string, error) {
	if p.ident() != "siteid" || !p.take("=") {
		return "", signinListPending("signin site predicate")
	}
	n, err := p.number()
	if err != nil {
		return "", err
	}
	p.args = append(p.args, n)
	where := "`siteid`=CAST(? AS DECIMAL(38,0))"
	if !p.take("and") {
		return where, nil
	}
	for i, part := range []string{"year", "month", "day"} {
		if i != 0 && !p.take("and") || !p.take(part) || !p.take("(") || p.ident() != "date" || !p.take(")") || !p.take("=") {
			return "", signinListPending("signin application-day predicate")
		}
		n, err := p.number()
		if err != nil {
			return "", err
		}
		p.args = append(p.args, n)
		where += " AND " + strings.ToUpper(part) + "(`date`)=CAST(? AS DECIMAL(38,0))"
	}
	return where, nil
}

func signinListOrder(table, order string) (string, error) {
	for _, column := range []string{"ID", "Total", "hangbiaoshi"} {
		if strings.EqualFold(order, column) && (column != "Total" || table == "wap_qiandao_total") {
			return "`" + column + "`", nil
		}
	}
	return "", signinListPending("signin order field")
}

func planWAPSigninDirect(source legacy.Text, scalar bool) (wapSigninListPlan, error) {
	p, err := newSigninListParser(source)
	if err != nil {
		return wapSigninListPlan{}, err
	}
	if !p.take("select") {
		return wapSigninListPlan{}, signinListPending("signin SELECT")
	}
	var top int64
	hasTop := false
	if scalar {
		if !p.take("count") || !p.take("(") || !p.take("*") || !p.take(")") {
			return wapSigninListPlan{}, signinListPending("signin scalar COUNT(*)")
		}
	} else {
		if p.take("top") {
			text, err := p.number()
			if err != nil {
				return wapSigninListPlan{}, err
			}
			top, _ = strconv.ParseInt(text, 10, 64)
			if top <= 0 {
				return wapSigninListPlan{}, signinListPending("direct positive TOP literal")
			}
			hasTop = true
		}
		if !p.take("*") {
			return wapSigninListPlan{}, signinListPending("direct star projection")
		}
	}
	if !p.take("from") {
		return wapSigninListPlan{}, signinListPending("signin FROM")
	}
	table := p.ident()
	columns, projection, err := signinListColumns(table)
	if err != nil {
		return wapSigninListPlan{}, err
	}
	plan := wapSigninListPlan{table: table, columns: columns}
	where := ""
	if p.take("where") {
		where, err = p.where()
		if err != nil {
			return plan, err
		}
		where = " WHERE " + where
	}
	if scalar {
		if p.pos != len(p.tokens) {
			return plan, signinListPending("complete scalar command")
		}
		plan.query, plan.args, plan.columns = "SELECT COUNT(*) FROM `"+table+"`"+where, p.args, nil
		return plan, nil
	}
	if p.pos == len(p.tokens) {
		// No ORDER BY means no added sort policy, as in the direct DAL.
		plan.query, plan.args = "SELECT "+projection+" FROM `"+table+"`"+where, p.args
		if hasTop {
			plan.query += " LIMIT ?"
			plan.args = append(plan.args, top)
		}
		return plan, nil
	}
	if !p.take("order") || !p.take("by") {
		return plan, signinListPending("direct order command")
	}
	key, err := signinListOrder(table, p.ident())
	if err != nil {
		return plan, err
	}
	direction := " ASC"
	if p.take("desc") {
		direction = " DESC"
	} else {
		p.take("asc")
	}
	if p.pos != len(p.tokens) {
		return plan, signinListPending("complete direct order/command")
	}
	plan.query = "SELECT " + projection + " FROM `" + table + "`" + where + " ORDER BY " + key + direction
	plan.args = p.args
	if hasTop {
		plan.query += " LIMIT ?"
		plan.args = append(plan.args, top)
	}
	return plan, nil
}

func signinListIntParameter(name string, value int64) (int32, error) {
	n, err := bbsListIntParameter(name, value)
	if err != nil {
		return 0, &WAPSigninListParameterError{Parameter: name, Cause: legacy.ErrCLROverflow}
	}
	return n, nil
}

func signinListWindow(total, size, index int32) (int32, int32, error) {
	first, last, err := bbsListPageWindow(total, size, index)
	if err != nil {
		var sqlError *WAPBBSListSQLError
		if errors.As(err, &sqlError) {
			return 0, 0, &WAPSigninListSQLError{Number: sqlError.Number}
		}
		return 0, 0, err
	}
	return first, last, nil
}

func planWAPSigninPage(source legacy.Text, params []*auth.WAPSigninListParameter) (wapSigninListPlan, error) {
	if !slices.Equal(source, legacy.TextFromString(auth.WAPSigninListPageCommand)) || len(params) != 10 {
		return wapSigninListPlan{}, signinListPending("signin Text ten-parameter command")
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	texts := make(map[int]string, 5)
	numbers := make(map[int]int32, 3)
	var orderType int32
	for slot, parameter := range params {
		if parameter == nil || !slices.Equal(parameter.Name, legacy.TextFromString(names[slot])) || parameter.Type != types[slot] {
			return wapSigninListPlan{}, signinListPending("signin parameter collection/name/type")
		}
		switch slot {
		case 0, 1, 2, 3, 9:
			text, ok := parameter.Value.(legacy.Text)
			if !ok {
				return wapSigninListPlan{}, signinListPending("signin boxed/null String Value")
			}
			limit := 255
			if slot == 9 {
				limit = 1000
			}
			value, err := signinListASCII(text, limit)
			if err != nil {
				return wapSigninListPlan{}, err
			}
			texts[slot] = value
		case 4, 5, 6:
			box, ok := parameter.Value.(*auth.WAPCountInt64)
			if !ok || box == nil {
				return wapSigninListPlan{}, signinListPending("signin Int64 parameter box")
			}
			n, err := signinListIntParameter(names[slot], box.Value)
			if err != nil {
				return wapSigninListPlan{}, err
			}
			numbers[slot] = n
		case 7, 8:
			box, ok := parameter.Value.(*auth.WAPCounterInt32)
			if !ok || box == nil || slot == 7 && box.Value != 0 {
				return wapSigninListPlan{}, signinListPending("signin recount/Bit parameter box")
			}
			if slot == 8 {
				orderType = box.Value
			}
		}
	}
	first, last, err := signinListWindow(numbers[4], numbers[5], numbers[6])
	if err != nil {
		return wapSigninListPlan{}, err
	}
	columns, projection, err := signinListColumns(strings.ToLower(texts[0]))
	if err != nil {
		return wapSigninListPlan{}, err
	}
	plan := wapSigninListPlan{table: strings.ToLower(texts[0]), columns: columns}
	if texts[1] != "*" && texts[1] != "" {
		return plan, signinListPending("signin finite star projection")
	}
	order := texts[2]
	if order == "" {
		order = "hangbiaoshi"
	}
	key, err := signinListOrder(plan.table, order)
	if err != nil {
		return plan, err
	}
	forward, reverse := key+" ASC", key+" DESC"
	if orderType != 0 {
		forward, reverse = reverse, forward
	}
	if !strings.EqualFold(order, "hangbiaoshi") {
		forward += ",`hangbiaoshi` ASC"
		reverse += ",`hangbiaoshi` DESC"
	} else if texts[2] == "" {
		// Empty order ignores the direction bit in the original procedure.
		forward, reverse = key+" ASC", key+" DESC"
	}
	where := ""
	if texts[9] != "" {
		p, err := newSigninListParser(legacy.TextFromString(texts[9]))
		if err != nil {
			return plan, err
		}
		where, err = p.where()
		if err != nil || p.pos != len(p.tokens) {
			return plan, signinListPending("complete signin page predicate")
		}
		plan.args, where = p.args, " WHERE "+where
	}
	plan.query = "SELECT * FROM (SELECT * FROM (SELECT " + projection + " FROM `" + plan.table + "`" + where + " ORDER BY " + forward + " LIMIT ?) AS `_signin_first` ORDER BY " + reverse + " LIMIT ?) AS `_signin_last` ORDER BY " + forward
	plan.args = append(plan.args, first, last)
	return plan, nil
}
