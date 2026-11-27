package httpapp

import "kelin-go/internal/repository"

// Ordinary Clan reads use four original tables and their two captured views.
// PK/chat extras remain pinned and checked by their original DAL operation;
// absence of the PK view cannot deny an unrelated family management request.
func nativeClanRuntimeSchema(observed repository.NativeClanSchemaPins) (map[string][32]byte, error) {
	for _, name := range []string{"wap_clan_setting", "wap_clan_list", "wap_clan_user", "wap_clan_request", "wap_clan_user_view", "wap_clan_request_view"} {
		if observed.Objects[name] == ([32]byte{}) {
			return nil, ErrNativeClanRuntime
		}
	}
	pins := make(map[string][32]byte, len(observed.Objects))
	for name, pin := range observed.Objects {
		pins[name] = pin
	}
	return pins, nil
}
