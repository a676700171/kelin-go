package auth

import "kelin-go/internal/legacy"

func PrepareNativeMemberLogin(values legacy.RequestValues, filter legacy.NativeMemberInputFilter) (WAPSubmission, error) {
	var out WAPSubmission
	for _, field := range []struct {
		name  string
		value *legacy.Text
	}{
		{"logname", &out.LoginName}, {"logpass", &out.Password}, {"action", &out.Action}, {"savesid", &out.SaveSID},
	} {
		value, err := legacy.NativeMemberRequestValue(values, field.name, filter)
		if err != nil {
			return WAPSubmission{}, err
		}
		*field.value = value
	}
	out.LoginName, out.Password = legacy.CleanWAPCredential(out.LoginName), legacy.CleanWAPCredential(out.Password)
	return out, nil
}
