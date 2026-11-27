package repository

import (
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type TitleSQLError struct{ Number int }

func (e *TitleSQLError) Error() string {
	return "original title SELECT failed (cell values suppressed)"
}

type titleToken struct {
	kind string
	text string
}
type titleSelect struct {
	top       int32
	columns   string
	table     string
	where     string
	order     string
	orderKeys []string
	args      []any
	inner     *titleSelect
	random    bool
	class     bool
	star      bool
}
type titleSQLParser struct {
	tokens []titleToken
	pos    int
	args   []any
}

func titleSyntax() error { return &TitleSQLError{102} }

// This is a structural SELECT parser for the complete GetTitle query grammar,
// not string replacement on arbitrary SQL. Missing expressions stay pending.
func parseTitleSQL(source legacy.Text) (*titleSelect, error) {
	tokens, err := titleTokens(source)
	if err != nil {
		return nil, err
	}
	p := titleSQLParser{tokens: tokens}
	q, err := p.selectQuery()
	if err == nil && p.pos != len(tokens) {
		err = titleSyntax()
	}
	return q, err
}

func (p *titleSQLParser) take(value string) bool {
	if p.pos < len(p.tokens) && p.tokens[p.pos].kind != "string" && strings.EqualFold(p.tokens[p.pos].text, value) {
		p.pos++
		return true
	}
	return false
}
func (p *titleSQLParser) ident() (string, error) {
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "identifier" {
		return "", titleSyntax()
	}
	value := strings.ToLower(p.tokens[p.pos].text)
	p.pos++
	return value, nil
}
func (p *titleSQLParser) integer() (int64, error) {
	sign := ""
	if p.take("-") {
		sign = "-"
	} else if p.take("+") {
		sign = "+"
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		return 0, titleSyntax()
	}
	n, err := strconv.ParseInt(sign+p.tokens[p.pos].text, 10, 64)
	p.pos++
	if err != nil {
		return 0, auth.ErrWAPTitlePending
	}
	return n, nil
}

func (p *titleSQLParser) selectQuery() (*titleSelect, error) {
	if !p.take("select") || !p.take("top") || p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		return nil, titleSyntax()
	}
	n, err := p.integer()
	if err != nil || n < 0 || n > 2147483647 {
		return nil, titleSyntax()
	}
	q := &titleSelect{top: int32(n)}
	start := len(p.args)
	var columns []string
	if p.take("*") {
		q.star, columns = true, []string{"*"}
	} else {
		for {
			expr, name, err := p.expression()
			if err != nil {
				return nil, err
			}
			if p.take("as") {
				alias, err := p.ident()
				if err != nil {
					return nil, err
				}
				name, expr = alias, expr+" AS `"+alias+"`"
			}
			q.class = q.class || name == "classname"
			columns = append(columns, expr)
			if !p.take(",") {
				break
			}
		}
	}
	q.columns = strings.Join(columns, ",")
	if !p.take("from") {
		return nil, titleSyntax()
	}
	if p.take("(") {
		inner, err := p.selectQuery()
		if err != nil {
			return nil, err
		}
		if !p.take(")") || !p.take("t") || !q.star {
			return nil, auth.ErrWAPTitlePending
		}
		q.inner = inner
	} else {
		q.table, err = p.ident()
		if err != nil {
			return nil, err
		}
		if !p.take("where") {
			return nil, titleSyntax()
		}
		q.where, err = p.predicate()
		if err != nil {
			return nil, err
		}
	}
	if p.take("order") {
		if !p.take("by") {
			return nil, titleSyntax()
		}
		if p.take("newid") {
			if !p.take("(") || !p.take(")") || q.inner == nil {
				return nil, auth.ErrWAPTitlePending
			}
			q.random = true
		} else {
			var order []string
			for {
				name, err := p.ident()
				if err != nil {
					return nil, err
				}
				term := "`" + name + "`"
				if p.take("desc") {
					term += " DESC"
				} else {
					p.take("asc")
				}
				order = append(order, term)
				q.orderKeys = append(q.orderKeys, name)
				if !p.take(",") {
					break
				}
			}
			q.order = strings.Join(order, ",")
		}
	}
	if q.inner != nil && !q.random {
		return nil, auth.ErrWAPTitlePending
	}
	q.args = append([]any(nil), p.args[start:]...)
	return q, nil
}

