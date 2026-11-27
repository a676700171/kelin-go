package frontend

import (
	"errors"
	"net/url"
	"strings"
)

func validateBookRepliesForm(form *BookRepliesForm, view BookRepliesView) error {
	if form == nil {
		return nil
	}
	if err := bookViewRequired(form.Title, form.ContentLabel, form.FaceLabel, form.SendMessageLabel); err != nil {
		return err
	}
	if err := bookViewText(form.Content, form.Face, form.ReplyLabel, form.SendMessage2Label); err != nil {
		return err
	}
	// Reuse the common native POST URL/context validator without changing the
	// detail page form or teaching any GET URL to perform a reply operation.
	u, err := accountNavigationURL(form.ActionURL, BookRepliesPath)
	if err != nil || u.Fragment != "" || layoutURLHasLegacyTarget(form.ActionURL) {
		return errors.New("book replies form must target its native POST page")
	}
	u.Path = BookViewPath
	base := &BookViewForm{ActionURL: u.String(), SubmitLabel: form.SubmitLabel, Message: form.Message,
		Hidden: form.Hidden, ContentLabel: form.ContentLabel, SecretLabel: form.SecretLabel, SendMessageLabel: form.SendMessageLabel}
	if err := validateBookViewForm(base, BookViewView{PageContext: view.PageContext, ID: view.PostID}); err != nil {
		return err
	}
	_, lpage, ok := bookRepliesOriginalQuery(view.OriginalQueryURL, view.SiteID)
	if !ok || form.Hidden["action"] != "add" || form.Hidden["lpage"] != lpage || strings.TrimSpace(form.Hidden["csrf"]) == "" {
		return errors.New("book replies form is missing admitted action, original page or identity")
	}
	if form.Anonymous {
		if view.SID != "" || form.Hidden["sid"] != "" || view.Navigation == nil || view.Navigation.State != NativeAccountGuest {
			return errors.New("book replies anonymous form requires explicit native guest context and empty SID")
		}
	} else if view.SID == "" {
		return errors.New("book replies member form requires its admitted SID")
	}
	allowed := map[string]bool{"action": true, "id": true, "siteid": true, "lpage": true, "classid": true, "reply": true, "replyid": true, "touserid": true, "sid": true, "csrf": true}
	for key, value := range form.Hidden {
		if !allowed[key] || bookViewText(value) != nil {
			return errors.New("book replies hidden field shadows a control or is not admitted")
		}
	}
	for key := range allowed {
		if _, exists := form.Hidden[key]; !exists {
			return errors.New("book replies original hidden field is missing")
		}
	}
	if value := form.Hidden["reply"]; value != "" && !bookRepliesAuthorFilter(value) {
		return errors.New("book replies directed floor is invalid")
	}
	for _, key := range []string{"replyid", "touserid"} {
		if value := form.Hidden[key]; value != "" && !bookRepliesNumber(value, true) {
			return errors.New("book replies directed reply identity is invalid")
		}
	}
	directed := form.Hidden["reply"] != "" && form.Hidden["reply"] != "0"
	if directed != (strings.TrimSpace(form.ReplyLabel) != "") || directed != (strings.TrimSpace(form.SendMessage2Label) != "") || !directed && form.SendMessage2 {
		return errors.New("book replies directed notification controls disagree with admitted reply")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 || form.Hidden[key] != values[0] {
			return errors.New("book replies form query shadows its original controls")
		}
	}
	selected := form.Face == ""
	for _, option := range form.FaceOptions {
		if bookViewRequired(option.Label) != nil || !bookRepliesFaceOptionValid(option) {
			return errors.New("book replies face option is invalid")
		}
		selected = selected || option.Value == form.Face
	}
	if !selected {
		return errors.New("book replies selected face is not an admitted option")
	}
	return validateBookViewLinks(form.Tools)
}

func cloneBookRepliesForm(form *BookRepliesForm) *BookRepliesForm {
	if form == nil {
		return nil
	}
	copy := *form
	copy.Hidden = make(map[string]string, len(form.Hidden))
	for key, value := range form.Hidden {
		copy.Hidden[key] = value
	}
	copy.FaceOptions = append([]BookRepliesFaceOption(nil), form.FaceOptions...)
	copy.Tools = append([]BookListLink(nil), form.Tools...)
	return &copy
}
