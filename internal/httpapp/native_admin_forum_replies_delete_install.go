package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

// Called once by the lifetime/composition owner before route registration.
// Missing qualification never substitutes a no-op writer or role00 admission.
func (s *NativeAdminForumRepliesPageService) InstallNativeAdminForumRepliesDelete(schema repository.NativeAdminForumRepliesDeleteSchema, scoped bool, files auth.NativeAdminForumRepliesDeleteFiles) error {
	if s == nil || s.deleteSchema != nil || nativeAdminGlobalForumMissing(files) { return auth.ErrNativeAdminForumRepliesPending }
	if err := repository.ValidateNativeAdminForumRepliesDeleteSchema(schema,scoped); err != nil { return err }
	if schema.UserDDL != s.userDDL { return auth.ErrNativeAdminForumRepliesPending }
	s.deleteSchema,s.deleteFiles,s.deleteScoped = &schema,files,scoped
	return nil
}
