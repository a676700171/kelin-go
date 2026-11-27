package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPLoginPending = errors.New("original WapLogin dependency is pending")

// LoginUser is the derived WapLogin.userVo, not the hidden PageWap.User.
type WAPLoginState struct {
	*WAPLoadBodyState
	LoginInstanceName, BackURL, SessID, LoginName, LoginPass legacy.Text
	Action, SaveSID, INFO, LoginTime                         legacy.Text
	LoginBLL                                                 any
	LoginUser                                                *Account
	PD                                                       bool
}

func NewWAPLoginState(config func(legacy.Text) (legacy.Text, error)) (*WAPLoginState, error) {
	s := &WAPLoginState{}
	if config == nil {
		return s, ErrWAPLoginPending
	}
	var err error
	s.LoginInstanceName, err = config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	for _, field := range []*legacy.Text{&s.BackURL, &s.SessID, &s.LoginName, &s.LoginPass, &s.Action, &s.SaveSID, &s.INFO} {
		*field = legacy.TextFromString("")
	}
	s.LoginTime, err = config(legacy.TextFromString("KL_LoginTime"))
	if err != nil {
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}
