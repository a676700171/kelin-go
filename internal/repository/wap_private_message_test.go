package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPPrivateMessageWhereAndReadShape(t *testing.T) {
	for _, text := range []string{" siteid=1000 and touserid=7 and isnew<2", "siteid=1000 and touserid=7 and userid=9 and isnew<2 and id<>5"} {
		where, _, err := privateMessageWhere(legacy.TextFromString(text))
		if err != nil || where == "" {
			t.Fatal(where, err)
		}
	}
	for _, text := range []string{"siteid=1000 and title like '%x%'", "siteid=1000 or userid=7", "siteid=1000;delete from wap_message"} {
		if _, _, err := privateMessageWhere(legacy.TextFromString(text)); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(text, err)
		}
	}
	q, err := planPrivateMessageRead(legacy.TextFromString("update wap_message set isnew=0 where id=5"))
	if err != nil || q != "UPDATE `wap_message` SET `isnew`=0 WHERE `id`=5" {
		t.Fatal(q, err)
	}
	for _, text := range []string{"update wap_message set isnew=0 where id=5 and siteid=1000", "update wap_message set isnew=2 where id=5", "update user set money=0 where userid=7"} {
		if _, err := planPrivateMessageRead(legacy.TextFromString(text)); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(text, err)
		}
	}
}

func TestWAPPrivateMessageModelVersusListNulls(t *testing.T) {
	cells := make([]sql.NullString, 12)
	m, err := mapPrivateMessage(cells, true)
	if err != nil || m.ID != 0 || m.AddTime.Ticks != 0 || m.Title == nil || len(m.Title) != 0 || m.ToNickname == nil {
		t.Fatal(m, err)
	}
	if _, err := mapPrivateMessage(cells, false); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal(err)
	}
	for _, i := range []int{0, 1, 2, 6, 8, 9} {
		cells[i] = sql.NullString{String: "1", Valid: true}
	}
	cells[10] = sql.NullString{String: "2026-11-02 12:34:00", Valid: true}
	cells[7] = sql.NullString{String: "recipient", Valid: true}
	cells[11] = sql.NullString{String: "99", Valid: true}
	m, err = mapPrivateMessage(cells, false)
	if err != nil || m.ToNickname != nil || m.HangBiaoShi != 0 || m.AddTime.Ticks == 0 {
		t.Fatal(m, err)
	}
}

func TestWAPPrivateMessageSavedConnectionAndIdOnlyRead(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := &WAPBLLRuntime{Resolve: func(v legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{CommandDB: db}, nil }}
	b, err := r.NewPrivateMessageBLL(context.Background(), legacy.TextFromString("one"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return nil, errors.New("new provider must not run") }
	mock.ExpectQuery("SELECT " + privateMessageProjection + " FROM `wap_message` WHERE `id`=? LIMIT 1").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(privateMessageColumns))
	m, err := b.GetModel(7)
	if m != nil || err != nil || !reflect.DeepEqual(r.LastPrivateMessageInstance(), legacy.TextFromString("one")) {
		t.Fatal(m, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.GetListCount(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