func (p *titleSQLParser) expression() (sql, name string, err error) {
	if p.take("(") {
		left, _, err := p.expression()
		if err != nil {
			return "", "", err
		}
		var values = []string{left}
		for p.take("+") {
			value, _, err := p.expression()
			if err != nil {
				return "", "", err
			}
			values = append(values, value)
		}
		if !p.take(")") || len(values) < 2 {
			return "", "", auth.ErrWAPTitlePending
		}
		return "CONCAT(" + strings.Join(values, ",") + ")", "", nil
	}
	if p.pos < len(p.tokens) && p.tokens[p.pos].kind == "string" {
		text := p.tokens[p.pos].text
		p.pos++
		p.args = append(p.args, text)
		return "?", "", nil
	}
	if p.take("datediff") {
		if !p.take("(") || !p.take("dd") || !p.take(",") || !p.take("getdate") || !p.take("(") || !p.take(")") || !p.take(",") {
			return "", "", auth.ErrWAPTitlePending
		}
		name, err := p.ident()
		if err != nil || !p.take(")") {
			return "", "", titleSyntax()
		}
		return "DATEDIFF(`" + name + "`,CURRENT_TIMESTAMP(6))", "", nil
	}
	name, err = p.ident()
	if err != nil {
		return "", "", err
	}
	return "`" + name + "`", name, nil
}

func (p *titleSQLParser) predicate() (string, error) {
	var terms []string
	for {
		var term string
		if p.take("(") {
			value, err := p.predicate()
			if err != nil {
				return "", err
			}
			if !p.take(")") {
				return "", titleSyntax()
			}
			term = "(" + value + ")"
		} else {
			left, _, err := p.expression()
			if err != nil {
				return "", err
			}
			switch {
			case p.take("is"):
				not := p.take("not")
				if !p.take("null") {
					return "", titleSyntax()
				}
				term = left + " IS NULL"
				if not {
					term = left + " IS NOT NULL"
				}
			case p.take("in"):
				if !p.take("(") {
					return "", titleSyntax()
				}
				var values []string
				for {
					value, err := p.integer()
					if err != nil {
						return "", err
					}
					p.args, values = append(p.args, value), append(values, "?")
					if !p.take(",") {
						break
					}
				}
				if !p.take(")") {
					return "", titleSyntax()
				}
				term = left + " IN (" + strings.Join(values, ",") + ")"
			case p.take("like"):
				return "", auth.ErrWAPTitlePending // SQL Chinese_PRC_CI_AS LIKE is not MySQL LIKE.
			default:
				op := ""
				for _, candidate := range []string{"=", ">", "<"} {
					if p.take(candidate) {
						op = candidate
						break
					}
				}
				if op == "" {
					return "", titleSyntax()
				}
				value, err := p.integer()
				if err != nil {
					return "", err
				}
				p.args, term = append(p.args, value), left+op+"?"
			}
		}
		terms = append(terms, term)
		if !p.take("and") {
			break
		}
	}
	return strings.Join(terms, " AND "), nil
}

func titleTokens(source legacy.Text) ([]titleToken, error) {
	if source == nil {
		return nil, titleSyntax()
	}
	var tokens []titleToken
	for i := 0; i < len(source); {
		c := source[i]
		if c == 0 || c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '\'' {
			i++
			var units legacy.Text
			closed := false
			for i < len(source) {
				c := source[i]
				i++
				if c == '\'' {
					if i < len(source) && source[i] == '\'' {
						i++
					} else {
						closed = true
						break
					}
				}
				units = append(units, c)
			}
			if !closed {
				return nil, titleSyntax()
			}
			// Non-N literals pass through SQL Server's CP936 conversion first.
			text, err := legacy.SQLVarCharCP936(units)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, titleToken{"string", text.String()})
			continue
		}
		if c < 128 && strings.ContainsRune("(),=+-<>*", rune(c)) {
			tokens = append(tokens, titleToken{"symbol", string(rune(c))})
			i++
			continue
		}
		start := i
		for i < len(source) && (source[i] >= 'a' && source[i] <= 'z' || source[i] >= 'A' && source[i] <= 'Z' || source[i] >= '0' && source[i] <= '9' || source[i] == '_') {
			i++
		}
		if i == start {
			if c == 0xad || c >= 0xd800 && c <= 0xdfff {
				return nil, titleSyntax() // Actual original live identifier failures.
			}
			return nil, auth.ErrWAPTitlePending
		}
		text := source[start:i].String()
		kind := "identifier"
		if source[start] >= '0' && source[start] <= '9' {
			if _, err := strconv.ParseUint(text, 10, 64); err != nil {
				return nil, titleSyntax()
			}
			kind = "integer"
		}
		tokens = append(tokens, titleToken{kind, text})
	}
	return tokens, nil
}
