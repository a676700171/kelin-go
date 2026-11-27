package auth

import (
	"time"

	"kelin-go/internal/legacy"
)

// Bind only the existing full-model getters. Charging, visits and password
// pages remain reached-dependency boundaries until their original flows exist.
func WAPCheckUserViewModelSteps(user WAPBodyUserSteps) WAPCheckUserViewSteps {
	return WAPCheckUserViewSteps{
		User: user,
		UserDate: func(receiver any, name string) (time.Time, error) {
			model, ok := receiver.(*WAPUserModel)
			if ok && model == nil || receiver == nil {
				return time.Time{}, legacy.ErrCLRNullString
			}
			if !ok || name != "endTime" {
				return time.Time{}, wapLoadTailPending("CheckUserView full user date getter")
			}
			return model.EndTime, nil
		},
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name {
			case "allowUser":
				return model.AllowUser, nil
			case "password":
				return model.Password, nil
			case "needMoney":
				return model.NeedMoney, nil
			case "adminusername":
				return model.Admin, nil
			}
			return nil, wapLoadTailPending("CheckUserView full class text getter")
		},
		ClassNumber: func(model *WAPClassModel, name string) (int64, error) {
			if model == nil {
				return 0, legacy.ErrCLRNullString
			}
			if name == "childid" {
				return model.ParentID, nil
			}
			return 0, wapLoadTailPending("CheckUserView full class number getter")
		},
	}
}
