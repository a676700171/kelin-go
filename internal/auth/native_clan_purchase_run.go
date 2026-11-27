package auth

import (
	"strings"

	"kelin-go/internal/legacy"
)

type NativeClanPurchaseKind string

const (
	NativeClanPurchaseMembers    NativeClanPurchaseKind = "MEMBERS"
	NativeClanPurchasePower      NativeClanPurchaseKind = "POWER"
	NativeClanPurchaseAdminPower NativeClanPurchaseKind = "ADMIN_POWER"
)

type NativeClanPurchaseRunInput struct {
	Kind                              NativeClanPurchaseKind
	Password, StoredPassword, ToMoney legacy.Text
	Balance, Rate, Members            int64
}

type NativeClanPurchaseRunSteps struct {
	Numeric    func(legacy.Text) (bool, error)
	Waiting    func() (bool, error)
	Members    func(spend, delta int64) error
	AdminPower func(spend, delta int64) error
	Power      func(spend, delta int64) error
	Visit      func() error
}

type NativeClanPurchaseRunResult struct {
	Info         string
	Spend, Delta int64
}

// This is the source addMoney() control flow. Visit is reached for every normal
// outcome, including PWERR/NUM/WAITING, but never after an exception prefix.
func RunNativeClanPurchase(in NativeClanPurchaseRunInput, steps NativeClanPurchaseRunSteps) (out NativeClanPurchaseRunResult, err error) {
	if in.Kind != NativeClanPurchaseMembers && in.Kind != NativeClanPurchasePower && in.Kind != NativeClanPurchaseAdminPower || steps.Numeric == nil || steps.Waiting == nil || steps.Visit == nil {
		return out, ErrNativeClanArithmetic
	}
	password, err := NativeClanPurchasePassword(in.Password, in.StoredPassword)
	if err != nil {
		return out, err
	}
	if !password {
		out.Info = "PWERR"
	} else {
		numeric, e := steps.Numeric(in.ToMoney)
		if e != nil {
			return out, e
		}
		if !numeric || strings.Index(in.ToMoney.String(), "-") >= 0 {
			out.Info = "NUM"
		} else {
			waiting, e := steps.Waiting()
			if e != nil {
				return out, e
			}
			if waiting {
				out.Info = "WAITING"
			} else {
				// long.Parse is short-circuited if the original balance is <1.
				if in.Balance < 1 {
					out.Info = "NOTMONEY"
				} else {
					out.Spend, e = legacy.ParseCLRInt64ZhCN(in.ToMoney)
					if e != nil {
						return out, e
					}
					if in.Balance < out.Spend || in.Kind == NativeClanPurchaseAdminPower && out.Spend < in.Rate*in.Members {
						out.Info = "NOTMONEY"
					} else {
						switch in.Kind {
						case NativeClanPurchaseMembers:
							out.Delta, e = NativeClanBuyMembersDelta(out.Spend, in.Rate)
							if e != nil {
								return out, e
							}
							if steps.Members == nil {
								return out, ErrNativeClanArithmetic
							}
							e = steps.Members(out.Spend, out.Delta)
						case NativeClanPurchasePower:
							out.Delta = NativeClanBuyPowerDelta(out.Spend, in.Rate)
							if steps.Power == nil {
								return out, ErrNativeClanArithmetic
							}
							e = steps.Power(out.Spend, out.Delta)
						case NativeClanPurchaseAdminPower:
							_, out.Delta, e = NativeClanBuyAdminPowerDelta(out.Spend, in.Rate, in.Members)
							if e != nil {
								return out, e
							}
							if steps.AdminPower == nil {
								return out, ErrNativeClanArithmetic
							}
							e = steps.AdminPower(out.Spend, out.Delta)
						}
						if e != nil {
							return out, e
						}
						out.Info = "OK"
					}
				}
			}
		}
	}
	if err = steps.Visit(); err != nil {
		return out, err
	}
	return out, nil
}
