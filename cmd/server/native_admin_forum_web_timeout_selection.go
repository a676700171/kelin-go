package main

import "kelin-go/internal/legacy"

// Latest BasePage defaults only an actually empty KL_Admin_Path. This source
// selector does not infer a directory from Host, OriginalPath or request state;
// the separate display constructor owns supported directory qualification.
func nativeAccountAdminForumWebAdminPath(settings *legacy.AppSettings) (string, error) {
	if settings == nil {
		return "", legacy.ErrAppSettingsPending
	}
	raw, err := settings.GetAppString(legacy.TextFromString("KL_Admin_Path"))
	if err != nil {
		return "", err
	}
	value := raw.String()
	if value == "" {
		return "admin", nil
	}
	return value, nil
}
