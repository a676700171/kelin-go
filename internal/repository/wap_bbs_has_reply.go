package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapBBSHasReplyPrefix = "select top 1 id from [wap_bbsre]  where devid='"
const wapBBSHasReplyUser = " and userid="
const wapBBSHasReplyBook = " and bookid="

// The original observes existence, not the unordered TOP winner's id. Read
// only the two numeric predicates' candidates so MySQL's binary devid
// collation cannot decide the legacy Chinese_PRC_CI_AS equality.
const wapBBSHasReplyCandidatesSQL = "SELECT `id`,`devid` FROM `wap_bbsre` WHERE `userid`=? AND `bookid`=?"

type wapBBSHasReplyPlan struct {
	siteRaw, siteLiteral legacy.Text
	siteKey              string
	user, book           int64
}

func bbsHasReplyPending(stage string) error {
	return fmt.Errorf("%w: isHasReply storage %s", auth.ErrWAPBBSAccessPending, stage)
}

func bbsHasReplyKey(value legacy.Text) (string, error) {
	key, err := wapVuserComparisonKey(value.String())
	if err != nil {
		return "", bbsHasReplyPending("devid comparison outside witnessed ASCII/fullwidth-alphanumeric domain")
	}
	return key, nil
}

func bbsHasReplyInteger(value legacy.Text) (int64, error) {
	n, err := strconv.ParseInt(value.String(), 10, 64)
	if err != nil || !slices.Equal(value, legacy.TextFromString(strconv.FormatInt(n, 10))) {
		return 0, bbsHasReplyPending("non-canonical original parsed Int64 literal")
	}
	return n, nil
}

func planWAPBBSHasReply(source legacy.Text) (wapBBSHasReplyPlan, error) {
	var plan wapBBSHasReplyPlan
	prefix := legacy.TextFromString(wapBBSHasReplyPrefix)
	if len(source) < len(prefix) || !slices.Equal(source[:len(prefix)], prefix) {
		return plan, bbsHasReplyPending("original SELECT shape")
	}
	body := source[len(prefix):]
	end := -1
	for i := 0; i < len(body); i++ {
		if body[i] != '\'' {
			plan.siteRaw = append(plan.siteRaw, body[i])
			continue
		}
		if i+1 < len(body) && body[i+1] == '\'' {
			plan.siteRaw = append(plan.siteRaw, '\'')
			i++
			continue
		}
		end = i
		break
	}
	if end < 0 {
		return plan, bbsHasReplyPending("unterminated non-N devid literal")
	}
	// An empty SQL string is not NULL. Keep it empty through the code-page
	// roundtrip; do not turn siteid into a number or impose a parameter size.
	if plan.siteRaw == nil {
		plan.siteRaw = legacy.Text{}
	}
	rest := body[end+1:]
	userPrefix := legacy.TextFromString(wapBBSHasReplyUser)
	if len(rest) < len(userPrefix) || !slices.Equal(rest[:len(userPrefix)], userPrefix) {
		return plan, bbsHasReplyPending("original userid predicate")
	}
	rest = rest[len(userPrefix):]
	bookPrefix := legacy.TextFromString(wapBBSHasReplyBook)
	separator := -1
	for i := 0; i+len(bookPrefix) <= len(rest); i++ {
		if slices.Equal(rest[i:i+len(bookPrefix)], bookPrefix) {
			if separator >= 0 {
				return plan, bbsHasReplyPending("ambiguous bookid predicate")
			}
			separator = i
		}
	}
	if separator < 0 {
		return plan, bbsHasReplyPending("original bookid predicate")
	}
	var err error
	plan.user, err = bbsHasReplyInteger(rest[:separator])
	if err != nil {
		return plan, err
	}
	plan.book, err = bbsHasReplyInteger(rest[separator+len(bookPrefix):])
	if err != nil {
		return plan, err
	}
	plan.siteLiteral, err = legacy.SQLVarCharCP936(plan.siteRaw)
	if err != nil {
		return plan, bbsHasReplyPending("non-N devid literal CP936 mapping")
	}
	plan.siteKey, err = bbsHasReplyKey(plan.siteLiteral)
	return plan, err
}

// The caller passes the already saved _ConnStr owner. This method does not
// resolve a new provider, use the Users pool, or execute any write.
func (c *WAPBLLConnection) QueryWAPBBSHasReply(ctx context.Context, command int32, source legacy.Text) (*auth.WAPBBSReplyDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, bbsHasReplyPending("saved WapTool CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return nil, bbsHasReplyPending("CommandType.Text")
	}
	plan, err := planWAPBBSHasReply(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, wapBBSHasReplyCandidatesSQL, plan.user, plan.book)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, []string{"id", "devid"}) {
		return nil, bbsHasReplyPending("candidate projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != 2 {
		return nil, bbsHasReplyPending("candidate column types")
	}
	for i, want := range []string{"BIGINT", "VARCHAR"} {
		nullable, known := types[i].Nullable()
		if types[i].DatabaseTypeName() != want || !known || nullable != (i == 1) {
			return nil, bbsHasReplyPending("original id/devid type/nullability mapping")
		}
	}
	type candidate struct{ id, devid sql.NullString }
	var candidates []candidate
	for rows.Next() {
		var row candidate
		if err := rows.Scan(&row.id, &row.devid); err != nil {
			return nil, err
		}
		candidates = append(candidates, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var unresolved error
	for _, row := range candidates {
		if !row.devid.Valid {
			continue
		}
		if !utf8.ValidString(row.devid.String) {
			unresolved = bbsHasReplyPending("devid UTF-16 storage mapping")
			continue
		}
		key, err := bbsHasReplyKey(legacy.TextFromString(row.devid.String))
		if err != nil {
			unresolved = err
			continue
		}
		if key != plan.siteKey {
			continue
		}
		if !row.id.Valid {
			return nil, bbsHasReplyPending("original nonnullable id")
		}
		id, err := bbsHasReplyInteger(legacy.TextFromString(row.id.String))
		if err != nil {
			return nil, bbsHasReplyPending("boxed id Int64 storage")
		}
		return auth.NewWAPCounterDataset([]*auth.WAPCounterRow{{Cells: map[string]any{"id": &auth.WAPCountInt64{Value: id}}}}), nil
	}
	if unresolved != nil {
		return nil, unresolved
	}
	return auth.NewWAPCounterDataset(nil), nil
}
