package auth

import "kelin-go/internal/legacy"

// ResolveWAPReferenceLatestVersion preserves SID/site selection and only reaches
// UA selection for the source's empty/zero values. The caller's latest-only
// display policy supplies the fallback; this helper never changes session state.
func ResolveWAPReferenceLatestVersion(version, ua, fallback legacy.Text, autoVersion func(legacy.Text) (legacy.Text, error)) (legacy.Text, error) {
	resolved := version
	if textEqual(resolved, "") || textEqual(resolved, "0") {
		if autoVersion == nil {
			return nil, wapLoadDefaultsPending("GetVersionAuto")
		}
		var err error
		resolved, err = autoVersion(ua)
		if err != nil {
			return nil, err
		}
	}
	if textEqual(resolved, "2") || textEqual(resolved, "3") || textEqual(resolved, "5") {
		return resolved, nil
	}
	return fallback, nil
}
