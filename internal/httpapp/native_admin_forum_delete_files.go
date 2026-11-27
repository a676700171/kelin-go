package httpapp

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// root is the main lifetime owner's real site root, not immutable resourceRoot,
// a posted directory, or an independently reopened filesystem namespace.
type NativeAdminForumDeleteFileOwner struct {
	root     *os.Root
	settings *legacy.AppSettings
	matching auth.WAPCultureSteps
}

func NewNativeAdminForumDeleteFileOwner(root *os.Root, settings *legacy.AppSettings, matching auth.WAPCultureSteps) (*NativeAdminForumDeleteFileOwner, error) {
	if root == nil || settings == nil || matching.IndexOf == nil || matching.StartsWith == nil {
		return nil, auth.ErrNativeAdminForumDelete
	}
	return &NativeAdminForumDeleteFileOwner{root: root, settings: settings, matching: matching}, nil
}
func nativeAdminForumDeleteFileName(raw string, absoluteUpload bool) (string, error) {
	if strings.ContainsAny(raw, "\x00:") {
		return "", auth.ErrNativeAdminForumDelete
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	name := path.Join("bbs", strings.TrimLeft(raw, "/"))
	if absoluteUpload {
		name = path.Clean(strings.TrimLeft(raw, "/"))
	}
	if name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) {
		return "", auth.ErrNativeAdminForumDelete
	}
	return filepath.FromSlash(name), nil
}
func (f *NativeAdminForumDeleteFileOwner) DeleteNativeAdminForumFiles(ctx context.Context, a auth.NativeAdminForumDeleteAdmission, files []string, authorizer auth.NativeAdminForumDeleteAuthorizer) (out auth.NativeAdminForumDeleteFilesReceipt, err error) {
	if f == nil || f.root == nil || f.settings == nil || ctx == nil || !a.Valid() || a.ActorRole != "00" || nativeAdminGlobalForumMissing(authorizer) {
		return out, auth.ErrNativeAdminForumDelete
	}
	return f.deleteNativeAdminForumFiles(ctx, files, func(ctx context.Context) error { return authorizer.RevalidateNativeAdminForumDelete(ctx, a) })
}

// Callers retain their own typed admission while sharing the physical root.
func (f *NativeAdminForumDeleteFileOwner) deleteNativeAdminForumFiles(ctx context.Context, files []string, revalidate func(context.Context) error) (out auth.NativeAdminForumDeleteFilesReceipt, err error) {
	if f == nil || f.root == nil || f.settings == nil || ctx == nil || revalidate == nil {
		return out, auth.ErrNativeAdminForumDelete
	}
	// Each DAL book_file is appended with a trailing '|'; embedded separators
	// and the trailing empty segment are preserved in the original order.
	paths := strings.Split(strings.Join(files, "|")+"|", "|")
	for _, raw := range paths {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		value := legacy.TextFromString(raw)
		lower, err := legacy.CLRLowerZhCN(value)
		if err != nil {
			return out, err
		}
		httpIndex, err := f.matching.IndexOf(lower, legacy.TextFromString("http"))
		if err != nil {
			return out, err
		}
		dot, err := f.matching.IndexOf(value, legacy.TextFromString("."))
		if err != nil {
			return out, err
		}
		if httpIndex >= 0 || dot <= 0 {
			continue
		}
		absolute, err := f.matching.StartsWith(value, legacy.TextFromString("/UploadFiles"))
		if err != nil {
			return out, err
		}
		name, err := nativeAdminForumDeleteFileName(raw, absolute)
		if err != nil {
			return out, err
		}
		stat, err := f.root.Stat(name)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) || err == nil && stat.IsDir() {
			continue
		}
		if err != nil {
			return out, err
		}
		parts := strings.Split(raw, ".")
		ext, err := legacy.CLRLowerZhCN(legacy.TextFromString(parts[len(parts)-1]))
		if err != nil {
			return out, err
		}
		denied, err := f.settings.GetAppString(legacy.TextFromString("KL_NotDownAndUpload"))
		if err != nil {
			return out, err
		}
		denied, err = legacy.CLRLowerZhCN(denied)
		if err != nil {
			return out, err
		}
		blocked, err := f.matching.IndexOf(denied, ext)
		if err != nil {
			return out, err
		}
		if blocked >= 0 {
			// BasePage (not PageWap): even role00 stops remaining file deletion,
			// but does not throw; DelRecords proceeds with all three DB deletes.
			out.StoppedByExtension, out.Confirmed = true, true
			return out, nil
		}
		if err := revalidate(ctx); err != nil {
			return out, err
		}
		out.Attempted = true
		if err := f.root.Remove(name); err != nil {
			return out, err
		}
		out.Deleted++
		if _, err := f.root.Stat(name); !errors.Is(err, os.ErrNotExist) {
			return out, errors.Join(err, auth.ErrNativeAdminForumDelete)
		}
		if err := revalidate(ctx); err != nil {
			return out, err
		}
	}
	out.Confirmed = true
	return out, nil
}
