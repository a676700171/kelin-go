package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

// This checks explicit assembly dependencies, not runtime SQL/route proof.
// The parent must still qualify the actual leases and every advertised route.
func NewNativeMemberMessageFrontend(service NativeMemberMessageService) (*frontend.MemberMessageFrontend, error) {
	if service.Sessions == nil || service.Visits == nil || nativeMemberLoginMissing(service.Store) || !service.Store.MessageStorageReady() || nativeMemberLoginMissing(service.Pages.Profiles) || service.Pages.Settings == nil || service.Pages.Application == nil || service.Pages.Prelude == nil || service.Now == nil || service.PasswordGate.Now == nil || service.PasswordGate.CheckCode == nil || service.PasswordGate.PasswordPromptDisabled == nil || service.ProfileURL == nil {
		return nil, auth.ErrNativeMemberMessage
	}
	return frontend.NewMemberMessageFrontend(service)
}
