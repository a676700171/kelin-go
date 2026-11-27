package httpapp

import "kelin-go/internal/repository"

func (s *NativeAdminReads) InstallNativeAdminUserModify(service *NativeAdminUserModifyService) error {
	if s == nil || service == nil || service.reads != s || service.store == nil || nativeMemberLoginMissing(service.auxiliary) || s.userModify != nil {
		return repository.ErrNativeAdminUserModify
	}
	s.userModify = service
	return nil
}
