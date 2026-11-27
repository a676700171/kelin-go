package auth

import "kelin-go/internal/legacy"

// Latest WapTool.IsNumeric rejects a trimmed minus, then catches Int64.Parse.
// Older frozen callers retain their separate numeric contract.
func NativeMemberRelationsIsNumeric(value legacy.Text) (bool, error) {
	if len(value) == 0 {
		return false, nil
	}
	trimmed := value.Trim()
	if len(trimmed) > 0 && trimmed[0] == '-' {
		return false, nil
	}
	_, err := legacy.ParseCLRInt64ZhCN(value)
	return err == nil, nil
}
