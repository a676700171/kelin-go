package repository

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only the existing, narrow SQL80 compilers produce these queries. Replace
// their fixed table identifiers, not caller input, with the proven schema.
func (r NativeMemberAlbumRepository) qualifyAlbumQuery(query string) (string, error) {
	for _, name := range []string{"wap_album_view", "wap_albumSubject", "wap_albumre", "wap_album", "class"} {
		table, err := r.table(name)
		if err != nil {
			return "", err
		}
		query = strings.ReplaceAll(query, "`"+name+"`", table)
	}
	return query, nil
}

func nativeAlbumLatestListRows(rows []referenceUserInfoRow) ([]*auth.WAPAlbumBook, error) {
	var result []*auth.WAPAlbumBook
	for _, row := range rows {
		photo, err := mapMyAlbumPhoto(row, true)
		if err != nil {
			return nil, err
		}
		// Latest GetListVo does not assign Replies, MakerID, Ext, Size,
		// Content or HangBiaoShi. Keep their actual model defaults.
		result = append(result, &auth.WAPAlbumBook{
			ID: photo.ID, UserID: photo.UserID, ClassID: photo.ClassID,
			ClassName: photo.ClassName, Title: photo.Title, Author: photo.Author,
			Image: photo.Image, File: photo.File, IsCheck: photo.IsCheck,
			IsHidden: photo.IsHidden, Clicks: photo.Clicks, Date: photo.Date,
			SmallType: photo.SmallType,
		})
	}
	return result, nil
}

func (r NativeMemberAlbumRepository) ListAlbumPhotos(ctx context.Context, scope auth.NativeAlbumScope, q auth.WAPMyAlbumQuery, public bool) (out []*auth.WAPAlbumBook, err error) {
	if !nativeAlbumReadScope(scope) {
		return nil, auth.ErrNativeMemberAlbum
	}
	tables := []string{"wap_album", "wap_album_view"}
	if public {
		tables = append(tables, "class")
	}
	c, ctx, close, err := r.open(ctx, false, tables...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	if public {
		plan, e := planPublicAlbumList(q)
		if e != nil {
			return nil, e
		}
		if plan.predicate.dateClock {
			if e := requireBBSSearchDaysClock(ctx, c); e != nil {
				return nil, e
			}
		}
		matcher, e := publicAlbumMatcher(plan.predicate)
		if e != nil {
			return nil, e
		}
		query, e := r.qualifyAlbumQuery(plan.query)
		if e != nil {
			return nil, e
		}
		rows, e := readNativeAlbumViewRows(ctx, c, query, plan.args...)
		if e != nil {
			return nil, e
		}
		if len(plan.predicate.patterns) > 0 {
			rows, e = filterPublicAlbumPage(ctx, rows, plan, matcher)
			if e != nil {
				return nil, e
			}
		}
		return nativeAlbumLatestListRows(rows)
	}
	plan, e := planAlbumList(q)
	if e != nil {
		return nil, e
	}
	matcher, e := albumListMatcher(plan.predicate)
	if e != nil {
		return nil, e
	}
	query, e := r.qualifyAlbumQuery(plan.query)
	if e != nil {
		return nil, e
	}
	rows, e := readNativeAlbumViewRows(ctx, c, query, plan.args...)
	if e != nil {
		return nil, e
	}
	if len(plan.predicate.patterns) > 0 {
		rows, e = filterAlbumListPage(ctx, rows, plan, matcher)
		if e != nil {
			return nil, e
		}
	}
	return nativeAlbumLatestListRows(rows)
}

func (r NativeMemberAlbumRepository) CountAlbumPhotos(ctx context.Context, scope auth.NativeAlbumScope, where legacy.Text, public bool) (count int64, err error) {
	if !nativeAlbumReadScope(scope) {
		return 0, auth.ErrNativeMemberAlbum
	}
	tables := []string{"wap_album"}
	if public {
		tables = append(tables, "class")
	}
	c, ctx, close, err := r.open(ctx, false, tables...)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_album")
	if public {
		plan, e := compilePublicAlbumPredicate(where)
		if e != nil {
			return 0, e
		}
		if plan.dateClock {
			if e := requireBBSSearchDaysClock(ctx, c); e != nil {
				return 0, e
			}
		}
		query, e := r.qualifyAlbumQuery("SELECT COUNT(*) FROM `wap_album`" + plan.clause)
		if e != nil {
			return 0, e
		}
		if len(plan.patterns) == 0 {
			if e := c.QueryRowContext(ctx, query, plan.args...).Scan(&count); e != nil {
				return 0, e
			}
		} else {
			matcher, e := publicAlbumMatcher(plan)
			if e != nil {
				return 0, e
			}
			query, e := r.qualifyAlbumQuery("SELECT `book_title`,`book_author` FROM `wap_album`" + plan.clause)
			if e != nil {
				return 0, e
			}
			rows, e := readReferenceUserInfoRows(ctx, c, query, plan.args...)
			if e != nil {
				return 0, e
			}
			for _, row := range rows {
				matched, e := publicAlbumMatches(ctx, row, plan.patterns, matcher)
				if e != nil {
					return 0, e
				}
				if matched {
					count++
				}
			}
		}
	} else {
		plan, e := compileAlbumListPredicate(where)
		if e != nil {
			return 0, e
		}
		if len(plan.patterns) == 0 {
			if e := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+plan.clause, plan.args...).Scan(&count); e != nil {
				return 0, e
			}
		} else {
			matcher, e := albumListMatcher(plan)
			if e != nil {
				return 0, e
			}
			rows, e := readReferenceUserInfoRows(ctx, c, "SELECT `book_title` FROM "+table+plan.clause, plan.args...)
			if e != nil {
				return 0, e
			}
			for _, row := range rows {
				cell, ok := row["book_title"]
				if !ok {
					return 0, auth.ErrNativeMemberAlbum
				}
				matched, e := albumListTitleMatches(ctx, cell, plan.patterns, matcher)
				if e != nil {
					return 0, e
				}
				if matched {
					count++
				}
			}
		}
	}
	if count < 0 || count > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return count, nil
}

