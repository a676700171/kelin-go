package repository

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPMyAlbumBLL struct {
	reader    *WAPReferenceUserInfoBLL
	subjects  bool
	reference bool
}

func myAlbumStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPMyAlbumPending, stage)
}

func (r *WAPBLLRuntime) NewMyAlbumBLL(instance legacy.Text, subjects, reference bool) (*WAPMyAlbumBLL, error) {
	if r == nil || r.Resolve == nil {
		return nil, myAlbumStoragePending("provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	// Reuse connection ownership only, not UserInfo's public-photo predicate.
	return &WAPMyAlbumBLL{reader: &WAPReferenceUserInfoBLL{connection: c}, subjects: subjects, reference: reference}, nil
}

var myAlbumPhotoWhere = regexp.MustCompile(`^ userid=([+-]?[0-9]+) and makerid =([+-]?[0-9]+)$`)
var myAlbumSubjectWhere = regexp.MustCompile(`^ siteid = ([+-]?[0-9]+) and userid=([+-]?[0-9]+)$`)
var myAlbumReferencePhotoWhere = regexp.MustCompile(`^ userid=([+-]?[0-9]+) and ishidden=0 and makerid =([+-]?[0-9]+)$`)
var myAlbumReferenceSubjectWhere = regexp.MustCompile(`^ siteid = ([+-]?[0-9]+)  and userid=([+-]?[0-9]+)$`)

func myAlbumSQL(q auth.WAPMyAlbumQuery, subjects bool) (string, []any, error) {
	table, field, size, direction := "wap_album_view", "id", int64(5), int64(1)
	pattern, where := myAlbumPhotoWhere, "`userid`=? AND `makerid`=?"
	if subjects {
		table, field, size, direction = "wap_albumSubject", "ordernum", 100, 0
		pattern, where = myAlbumSubjectWhere, "`siteid`=? AND `userid`=?"
	}
	if q.ReferenceTemplate {
		if subjects {
			pattern = myAlbumReferenceSubjectWhere
		} else {
			pattern, where = myAlbumReferencePhotoWhere, "`userid`=? AND `ishidden`=0 AND `makerid`=?"
		}
	}
	if q.PageSize != size || q.PageIndex != 1 || q.TotalCount != 100 || q.OrderType != direction || q.Fields.String() != "*" || q.OrderField.String() != field {
		return "", nil, myAlbumStoragePending("non-MyAlbum stored-procedure arguments")
	}
	parts := pattern.FindStringSubmatch(q.Where.String())
	if len(parts) != 3 {
		return "", nil, myAlbumStoragePending("unqualified SQL predicate")
	}
	args := make([]any, 0, 4)
	for _, value := range parts[1:] {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return "", nil, myAlbumStoragePending("SQL numeric literal outside qualified BigInt")
		}
		args = append(args, n)
	}
	order, reverse := "DESC", "ASC"
	if subjects {
		order, reverse = "ASC", "DESC"
	}
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `" + table + "` WHERE " + where +
		" ORDER BY `" + field + "` " + order + ",`HangBiaoShi` ASC LIMIT ?) AS album_inner ORDER BY `" + field + "` " + reverse +
		",`HangBiaoShi` DESC LIMIT ?) AS album_outer ORDER BY `" + field + "` " + order + ",`HangBiaoShi` ASC"
	return query, append(args, size, size), nil
}

func (b *WAPMyAlbumBLL) rows(ctx context.Context, q auth.WAPMyAlbumQuery, subjects bool) ([]referenceUserInfoRow, error) {
	if b == nil || b.reader == nil || b.subjects != subjects || b.reference != q.ReferenceTemplate {
		return nil, myAlbumStoragePending("saved BLL owner/profile")
	}
	conn, ctx, cancel, err := b.reader.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	query, args, err := myAlbumSQL(q, subjects)
	if err != nil {
		return nil, err
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, query, args...)
	if err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	return rows, nil
}

func (b *WAPMyAlbumBLL) Photos(ctx context.Context, q auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumPhoto, error) {
	rows, err := b.rows(ctx, q, false)
	if err != nil {
		return nil, err
	}
	var result []*auth.WAPMyAlbumPhoto
	for _, row := range rows {
		photo, err := mapMyAlbumPhoto(row, b.reference)
		if err != nil {
			return nil, err
		}
		result = append(result, photo)
	}
	return result, nil
}

func (b *WAPMyAlbumBLL) Subjects(ctx context.Context, q auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumSubject, error) {
	rows, err := b.rows(ctx, q, true)
	if err != nil {
		return nil, err
	}
	return mapMyAlbumSubjects(rows)
}

func mapMyAlbumSubjects(rows []referenceUserInfoRow) ([]*auth.WAPMyAlbumSubject, error) {
	var result []*auth.WAPMyAlbumSubject
	for _, row := range rows {
		name, err := row.text("subjectname")
		if err != nil {
			return nil, err
		}
		order, err := myAlbumRowInt(row, "ordernum", false)
		if err != nil {
			return nil, err
		}
		id, err := myAlbumRowInt(row, "id", false)
		if err != nil {
			return nil, err
		}
		result = append(result, &auth.WAPMyAlbumSubject{ID: id, OrderNum: order, Name: name})
	}
	return result, nil
}

func myAlbumRowInt(row referenceUserInfoRow, name string, optional bool) (int64, error) {
	value, err := row.text(name)
	if err != nil {
		return 0, err
	}
	if optional && len(value) == 0 {
		return 0, nil
	}
	n, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, fmt.Errorf("MyAlbum %s: %w", name, err)
	}
	return n, nil
}

