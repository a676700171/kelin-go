package httpapp

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Only an actually reached password gate suspends these original inputs.
// Secrets stay in the same server Session, never hidden DTO fields or logs.
type nativeReplyPasswordInput struct {
	SiteID, ClassID, PostID, Floor, ReplyID, ToUserID int64
	UserIDText, SID, Token, BackURL, Message          string
	State                                             frontend.BookRepliesPasswordState
	Form, Query                                       legacy.Values
}

func nativeReplyPasswordKey(p nativeReplyPage) string {
	return nativeReplyTokenKey(p) + ":password-input"
}
func nativeReplyPasswordDataKey(name string) bool {
	for _, key := range []string{"content", "face", "sendmsg", "sendmsg2", "secret", "backurl"} {
		if strings.EqualFold(name, key) {
			return true
		}
	}
	return false
}
func nativeReplyPasswordSelect(values legacy.Values) legacy.Values {
	out := legacy.Values{}
	for _, part := range values {
		if part.Name != nil && nativeReplyPasswordDataKey(part.Name.String()) {
			copy := part
			copy.Name = slices.Clone(part.Name)
			copy.Value = slices.Clone(part.Value)
			out = append(out, copy)
		}
	}
	return out
}
func nativeReplyPasswordFieldPresent(values legacy.Values) bool {
	for _, part := range values {
		if part.Name != nil && strings.EqualFold(part.Name.String(), "needpassword") {
			return true
		}
	}
	return false
}
func nativeReplyPasswordSave(p nativeReplyPage, state frontend.BookRepliesPasswordState, message string) error {
	if p.page.user == nil || state != frontend.BookRepliesPasswordRequired && state != frontend.BookRepliesPasswordRejected {
		return auth.ErrNativeForumReply
	}
	token, err := nativeReplyToken(p, false)
	if err != nil || token == "" {
		return auth.ErrNativeForumReply
	}
	input := nativeReplyPasswordInput{SiteID: p.query.SiteID, ClassID: p.query.ClassID, PostID: p.query.PostID, Floor: p.floor, ReplyID: p.replyID, ToUserID: p.toUser, UserIDText: nativeForumDetailUserText(p.page), SID: p.page.context.SID, Token: token, BackURL: p.backURL, State: state, Message: message, Form: nativeReplyPasswordSelect(p.values.Form), Query: nativeReplyPasswordSelect(p.values.Query)}
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	if len(data) > 32<<20 || !p.session.SetString(nativeReplyPasswordKey(p), string(data)) {
		return auth.ErrNativeForumReply
	}
	return nil
}
func nativeReplyPasswordLoad(p nativeReplyPage) (*nativeReplyPasswordInput, error) {
	raw, ok := p.session.GetString(nativeReplyPasswordKey(p))
	if !ok || raw == "" {
		return nil, nil
	}
	var input nativeReplyPasswordInput
	if len(raw) > 32<<20 || json.Unmarshal([]byte(raw), &input) != nil {
		return nil, auth.ErrNativeForumReply
	}
	token, err := nativeReplyToken(p, false)
	if err != nil {
		return nil, err
	}
	if p.page.user == nil || input.SiteID != p.query.SiteID || input.ClassID != p.query.ClassID || input.PostID != p.query.PostID || input.UserIDText != nativeForumDetailUserText(p.page) || input.SID != p.page.context.SID || input.Token == "" || input.Token != token || input.BackURL != p.backURL || input.State != frontend.BookRepliesPasswordRequired && input.State != frontend.BookRepliesPasswordRejected {
		return nil, auth.ErrNativeForumReply
	}
	for _, values := range []legacy.Values{input.Form, input.Query} {
		for _, part := range values {
			if part.Name == nil || !nativeReplyPasswordDataKey(part.Name.String()) {
				return nil, auth.ErrNativeForumReply
			}
		}
	}
	return &input, nil
}
func nativeReplyPasswordRestore(p *nativeReplyPage) error {
	if !nativeReplyPasswordFieldPresent(p.values.Form) {
		return nil
	}
	input, err := nativeReplyPasswordLoad(*p)
	if err != nil {
		return err
	}
	if input == nil {
		if len(nativeReplyPasswordSelect(p.values.Form)) == 0 && len(nativeReplyPasswordSelect(p.values.Query)) == 0 {
			return auth.ErrNativeForumReply
		}
		return nil
	}
	if input.Floor != p.floor || input.ReplyID != p.replyID || input.ToUserID != p.toUser {
		return auth.ErrNativeForumReply
	}
	// A native password-only submission cannot override suspended reply data.
	if len(nativeReplyPasswordSelect(p.values.Form)) != 0 || len(nativeReplyPasswordSelect(p.values.Query)) != 0 {
		return auth.ErrNativeForumReply
	}
	p.values.Form = append(p.values.Form, nativeReplyPasswordSelect(input.Form)...)
	p.values.Query = append(p.values.Query, nativeReplyPasswordSelect(input.Query)...)
	return nil
}
func nativeReplyPasswordClear(p nativeReplyPage) error {
	if !p.session.SetString(nativeReplyPasswordKey(p), "") {
		return auth.ErrNativeForumReply
	}
	return nil
}

func nativeReplyPasswordResult(p nativeReplyPage, state frontend.BookRepliesPasswordState, message string) (frontend.BookRepliesResult, error) {
	if p.page.user == nil || p.page.class == nil {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	token, err := nativeReplyToken(p, false)
	if err != nil || token == "" {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	back, err := ParseNativeForumReturnContext(p.backURL, p.query.SiteID)
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	hidden := []frontend.NativeHiddenField{}
	for _, field := range []struct{ name, value string }{{"action", "add"}, {"id", strconv.FormatInt(p.query.PostID, 10)}, {"siteid", p.page.context.SiteID}, {"lpage", strconv.FormatInt(back.Page, 10)}, {"classid", p.page.context.ClassID}, {"reply", p.replyText}, {"replyid", p.replyIDText}, {"touserid", p.toUserText}, {"sid", p.page.context.SID}, {"csrf", token}} {
		hidden = append(hidden, frontend.NativeHiddenField{Name: field.name, Value: field.value})
	}
	view := frontend.BookRepliesView{PageContext: p.page.context, Outcome: frontend.BookViewReady, PostID: strconv.FormatInt(p.query.PostID, 10), PostTitle: nativeMemberNoticeText(p.post.Title.String), ClassName: p.page.class.Name, OriginalQueryURL: p.backURL, CustomLayout: p.page.layout, ListPresentation: frontend.BookRepliesListHidden, PasswordPrompt: &frontend.BookRepliesPasswordPrompt{State: state, Message: message, MemberPasswordPrompt: frontend.MemberPasswordPrompt{FormActionURL: frontend.BookRepliesPath, HiddenFields: hidden, ClientIP: p.page.ip, ShowDisableHint: strings.Index("|00|01|", p.page.user.ManagerLevel) > 0}}, ReturnLinks: []frontend.BookListLink{{Key: "topic", Label: "\u8fd4\u56de\u4e3b\u9898", URL: p.detailURL}, {Key: "list", Label: "\u8fd4\u56de\u5217\u8868", URL: p.backURL}}}
	if err := frontend.ValidateBookRepliesView(view); err != nil {
		return frontend.BookRepliesResult{}, err
	}
	return frontend.BookRepliesResult{Status: 200, View: view, SetCookies: p.cookies}, nil
}
