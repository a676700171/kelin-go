package httpapp

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeAdminForumReplyFileExtension = errors.New("original reply file extension policy stopped the command")

type NativeAdminForumRepliesDeleteFileOwner struct {
	root *os.Root
	settings *legacy.AppSettings
	matching auth.WAPCultureSteps
}

func NewNativeAdminForumRepliesDeleteFileOwner(root *os.Root, settings *legacy.AppSettings, matching auth.WAPCultureSteps) (*NativeAdminForumRepliesDeleteFileOwner, error) {
	if root == nil || settings == nil || matching.IndexOf == nil || matching.StartsWith == nil { return nil, auth.ErrNativeAdminForumRepliesPending }
	return &NativeAdminForumRepliesDeleteFileOwner{root:root, settings:settings, matching:matching}, nil
}

func (f *NativeAdminForumRepliesDeleteFileOwner) DeleteNativeAdminForumReplyFiles(ctx context.Context, a auth.NativeAdminForumRepliesAdmission, files []string, authorizer auth.NativeAdminForumRepliesAuthorizer) (out auth.NativeAdminForumDeleteFilesReceipt, err error) {
	if f == nil || f.root == nil || f.settings == nil || ctx == nil || a.Command != "del" || a.Index < 0 || a.ReplyID <= 0 || nativeAdminGlobalForumMissing(authorizer) { return out, auth.ErrNativeAdminForumRepliesPending }
	if err := a.CommandAllowed(); err != nil { return out, err }
	if err := authorizer.RevalidateNativeAdminForumReplies(ctx, a); err != nil { return out, err }
	// GetListVo converts short book_file values before the caller appends '|'.
	// Preserve embedded separators, ascending attachment order and trailing empty.
	for _, raw := range strings.Split(strings.Join(files, "|")+"|", "|") {
		if err := ctx.Err(); err != nil { return out, err }
		value := legacy.TextFromString(raw)
		lower, err := legacy.CLRLowerZhCN(value); if err != nil { return out, err }
		httpIndex, err := f.matching.IndexOf(lower, legacy.TextFromString("http")); if err != nil { return out, err }
		dot, err := f.matching.IndexOf(value, legacy.TextFromString(".")); if err != nil { return out, err }
		if httpIndex >= 0 || dot <= 0 { continue }
		absolute, err := f.matching.StartsWith(value, legacy.TextFromString("/UploadFiles")); if err != nil { return out, err }
		name, err := nativeAdminForumDeleteFileName(raw, absolute); if err != nil { return out, err }
		stat, err := f.root.Stat(name)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) || err == nil && stat.IsDir() { continue }
		if err != nil { return out, err }
		parts := strings.Split(raw, ".")
		ext, err := legacy.CLRLowerZhCN(legacy.TextFromString(parts[len(parts)-1])); if err != nil { return out, err }
		denied, err := f.settings.GetAppString(legacy.TextFromString("KL_NotDownAndUpload")); if err != nil { return out, err }
		denied, err = legacy.CLRLowerZhCN(denied); if err != nil { return out, err }
		blocked, err := f.matching.IndexOf(denied, ext); if err != nil { return out, err }
		if blocked >= 0 {
			out.StoppedByExtension = true
			if a.Role != "00" { return out, ErrNativeAdminForumReplyFileExtension }
			out.Confirmed = true
			return out, authorizer.RevalidateNativeAdminForumReplies(ctx, a)
		}
		if a.Role != "00" {
			inSite, err := f.matching.IndexOf(value, legacy.TextFromString("/"+strconv.FormatInt(a.SiteID,10)+"/")); if err != nil { return out, err }
			if inSite < 0 {
				// Original num=2 breaks the file loop without Response.End.
				out.Confirmed = true
				return out, authorizer.RevalidateNativeAdminForumReplies(ctx, a)
			}
		}
		if err := authorizer.RevalidateNativeAdminForumReplies(ctx, a); err != nil { return out, err }
		out.Attempted = true
		if err := f.root.Remove(name); err != nil { return out, err }
		out.Deleted++
		if _, err := f.root.Stat(name); !errors.Is(err, os.ErrNotExist) { return out, errors.Join(err, auth.ErrNativeAdminForumRepliesPending) }
		if err := authorizer.RevalidateNativeAdminForumReplies(ctx, a); err != nil { return out, err }
	}
	if err := authorizer.RevalidateNativeAdminForumReplies(ctx, a); err != nil { return out, err }
	out.Confirmed = true
	return out, nil
}
