package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookDataOneQueryAndOldProjection(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b := &WAPBBSListBLL{ctx: context.Background(), dal: &wapBBSListDAL{connection: &WAPBLLConnection{CommandDB: db}}}
	oldValues := bbsViewModelMockValues()
	oldValues[3] = "[img]face/1.gif[/img]title"
	values := append(append([]driver.Value{}, oldValues[:len(oldValues)-1]...), "57", "bbs/upload/pic.jpg", "9", "1", "1")
	columns := append(strings.Split(wapReferenceBookColumns, ","), "__view_model_id_count")
	mock.ExpectQuery(wapBBSViewModelNativeSQLForColumns(wapReferenceBookColumns)).WithArgs(int64(568)).WillReturnRows(sqlmock.NewRows(columns).AddRow(values...))
	model, err := b.GetReferenceModel(568)
	if err != nil || model == nil || model.Model == nil || model.Data.MyGetMoney != 57 || model.Data.BookImg.String() != "bbs/upload/pic.jpg" || model.Data.MarkSixBetID != 9 || model.Data.MarkSixWin != 1 {
		t.Fatal(model, err)
	}
	mock.ExpectQuery(wapBBSViewModelNativeSQL()).WithArgs(int64(568)).WillReturnRows(sqlmock.NewRows(append(strings.Split(wapBBSViewModelColumns, ","), "__view_model_id_count")).AddRow(oldValues...))
	old, err := b.GetModel(568)
	if err != nil || old == nil {
		t.Fatal(err, old)
	}
	if model.Model.BookTitle.String() != "[img]/bbs/face/1.gif[/img]title" || old.BookTitle.String() != "[img]face/1.gif[/img]title" {
		t.Fatal("profile-specific title rewrite differs")
	}
	model.Model.BookTitle = old.BookTitle
	if !reflect.DeepEqual(model.Model, old) {
		t.Fatal("reference query changed retained core fields")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceBookDataReplyViewAndNullJoin(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b := &WAPBBSReplyBLL{ctx: context.Background(), dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{CommandDB: db}}}
	rows := sqlmock.NewRows(wapReferenceReplyColumns())
	rows.AddRow(append(replyListTestRow(10, "1000"), int16(1), "city", int64(72), int64(81), "head.gif", "role#f00", "1")...)
	rows.AddRow(append(replyListTestRow(9, "1000"), nil, nil, nil, nil, nil, nil, nil)...)
	mock.ExpectQuery("^SELECT .* FROM `wap_bbsre_view` WHERE").WithArgs("101", "0", "0").WillReturnRows(rows)
	x := legacy.TextFromString
	list, err := b.GetReferenceListVo(5, 1, x("  devid='1000' and bookid=101 and ischeck=0 and book_top=0 "), x("*"), x("id"), 2, 1)
	if err != nil || list == nil || len(list.Rows) != 2 {
		t.Fatal(err, list)
	}
	if list.Rows[0].Reference.HeadImg.String() != "head.gif" || list.Rows[0].Reference.Sex.String() != "1" || list.Rows[0].Reference.Money != 72 || list.Rows[1].Reference.HeadImg == nil || list.Rows[1].Reference.HeadImg.String() != "" {
		t.Fatal(list.Rows)
	}
	if list.Rows[0].Content.String() != "original content" || list.Rows[0].ID != 10 || list.Rows[1].ID != 9 {
		t.Fatal("core fields or order changed")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceBookDataPlannersDoNotMixProfiles(t *testing.T) {
	args := replyListTestParameters(t, 5, 5, 1, 1, "1000")
	command := legacy.TextFromString(auth.WAPBBSReplyListCommand)
	if _, err := planWAPBBSReplyListProfile(1, command, args, true); !errors.Is(err, ErrWAPBBSReplyStoragePending) {
		t.Fatal("reference accepted old table", err)
	}
	args[0].Value = legacy.TextFromString("wap_bbsre_VIEW")
	plan, err := planWAPBBSReplyListProfile(1, command, args, true)
	if err != nil || !strings.Contains(plan.query, "`headimg` AS `headimg`") || !strings.Contains(plan.query, "FROM `wap_bbsre_view`") {
		t.Fatal(plan, err)
	}
	if _, err := planWAPBBSReplyList(1, command, args); !errors.Is(err, ErrWAPBBSReplyStoragePending) {
		t.Fatal("old accepted new table", err)
	}
	if strings.Contains(wapBBSViewModelNativeSQL(), "myGetMoney") || strings.Contains(wapBBSViewModelNativeSQL(), "book_img") {
		t.Fatal("old book projection expanded")
	}
}
