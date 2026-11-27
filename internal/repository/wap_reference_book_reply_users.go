package repository

import (
	"context"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceBookReplyUsersPlan(site legacy.Text, ids []int64) (string, []any, error) {
	id, err := strconv.ParseInt(site.String(), 10, 64)
	if err != nil || strconv.FormatInt(id, 10) != site.String() {
		return "", nil, bllPending("reference book reply users canonical integer site")
	}
	if len(ids) == 0 {
		return "", nil, bllPending("reference book reply users prepared ID count")
	}
	var query strings.Builder
	query.WriteString("SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(")
	seen := make(map[int64]bool, len(ids))
	for _, user := range ids {
		if user <= 0 || seen[user] {
			return "", nil, bllPending("reference book reply users prepared positive unique IDs")
		}
		seen[user] = true
		// Typed, canonical literals avoid a placeholder limit for the full list.
		query.WriteString(strconv.FormatInt(user, 10))
		query.WriteByte(',')
	}
	query.WriteString("0)")
	return query.String(), []any{id}, nil
}

// GetReferenceBookReplyUsers reads the entire prepared Book_Re user batch in
// one query. The caller owns the no-ID branch; Book_View retains its five-ID plan.
func (b *WAPUserBLL) GetReferenceBookReplyUsers(ctx context.Context, site legacy.Text, ids []int64) ([]*auth.WAPUserModel, error) {
	return b.getReferenceReplyUsers(ctx, site, ids, referenceBookReplyUsersPlan)
}
