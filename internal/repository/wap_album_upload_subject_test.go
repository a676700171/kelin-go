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

func uploadSubjectQuery(reference bool) auth.WAPMyAlbumQuery {
	x := legacy.TextFromString
	return auth.WAPMyAlbumQuery{ReferenceTemplate: reference, PageSize: 100, PageIndex: 1, TotalCount: 100,
		Fields: x("*"), OrderField: x("ordernum"), Where: x(" siteid = 01000 and userid=+42")}
}

func TestWAPAlbumUploadSubjectProfiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		name := "F"
		if reference {
			name = "S"
		}
		t.Run(name, func(t *testing.T) {
			q := uploadSubjectQuery(reference)
			query, args, err := albumUploadSubjectSQL(q)
			want := "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap_albumSubject` WHERE `siteid`=? AND `userid`=? ORDER BY `ordernum` ASC,`HangBiaoShi` ASC LIMIT ?) AS album_inner ORDER BY `ordernum` DESC,`HangBiaoShi` DESC LIMIT ?) AS album_outer ORDER BY `ordernum` ASC,`HangBiaoShi` ASC"
			if err != nil || query != want || !reflect.DeepEqual(args, []any{int64(1000), int64(42), int64(100), int64(100)}) {
				t.Fatal(query, args, err)
			}
			for _, mutate := range []func(*auth.WAPMyAlbumQuery){
				func(q *auth.WAPMyAlbumQuery) { q.PageSize++ }, func(q *auth.WAPMyAlbumQuery) { q.PageIndex++ },
				func(q *auth.WAPMyAlbumQuery) { q.TotalCount-- }, func(q *auth.WAPMyAlbumQuery) { q.OrderType = 1 },
				func(q *auth.WAPMyAlbumQuery) { q.Fields = nil }, func(q *auth.WAPMyAlbumQuery) { q.OrderField = legacy.TextFromString("id") },
			} {
				q := uploadSubjectQuery(reference)
				mutate(&q)
				if query, args, err := albumUploadSubjectSQL(q); query != "" || args != nil || !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
					t.Fatal(q, query, args, err)
				}
			}
			for _, where := range []string{"", "siteid = 1000 and userid=42", " siteid = 1000  and userid=42", " siteid = 1000 and userid =42", " siteid = 1000 and userid=42 ", " siteid = 1000 and userid=42 OR 1=1", " siteid = 9223372036854775808 and userid=42", " siteid = 1000 and userid=-9223372036854775809"} {
				q := uploadSubjectQuery(reference)
				q.Where = legacy.TextFromString(where)
				if _, _, err := albumUploadSubjectSQL(q); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
					t.Fatal(where, err)
				}
			}
			q.Where = legacy.TextFromString(" siteid = -9223372036854775808 and userid=9223372036854775807")
			_, args, err = albumUploadSubjectSQL(q)
			if err != nil || !reflect.DeepEqual(args[:2], []any{int64(-9223372036854775808), int64(9223372036854775807)}) {
				t.Fatal(args, err)
			}
		})
	}
}

func TestWAPAlbumUploadSubjectSavedOwner(t *testing.T) {
	for _, reference := range []bool{false, true} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		calls := 0
		connection := &WAPBLLConnection{CommandDB: db}
		runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
			calls++
			if instance.String() != "saved-controller" {
				t.Fatal(instance)
			}
			return connection, nil
		}}
		owner, err := runtime.NewMyAlbumBLL(legacy.TextFromString("saved-controller"), true, reference)
		if err != nil || calls != 1 {
			t.Fatal(owner, calls, err)
		}
		runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("re-resolved saved owner"); return nil, nil }
		q := uploadSubjectQuery(reference)
		query, _, _ := albumUploadSubjectSQL(q)
		for _, nonempty := range []bool{false, true} {
			rows := sqlmock.NewRows([]string{"subjectname", "ordernum", "id"})
			if nonempty {
				rows.AddRow("later-id", 1, 9).AddRow(nil, 2, 3)
			}
			mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000), int64(42), int64(100), int64(100)).WillReturnRows(rows).RowsWillBeClosed()
			got, err := owner.UploadSubjects(context.Background(), q)
			if err != nil || (got == nil) == nonempty {
				t.Fatal(got, err)
			}
			if nonempty && (len(got) != 2 || got[0].ID != 9 || got[1].ID != 3 || got[1].Name.String() != "") {
				t.Fatal("DAL row order / DBNull name", got)
			}
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPAlbumUploadSubjectMappingOrderAndNulls(t *testing.T) {
	base := func() referenceUserInfoRow {
		return referenceUserInfoRow{"subjectname": {String: "name", Valid: true}, "ordernum": {String: "1", Valid: true}, "id": {String: "2", Valid: true}}
	}
	for _, tc := range []struct {
		name string
		edit func(referenceUserInfoRow)
		want string
	}{
		{"name-first", func(r referenceUserInfoRow) { delete(r, "subjectname"); delete(r, "ordernum"); delete(r, "id") }, "subjectname"},
		{"order-before-id", func(r referenceUserInfoRow) {
			r["ordernum"] = sql.NullString{String: "bad", Valid: true}
			delete(r, "id")
		}, "ordernum"},
		{"order-null", func(r referenceUserInfoRow) { r["ordernum"] = sql.NullString{} }, "ordernum"},
		{"order-empty", func(r referenceUserInfoRow) { r["ordernum"] = sql.NullString{Valid: true} }, "ordernum"},
		{"order-overflow", func(r referenceUserInfoRow) {
			r["ordernum"] = sql.NullString{String: "9223372036854775808", Valid: true}
		}, "ordernum"},
		{"id-null", func(r referenceUserInfoRow) { r["id"] = sql.NullString{} }, "id"},
		{"id-empty", func(r referenceUserInfoRow) { r["id"] = sql.NullString{Valid: true} }, "id"},
		{"id-missing", func(r referenceUserInfoRow) { delete(r, "id") }, "id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := base()
			tc.edit(row)
			got, err := mapMyAlbumSubjects([]referenceUserInfoRow{base(), row})
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(got, err)
			}
		})
	}
	row := base()
	row["subjectname"] = sql.NullString{}
	got, err := mapMyAlbumSubjects([]referenceUserInfoRow{row})
	if err != nil || len(got) != 1 || got[0].Name.String() != "" || got[0].OrderNum != 1 || got[0].ID != 2 {
		t.Fatal(got, err)
	}
	if got, err := mapMyAlbumSubjects(nil); got != nil || err != nil {
		t.Fatal(got, err)
	}
}

