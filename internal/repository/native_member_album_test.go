package repository

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeAlbumParameterFixture(t *testing.T) *auth.WAPAlbumBook {
	t.Helper()
	date, e := legacy.CLRBusinessDateTime(time.Date(2026, 11, 18, 8, 1, 2, 0, legacy.Shanghai()), 0)
	if e != nil {
		t.Fatal(e)
	}
	return &auth.WAPAlbumBook{ID: 7, UserID: 1000, MakerID: 42, ClassID: 3, Title: legacy.TextFromString("title"), Author: legacy.TextFromString("member"), Ext: legacy.TextFromString("jpg"), Size: legacy.TextFromString("1"), Image: legacy.TextFromString("upload/1000/a.jpg"), File: legacy.TextFromString("upload/1000/a.jpg|"), Content: legacy.TextFromString("body"), Date: date}
}
func TestNativeAlbumUpdateHiddenUsesLatestINTNotAddSmallInt(t *testing.T) {
	model := nativeAlbumParameterFixture(t)
	model.IsHidden = 32768
	if _, _, e := albumUploadAddParameters(model); e == nil {
		t.Fatal("Add accepted SMALLINT overflow")
	}
	args, e := nativeAlbumUpdateParameters(model)
	if e != nil || args[13] != int64(32768) {
		t.Fatalf("args=%v err=%v", args, e)
	}
	model.IsHidden = 2147483648
	if _, e := nativeAlbumUpdateParameters(model); !errors.Is(e, legacy.ErrCLROverflow) {
		t.Fatalf("Update accepted INT overflow: %v", e)
	}
}
func TestNativeAlbumLatestListMapperDoesNotPopulateOldFields(t *testing.T) {
	row := referenceUserInfoRow{}
	for _, name := range []string{"userid", "book_classid", "id", "ischeck", "ishidden", "book_click", "smalltype", "book_re", "makerid", "HangBiaoShi"} {
		row[name] = sql.NullString{String: "1", Valid: true}
	}
	for name, value := range map[string]string{"classname": "class", "book_title": "title", "book_author": "member", "book_img": "upload/a.jpg", "book_file": "upload/a.jpg|", "book_date": "2026-11-18 08:01:02", "book_ext": "jpg", "book_size": "5", "book_content": "body"} {
		row[name] = sql.NullString{String: value, Valid: true}
	}
	rows, e := nativeAlbumLatestListRows([]referenceUserInfoRow{row})
	if e != nil || len(rows) != 1 {
		t.Fatal(e)
	}
	book := rows[0]
	if book.Replies != 0 || book.MakerID != 0 || book.HangBiaoShi != 0 || book.Content != nil || book.Ext != nil || book.Size != nil {
		t.Fatalf("latest mapper acquired old fields: %+v", book)
	}
}
func TestNativeAlbumQualificationRejectsUnboundSchema(t *testing.T) {
	repository := NativeMemberAlbumRepository{}
	if _, e := repository.table("wap_album"); e == nil {
		t.Fatal("unqualified schema accepted")
	}
	if _, e := repository.table("user;DROP TABLE user"); e == nil {
		t.Fatal("caller SQL identifier accepted")
	}
}
func TestNativeAlbumProjectionKeepsPhotoAndReplyDateDomains(t *testing.T) {
	projection := nativeAlbumProjection([]string{"id", "book_date", "redate"})
	if !strings.Contains(projection, "%s.%f") || !strings.Contains(projection, "DATE_FORMAT(`redate`,'%Y-%m-%d %H:%i:%s')") {
		t.Fatal(projection)
	}
	if got := nativeAlbumDateArgument("2026-11-18 08:01:02.123"); got != "2026-11-18 08:01:02.123000" {
		t.Fatal(got)
	}
}
