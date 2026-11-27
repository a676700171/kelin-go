package auth

import (
	"errors"
	"math"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrNativeClanArithmetic = errors.New("native clan original arithmetic cannot complete")

// Purchases check only the MD5 branch; the reached administrator prompt's
// plaintext/check-code/daily-cookie fallback must never authorize changePW.
func NativeClanPurchasePassword(submitted, password legacy.Text) (bool, error) {
	if submitted == nil || password == nil {
		return false, ErrNativeClanArithmetic
	}
	digest, err := legacy.MD5Text(submitted)
	if err != nil {
		return false, err
	}
	digest, err = legacy.CLRLowerZhCN(digest)
	if err != nil {
		return false, err
	}
	stored, err := legacy.CLRLowerZhCN(password)
	if err != nil {
		return false, err
	}
	return slices.Equal(digest, stored), nil
}

func NativeClanPurchaseInfo(password, numeric, minus, waiting bool, balance, spend int64) string {
	if !password {
		return "PWERR"
	}
	if !numeric || minus {
		return "NUM"
	}
	if waiting {
		return "WAITING"
	}
	if balance < 1 || balance < spend {
		return "NOTMONEY"
	}
	return ""
}

func NativeClanBuyMembersDelta(spend, rate int64) (int64, error) {
	if rate == 0 {
		return 0, ErrNativeClanArithmetic
	}
	if spend == math.MinInt64 && rate == -1 {
		return 0, ErrNativeClanArithmetic
	}
	return spend / rate, nil
}

func NativeClanBuyPowerDelta(spend, rate int64) int64 { return spend * rate }

func NativeClanBuyAdminPowerDelta(spend, rate, members int64) (minimum, power int64, err error) {
	minimum = rate * members
	if members == 0 {
		return minimum, 0, ErrNativeClanArithmetic
	}
	product := spend * rate
	if product == math.MinInt64 && members == -1 {
		return minimum, 0, ErrNativeClanArithmetic
	}
	return minimum, product / members, nil
}

type NativeClanAttackDelta struct {
	VictimPower, OwnPower, OwnMark int64
	UsedRandom                     bool
}

func nativeClanAttackConvert(value float64) (int64, error) {
	rounded := math.RoundToEven(value)
	if math.IsNaN(rounded) || math.IsInf(rounded, 0) || rounded < math.MinInt32 || rounded > math.MaxInt32 {
		return 0, ErrNativeClanArithmetic
	}
	return int64(int32(rounded)), nil
}

func NativeClanAttackDamage(ownMark, targetMark, ownPower, targetPower int64, next func(int32, int32) (int32, error)) (out NativeClanAttackDelta, err error) {
	n := ownMark - targetMark + ownPower - targetPower
	if n < 10 {
		n = 10
	}
	if targetPower < 100 {
		if n > 50 {
			n = 50
		}
	} else if n > targetMark/2 {
		n = targetMark / 2
	}
	if n > targetPower {
		n = targetPower
	}
	if n < 1 {
		if next == nil {
			return out, ErrNativeClanArithmetic
		}
		value, e := next(1, 10)
		if e != nil {
			return out, e
		}
		if value < 1 || value >= 10 {
			return out, ErrNativeClanArithmetic
		}
		n = int64(value)
		out.UsedRandom = true
	}
	out.VictimPower = n
	out.OwnMark, err = nativeClanAttackConvert(float64(n) * 1.1)
	if err != nil {
		return NativeClanAttackDelta{}, err
	}
	out.OwnPower, err = nativeClanAttackConvert(float64(n) * 0.1)
	if err != nil {
		return NativeClanAttackDelta{}, err
	}
	return out, nil
}
