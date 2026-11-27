package httpapp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestWAPAlbumUploadStorageLazyAndSuppliedCallbacks(t *testing.T) {
	x := legacy.TextFromString
	resolves, initializes := 0, 0
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("must stay lazy")
	}}, WAPCache: &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) {
		initializes++
		return nil, errors.New("must stay lazy")
	}}}
	var calls []string
	old := errors.New("supplied classifier")
	owner := &struct{}{}
	p := f.bindAlbumUploadStorage(context.Background(), auth.NewWAPAlbumUploadState(nil, nil), auth.WAPAlbumUploadPageSteps{
		NewClasses: func(legacy.Text) (any, error) { calls = append(calls, "new-classes"); return owner, nil },
		Classes: func(any, int64, legacy.Text) ([]*auth.WAPClassModel, error) {
			calls = append(calls, "classes")
			return nil, nil
		},
		NewSubjects: func(legacy.Text) (any, error) { calls = append(calls, "new-subjects"); return owner, nil },
		Subjects: func(any, auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumSubject, error) {
			calls = append(calls, "subjects")
			return nil, nil
		},
		NewAlbum:    func(legacy.Text) (any, error) { calls = append(calls, "new-album"); return owner, nil },
		Insert:      func(any, *auth.WAPAlbumBook) (int32, error) { calls = append(calls, "insert"); return 42, nil },
		UpdateSpace: func(legacy.Text, int64) error { calls = append(calls, "space"); return nil },
		Log:         func(auth.WAPAlbumUploadLog) error { calls = append(calls, "log"); return nil },
		IsPending:   func(err error) bool { return errors.Is(err, old) },
	})
	for _, construct := range []func(legacy.Text) (any, error){p.NewClasses, p.NewSubjects, p.NewAlbum} {
		got, err := construct(x("saved"))
		if err != nil || got != owner {
			t.Fatal(got, err)
		}
	}
	if _, err := p.Classes(owner, 1000, x("album/index.aspx")); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Subjects(owner, auth.WAPMyAlbumQuery{}); err != nil {
		t.Fatal(err)
	}
	if id, err := p.Insert(owner, nil); err != nil || id != 42 {
		t.Fatal(id, err)
	}
	if err := p.UpdateSpace(nil, 1); err != nil {
		t.Fatal(err)
	}
	if err := p.Log(auth.WAPAlbumUploadLog{}); err != nil {
		t.Fatal(err)
	}
	if resolves != 0 || initializes != 0 || !slices.Equal(calls, []string{"new-classes", "new-subjects", "new-album", "classes", "subjects", "insert", "space", "log"}) || !p.IsPending(old) {
		t.Fatal("supplied callbacks replaced or eagerly initialized", calls, resolves, initializes)
	}
}

