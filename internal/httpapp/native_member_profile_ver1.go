package httpapp

import (
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/frontend"
)

// The original TEXT friends page displays no editor form. Its sole entry keeps
// the admitted SID1, CS, language, UA and width, changing only the mode to 2.
func nativeMemberProfileFriendsText(page nativeMemberResolvedPage, out *nativeMemberProfileResult) error {
	if out == nil || page.user == nil || page.envelope.Identity.Member == nil || page.display.Ver.String() != "1" || out.editor.Kind != frontend.MemberEditorFriends {
		return ErrNativeMemberProfilePage
	}
	identity := page.envelope.Identity.Member
	sid := strings.Join([]string{identity.SID1().String(), "2", page.envelope.SIDFields.CS.String(), page.display.Lang.String(), page.myUA.String(), page.display.Width.String()}, "-")
	q := url.Values{"siteid": {page.context.SiteID}, "classid": {page.context.ClassID}, "sid": {sid}}
	entry := frontend.BookListLink{Key: "wap2-editor", Label: "wap2.0 config", URL: "/bbs/modifyuserfriends.html?" + q.Encode()}
	out.editor.Form = nil
	out.editor.WAP2Editor = &entry
	out.editor.TextTail = nativeProfileSourceTextTail()
	return nil
}

func nativeMemberProfileOwnView(page nativeMemberResolvedPage, available bool) frontend.BookListLink {
	link := nativeMemberProfileLink(page.context, "own-profile", frontend.MemberProfileViewPath, false)
	if !available {
		return link
	}
	id := int64(0)
	if page.envelope.Identity.Member != nil {
		record := page.envelope.Identity.Member.Record()
		if record.SiteID != page.envelope.Site.SiteID || record.UserID <= 0 {
			return link
		}
		id = record.UserID
	}
	back := nativeMemberProfileLink(page.context, "directory", frontend.MemberProfileDirectoryPath, true)
	q := url.Values{"siteid": {page.context.SiteID}, "classid": {page.context.ClassID}, "touserid": {strconv.FormatInt(id, 10)}, "backurl": {back.URL}}
	return frontend.BookListLink{Key: "own-profile", Label: "own-profile", URL: frontend.MemberProfileViewPath + "?" + q.Encode()}
}
