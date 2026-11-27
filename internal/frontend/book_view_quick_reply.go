package frontend

import "errors"

type BookViewQuickReplyPurpose string

const BookViewQuickReplySubmit BookViewQuickReplyPurpose = "QUICK_REPLY"

// This is only the original detail-page reply purpose. Confirmation/password
// forms retain BookViewForm and its unchanged BookViewPath-only validator.
type BookViewQuickReply struct {
	Purpose          BookViewQuickReplyPurpose
	OriginalQueryURL string
	Form             *BookRepliesForm
}

// The backend wraps its already-admitted v4 form from the same detail/session.
// No new service, permission, hidden credential or submit target is synthesized.
func ValidateBookViewQuickReply(reply *BookViewQuickReply, view BookViewView) error {
	if reply == nil {
		return nil
	}
	if view.Outcome != BookViewReady || reply.Purpose != BookViewQuickReplySubmit || reply.Form == nil {
		return errors.New("book view quick reply has an invalid purpose, outcome or form")
	}
	return validateBookRepliesForm(reply.Form, BookRepliesView{
		PageContext: view.PageContext, PostID: view.ID, OriginalQueryURL: reply.OriginalQueryURL,
	})
}

func cloneBookViewQuickReply(reply *BookViewQuickReply) *BookViewQuickReply {
	if reply == nil {
		return nil
	}
	copy := *reply
	copy.Form = cloneBookRepliesForm(reply.Form)
	return &copy
}
