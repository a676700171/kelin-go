package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func myAlbumQuery(ref, subject bool) auth.WAPMyAlbumQuery {
	x := legacy.TextFromString
	q := auth.WAPMyAlbumQuery{ReferenceTemplate: ref, PageSize: 5, PageIndex: 1, TotalCount: 100, OrderType: 1, Fields: x("*"), OrderField: x("id"), Where: x(" userid=01000 and makerid =+42")}
	if ref {
		q.Where = x(" userid=01000 and ishidden=0 and makerid =+42")
	}
	if subject {
		q.PageSize, q.OrderType, q.OrderField = 100, 0, x("ordernum")
		q.Where = x(" siteid = 01000 and userid=+42")
		if ref {
			q.Where = x(" siteid = 01000  and userid=+42")
		}
	}
	return q
}

func TestWAPMyAlbumStorageProfiles(t *testing.T) {
	for _, ref := range []bool{false, true} {
		for _, subject := range []bool{false, true} {
			q := myAlbumQuery(ref, subject)
			sql, args, err := myAlbumSQL(q, subject)
			if err != nil || !reflect.DeepEqual(args, []any{int64(1000), int64(42), q.PageSize, q.PageSize}) || strings.Count(sql, "SELECT * FROM") != 3 || strings.Contains(sql, "`ischeck`") || strings.Contains(sql, "OFFSET") || strings.Contains(sql, "`ishidden`=0") != (ref && !subject) {
				t.Fatal(sql, args, err)
			}
			if subject && !strings.HasSuffix(sql, "ORDER BY `ordernum` ASC,`HangBiaoShi` ASC") {
				t.Fatal(sql)
			}
			if !subject && !strings.HasSuffix(sql, "ORDER BY `id` DESC,`HangBiaoShi` ASC") {
				t.Fatal(sql)
			}
			q.ReferenceTemplate = !ref
			if _, _, err := myAlbumSQL(q, subject); !errors.Is(err, auth.ErrWAPMyAlbumPending) {
				t.Fatal("mixed source profiles", err)
			}
			q = myAlbumQuery(ref, subject)
			q.PageSize++
			if _, _, err := myAlbumSQL(q, subject); !errors.Is(err, auth.ErrWAPMyAlbumPending) {
				t.Fatal(err)
			}
		}
	}
}

func myAlbumRow() referenceUserInfoRow {
	r := referenceUserInfoRow{}
	for k, v := range map[string]string{"userid": "1000", "book_classid": "8", "classname": "class", "id": "3", "book_title": "photo", "book_author": "author", "book_img": "upload/test.jpg", "book_file": "file.zip", "ischeck": "1", "ishidden": "0", "book_click": "12", "book_date": "2026-11-09 12:00:00", "smalltype": "20"} {
		r[k] = sql.NullString{String: v, Valid: true}
	}
	return r
}

func TestWAPMyAlbumStorageCompleteMapper(t *testing.T) {
	for _, ref := range []bool{false, true} {
		r := myAlbumRow()
		p, err := mapMyAlbumPhoto(r, ref)
		if err != nil || p.UserID != 1000 || p.ID != 3 || p.IsCheck != 1 || p.Clicks != 12 || p.SmallType != 20 || p.Date.Ticks == 0 || p.Image.String() != "upload/test.jpg" {
			t.Fatal(p, err)
		}
		if (p.File.String() == "file.zip") != ref {
			t.Fatal(p)
		}
		delete(r, "book_file")
		if _, err := mapMyAlbumPhoto(r, ref); (err != nil) != ref {
			t.Fatal("versioned book_file", ref, err)
		}
		for _, field := range []string{"userid", "book_classid", "classname", "id", "book_title", "book_author", "book_img", "ischeck", "ishidden", "book_click", "book_date", "smalltype"} {
			r = myAlbumRow()
			delete(r, field)
			if _, err := mapMyAlbumPhoto(r, ref); err == nil {
				t.Fatal("missing", field)
			}
			r = myAlbumRow()
			r[field] = sql.NullString{}
			_, err := mapMyAlbumPhoto(r, ref)
			optional := field == "classname" || field == "book_title" || field == "book_author" || field == "book_img" || field == "ishidden" || field == "smalltype"
			if (err == nil) != optional {
				t.Fatal(field, err)
			}
		}
	}
}

func TestWAPMyAlbumSavedBLLNicknameAndNilLists(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := NewWAPBLLRuntimeWithCommands(Users{DB: db}, db, nil)
	b, err := r.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	query := "SELECT `nickname` FROM `user` WHERE `siteid`=? AND `userid`=? LIMIT 1"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(nil, nil).WillReturnRows(sqlmock.NewRows([]string{"nickname"})).RowsWillBeClosed()
	if got, err := b.MyAlbumNickname(context.Background(), nil, nil); err != nil || got.String() != "" {
		t.Fatal("DBNull parameters", got, err)
	}
	for _, name := range []any{"[a]b[]", nil} {
		rows := sqlmock.NewRows([]string{"nickname"}).AddRow(name)
		m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000), int64(42)).WillReturnRows(rows).RowsWillBeClosed()
		got, err := b.MyAlbumNickname(context.Background(), legacy.TextFromString("01000"), legacy.TextFromString("+42"))
		want := "ab"
		if name == nil {
			want = ""
		}
		if err != nil || got.String() != want {
			t.Fatal(got, err)
		}
	}
	for _, subject := range []bool{false, true} {
		album, err := r.NewMyAlbumBLL(legacy.TextFromString("kelinkWAP_Check"), subject, true)
		if err != nil {
			t.Fatal(err)
		}
		q := myAlbumQuery(true, subject)
		query, _, _ := myAlbumSQL(q, subject)
		m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000), int64(42), q.PageSize, q.PageSize).WillReturnRows(sqlmock.NewRows([]string{"id"})).RowsWillBeClosed()
		if subject {
			v, e := album.Subjects(context.Background(), q)
			if v != nil || e != nil {
				t.Fatal(v, e)
			}
		} else {
			v, e := album.Photos(context.Background(), q)
			if v != nil || e != nil {
				t.Fatal(v, e)
			}
		}
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPMyAlbumStorageNullDateBeforeSmallType(t *testing.T) {
	for _, reference := range []bool{false, true} {
		row := myAlbumRow()
		row["book_date"] = sql.NullString{}
		delete(row, "smalltype")
		if _, err := mapMyAlbumPhoto(row, reference); !errors.Is(err, legacy.ErrCLRFormat) {
			t.Fatal(reference, err)
		}
	}
}