func TestWAPAlbumUploadStorageSavedSubjectsBothProfiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			resolves := 0
			r := &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				if instance.String() != "saved-controller" {
					t.Fatal(instance)
				}
				return &repository.WAPBLLConnection{CommandDB: db}, nil
			}}
			p := (LegacyFlow{WAPBLL: r, ReferencePostTemplate: reference}).bindAlbumUploadStorage(context.Background(), nil, auth.WAPAlbumUploadPageSteps{})
			if resolves != 0 {
				t.Fatal("constructor moved to bind")
			}
			x := legacy.TextFromString
			owner, err := p.NewSubjects(x("saved-controller"))
			if err != nil || resolves != 1 {
				t.Fatal(owner, resolves, err)
			}
			r.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
				t.Fatal("subject re-resolved")
				return nil, nil
			}
			q := auth.WAPMyAlbumQuery{ReferenceTemplate: reference, PageSize: 100, PageIndex: 1, TotalCount: 100,
				Fields: x("*"), OrderField: x("ordernum"), Where: x(" siteid = 1000 and userid=42")}
			query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap_albumSubject` WHERE `siteid`=? AND `userid`=? ORDER BY `ordernum` ASC,`HangBiaoShi` ASC LIMIT ?) AS album_inner ORDER BY `ordernum` DESC,`HangBiaoShi` DESC LIMIT ?) AS album_outer ORDER BY `ordernum` ASC,`HangBiaoShi` ASC"
			mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000), int64(42), int64(100), int64(100)).WillReturnRows(sqlmock.NewRows([]string{"subjectname", "ordernum", "id"}).AddRow("saved", 2, 9)).RowsWillBeClosed()
			got, err := p.Subjects(owner, q)
			if err != nil || len(got) != 1 || got[0].ID != 9 || got[0].Name.String() != "saved" {
				t.Fatal(got, err)
			}
			q.Where = x(" siteid = 1000  and userid=42")
			if _, err := p.Subjects(owner, q); !p.IsPending(err) {
				t.Fatal("old S double-space predicate admitted", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPAlbumUploadStorageSavedClassOwner(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	resolves := 0
	r := &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if instance.String() != "saved-class" {
			t.Fatal(instance)
		}
		return &repository.WAPBLLConnection{CommandDB: db}, nil
	}}
	p := (LegacyFlow{WAPBLL: r}).bindAlbumUploadStorage(context.Background(), nil, auth.WAPAlbumUploadPageSteps{})
	x := legacy.TextFromString
	owner, err := p.NewClasses(x("saved-class"))
	if err != nil || resolves != 1 {
		t.Fatal(owner, resolves, err)
	}
	r.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) { t.Fatal("class re-resolved"); return nil, nil }
	mock.ExpectQuery("^SELECT c\\.classid,.* WHERE c\\.userid=\\? ORDER BY c\\.`rank` ASC$").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}).AddRow(886, "community", 3, "album", "album/index.aspx", 2, 7)).RowsWillBeClosed()
	got, err := p.Classes(owner, 1000, x("album/index.aspx"))
	if err != nil || len(got) != 1 || got[0].ClassID != 886 || got[0].Name.String() != "community" {
		t.Fatal(got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAlbumUploadStorageInterleavedSavedOwners(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			x := legacy.TextFromString
			connections := map[string]*repository.WAPBLLConnection{}
			mocks := map[string]sqlmock.Sqlmock{}
			failures := map[string]error{}
			for _, name := range []string{"A", "B"} {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				connections[name], mocks[name], failures[name] = &repository.WAPBLLConnection{CommandDB: db}, mock, errors.New("Add owner "+name)
			}
			var resolves []string
			r := &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves = append(resolves, name.String())
				return connections[name.String()], nil
			}}
			p := (LegacyFlow{WAPBLL: r, ReferencePostTemplate: reference}).bindAlbumUploadStorage(context.Background(), nil, auth.WAPAlbumUploadPageSteps{})
			subjectOwners, albumOwners := map[string]any{}, map[string]any{}
			for _, name := range []string{"A", "B"} {
				var err error
				subjectOwners[name], err = p.NewSubjects(x(name))
				if err != nil {
					t.Fatal(err)
				}
				albumOwners[name], err = p.NewAlbum(x(name))
				if err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(resolves, []string{"A", "A", "B", "B"}) {
				t.Fatal(resolves)
			}
			r.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
				t.Fatal("interleaved owner refreshed")
				return nil, nil
			}
			q := auth.WAPMyAlbumQuery{ReferenceTemplate: reference, PageSize: 100, PageIndex: 1, TotalCount: 100,
				Fields: x("*"), OrderField: x("ordernum"), Where: x(" siteid = 1000 and userid=42")}
			for _, name := range []string{"B", "A"} {
				mocks[name].ExpectQuery("^SELECT \\* FROM \\(SELECT \\* FROM \\(SELECT \\* FROM `wap_albumSubject`").WithArgs(int64(1000), int64(42), int64(100), int64(100)).WillReturnRows(sqlmock.NewRows([]string{"subjectname", "ordernum", "id"}).AddRow(name, 1, 9)).RowsWillBeClosed()
				got, err := p.Subjects(subjectOwners[name], q)
				if err != nil || len(got) != 1 || got[0].Name.String() != name {
					t.Fatal("interleaved subject owner", name, got, err)
				}
				mocks[name].ExpectQuery("^SELECT @@session\\.sql_mode,").WillReturnError(failures[name])
				if _, err := p.Insert(albumOwners[name], &auth.WAPAlbumBook{Date: legacy.CLRDateTimeValue{Ticks: 639036000000000000}}); !errors.Is(err, failures[name]) {
					t.Fatal("interleaved Add owner", name, err)
				}
			}
			for _, mock := range mocks {
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestWAPAlbumUploadStorageSavedAddAndOrdinaryOverflow(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			resolves := 0
			r := &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				if instance.String() != "saved-add" {
					t.Fatal(instance)
				}
				return &repository.WAPBLLConnection{CommandDB: db}, nil
			}}
			p := (LegacyFlow{WAPBLL: r, ReferencePostTemplate: reference}).bindAlbumUploadStorage(context.Background(), nil, auth.WAPAlbumUploadPageSteps{})
			owner, err := p.NewAlbum(legacy.TextFromString("saved-add"))
			if err != nil || resolves != 1 {
				t.Fatal(owner, resolves, err)
			}
			r.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) { t.Fatal("Add re-resolved"); return nil, nil }
			item := &auth.WAPAlbumBook{IsCheck: math.MaxInt16 + 1, Date: legacy.CLRDateTimeValue{Ticks: 639036000000000000}}
			if _, err := p.Insert(owner, item); !errors.Is(err, legacy.ErrCLROverflow) || p.IsPending(err) {
				t.Fatal("ordinary provider overflow reclassified", err)
			}
			item.IsCheck = 0
			failure := errors.New("saved Add guard reached")
			mock.ExpectQuery("^SELECT @@session\\.sql_mode,").WillReturnError(failure)
			if _, err := p.Insert(owner, item); !errors.Is(err, failure) || p.IsPending(err) {
				t.Fatal("saved Add path not reached", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPAlbumUploadStoragePendingAndUnfinishedBoundaries(t *testing.T) {
	p := (LegacyFlow{}).bindAlbumUploadStorage(context.Background(), nil, auth.WAPAlbumUploadPageSteps{})
	if p.MapPath != nil || p.DirectoryExists != nil || p.CreateDirectory != nil || p.FileExtension != nil || p.SaveAs != nil || p.Thumbnail != nil || p.Watermark != nil || p.ActionUserDo != nil || p.ExceptionText != nil || p.Now != nil {
		t.Fatal("unfinished callbacks replaced with no-op/success")
	}
	if _, err := p.NewClasses(nil); !p.IsPending(err) {
		t.Fatal(err)
	}
	if _, err := p.NewSubjects(nil); !p.IsPending(err) {
		t.Fatal(err)
	}
	if _, err := p.NewAlbum(nil); !p.IsPending(err) {
		t.Fatal(err)
	}
	if _, err := p.Classes(&struct{}{}, 1000, nil); !p.IsPending(err) {
		t.Fatal(err)
	}
	if _, err := p.Subjects(&struct{}{}, auth.WAPMyAlbumQuery{}); !p.IsPending(err) {
		t.Fatal(err)
	}
	if _, err := p.Insert(&struct{}{}, nil); !p.IsPending(err) {
		t.Fatal(err)
	}
	for _, err := range []error{auth.ErrWAPAlbumUploadPending, auth.ErrWAPReferenceUserInfoPending, auth.ErrWAPUserVisitDALPending, repository.ErrWAPUserPersonalWritePending, repository.ErrWAPClassPathPending, auth.ErrWAPMyAlbumPending, auth.ErrWAPAlbumBookViewPending} {
		if !p.IsPending(fmt.Errorf("wrapped: %w", err)) {
			t.Fatal(err)
		}
	}
}

func TestWAPAlbumUploadStorageLoaderInstallsTransportBeforeAccounting(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			generated, resolves := 0, 0
			f := albumUploadHTTPRuntime(t, reference, &generated, &resolves)
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
			t.Cleanup(func() { h.CloseAlbumUpload() })
			s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil)
			marker := errors.New("loader hook reached")
			called := false
			err := f.dispatchAlbumUploadHTTP(h, s, auth.WAPAlbumUploadPageSteps{}, &wapAlbumUploadHTTPHooks{
				Load: func(cur *auth.WAPAlbumUploadState, _ auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) error {
					called = true
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || resolves != 0 || p.ReferenceTemplate != reference || p.NewClasses == nil || p.Classes == nil || p.NewSubjects == nil || p.Subjects == nil || p.NewAlbum == nil || p.Insert == nil || p.UpdateSpace == nil || p.Log == nil || p.Files == nil || p.IsPending == nil {
						t.Fatal("storage not installed lazily into actual loader")
					}
					if !p.IsPending(ErrWAPHomepageResponseEnded) || !p.IsPending(ErrWAPHomepageHTTPPending) || !p.IsPending(repository.ErrWAPClassPathPending) {
						t.Fatal("transport End/Pending classifier lost during storage/accounting binding")
					}
					if p.MapPath != nil || p.SaveAs != nil || p.Thumbnail != nil || p.Watermark != nil || p.ActionUserDo != nil || h.uploadSpool != nil {
						t.Fatal("loader invented unfinished effects or parsed body early")
					}
					return marker
				},
				Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
					t.Fatal("render after load failure")
					return false, nil
				},
			})
			if !called || !errors.Is(err, marker) || resolves != 0 || generated != 1 {
				t.Fatal(err, called, resolves, generated)
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}
