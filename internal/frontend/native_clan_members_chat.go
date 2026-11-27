package frontend

import (
	"errors"
	"html/template"
	"io"
)

type clanMembersChatDisplay struct {
	View                                       ClanPageView
	Position, VariableSuffix, OKText, NullText string
	Form                                       ClanFormBinding
	Private                                    bool
	Adjacent                                   ClanLink
	AdjacentLabel                              string
}

func clanMembersChatLine(index int) string {
	if index%2 == 0 {
		return "line1"
	}
	return "line2"
}

// This renders pre-terminal source body only. The caller owns original whole
// body conversion, showadmin's after-body ERROR and private-chat header timer.
func renderClanMembersChatBody(w io.Writer, v ClanPageView) error {
	if w == nil {
		return errors.New("clan members/chat: missing writer")
	}
	d := clanMembersChatDisplay{View: v}
	if v.Text != nil {
		d.Position, d.VariableSuffix = v.Text.Position, v.Text.VariableSuffix
	} else if clanIsText(v) {
		return errors.New("clan members/chat: missing compact source context")
	}
	d.OKText = clanLang(v, "发表成功！", "发表成功！", "Successfully add")
	d.NullText = clanLang(v, "内容不能为空！", "內容不能爲空！", "The content can not be empty!")
	var name string
	switch v.Kind {
	case ClanAdmins:
		if v.Admins == nil {
			return errors.New("clan members/chat: missing administrators")
		}
		name = "clan-mc-showadmin"
	case ClanMembers:
		if v.Members == nil {
			return errors.New("clan members/chat: missing members")
		}
		name = "clan-mc-members"
	case ClanRequests:
		if v.Requests == nil {
			return errors.New("clan members/chat: missing requests")
		}
		name = "clan-mc-requests"
	case ClanArena:
		if v.Arena == nil {
			return errors.New("clan members/chat: missing arena")
		}
		name, d.Form = "clan-mc-arena", v.Arena.Form
		d.Adjacent, d.AdjacentLabel = v.Arena.More, "更多..."
	case ClanArenaChat:
		if v.ArenaChat == nil {
			return errors.New("clan members/chat: missing arena conversation")
		}
		name, d.Form = "clan-mc-arena-chat", v.ArenaChat.Form
		d.Adjacent, d.AdjacentLabel = v.ArenaChat.Refresh, "进入争霸"
	case ClanChat:
		if v.Chat == nil {
			return errors.New("clan members/chat: missing conversation")
		}
		name, d.Form = "clan-mc-chat", v.Chat.Form
		d.Adjacent, d.AdjacentLabel = v.Chat.Refresh, "刷新"
	case ClanPrivateChat:
		if v.PrivateChat == nil {
			return errors.New("clan members/chat: missing private conversation")
		}
		name, d.Form, d.Private = "clan-mc-private-chat", v.PrivateChat.Form, true
	default:
		return errors.New("clan members/chat: unsupported page kind")
	}
	// Fresh parse avoids shared execution state and Clone-after-Execute failures.
	t, err := template.New("clan-members-chat-source").Funcs(template.FuncMap{
		"clanRaw":         clanRaw,
		"clanRawText":     clanRawText,
		"clanLink":        clanLink,
		"clanContentLink": clanContentLink,
		"clanIsText":      clanIsText,
		"clanMCLine":      clanMembersChatLine,
	}).ParseFS(files, "templates/native_clan_members_chat.html")
	if err != nil {
		return err
	}
	return t.ExecuteTemplate(w, name, d)
}
