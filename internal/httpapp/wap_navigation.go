package httpapp

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The original leaf has no unconditional static-field read. Only a reached
// getClassInfo loads the current _InstanceName and constructs its named DAL.
func (f LegacyFlow) wapNavigation(ctx context.Context, w *auth.WAPWMLContext) (legacy.Text, error) {
	steps := f.WAPBLL.BindNavigation(ctx, f.WAPCache.InstanceName, auth.WAPNavigationSteps{})
	value, err := auth.GetWAPNavigation(w, steps)
	if errors.Is(err, auth.ErrWAPNavigationPending) || errors.Is(err, auth.ErrWAPBootstrapPending) || errors.Is(err, auth.ErrWAPLoadInputPending) {
		return nil, fmt.Errorf("%w: GetNavigation: %w", auth.ErrWAPExtendPending, err)
	}
	return value, err
}
