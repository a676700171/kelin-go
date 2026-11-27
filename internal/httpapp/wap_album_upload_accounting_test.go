package httpapp

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func uploadAccountingHTTPEntry() auth.WAPAlbumUploadLog {
	x := legacy.TextFromString
	return auth.WAPAlbumUploadLog{SiteID: x("1000"), UserID: x("42"), ClassID: x("1"), Title: x("????"), Extension: x(".zip"), Size: x("0"), Path: x("album/upload/file.zip"), IsCheck: x("0")}
}

func TestWAPAlbumUploadAccountingBindingIsLazyAndPreservesCallbacks(t *testing.T) {
	calls := 0
	cache := &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { calls++; return nil, errors.New("must stay lazy") }}
	f := LegacyFlow{WAPCache: cache}
	old := errors.New("existing pending")
	updates, logs := 0, 0
	p := f.bindAlbumUploadAccounting(context.Background(), auth.NewWAPAlbumUploadState(nil, nil), auth.WAPAlbumUploadPageSteps{
		UpdateSpace: func(legacy.Text, int64) error { updates++; return nil }, Log: func(auth.WAPAlbumUploadLog) error { logs++; return nil }, IsPending: func(e error) bool { return errors.Is(e, old) },
	})
	if calls != 0 || p.SaveAs != nil || p.NewAlbum != nil || p.ActionUserDo != nil || !p.IsPending(old) {
		t.Fatal(calls, p)
	}
	if err := p.UpdateSpace(nil, 1); err != nil {
		t.Fatal(err)
	}
	if err := p.Log(uploadAccountingHTTPEntry()); err != nil {
		t.Fatal(err)
	}
	if updates != 1 || logs != 1 || calls != 0 {
		t.Fatal(updates, logs, calls)
	}
}

func TestWAPAlbumUploadAccountingSParsePrecedesStaticInitialization(t *testing.T) {
	calls := 0
	cache := &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { calls++; return nil, errors.New("late init") }}
	f := LegacyFlow{WAPCache: cache, ReferencePostTemplate: true}
	p := f.bindAlbumUploadAccounting(context.Background(), auth.NewWAPAlbumUploadState(nil, nil), auth.WAPAlbumUploadPageSteps{})
	if err := p.UpdateSpace(legacy.TextFromString("1.0"), 1); !errors.Is(err, legacy.ErrCLRFormat) || calls != 0 || p.IsPending(err) {
		t.Fatal(err, calls)
	}
}

func TestWAPAlbumUploadAccountingLogUsesReplacedStaticHandle(t *testing.T) {
	x := legacy.TextFromString
	var owners []*repository.WAPBLLConnection
	var failures []error
	for _, name := range []string{"A", "B"} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
			_ = db.Close()
		})
		failure := errors.New("saved log owner " + name)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')")).WillReturnError(failure)
		owners = append(owners, &repository.WAPBLLConnection{CommandDB: db})
		failures = append(failures, failure)
	}
	resolves := 0
	cache := &auth.WAPCacheRuntime{
		Config: func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "InstanceName" {
				return x("initial"), nil
			}
			return x("0"), nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { resolves++; return owners[0], nil }, Clock: func() (time.Time, error) { return time.Date(2026, 11, 11, 1, 0, 0, 0, time.UTC), nil },
	}
	f := LegacyFlow{WAPCache: cache, WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("log used dynamic InstanceName Resolve")
		return nil, nil
	}}}
	p := f.bindAlbumUploadAccounting(context.Background(), auth.NewWAPAlbumUploadState(nil, nil), auth.WAPAlbumUploadPageSteps{})
	if resolves != 0 {
		t.Fatal("bound too early", resolves)
	}
	if err := cache.SetInstanceName(x("different dynamic name")); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{1, 0} {
		if err := cache.SetConnectionHandle(owners[i]); err != nil {
			t.Fatal(err)
		}
		err := p.Log(uploadAccountingHTTPEntry())
		var wrapper *repository.WAPAlbumUploadLogException
		if !errors.Is(err, failures[i]) || !errors.As(err, &wrapper) || p.IsPending(err) {
			t.Fatal(err)
		}
	}
	if resolves != 1 {
		t.Fatal(resolves)
	}
}

func TestWAPAlbumUploadAccountingLogInitializerFailureOutsideCatch(t *testing.T) {
	failure := errors.New("static initializer")
	cache := &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { return nil, failure }, Connection: func(legacy.Text) (auth.WAPToolConnection, error) { t.Fatal("initializer continued"); return nil, nil }, Clock: func() (time.Time, error) { return time.Time{}, nil }}
	p := (LegacyFlow{WAPCache: cache}).bindAlbumUploadAccounting(context.Background(), auth.NewWAPAlbumUploadState(nil, nil), auth.WAPAlbumUploadPageSteps{})
	entry := uploadAccountingHTTPEntry()
	entry.Extension = nil
	err := p.Log(entry)
	var init *auth.WAPToolInitializationError
	var log *repository.WAPAlbumUploadLogException
	if !errors.Is(err, failure) || !errors.As(err, &init) || errors.As(err, &log) || errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
