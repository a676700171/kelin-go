package repository

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const albumBookColumns = "`id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_ext`,`book_size`,`book_img`,`book_file`,`book_content`,`book_re`,`book_click`,`book_date`,`ischeck`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`"

type WAPAlbumBookViewBLL struct {
	connection         *WAPBLLConnection
	replies, reference bool
}

func albumBookPending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPAlbumBookViewPending, stage)
}

func (r *WAPBLLRuntime) NewAlbumBookViewBLL(instance legacy.Text, replies, reference bool) (*WAPAlbumBookViewBLL, error) {
	if r == nil || r.Resolve == nil {
		return nil, albumBookPending("saved provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPAlbumBookViewBLL{connection: c, replies: replies, reference: reference}, nil
}

func (b *WAPAlbumBookViewBLL) Book(ctx context.Context, id int64) (*auth.WAPAlbumBook, error) {
	if b == nil || b.replies {
		return nil, albumBookPending("photo owner")
	}
	rows, err := b.connection.referenceUserInfoQuery(ctx, "SELECT "+albumBookColumns+" FROM `wap_album` WHERE `id`=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return mapAlbumBook(rows[0])
}

func mapAlbumBook(row referenceUserInfoRow) (*auth.WAPAlbumBook, error) {
	p := &auth.WAPAlbumBook{}
	for _, field := range []struct {
		name string
		n    *int64
		s    *legacy.Text
		date bool
	}{
		{"id", &p.ID, nil, false}, {"userid", &p.UserID, nil, false}, {"book_classid", &p.ClassID, nil, false},
		{"book_title", nil, &p.Title, false}, {"book_author", nil, &p.Author, false}, {"book_ext", nil, &p.Ext, false},
		{"book_size", nil, &p.Size, false}, {"book_img", nil, &p.Image, false}, {"book_file", nil, &p.File, false},
		{"book_content", nil, &p.Content, false}, {"book_re", &p.Replies, nil, false}, {"book_click", &p.Clicks, nil, false},
		{"book_date", nil, nil, true}, {"ischeck", &p.IsCheck, nil, false}, {"ishidden", &p.IsHidden, nil, false},
		{"smalltype", &p.SmallType, nil, false}, {"makerid", &p.MakerID, nil, false}, {"HangBiaoShi", &p.HangBiaoShi, nil, false},
	} {
		value, err := row.text(field.name)
		if err != nil {
			return nil, err
		}
		switch {
		case field.s != nil:
			*field.s = value
		case field.n != nil:
			if len(value) != 0 {
				*field.n, err = legacy.ParseCLRInt64ZhCN(value)
			}
		case field.date:
			if len(value) != 0 {
				p.Date, err = referenceUserInfoDate(value)
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (b *WAPAlbumBookViewBLL) Click(ctx context.Context, site, id, kind legacy.Text) error {
	if b == nil || b.replies {
		return albumBookPending("click owner")
	}
	if kind.String() != "0" {
		return albumBookPending("only original click call")
	}
	siteID, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return err
	}
	bookID, err := legacy.ParseCLRInt64ZhCN(id)
	if err != nil {
		return err
	}
	return b.connection.referenceUserInfoExecute(ctx, "UPDATE `wap_album` SET `book_click`=`book_click`+1 WHERE `userid`=? AND `id`=?", siteID, bookID)
}

// Each neighbour is a separate ExecuteDataset. Parse again before the second
// Open; do not merge both queries or apply owner filters absent from the DAL.
func (b *WAPAlbumBookViewBLL) PreNext(ctx context.Context, start, site, class, id, order legacy.Text, rewrite func() (legacy.Text, error)) (*legacy.Text, error) {
	if b == nil || b.replies {
		return nil, albumBookPending("navigation owner")
	}
	x := legacy.TextFromString
	out := x("")
	for side := 0; side < 2; side++ {
		args := make([]any, 3)
		for i, v := range []legacy.Text{site, class, id} {
			n, err := legacy.ParseCLRInt64ZhCN(v)
			if err != nil {
				return nil, err
			}
			args[i] = n
		}
		op, sort := "<", "DESC"
		if side == 1 {
			op, sort = ">", "ASC"
		}
		rows, err := b.connection.referenceUserInfoQuery(ctx, "SELECT `id`,`userid`,`book_classid`,`book_title` FROM `wap_album` WHERE `ishidden`=0 AND `ischeck`=0 AND `userid`=? AND `book_classid`=? AND `id`"+op+"? ORDER BY `id` "+sort+" LIMIT 1", args...)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			continue
		}
		rewriteEnabled := false
		if b.reference {
			if rewrite == nil {
				return nil, albumBookPending("navigation rewrite")
			}
			v, err := rewrite()
			if err != nil {
				return nil, err
			}
			rewriteEnabled = v.String() == "1"
		}
		n, err := rows[0].text("id")
		if err != nil {
			return nil, err
		}
		forward := (side == 0) == (order.String() == "desc")
		label := "&gt;&gt;"
		if !forward {
			label = "&lt;&lt;"
		}
		url := append(append(append(legacy.Text{}, start...), x("&amp;id=")...), n...)
		if b.reference {
			if rewriteEnabled {
				url = albumReplace(start, "[id]", n)
			}
			label = "<span id=\"nextgo\">&nbsp;</span> "
			if !forward {
				label = "<span id=\"nextpre\">&nbsp;</span> "
			}
		}
		title, err := rows[0].text("book_title")
		if err != nil {
			return nil, err
		}
		title = albumReplace(albumReplace(title, "[", x("\uff3b")), "]", x("\uff3d"))
		for _, v := range []legacy.Text{x("<a href=\""), url, x("\">"), x(label), title, x("</a><br/>")} {
			out = append(out, v...)
		}
	}
	if len(out) > 0 {
		out = append(append(x("[div=nexttitle]"), out...), x("[/div]")...)
	}
	return &out, nil
}

func albumReplace(source legacy.Text, old string, value legacy.Text) legacy.Text {
	// All replacements are ASCII tokens; preserve untouched UTF16 surrogates.
	needle := legacy.TextFromString(old)
	out := legacy.Text{}
	for i := 0; i < len(source); {
		if i+len(needle) <= len(source) && albumUnitsEqual(source[i:i+len(needle)], needle) {
			out = append(out, value...)
			i += len(needle)
		} else {
			out = append(out, source[i])
			i++
		}
	}
	return out
}
func albumUnitsEqual(a, b legacy.Text) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type albumReplyPlan struct {
	query       string
	args        []any
	siteKey     string
	first, last int32
}

func planAlbumReplies(q auth.WAPMyAlbumQuery) (albumReplyPlan, error) {
	var plan albumReplyPlan
	var n [3]int32
	for i, v := range []int64{q.TotalCount, q.PageSize, q.PageIndex} {
		if v < math.MinInt32 || v > math.MaxInt32 {
			return plan, legacy.ErrCLROverflow
		}
		n[i] = int32(v)
	}
	if q.Fields.String() != "*" || q.OrderField.String() != "id" || q.OrderType != 1 {
		return plan, albumBookPending("reply procedure arguments")
	}
	where, err := favoritesProcedureWhere(q.Where)
	if err != nil {
		return plan, err
	}
	plan.first, plan.last, err = bbsListPageWindow(n[0], n[1], n[2])
	if err != nil {
		return plan, err
	}
	predicate, err := planAlbumReplyPredicate(where)
	if err != nil {
		return plan, err
	}
	plan.siteKey, plan.query, plan.args = predicate.siteKey, predicate.query, predicate.args
	if plan.first == 0 || plan.last == 0 {
		plan.query += " AND 1=0"
	}
	plan.query += " ORDER BY `id` DESC,`HangBiaoShi` ASC"
	return plan, nil
}

// Count calls this before any stored-procedure varchar(1000) conversion.
func planAlbumReplyPredicate(where legacy.Text) (albumReplyPlan, error) {
	var plan albumReplyPlan
	tokens, literals, err := bbsListTokens(where)
	if err != nil {
		return plan, albumBookPending("reply WHERE")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if p.ident() != "devid" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
		return plan, albumBookPending("reply devid")
	}
	i, err := strconv.Atoi(tokens[p.pos].text)
	p.pos++
	if err != nil || i < 0 || i >= len(literals) {
		return plan, albumBookPending("reply devid literal")
	}
	v, err := legacy.SQLVarCharCP936(literals[i])
	if err != nil {
		return plan, err
	}
	plan.siteKey, err = bbsHasReplyKey(v)
	if err != nil {
		return plan, err
	}
	var terms []string
	for _, name := range []string{"ischeck", "bookid"} {
		if !p.take("and") || p.ident() != name || !p.take("=") {
			return plan, albumBookPending("reply numeric predicate")
		}
		value, err := p.value()
		if err != nil {
			return plan, err
		}
		terms = append(terms, "`"+name+"`="+value)
	}
	if p.pos != len(tokens) {
		return plan, albumBookPending("complete reply WHERE")
	}
	plan.query = "SELECT * FROM `wap_albumre` WHERE " + strings.Join(terms, " AND ")
	plan.args = p.args
	return plan, nil
}

func (b *WAPAlbumBookViewBLL) Replies(ctx context.Context, q auth.WAPMyAlbumQuery) ([]*auth.WAPAlbumReply, error) {
	return b.albumReplies(ctx, q, false)
}

func (b *WAPAlbumBookViewBLL) albumReplies(ctx context.Context, q auth.WAPMyAlbumQuery, longMapper bool) ([]*auth.WAPAlbumReply, error) {
	if b == nil || !b.replies || q.ReferenceTemplate != b.reference {
		return nil, albumBookPending("reply owner/profile")
	}
	reader := &WAPReferenceUserInfoBLL{connection: b.connection}
	conn, ctx, cancel, err := reader.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	plan, err := planAlbumReplies(q)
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
	var matches []referenceUserInfoRow
	for _, row := range rows {
		if len(matches) == int(plan.first) {
			break
		}
		cell, ok := row["devid"]
		if !ok {
			return nil, albumBookPending("reply devid column")
		}
		if !cell.Valid {
			continue
		}
		v, err := row.text("devid")
		if err != nil {
			return nil, err
		}
		key, err := bbsHasReplyKey(v)
		if err != nil {
			return nil, err
		}
		if key == plan.siteKey {
			matches = append(matches, row)
		}
	}
	if len(matches) > int(plan.last) {
		matches = matches[len(matches)-int(plan.last):]
	}
	var out []*auth.WAPAlbumReply
	for _, row := range matches {
		r, err := mapAlbumReplyProfile(row, longMapper)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func mapAlbumReply(row referenceUserInfoRow) (*auth.WAPAlbumReply, error) {
	return mapAlbumReplyProfile(row, false)
}

func mapAlbumReplyProfile(row referenceUserInfoRow, longMapper bool) (*auth.WAPAlbumReply, error) {
	r := &auth.WAPAlbumReply{}
	for _, f := range []struct {
		name string
		n    *int64
		s    *legacy.Text
	}{
		{"id", &r.ID, nil}, {"devid", nil, &r.DeviceID}, {"userid", &r.UserID, nil}, {"nickname", nil, &r.Nickname},
		{"classid", &r.ClassID, nil}, {"bookid", &r.BookID, nil}, {"content", nil, &r.Content}, {"redate", nil, nil},
	} {
		if f.name == "content" && longMapper {
			v, err := row.text("ischeck")
			if err != nil {
				return nil, err
			}
			r.IsCheck, err = legacy.ParseCLRInt64ZhCN(v)
			if err != nil {
				return nil, err
			}
		}
		v, err := row.text(f.name)
		if err != nil {
			return nil, err
		}
		if f.n != nil {
			*f.n, err = legacy.ParseCLRInt64ZhCN(v)
		} else if f.s != nil {
			*f.s = v
		} else {
			if len(v) == 0 {
				return nil, legacy.ErrCLRFormat
			}
			r.Date, err = referenceUserInfoDate(v)
		}
		if err != nil {
			return nil, err
		}
	}
	return r, nil
}
