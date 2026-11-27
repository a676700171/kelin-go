package repository

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

type WAPAlbumBookListBLL struct {
	reader    *WAPReferenceUserInfoBLL
	reference bool
}

func publicAlbumPending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPAlbumBookListPending, stage)
}

func (r *WAPBLLRuntime) NewAlbumBookListBLL(instance legacy.Text, reference bool) (*WAPAlbumBookListBLL, error) {
	if r == nil || r.Resolve == nil {
		return nil, publicAlbumPending("saved provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPAlbumBookListBLL{reader: &WAPReferenceUserInfoBLL{connection: c}, reference: reference}, nil
}

type publicAlbumLike struct {
	column  string
	pattern sql80resources.SQLText
}
type publicAlbumPredicate struct {
	clause    string
	args      []any
	patterns  []publicAlbumLike
	dateClock bool
}

// Public album predicates must not widen the personal AlbumList's domain.
// Only typed parameters reach MySQL; LIKE stays in the original SQL80 matcher.
func compilePublicAlbumPredicate(where legacy.Text) (publicAlbumPredicate, error) {
	var plan publicAlbumPredicate
	if where == nil {
		return plan, publicAlbumPending("null WHERE")
	}
	tokens, literals, err := bbsListTokens(where)
	if err != nil || len(tokens) == 0 {
		return plan, publicAlbumPending("WHERE tokens")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	var terms []string
	for {
		if p.take("(") {
			term, err := p.searchDaysAtom()
			if err != nil {
				return plan, fmt.Errorf("%w: %w", publicAlbumPending("days"), err)
			}
			if !p.take(")") {
				return plan, publicAlbumPending("days close")
			}
			terms = append(terms, "("+term+")")
		} else {
			name := p.ident()
			switch name {
			case "book_title", "book_author":
				if !p.take("like") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
					return plan, publicAlbumPending("LIKE literal")
				}
				i, err := strconv.Atoi(tokens[p.pos].text)
				if err != nil || i < 0 || i >= len(literals) {
					return plan, publicAlbumPending("LIKE literal index")
				}
				p.pos++
				value, err := legacy.SQLVarCharCP936(literals[i])
				if err != nil {
					return plan, err
				}
				plan.patterns = append(plan.patterns, publicAlbumLike{name, sql80resources.SQLText{Units: value}})
			case "userid", "ischeck", "ishidden", "book_classid":
				if p.take("=") {
					value, err := p.value()
					if err != nil {
						return plan, fmt.Errorf("%w: %w", publicAlbumPending("numeric literal"), err)
					}
					terms = append(terms, "`"+name+"`="+value)
				} else {
					if name != "book_classid" || !p.take("in") || !p.take("(") || !p.take("select") || p.ident() != "classid" || !p.take("from") || p.ident() != "class" || !p.take("where") || p.ident() != "childid" || !p.take("=") {
						return plan, publicAlbumPending("child column query")
					}
					parent, err := p.value()
					if err != nil {
						return plan, fmt.Errorf("%w: %w", publicAlbumPending("child parent"), err)
					}
					if !p.take("union") || !p.take("select") {
						return plan, publicAlbumPending("child UNION")
					}
					var own string
					if p.pos < len(tokens) && tokens[p.pos].kind == "string" {
						i, err := strconv.Atoi(tokens[p.pos].text)
						if err != nil || i < 0 || i >= len(literals) {
							return plan, publicAlbumPending("UNION literal index")
						}
						p.pos++
						value, err := legacy.SQLVarCharCP936(literals[i])
						if err != nil {
							return plan, err
						}
						n, err := legacy.CoerceSQLBigInt(value)
						if err != nil || n == nil {
							return plan, publicAlbumPending("UNION bigint conversion")
						}
						p.args = append(p.args, strconv.FormatInt(*n, 10))
						own = "CAST(? AS DECIMAL(38,0))"
					} else {
						own, err = p.value()
						if err != nil {
							return plan, fmt.Errorf("%w: %w", publicAlbumPending("UNION numeric"), err)
						}
					}
					if !p.take(")") {
						return plan, publicAlbumPending("child UNION close")
					}
					terms = append(terms, "`book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`="+parent+" UNION SELECT "+own+")")
				}
			default:
				return plan, publicAlbumPending("public predicate column")
			}
		}
		if !p.take("and") {
			break
		}
	}
	if p.pos != len(tokens) {
		return plan, publicAlbumPending("complete WHERE")
	}
	plan.args, plan.dateClock = p.args, p.dateClock
	if len(terms) > 0 {
		plan.clause = " WHERE " + strings.Join(terms, " AND ")
	}
	return plan, nil
}

func publicAlbumMatcher(p publicAlbumPredicate) (favoritesLike, error) {
	if len(p.patterns) == 0 {
		return nil, nil
	}
	b, err := sql80resources.OriginalPatternBundle()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", publicAlbumPending("LIKE resource"), err)
	}
	return b.Like, nil
}

func publicAlbumMatches(ctx context.Context, row referenceUserInfoRow, patterns []publicAlbumLike, like favoritesLike) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	matched := true
	for _, term := range patterns {
		if like == nil {
			return false, publicAlbumPending("LIKE callback")
		}
		cell, ok := row[term.column]
		if !ok {
			return false, publicAlbumPending("LIKE column")
		}
		value := sql80resources.SQLText{Null: !cell.Valid}
		if cell.Valid {
			if !utf8.ValidString(cell.String) {
				return false, publicAlbumPending("LIKE UTF8")
			}
			value.Units = legacy.TextFromString(cell.String)
			width := 500
			if term.column == "book_author" {
				width = 50
			}
			if len(value.Units) > width {
				return false, publicAlbumPending("original LIKE column width")
			}
		}
		truth, err := like(value, term.pattern)
		if err != nil {
			return false, fmt.Errorf("%w: %w", publicAlbumPending("LIKE"), err)
		}
		if truth != sql80resources.SQLTrue && truth != sql80resources.SQLFalse && truth != sql80resources.SQLUnknown {
			return false, publicAlbumPending("LIKE truth")
		}
		matched = matched && truth == sql80resources.SQLTrue
	}
	return matched, nil
}

