package httpapp

import "kelin-go/internal/frontend"

// These are exactly the already delivered frontend HTML spellings, not an
// ASPX compatibility layer and not arbitrary case-insensitive routing.
func nativeClanPathMatches(kind frontend.ClanPageKind, path string) bool {
	if canonical := nativeClanPath(kind); canonical != "" && path == canonical {
		return true
	}
	switch kind {
	case frontend.ClanList:
		return path == "/clan/Book_List.html"
	case frontend.ClanCreate:
		return path == "/clan/addClan.html"
	case frontend.ClanJoin:
		return path == "/clan/joinClan.html"
	case frontend.ClanSetup:
		return path == "/clan/setClan.html"
	case frontend.ClanMembers:
		return path == "/clan/user_List.html"
	case frontend.ClanRequests:
		return path == "/clan/user_join_List.html"
	case frontend.ClanArena:
		return path == "/clan/user_pk_List.html"
	case frontend.ClanBuyMembers:
		return path == "/clan/buyMember.html"
	case frontend.ClanBuyAdminPower:
		return path == "/clan/buyPowerAdmin.html"
	case frontend.ClanConfig:
		return path == "/clan/ClassConfigAll.html" || path == "/clan/classconfigALL.html"
	default:
		return false
	}
}
