package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

func TestWAPSelfRegistrationReadsOnlyVerifiedActiveStateAndExactTrialMarker(t *testing.T) {
	for _, tc := range []struct {
		name, version, want string
		active              bool
		features            []string
	}{
		{"formal", "3", "1", true, []string{"bbs"}},
		{"trial", "3", "0", true, []string{"bbs", "trial"}},
		{"version-zero-formal", "0", "1", true, []string{"bbs"}},
		{"trial-suffix", "3", "1", true, []string{"bbs", "trial_extra"}},
		{"trial-prefix", "3", "1", true, []string{"bbs", "pretrial"}},
		{"inactive-stale-formal", "3", "0", false, []string{"bbs"}},
		{"inactive-stale-trial", "3", "0", false, []string{"bbs", "trial"}},
		{"marker-independent-of-bbs", "3", "1", true, []string{"website"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewWAPHomepageState()
			s.SelfAuthorization = WAPSelfAuthorizationState{
				Active: tc.active,
				Claims: licensing.SelfClaims{Version: tc.version, Features: tc.features},
			}
			before := s.SelfAuthorization
			got, err := ReadWAPSelfRegistration(s)
			if err != nil || !textEqual(got, tc.want) || !reflect.DeepEqual(s.SelfAuthorization, before) {
				t.Fatal("registration inferred an unsigned mode or mutated authorization", got, err)
			}
		})
	}
	for _, s := range []*WAPLoadBodyState{nil, {}} {
		if got, err := ReadWAPSelfRegistration(s); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("missing base frame acquired a registration grant", got, err)
		}
	}
}