func (b *WAPAlbumBookListBLL) Count(ctx context.Context, where legacy.Text) (int32, error) {
	if b == nil || b.reader == nil {
		return 0, publicAlbumPending("Count owner")
	}
	conn, ctx, cancel, err := b.reader.open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	p, err := compilePublicAlbumPredicate(where)
	if err != nil {
		return 0, err
	}
	if p.dateClock {
		if err := requireBBSSearchDaysClock(ctx, conn); err != nil {
			return 0, err
		}
	}
	if len(p.patterns) == 0 {
		var count int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_album`"+p.clause, p.args...).Scan(&count); err != nil {
			return 0, err
		}
		if count < 0 || count > math.MaxInt32 {
			return 0, legacy.ErrCLROverflow
		}
		return int32(count), nil
	}
	like, err := publicAlbumMatcher(p)
	if err != nil {
		return 0, err
	}
	var columns []string
	for _, v := range p.patterns {
		column := "`" + v.column + "`"
		found := false
		for _, c := range columns {
			found = found || column == c
		}
		if !found {
			columns = append(columns, column)
		}
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, "SELECT "+strings.Join(columns, ",")+" FROM `wap_album`"+p.clause, p.args...)
	if err != nil {
		return 0, err
	}
	var count int32
	for _, row := range rows {
		ok, err := publicAlbumMatches(ctx, row, p.patterns, like)
		if err != nil {
			return 0, err
		}
		if ok {
			if count == math.MaxInt32 {
				return 0, legacy.ErrCLROverflow
			}
			count++
		}
	}
	return count, nil
}

type publicAlbumListPlan struct {
	query       string
	args        []any
	predicate   publicAlbumPredicate
	first, last int32
}

func planPublicAlbumList(q auth.WAPMyAlbumQuery) (publicAlbumListPlan, error) {
	var p publicAlbumListPlan
	var nums [3]int32
	for i, v := range []int64{q.TotalCount, q.PageSize, q.PageIndex} {
		if v < math.MinInt32 || v > math.MaxInt32 {
			return p, legacy.ErrCLROverflow
		}
		nums[i] = int32(v)
	}
	if q.Fields.String() != "*" || (q.OrderField.String() != "id" && q.OrderField.String() != "book_click") || q.OrderType != 1 {
		return p, publicAlbumPending("procedure arguments")
	}
	where, err := favoritesProcedureWhere(q.Where)
	if err != nil {
		return p, err
	}
	p.first, p.last, err = bbsListPageWindow(nums[0], nums[1], nums[2])
	if err != nil {
		return p, err
	}
	p.predicate, err = compilePublicAlbumPredicate(where)
	if err != nil {
		return p, err
	}
	p.args = append([]any{}, p.predicate.args...)
	order := "`" + q.OrderField.String() + "`"
	forward, reverse := order+" DESC,`HangBiaoShi` ASC", order+" ASC,`HangBiaoShi` DESC"
	if len(p.predicate.patterns) > 0 {
		p.query = "SELECT * FROM `wap_album_view`" + p.predicate.clause + " ORDER BY " + forward
		if p.first == 0 || p.last == 0 {
			p.query += " LIMIT 0"
		}
	} else {
		p.query = "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap_album_view`" + p.predicate.clause + " ORDER BY " + forward + " LIMIT ?) AS album_first ORDER BY " + reverse + " LIMIT ?) AS album_last ORDER BY " + forward
		p.args = append(p.args, p.first, p.last)
	}
	return p, nil
}

