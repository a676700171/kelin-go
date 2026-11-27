package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

type favoritesPredicate struct {
	clause   string
	args     []any
	patterns []sql80resources.SQLText
}

// The DAL does not set SqlParameter.Size. The procedure receives varchar(1000):
// truncate its CP936 bytes at a character boundary before SQL lexing. Native
// SQL observations include a split two-byte character producing 999 bytes.
func favoritesProcedureWhere(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, favoritesStoragePending("null procedure WHERE")
	}
	wire, err := legacy.EncodeSQLVarCharCP936(value)
	if err != nil {
		return nil, err
	}
	if len(wire) > 1000 {
		end := 0
		for end < 1000 {
			width := 1
			if wire[end] >= 0x81 && wire[end] <= 0xfe {
				width = 2
			}
			if end+width > 1000 {
				break
			}
			end += width
		}
		wire = wire[:end]
	}
	return legacy.DecodeBytes(wire, "cp936")
}

// Count passes Unicode CommandText here. List must first convert its WHOLE
// VarChar @Where parameter. Only then are non-N string literals converted.
// Numeric predicates stay parameterized; no caller-supplied SQL is executed.
func compileFavoritesPredicate(source legacy.Text, subject bool) (favoritesPredicate, error) {
	var plan favoritesPredicate
	if subject {
		var err error
		plan.clause, plan.args, err = favoritesWhere(source, true)
		return plan, err
	}
	if source == nil {
		return plan, favoritesStoragePending("null procedure WHERE")
	}
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "=+-")
	if err != nil {
		return plan, favoritesStoragePending("WHERE token domain")
	}
	if len(tokens) == 0 {
		plan.clause, plan.args, err = favoritesWhere(source, false)
		return plan, err
	}
	var clauses []string
	for start := 0; start < len(tokens); {
		end := start
		for end < len(tokens) && !(tokens[end].kind == "identifier" && strings.EqualFold(tokens[end].text, "and")) {
			end++
		}
		term := tokens[start:end]
		if len(term) == 0 {
			return plan, favoritesStoragePending("empty WHERE term")
		}
		if (term[0].kind == "identifier" || term[0].kind == "quoted") && strings.EqualFold(term[0].text, "title") {
			if len(term) != 3 || term[1].kind != "identifier" || !strings.EqualFold(term[1].text, "like") || term[2].kind != "string" {
				return plan, favoritesStoragePending("original title LIKE non-N literal shape")
			}
			i, err := strconv.Atoi(term[2].text)
			if err != nil || i < 0 || i >= len(literals) {
				return plan, favoritesStoragePending("title literal token identity")
			}
			value, err := legacy.SQLVarCharCP936(literals[i])
			if err != nil {
				return plan, fmt.Errorf("%w: title non-N CP936: %w", ErrWAPFavoritesStoragePending, err)
			}
			plan.patterns = append(plan.patterns, sql80resources.SQLText{Units: value})
		} else {
			// Preserve the existing numeric parser and its SQL decimal domain.
			var parts []string
			for _, token := range term {
				if token.kind == "string" {
					return plan, favoritesStoragePending("numeric WHERE literal")
				}
				text := token.text
				if token.kind == "quoted" {
					text = "[" + text + "]"
				}
				parts = append(parts, text)
			}
			clause, args, err := favoritesWhere(legacy.TextFromString(strings.Join(parts, " ")), false)
			if err != nil {
				return plan, err
			}
			clauses = append(clauses, strings.TrimPrefix(clause, " WHERE "))
			plan.args = append(plan.args, args...)
		}
		if end == len(tokens) {
			break
		}
		start = end + 1
		if start == len(tokens) {
			return plan, favoritesStoragePending("trailing WHERE conjunction")
		}
	}
	if len(clauses) != 0 {
		plan.clause = " WHERE " + strings.Join(clauses, " AND ")
	}
	return plan, nil
}

type favoritesLike func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error)

func favoritesPatternMatcher() (favoritesLike, error) {
	bundle, err := sql80resources.OriginalPatternBundle()
	if err != nil {
		return nil, fmt.Errorf("%w: title resource: %w", ErrWAPFavoritesStoragePending, err)
	}
	return bundle.Like, nil
}

func favoritesTitleMatches(ctx context.Context, cell sql.NullString, patterns []sql80resources.SQLText, like favoritesLike) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if len(patterns) == 0 {
		return true, nil
	}
	if like == nil {
		return false, favoritesStoragePending("title matcher unavailable")
	}
	value := sql80resources.SQLText{Null: !cell.Valid}
	if cell.Valid {
		if !utf8.ValidString(cell.String) {
			return false, favoritesStoragePending("raw title UTF8")
		}
		value.Units = legacy.TextFromString(cell.String)
		if len(value.Units) > 255 {
			return false, favoritesStoragePending("original title NVARCHAR255 storage domain")
		}
	}
	matched := true
	for _, pattern := range patterns {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		truth, err := like(value, pattern)
		if err != nil {
			return false, fmt.Errorf("%w: title LIKE execution: %w", ErrWAPFavoritesStoragePending, err)
		}
		if truth != sql80resources.SQLTrue && truth != sql80resources.SQLFalse && truth != sql80resources.SQLUnknown {
			return false, favoritesStoragePending("title LIKE invalid SQL truth")
		}
		matched = matched && truth == sql80resources.SQLTrue
	}
	return matched, nil
}

// This count reads only raw title cells, never unrelated model fields, and
// preserves its own saved DAL connection/snapshot independently of List.
func countFavoritesTitles(ctx context.Context, conn *sql.Conn, plan favoritesPredicate, like favoritesLike) (int32, error) {
	rows, err := conn.QueryContext(ctx, "SELECT `title` FROM `favdetail`"+plan.clause, plan.args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	if len(names) != 1 || names[0] != "title" {
		return 0, favoritesStoragePending("title count projection")
	}
	var count int32
	for rows.Next() {
		var title sql.NullString
		if err := rows.Scan(&title); err != nil {
			return 0, err
		}
		matched, err := favoritesTitleMatches(ctx, title, plan.patterns, like)
		if err != nil {
			return 0, err
		}
		if matched {
			if count == math.MaxInt32 {
				return 0, &WAPFavoritesSQLError{Number: 8115}
			}
			count++
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	return count, nil
}

// Candidates are already in the original numeric two-key forward order.
// Filter BEFORE either TOP; keep caller-total-based first/last unchanged.
func filterFavoritesPage(ctx context.Context, rows [][]sql.NullString, plan favoritesPredicate, first, last int32, like favoritesLike) ([][]sql.NullString, error) {
	if first < 0 || last < 0 {
		return nil, &WAPFavoritesSQLError{Number: 102}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if first == 0 || last == 0 {
		return nil, nil
	}
	var selected [][]sql.NullString
	for _, row := range rows {
		if len(selected) == int(first) {
			break
		}
		if len(row) != len(favoriteDetailColumns) {
			return nil, favoritesStoragePending("title candidate row width")
		}
		matched, err := favoritesTitleMatches(ctx, row[4], plan.patterns, like)
		if err != nil {
			return nil, err
		}
		if matched {
			selected = append(selected, row)
		}
	}
	if len(selected) > int(last) {
		selected = selected[len(selected)-int(last):]
	}
	return selected, nil
}
