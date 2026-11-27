package auth

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPAlbumUploadCountEvaluation(t *testing.T) {
	t.Run("F-condition-rereads-and-exits", func(t *testing.T) {
		f := newAlbumUploadFixture(t, false)
		f.files = append(f.files, &albumUploadTestFile{"second.zip", 1024, 1024})
		calls := 0
		f.p.FileCount = func(any) (int32, error) {
			calls++
			if calls == 1 {
				return 2, nil
			}
			return 1, nil
		}
		if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || calls != 2 || len(f.saves) != 1 || f.s.INFO.String() != "OK" {
			t.Fatal(err, calls, f.saves, f.s.INFO)
		}
	})
	t.Run("F-failed-exit-condition-retains-file-effects", func(t *testing.T) {
		f := newAlbumUploadFixture(t, false)
		boom := errors.New("exit Count failed")
		calls := 0
		f.p.FileCount = func(any) (int32, error) {
			calls++
			if calls == 1 {
				return 1, nil
			}
			return 0, boom
		}
		if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || calls != 2 || f.s.ERROR.String() != boom.Error() || len(f.saves) != 1 || len(f.logs) != 2 || len(f.inserted) != 0 {
			t.Fatal(err, calls, f.s.ERROR, f.events)
		}
	})
	t.Run("S-num-captured-before-count", func(t *testing.T) {
		f := newAlbumUploadFixture(t, true)
		f.files = append(f.files, &albumUploadTestFile{"second.zip", 1024, 1024})
		f.s.Num = 1
		calls := 0
		f.p.FileCount = func(any) (int32, error) {
			calls++
			f.s.Num = 10
			return 2, nil
		}
		if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || calls != 1 || f.s.Num != 10 || len(f.saves) != 1 || f.s.INFO.String() != "OK" {
			t.Fatal(err, calls, f.s.Num, f.saves, f.s.INFO)
		}
	})
}

func TestWAPAlbumUploadFilenameEvaluation(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			f := newAlbumUploadFixture(t, reference)
			calls := 0
			f.p.FileName = func(any) (legacy.Text, error) {
				calls++
				name := "first.jpg"
				if calls == 2 {
					name = "second.zip"
				}
				return legacy.TextFromString(name), nil
			}
			wantCalls, wantExt := 1, "jpg"
			if reference {
				wantCalls, wantExt = 2, "zip"
			}
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || calls != wantCalls || len(f.inserted) != 1 || f.inserted[0].Ext.String() != wantExt {
				t.Fatal(err, calls, f.inserted)
			}
		})
	}
	t.Run("S-empty-first-read-breaks-without-second-read", func(t *testing.T) {
		f := newAlbumUploadFixture(t, true)
		calls := 0
		f.p.FileName = func(any) (legacy.Text, error) {
			calls++
			return legacy.TextFromString(""), nil
		}
		if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || calls != 1 || len(f.saves) != 0 || len(f.inserted) != 1 || slices.Contains(f.events, "extension") || slices.Contains(f.events, "content-length") {
			t.Fatal(err, calls, f.events)
		}
	})
}

func TestWAPAlbumUploadContentLengthEvaluation(t *testing.T) {
	for _, first := range []int64{-1, 0, 1} {
		t.Run(fmt.Sprint(first), func(t *testing.T) {
			f := newAlbumUploadFixture(t, true)
			calls := 0
			f.p.ContentLength = func(any) (int64, error) {
				calls++
				if calls == 1 {
					return first, nil
				}
				return 1025, nil
			}
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			if first <= 0 {
				if calls != 1 || f.s.INFO.String() != "NULL" || len(f.saves) != 0 || len(f.inserted) != 0 {
					t.Fatal(calls, f.s.INFO, f.events)
				}
				return
			}
			if calls != 2 || len(f.inserted) != 1 || f.inserted[0].Size.String() != "2" || !slices.Equal(f.spaces, []int64{52}) {
				t.Fatal(calls, f.inserted, f.spaces)
			}
		})
	}
	t.Run("S-second-read-error-precedes-space-and-log", func(t *testing.T) {
		f := newAlbumUploadFixture(t, true)
		calls := 0
		f.p.ContentLength = func(any) (int64, error) {
			calls++
			if calls == 1 {
				return 1, nil
			}
			return 0, errors.New("second ContentLength failed")
		}
		if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || calls != 2 || f.s.ERROR.String() != "Operation failed." || len(f.spaces) != 0 || len(f.logs) != 0 || len(f.saves) != 0 {
			t.Fatal(err, calls, f.s.ERROR, f.events)
		}
	})
}

