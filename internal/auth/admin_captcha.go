package auth

import (
	"slices"

	"kelin-go/internal/legacy"
)

// AdminCaptchaMatches starts after PrepareAdminLogin has trimmed CheckCode.
// A configured KL_CHECKCODE is exact and case-sensitive; the default empty
// setting uses Session["CheckCode"] with the original zh-CN lower/trim order.
func AdminCaptchaMatches(submitted, configured, session legacy.Text) (bool, error) {
	if len(configured) != 0 {
		return slices.Equal(submitted, configured), nil
	}
	if session == nil {
		return false, nil
	}
	want, err := legacy.CLRLowerZhCN(session)
	if err != nil {
		return false, err
	}
	got, err := legacy.CLRLowerZhCN(submitted)
	if err != nil {
		return false, err
	}
	return slices.Equal(want.Trim(), got), nil
}
