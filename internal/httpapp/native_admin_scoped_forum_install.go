package httpapp

import "kelin-go/internal/auth"

func (s *NativeAdminGlobalForumPageService) InstallNativeAdminScopedForumPage(service *NativeAdminScopedForumPageService) error {
	if s == nil || s.reads == nil || service == nil || service.reads != s.reads || service.command == nil || s.scoped != nil {
		return auth.ErrNativeAdminForumReviewPending
	}
	s.scoped = service
	return nil
}
