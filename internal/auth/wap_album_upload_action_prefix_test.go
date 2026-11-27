package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

func TestWAPAlbumUploadActionCommittedPrefix(t *testing.T) {
	run := os.Getenv("KELIN_TEST_UPLOAD_ACTION_RUN")
	if run == "" {
		t.Skip("requires explicit isolated upload Action8 runner")
	}
	if !regexp.MustCompile(`^D:\\kelin-go-runtime\\album-upload-action-[a-f0-9]{32}$`).MatchString(run) {
		t.Fatal("unexpected Action8 run")
	}
	evidence := filepath.Join(run, "auth-evidence")
	if err := os.Mkdir(evidence, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"F-no-action", "S-success", "S-ordinary-failure", "S-custom-pending", "S-builtin-pending", "S-guarded-tip-stop", "S-insert-failure"} {
		t.Run(name, func(t *testing.T) {
			f := newAlbumUploadFixture(t, name != "F-no-action")
			marker := errors.New("action post-commit marker")
			var failure error
			switch name {
			case "S-ordinary-failure", "S-custom-pending", "S-guarded-tip-stop":
				failure = marker
			case "S-builtin-pending":
				failure = ErrWAPReferenceUserInfoPending
			case "S-insert-failure":
				f.fail = "insert"
			}
			f.p.IsPending = func(err error) bool {
				return (name == "S-custom-pending" || name == "S-guarded-tip-stop") && err == marker || name == "S-builtin-pending" && errors.Is(err, ErrWAPReferenceUserInfoPending)
			}
			calls := 0
			f.p.ActionUserDo = func(id int32) error {
				calls++
				if id != 8 || f.s.INFO.String() != "OK" || len(f.inserted) != 1 || f.events[len(f.events)-1] != "insert" {
					t.Fatal("Action8 before insert/INFO", id, f.s.INFO, f.events)
				}
				f.events = append(f.events, "action8")
				return failure
			}
			err := SubmitWAPAlbumUpload(f.s, f.p)
			wantCalls := 1
			if name == "F-no-action" || name == "S-insert-failure" {
				wantCalls = 0
			}
			if calls != wantCalls || len(f.inserted) != 1 || len(f.saves) != 1 || len(f.thumbs) != 1 || len(f.logs) != 2 || len(f.spaces) != 1 {
				t.Fatal("submitted prefix rolled back/retried", calls, f.events)
			}
			if name == "S-insert-failure" {
				if f.s.INFO.String() == "OK" || err != nil || f.s.ERROR.String() != "Operation failed." {
					t.Fatal("failed Add reached action", err, f.s.INFO, f.s.ERROR)
				}
			} else if f.s.INFO.String() != "OK" {
				t.Fatal("committed INFO lost", f.s.INFO)
			}
			if name == "S-custom-pending" || name == "S-builtin-pending" || name == "S-guarded-tip-stop" {
				if err != failure || len(f.s.ERROR) != 0 {
					t.Fatal("guarded action swallowed", err, f.s.ERROR)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if name == "S-ordinary-failure" && f.s.ERROR.String() != "Operation failed." {
				t.Fatal("S ordinary catch changed", f.s.ERROR)
			}
			if calls == 1 && !slices.Equal(f.events[len(f.events)-2:], []string{"insert", "action8"}) {
				t.Fatal("action repeated or order changed", f.events)
			}
			data, err := json.MarshalIndent(map[string]any{"name": name, "action_calls": calls, "insert_callbacks": len(f.inserted), "file_save_callbacks": len(f.saves), "thumbnail_callbacks": len(f.thumbs), "log_callbacks": len(f.logs), "space_callbacks": len(f.spaces), "info": f.s.INFO.String(), "error": f.s.ERROR.String(), "verified": true, "test_failed": t.Failed(), "real_database_tested": false}, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			file, err := os.OpenFile(filepath.Join(evidence, name+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			n, writeErr := file.Write(data)
			closeErr := file.Close()
			if n != len(data) || writeErr != nil || closeErr != nil {
				t.Fatal(writeErr, closeErr)
			}
		})
	}
}