func filterPublicAlbumPage(ctx context.Context, rows []referenceUserInfoRow, p publicAlbumListPlan, like favoritesLike) ([]referenceUserInfoRow, error) {
	if p.first == 0 || p.last == 0 {
		return nil, nil
	}
	var selected []referenceUserInfoRow
	for _, row := range rows {
		if len(selected) == int(p.first) {
			break
		}
		ok, err := publicAlbumMatches(ctx, row, p.predicate.patterns, like)
		if err != nil {
			return nil, err
		}
		if ok {
			selected = append(selected, row)
		}
	}
	if len(selected) > int(p.last) {
		selected = selected[len(selected)-int(p.last):]
	}
	return selected, nil
}

func (b *WAPAlbumBookListBLL) List(ctx context.Context, q auth.WAPMyAlbumQuery) ([]*auth.WAPAlbumBook, error) {
	if b == nil || b.reader == nil || b.reference != q.ReferenceTemplate {
		return nil, publicAlbumPending("List owner/profile")
	}
	conn, ctx, cancel, err := b.reader.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	p, err := planPublicAlbumList(q)
	if err != nil {
		return nil, err
	}
	if p.predicate.dateClock {
		if err := requireBBSSearchDaysClock(ctx, conn); err != nil {
			return nil, err
		}
	}
	like, err := publicAlbumMatcher(p.predicate)
	if err != nil {
		return nil, err
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, p.query, p.args...)
	if err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	if len(p.predicate.patterns) > 0 {
		rows, err = filterPublicAlbumPage(ctx, rows, p, like)
		if err != nil {
			return nil, err
		}
	}
	var result []*auth.WAPAlbumBook
	for _, row := range rows {
		photo, err := mapMyAlbumPhoto(row, b.reference)
		if err != nil {
			return nil, err
		}
		result = append(result, &auth.WAPAlbumBook{ID: photo.ID, UserID: photo.UserID, ClassID: photo.ClassID, ClassName: photo.ClassName,
			Title: photo.Title, Author: photo.Author, Image: photo.Image, File: photo.File, IsCheck: photo.IsCheck, IsHidden: photo.IsHidden, Clicks: photo.Clicks, Date: photo.Date, SmallType: photo.SmallType})
	}
	return result, nil
}
