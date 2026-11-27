package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberInputRoleDependencies = errors.New("native member input role dependency unavailable")

type NativeMemberInputRoleMember struct {
	ManagerLevel legacy.Text
}

type NativeMemberInputRoleClass struct {
	AdminUsername legacy.Text
}

type NativeMemberInputRoleInput struct {
	UserID, URLPath legacy.Text
	Member          *NativeMemberInputRoleMember
	Class           *NativeMemberInputRoleClass
}

type NativeMemberInputRoleMatching struct {
	IndexOf    WAPCultureIndexOf
	StartsWith WAPCultureStartsWith
}

type NativeMemberInputRoles struct {
	Manager04, Manager01 bool
}

// CheckNativeMemberInputRole is the bool overload, not the overload that
// invokes login/password gates or checks the class's historical typePath.
func CheckNativeMemberInputRole(allow, admin legacy.Text, input NativeMemberInputRoleInput, matching NativeMemberInputRoleMatching) (bool, error) {
	if textEqual(input.UserID, "0") {
		return false, nil
	}
	if matching.IndexOf == nil {
		return false, fmt.Errorf("%w: class administrator matching", ErrNativeMemberInputRoleDependencies)
	}
	bar := legacy.TextFromString("|")
	index, err := matching.IndexOf(concatWAPGateText(bar, admin, bar), concatWAPGateText(bar, input.UserID, bar))
	if err != nil {
		return false, err
	}
	if index >= 0 {
		return true, nil
	}
	var levels []string
	switch allow.String() {
	case "00":
		levels = []string{"00"}
	case "01":
		levels = []string{"00", "01"}
	case "03", "04":
		levels = []string{"00", "01", "03"}
	default:
		return false, nil
	}
	if input.Member == nil {
		return false, legacy.ErrCLRNullString
	}
	for _, level := range levels {
		if textEqual(input.Member.ManagerLevel, level) {
			return true, nil
		}
	}
	if !textEqual(allow, "04") || !textEqual(input.Member.ManagerLevel, "04") {
		return false, nil
	}
	if input.URLPath == nil {
		return false, legacy.ErrCLRNullString
	}
	path, err := legacy.CLRLowerZhCN(input.URLPath)
	if err != nil {
		return false, err
	}
	if matching.StartsWith == nil {
		return false, fmt.Errorf("%w: request path matching", ErrNativeMemberInputRoleDependencies)
	}
	return matching.StartsWith(path, legacy.TextFromString("/bbs/"))
}

// The ToHtm call for 04 catches class/role errors; the independent 01 call
// does not. A class administrator can therefore retain SID tags while still
// having action= filtered, without being granted a global administrator role.
func ResolveNativeMemberInputRoles(input NativeMemberInputRoleInput, matching NativeMemberInputRoleMatching) (NativeMemberInputRoles, error) {
	roles := NativeMemberInputRoles{}
	if input.Class != nil {
		allowed, err := CheckNativeMemberInputRole(legacy.TextFromString("04"), input.Class.AdminUsername, input, matching)
		if err == nil {
			roles.Manager04 = allowed
		}
	}
	allowed, err := CheckNativeMemberInputRole(legacy.TextFromString("01"), legacy.Text{}, input, matching)
	if err != nil {
		return NativeMemberInputRoles{}, err
	}
	roles.Manager01 = allowed
	return roles, nil
}
