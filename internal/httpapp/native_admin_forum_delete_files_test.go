package httpapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type forumDeleteFilesTestAuthority struct{ checks int }

func (*forumDeleteFilesTestAuthority) AuthorizeNativeAdminForumDeleteBatch(context.Context, auth.NativeAdminForumDeleteRequest) (auth.NativeAdminForumDeleteAdmission, error) {
	return auth.NativeAdminForumDeleteAdmission{}, auth.ErrNativeAdminForumDelete
}
func (*forumDeleteFilesTestAuthority) AuthorizeNativeAdminForumDeleteItem(context.Context, int, int64) (auth.NativeAdminForumDeleteAdmission, error) {
	return auth.NativeAdminForumDeleteAdmission{}, auth.ErrNativeAdminForumDelete
}
func (a *forumDeleteFilesTestAuthority) RevalidateNativeAdminForumDelete(context.Context, auth.NativeAdminForumDeleteAdmission) error {
	a.checks++
	return nil
}
func forumDeleteFilesTestOwner(t *testing.T, denied string) (*NativeAdminForumDeleteFileOwner, string) {
	t.Helper()
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "bbs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(directory, "UploadFiles"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil }}
	owner, err := NewNativeAdminForumDeleteFileOwner(root, nativePageTestSettings(t, map[string]string{"KL_NotDownAndUpload": denied}), matching)
	if err != nil {
		t.Fatal(err)
	}
	return owner, directory
}
func TestNativeAdminForumDeleteFilesLatestBasePageOrderAbsoluteUploadAnd00Stop(t *testing.T) {
	owner, directory := forumDeleteFilesTestOwner(t, "exe")
	for _, name := range []string{"bbs/one.jpg", "UploadFiles/two.jpg", "bbs/block.exe", "bbs/later.jpg"} {
		if err := os.WriteFile(filepath.Join(directory, filepath.FromSlash(name)), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := auth.NativeAdminForumDeleteAdmission{ScopeSiteID: 7, ActorID: 8, ActorSiteID: 9, OwnerID: 7, ActorRole: "00", Index: 0, PostID: 71}
	authority := &forumDeleteFilesTestAuthority{}
	r, err := owner.DeleteNativeAdminForumFiles(context.Background(), a, []string{"one.jpg", "/UploadFiles/two.jpg", "http://remote/file.jpg", "block.exe", "later.jpg"}, authority)
	if err != nil || !r.Confirmed || !r.StoppedByExtension || r.Deleted != 2 || authority.checks != 4 {
		t.Fatal(r, err, authority.checks)
	}
	for _, name := range []string{"bbs/one.jpg", "UploadFiles/two.jpg"} {
		if _, err := os.Stat(filepath.Join(directory, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Fatal("file not deleted", name, err)
		}
	}
	for _, name := range []string{"bbs/block.exe", "bbs/later.jpg"} {
		if _, err := os.Stat(filepath.Join(directory, filepath.FromSlash(name))); err != nil {
			t.Fatal("00 blocked extension did not stop following files", name, err)
		}
	}
}
func TestNativeAdminForumDeleteFilesMissingShortAndUnsafeNamesAreNotFakeDeletes(t *testing.T) {
	owner, _ := forumDeleteFilesTestOwner(t, "exe")
	authority := &forumDeleteFilesTestAuthority{}
	a := auth.NativeAdminForumDeleteAdmission{ScopeSiteID: 7, ActorID: 8, ActorSiteID: 9, OwnerID: 7, ActorRole: "00", Index: 0, PostID: 71}
	r, err := owner.DeleteNativeAdminForumFiles(context.Background(), a, []string{"        ", "missing.jpg", ".jpg", "https://remote/a.jpg"}, authority)
	if err != nil || !r.Confirmed || r.Attempted || r.Deleted != 0 {
		t.Fatal(r, err)
	}
	for _, name := range []string{"../../outside.jpg", "C:/outside.jpg"} {
		if _, err := nativeAdminForumDeleteFileName(name, false); err == nil {
			t.Fatal("outside admitted site root", name)
		}
	}
}
