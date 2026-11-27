package repository

import (
	"context"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceBookListInteger(raw string) (int64, error) {
	value := strings.Trim(raw, " \t\r\n")
	digits := value
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	if digits == "" {
		return 0, bllPending("reference list user integer literal")
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, bllPending("reference list user SQL expression")
		}
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, bllPending("reference list user literal outside Int64")
	}
	return n, nil
}

// The source batch includes duplicate publishers and a zero sentinel. Keep
// this distinct from Book_View/Book_Re's positive-unique ID adapters. Only
// qualified integer literals are translated; other source SQL is explicit
// Pending, never treated as a successful empty batch.
func referenceBookListUsersPlan(where legacy.Text) (string, []any, error) {
	if where == nil {
		return "", nil, bllPending("reference list user condition")
	}
	raw, ok := strings.CutPrefix(where.String(), "siteid=")
	if !ok {
		return "", nil, bllPending("reference list user site predicate")
	}
	siteText, listText, ok := strings.Cut(raw, " and userid in(")
	if !ok {
		return "", nil, bllPending("reference list user IN predicate")
	}
	listText, ok = strings.CutSuffix(listText, ")")
	if !ok {
		return "", nil, bllPending("reference list user IN terminator")
	}
	site, err := referenceBookListInteger(siteText)
	if err != nil {
		return "", nil, err
	}
	members := strings.Split(listText, ",")
	if members[len(members)-1] != "0" {
		return "", nil, bllPending("reference list user zero sentinel")
	}
	var query strings.Builder
	query.WriteString("SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(")
	for i, member := range members {
		value, err := referenceBookListInteger(member)
		if err != nil {
			return "", nil, err
		}
		if i != 0 {
			query.WriteByte(',')
		}
		query.WriteString(strconv.FormatInt(value, 10))
	}
	query.WriteByte(')')
	return query.String(), []any{site}, nil
}

// Reuse the same saved command connection and complete source user mapper;
// no new BLL, per-row query, sort or account lookup is introduced.
func (b *WAPUserBLL) GetReferenceBookListUsers(ctx context.Context, where legacy.Text) ([]*auth.WAPUserModel, error) {
	return b.getReferenceReplyUsers(ctx, nil, nil, func(legacy.Text, []int64) (string, []any, error) {
		return referenceBookListUsersPlan(where)
	})
}