func TestWAPAlbumUploadSubjectFailurePriority(t *testing.T) {
	q := uploadSubjectQuery(true)
	q.PageSize = 0
	for _, owner := range []*WAPMyAlbumBLL{nil, {}, {reader: &WAPReferenceUserInfoBLL{}}, {reader: &WAPReferenceUserInfoBLL{}, subjects: true, reference: false}} {
		got, err := owner.UploadSubjects(context.Background(), q)
		if got != nil || !errors.Is(err, auth.ErrWAPAlbumUploadPending) || !strings.Contains(err.Error(), "owner/profile") {
			t.Fatal(got, err)
		}
	}
	owner := &WAPMyAlbumBLL{reader: &WAPReferenceUserInfoBLL{}, subjects: true, reference: true}
	if got, err := owner.UploadSubjects(context.Background(), q); got != nil || !errors.Is(err, auth.ErrWAPReferenceUserInfoPending) {
		t.Fatal("open before planner", got, err)
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	owner.reader.connection = &WAPBLLConnection{CommandDB: db}
	if got, err := owner.UploadSubjects(context.Background(), q); got != nil || !errors.Is(err, auth.ErrWAPAlbumUploadPending) || !strings.Contains(err.Error(), "arguments") {
		t.Fatal("planner after successful open", got, err)
	}
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := owner.UploadSubjects(context.Background(), q); got != nil || err == nil || !strings.Contains(err.Error(), "database is closed") {
		t.Fatal("closed saved pool before planner", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAlbumUploadSubjectReadErrorsDoNotExposePartial(t *testing.T) {
	for _, stage := range []string{"query", "row", "close", "second-map"} {
		t.Run(stage, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			owner := &WAPMyAlbumBLL{reader: &WAPReferenceUserInfoBLL{connection: &WAPBLLConnection{CommandDB: db}}, subjects: true, reference: true}
			q := uploadSubjectQuery(true)
			query, _, _ := albumUploadSubjectSQL(q)
			failure := errors.New("injected " + stage)
			expect := mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000), int64(42), int64(100), int64(100))
			rows := sqlmock.NewRows([]string{"subjectname", "ordernum", "id"}).AddRow("ok", 1, 2)
			switch stage {
			case "query":
				expect.WillReturnError(failure)
			case "row":
				rows.AddRow("bad", 2, 3).RowError(1, failure)
				expect.WillReturnRows(rows).RowsWillBeClosed()
			case "close":
				expect.WillReturnRows(sqlmock.NewRows([]string{"id"}).CloseError(failure)).RowsWillBeClosed()
			case "second-map":
				rows.AddRow("bad", nil, 3)
				expect.WillReturnRows(rows).RowsWillBeClosed()
			}
			got, err := owner.UploadSubjects(context.Background(), q)
			if got != nil || err == nil || (stage != "second-map" && !errors.Is(err, failure)) || (stage == "second-map" && !errors.Is(err, legacy.ErrCLRFormat)) {
				t.Fatal(stage, got, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPAlbumUploadSubjectLegacyProfileIsolation(t *testing.T) {
	for _, reference := range []bool{false, true} {
		upload := uploadSubjectQuery(reference)
		old := myAlbumQuery(reference, true)
		if _, _, err := albumUploadSubjectSQL(upload); err != nil {
			t.Fatal(err)
		}
		if _, _, err := myAlbumSQL(old, true); err != nil {
			t.Fatal("old profile still admitted", err)
		}
		_, _, oldUploadErr := myAlbumSQL(upload, true)
		_, _, uploadOldErr := albumUploadSubjectSQL(old)
		if reference {
			if !errors.Is(oldUploadErr, auth.ErrWAPMyAlbumPending) || !errors.Is(uploadOldErr, auth.ErrWAPAlbumUploadPending) {
				t.Fatal("S profiles merged", oldUploadErr, uploadOldErr)
			}
		} else if oldUploadErr != nil || uploadOldErr != nil {
			t.Fatal("F shared predicate", oldUploadErr, uploadOldErr)
		}
	}
}
