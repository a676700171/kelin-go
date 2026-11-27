package auth

import (
	"context"

	"kelin-go/internal/legacy"
)

// RequestState must come from the restored PageWap context, not from trusting
// posted site/user/role IDs. It is deliberately not populated by the HTTP stub.
type RequestState struct {
	SiteID, CurrentUserID int64
	IP                    string
	LoginLimit            int
	Filter                legacy.InputFilter
}

type WAPSubmission struct {
	LoginName, Password, Action, SaveSID legacy.Text
}

type AdminSubmission struct {
	Username, Password, Action, CheckCode legacy.Text
}

func PrepareWAPLogin(values legacy.RequestValues, filter legacy.InputFilter) (WAPSubmission, error) {
	var out WAPSubmission
	for _, f := range []struct {
		key   string
		value *legacy.Text
	}{{"logname", &out.LoginName}, {"logpass", &out.Password}, {"action", &out.Action}, {"savesid", &out.SaveSID}} {
		value, err := values.GetRequestValue(f.key, filter, false)
		if err != nil {
			return WAPSubmission{}, err
		}
		*f.value = value
	}
	out.LoginName = legacy.CleanWAPCredential(out.LoginName)
	out.Password = legacy.CleanWAPCredential(out.Password)
	return out, nil
}

func PrepareAdminLogin(values legacy.RequestValues, filter legacy.InputFilter) (AdminSubmission, error) {
	var out AdminSubmission
	for _, f := range []struct {
		key   string
		value *legacy.Text
	}{{"ActionStatus", &out.Action}, {"UserName", &out.Username}, {"Password", &out.Password}, {"CheckCode", &out.CheckCode}} {
		value, err := values.GetRequestValue(f.key, filter, true)
		if err != nil {
			return AdminSubmission{}, err
		}
		*f.value = value.Trim()
	}
	out.Username = legacy.CleanAdminCredential(out.Username)
	out.Password = legacy.CleanAdminCredential(out.Password)
	return out, nil
}

// CheckWAPRequest connects real form parsing/filtering to credential checks.
// A nil decision means action != "login", not an authentication success.
// Even Info == OK still requires original session, rendering and visit effects.
func (s Credentials) CheckWAPRequest(ctx context.Context, values legacy.RequestValues, state RequestState) (WAPSubmission, *Decision, error) {
	input, err := PrepareWAPLogin(values, state.Filter)
	if err != nil {
		return input, nil, err
	}
	if input.Action.String() != "login" {
		return input, nil, nil
	}
	decision, err := s.CheckWAP(ctx, WAPInput{SiteID: state.SiteID, CurrentUserID: state.CurrentUserID,
		IP: state.IP, LoginLimit: state.LoginLimit, LoginName: input.LoginName.String(), Password: input.Password.String()})
	if err != nil {
		return input, nil, err
	}
	return input, &decision, nil
}