func mapMyAlbumPhoto(row referenceUserInfoRow, reference bool) (*auth.WAPMyAlbumPhoto, error) {
	p := &auth.WAPMyAlbumPhoto{}
	var err error
	// Match the first-package DAL assignment order, including unused fields.
	if p.UserID, err = myAlbumRowInt(row, "userid", false); err != nil {
		return nil, err
	}
	if p.ClassID, err = myAlbumRowInt(row, "book_classid", false); err != nil {
		return nil, err
	}
	if p.ClassName, err = row.text("classname"); err != nil {
		return nil, err
	}
	if p.ID, err = myAlbumRowInt(row, "id", false); err != nil {
		return nil, err
	}
	if p.Title, err = row.text("book_title"); err != nil {
		return nil, err
	}
	if p.Author, err = row.text("book_author"); err != nil {
		return nil, err
	}
	if p.Image, err = row.text("book_img"); err != nil {
		return nil, err
	}
	if reference {
		if p.File, err = row.text("book_file"); err != nil {
			return nil, err
		}
	}
	if p.IsCheck, err = myAlbumRowInt(row, "ischeck", false); err != nil {
		return nil, err
	}
	if p.IsHidden, err = myAlbumRowInt(row, "ishidden", true); err != nil {
		return nil, err
	}
	if p.Clicks, err = myAlbumRowInt(row, "book_click", false); err != nil {
		return nil, err
	}
	date, err := row.text("book_date")
	if err != nil {
		return nil, err
	}
	if len(date) == 0 {
		return nil, legacy.ErrCLRFormat
	}
	if p.Date, err = referenceUserInfoDate(date); err != nil {
		return nil, err
	}
	if p.SmallType, err = myAlbumRowInt(row, "smalltype", true); err != nil {
		return nil, err
	}
	return p, nil
}

// This is MainBll's parameterized helper, not WapTool's numeric/friend helper.
func (b *WAPUserBLL) MyAlbumNickname(ctx context.Context, site, user legacy.Text) (legacy.Text, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	reader := &WAPReferenceUserInfoBLL{connection: b.dal.connection}
	conn, ctx, cancel, err := reader.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// AttachParameters translates a null Value to DBNull, not Int64 zero.
	var siteID, userID any
	if site != nil {
		siteID, err = legacy.ParseCLRInt64ZhCN(site)
		if err != nil {
			return nil, err
		}
	}
	if user != nil {
		userID, err = legacy.ParseCLRInt64ZhCN(user)
		if err != nil {
			return nil, err
		}
	}
	rows, err := readReferenceUserInfoRows(ctx, conn, "SELECT `nickname` FROM `user` WHERE `siteid`=? AND `userid`=? LIMIT 1", siteID, userID)
	if err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return legacy.TextFromString(""), nil
	}
	name, err := rows[0].text("nickname")
	if err != nil {
		return nil, err
	}
	return legacy.TextFromString(strings.NewReplacer("[", "", "]", "").Replace(name.String())), nil
}
