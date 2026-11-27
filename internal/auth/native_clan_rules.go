package auth

import (
	"strings"

	"kelin-go/internal/legacy"
)

// Clan uses current GamesWeb WapTool.IsNumeric: reject a trimmed minus, then
// catch Int64.Parse errors. Numeric spelling is not normalized before exact
// comparisons such as type == "1".
func NativeClanNumeric(value legacy.Text, fallback string) (legacy.Text, error) {
	ok, err := NativeMemberRelationsIsNumeric(value)
	if err != nil {
		return nil, err
	}
	if !ok {
		return legacy.TextFromString(fallback), nil
	}
	return append(legacy.Text{}, value...), nil
}

func NativeClanJoinInfo(remark legacy.Text, balance, joinMoney, memberships, maxClanAdd, currentClan int64) string {
	if len(remark.Trim()) == 0 {
		return "NUMBER"
	}
	if balance < joinMoney {
		return "NOMONEY"
	}
	if memberships >= maxClanAdd {
		return "MAXCLAN"
	}
	if currentClan > 0 {
		return "HASEXIT"
	}
	return ""
}

func NativeClanCreateInfo(name legacy.Text, joinMoneyNumeric bool, balance, cost, created, maxClan int64) string {
	if len(name.Trim()) == 0 || !joinMoneyNumeric {
		return "NUMBER"
	}
	if balance < cost {
		return "NOMONEY"
	}
	if created >= maxClan {
		return "MAXCLAN"
	}
	return ""
}

func NativeClanMemberTitle(kind string) string {
	switch kind {
	case "0":
		return "\u5bb6\u65cf\u6210\u5458"
	case "1":
		return "\u6210\u5458\u6392\u884c"
	default:
		return "\u5bb6\u65cf\u6210\u5458"
	}
}

// showadmin prepends every valid token, then SQL IN performs set matching;
// it neither displays that reversed list nor orders the resulting user rows.
func NativeClanAdministratorIDs(raw legacy.Text, creator int64) ([]int64, error) {
	parts := strings.Split(raw.Replace("|", ",").String()+","+wapPaginationNumber(creator).String(), ",")
	var out []int64
	for _, part := range parts {
		text := legacy.TextFromString(part).Trim()
		valid, err := NativeMemberRelationsIsNumeric(text)
		if err != nil {
			return nil, err
		}
		if !valid {
			continue
		}
		id, err := legacy.ParseCLRInt64ZhCN(text)
		if err != nil {
			return nil, err
		}
		out = append([]int64{id}, out...)
	}
	return out, nil
}

func NativeClanManager(user *UserInfo, creator int64, administrators legacy.Text, indexOf func(legacy.Text, legacy.Text) (int, error)) (bool, error) {
	role, err := NativeClanSiteManager(user, indexOf)
	if err != nil || role {
		return role, err
	}
	userid := int64(0)
	if user != nil {
		userid = user.UserID
	}
	// This is the original bounded delimiter test, not an ID CSV parser.
	source := append(legacy.TextFromString("|"+wapPaginationNumber(creator).String()+"|"), administrators...)
	source = append(source, '|')
	position, err := indexOf(source, legacy.TextFromString("|"+wapPaginationNumber(userid).String()+"|"))
	return position >= 0, err
}

func NativeClanSiteManager(user *UserInfo, indexOf func(legacy.Text, legacy.Text) (int, error)) (bool, error) {
	if indexOf == nil {
		return false, ErrNativeMemberAdmissionPending
	}
	role, err := IsWAPCheckManagerLevel(legacy.TextFromString("|00|01|"), legacy.Text{}, WAPInputManagerSteps{
		UserID: func() (legacy.Text, error) {
			if user == nil {
				return legacy.TextFromString("0"), nil
			}
			return wapPaginationNumber(user.UserID), nil
		},
		User: func() (any, error) { return user, nil },
		ManagerLevel: func(model any) (legacy.Text, error) {
			u, ok := model.(*UserInfo)
			if !ok || u == nil {
				return nil, ErrNativeMemberAdmissionPending
			}
			return legacy.TextFromString(u.ManagerLevel), nil
		},
		IndexOf: indexOf,
	})
	return role, err
}
