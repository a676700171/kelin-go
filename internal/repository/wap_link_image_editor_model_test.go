package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func imageEditorStoreFixture(t *testing.T) (*WAPLinkImageEditorModelStore, sqlmock.Sqlmock, sqlmock.Sqlmock, auth.WAPLinkImageEditorScope) {
	t.Helper()
	link, linkMock := userVisitReadTestConnection(t)
	main, mainMock := userVisitReadTestConnection(t)
	scope := auth.WAPLinkImageEditorScope{SiteID: 1000, ClassID: 8, ActorID: 42, LinkID: 73}
	r := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		if name.String() == "link-saved" {
			return link, nil
		}
		return main, nil
	}}
	b, err := r.NewLinkBLL(legacy.TextFromString("link-saved"))
	if err != nil {
		t.Fatal(err)
	}
	u, err := r.NewUserBLL(legacy.TextFromString("main-saved"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewWAPLinkImageEditorModelStore(scope, b, u)
	if err != nil {
		t.Fatal(err)
	}
	return store, linkMock, mainMock, scope
}

func TestWAPLinkImageEditorStoreLoadUsesLatestSavedLinkAndScope(t *testing.T) {
	store, link, _, _ := imageEditorStoreFixture(t)
	expectWAPLinkLatestModelGuard(link)
	link.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(latestWAPLinkModelRows(linkLatestModelColumns, "old.png", "one.png", "/target.html"))
	book, err := store.Load(context.Background())
	if err != nil || book == nil || book.Image.String() != "old.png" {
		t.Fatal(book, err)
	}
	expectWAPLinkLatestModelGuard(link)
	link.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(sqlmock.NewRows(linkLatestModelColumns))
	if _, err := store.Load(context.Background()); !errors.Is(err, auth.ErrWAPLinkImageEditorScope) {
		t.Fatal(err)
	}
}

func TestWAPLinkImageEditorStoreFilesUseMainPoolAndBoundParameters(t *testing.T) {
	for _, rows := range []int64{0, 1} {
		store, _, main, scope := imageEditorStoreFixture(t)
		files := legacy.TextFromString("upload/1000/one's.png|x');DELETE FROM wap_link;--|")
		expectLinkAdminDelGuard(main)
		main.ExpectExec(regexp.QuoteMeta(linkImageEditorFilesSQL)).WithArgs(files.String(), int64(1000), int64(73)).WillReturnResult(sqlmock.NewResult(0, rows))
		if err := store.WriteFiles(context.Background(), scope, files); err != nil {
			t.Fatal(rows, err)
		}
		if strings.Count(linkImageEditorFilesSQL, "?") != 3 || strings.Contains(linkImageEditorFilesSQL, "makerid") || !strings.HasSuffix(linkImageEditorFilesSQL, "WHERE `userid`=? AND `id`=?") {
			t.Fatal(linkImageEditorFilesSQL)
		}
	}
}

func TestWAPLinkImageEditorStoreRejectsScopeAndMalformedFilesBeforeSQL(t *testing.T) {
	store, _, _, scope := imageEditorStoreFixture(t)
	bad := scope
	bad.ClassID++
	if err := store.WriteFiles(context.Background(), bad, legacy.TextFromString("x")); !errors.Is(err, auth.ErrWAPLinkImageEditorScope) {
		t.Fatal(err)
	}
	for _, value := range []legacy.Text{nil, {0xd800}} {
		if err := store.WriteFiles(context.Background(), scope, value); err == nil {
			t.Fatal("invalid UTF16 accepted")
		}
	}
	model := linkLatestUpdateTestModel()
	model.ID, model.UserID, model.ClassID, model.MakerID = 73, 1000, 8, 9
	if err := store.Update(context.Background(), scope, model); !errors.Is(err, auth.ErrWAPLinkImageEditorScope) {
		t.Fatal("foreign maker accepted", err)
	}
	model.MakerID = 42
	model.ClassID = 9
	if err := store.Update(context.Background(), scope, model); !errors.Is(err, auth.ErrWAPLinkImageEditorScope) {
		t.Fatal("foreign class accepted", err)
	}
}

func TestWAPLinkImageEditorStoreUpdateReusesCompleteLatestNineteenFields(t *testing.T) {
	store, link, _, scope := imageEditorStoreFixture(t)
	model := linkLatestUpdateTestModel()
	model.ID, model.UserID, model.ClassID, model.MakerID = 73, 1000, 8, 42
	expectLinkAdminDelGuard(link)
	link.ExpectExec(regexp.QuoteMeta(linkLatestUpdateSQL)).WithArgs(linkLatestUpdateExpectedArgs(model)...).WillReturnResult(sqlmock.NewResult(0, 0))
	if err := store.Update(context.Background(), scope, model); err != nil {
		t.Fatal(err)
	}
}

func TestWAPLinkImageEditorLatestLoadFinishAndRealUpdateChain(t *testing.T) {
	for _, types := range []string{"1", "2"} {
		t.Run(types, func(t *testing.T) {
			store, link, _, scope := imageEditorStoreFixture(t)
			x := legacy.TextFromString
			expectWAPLinkLatestModelGuard(link)
			link.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(sqlmock.NewRows(linkLatestModelColumns).AddRow(int64(73), int64(1000), int64(8), " title ", nil, "", "raw\r\n<text>", int64(2), int64(3), "2026-11-13 12:34:00", int64(4), int64(5), int64(-1), nil, int64(6), int64(7), int64(8), "images/logo.png", "images/one.png|images/two.png", "/link/book_list.html?siteid=1000"))
			editor, err := auth.LoadWAPLinkImageEditorModel(scope, func(int64) (*auth.WAPLinkModel, error) { return store.Load(context.Background()) })
			if err != nil {
				t.Fatal(err)
			}
			expected := linkLatestUpdateTestModel()
			expected.ID, expected.ClassID, expected.MakerID = 73, 8, 42
			// DBNull author is mapped to explicit empty text by the existing mapper.
			expected.Author = legacy.Text{}
			if types == "1" {
				expected.Image = x("new.png")
			} else {
				expected.File = x("images/one.png|images/two.png|new.png")
			}
			expectLinkAdminDelGuard(link)
			link.ExpectExec(regexp.QuoteMeta(linkLatestUpdateSQL)).WithArgs(linkLatestUpdateExpectedArgs(expected)...).WillReturnResult(sqlmock.NewResult(0, 1))
			var events []string
			result, err := editor.FinishUpload(x(types), x("new.png"), legacy.Text{}, auth.WAPLinkImageEditorModelSteps{
				Lock: func(auth.WAPLinkImageEditorScope) (int64, error) { events = append(events, "lock"); return -1, nil },
				DeleteFile: func(old legacy.Text) error {
					if old.String() != "images/logo.png" {
						t.Fatal(old)
					}
					events = append(events, "delete-old")
					return nil
				},
				Update: func(s auth.WAPLinkImageEditorScope, m *auth.WAPLinkModel) error {
					events = append(events, "update")
					return store.Update(context.Background(), s, m)
				},
			})
			want := []string{"lock", "update"}
			if types == "1" {
				want = []string{"lock", "delete-old", "update"}
			}
			if err != nil || result.INFO.String() != "OK" || !reflect.DeepEqual(events, want) {
				t.Fatal(result, events, err)
			}
		})
	}
}

func TestWAPLinkImageEditorStoreNilOwnersAndContextReject(t *testing.T) {
	store, _, _, scope := imageEditorStoreFixture(t)
	if _, err := NewWAPLinkImageEditorModelStore(scope, nil, store.main); err == nil {
		t.Fatal("nil saved link owner accepted")
	}
	if _, err := NewWAPLinkImageEditorModelStore(scope, store.link, nil); err == nil {
		t.Fatal("nil MainBll accepted")
	}
	var absent *WAPLinkImageEditorModelStore
	if _, err := absent.Load(context.Background()); !errors.Is(err, auth.ErrWAPLinkImageEditorScope) {
		t.Fatal(err)
	}
	if _, err := store.Load(nil); !errors.Is(err, auth.ErrWAPLinkImageEditorScope) {
		t.Fatal(err)
	}
	if err := store.WriteFiles(nil, scope, legacy.Text{}); !errors.Is(err, auth.ErrWAPLinkImageEditorScope) {
		t.Fatal(err)
	}
}

func TestWAPLinkImageEditorModelStoreDeleteFileFailureRetainsNormalSQLReturn(t *testing.T) {
	store, link, main, scope := imageEditorStoreFixture(t)
	expectWAPLinkLatestModelGuard(link)
	link.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(latestWAPLinkModelRows(linkLatestModelColumns, "old.png", "a.png|b.png|", "/target.html"))
	editor, err := auth.LoadWAPLinkImageEditorModel(scope, func(int64) (*auth.WAPLinkModel, error) { return store.Load(context.Background()) })
	if err != nil {
		t.Fatal(err)
	}
	expectLinkAdminDelGuard(main)
	main.ExpectExec(regexp.QuoteMeta(linkImageEditorFilesSQL)).WithArgs("|b.png|", int64(1000), int64(73)).WillReturnResult(sqlmock.NewResult(0, 1))
	failure := errors.New("rooted DeleteFile failed after SQL")
	r, err := editor.DeletePath(legacy.TextFromString("a.png"), auth.WAPLinkImageEditorModelSteps{WriteFiles: func(s auth.WAPLinkImageEditorScope, v legacy.Text) error {
		return store.WriteFiles(context.Background(), s, v)
	}, DeleteFile: func(legacy.Text) error {
		if err := main.ExpectationsWereMet(); err != nil {
			t.Fatal("file deletion preceded SQL", err)
		}
		return failure
	}})
	if !errors.Is(err, failure) || r.Model.File.String() != "|b.png|" || !reflect.DeepEqual(r.Effects, []auth.WAPLinkImageEditorEffect{{Stage: "write-files", Attempted: true, Returned: true}, {Stage: "delete-file", Attempted: true}}) {
		t.Fatal(r, err)
	}
}

func TestWAPLinkImageEditorFilesSQLFailuresAndCountDomain(t *testing.T) {
	for _, stage := range []string{"guard", "exec", "rows", "overflow"} {
		t.Run(stage, func(t *testing.T) {
			store, _, main, scope := imageEditorStoreFixture(t)
			failure := errors.New(stage)
			if stage == "guard" {
				main.ExpectQuery(regexp.QuoteMeta(linkViewWriteSessionSQL)).WillReturnError(failure)
			} else {
				expectLinkAdminDelGuard(main)
				expect := main.ExpectExec(regexp.QuoteMeta(linkImageEditorFilesSQL)).WithArgs("", int64(1000), int64(73))
				switch stage {
				case "exec":
					expect.WillReturnError(failure)
				case "rows":
					expect.WillReturnResult(sqlmock.NewErrorResult(failure))
				case "overflow":
					expect.WillReturnResult(sqlmock.NewResult(0, math.MaxInt32+1))
				}
			}
			err := store.WriteFiles(context.Background(), scope, legacy.Text{})
			if stage == "overflow" {
				if err == nil {
					t.Fatal("overflow accepted")
				}
			} else if !errors.Is(err, failure) {
				t.Fatal(err)
			}
		})
	}
}