func (r NativeMemberAlbumRepository) ListAlbumReplies(ctx context.Context, scope auth.NativeAlbumScope, q auth.WAPMyAlbumQuery) (out []*auth.WAPAlbumReply, err error) {
	if !nativeAlbumReadScope(scope) {
		return nil, auth.ErrNativeMemberAlbum
	}
	plan, err := planAlbumReplies(q)
	if err != nil {
		return nil, err
	}
	if plan.siteKey != strconv.FormatInt(scope.SiteID, 10) {
		return nil, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "wap_albumre")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	query, e := r.qualifyAlbumQuery(plan.query)
	if e != nil {
		return nil, e
	}
	rows, e := readReferenceUserInfoRows(ctx, c, query, plan.args...)
	if e != nil {
		return nil, e
	}
	var selected []referenceUserInfoRow
	for _, row := range rows {
		if len(selected) == int(plan.first) {
			break
		}
		cell, ok := row["devid"]
		if !ok {
			return nil, auth.ErrNativeMemberAlbum
		}
		if !cell.Valid {
			continue
		}
		key, e := bbsHasReplyKey(legacy.TextFromString(cell.String))
		if e != nil {
			return nil, e
		}
		if key == plan.siteKey {
			selected = append(selected, row)
		}
	}
	if len(selected) > int(plan.last) {
		selected = selected[len(selected)-int(plan.last):]
	}
	for _, row := range selected {
		reply, e := mapAlbumReplyProfile(row, true)
		if e != nil {
			return nil, e
		}
		out = append(out, reply)
	}
	return out, nil
}

func (r NativeMemberAlbumRepository) CountAlbumReplies(ctx context.Context, scope auth.NativeAlbumScope, where legacy.Text) (count int64, err error) {
	if !nativeAlbumReadScope(scope) {
		return 0, auth.ErrNativeMemberAlbum
	}
	plan, err := planAlbumReplyPredicate(where)
	if err != nil {
		return 0, err
	}
	if plan.siteKey != strconv.FormatInt(scope.SiteID, 10) {
		return 0, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "wap_albumre")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	query, e := r.qualifyAlbumQuery(plan.query)
	if e != nil {
		return 0, e
	}
	rows, e := readReferenceUserInfoRows(ctx, c, query, plan.args...)
	if e != nil {
		return 0, e
	}
	for _, row := range rows {
		cell, ok := row["devid"]
		if !ok {
			return 0, auth.ErrNativeMemberAlbum
		}
		if !cell.Valid {
			continue
		}
		key, e := bbsHasReplyKey(legacy.TextFromString(cell.String))
		if e != nil {
			return 0, e
		}
		if key == plan.siteKey {
			count++
		}
	}
	if count > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return count, nil
}

func (r NativeMemberAlbumRepository) ReadAlbumPreviousNext(ctx context.Context, scope auth.NativeAlbumScope, id int64) (out []*auth.WAPAlbumBook, err error) {
	if !nativeAlbumReadScope(scope) {
		return nil, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "wap_album")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_album")
	for _, order := range []struct{ sign, direction string }{{"<", "DESC"}, {">", "ASC"}} {
		rows, e := readReferenceUserInfoRows(ctx, c,
			"SELECT `id`,`userid`,`book_classid`,`book_title` FROM "+table+
				" WHERE `ishidden`=0 AND `ischeck`=0 AND `userid`=? AND `book_classid`=? AND `id`"+order.sign+"? ORDER BY `id` "+order.direction+" LIMIT 1", scope.SiteID, scope.ClassID, id)
		if e != nil {
			return nil, e
		}
		if len(rows) == 0 {
			out = append(out, nil)
			continue
		}
		book := &auth.WAPAlbumBook{}
		for _, field := range []struct {
			name  string
			value *int64
		}{{"id", &book.ID}, {"userid", &book.UserID}, {"book_classid", &book.ClassID}} {
			*field.value, e = myAlbumRowInt(rows[0], field.name, false)
			if e != nil {
				return nil, e
			}
		}
		book.Title, e = rows[0].text("book_title")
		if e != nil {
			return nil, e
		}
		out = append(out, book)
	}
	return out, nil
}

