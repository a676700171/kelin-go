package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

type WAPAlbumListBLL struct {
	reader              *WAPReferenceUserInfoBLL
	subjects, reference bool
}

func albumListStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPAlbumListPending, stage)
}

func (r *WAPBLLRuntime) NewAlbumListBLL(instance legacy.Text, subjects, reference bool) (*WAPAlbumListBLL, error) {
	if r == nil || r.Resolve == nil {
		return nil, albumListStoragePending("provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPAlbumListBLL{reader: &WAPReferenceUserInfoBLL{connection: c}, subjects: subjects, reference: reference}, nil
}

type albumListPredicate struct {
	clause   string
	args     []any
	patterns []sql80resources.SQLText
}

// Compile only the original numeric AND / title LIKE grammar. Never send
// caller-built SQL to MySQL, whose LIKE and string coercions differ from SQL80.
func compileAlbumListPredicate(source legacy.Text) (albumListPredicate, error) {
	var plan albumListPredicate
	if source == nil {
		return plan, albumListStoragePending("null WHERE")
	}
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "=+-")
	if err != nil || len(tokens) == 0 {
		return plan, albumListStoragePending("WHERE token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	var terms []string
	for {
		name := p.ident()
		if name == "book_title" {
			if !p.take("like") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
				return plan, albumListStoragePending("book_title LIKE non-N literal")
			}
			i, err := strconv.Atoi(tokens[p.pos].text)
			if err != nil || i < 0 || i >= len(literals) {
				return plan, albumListStoragePending("title literal")
			}
			p.pos++
			value, err := legacy.SQLVarCharCP936(literals[i])
			if err != nil {
				return plan, albumListStoragePending("title CP936 literal")
			}
			plan.patterns = append(plan.patterns, sql80resources.SQLText{Units: value})
		} else {
			switch name {
			case "userid", "makerid", "ishidden", "smalltype":
			default:
				return plan, albumListStoragePending("numeric column")
			}
			if !p.take("=") {
				return plan, albumListStoragePending("numeric equality")
			}
			sign := ""
			if p.take("-") {
				sign = "-"
			} else {
				p.take("+")
			}
			if p.pos >= len(tokens) || tokens[p.pos].kind != "integer" {
				return plan, albumListStoragePending("integer literal")
			}
			number := tokens[p.pos].text
			p.pos++
			for _, c := range number {
				if c < '0' || c > '9' {
					return plan, albumListStoragePending("integer literal")
				}
			}
			number = strings.TrimLeft(number, "0")
			if number == "" {
				number = "0"
			}
			if len(number) > 38 {
				return plan, albumListStoragePending("SQL decimal precision")
			}
			terms = append(terms, "`"+name+"`=CAST(? AS DECIMAL(38,0))")
			plan.args = append(plan.args, sign+number)
		}
		if !p.take("and") {
			break
		}
	}
	if p.pos != len(tokens) {
		return plan, albumListStoragePending("complete WHERE")
	}
	if len(terms) > 0 {
		plan.clause = " WHERE " + strings.Join(terms, " AND ")
	}
	return plan, nil
}

func albumListTitleMatches(ctx context.Context, cell sql.NullString, patterns []sql80resources.SQLText, like favoritesLike) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if len(patterns) == 0 {
		return true, nil
	}
	if like == nil {
		return false, albumListStoragePending("LIKE resource")
	}
	value := sql80resources.SQLText{Null: !cell.Valid}
	if cell.Valid {
		if !utf8.ValidString(cell.String) {
			return false, albumListStoragePending("title UTF8")
		}
		value.Units = legacy.TextFromString(cell.String)
		// Original wap_album.book_title is nvarchar(500), not favdetail's 255.
		if len(value.Units) > 500 {
			return false, albumListStoragePending("title NVARCHAR500 storage domain")
		}
	}
	matched := true
	for _, pattern := range patterns {
		truth, err := like(value, pattern)
		if err != nil {
			return false, fmt.Errorf("%w: LIKE: %w", auth.ErrWAPAlbumListPending, err)
		}
		if truth != sql80resources.SQLTrue && truth != sql80resources.SQLFalse && truth != sql80resources.SQLUnknown {
			return false, albumListStoragePending("LIKE truth")
		}
		matched = matched && truth == sql80resources.SQLTrue
	}
	return matched, nil
}

func albumListMatcher(plan albumListPredicate) (favoritesLike, error) {
	if len(plan.patterns) == 0 {
		return nil, nil
	}
	b, err := sql80resources.OriginalPatternBundle()
	if err != nil {
		return nil, fmt.Errorf("%w: LIKE resource: %w", auth.ErrWAPAlbumListPending, err)
	}
	return b.Like, nil
}

func (b *WAPAlbumListBLL) Count(ctx context.Context, where legacy.Text) (int32, error) {
	if b == nil || b.reader == nil || b.subjects {
		return 0, albumListStoragePending("Count BLL owner")
	}
	conn, ctx, cancel, err := b.reader.open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	plan, err := compileAlbumListPredicate(where)
	if err != nil {
		return 0, err
	}
	if len(plan.patterns) == 0 {
		var count int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_album`"+plan.clause, plan.args...).Scan(&count); err != nil {
			return 0, err
		}
		if count < 0 || count > math.MaxInt32 {
			return 0, legacy.ErrCLROverflow
		}
		return int32(count), nil
	}
	like, err := albumListMatcher(plan)
	if err != nil {
		return 0, err
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, "SELECT `book_title` FROM `wap_album`"+plan.clause, plan.args...)
	if err != nil {
		return 0, err
	}
	var count int32
	for _, row := range rows {
		cell, ok := row["book_title"]
		if !ok {
			return 0, albumListStoragePending("Count title column")
		}
		matched, err := albumListTitleMatches(ctx, cell, plan.patterns, like)
		if err != nil {
			return 0, err
		}
		if matched {
			if count == math.MaxInt32 {
				return 0, legacy.ErrCLROverflow
			}
			count++
		}
	}
	return count, nil
}

type albumListPlan struct {
	query       string
	args        []any
	predicate   albumListPredicate
	first, last int32
}

func planAlbumList(q auth.WAPMyAlbumQuery) (albumListPlan, error) {
	var plan albumListPlan
	var numbers [3]int32
	for i, v := range []int64{q.TotalCount, q.PageSize, q.PageIndex} {
		if v < math.MinInt32 || v > math.MaxInt32 {
			return plan, legacy.ErrCLROverflow
		}
		numbers[i] = int32(v)
	}
	if q.Fields.String() != "*" || q.OrderField.String() != "id" || q.OrderType != 1 {
		return plan, albumListStoragePending("AlbumList procedure arguments")
	}
	where, err := favoritesProcedureWhere(q.Where)
	if err != nil {
		return plan, albumListStoragePending("procedure CP936 WHERE")
	}
	plan.first, plan.last, err = bbsListPageWindow(numbers[0], numbers[1], numbers[2])
	if err != nil {
		return plan, err
	}
	plan.predicate, err = compileAlbumListPredicate(where)
	if err != nil {
		return plan, err
	}
	plan.args = plan.predicate.args
	if len(plan.predicate.patterns) > 0 {
		plan.query = "SELECT * FROM `wap_album_view`" + plan.predicate.clause + " ORDER BY `id` DESC,`HangBiaoShi` ASC"
		if plan.first == 0 || plan.last == 0 {
			plan.query += " LIMIT 0"
		}
	} else {
		plan.query = "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap_album_view`" + plan.predicate.clause + " ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT ?) AS album_first ORDER BY `id` ASC,`HangBiaoShi` DESC LIMIT ?) AS album_last ORDER BY `id` DESC,`HangBiaoShi` ASC"
		plan.args = append(plan.args, plan.first, plan.last)
	}
	return plan, nil
}