func TestWAPAlbumUploadLogArgumentCapture(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			f := newAlbumUploadFixture(t, reference)
			f.s.Image = x("original-image")
			f.p.ModelNumber = func(owner any, key string) (int64, error) {
				if owner != "site" || key != "isCheck" {
					t.Fatal(owner, key)
				}
				f.s.SiteID, f.s.UserID, f.s.Image = x("changed-site"), x("changed-user"), x("changed-image")
				return 1, nil
			}
			r := wapAlbumUploadRuntime{f.s, f.p}
			r.log(x(".jpg"), 2, f.s.Image)
			if len(f.logs) != 1 || f.logs[0].SiteID.String() != "1000" || f.logs[0].UserID.String() != "42" || f.logs[0].Path.String() != "album/original-image" || f.logs[0].Extension.String() != ".jpg" || f.logs[0].Size.String() != "2" || f.logs[0].IsCheck.String() != "1" {
				t.Fatal(f.logs)
			}
		})
	}
}

func TestWAPAlbumUploadFilenameFilterProfiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			f := newAlbumUploadFixture(t, reference)
			f.s.UserID = legacy.TextFromString("42 ")
			f.p.IsLockUser = func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return -1, nil }
			name := "42 _1213140.jpg"
			if reference {
				name = "42_1213140.jpg"
			}
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || len(f.inserted) != 1 || len(f.saves) != 1 || len(f.thumbs) != 1 {
				t.Fatal(err, f.s.INFO, f.s.ERROR, f.events)
			}
			item := f.inserted[0]
			if item.MakerID != 42 || !strings.HasSuffix(item.File.String(), name+"|") || !strings.HasSuffix(item.Image.String(), "S"+name) || !strings.HasSuffix(f.saves[0], name) || !strings.HasSuffix(f.thumbs[0], "S"+name) {
				t.Fatal(item, f.saves, f.thumbs)
			}
		})
	}
}

func TestWAPAlbumUploadSecondFilenameFailureKeepsPriorExtension(t *testing.T) {
	f := newAlbumUploadFixture(t, true)
	f.files = append(f.files, &albumUploadTestFile{"second.zip", 1024, 1024})
	f.s.Num = 2
	calls := 0
	f.p.FileName = func(file any) (legacy.Text, error) {
		calls++
		if calls == 4 {
			return nil, errors.New("second FileInfo filename failed")
		}
		return legacy.TextFromString(file.(*albumUploadTestFile).name), nil
	}
	if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || calls != 4 || f.s.ERROR.String() != "" || f.s.INFO.String() != "OK" || len(f.saves) != 1 || len(f.inserted) != 1 {
		t.Fatal(err, calls, f.s.INFO, f.s.ERROR, f.events)
	}
	if f.inserted[0].Ext.String() != "jpg" || f.inserted[0].Size.String() != "2" {
		t.Fatal(f.inserted)
	}
}

func TestWAPAlbumUploadLogCheckFailureDoesNotLog(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			f := newAlbumUploadFixture(t, reference)
			boom := errors.New("isCheck getter failed")
			f.p.ModelNumber = func(any, string) (int64, error) { return 0, boom }
			err := func() (err error) {
				defer wapBookActionRecover(&err)
				r := wapAlbumUploadRuntime{f.s, f.p}
				r.log(legacy.TextFromString(".jpg"), 2, f.s.Image)
				return nil
			}()
			if !errors.Is(err, boom) || len(f.logs) != 0 || slices.Contains(f.events, "log") {
				t.Fatal(err, f.logs, f.events)
			}
		})
	}
}
