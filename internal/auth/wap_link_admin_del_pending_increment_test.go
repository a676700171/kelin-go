package auth

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// These are new dependency leaves, not a replay of the previous Delete gate.
func TestWAPLinkAdminDelPendingDependencyIncrement(t *testing.T) {
	t.Run("typed-link-pending-survives-without-optional-classifier", func(t *testing.T) {
		for _, missing := range []bool{false, true} {
			f := newLinkAdminDelFixture(t)
			f.p.IsPending = nil
			failure := fmt.Errorf("%w: new dependency", ErrWAPLinkPending)
			if missing {
				f.p.NewLink = nil
			} else {
				f.p.NewLink = func(legacy.Text) (any, error) { return nil, failure }
			}
			if err := LoadWAPLinkAdminDelPage(f.s, f.p); !errors.Is(err, ErrWAPLinkPending) || slices.Contains(f.events, "exception") || f.s.INFO.String() != "" {
				t.Fatal(err, f.s.INFO, f.events)
			}
		}
	})
}
