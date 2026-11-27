package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeDeleteStartupSiteOwner(t *testing.T) (*os.Root, *legacy.AppSettings, auth.WAPCultureSteps) {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	setting := "exe"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_NotDownAndUpload": &setting})
	if err != nil {
		t.Fatal(err)
	}
	matching := auth.WAPCultureSteps{
		IndexOf:    func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil },
	}
	return root, settings, matching
}

func nativeDeleteStartupForumDDL(t *testing.T) (string, []struct{ table, ddl string }) {
	t.Helper()
	current := nativeDeleteStartupDDLFixture(t)
	data, err := os.ReadFile("testdata/native_admin_forum_delete_schema_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Schema string            `json:"schema"`
		Tables map[string]string `json:"tables"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Schema != "native-admin-forum-delete-readonly-ddl-v1" || len(fixture.Tables) != 3 {
		t.Fatal("missing exact three-table forum capture")
	}
	// Metadata fixture files are captured originals, not declarations inferred
	// from the attachment projection or manufactured for mock acceptance.
	return current["user"], []struct{ table, ddl string }{
		{"user", current["user"]},
		{"wap2_attachment", fixture.Tables["wap2_attachment"]},
		{"wap_bbsre", fixture.Tables["wap_bbsre"]},
		{"wap_bbs", fixture.Tables["wap_bbs"]},
	}
}

func TestNativeAccountForumDeleteStartupCaptureSuccessStillRejectsMissingBinderOwner(t *testing.T) {
	root, settings, matching := nativeDeleteStartupSiteOwner(t)
	userDDL, tables := nativeDeleteStartupForumDDL(t)
	capturePool, captureMock := nativeDeleteStartupReadPool(t)
	nativeDeleteStartupBinding(captureMock)
	nativeDeleteStartupBinding(captureMock)
	for _, table := range tables {
		nativeDeleteStartupTable(captureMock, table.table, table.ddl)
	}
	observed, err := repository.CaptureNativeAdminForumDeleteSchema(context.Background(), capturePool, userDDL)
	if err != nil || observed.UserDDL != userDDL || observed.AttachmentDDL != tables[1].ddl || observed.ReplyDDL != tables[2].ddl {
		t.Fatal("exact forum capture failed before missing binder refusal", err)
	}
	if err := captureMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	pool, mock := nativeDeleteStartupReadPool(t)
	// OpenRead validates the binding; forum capture deliberately revalidates
	// the same lease before its four exact SHOW CREATE reads (three extra tables).
	nativeDeleteStartupBinding(mock)
	nativeDeleteStartupBinding(mock)
	for _, table := range tables {
		nativeDeleteStartupTable(mock, table.table, table.ddl)
	}
	err = installNativeAdminGlobalForumDelete(nil, nil, pool, userDDL, root, settings, matching)
	if !errors.Is(err, auth.ErrNativeAdminForumDelete) {
		t.Fatal("successful capture must not create a binder/service owner", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAccountForumDeleteStartupCaptureFailureStopsAtEveryTable(t *testing.T) {
	for failAt := 0; failAt < 4; failAt++ {
		t.Run(strconv.Itoa(failAt), func(t *testing.T) {
			pool, mock := nativeDeleteStartupReadPool(t)
			root, settings, matching := nativeDeleteStartupSiteOwner(t)
			userDDL, tables := nativeDeleteStartupForumDDL(t)
			failure := errors.New("forum startup table capture unavailable")
			nativeDeleteStartupBinding(mock)
			nativeDeleteStartupBinding(mock)
			for i, table := range tables {
				if i == failAt {
					mock.ExpectQuery("^" + regexp.QuoteMeta("SHOW CREATE TABLE `"+table.table+"`") + "$").WillReturnError(failure)
					break
				}
				nativeDeleteStartupTable(mock, table.table, table.ddl)
			}
			if err := installNativeAdminGlobalForumDelete(nil, nil, pool, userDDL, root, settings, matching); !errors.Is(err, failure) {
				t.Fatal("forum capture failure bypassed or changed", failAt, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAccountForumDeleteNilSiteRootDoesNotCaptureOrInventFiles(t *testing.T) {
	pool, mock := nativeDeleteStartupReadPool(t)
	if err := installNativeAdminGlobalForumDelete(nil, nil, pool, "", nil, nil, auth.WAPCultureSteps{}); err != nil {
		t.Fatal("absent physical file owner should preserve absent forum delete capability", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
