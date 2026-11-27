package auth

import "context"

// The bounded filesystem owner accepts the genuine replies admission, not a
// role00-shaped adapter. Non00 extension denial aborts before database effects.
type NativeAdminForumRepliesDeleteFiles interface {
	DeleteNativeAdminForumReplyFiles(context.Context, NativeAdminForumRepliesAdmission, []string, NativeAdminForumRepliesAuthorizer) (NativeAdminForumDeleteFilesReceipt, error)
}
