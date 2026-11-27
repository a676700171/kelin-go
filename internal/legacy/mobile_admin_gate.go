package legacy

import (
	"errors"
	"slices"
	"strings"
)

var ErrMobileAdminSearchPending = errors.New("original mobile admin culture search profile not yet verified")

type MobileManagerContext struct {
	UserID, Role, ClassAdmin, Lang, BackURL string
	HTTPStart, SiteID, ClassID, SID         string
}

type MobileManagerDecision struct {
	Redirect, Tip, BackURL string
	NeedsRecheck           bool
}

// This is the IsCheckUserManager branch after PageWap has prepared its user.
// NeedsRecheck is not evidence of a valid SID or completed authentication.
func PrepareMobileManagerGate(p MobileManagerContext) (MobileManagerDecision, error) {
	if p.UserID == "0" {
		back := strings.ReplaceAll(p.BackURL, "&amp;", "&")
		return MobileManagerDecision{Redirect: p.HTTPStart + "waplogin.aspx?siteid=" + p.SiteID + "&classid=" + p.ClassID + "&backurl=" + URLEncode(TextFromString(back)) + "&sid=" + p.SID}, nil
	}
	for _, c := range p.UserID + p.ClassAdmin {
		if (c < '0' || c > '9') && c != '|' {
			return MobileManagerDecision{}, ErrMobileAdminSearchPending
		}
	}
	if strings.Contains("|"+p.ClassAdmin+"|", "|"+p.UserID+"|") || p.Role == "00" || p.Role == "01" {
		return MobileManagerDecision{NeedsRecheck: true}, nil
	}
	tip := "您没有权限！"
	if p.Lang == "1" {
		tip = "您沒有權限！"
	} else if p.Lang == "2" {
		tip = "You do not have permission!"
	}
	return MobileManagerDecision{Tip: tip, BackURL: p.BackURL}, nil
}

// MobileAdminPasswordMatches preserves the separate master-code branch and
// CLR lowercase equality (not Unicode EqualFold). Inputs are already filtered.
func MobileAdminPasswordMatches(role, stored, input, checkCode string) (bool, error) {
	if checkCode != "" && role == "00" {
		return input == checkCode, nil
	}
	storedLower, err := CLRLowerZhCN(TextFromString(stored))
	if err != nil {
		return false, err
	}
	digestLower, err := CLRLowerZhCN(TextFromString(MD5(input)))
	if err != nil {
		return false, err
	}
	if slices.Equal(storedLower, digestLower) {
		return true, nil
	}
	if len(TextFromString(stored)) == 16 {
		return false, nil
	}
	inputLower, err := CLRLowerZhCN(TextFromString(input))
	return err == nil && slices.Equal(storedLower, inputLower), err
}

type MobileAdminRecheck struct {
	Allowed bool
	Tip     string
}

type MobileAdminRecheckSteps struct {
	Visit        func() error
	ReadPassword func() (string, error)
	ReadFlag     func() (string, error)
	WriteFlag    func(string) error
}

// RunMobileAdminRecheck keeps visit -> request -> flag -> optional write order.
// Its caller must render/terminate the original password response on denial.
func RunMobileAdminRecheck(role, stored, checkCode string, steps MobileAdminRecheckSteps) (MobileAdminRecheck, error) {
	if err := steps.Visit(); err != nil {
		return MobileAdminRecheck{}, err
	}
	input, err := steps.ReadPassword()
	if err != nil {
		return MobileAdminRecheck{}, err
	}
	flag, err := steps.ReadFlag()
	if err != nil {
		return MobileAdminRecheck{}, err
	}
	if input != "" {
		matches, err := MobileAdminPasswordMatches(role, stored, input, checkCode)
		if err != nil {
			return MobileAdminRecheck{}, err
		}
		if matches {
			if err := steps.WriteFlag(flag + "ADMPASS,"); err != nil {
				return MobileAdminRecheck{}, err
			}
			flag += "ADMPASS,"
		}
	}
	for _, c := range flag {
		if c < 32 || c > 126 {
			return MobileAdminRecheck{}, ErrMobileAdminSearchPending
		}
	}
	if strings.Contains(flag, "ADMPASS,") {
		return MobileAdminRecheck{Allowed: true}, nil
	}
	tip := "请输入您的密码：<br/>"
	if input != "" {
		tip = "<b>密码错误！</b><br/>"
	}
	return MobileAdminRecheck{Tip: tip}, nil
}
