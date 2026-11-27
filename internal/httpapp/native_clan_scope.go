package httpapp

import "kelin-go/internal/frontend"

func nativeClanPath(kind frontend.ClanPageKind) string {
	switch kind {
	case frontend.ClanIndex:
		return "/clan/index.html"
	case frontend.ClanInfo:
		return "/clan/info.html"
	case frontend.ClanMain:
		return "/clan/main.html"
	case frontend.ClanList:
		return "/clan/book_list.html"
	case frontend.ClanHome:
		return "/clan/my.html"
	case frontend.ClanProfile:
		return "/clan/myinfo.html"
	case frontend.ClanRule:
		return "/clan/rule.html"
	case frontend.ClanApp:
		return "/clan/app.html"
	case frontend.ClanCreate:
		return "/clan/addclan.html"
	case frontend.ClanJoin:
		return "/clan/joinclan.html"
	case frontend.ClanSetup:
		return "/clan/setclan.html"
	case frontend.ClanAdmins:
		return "/clan/showadmin.html"
	case frontend.ClanMembers:
		return "/clan/user_list.html"
	case frontend.ClanRequests:
		return "/clan/user_join_list.html"
	case frontend.ClanDeleteMember:
		return "/clan/user_del.html"
	case frontend.ClanDissolve:
		return "/clan/user_del_clan.html"
	case frontend.ClanQuit:
		return "/clan/user_out.html"
	case frontend.ClanArena:
		return "/clan/user_pk_list.html"
	case frontend.ClanArenaChat:
		return "/clan/user_pk_chat.html"
	case frontend.ClanChat:
		return "/clan/chat_list.html"
	case frontend.ClanPrivateChat:
		return "/clan/chat_list_add.html"
	case frontend.ClanDeleteChat:
		return "/clan/chat_list_del.html"
	case frontend.ClanAttack:
		return "/clan/attack.html"
	case frontend.ClanBuyMembers:
		return "/clan/buymember.html"
	case frontend.ClanBuyPower:
		return "/clan/buypower.html"
	case frontend.ClanBuyAdminPower:
		return "/clan/buypoweradmin.html"
	case frontend.ClanConfig:
		return "/clan/classconfigall.html"
	default:
		return ""
	}
}

// This private list only selects authored producer code. It is not a release
// capability: schema, terminal ABI and real-request acceptance remain separate.
func nativeClanSourceKindImplemented(kind frontend.ClanPageKind) bool {
	if nativeClanRemainingKind(kind) {
		return true
	}
	switch kind {
	case frontend.ClanIndex, frontend.ClanInfo, frontend.ClanMain, frontend.ClanList, frontend.ClanHome, frontend.ClanProfile, frontend.ClanRule, frontend.ClanApp, frontend.ClanCreate, frontend.ClanJoin, frontend.ClanSetup, frontend.ClanAdmins, frontend.ClanMembers, frontend.ClanRequests, frontend.ClanDeleteMember, frontend.ClanDissolve, frontend.ClanQuit, frontend.ClanConfig:
		return true
	default:
		return false
	}
}
