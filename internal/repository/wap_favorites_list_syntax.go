package repository

import (
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Qualify only a valid, single final title literal whose closing quote is lost
// at the procedure's varchar(1000) receiver. Other SQL syntax stays Pending.
func favoritesTruncatedLiteral(q auth.WAPFavoritesListQuery, received legacy.Text) *auth.WAPFavoritesListSQLFillError {
	for _, unit := range q.Where {
		if unit < 32 || unit >= 127 && unit <= 159 || unit == 0x2028 || unit == 0x2029 {
			return nil
		}
	}
	full, err := legacy.SQLVarCharCP936(q.Where)
	if err != nil || len(received) >= len(full) || !slices.Equal(received, full[:len(received)]) {
		return nil
	}
	start, end := -1, -1
	for i, unit := range full {
		if unit == '\'' {
			if start < 0 {
				start = i
			} else if end < 0 {
				end = i
			} else {
				return nil
			}
		}
	}
	if start < 0 || end < len(received) || len(received)-start-1 < 129 || strings.TrimSpace(full[end+1:].String()) != "" {
		return nil
	}
	tokens, _, err := userVisitWriteTokensWithSymbols(full, "=+-")
	if err != nil || len(tokens) < 3 {
		return nil
	}
	tail := tokens[len(tokens)-3:]
	if !strings.EqualFold(tail[0].text, "title") || tail[1].kind != "identifier" || !strings.EqualFold(tail[1].text, "like") || tail[2].kind != "string" {
		return nil
	}
	predicate, err := compileFavoritesPredicate(full, false)
	if err != nil || len(predicate.patterns) != 1 {
		return nil
	}
	forward, reverse := "ASC", "DESC"
	if q.OrderType != 0 {
		forward, reverse = "DESC", "ASC"
	}
	order := " order by id " + forward + ",hangbiaoshi asc"
	reverseOrder := " order by id " + reverse + ",hangbiaoshi desc"
	// Preserve the extra space before each original @strOrderString.
	suffix := " " + order + ") as favdetail " + reverseOrder + ") as favdetail " + order
	literal := received[start+1:]
	message := func(prefix string, value legacy.Text, suffix string) legacy.Text {
		out := append(legacy.TextFromString(prefix), value...)
		return append(out, legacy.TextFromString(suffix)...)
	}
	return &auth.WAPFavoritesListSQLFillError{Messages: []auth.WAPFavoritesSQLMessage{
		{Number: 105, State: 1, Class: 15, Message: message("Unclosed quotation mark after the character string '", literal, suffix+"'.")},
		{Number: 102, State: 1, Class: 15, Message: message("Incorrect syntax near '", literal[:129], "'.")},
	}}
}