func (r NativeMemberAlbumRepository) ReadAlbumClassOptions(ctx context.Context, scope auth.NativeAlbumScope) (out []*auth.ClassInfo, err error) {
	if !nativeAlbumReadScope(scope) || r.ClassViewName != "ClassSystypeView" && r.ClassViewName != "classsystypeview" {
		return nil, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "class", r.ClassViewName)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table(r.ClassViewName)
	rows, e := readReferenceUserInfoRows(ctx, c, "SELECT `classid`,`classname`,`typeid`,`typename`,`typepath`,`rank`,`total` FROM "+table+" WHERE `userid`=? AND `typepath`=? ORDER BY `rank` ASC", scope.SiteID, "album/index.aspx")
	if e != nil {
		return nil, e
	}
	for _, row := range rows {
		class := &auth.ClassInfo{}
		for _, field := range []struct {
			name  string
			value *int64
		}{{"classid", &class.ClassID}, {"typeid", &class.TypeID}, {"rank", &class.Rank}, {"total", &class.Total}} {
			*field.value, e = myAlbumRowInt(row, field.name, false)
			if e != nil {
				return nil, e
			}
		}
		for _, field := range []struct {
			name  string
			value *string
		}{{"classname", &class.Name}, {"typename", &class.TypeName}, {"typepath", &class.TypePath}} {
			text, e := row.text(field.name)
			if e != nil {
				return nil, e
			}
			*field.value = text.String()
		}
		class.Name = strings.NewReplacer("[", "\uff3b", "]", "\uff3d").Replace(class.Name)
		out = append(out, class)
	}
	return out, nil
}

func (r NativeMemberAlbumRepository) ReadAlbumAds(ctx context.Context, scope auth.NativeAlbumScope) (out *auth.WAPAdShowModel, err error) {
	if !nativeAlbumReadScope(scope) {
		return nil, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "sys_ad_show")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("sys_ad_show")
	fields := strings.Split(wapAdShowColumns, ",")
	// Latest DAL appends ORDER BY id DESC. SQL80's CI_AS type comparator is
	// applied before taking the first row, never MySQL binary LIKE/equality.
	rows, e := nativeCommonRead(ctx, c, "SELECT "+nativeAlbumProjection(fields)+" FROM "+table+" WHERE `siteid`=? ORDER BY `id` DESC", scope.SiteID)
	if e != nil {
		return nil, e
	}
	var result []*auth.WAPCounterRow
	for _, row := range rows {
		if !slices.Equal(row.columns, fields) || len(row.values) != len(fields) {
			return nil, auth.ErrNativeMemberAlbum
		}
		if !row.values[2].Valid {
			continue
		}
		key, e := adShowTypeKey(row.values[2].String)
		if e != nil {
			return nil, e
		}
		if key != "album" {
			continue
		}
		selected := &auth.WAPCounterRow{Cells: make(map[string]any, len(fields))}
		for i, name := range fields {
			cell, e := adShowCell(name, row.values[i])
			if e != nil {
				return nil, e
			}
			selected.Cells[name] = cell
		}
		result = append(result, selected)
		break
	}
	return auth.MapWAPAdShowDatasetWithOptions(auth.NewWAPCounterDataset(result), auth.WAPAdShowDatasetOptions{Formatting: auth.WAPCounterFormattingZhCN()})
}

func (r NativeMemberAlbumRepository) ReadAlbumReplyElapsed(ctx context.Context, scope auth.NativeAlbumScope, ip string) (value int64, err error) {
	if !auth.NativeAlbumScopeValid(scope) || len(ip) > 30 {
		return 0, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "fcount")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("fcount")
	query := "SELECT TIMESTAMPDIFF(SECOND,DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:%s'),DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s')) AS `n` FROM " + table + " WHERE `fip`=? AND `fuserid`=? AND `userid`=?"
	rows, e := nativeCommonRead(ctx, c, query, ip, scope.SiteID, scope.ActorID)
	if e != nil {
		return 0, e
	}
	if len(rows) > 1 {
		return 0, auth.ErrNativeMemberAlbum
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if !slices.Equal(rows[0].columns, []string{"n"}) || len(rows[0].values) != 1 || !rows[0].values[0].Valid {
		return 0, auth.ErrNativeMemberAlbum
	}
	value, e = strconv.ParseInt(rows[0].values[0].String, 10, 64)
	if e != nil {
		return 0, e
	}
	if value < math.MinInt32 || value > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return value, nil
}
