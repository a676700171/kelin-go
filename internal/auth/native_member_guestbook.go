package auth

import (
	"errors"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberGuestbook = errors.New("native latest guestbook source dependency unavailable")

type NativeMemberGuestbook struct {
	ID, SiteID, UserID, FromUserID, IsCheck int64
	FromNickname, Content                   legacy.Text
	AddTime                                 time.Time
}

func NativeMemberGuestbookManager(viewer legacy.Text, level string) bool {
	// Latest PageWap IsUserManager(..., "") has no class-admin branch.
	// Its literal level OR occurs even after the userid==0 assignment.
	return level == "00" || level == "01"
}

// Session[content] is stored by the service BEFORE this source transform.
// Two source clock calls remain separate: markup minute, then model.addtime.
func NativeMemberGuestbookContent(content, face, site, viewer, nickname legacy.Text, manager bool, indexOf func(legacy.Text, legacy.Text) (int, error), now time.Time) (legacy.Text, error) {
	if content == nil || face == nil || site == nil || viewer == nil || nickname == nil || indexOf == nil || now.IsZero() {
		return nil, ErrNativeMemberGuestbook
	}
	lower, err := legacy.CLRLowerZhCN(content)
	if err != nil {
		return nil, err
	}
	index, err := indexOf(lower, legacy.TextFromString("[sid]"))
	if err != nil {
		return nil, err
	}
	text := slices.Clone(content)
	if index > 0 && !manager {
		text, err = legacy.CLRLowerZhCN(text)
		if err != nil {
			return nil, err
		}
		text = text.Replace("[sid]", "[sid2]")
		text, err = legacy.CLRLowerZhCN(text)
		if err != nil {
			return nil, err
		}
		text = text.Replace("[sid1]", "[sid2]")
	}
	if trimmed := face.Trim(); len(trimmed) > 0 && !slices.Equal(trimmed, legacy.TextFromString("face")) {
		text = append(legacy.TextFromString("[img]face/"+face.String()+".gif[/img]"), text...)
	}
	header := legacy.TextFromString("<a href=\"/bbs/userinfo.aspx?siteid=" + site.String() + "&amp;touserid=" + viewer.String() + "\">" + nickname.String() + "</a> <span class=\"right\">" + now.In(legacy.Shanghai()).Format("01-02 15:04") + "</span><br/>")
	return append(header, text...), nil
}
