package auth

import (
	"slices"

	"kelin-go/internal/legacy"
)

// The original free-deployment display branch sets the process WapTool flag.
// This is not a request field or a second cache owner.
func (r *WAPCacheRuntime) ApplyNativeClanFreeDisplayKillNone() error {
	if err := r.Ensure(); err != nil {
		return err
	}
	value := slices.Clone(legacy.TextFromString("1"))
	r.killNone.Store(&value)
	return nil
}