func filterAlbumListPage(ctx context.Context, rows []referenceUserInfoRow, plan albumListPlan, like favoritesLike) ([]referenceUserInfoRow, error) {
	if plan.first == 0 || plan.last == 0 {
		return nil, nil
	}
	var selected []referenceUserInfoRow
	for _, row := range rows {
		if len(selected) == int(plan.first) {
			break
		}
		cell, ok := row["book_title"]
		if !ok {
			return nil, albumListStoragePending("List title column")
		}
		matched, err := albumListTitleMatches(ctx, cell, plan.predicate.patterns, like)
		if err != nil {
			return nil, err
		}
		if matched {
			selected = append(selected, row)
		}
	}
	if len(selected) > int(plan.last) {
		selected = selected[len(selected)-int(plan.last):]
	}
	return selected, nil
}

func (b *WAPAlbumListBLL) List(ctx context.Context, q auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumPhoto, error) {
	if b == nil || b.reader == nil || b.subjects || b.reference != q.ReferenceTemplate {
		return nil, albumListStoragePending("List BLL owner/profile")
	}
	conn, ctx, cancel, err := b.reader.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	plan, err := planAlbumList(q)
	if err != nil {
		return nil, err
	}
	like, err := albumListMatcher(plan.predicate)
	if err != nil {
		return nil, err
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, plan.query, plan.args...)
	if err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	if len(plan.predicate.patterns) > 0 {
		rows, err = filterAlbumListPage(ctx, rows, plan, like)
		if err != nil {
			return nil, err
		}
	}
	var result []*auth.WAPMyAlbumPhoto
	for _, row := range rows {
		p, err := mapMyAlbumPhoto(row, b.reference)
		if err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, nil
}

func (b *WAPAlbumListBLL) Subject(ctx context.Context, id int64) (*auth.WAPAlbumListSubject, error) {
	if b == nil || b.reader == nil || !b.subjects {
		return nil, albumListStoragePending("Subject BLL owner")
	}
	conn, ctx, cancel, err := b.reader.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := readReferenceUserInfoRows(ctx, conn, "SELECT `id`,`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`ischeck`,`HangBiaoShi` FROM `wap_albumSubject` WHERE `id`=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return mapAlbumListSubject(rows[0])
}

func mapAlbumListSubject(row referenceUserInfoRow) (*auth.WAPAlbumListSubject, error) {
	s := &auth.WAPAlbumListSubject{}
	for _, field := range []struct {
		name string
		out  *int64
	}{{"id", &s.ID}, {"siteid", &s.SiteID}, {"userid", &s.UserID}} {
		v, err := myAlbumRowInt(row, field.name, true)
		if err != nil {
			return nil, err
		}
		*field.out = v
	}
	var err error
	s.Name, err = row.text("subjectname")
	if err != nil {
		return nil, err
	}
	for _, field := range []struct {
		name string
		out  *int64
	}{{"subjectlognum", &s.SubjectLogNum}, {"ordernum", &s.OrderNum}, {"ischeck", &s.IsCheck}, {"hangbiaoshi", &s.HangBiaoShi}} {
		v, err := myAlbumRowInt(row, field.name, true)
		if err != nil {
			return nil, err
		}
		*field.out = v
	}
	return s, nil
}
