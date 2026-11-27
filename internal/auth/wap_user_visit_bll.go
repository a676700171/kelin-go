package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPUserVisitBLLPending = errors.New("WAP user visit BLL migration pending")

// DAL belongs to this constructed BLL, not the mutable class InstanceName.
type WAPUserVisitBLLReference struct {
	DAL any
}

type WAPUserVisitBLLSteps struct {
	IsLogin        func(any, legacy.Text, legacy.Text, legacy.Text) (bool, error)
	UserActionTime func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (int64, error)
	UpdateSQL      func(any, legacy.Text) (int64, error)
	Observed       func(string, any) error
}

func wapUserVisitBLLPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPUserVisitBLLPending, stage)
}

func wapUserVisitBLLSavedDAL(bll *WAPUserVisitBLLReference, p WAPUserVisitBLLSteps) (any, error) {
	if bll == nil {
		return nil, legacy.ErrCLRNullString
	}
	// ldfld precedes loading the raw arguments and the DAL callvirt. Observation
	// must not cause a second field read if the exposed test reference changes.
	dal := bll.DAL
	if p.Observed != nil {
		if err := p.Observed("wrapper:dal", dal); err != nil {
			return nil, err
		}
	}
	if wapNullModelReference(dal) {
		return nil, legacy.ErrCLRNullString
	}
	return dal, nil
}

// Complete original 16-IL wrapper; ID/IP strings are not parsed or normalized.
func IsLoginWAPUserBLL(bll *WAPUserVisitBLLReference, site, user, ip legacy.Text, p WAPUserVisitBLLSteps) (bool, error) {
	dal, err := wapUserVisitBLLSavedDAL(bll, p)
	if err != nil {
		return false, err
	}
	if p.IsLogin == nil {
		return false, wapUserVisitBLLPending("user_DAL.isLogin")
	}
	return p.IsLogin(dal, site, user, ip)
}

// Complete original 17-IL wrapper; even unknown timetype reaches the DAL.
func UserActionTimeWAPUserBLL(bll *WAPUserVisitBLLReference, site, user, ip, unit legacy.Text, p WAPUserVisitBLLSteps) (int64, error) {
	dal, err := wapUserVisitBLLSavedDAL(bll, p)
	if err != nil {
		return 0, err
	}
	if p.UserActionTime == nil {
		return 0, wapUserVisitBLLPending("user_DAL.userActionTime")
	}
	return p.UserActionTime(dal, site, user, ip, unit)
}

// Complete original 9-IL wrapper; preserve DAL Int64 without another narrowing.
func UpdateSQLWAPUserBLL(bll *WAPUserVisitBLLReference, sql legacy.Text, p WAPUserVisitBLLSteps) (int64, error) {
	dal, err := wapUserVisitBLLSavedDAL(bll, p)
	if err != nil {
		return 0, err
	}
	if p.UpdateSQL == nil {
		return 0, wapUserVisitBLLPending("user_DAL.UpdateSQL")
	}
	return p.UpdateSQL(dal, sql)
}
