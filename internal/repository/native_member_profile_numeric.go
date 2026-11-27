package repository

import "kelin-go/internal/legacy"

// Latest WapTool.IsNumeric rejects a leading minus, then catches Int64.Parse.
// Keep this profile-specific; older callers use their own frozen contracts.
func NativeMemberProfileIsNumeric(value legacy.Text) bool {
	if len(value) == 0 {
		return false
	}
	trimmed := value.Trim()
	if len(trimmed) > 0 && trimmed[0] == '-' {
		return false
	}
	_, err := legacy.ParseCLRInt64ZhCN(value)
	return err == nil
}
