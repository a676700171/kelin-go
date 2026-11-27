package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func imageEditorModelFixture(t *testing.T) (*WAPLinkImageEditorModel, *WAPLinkModel, WAPLinkImageEditorScope) {
	t.Helper()
	x := legacy.TextFromString
	scope := WAPLinkImageEditorScope{SiteID: 1000, ClassID: 8, ActorID: 42, LinkID: 73}
	book := &WAPLinkModel{ID: 73, UserID: 1000, ClassID: 8, MakerID: 9, Title: x("title"), Author: x("author"), Pub: x("https://site.test"), Content: x("content"), Image: x("old.png"), File: x("one.png|two.png"), RedirectURL: x("/target.html")}
	m, err := LoadWAPLinkImageEditorModel(scope, func(id int64) (*WAPLinkModel, error) {
		if id != 73 {
			t.Fatal(id)
		}
		return book, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m, book, scope
}

func TestWAPLinkImageEditorLoadRejectsForeignOrIncompleteLatestRecord(t *testing.T) {
	_, original, scope := imageEditorModelFixture(t)
	for _, change := range []func(*WAPLinkModel){func(m *WAPLinkModel) { m.ID++ }, func(m *WAPLinkModel) { m.UserID++ }, func(m *WAPLinkModel) { m.ClassID++ }, func(m *WAPLinkModel) { m.Image = nil }, func(m *WAPLinkModel) { m.File = nil }, func(m *WAPLinkModel) { m.RedirectURL = nil }} {
		book := *original
		change(&book)
		if _, err := LoadWAPLinkImageEditorModel(scope, func(int64) (*WAPLinkModel, error) { return &book, nil }); !errors.Is(err, ErrWAPLinkImageEditorScope) {
			t.Fatal(err)
		}
	}
	bad := scope
	bad.SiteID = 0
	if _, err := LoadWAPLinkImageEditorModel(bad, func(int64) (*WAPLinkModel, error) { t.Fatal("invalid scope reached storage"); return nil, nil }); !errors.Is(err, ErrWAPLinkImageEditorScope) {
		t.Fatal(err)
	}
	if _, err := LoadWAPLinkImageEditorModel(scope, nil); !errors.Is(err, ErrWAPLinkPending) {
		t.Fatal(err)
	}
	if _, err := LoadWAPLinkImageEditorModel(scope, func(int64) (*WAPLinkModel, error) { return nil, nil }); !errors.Is(err, ErrWAPLinkImageEditorScope) {
		t.Fatal(err)
	}
}

func TestWAPLinkImageEditorDeleteUsesSubstringAndWritesBeforeFile(t *testing.T) {
	m, original, scope := imageEditorModelFixture(t)
	m.book.File = legacy.TextFromString("a.png|ba.png|a.png")
	var events []string
	p := WAPLinkImageEditorModelSteps{
		WriteFiles: func(got WAPLinkImageEditorScope, files legacy.Text) error {
			if got != scope || files.String() != "|b|" {
				t.Fatal(got, files)
			}
			events = append(events, "write")
			files[0] = 'x'
			return nil
		},
		DeleteFile: func(value legacy.Text) error { events = append(events, "delete:"+value.String()); return nil },
	}
	r, err := m.DeletePath(legacy.TextFromString("a.png"), p)
	if err != nil || !reflect.DeepEqual(events, []string{"write", "delete:a.png"}) || r.Model.File.String() != "|b|" || r.Model.MakerID != 9 || original.File.String() != "one.png|two.png" {
		t.Fatal(r, events, err)
	}
	if len(r.Effects) != 2 || !r.Effects[0].Returned || !r.Effects[1].Returned {
		t.Fatal(r.Effects)
	}
	if _, err := m.DeletePath(legacy.TextFromString("a.png"), p); !errors.Is(err, ErrWAPLinkImageEditorScope) {
		t.Fatal("stale mutation replayed", err)
	}
}

func TestWAPLinkImageEditorDeleteFailureRetainsAttemptedPrefix(t *testing.T) {
	for _, fail := range []string{"write", "delete"} {
		t.Run(fail, func(t *testing.T) {
			m, _, _ := imageEditorModelFixture(t)
			failure := errors.New(fail)
			deletes := 0
			p := WAPLinkImageEditorModelSteps{WriteFiles: func(WAPLinkImageEditorScope, legacy.Text) error {
				if fail == "write" {
					return failure
				}
				return nil
			}, DeleteFile: func(legacy.Text) error { deletes++; return failure }}
			r, err := m.DeletePath(legacy.TextFromString("one.png"), p)
			if !errors.Is(err, failure) || r.Model.File.String() != "|two.png" || r.Effects[len(r.Effects)-1].Returned {
				t.Fatal(r, err)
			}
			if fail == "write" && (deletes != 0 || len(r.Effects) != 1) || fail == "delete" && (deletes != 1 || !r.Effects[0].Returned) {
				t.Fatal(deletes, r.Effects)
			}
		})
	}
}

func TestWAPLinkImageEditorUploadInfoAndLockKeepPriorUploadEffects(t *testing.T) {
	for _, info := range []string{"NOTSPACE", "MAXFILE", "EXTERR", ""} {
		t.Run(info, func(t *testing.T) {
			m, _, _ := imageEditorModelFixture(t)
			locks := 0
			r, err := m.FinishUpload(legacy.TextFromString("1"), legacy.TextFromString("new.png"), legacy.TextFromString(info), WAPLinkImageEditorModelSteps{Lock: func(WAPLinkImageEditorScope) (int64, error) { locks++; return 0, nil }, DeleteFile: func(legacy.Text) error { t.Fatal("blocked flow deleted image"); return nil }, Update: func(WAPLinkImageEditorScope, *WAPLinkModel) error { t.Fatal("blocked flow updated record"); return nil }})
			want, effects := info, 0
			if info == "" {
				want, effects = "LOCK", 1
			}
			if err != nil || r.INFO.String() != want || len(r.Effects) != effects || locks != effects || r.Model.Image.String() != "old.png" {
				t.Fatal(r, locks, err)
			}
		})
	}
}

func TestWAPLinkImageEditorUploadTypesPreserveOtherFieldsAndSourceSeparators(t *testing.T) {
	for _, types := range []string{"1", "2", ""} {
		t.Run(types, func(t *testing.T) {
			m, original, scope := imageEditorModelFixture(t)
			var events []string
			p := WAPLinkImageEditorModelSteps{Lock: func(got WAPLinkImageEditorScope) (int64, error) {
				if got != scope {
					t.Fatal(got)
				}
				events = append(events, "lock")
				return -1, nil
			}, DeleteFile: func(value legacy.Text) error { events = append(events, "delete:"+value.String()); return nil }, Update: func(got WAPLinkImageEditorScope, model *WAPLinkModel) error {
				if got != scope || model.Title.String() != "title" || model.RedirectURL.String() != "/target.html" || model.MakerID != 42 {
					t.Fatal(got, model)
				}
				events = append(events, "update")
				model.Title[0] = 'X'
				return nil
			}}
			r, err := m.FinishUpload(legacy.TextFromString(types), legacy.TextFromString("new.png|"), legacy.Text{}, p)
			want := []string{"lock", "update"}
			image, files := "old.png", "one.png|two.png|new.png|"
			if types == "1" {
				want = []string{"lock", "delete:old.png", "update"}
				image, files = "new.png|", "one.png|two.png"
			}
			if err != nil || r.INFO.String() != "OK" || !reflect.DeepEqual(events, want) || r.Model.Image.String() != image || r.Model.File.String() != files || r.Model.Title.String() != "title" || original.Image.String() != "old.png" || original.MakerID != 9 {
				t.Fatal(r, events, err)
			}
		})
	}
}

func TestWAPLinkImageEditorNoFilesStillRunsLockAndSourceMutation(t *testing.T) {
	for _, types := range []string{"1", "2"} {
		m, _, _ := imageEditorModelFixture(t)
		deletes := 0
		r, err := m.FinishUpload(legacy.TextFromString(types), legacy.Text{}, legacy.Text{}, WAPLinkImageEditorModelSteps{Lock: func(WAPLinkImageEditorScope) (int64, error) { return -1, nil }, DeleteFile: func(legacy.Text) error { deletes++; return nil }, Update: func(WAPLinkImageEditorScope, *WAPLinkModel) error { return nil }})
		if err != nil || r.INFO.String() != "OK" {
			t.Fatal(r, err)
		}
		if types == "1" && (deletes != 1 || len(r.Model.Image) != 0 || r.Model.File.String() != "one.png|two.png") || types == "2" && (deletes != 0 || r.Model.File.String() != "one.png|two.png|") {
			t.Fatal(types, r, deletes)
		}
	}
}

func TestWAPLinkImageEditorOldImageFailureAndUpdateFailureDoNotCompensate(t *testing.T) {
	for _, stage := range []string{"delete-old-image", "update-latest"} {
		t.Run(stage, func(t *testing.T) {
			m, _, _ := imageEditorModelFixture(t)
			failure := errors.New(stage)
			updates := 0
			r, err := m.FinishUpload(legacy.TextFromString("1"), legacy.TextFromString("new.png"), legacy.Text{}, WAPLinkImageEditorModelSteps{Lock: func(WAPLinkImageEditorScope) (int64, error) { return -1, nil }, DeleteFile: func(legacy.Text) error {
				if stage == "delete-old-image" {
					return failure
				}
				return nil
			}, Update: func(WAPLinkImageEditorScope, *WAPLinkModel) error { updates++; return failure }})
			if !errors.Is(err, failure) || r.INFO.String() != "" || r.Effects[len(r.Effects)-1].Returned {
				t.Fatal(r, err)
			}
			if stage == "delete-old-image" && (updates != 0 || r.Model.Image.String() != "old.png") || stage == "update-latest" && (updates != 1 || r.Model.Image.String() != "new.png" || !r.Effects[1].Returned) {
				t.Fatal(r, updates)
			}
		})
	}
}

func TestWAPLinkImageEditorMissingSeamsAndNullInputsNeverWrite(t *testing.T) {
	m, _, _ := imageEditorModelFixture(t)
	if _, err := m.DeletePath(nil, WAPLinkImageEditorModelSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := m.DeletePath(legacy.Text{}, WAPLinkImageEditorModelSteps{}); !errors.Is(err, ErrWAPLinkPending) {
		t.Fatal(err)
	}
	if _, err := m.DeletePath(legacy.TextFromString("x"), WAPLinkImageEditorModelSteps{}); !errors.Is(err, ErrWAPLinkPending) {
		t.Fatal(err)
	}
	if _, err := m.FinishUpload(nil, nil, legacy.Text{}, WAPLinkImageEditorModelSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	r, err := m.FinishUpload(nil, legacy.Text{}, legacy.Text{}, WAPLinkImageEditorModelSteps{})
	if !errors.Is(err, ErrWAPLinkPending) || len(r.Effects) != 0 {
		t.Fatal(r, err)
	}
}
