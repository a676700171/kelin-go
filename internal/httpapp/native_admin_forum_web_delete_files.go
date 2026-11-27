package httpapp

import (
	"context"

	"kelin-go/internal/auth"
)

// Reuses the main lifetime's existing physical site root and its genuine
// BasePage file rules. It does not reopen a root or reuse global admission.
type NativeAdminForumWebDeleteFileOwner struct {
	owner *NativeAdminForumDeleteFileOwner
}

func NewNativeAdminForumWebDeleteFileOwner(owner *NativeAdminForumDeleteFileOwner) (*NativeAdminForumWebDeleteFileOwner, error) {
	if owner == nil || owner.root == nil || owner.settings == nil || owner.matching.IndexOf == nil || owner.matching.StartsWith == nil {
		return nil, auth.ErrNativeAdminForumWebDelete
	}
	return &NativeAdminForumWebDeleteFileOwner{owner: owner}, nil
}

func (f *NativeAdminForumWebDeleteFileOwner) DeleteNativeAdminForumWebFiles(ctx context.Context, a auth.NativeAdminForumWebDeleteAdmission, files []string, authorizer auth.NativeAdminForumWebDeleteAuthorizer) (auth.NativeAdminForumDeleteFilesReceipt, error) {
	if f == nil || f.owner == nil || ctx == nil || !a.Valid() || auth.NativeAdminForumWebDeleteMissing(authorizer) {
		return auth.NativeAdminForumDeleteFilesReceipt{}, auth.ErrNativeAdminForumWebDelete
	}
	if err := authorizer.RevalidateNativeAdminForumWebDelete(ctx, a); err != nil {
		return auth.NativeAdminForumDeleteFilesReceipt{}, err
	}
	return f.owner.deleteNativeAdminForumFiles(ctx, files, func(ctx context.Context) error { return authorizer.RevalidateNativeAdminForumWebDelete(ctx, a) })
}

var _ auth.NativeAdminForumWebDeleteFiles = (*NativeAdminForumWebDeleteFileOwner)(nil)
